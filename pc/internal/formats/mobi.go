package formats

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"

	"PhoenixReader/internal/epub"
)

// Pure-Go DRM-free MOBI / AZW3 (PalmDOC + MOBI + EXTH) parser.

type mobiParsed struct {
	Title       string
	Author      string
	Publisher   string
	Description string
	Language    string
	CoverData   []byte
	CoverExt    string
	HTMLContent string
	Images      [][]byte
}

func parseMOBIFile(filePath string) (*mobiParsed, error) {
	raw, err := os.ReadFile(filePath)
	if err != nil {
		return nil, err
	}
	if len(raw) < 86 {
		return nil, errors.New("file MOBI/AZW3 không hợp lệ (quá ngắn)")
	}

	numRecords := int(binary.BigEndian.Uint16(raw[76:78]))
	if numRecords < 2 || len(raw) < 78+numRecords*8 {
		return nil, errors.New("header PalmDB không hợp lệ")
	}

	offsets := make([]int, numRecords)
	for i := 0; i < numRecords; i++ {
		offsets[i] = int(binary.BigEndian.Uint32(raw[78+i*8 : 82+i*8]))
	}
	recordBytes := func(idx int) []byte {
		if idx < 0 || idx >= numRecords {
			return nil
		}
		start := offsets[idx]
		end := len(raw)
		if idx+1 < numRecords {
			end = offsets[idx+1]
		}
		if start < 0 || start > end || end > len(raw) {
			return nil
		}
		return raw[start:end]
	}

	rec0 := recordBytes(0)
	if len(rec0) < 16 {
		return nil, errors.New("record 0 của MOBI bị lỗi")
	}

	compression := binary.BigEndian.Uint16(rec0[0:2])
	textRecordCount := int(binary.BigEndian.Uint16(rec0[8:10]))
	encryption := binary.BigEndian.Uint16(rec0[12:14])
	if encryption != 0 {
		return nil, errors.New("sách MOBI/AZW3 có khóa DRM — chỉ hỗ trợ file không DRM")
	}

	out := &mobiParsed{
		Title:    strings.TrimRight(string(raw[0:32]), "\x00"),
		Language: "vi",
	}

	firstImageIdx := -1
	coverOffset := -1
	extraFlags := uint32(0)

	// Parse MOBI header if present
	if len(rec0) >= 132 && string(rec0[16:20]) == "MOBI" {
		mobiHeaderLen := int(binary.BigEndian.Uint32(rec0[20:24]))
		fullTitleOff := int(binary.BigEndian.Uint32(rec0[84:88]))
		fullTitleLen := int(binary.BigEndian.Uint32(rec0[88:92]))
		if fullTitleOff > 0 && fullTitleLen > 0 && fullTitleOff+fullTitleLen <= len(rec0) {
			if t := strings.TrimSpace(string(rec0[fullTitleOff : fullTitleOff+fullTitleLen])); t != "" {
				out.Title = t
			}
		}
		if len(rec0) >= 112 {
			firstImageIdx = int(binary.BigEndian.Uint32(rec0[108:112]))
		}
		if len(rec0) >= 244 && mobiHeaderLen >= 228 {
			extraFlags = binary.BigEndian.Uint32(rec0[240:244])
		}

		// Parse EXTH metadata block if flag bit 0x40 is set
		exthFlags := binary.BigEndian.Uint32(rec0[128:132])
		exthStart := 16 + mobiHeaderLen
		if (exthFlags&0x40) != 0 && exthStart+12 <= len(rec0) && string(rec0[exthStart:exthStart+4]) == "EXTH" {
			exthCount := int(binary.BigEndian.Uint32(rec0[exthStart+8 : exthStart+12]))
			pos := exthStart + 12
			for i := 0; i < exthCount && pos+8 <= len(rec0); i++ {
				recType := binary.BigEndian.Uint32(rec0[pos : pos+4])
				recLen := int(binary.BigEndian.Uint32(rec0[pos+4 : pos+8]))
				if recLen < 8 || pos+recLen > len(rec0) {
					break
				}
				val := rec0[pos+8 : pos+recLen]
				switch recType {
				case 100: // Author
					if s := strings.TrimSpace(string(val)); s != "" {
						if out.Author == "" {
							out.Author = s
						} else {
							out.Author += ", " + s
						}
					}
				case 101: // Publisher
					out.Publisher = strings.TrimSpace(string(val))
				case 103: // Description
					out.Description = strings.TrimSpace(string(val))
				case 201: // CoverOffset
					if len(val) == 4 {
						coverOffset = int(binary.BigEndian.Uint32(val))
					}
				case 503: // Updated Title
					if s := strings.TrimSpace(string(val)); s != "" {
						out.Title = s
					}
				case 524: // Language
					if s := strings.TrimSpace(string(val)); s != "" {
						out.Language = s
					}
				}
				pos += recLen
			}
		}
	}

	// Decompress text records
	var textBuf bytes.Buffer
	maxTextRec := min(textRecordCount, numRecords-1)
	for i := 1; i <= maxTextRec; i++ {
		rec := stripMobiTrailingEntries(recordBytes(i), extraFlags)
		switch compression {
		case 1: // Uncompressed
			textBuf.Write(rec)
		case 2: // PalmDOC LZ77
			textBuf.Write(decompressPalmDOC(rec))
		case 17480: // HUFF/CDIC
			return nil, errors.New("file AZW3/MOBI nén HUFF/CDIC chưa hỗ trợ trực tiếp — hãy chuyển sang EPUB bằng Calibre")
		default:
			textBuf.Write(rec)
		}
	}
	out.HTMLContent = textBuf.String()

	// Collect embedded images & extract cover
	if firstImageIdx > 0 && firstImageIdx < numRecords {
		for idx := firstImageIdx; idx < numRecords; idx++ {
			img := recordBytes(idx)
			if ext := detectImageExt(img); ext != "" {
				out.Images = append(out.Images, img)
				if coverOffset >= 0 && idx == firstImageIdx+coverOffset {
					out.CoverData = img
					out.CoverExt = ext
				}
			}
		}
		if len(out.CoverData) == 0 && len(out.Images) > 0 {
			out.CoverData = out.Images[0]
			out.CoverExt = detectImageExt(out.Images[0])
		}
	}

	if strings.TrimSpace(out.Title) == "" {
		out.Title = defaultTitleFromPath(filePath)
	}
	return out, nil
}

func decompressPalmDOC(in []byte) []byte {
	out := make([]byte, 0, len(in)*2)
	for i := 0; i < len(in); {
		b := in[i]
		i++
		switch {
		case b == 0x00 || (b >= 0x09 && b <= 0x7F):
			out = append(out, b)
		case b >= 0x01 && b <= 0x08:
			n := int(b)
			for j := 0; j < n && i < len(in); j++ {
				out = append(out, in[i])
				i++
			}
		case b >= 0x80 && b <= 0xBF:
			if i >= len(in) {
				break
			}
			pair := (uint16(b) << 8) | uint16(in[i])
			i++
			dist := int((pair >> 3) & 0x07FF)
			length := int(pair&0x0007) + 3
			if dist > 0 && dist <= len(out) {
				for j := 0; j < length; j++ {
					out = append(out, out[len(out)-dist])
				}
			}
		default: // 0xC0..0xFF: space + (b ^ 0x80)
			out = append(out, ' ', b^0x80)
		}
	}
	return out
}

func stripMobiTrailingEntries(rec []byte, flags uint32) []byte {
	if flags == 0 || len(rec) == 0 {
		return rec
	}
	// Strip multi-byte trailing flags (bits 1..15)
	for bit := uint32(1); bit < 16; bit++ {
		if (flags & (1 << bit)) != 0 {
			size := readTrailingVarInt(rec)
			if size > 0 && size <= len(rec) {
				rec = rec[:len(rec)-size]
			}
		}
	}
	// Strip multibyte overlap byte (bit 0)
	if (flags&1) != 0 && len(rec) > 0 {
		n := int(rec[len(rec)-1]&0x03) + 1
		if n <= len(rec) {
			rec = rec[:len(rec)-n]
		}
	}
	return rec
}

func readTrailingVarInt(b []byte) int {
	val := 0
	shift := 0
	for i := len(b) - 1; i >= 0 && shift < 28; i-- {
		v := b[i]
		val |= int(v&0x7F) << shift
		shift += 7
		if (v & 0x80) != 0 {
			break
		}
	}
	return val
}

func detectImageExt(b []byte) string {
	if len(b) < 8 {
		return ""
	}
	if b[0] == 0xFF && b[1] == 0xD8 && b[2] == 0xFF {
		return ".jpg"
	}
	if bytes.Equal(b[:4], []byte{0x89, 'P', 'N', 'G'}) {
		return ".png"
	}
	if bytes.Equal(b[:4], []byte("GIF8")) {
		return ".gif"
	}
	if len(b) >= 12 && bytes.Equal(b[:4], []byte("RIFF")) && bytes.Equal(b[8:12], []byte("WEBP")) {
		return ".webp"
	}
	return ""
}

var (
	reMobiPagebreak = regexp.MustCompile(`(?i)<mbp:pagebreak\s*/?>`)
	reMobiRecIndex  = regexp.MustCompile(`(?i)recindex=["']?(\d+)["']?`)
	reHTMLHeading   = regexp.MustCompile(`(?is)<h[1-3][^>]*>(.*?)</h[1-3]>`)
)

func splitMOBISections(rawHTML, bookHash, fallbackTitle string) []sectionChunk {
	body := epub.ExtractBodyHTML(rawHTML)
	// Rewrite recindex="00001" into /epub/{hash}/img-1
	body = reMobiRecIndex.ReplaceAllStringFunc(body, func(m string) string {
		sub := reMobiRecIndex.FindStringSubmatch(m)
		if len(sub) != 2 {
			return m
		}
		n, _ := strconv.Atoi(sub[1])
		return fmt.Sprintf(`src="/epub/%s/img-%d"`, bookHash, n)
	})

	parts := reMobiPagebreak.Split(body, -1)
	var out []sectionChunk
	for _, p := range parts {
		trimmed := strings.TrimSpace(p)
		plain := epub.ExtractPlainText(trimmed)
		if plain == "" && !strings.Contains(trimmed, "<img") {
			continue
		}
		title := fmt.Sprintf("Chương %d", len(out)+1)
		if hm := reHTMLHeading.FindStringSubmatch(trimmed); len(hm) == 2 {
			if ht := strings.TrimSpace(epub.ExtractPlainText(hm[1])); ht != "" {
				title = ht
			}
		} else if len(out) == 0 && fallbackTitle != "" {
			title = fallbackTitle
		}
		out = append(out, sectionChunk{
			Title:     title,
			BodyHTML:  trimmed,
			PlainText: plain,
		})
	}
	if len(out) == 0 {
		out = append(out, sectionChunk{
			Title:     fallbackTitle,
			BodyHTML:  body,
			PlainText: epub.ExtractPlainText(body),
		})
	}
	return out
}

func parseMOBI(filePath string) (*epub.BookMetadata, error) {
	hash, size, err := epub.ComputeFileHash(filePath)
	if err != nil {
		return nil, err
	}
	parsed, err := parseMOBIFile(filePath)
	if err != nil {
		return nil, err
	}
	sections := splitMOBISections(parsed.HTMLContent, hash, parsed.Title)
	meta := buildMetadataFromSections(hash, parsed.Title, parsed.Author, parsed.Language, size, sections)
	meta.Publisher = parsed.Publisher
	meta.Description = parsed.Description
	meta.CoverData = parsed.CoverData
	meta.CoverExt = parsed.CoverExt
	return meta, nil
}

func readMOBIChapter(filePath string, meta *epub.BookMetadata, chapterIndex int) (*epub.ChapterContent, error) {
	parsed, err := parseMOBIFile(filePath)
	if err != nil {
		return nil, err
	}
	sections := splitMOBISections(parsed.HTMLContent, meta.Hash, meta.Title)
	if chapterIndex < 0 || chapterIndex >= len(sections) {
		return nil, fmt.Errorf("chapter %d out of range", chapterIndex)
	}
	return chapterContentFromSection(meta, chapterIndex, sections[chapterIndex])
}

func readMOBIResource(filePath, resourcePath string) ([]byte, string, error) {
	parsed, err := parseMOBIFile(filePath)
	if err != nil {
		return nil, "", err
	}
	name := strings.TrimPrefix(resourcePath, "img-")
	idx, err := strconv.Atoi(name)
	if err != nil || idx < 1 || idx > len(parsed.Images) {
		return nil, "", os.ErrNotExist
	}
	img := parsed.Images[idx-1]
	ct := "image/jpeg"
	switch detectImageExt(img) {
	case ".png":
		ct = "image/png"
	case ".gif":
		ct = "image/gif"
	case ".webp":
		ct = "image/webp"
	}
	return img, ct, nil
}
