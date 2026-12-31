package library

import (
	"archive/zip"
	"os"
	"path/filepath"
	"testing"

	"PhoenixReader/internal/db"
)

func createTestEPUB(t *testing.T, dir, title string) string {
	t.Helper()
	p := filepath.Join(dir, "book.epub")
	f, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()

	zw := zip.NewWriter(f)
	add := func(name, body string) {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(body)); err != nil {
			t.Fatal(err)
		}
	}
	add("mimetype", "application/epub+zip")
	add("META-INF/container.xml", `<?xml version="1.0"?><container version="1.0" xmlns="urn:oasis:names:tc:opendocument:xmlns:container"><rootfiles><rootfile full-path="content.opf" media-type="application/oebps-package+xml"/></rootfiles></container>`)
	add("content.opf", `<?xml version="1.0"?><package xmlns="http://www.idpf.org/2007/opf" version="2.0"><metadata xmlns:dc="http://purl.org/dc/elements/1.1/"><dc:title>`+title+`</dc:title><dc:creator>Tác Giả Test</dc:creator></metadata><manifest><item id="ch1" href="ch1.xhtml" media-type="application/xhtml+xml"/></manifest><spine><itemref idref="ch1"/></spine></package>`)
	add("ch1.xhtml", `<html><body><h1>Chương 1</h1><p>Nội dung thử nghiệm cho EbookSync.</p></body></html>`)
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestImportDeduplicationAndOpenBook(t *testing.T) {
	dataDir := t.TempDir()
	svc, err := NewService(dataDir)
	if err != nil {
		t.Fatalf("NewService: %v", err)
	}
	defer svc.Close()

	srcDir := t.TempDir()
	epubFile := createTestEPUB(t, srcDir, "Thử Nghiệm Đọc Sách")

	// First import
	res1, err := svc.ImportEPUB(epubFile)
	if err != nil {
		t.Fatalf("first ImportEPUB: %v", err)
	}
	if res1.AlreadyExists {
		t.Fatalf("expected first import not to be marked duplicate")
	}

	// Second import of identical file should deduplicate by SHA-256
	res2, err := svc.ImportEPUB(epubFile)
	if err != nil {
		t.Fatalf("second ImportEPUB: %v", err)
	}
	if !res2.AlreadyExists {
		t.Fatalf("expected second import to deduplicate by SHA-256")
	}
	if res1.Book.Hash != res2.Book.Hash {
		t.Fatalf("expected same hash on duplicate import")
	}

	// Open book and save progress
	payload, err := svc.OpenBook(res1.Book.Hash)
	if err != nil {
		t.Fatalf("OpenBook: %v", err)
	}
	if payload.Chapter == nil || payload.Metadata.ChapterCount != 1 {
		t.Fatalf("unexpected open payload: %+v", payload)
	}
	if err := svc.SaveProgress(db.ProgressUpdate{
		BookHash:        res1.Book.Hash,
		ChapterIndex:    0,
		ChapterHref:     "ch1.xhtml",
		ChapterTitle:    "Chương 1",
		CharOffset:      12,
		ProgressPercent: 25.5,
	}); err != nil {
		t.Fatalf("SaveProgress: %v", err)
	}
}
