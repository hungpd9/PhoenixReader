package formats

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"html"
	"os"
	"regexp"
	"strings"
	"unicode/utf16"
	"unicode/utf8"

	"PhoenixReader/internal/epub"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/extension"
)

var (
	reTXTChapter = regexp.MustCompile(`(?i)^\s*((?:chương|hồi|quyển|phần|tiết|chapter|part|book)\s+[\dIVXLCDM]+[^\r\n]{0,80})\s*$`)
	reMDHeading  = regexp.MustCompile(`(?m)^(#{1,2})\s+(.+?)\s*$`)
)

// decodeTextBytes handles UTF-8 BOM, UTF-16LE, UTF-16BE, and plain UTF-8 cleanly.
func decodeTextBytes(raw []byte) string {
	if len(raw) >= 3 && raw[0] == 0xEF && raw[1] == 0xBB && raw[2] == 0xBF {
		return string(raw[3:])
	}
	if len(raw) >= 2 && raw[0] == 0xFF && raw[1] == 0xFE {
		u16 := make([]uint16, (len(raw)-2)/2)
		for i := range u16 {
			u16[i] = binary.LittleEndian.Uint16(raw[2+i*2:])
		}
		return string(utf16.Decode(u16))
	}
	if len(raw) >= 2 && raw[0] == 0xFE && raw[1] == 0xFF {
		u16 := make([]uint16, (len(raw)-2)/2)
		for i := range u16 {
			u16[i] = binary.BigEndian.Uint16(raw[2+i*2:])
		}
		return string(utf16.Decode(u16))
	}
	if utf8.Valid(raw) {
		return string(raw)
	}
	// Lossless fallback for single-byte legacy encodings
	var b strings.Builder
	b.Grow(len(raw))
	for _, c := range raw {
		b.WriteRune(rune(c))
	}
	return b.String()
}

func splitTXTSections(rawText, fallbackTitle string) []sectionChunk {
	text := strings.ReplaceAll(rawText, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	lines := strings.Split(text, "\n")

	type rawSec struct {
		title string
		lines []string
	}
	var rawSections []rawSec
	var cur *rawSec

	for _, line := range lines {
		if m := reTXTChapter.FindStringSubmatch(line); len(m) == 2 {
			if cur != nil {
				rawSections = append(rawSections, *cur)
			}
			cur = &rawSec{title: strings.TrimSpace(m[1])}
			continue
		}
		if cur == nil {
			if strings.TrimSpace(line) == "" {
				continue
			}
			cur = &rawSec{title: fallbackTitle}
		}
		cur.lines = append(cur.lines, line)
	}
	if cur != nil {
		rawSections = append(rawSections, *cur)
	}

	// If no chapter markers were found and the file is large, split into ~22k-char chunks
	if len(rawSections) == 1 && len([]rune(text)) > 26000 {
		return chunkLinesIntoSections(lines, fallbackTitle, 22000)
	}

	out := make([]sectionChunk, 0, len(rawSections))
	for _, rs := range rawSections {
		bodyHTML, plain := linesToHTML(rs.title, rs.lines)
		out = append(out, sectionChunk{
			Title:     rs.title,
			BodyHTML:  bodyHTML,
			PlainText: plain,
		})
	}
	return out
}

func chunkLinesIntoSections(lines []string, baseTitle string, maxRunes int) []sectionChunk {
	var out []sectionChunk
	var buf []string
	count := 0
	part := 1

	flush := func() {
		if len(buf) == 0 {
			return
		}
		title := fmt.Sprintf("%s — Phần %d", baseTitle, part)
		if part == 1 && count < maxRunes {
			title = baseTitle
		}
		bodyHTML, plain := linesToHTML(title, buf)
		out = append(out, sectionChunk{Title: title, BodyHTML: bodyHTML, PlainText: plain})
		buf = nil
		count = 0
		part++
	}

	for _, line := range lines {
		buf = append(buf, line)
		count += len([]rune(line)) + 1
		if count >= maxRunes && strings.TrimSpace(line) == "" {
			flush()
		}
	}
	flush()
	return out
}

func linesToHTML(heading string, lines []string) (string, string) {
	var hb strings.Builder
	var pb strings.Builder
	if heading != "" {
		fmt.Fprintf(&hb, "<h1>%s</h1>\n", html.EscapeString(heading))
		pb.WriteString(heading)
		pb.WriteByte(' ')
	}
	for _, line := range lines {
		t := strings.TrimSpace(line)
		if t == "" {
			continue
		}
		fmt.Fprintf(&hb, "<p>%s</p>\n", html.EscapeString(t))
		pb.WriteString(t)
		pb.WriteByte(' ')
	}
	return hb.String(), strings.TrimSpace(pb.String())
}

func parseTXT(filePath string) (*epub.BookMetadata, error) {
	hash, size, err := epub.ComputeFileHash(filePath)
	if err != nil {
		return nil, err
	}
	raw, err := os.ReadFile(filePath)
	if err != nil {
		return nil, err
	}
	title := defaultTitleFromPath(filePath)
	sections := splitTXTSections(decodeTextBytes(raw), title)
	return buildMetadataFromSections(hash, title, "", "vi", size, sections), nil
}

func readTXTChapter(filePath string, meta *epub.BookMetadata, chapterIndex int) (*epub.ChapterContent, error) {
	raw, err := os.ReadFile(filePath)
	if err != nil {
		return nil, err
	}
	sections := splitTXTSections(decodeTextBytes(raw), meta.Title)
	if chapterIndex < 0 || chapterIndex >= len(sections) {
		return nil, fmt.Errorf("chapter %d out of range", chapterIndex)
	}
	return chapterContentFromSection(meta, chapterIndex, sections[chapterIndex])
}

// --- Markdown (.md) ---

var mdEngine = goldmark.New(
	goldmark.WithExtensions(extension.GFM),
)

func splitMarkdownSections(rawText, fallbackTitle string) []sectionChunk {
	text := strings.ReplaceAll(rawText, "\r\n", "\n")
	locs := reMDHeading.FindAllStringSubmatchIndex(text, -1)

	renderChunk := func(title, mdSrc string) sectionChunk {
		var buf bytes.Buffer
		_ = mdEngine.Convert([]byte(mdSrc), &buf)
		bodyHTML := buf.String()
		return sectionChunk{
			Title:     title,
			BodyHTML:  bodyHTML,
			PlainText: epub.ExtractPlainText(bodyHTML),
		}
	}

	if len(locs) <= 1 {
		title := fallbackTitle
		if len(locs) == 1 {
			title = strings.TrimSpace(text[locs[0][4]:locs[0][5]])
		}
		return []sectionChunk{renderChunk(title, text)}
	}

	var out []sectionChunk
	if locs[0][0] > 0 {
		intro := strings.TrimSpace(text[:locs[0][0]])
		if intro != "" {
			out = append(out, renderChunk("Mở đầu", intro))
		}
	}
	for i, loc := range locs {
		start := loc[0]
		end := len(text)
		if i+1 < len(locs) {
			end = locs[i+1][0]
		}
		heading := strings.TrimSpace(text[loc[4]:loc[5]])
		if heading == "" {
			heading = fmt.Sprintf("Mục %d", i+1)
		}
		out = append(out, renderChunk(heading, text[start:end]))
	}
	return out
}

func parseMarkdown(filePath string) (*epub.BookMetadata, error) {
	hash, size, err := epub.ComputeFileHash(filePath)
	if err != nil {
		return nil, err
	}
	raw, err := os.ReadFile(filePath)
	if err != nil {
		return nil, err
	}
	title := defaultTitleFromPath(filePath)
	sections := splitMarkdownSections(decodeTextBytes(raw), title)
	if len(sections) > 0 && sections[0].Title != "" && sections[0].Title != "Mở đầu" {
		title = sections[0].Title
	}
	return buildMetadataFromSections(hash, title, "", "vi", size, sections), nil
}

func readMarkdownChapter(filePath string, meta *epub.BookMetadata, chapterIndex int) (*epub.ChapterContent, error) {
	raw, err := os.ReadFile(filePath)
	if err != nil {
		return nil, err
	}
	sections := splitMarkdownSections(decodeTextBytes(raw), meta.Title)
	if chapterIndex < 0 || chapterIndex >= len(sections) {
		return nil, fmt.Errorf("chapter %d out of range", chapterIndex)
	}
	return chapterContentFromSection(meta, chapterIndex, sections[chapterIndex])
}
