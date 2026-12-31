package epub

import (
	"archive/zip"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func createSampleEPUB(t *testing.T, dir string) string {
	t.Helper()
	p := filepath.Join(dir, "sample.epub")
	f, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()

	zw := zip.NewWriter(f)
	writeEntry := func(name, content string) {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}

	writeEntry("mimetype", "application/epub+zip")
	writeEntry("META-INF/container.xml", `<?xml version="1.0"?>
<container version="1.0" xmlns="urn:oasis:names:tc:opendocument:xmlns:container">
  <rootfiles>
    <rootfile full-path="OEBPS/content.opf" media-type="application/oebps-package+xml"/>
  </rootfiles>
</container>`)

	writeEntry("OEBPS/content.opf", `<?xml version="1.0" encoding="UTF-8"?>
<package xmlns="http://www.idpf.org/2007/opf" version="2.0">
  <metadata xmlns:dc="http://purl.org/dc/elements/1.1/">
    <dc:title>Gen Của Ta Vô Hạn Tiến Hóa</dc:title>
    <dc:creator>Thanh Không Tẩy Vũ</dc:creator>
    <dc:language>vi</dc:language>
    <meta name="cover" content="cover-img"/>
  </metadata>
  <manifest>
    <item id="ncx" href="toc.ncx" media-type="application/x-dtbncx+xml"/>
    <item id="cover-img" href="Images/cover.png" media-type="image/png"/>
    <item id="ch1" href="Text/ch1.xhtml" media-type="application/xhtml+xml"/>
    <item id="ch2" href="Text/ch2.xhtml" media-type="application/xhtml+xml"/>
  </manifest>
  <spine toc="ncx">
    <itemref idref="ch1"/>
    <itemref idref="ch2"/>
  </spine>
</package>`)

	writeEntry("OEBPS/toc.ncx", `<?xml version="1.0" encoding="UTF-8"?>
<ncx xmlns="http://www.daisy.org/z3986/2005/ncx/" version="2005-1">
  <navMap>
    <navPoint id="np1" playOrder="1">
      <navLabel><text>Chương 1: Khởi Đầu</text></navLabel>
      <content src="Text/ch1.xhtml"/>
    </navPoint>
    <navPoint id="np2" playOrder="2">
      <navLabel><text>Chương 2: Thuốc Biến Đổi Gen</text></navLabel>
      <content src="Text/ch2.xhtml"/>
    </navPoint>
  </navMap>
</ncx>`)

	writeEntry("OEBPS/Images/cover.png", "fakepngbytes")
	writeEntry("OEBPS/Text/ch1.xhtml", `<html><body><h1>Chương 1</h1><p>Lục Duyên mở mắt ra nhìn bầu trời đêm.</p><img src="../Images/cover.png"/></body></html>`)
	writeEntry("OEBPS/Text/ch2.xhtml", `<html><body><h1>Chương 2</h1><p>Lần này Lục Duyên lựa chọn rất rõ ràng.</p></body></html>`)

	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestParseReadAndSearchEPUB(t *testing.T) {
	dir := t.TempDir()
	epubPath := createSampleEPUB(t, dir)

	meta, err := ParseBook(epubPath)
	if err != nil {
		t.Fatalf("ParseBook failed: %v", err)
	}
	if len(meta.Hash) != 64 {
		t.Fatalf("expected 64-char sha256 hash, got %q", meta.Hash)
	}
	if meta.Title != "Gen Của Ta Vô Hạn Tiến Hóa" {
		t.Fatalf("unexpected title: %q", meta.Title)
	}
	if meta.Author != "Thanh Không Tẩy Vũ" {
		t.Fatalf("unexpected author: %q", meta.Author)
	}
	if meta.ChapterCount != 2 || len(meta.TOC) != 2 {
		t.Fatalf("expected 2 chapters and 2 toc items, got %d / %d", meta.ChapterCount, len(meta.TOC))
	}
	if string(meta.CoverData) != "fakepngbytes" {
		t.Fatalf("expected cover bytes, got %q", string(meta.CoverData))
	}
	if meta.Spine[1].Title != "Chương 2: Thuốc Biến Đổi Gen" {
		t.Fatalf("expected TOC title propagated to spine, got %q", meta.Spine[1].Title)
	}

	ch, err := ReadChapter(epubPath, meta, 0)
	if err != nil {
		t.Fatalf("ReadChapter failed: %v", err)
	}
	expectedImg := "/epub/" + meta.Hash + "/OEBPS/Images/cover.png"
	if !strings.Contains(ch.BodyHTML, expectedImg) {
		t.Fatalf("expected rewritten image URL %q in %q", expectedImg, ch.BodyHTML)
	}

	hits, err := SearchInBook(epubPath, meta, "lục duyên", 10)
	if err != nil {
		t.Fatalf("SearchInBook failed: %v", err)
	}
	if len(hits) != 2 {
		t.Fatalf("expected 2 search hits across chapters, got %d", len(hits))
	}
	if hits[1].ChapterIndex != 1 {
		t.Fatalf("expected second hit in chapter 1, got %d", hits[1].ChapterIndex)
	}
}
