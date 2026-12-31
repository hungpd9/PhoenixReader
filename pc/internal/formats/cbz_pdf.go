package formats

import (
	"archive/zip"
	"fmt"
	"io"
	"os"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"PhoenixReader/internal/epub"
)

// --- CBZ (Comic Book ZIP) Parser ---

func isImageFile(name string) bool {
	if strings.HasPrefix(path.Base(name), ".") || strings.Contains(name, "__MACOSX/") {
		return false
	}
	switch strings.ToLower(path.Ext(name)) {
	case ".jpg", ".jpeg", ".png", ".webp", ".gif":
		return true
	default:
		return false
	}
}

func listCBZImages(filePath string) ([]string, []byte, string, error) {
	zr, err := zip.OpenReader(filePath)
	if err != nil {
		return nil, nil, "", fmt.Errorf("open cbz zip: %w", err)
	}
	defer zr.Close()

	var images []string
	fileMap := make(map[string]*zip.File)
	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
		}
		norm := strings.TrimPrefix(path.Clean("/"+strings.ReplaceAll(f.Name, "\\", "/")), "/")
		if isImageFile(norm) {
			images = append(images, norm)
			fileMap[norm] = f
		}
	}
	if len(images) == 0 {
		return nil, nil, "", fmt.Errorf("file CBZ không chứa hình ảnh nào")
	}

	sort.Slice(images, func(i, j int) bool {
		return naturalLess(images[i], images[j])
	})

	var coverBytes []byte
	coverExt := strings.ToLower(path.Ext(images[0]))
	if rc, err := fileMap[images[0]].Open(); err == nil {
		coverBytes, _ = io.ReadAll(rc)
		_ = rc.Close()
	}
	return images, coverBytes, coverExt, nil
}

func parseCBZ(filePath string) (*epub.BookMetadata, error) {
	hash, size, err := epub.ComputeFileHash(filePath)
	if err != nil {
		return nil, err
	}
	images, coverBytes, coverExt, err := listCBZImages(filePath)
	if err != nil {
		return nil, err
	}

	title := defaultTitleFromPath(filePath)
	meta := &epub.BookMetadata{
		Hash:         hash,
		Title:        title,
		Author:       "Truyện tranh / Ảnh",
		Language:     "vi",
		FileSize:     size,
		ChapterCount: len(images),
		TotalPages:   len(images),
		CoverData:    coverBytes,
		CoverExt:     coverExt,
		Spine:        make([]epub.SpineItem, 0, len(images)),
		TOC:          make([]epub.TOCItem, 0, len(images)),
	}
	for i, img := range images {
		label := fmt.Sprintf("Trang %d", i+1)
		meta.Spine = append(meta.Spine, epub.SpineItem{
			Index:     i,
			ID:        fmt.Sprintf("page-%d", i+1),
			Href:      img,
			Title:     label,
			CharCount: 1,
			StartPage: i + 1,
			PageCount: 1,
		})
		if i == 0 || (i+1)%10 == 0 || i == len(images)-1 {
			meta.TOC = append(meta.TOC, epub.TOCItem{
				ID:           fmt.Sprintf("toc-p-%d", i+1),
				Title:        label,
				Href:         img,
				ChapterIndex: i,
				StartPage:    i + 1,
			})
		}
	}
	return meta, nil
}

func readCBZChapter(_ string, meta *epub.BookMetadata, chapterIndex int) (*epub.ChapterContent, error) {
	if chapterIndex < 0 || chapterIndex >= len(meta.Spine) {
		return nil, fmt.Errorf("page %d out of range", chapterIndex)
	}
	sp := meta.Spine[chapterIndex]
	bodyHTML := fmt.Sprintf(`<div style="display:flex;justify-content:center;align-items:center;height:100%%;"><img src="/epub/%s/%s" alt="%s" style="max-height:82vh;width:auto;object-fit:contain;margin:0 auto;"/></div>`, meta.Hash, sp.Href, sp.Title)
	return &epub.ChapterContent{
		BookHash:     meta.Hash,
		ChapterIndex: chapterIndex,
		ChapterHref:  sp.Href,
		ChapterTitle: sp.Title,
		BodyHTML:     bodyHTML,
		PlainText:    sp.Title,
		CharCount:    1,
		StartPage:    sp.StartPage,
		PageCount:    1,
		TotalPages:   meta.TotalPages,
	}, nil
}

// naturalLess sorts strings containing numbers in human order (page2 < page10).
func naturalLess(a, b string) bool {
	ia, ib := 0, 0
	for ia < len(a) && ib < len(b) {
		ca, cb := a[ia], b[ib]
		if ca >= '0' && ca <= '9' && cb >= '0' && cb <= '9' {
			ea, eb := ia, ib
			for ea < len(a) && a[ea] >= '0' && a[ea] <= '9' {
				ea++
			}
			for eb < len(b) && b[eb] >= '0' && b[eb] <= '9' {
				eb++
			}
			na, _ := strconv.Atoi(a[ia:ea])
			nb, _ := strconv.Atoi(b[ib:eb])
			if na != nb {
				return na < nb
			}
			ia, ib = ea, eb
			continue
		}
		if ca != cb {
			return ca < cb
		}
		ia++
		ib++
	}
	return len(a) < len(b)
}

// --- PDF Metadata Parser (Rendering handled natively in Vue 3 via pdf.js) ---

var (
	rePDFPageLeaf = regexp.MustCompile(`/Type\s*/Page\b`)
	rePDFCount    = regexp.MustCompile(`/Count\s+(\d+)`)
	rePDFTitle    = regexp.MustCompile(`/Title\s*\(([^)]{1,200})\)`)
	rePDFAuthor   = regexp.MustCompile(`/Author\s*\(([^)]{1,160})\)`)
)

func parsePDF(filePath string) (*epub.BookMetadata, error) {
	hash, size, err := epub.ComputeFileHash(filePath)
	if err != nil {
		return nil, err
	}
	raw, err := os.ReadFile(filePath)
	if err != nil {
		return nil, err
	}
	if len(raw) < 5 || string(raw[:5]) != "%PDF-" {
		return nil, fmt.Errorf("file PDF không hợp lệ")
	}

	rawStr := string(raw)
	pageCount := 0
	// Prefer highest /Count in root /Pages tree; fallback to counting /Type /Page objects
	for _, m := range rePDFCount.FindAllStringSubmatch(rawStr, -1) {
		if n, err := strconv.Atoi(m[1]); err == nil && n > pageCount {
			pageCount = n
		}
	}
	if pageCount <= 0 {
		pageCount = len(rePDFPageLeaf.FindAllStringIndex(rawStr, -1))
	}
	if pageCount <= 0 {
		pageCount = 1
	}

	title := defaultTitleFromPath(filePath)
	if m := rePDFTitle.FindStringSubmatch(rawStr); len(m) == 2 {
		if t := strings.TrimSpace(unescapePDFString(m[1])); t != "" && isMostlyPrintable(t) {
			title = t
		}
	}
	author := "Không rõ tác giả"
	if m := rePDFAuthor.FindStringSubmatch(rawStr); len(m) == 2 {
		if a := strings.TrimSpace(unescapePDFString(m[1])); a != "" && isMostlyPrintable(a) {
			author = a
		}
	}

	meta := &epub.BookMetadata{
		Hash:         hash,
		Title:        title,
		Author:       author,
		Language:     "vi",
		FileSize:     size,
		ChapterCount: pageCount,
		TotalPages:   pageCount,
		Spine:        make([]epub.SpineItem, 0, pageCount),
		TOC:          make([]epub.TOCItem, 0, min(pageCount, 100)),
	}
	for i := 0; i < pageCount; i++ {
		label := fmt.Sprintf("Trang %d", i+1)
		meta.Spine = append(meta.Spine, epub.SpineItem{
			Index:     i,
			ID:        fmt.Sprintf("pdf-p-%d", i+1),
			Href:      fmt.Sprintf("page-%d", i+1),
			Title:     label,
			CharCount: 1,
			StartPage: i + 1,
			PageCount: 1,
		})
	}
	return meta, nil
}

func readPDFPlaceholderChapter(meta *epub.BookMetadata, chapterIndex int) *epub.ChapterContent {
	if chapterIndex < 0 || chapterIndex >= len(meta.Spine) {
		chapterIndex = 0
	}
	sp := meta.Spine[chapterIndex]
	return &epub.ChapterContent{
		BookHash:     meta.Hash,
		ChapterIndex: chapterIndex,
		ChapterHref:  sp.Href,
		ChapterTitle: sp.Title,
		BodyHTML:     "",
		PlainText:    "",
		StartPage:    sp.StartPage,
		PageCount:    1,
		TotalPages:   meta.TotalPages,
	}
}

func unescapePDFString(s string) string {
	r := strings.NewReplacer(`\(`, "(", `\)`, ")", `\\`, `\`, `\n`, " ", `\r`, " ")
	return r.Replace(s)
}

func isMostlyPrintable(s string) bool {
	if len(s) == 0 {
		return false
	}
	bad := 0
	for _, r := range s {
		if r < 0x20 || r == 0xFFFD {
			bad++
		}
	}
	return bad*4 < len(s)
}
