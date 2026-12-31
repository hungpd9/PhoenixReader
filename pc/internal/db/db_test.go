package db

import (
	"path/filepath"
	"testing"
)

func TestStoreActivitySortAndCollections(t *testing.T) {
	store, err := Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}
	defer store.Close()

	// Add 3 books: b1 oldest, b2 newer, b3 newest; then mark b1 as most recently read.
	b1 := &Book{Hash: "hash1", Title: "Alpha", Author: "Author A", Format: "epub", HasLocalFile: true, AddedAt: 1000, LastReadAt: 5000, ProgressPercent: 12}
	b2 := &Book{Hash: "hash2", Title: "Beta", Author: "Author B", Format: "epub", HasLocalFile: true, AddedAt: 3000, LastReadAt: 0}
	b3 := &Book{Hash: "hash3", Title: "Gamma", Author: "Author A", Format: "epub", HasLocalFile: true, AddedAt: 4000, LastReadAt: 0}

	for _, b := range []*Book{b1, b2, b3} {
		if err := store.UpsertBook(b, ""); err != nil {
			t.Fatalf("UpsertBook %s: %v", b.Hash, err)
		}
	}

	// Default sort ("activity"): b1 (read at 5000) -> b3 (added at 4000) -> b2 (added at 3000)
	list, err := store.ListBooks(ListBooksFilter{SortBy: "activity"})
	if err != nil {
		t.Fatalf("ListBooks: %v", err)
	}
	if len(list) != 3 {
		t.Fatalf("expected 3 books, got %d", len(list))
	}
	if list[0].Hash != "hash1" || list[1].Hash != "hash3" || list[2].Hash != "hash2" {
		t.Fatalf("unexpected activity order: %s, %s, %s", list[0].Hash, list[1].Hash, list[2].Hash)
	}

	// Collections
	col, err := store.CreateCollection("col-1", "Tiên Hiệp")
	if err != nil {
		t.Fatalf("CreateCollection: %v", err)
	}
	if err := store.SetBookCollections("hash1", []string{col.ID}); err != nil {
		t.Fatalf("SetBookCollections: %v", err)
	}
	filtered, err := store.ListBooks(ListBooksFilter{CollectionID: col.ID})
	if err != nil || len(filtered) != 1 || filtered[0].Hash != "hash1" {
		t.Fatalf("expected 1 book in collection, got %d (%v)", len(filtered), err)
	}

	// Bookmarks & Highlights
	if err := store.UpsertBookmark(Bookmark{ID: "bm-1", BookHash: "hash1", ChapterHref: "ch1.xhtml", ChapterIndex: 0, ChapterTitle: "Ch 1", PageEstimate: 3}); err != nil {
		t.Fatalf("UpsertBookmark: %v", err)
	}
	bms, err := store.ListBookmarks("hash1")
	if err != nil || len(bms) != 1 {
		t.Fatalf("expected 1 bookmark, got %d (%v)", len(bms), err)
	}

	// Reading jump history capped at 15 entries
	for i := 1; i <= 20; i++ {
		if _, err := store.PushReadingHistory(ReadingHistoryEntry{
			BookHash:     "hash1",
			ChapterIndex: i,
			ChapterTitle: "Chương",
			PageEstimate: i * 10,
		}, 15); err != nil {
			t.Fatalf("PushReadingHistory %d: %v", i, err)
		}
	}
	hist, err := store.ListReadingHistory("hash1", 15)
	if err != nil || len(hist) != 15 {
		t.Fatalf("expected history capped at 15, got %d (%v)", len(hist), err)
	}
	if hist[0].ChapterIndex != 20 {
		t.Fatalf("expected latest history chapter 20, got %d", hist[0].ChapterIndex)
	}

	// Metadata edit + Granular delete preserving vs wiping reading data
	if err := store.UpdateBookMetadata(BookMetadataUpdate{
		Hash:        "hash1",
		Title:       "Alpha Edited",
		Author:      "New Author",
		Language:    "en",
		Subjects:    []string{"sci-fi", "full"},
		Tags:        []string{"favorite"},
		Series:      "Alpha Series",
		SeriesIndex: "1",
	}); err != nil {
		t.Fatalf("UpdateBookMetadata: %v", err)
	}
	updated, err := store.GetBook("hash1")
	if err != nil || updated.Title != "Alpha Edited" || updated.Language != "en" || len(updated.Subjects) != 2 || updated.Series != "Alpha Series" {
		t.Fatalf("unexpected updated book: %+v (%v)", updated, err)
	}

	if _, err := store.DeleteBooksWithOptions(DeleteBookOptions{
		Hashes:         []string{"hash1"},
		Scope:          "local_and_cloud",
		DeleteReadData: true,
	}); err != nil {
		t.Fatalf("DeleteBooksWithOptions: %v", err)
	}
	bmsAfter, _ := store.ListBookmarks("hash1")
	histAfter, _ := store.ListReadingHistory("hash1", 15)
	if len(bmsAfter) != 0 || len(histAfter) != 0 {
		t.Fatalf("expected reading data wiped, got bookmarks=%d history=%d", len(bmsAfter), len(histAfter))
	}
}
