package epub

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/xml"
	"errors"
	"fmt"
	"html"
	"io"
	"mime"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"unicode"
)

const defaultCharsPerPage = 1600

// ComputeFileHash streams the file to calculate its lowercase hex SHA-256 digest and size.
func ComputeFileHash(filePath string) (string, int64, error) {
	f, err := os.Open(filePath)
	if err != nil {
		return "", 0, fmt.Errorf("open file for hash: %w", err)
	}
	defer f.Close()

	h := sha256.New()
	n, err := io.Copy(h, f)
	if err != nil {
		return "", 0, fmt.Errorf("hash file: %w", err)
	}
	return hex.EncodeToString(h.Sum(nil)), n, nil
}

// --- XML structures for EPUB container, OPF, NCX ---

type containerXML struct {
	Rootfiles []struct {
		FullPath  string `xml:"full-path,attr"`
		MediaType string `xml:"media-type,attr"`
	} `xml:"rootfiles>rootfile"`
}

type opfPackage struct {
	Metadata struct {
		Titles      []string `xml:"title"`
		Creators    []string `xml:"creator"`
		Languages   []string `xml:"language"`
		Description []string `xml:"description"`
		Publishers  []string `xml:"publisher"`
		Dates       []string `xml:"date"`
		Identifiers []string `xml:"identifier"`
		Subjects    []string `xml:"subject"`
		Metas       []struct {
			Name     string `xml:"name,attr"`
			Content  string `xml:"content,attr"`
			Property string `xml:"property,attr"`
			Value    string `xml:",chardata"`
		} `xml:"meta"`
	} `xml:"metadata"`
	Manifest struct {
		Items []opfManifestItem `xml:"item"`
	} `xml:"manifest"`
	Spine struct {
		TOC      string `xml:"toc,attr"`
		Itemrefs []struct {
			IDRef  string `xml:"idref,attr"`
			Linear string `xml:"linear,attr"`
		} `xml:"itemref"`
	} `xml:"spine"`
}

type opfManifestItem struct {
	ID         string `xml:"id,attr"`
	Href       string `xml:"href,attr"`
	MediaType  string `xml:"media-type,attr"`
	Properties string `xml:"properties,attr"`
}

type ncxDoc struct {
	NavMap struct {
		NavPoints []ncxNavPoint `xml:"navPoint"`
	} `xml:"navMap"`
}

type ncxNavPoint struct {
	ID      string `xml:"id,attr"`
	Label   string `xml:"navLabel>text"`
	Content struct {
		Src string `xml:"src,attr"`
	} `xml:"content"`
	Children []ncxNavPoint `xml:"navPoint"`
}

// ParseBook parses EPUB metadata, cover, spine, TOC, and estimated pagination.
func ParseBook(filePath string) (*BookMetadata, error) {
	hash, size, err := ComputeFileHash(filePath)
	if err != nil {
		return nil, err
	}

	zr, err := zip.OpenReader(filePath)
	if err != nil {
		return nil, fmt.Errorf("open epub zip: %w", err)
	}
	defer zr.Close()

	files := indexZipFiles(zr)

	opfPath, err := findOPFPath(files)
	if err != nil {
		return nil, err
	}

	opfBytes, err := readZipFile(files, opfPath)
	if err != nil {
		return nil, fmt.Errorf("read OPF %s: %w", opfPath, err)
	}

	var pkg opfPackage
	if err := xml.Unmarshal(opfBytes, &pkg); err != nil {
		return nil, fmt.Errorf("parse OPF XML: %w", err)
	}

	opfDir := path.Dir(opfPath)
	if opfDir == "." {
		opfDir = ""
	}

	manifestByID := make(map[string]opfManifestItem, len(pkg.Manifest.Items))
	var navItem *opfManifestItem
	var coverItem *opfManifestItem

	for i := range pkg.Manifest.Items {
		item := pkg.Manifest.Items[i]
		manifestByID[item.ID] = item
		props := strings.Fields(item.Properties)
		for _, p := range props {
			if p == "nav" && navItem == nil {
				navItem = &pkg.Manifest.Items[i]
			}
			if p == "cover-image" && coverItem == nil {
				coverItem = &pkg.Manifest.Items[i]
			}
		}
	}

	// EPUB 2 cover meta fallback
	if coverItem == nil {
		for _, m := range pkg.Metadata.Metas {
			if strings.EqualFold(m.Name, "cover") && m.Content != "" {
				if it, ok := manifestByID[m.Content]; ok {
					cp := it
					coverItem = &cp
					break
				}
			}
		}
	}
	// Heuristic image cover fallback
	if coverItem == nil {
		for i := range pkg.Manifest.Items {
			it := pkg.Manifest.Items[i]
			if strings.HasPrefix(it.MediaType, "image/") &&
				(strings.Contains(strings.ToLower(it.ID), "cover") ||
					strings.Contains(strings.ToLower(it.Href), "cover")) {
				coverItem = &pkg.Manifest.Items[i]
				break
			}
		}
	}

	seriesName, seriesIdx := extractSeriesMeta(pkg.Metadata.Metas)
	meta := &BookMetadata{
		Hash:        hash,
		Title:       firstNonEmpty(pkg.Metadata.Titles, strings.TrimSuffix(filepath.Base(filePath), filepath.Ext(filePath))),
		Author:      strings.Join(cleanSlice(pkg.Metadata.Creators), ", "),
		Language:    firstNonEmpty(pkg.Metadata.Languages, "vi"),
		Description: firstNonEmpty(pkg.Metadata.Description, ""),
		Publisher:   firstNonEmpty(pkg.Metadata.Publishers, ""),
		PublishedAt: firstNonEmpty(pkg.Metadata.Dates, ""),
		Identifier:  firstNonEmpty(pkg.Metadata.Identifiers, ""),
		Subjects:    cleanSlice(pkg.Metadata.Subjects),
		Series:      seriesName,
		SeriesIndex: seriesIdx,
		FileSize:    size,
		OPFDir:      opfDir,
	}
	if meta.Author == "" {
		meta.Author = "Không rõ tác giả"
	}

	if coverItem != nil {
		coverPath := resolveRel(opfDir, coverItem.Href)
		if data, err := readZipFile(files, coverPath); err == nil && len(data) > 0 {
			meta.CoverData = data
			meta.CoverMime = coverItem.MediaType
			meta.CoverExt = extFromMimeOrPath(coverItem.MediaType, coverPath)
		}
	}

	// Build spine & estimate chapter pages.
	// For large books (>60 chapters), estimate char count from ZIP header uncompressed size
	// so opening a 1000-chapter novel takes ~15ms instead of decompressing every chapter.
	hrefToIndex := make(map[string]int, len(pkg.Spine.Itemrefs))
	runningPage := 1
	totalChars := 0
	useFastSizeEstimate := len(pkg.Spine.Itemrefs) > 60

	for _, ref := range pkg.Spine.Itemrefs {
		it, ok := manifestByID[ref.IDRef]
		if !ok {
			continue
		}
		fullHref := resolveRel(opfDir, it.Href)
		idx := len(meta.Spine)
		hrefToIndex[normalizeHref(fullHref)] = idx

		charCount := 0
		if useFastSizeEstimate {
			if zf := lookupZipFile(files, fullHref); zf != nil {
				// Empirical ratio for UTF-8 HTML EPUB chapters (strips ~48% markup + multibyte overhead)
				charCount = max(200, int(float64(zf.UncompressedSize64)*0.52))
			}
		} else if raw, err := readZipFile(files, fullHref); err == nil {
			plain := ExtractPlainText(string(raw))
			charCount = len([]rune(plain))
		}
		pageCount := max(1, (charCount+defaultCharsPerPage-1)/defaultCharsPerPage)

		meta.Spine = append(meta.Spine, SpineItem{
			Index:     idx,
			ID:        it.ID,
			Href:      fullHref,
			Title:     fmt.Sprintf("Chương %d", idx+1),
			CharCount: charCount,
			StartPage: runningPage,
			PageCount: pageCount,
		})
		runningPage += pageCount
		totalChars += charCount
	}

	meta.ChapterCount = len(meta.Spine)
	meta.TotalPages = max(1, runningPage-1)
	meta.TotalChars = totalChars

	// Parse TOC (EPUB 3 nav first, fallback to EPUB 2 NCX)
	if navItem != nil {
		navPath := resolveRel(opfDir, navItem.Href)
		if raw, err := readZipFile(files, navPath); err == nil {
			toc := parseEPUB3Nav(raw, path.Dir(navPath), hrefToIndex, meta.Spine)
			if len(toc) > 0 {
				meta.TOC = toc
			}
		}
	}
	if len(meta.TOC) == 0 && pkg.Spine.TOC != "" {
		if ncxItem, ok := manifestByID[pkg.Spine.TOC]; ok {
			ncxPath := resolveRel(opfDir, ncxItem.Href)
			if raw, err := readZipFile(files, ncxPath); err == nil {
				toc := parseNCX(raw, path.Dir(ncxPath), hrefToIndex, meta.Spine)
				if len(toc) > 0 {
					meta.TOC = toc
				}
			}
		}
	}
	// Fallback: look for any .ncx in manifest
	if len(meta.TOC) == 0 {
		for _, it := range pkg.Manifest.Items {
			if it.MediaType == "application/x-dtbncx+xml" || strings.HasSuffix(strings.ToLower(it.Href), ".ncx") {
				ncxPath := resolveRel(opfDir, it.Href)
				if raw, err := readZipFile(files, ncxPath); err == nil {
					toc := parseNCX(raw, path.Dir(ncxPath), hrefToIndex, meta.Spine)
					if len(toc) > 0 {
						meta.TOC = toc
						break
					}
				}
			}
		}
	}

	// Propagate TOC titles onto spine items for nicer chapter headers
	applyTOCTitlesToSpine(meta.TOC, meta.Spine)

	// Final fallback: build flat TOC from spine
	if len(meta.TOC) == 0 {
		for _, s := range meta.Spine {
			meta.TOC = append(meta.TOC, TOCItem{
				ID:           s.ID,
				Title:        s.Title,
				Href:         s.Href,
				Level:        0,
				ChapterIndex: s.Index,
				StartPage:    s.StartPage,
			})
		}
	}

	return meta, nil
}

// ReadChapter loads a specific spine chapter's sanitized body HTML and plain text.
func ReadChapter(filePath string, meta *BookMetadata, chapterIndex int) (*ChapterContent, error) {
	if chapterIndex < 0 || chapterIndex >= len(meta.Spine) {
		return nil, fmt.Errorf("chapter index %d out of range [0,%d)", chapterIndex, len(meta.Spine))
	}

	zr, err := zip.OpenReader(filePath)
	if err != nil {
		return nil, fmt.Errorf("open epub zip: %w", err)
	}
	defer zr.Close()

	files := indexZipFiles(zr)
	sp := meta.Spine[chapterIndex]
	raw, err := readZipFile(files, sp.Href)
	if err != nil {
		return nil, fmt.Errorf("read chapter %s: %w", sp.Href, err)
	}

	chapterDir := path.Dir(sp.Href)
	if chapterDir == "." {
		chapterDir = ""
	}

	bodyHTML := ExtractBodyHTML(string(raw))
	bodyHTML = rewriteAssetURLs(bodyHTML, meta.Hash, chapterDir)
	plainText := ExtractPlainText(bodyHTML)

	return &ChapterContent{
		BookHash:     meta.Hash,
		ChapterIndex: chapterIndex,
		ChapterHref:  sp.Href,
		ChapterTitle: sp.Title,
		BasePath:     chapterDir,
		BodyHTML:     bodyHTML,
		PlainText:    plainText,
		CharCount:    len([]rune(plainText)),
		StartPage:    sp.StartPage,
		PageCount:    sp.PageCount,
		TotalPages:   meta.TotalPages,
	}, nil
}

// ReadResource reads an internal resource (image, font, stylesheet) from an EPUB file.
func ReadResource(filePath, resourcePath string) ([]byte, string, error) {
	zr, err := zip.OpenReader(filePath)
	if err != nil {
		return nil, "", fmt.Errorf("open epub zip: %w", err)
	}
	defer zr.Close()

	files := indexZipFiles(zr)
	cleanPath := strings.TrimPrefix(path.Clean("/"+resourcePath), "/")
	data, err := readZipFile(files, cleanPath)
	if err != nil {
		return nil, "", err
	}

	mimeType := mime.TypeByExtension(strings.ToLower(path.Ext(cleanPath)))
	if mimeType == "" {
		mimeType = "application/octet-stream"
	}
	return data, mimeType, nil
}

// SearchInBook searches for a case-insensitive query across all chapters in the EPUB.
func SearchInBook(filePath string, meta *BookMetadata, query string, maxResults int) ([]SearchHit, error) {
	q := strings.TrimSpace(query)
	if q == "" {
		return nil, nil
	}
	if maxResults <= 0 {
		maxResults = 100
	}

	zr, err := zip.OpenReader(filePath)
	if err != nil {
		return nil, fmt.Errorf("open epub zip: %w", err)
	}
	defer zr.Close()

	files := indexZipFiles(zr)
	qLower := strings.ToLower(q)
	qRuneLen := len([]rune(qLower))
	var hits []SearchHit

	for _, sp := range meta.Spine {
		if len(hits) >= maxResults {
			break
		}
		raw, err := readZipFile(files, sp.Href)
		if err != nil {
			continue
		}
		plain := ExtractPlainText(string(raw))
		plainRunes := []rune(plain)
		lowerRunes := []rune(strings.ToLower(plain))

		// Simple rune-slice scan so offsets match exact Unicode character positions.
		qRunes := []rune(qLower)
		for i := 0; i <= len(lowerRunes)-qRuneLen; i++ {
			matched := true
			for j := 0; j < qRuneLen; j++ {
				if lowerRunes[i+j] != qRunes[j] {
					matched = false
					break
				}
			}
			if !matched {
				continue
			}

			preStart := max(0, i-36)
			sufEnd := min(len(plainRunes), i+qRuneLen+36)
			pageOffset := 0
			if sp.CharCount > 0 {
				pageOffset = (i * sp.PageCount) / sp.CharCount
			}
			hits = append(hits, SearchHit{
				ChapterIndex: sp.Index,
				ChapterHref:  sp.Href,
				ChapterTitle: sp.Title,
				CharOffset:   i,
				Prefix:       string(plainRunes[preStart:i]),
				Match:        string(plainRunes[i : i+qRuneLen]),
				Suffix:       string(plainRunes[i+qRuneLen : sufEnd]),
				PageEstimate: sp.StartPage + min(pageOffset, max(0, sp.PageCount-1)),
			})
			if len(hits) >= maxResults {
				break
			}
			i += qRuneLen - 1
		}
	}
	return hits, nil
}

// --- Helpers ---

func indexZipFiles(zr *zip.ReadCloser) map[string]*zip.File {
	m := make(map[string]*zip.File, len(zr.File)*2)
	for _, f := range zr.File {
		norm := strings.TrimPrefix(path.Clean("/"+strings.ReplaceAll(f.Name, "\\", "/")), "/")
		m[norm] = f
		m[strings.ToLower(norm)] = f
	}
	return m
}

func lookupZipFile(files map[string]*zip.File, name string) *zip.File {
	norm := strings.TrimPrefix(path.Clean("/"+strings.ReplaceAll(name, "\\", "/")), "/")
	if f, ok := files[norm]; ok {
		return f
	}
	if decoded, err := url.PathUnescape(norm); err == nil {
		if f, ok := files[decoded]; ok {
			return f
		}
	}
	return files[strings.ToLower(norm)]
}

func readZipFile(files map[string]*zip.File, name string) ([]byte, error) {
	f := lookupZipFile(files, name)
	if f == nil {
		return nil, fmt.Errorf("file not found in epub: %s", name)
	}
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	return io.ReadAll(rc)
}

func findOPFPath(files map[string]*zip.File) (string, error) {
	data, err := readZipFile(files, "META-INF/container.xml")
	if err == nil {
		var c containerXML
		if err := xml.Unmarshal(data, &c); err == nil {
			for _, rf := range c.Rootfiles {
				if rf.FullPath != "" {
					return strings.TrimPrefix(rf.FullPath, "/"), nil
				}
			}
		}
	}
	// Fallback: find any .opf file
	for k, f := range files {
		if strings.HasSuffix(strings.ToLower(k), ".opf") && !f.FileInfo().IsDir() {
			return f.Name, nil
		}
	}
	return "", errors.New("could not locate OPF package file in EPUB")
}

func resolveRel(baseDir, href string) string {
	href = strings.SplitN(href, "#", 2)[0]
	if decoded, err := url.PathUnescape(href); err == nil {
		href = decoded
	}
	if baseDir == "" || baseDir == "." {
		return strings.TrimPrefix(path.Clean("/"+href), "/")
	}
	return strings.TrimPrefix(path.Clean("/"+path.Join(baseDir, href)), "/")
}

func normalizeHref(href string) string {
	return strings.ToLower(strings.TrimPrefix(path.Clean("/"+href), "/"))
}

func splitHrefAnchor(raw string) (string, string) {
	parts := strings.SplitN(raw, "#", 2)
	if len(parts) == 2 {
		return parts[0], parts[1]
	}
	return parts[0], ""
}

func parseNCX(raw []byte, baseDir string, hrefToIndex map[string]int, spine []SpineItem) []TOCItem {
	var doc ncxDoc
	if err := xml.Unmarshal(raw, &doc); err != nil {
		return nil
	}
	var convert func(points []ncxNavPoint, level int) []TOCItem
	convert = func(points []ncxNavPoint, level int) []TOCItem {
		out := make([]TOCItem, 0, len(points))
		for _, p := range points {
			hrefPart, anchor := splitHrefAnchor(p.Content.Src)
			fullHref := resolveRel(baseDir, hrefPart)
			chIdx, ok := hrefToIndex[normalizeHref(fullHref)]
			startPage := 1
			if ok && chIdx >= 0 && chIdx < len(spine) {
				startPage = spine[chIdx].StartPage
			} else {
				chIdx = -1
			}
			item := TOCItem{
				ID:           p.ID,
				Title:        collapseSpaces(p.Label),
				Href:         fullHref,
				Anchor:       anchor,
				Level:        level,
				ChapterIndex: chIdx,
				StartPage:    startPage,
				Children:     convert(p.Children, level+1),
			}
			out = append(out, item)
		}
		return out
	}
	return convert(doc.NavMap.NavPoints, 0)
}

func parseEPUB3Nav(raw []byte, baseDir string, hrefToIndex map[string]int, spine []SpineItem) []TOCItem {
	dec := xml.NewDecoder(bytes.NewReader(raw))
	dec.Strict = false
	dec.AutoClose = xml.HTMLAutoClose
	dec.Entity = xml.HTMLEntity

	inTocNav := false
	navDepth := 0
	olDepth := 0
	var stack []*TOCItem
	var roots []TOCItem
	inAnchor := false
	var currentHref, currentText string
	itemCounter := 0

	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			name := strings.ToLower(t.Name.Local)
			if name == "nav" {
				if inTocNav {
					navDepth++
				} else {
					for _, a := range t.Attr {
						if (strings.EqualFold(a.Name.Local, "type") || strings.EqualFold(a.Name.Local, "role")) &&
							strings.Contains(strings.ToLower(a.Value), "toc") {
							inTocNav = true
							navDepth = 1
							break
						}
					}
				}
			} else if inTocNav {
				switch name {
				case "ol":
					olDepth++
				case "a":
					inAnchor = true
					currentHref = ""
					currentText = ""
					for _, a := range t.Attr {
						if strings.EqualFold(a.Name.Local, "href") {
							currentHref = a.Value
							break
						}
					}
				}
			}
		case xml.CharData:
			if inTocNav && inAnchor {
				currentText += string(t)
			}
		case xml.EndElement:
			name := strings.ToLower(t.Name.Local)
			if inTocNav {
				switch name {
				case "nav":
					navDepth--
					if navDepth <= 0 {
						inTocNav = false
					}
				case "ol":
					if olDepth > 0 {
						olDepth--
					}
					if len(stack) > olDepth {
						stack = stack[:olDepth]
					}
				case "a":
					if inAnchor {
						inAnchor = false
						title := collapseSpaces(currentText)
						if title != "" {
							itemCounter++
							hrefPart, anchor := splitHrefAnchor(currentHref)
							fullHref := resolveRel(baseDir, hrefPart)
							chIdx, ok := hrefToIndex[normalizeHref(fullHref)]
							startPage := 1
							if ok && chIdx >= 0 && chIdx < len(spine) {
								startPage = spine[chIdx].StartPage
							} else {
								chIdx = -1
							}
							level := max(0, olDepth-1)
							item := TOCItem{
								ID:           fmt.Sprintf("nav-%d", itemCounter),
								Title:        title,
								Href:         fullHref,
								Anchor:       anchor,
								Level:        level,
								ChapterIndex: chIdx,
								StartPage:    startPage,
							}
							if level == 0 || len(stack) == 0 {
								roots = append(roots, item)
								stack = []*TOCItem{&roots[len(roots)-1]}
							} else {
								parentIdx := min(level-1, len(stack)-1)
								parent := stack[parentIdx]
								parent.Children = append(parent.Children, item)
								childPtr := &parent.Children[len(parent.Children)-1]
								if len(stack) > parentIdx+1 {
									stack = stack[:parentIdx+1]
								}
								stack = append(stack, childPtr)
							}
						}
					}
				}
			}
		}
	}
	return roots
}

func applyTOCTitlesToSpine(items []TOCItem, spine []SpineItem) {
	seen := make(map[int]bool)
	var walk func([]TOCItem)
	walk = func(list []TOCItem) {
		for _, it := range list {
			if it.ChapterIndex >= 0 && it.ChapterIndex < len(spine) && !seen[it.ChapterIndex] && it.Title != "" {
				spine[it.ChapterIndex].Title = it.Title
				seen[it.ChapterIndex] = true
			}
			if len(it.Children) > 0 {
				walk(it.Children)
			}
		}
	}
	walk(items)
}

var (
	reBody        = regexp.MustCompile(`(?is)<body[^>]*>(.*?)</body>`)
	reScriptStyle = regexp.MustCompile(`(?is)<(script|style)[^>]*>.*?</(script|style)>`)
	reTags        = regexp.MustCompile(`(?s)<[^>]+>`)
	reImgSrc      = regexp.MustCompile(`(?i)(\b(?:src|xlink:href)\s*=\s*)(["'])([^"']+)["']`)
)

// ExtractBodyHTML extracts the inner content of <body> and strips scripts/styles.
func ExtractBodyHTML(raw string) string {
	body := raw
	if m := reBody.FindStringSubmatch(raw); len(m) == 2 {
		body = m[1]
	}
	body = reScriptStyle.ReplaceAllString(body, "")
	return strings.TrimSpace(body)
}

// rewriteAssetURLs rewrites relative image URLs inside chapter HTML to our local /epub/{hash}/{path} asset server.
func rewriteAssetURLs(bodyHTML, bookHash, chapterDir string) string {
	return reImgSrc.ReplaceAllStringFunc(bodyHTML, func(full string) string {
		m := reImgSrc.FindStringSubmatch(full)
		if len(m) != 4 {
			return full
		}
		prefix, quote, orig := m[1], m[2], strings.TrimSpace(m[3])
		lower := strings.ToLower(orig)
		if strings.HasPrefix(lower, "http://") ||
			strings.HasPrefix(lower, "https://") ||
			strings.HasPrefix(lower, "data:") ||
			strings.HasPrefix(lower, "#") ||
			strings.HasPrefix(lower, "/epub/") {
			return full
		}
		resolved := resolveRel(chapterDir, orig)
		return fmt.Sprintf(`%s%s/epub/%s/%s%s`, prefix, quote, bookHash, resolved, quote)
	})
}

// ExtractPlainText strips HTML tags and normalizes whitespace for character offsets and search.
func ExtractPlainText(raw string) string {
	cleaned := reScriptStyle.ReplaceAllString(raw, " ")
	cleaned = reTags.ReplaceAllString(cleaned, " ")
	cleaned = html.UnescapeString(cleaned)
	return collapseSpaces(cleaned)
}

func collapseSpaces(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	prevSpace := true
	for _, r := range s {
		if unicode.IsSpace(r) {
			if !prevSpace {
				b.WriteByte(' ')
				prevSpace = true
			}
		} else {
			b.WriteRune(r)
			prevSpace = false
		}
	}
	return strings.TrimSpace(b.String())
}

func firstNonEmpty(list []string, fallback string) string {
	for _, s := range list {
		if t := collapseSpaces(s); t != "" {
			return t
		}
	}
	return fallback
}

func cleanSlice(list []string) []string {
	out := make([]string, 0, len(list))
	for _, s := range list {
		if t := collapseSpaces(s); t != "" {
			out = append(out, t)
		}
	}
	return out
}

func extractSeriesMeta(metas []struct {
	Name     string `xml:"name,attr"`
	Content  string `xml:"content,attr"`
	Property string `xml:"property,attr"`
	Value    string `xml:",chardata"`
}) (string, string) {
	var series, index string
	for _, m := range metas {
		switch strings.ToLower(strings.TrimSpace(m.Name)) {
		case "calibre:series":
			if series == "" {
				series = collapseSpaces(m.Content)
			}
		case "calibre:series_index":
			if index == "" {
				index = collapseSpaces(m.Content)
			}
		}
		switch strings.ToLower(strings.TrimSpace(m.Property)) {
		case "belongs-to-collection":
			if series == "" {
				series = collapseSpaces(m.Value)
			}
		case "group-position":
			if index == "" {
				index = collapseSpaces(m.Value)
			}
		}
	}
	return series, index
}

func extFromMimeOrPath(mimeType, p string) string {
	switch strings.ToLower(mimeType) {
	case "image/jpeg", "image/jpg":
		return ".jpg"
	case "image/png":
		return ".png"
	case "image/webp":
		return ".webp"
	case "image/gif":
		return ".gif"
	}
	if ext := strings.ToLower(path.Ext(p)); ext != "" {
		return ext
	}
	return ".jpg"
}
