package formats

import (
	"fmt"
	"path/filepath"
	"strings"

	"PhoenixReader/internal/epub"
)

const charsPerPage = 1600

// SupportedExtensions lists all supported ebook and document file extensions.
var SupportedExtensions = []string{
	".epub", ".txt", ".md", ".markdown",
	".docx", ".doc", ".cbz",
	".mobi", ".azw3", ".azw", ".prc",
	".pdf",
}

// FormatFromPath returns the canonical format identifier for a file path, or "" if unsupported.
func FormatFromPath(filePath string) string {
	switch strings.ToLower(filepath.Ext(filePath)) {
	case ".epub":
		return "epub"
	case ".txt":
		return "txt"
	case ".md", ".markdown":
		return "md"
	case ".docx":
		return "docx"
	case ".doc":
		return "doc"
	case ".cbz":
		return "cbz"
	case ".mobi", ".prc":
		return "mobi"
	case ".azw3", ".azw":
		return "azw3"
	case ".pdf":
		return "pdf"
	default:
		return ""
	}
}

// IsSupported reports whether filePath has a supported ebook/document extension.
func IsSupported(filePath string) bool {
	return FormatFromPath(filePath) != ""
}

// FileExtForFormat returns the normalized file extension (including leading dot) for storage.
func FileExtForFormat(format string) string {
	switch strings.ToLower(format) {
	case "txt":
		return ".txt"
	case "md":
		return ".md"
	case "docx":
		return ".docx"
	case "doc":
		return ".doc"
	case "cbz":
		return ".cbz"
	case "mobi":
		return ".mobi"
	case "azw3":
		return ".azw3"
	case "pdf":
		return ".pdf"
	default:
		return ".epub"
	}
}

// ParseBook dispatches metadata, TOC, and spine extraction to the matching format parser.
func ParseBook(filePath, format string) (*epub.BookMetadata, error) {
	if format == "" {
		format = FormatFromPath(filePath)
	}
	switch format {
	case "epub":
		return epub.ParseBook(filePath)
	case "txt":
		return parseTXT(filePath)
	case "md":
		return parseMarkdown(filePath)
	case "docx":
		return parseDOCX(filePath)
	case "doc":
		return parseLegacyDOC(filePath)
	case "cbz":
		return parseCBZ(filePath)
	case "mobi", "azw3":
		return parseMOBI(filePath)
	case "pdf":
		return parsePDF(filePath)
	default:
		return nil, fmt.Errorf("định dạng không được hỗ trợ: %s", format)
	}
}

// ReadChapter loads a specific chapter's HTML & plain text for reflowable/image formats.
func ReadChapter(filePath, format string, meta *epub.BookMetadata, chapterIndex int) (*epub.ChapterContent, error) {
	if format == "" {
		format = FormatFromPath(filePath)
	}
	switch format {
	case "epub":
		return epub.ReadChapter(filePath, meta, chapterIndex)
	case "txt":
		return readTXTChapter(filePath, meta, chapterIndex)
	case "md":
		return readMarkdownChapter(filePath, meta, chapterIndex)
	case "docx":
		return readDOCXChapter(filePath, meta, chapterIndex)
	case "doc":
		return readLegacyDOCChapter(filePath, meta, chapterIndex)
	case "cbz":
		return readCBZChapter(filePath, meta, chapterIndex)
	case "mobi", "azw3":
		return readMOBIChapter(filePath, meta, chapterIndex)
	case "pdf":
		return readPDFPlaceholderChapter(meta, chapterIndex), nil
	default:
		return nil, fmt.Errorf("định dạng không được hỗ trợ: %s", format)
	}
}

// ReadResource serves embedded images/assets inside archive-based formats (EPUB, DOCX, CBZ, MOBI).
func ReadResource(filePath, format, resourcePath string) ([]byte, string, error) {
	if format == "" {
		format = FormatFromPath(filePath)
	}
	switch format {
	case "epub", "docx", "cbz":
		return epub.ReadResource(filePath, resourcePath)
	case "mobi", "azw3":
		return readMOBIResource(filePath, resourcePath)
	default:
		return nil, "", fmt.Errorf("resource not supported for format %s", format)
	}
}

// SearchInBook searches across all chapters for a case-insensitive query.
func SearchInBook(filePath, format string, meta *epub.BookMetadata, query string, maxResults int) ([]epub.SearchHit, error) {
	if format == "" {
		format = FormatFromPath(filePath)
	}
	if format == "epub" {
		return epub.SearchInBook(filePath, meta, query, maxResults)
	}
	if format == "cbz" || format == "pdf" {
		return nil, nil
	}

	q := strings.TrimSpace(query)
	if q == "" {
		return nil, nil
	}
	if maxResults <= 0 {
		maxResults = 100
	}
	qLower := []rune(strings.ToLower(q))
	qLen := len(qLower)
	var hits []epub.SearchHit

	for _, sp := range meta.Spine {
		if len(hits) >= maxResults {
			break
		}
		ch, err := ReadChapter(filePath, format, meta, sp.Index)
		if err != nil {
			continue
		}
		plainRunes := []rune(ch.PlainText)
		lowerRunes := []rune(strings.ToLower(ch.PlainText))
		for i := 0; i <= len(lowerRunes)-qLen; i++ {
			matched := true
			for j := 0; j < qLen; j++ {
				if lowerRunes[i+j] != qLower[j] {
					matched = false
					break
				}
			}
			if !matched {
				continue
			}
			preStart := max(0, i-36)
			sufEnd := min(len(plainRunes), i+qLen+36)
			pageOffset := 0
			if sp.CharCount > 0 {
				pageOffset = (i * sp.PageCount) / sp.CharCount
			}
			hits = append(hits, epub.SearchHit{
				ChapterIndex: sp.Index,
				ChapterHref:  sp.Href,
				ChapterTitle: sp.Title,
				CharOffset:   i,
				Prefix:       string(plainRunes[preStart:i]),
				Match:        string(plainRunes[i : i+qLen]),
				Suffix:       string(plainRunes[i+qLen : sufEnd]),
				PageEstimate: sp.StartPage + min(pageOffset, max(0, sp.PageCount-1)),
			})
			if len(hits) >= maxResults {
				break
			}
			i += qLen - 1
		}
	}
	return hits, nil
}

// sectionChunk is a shared helper structure for chapterized formats.
type sectionChunk struct {
	Title     string
	BodyHTML  string
	PlainText string
}

func buildMetadataFromSections(hash, title, author, lang string, size int64, sections []sectionChunk) *epub.BookMetadata {
	if len(sections) == 0 {
		sections = []sectionChunk{{Title: title, BodyHTML: "<p>(Tệp trống)</p>", PlainText: ""}}
	}
	if author == "" {
		author = "Không rõ tác giả"
	}
	if lang == "" {
		lang = "vi"
	}

	meta := &epub.BookMetadata{
		Hash:         hash,
		Title:        title,
		Author:       author,
		Language:     lang,
		FileSize:     size,
		ChapterCount: len(sections),
		Spine:        make([]epub.SpineItem, 0, len(sections)),
		TOC:          make([]epub.TOCItem, 0, len(sections)),
	}

	runningPage := 1
	totalChars := 0
	for i, sec := range sections {
		charCount := len([]rune(sec.PlainText))
		pageCount := max(1, (charCount+charsPerPage-1)/charsPerPage)
		href := fmt.Sprintf("section-%d.html", i+1)
		meta.Spine = append(meta.Spine, epub.SpineItem{
			Index:     i,
			ID:        fmt.Sprintf("sec-%d", i+1),
			Href:      href,
			Title:     sec.Title,
			CharCount: charCount,
			StartPage: runningPage,
			PageCount: pageCount,
		})
		meta.TOC = append(meta.TOC, epub.TOCItem{
			ID:           fmt.Sprintf("toc-%d", i+1),
			Title:        sec.Title,
			Href:         href,
			Level:        0,
			ChapterIndex: i,
			StartPage:    runningPage,
		})
		runningPage += pageCount
		totalChars += charCount
	}
	meta.TotalPages = max(1, runningPage-1)
	meta.TotalChars = totalChars
	return meta
}

func chapterContentFromSection(meta *epub.BookMetadata, chapterIndex int, sec sectionChunk) (*epub.ChapterContent, error) {
	if chapterIndex < 0 || chapterIndex >= len(meta.Spine) {
		return nil, fmt.Errorf("chapter index %d out of range", chapterIndex)
	}
	sp := meta.Spine[chapterIndex]
	return &epub.ChapterContent{
		BookHash:     meta.Hash,
		ChapterIndex: chapterIndex,
		ChapterHref:  sp.Href,
		ChapterTitle: sp.Title,
		BodyHTML:     sec.BodyHTML,
		PlainText:    sec.PlainText,
		CharCount:    len([]rune(sec.PlainText)),
		StartPage:    sp.StartPage,
		PageCount:    sp.PageCount,
		TotalPages:   meta.TotalPages,
	}, nil
}

func defaultTitleFromPath(filePath string) string {
	base := filepath.Base(filePath)
	return strings.TrimSuffix(base, filepath.Ext(base))
}
