package formats

import (
	"archive/zip"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseTXTMarkdownDOCXCBZAndPDF(t *testing.T) {
	dir := t.TempDir()

	// 1. TXT with Vietnamese chapters
	txtPath := filepath.Join(dir, "truyen.txt")
	_ = os.WriteFile(txtPath, []byte("Chương 1: Khởi Đầu\nLục Duyên bước vào rừng.\n\nChương 2: Tiến Hóa\nChiến sĩ gen thức tỉnh.\n"), 0o644)
	txtMeta, err := ParseBook(txtPath, "txt")
	if err != nil || txtMeta.ChapterCount != 2 {
		t.Fatalf("TXT parse failed: meta=%+v err=%v", txtMeta, err)
	}
	hits, err := SearchInBook(txtPath, "txt", txtMeta, "lục duyên", 10)
	if err != nil || len(hits) != 1 {
		t.Fatalf("TXT search expected 1 hit, got %d (%v)", len(hits), err)
	}

	// 2. Markdown with headings
	mdPath := filepath.Join(dir, "guide.md")
	_ = os.WriteFile(mdPath, []byte("# Giới Thiệu\nNội dung **Markdown**.\n\n## Chương 2\nĐoạn văn thứ hai.\n"), 0o644)
	mdMeta, err := ParseBook(mdPath, "md")
	if err != nil || mdMeta.ChapterCount != 2 {
		t.Fatalf("Markdown parse failed: meta=%+v err=%v", mdMeta, err)
	}
	mdCh, err := ReadChapter(mdPath, "md", mdMeta, 0)
	if err != nil || !strings.Contains(mdCh.BodyHTML, "<strong>Markdown</strong>") {
		t.Fatalf("Markdown chapter render failed: %+v (%v)", mdCh, err)
	}

	// 3. DOCX
	docxPath := filepath.Join(dir, "sample.docx")
	createMockDOCX(t, docxPath)
	docxMeta, err := ParseBook(docxPath, "docx")
	if err != nil || docxMeta.Title != "Tài Liệu DOCX" || docxMeta.ChapterCount != 2 {
		t.Fatalf("DOCX parse failed: meta=%+v err=%v", docxMeta, err)
	}

	// 4. CBZ with natural page sorting
	cbzPath := filepath.Join(dir, "comic.cbz")
	createMockCBZ(t, cbzPath)
	cbzMeta, err := ParseBook(cbzPath, "cbz")
	if err != nil || cbzMeta.ChapterCount != 3 || cbzMeta.Spine[1].Href != "page2.png" {
		t.Fatalf("CBZ parse failed: meta=%+v err=%v", cbzMeta, err)
	}

	// 5. PDF metadata
	pdfPath := filepath.Join(dir, "doc.pdf")
	_ = os.WriteFile(pdfPath, []byte("%PDF-1.4\n1 0 obj << /Type /Pages /Count 12 >> endobj\n2 0 obj << /Title (Go Handbook) /Author (Rob) >> endobj\n"), 0o644)
	pdfMeta, err := ParseBook(pdfPath, "pdf")
	if err != nil || pdfMeta.Title != "Go Handbook" || pdfMeta.TotalPages != 12 {
		t.Fatalf("PDF parse failed: meta=%+v err=%v", pdfMeta, err)
	}
}

func createMockDOCX(t *testing.T, p string) {
	t.Helper()
	f, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	zw := zip.NewWriter(f)
	add := func(name, content string) {
		w, _ := zw.Create(name)
		_, _ = w.Write([]byte(content))
	}
	add("docProps/core.xml", `<?xml version="1.0"?><cp:coreProperties xmlns:cp="http://schemas.openxmlformats.org/package/2006/metadata/core-properties" xmlns:dc="http://purl.org/dc/elements/1.1/"><dc:title>Tài Liệu DOCX</dc:title><dc:creator>Tác Giả</dc:creator></cp:coreProperties>`)
	add("word/document.xml", `<?xml version="1.0"?><w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body><w:p><w:pPr><w:pStyle w:val="Heading1"/></w:pPr><w:r><w:t>Phần 1</w:t></w:r></w:p><w:p><w:r><w:t>Xin chào DOCX.</w:t></w:r></w:p><w:p><w:pPr><w:pStyle w:val="Heading1"/></w:pPr><w:r><w:t>Phần 2</w:t></w:r></w:p><w:p><w:r><w:t>Nội dung phần hai.</w:t></w:r></w:p></w:body></w:document>`)
	_ = zw.Close()
}

func createMockCBZ(t *testing.T, p string) {
	t.Helper()
	f, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	zw := zip.NewWriter(f)
	for _, name := range []string{"page10.png", "page2.png", "page1.png"} {
		w, _ := zw.Create(name)
		_, _ = w.Write([]byte{0x89, 'P', 'N', 'G', 0x0D, 0x0A, 0x1A, 0x0A})
	}
	_ = zw.Close()
}
