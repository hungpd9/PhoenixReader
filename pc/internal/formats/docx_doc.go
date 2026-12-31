package formats

import (
	"archive/zip"
	"bytes"
	"encoding/binary"
	"encoding/xml"
	"fmt"
	"html"
	"io"
	"os"
	"path"
	"strings"
	"unicode"
	"unicode/utf16"

	"PhoenixReader/internal/epub"
)

// --- DOCX (OOXML ZIP) Parser ---

type docxCoreProps struct {
	Title       string `xml:"title"`
	Creator     string `xml:"creator"`
	Subject     string `xml:"subject"`
	Description string `xml:"description"`
	Language    string `xml:"language"`
	Created     string `xml:"created"`
}

type docxRels struct {
	Relationships []struct {
		ID     string `xml:"Id,attr"`
		Target string `xml:"Target,attr"`
		Type   string `xml:"Type,attr"`
	} `xml:"Relationship"`
}

type docxBlock struct {
	isHeading    bool
	headingLevel int
	htmlContent  string
	plainText    string
}

func extractDOCXData(filePath, bookHash string) (*docxCoreProps, []sectionChunk, error) {
	zr, err := zip.OpenReader(filePath)
	if err != nil {
		return nil, nil, fmt.Errorf("open docx zip: %w", err)
	}
	defer zr.Close()

	files := make(map[string]*zip.File, len(zr.File))
	for _, f := range zr.File {
		files[strings.ToLower(strings.ReplaceAll(f.Name, "\\", "/"))] = f
	}

	readEntry := func(name string) ([]byte, error) {
		f, ok := files[strings.ToLower(name)]
		if !ok {
			return nil, os.ErrNotExist
		}
		rc, err := f.Open()
		if err != nil {
			return nil, err
		}
		defer rc.Close()
		return io.ReadAll(rc)
	}

	var core docxCoreProps
	if rawCore, err := readEntry("docProps/core.xml"); err == nil {
		_ = xml.Unmarshal(rawCore, &core)
	}

	// Map image relationship IDs to word/media/... paths
	relTargets := make(map[string]string)
	if rawRels, err := readEntry("word/_rels/document.xml.rels"); err == nil {
		var rels docxRels
		if xml.Unmarshal(rawRels, &rels) == nil {
			for _, r := range rels.Relationships {
				if strings.Contains(strings.ToLower(r.Type), "image") {
					target := strings.TrimPrefix(path.Clean("/word/"+r.Target), "/")
					relTargets[r.ID] = target
				}
			}
		}
	}

	docXML, err := readEntry("word/document.xml")
	if err != nil {
		return nil, nil, fmt.Errorf("word/document.xml not found in docx")
	}

	blocks := parseWordDocumentXML(docXML, bookHash, relTargets)
	fallbackTitle := strings.TrimSpace(core.Title)
	if fallbackTitle == "" {
		fallbackTitle = defaultTitleFromPath(filePath)
	}
	sections := groupDOCXBlocksIntoSections(blocks, fallbackTitle)
	return &core, sections, nil
}

func parseWordDocumentXML(raw []byte, bookHash string, relTargets map[string]string) []docxBlock {
	dec := xml.NewDecoder(bytes.NewReader(raw))
	var blocks []docxBlock

	inP := false
	inR := false
	inRPr := false
	inT := false
	bold := false
	italic := false
	pStyle := ""

	var pHTML strings.Builder
	var pPlain strings.Builder

	flushParagraph := func() {
		plain := strings.TrimSpace(pPlain.String())
		body := strings.TrimSpace(pHTML.String())
		if plain == "" && !strings.Contains(body, "<img") {
			return
		}
		level := headingLevelFromStyle(pStyle)
		if level > 0 {
			tag := fmt.Sprintf("h%d", min(4, level))
			blocks = append(blocks, docxBlock{
				isHeading:    true,
				headingLevel: level,
				htmlContent:  fmt.Sprintf("<%s>%s</%s>\n", tag, body, tag),
				plainText:    plain,
			})
		} else {
			blocks = append(blocks, docxBlock{
				htmlContent: fmt.Sprintf("<p>%s</p>\n", body),
				plainText:   plain,
			})
		}
	}

	for {
		tok, err := dec.Token()
		if err != nil {
			break
		}
		switch t := tok.(type) {
		case xml.StartElement:
			name := t.Name.Local
			switch name {
			case "p":
				inP = true
				pStyle = ""
				pHTML.Reset()
				pPlain.Reset()
			case "pStyle":
				if inP {
					for _, a := range t.Attr {
						if a.Name.Local == "val" {
							pStyle = a.Value
						}
					}
				}
			case "r":
				if inP {
					inR = true
					bold = false
					italic = false
				}
			case "rPr":
				if inR {
					inRPr = true
				}
			case "b":
				if inRPr {
					bold = true
					for _, a := range t.Attr {
						if a.Name.Local == "val" && (a.Value == "0" || a.Value == "false") {
							bold = false
						}
					}
				}
			case "i":
				if inRPr {
					italic = true
					for _, a := range t.Attr {
						if a.Name.Local == "val" && (a.Value == "0" || a.Value == "false") {
							italic = false
						}
					}
				}
			case "t":
				if inR {
					inT = true
				}
			case "br":
				if inR {
					pHTML.WriteString("<br/>")
					pPlain.WriteByte(' ')
				}
			case "tab":
				if inR {
					pHTML.WriteString("&emsp;")
					pPlain.WriteByte(' ')
				}
			case "blip":
				if inP && bookHash != "" {
					for _, a := range t.Attr {
						if a.Name.Local == "embed" {
							if target, ok := relTargets[a.Value]; ok {
								fmt.Fprintf(&pHTML, `<img src="/epub/%s/%s" alt=""/>`, bookHash, target)
							}
						}
					}
				}
			}
		case xml.CharData:
			if inT {
				s := string(t)
				escaped := html.EscapeString(s)
				if bold && italic {
					fmt.Fprintf(&pHTML, "<strong><em>%s</em></strong>", escaped)
				} else if bold {
					fmt.Fprintf(&pHTML, "<strong>%s</strong>", escaped)
				} else if italic {
					fmt.Fprintf(&pHTML, "<em>%s</em>", escaped)
				} else {
					pHTML.WriteString(escaped)
				}
				pPlain.WriteString(s)
			}
		case xml.EndElement:
			switch t.Name.Local {
			case "t":
				inT = false
			case "rPr":
				inRPr = false
			case "r":
				inR = false
			case "p":
				if inP {
					flushParagraph()
					inP = false
				}
			}
		}
	}
	return blocks
}

func headingLevelFromStyle(style string) int {
	s := strings.ToLower(strings.TrimSpace(style))
	switch {
	case s == "title" || s == "heading1" || s == "heading 1" || s == "1":
		return 1
	case s == "heading2" || s == "heading 2" || s == "2":
		return 2
	case s == "heading3" || s == "heading 3" || s == "3":
		return 3
	case s == "heading4" || s == "heading 4" || s == "4":
		return 4
	default:
		return 0
	}
}

func groupDOCXBlocksIntoSections(blocks []docxBlock, fallbackTitle string) []sectionChunk {
	var sections []sectionChunk
	var curTitle string
	var curHTML strings.Builder
	var curPlain strings.Builder

	flush := func() {
		if curHTML.Len() == 0 {
			return
		}
		t := curTitle
		if t == "" {
			t = fallbackTitle
		}
		sections = append(sections, sectionChunk{
			Title:     t,
			BodyHTML:  curHTML.String(),
			PlainText: strings.TrimSpace(curPlain.String()),
		})
		curHTML.Reset()
		curPlain.Reset()
	}

	for _, b := range blocks {
		if b.isHeading && b.headingLevel <= 2 && curHTML.Len() > 0 {
			flush()
			curTitle = b.plainText
		} else if curTitle == "" && b.isHeading {
			curTitle = b.plainText
		}
		curHTML.WriteString(b.htmlContent)
		if b.plainText != "" {
			curPlain.WriteString(b.plainText)
			curPlain.WriteByte(' ')
		}
		// Chunk very long heading-less documents every ~22,000 chars
		if curPlain.Len() > 22000 && !b.isHeading {
			if curTitle == "" {
				curTitle = fmt.Sprintf("%s — Phần %d", fallbackTitle, len(sections)+1)
			}
			flush()
			curTitle = ""
		}
	}
	flush()
	return sections
}

func parseDOCX(filePath string) (*epub.BookMetadata, error) {
	hash, size, err := epub.ComputeFileHash(filePath)
	if err != nil {
		return nil, err
	}
	core, sections, err := extractDOCXData(filePath, hash)
	if err != nil {
		return nil, err
	}
	title := strings.TrimSpace(core.Title)
	if title == "" {
		title = defaultTitleFromPath(filePath)
	}
	meta := buildMetadataFromSections(hash, title, strings.TrimSpace(core.Creator), strings.TrimSpace(core.Language), size, sections)
	meta.Description = strings.TrimSpace(core.Description)
	meta.PublishedAt = strings.TrimSpace(core.Created)
	if subj := strings.TrimSpace(core.Subject); subj != "" {
		meta.Subjects = []string{subj}
	}
	return meta, nil
}

func readDOCXChapter(filePath string, meta *epub.BookMetadata, chapterIndex int) (*epub.ChapterContent, error) {
	_, sections, err := extractDOCXData(filePath, meta.Hash)
	if err != nil {
		return nil, err
	}
	if chapterIndex < 0 || chapterIndex >= len(sections) {
		return nil, fmt.Errorf("chapter %d out of range", chapterIndex)
	}
	return chapterContentFromSection(meta, chapterIndex, sections[chapterIndex])
}

// --- Legacy Word 97-2003 (.doc) Basic Text Extractor ---

func extractLegacyDOCText(raw []byte) string {
	// Extract readable UTF-16LE runs (Word 97-2003 stores Unicode paragraphs as UTF-16LE)
	var lines []string
	var cur []uint16

	flush := func() {
		if len(cur) < 6 {
			cur = cur[:0]
			return
		}
		s := strings.TrimSpace(string(utf16.Decode(cur)))
		cur = cur[:0]
		if len([]rune(s)) < 6 {
			return
		}
		// Filter out binary metadata noise (require majority letters/spaces)
		letters := 0
		for _, r := range s {
			if unicode.IsLetter(r) || unicode.IsSpace(r) || unicode.IsDigit(r) || strings.ContainsRune(".,!?;:\"'()-–—", r) {
				letters++
			}
		}
		if float64(letters)/float64(len([]rune(s))) >= 0.85 {
			lines = append(lines, s)
		}
	}

	for i := 0; i+1 < len(raw); i += 2 {
		code := binary.LittleEndian.Uint16(raw[i:])
		if code == 0x000D || code == 0x000A {
			flush()
			continue
		}
		r := rune(code)
		if (r >= 0x20 && r <= 0x7E) || (r >= 0x00A0 && r <= 0x1EFF) || (r >= 0x2000 && r <= 0x206F) {
			cur = append(cur, code)
		} else {
			flush()
		}
	}
	flush()
	return strings.Join(lines, "\n")
}

func parseLegacyDOC(filePath string) (*epub.BookMetadata, error) {
	hash, size, err := epub.ComputeFileHash(filePath)
	if err != nil {
		return nil, err
	}
	raw, err := os.ReadFile(filePath)
	if err != nil {
		return nil, err
	}
	title := defaultTitleFromPath(filePath)
	extracted := extractLegacyDOCText(raw)
	if strings.TrimSpace(extracted) == "" {
		return nil, fmt.Errorf("không trích xuất được văn bản từ file .doc cũ (hãy chuyển sang .docx hoặc .epub)")
	}
	sections := splitTXTSections(extracted, title)
	return buildMetadataFromSections(hash, title, "", "vi", size, sections), nil
}

func readLegacyDOCChapter(filePath string, meta *epub.BookMetadata, chapterIndex int) (*epub.ChapterContent, error) {
	raw, err := os.ReadFile(filePath)
	if err != nil {
		return nil, err
	}
	sections := splitTXTSections(extractLegacyDOCText(raw), meta.Title)
	if chapterIndex < 0 || chapterIndex >= len(sections) {
		return nil, fmt.Errorf("chapter %d out of range", chapterIndex)
	}
	return chapterContentFromSection(meta, chapterIndex, sections[chapterIndex])
}
