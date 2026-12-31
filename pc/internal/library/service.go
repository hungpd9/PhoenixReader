package library

import (
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"PhoenixReader/internal/db"
	"PhoenixReader/internal/epub"
	"PhoenixReader/internal/formats"

	"github.com/google/uuid"
)

// ImportResult reports the outcome of importing a single book file.
type ImportResult struct {
	Book          *db.Book `json:"book"`
	AlreadyExists bool     `json:"alreadyExists"`
}

// OpenBookPayload returns everything needed to render the Reader view immediately.
type OpenBookPayload struct {
	Book       *db.Book                 `json:"book"`
	Metadata   *epub.BookMetadata       `json:"metadata"`
	Chapter    *epub.ChapterContent     `json:"chapter"`
	Bookmarks  []db.Bookmark            `json:"bookmarks"`
	Highlights []db.Highlight           `json:"highlights"`
	History    []db.ReadingHistoryEntry `json:"history"`
}

// Service manages local books, EPUB caching, covers, and persistence.
type Service struct {
	dataDir   string
	booksDir  string
	coversDir string
	store     *db.Store

	mu        sync.RWMutex
	metaCache map[string]*epub.BookMetadata
}

// NewService initializes the library directories and SQLite database.
func NewService(dataDir string) (*Service, error) {
	booksDir := filepath.Join(dataDir, "books")
	coversDir := filepath.Join(dataDir, "covers")
	for _, d := range []string{dataDir, booksDir, coversDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			return nil, fmt.Errorf("create dir %s: %w", d, err)
		}
	}

	// Preserve existing database from earlier EbookSync builds if present
	dbPath := filepath.Join(dataDir, "phoenixreader.db")
	legacyDB := filepath.Join(dataDir, "ebooksync.db")
	if !fileExists(dbPath) && fileExists(legacyDB) {
		_ = os.Rename(legacyDB, dbPath)
		_ = os.Rename(legacyDB+"-wal", dbPath+"-wal")
		_ = os.Rename(legacyDB+"-shm", dbPath+"-shm")
	}

	store, err := db.Open(dbPath)
	if err != nil {
		return nil, err
	}

	// Ensure book local_path values match current booksDir (handles folder relocation & Portable moves)
	_ = store.RebaseLocalBookPaths(booksDir, fileExists)

	return &Service{
		dataDir:   dataDir,
		booksDir:  booksDir,
		coversDir: coversDir,
		store:     store,
		metaCache: make(map[string]*epub.BookMetadata),
	}, nil
}

// Close shuts down the database connection cleanly.
func (s *Service) Close() error {
	return s.store.Close()
}

// DataDir returns the root storage directory used by this service.
func (s *Service) DataDir() string {
	return s.dataDir
}

func (s *Service) BooksDir() string {
	return s.booksDir
}

func (s *Service) CoversDir() string {
	return s.coversDir
}

func (s *Service) Store() *db.Store {
	return s.store
}

// ImportEPUB imports any supported ebook/document file, deduplicating by SHA-256 content hash.
func (s *Service) ImportEPUB(srcPath string) (*ImportResult, error) {
	format := formats.FormatFromPath(srcPath)
	if format == "" {
		return nil, fmt.Errorf("định dạng chưa hỗ trợ: %s", filepath.Ext(srcPath))
	}

	hash, _, err := epub.ComputeFileHash(srcPath)
	if err != nil {
		return nil, err
	}

	destPath := filepath.Join(s.booksDir, hash+formats.FileExtForFormat(format))

	// Check if already imported (deduplication by SHA-256)
	existing, err := s.store.GetBook(hash)
	if err != nil {
		return nil, err
	}
	if existing != nil && !existing.Deleted {
		if !existing.HasLocalFile || !fileExists(existing.LocalPath) {
			if err := copyFile(srcPath, destPath); err != nil {
				return nil, err
			}
			existing.LocalPath = destPath
			existing.HasLocalFile = true
			existing.UpdatedAt = db.NowMillis()
			coverPath, _ := s.store.GetBookCoverPath(hash)
			_ = s.store.UpsertBook(existing, coverPath)
		}
		return &ImportResult{Book: existing, AlreadyExists: true}, nil
	}

	if !fileExists(destPath) {
		if err := copyFile(srcPath, destPath); err != nil {
			return nil, fmt.Errorf("copy book to library: %w", err)
		}
	}

	meta, err := formats.ParseBook(destPath, format)
	if err != nil {
		_ = os.Remove(destPath)
		return nil, fmt.Errorf("parse %s: %w", format, err)
	}
	if meta.Title == "" || meta.Title == hash {
		meta.Title = strings.TrimSuffix(filepath.Base(srcPath), filepath.Ext(srcPath))
	}

	coverRel := ""
	if len(meta.CoverData) > 0 {
		ext := meta.CoverExt
		if ext == "" {
			ext = ".jpg"
		}
		coverFile := filepath.Join(s.coversDir, hash+ext)
		if err := os.WriteFile(coverFile, meta.CoverData, 0o644); err == nil {
			coverRel = filepath.Base(coverFile)
		}
	}

	now := db.NowMillis()
	book := &db.Book{
		Hash:         hash,
		Title:        meta.Title,
		Author:       meta.Author,
		Language:     meta.Language,
		Description:  meta.Description,
		Publisher:    meta.Publisher,
		PublishedAt:  meta.PublishedAt,
		Identifier:   meta.Identifier,
		Subjects:     meta.Subjects,
		Tags:         []string{},
		Series:       meta.Series,
		SeriesIndex:  meta.SeriesIndex,
		Format:       format,
		FileSize:     meta.FileSize,
		ChapterCount: meta.ChapterCount,
		TotalPages:   meta.TotalPages,
		LocalPath:    destPath,
		HasCover:     coverRel != "",
		HasLocalFile: true,
		CloudSynced:  false,
		AddedAt:      now,
		UpdatedAt:    now,
		Deleted:      false,
	}
	if existing != nil {
		// Restore previously soft-deleted book while preserving prior reading progress.
		book.LastReadAt = existing.LastReadAt
		book.ProgressPercent = existing.ProgressPercent
		book.CurrentChapter = existing.CurrentChapter
		book.CurrentCharOffset = existing.CurrentCharOffset
		book.CurrentChapterHref = existing.CurrentChapterHref
		book.CurrentChapterTitle = existing.CurrentChapterTitle
	}
	if book.HasCover {
		book.CoverURL = "/covers/" + hash
	}

	if err := s.store.UpsertBook(book, coverRel); err != nil {
		return nil, err
	}
	// Enqueue background cloud push (processed in Phase 3 sync engine)
	_ = s.store.EnqueueSync(hash, "push_book")
	_ = s.store.EnqueueSync("*", "push_library")

	s.mu.Lock()
	s.metaCache[hash] = meta
	s.mu.Unlock()
	if rawMeta, err := json.Marshal(meta); err == nil {
		_ = s.store.SaveCachedMetadataJSON(hash, string(rawMeta))
	}

	saved, err := s.store.GetBook(hash)
	if err != nil {
		return nil, err
	}
	return &ImportResult{Book: saved, AlreadyExists: false}, nil
}

func (s *Service) ListBooks(filter db.ListBooksFilter) ([]db.Book, error) {
	return s.store.ListBooks(filter)
}

func (s *Service) DeleteBooks(hashes []string) error {
	return s.DeleteBooksWithOptions(db.DeleteBookOptions{
		Hashes:         hashes,
		Scope:          "local",
		DeleteReadData: false,
	})
}

func (s *Service) DeleteBooksWithOptions(opts db.DeleteBookOptions) error {
	localFiles, err := s.store.DeleteBooksWithOptions(opts)
	if err != nil {
		return err
	}
	for _, fp := range localFiles {
		if fp != "" {
			_ = os.Remove(fp)
		}
	}
	s.mu.Lock()
	for _, h := range opts.Hashes {
		delete(s.metaCache, h)
	}
	s.mu.Unlock()
	return nil
}

// GetBookDetails returns complete metadata for a book, backfilling extended EPUB fields once if missing.
func (s *Service) GetBookDetails(hash string) (*db.Book, error) {
	book, err := s.store.GetBook(hash)
	if err != nil || book == nil {
		return nil, fmt.Errorf("không tìm thấy sách %s", hash)
	}
	if book.HasLocalFile && fileExists(book.LocalPath) &&
		book.Identifier == "" && book.PublishedAt == "" && len(book.Subjects) == 0 {
		if meta, err := s.getOrParseMetadata(book); err == nil {
			if meta.Identifier != "" || meta.PublishedAt != "" || len(meta.Subjects) > 0 || meta.Series != "" {
				book.PublishedAt = meta.PublishedAt
				book.Identifier = meta.Identifier
				book.Subjects = meta.Subjects
				if book.Publisher == "" {
					book.Publisher = meta.Publisher
				}
				if book.Series == "" {
					book.Series = meta.Series
					book.SeriesIndex = meta.SeriesIndex
				}
				coverPath, _ := s.store.GetBookCoverPath(hash)
				_ = s.store.UpsertBook(book, coverPath)
			}
		}
	}
	return book, nil
}

func (s *Service) UpdateBookMetadata(u db.BookMetadataUpdate) (*db.Book, error) {
	if strings.TrimSpace(u.Title) == "" {
		return nil, fmt.Errorf("tiêu đề sách không được để trống")
	}
	if err := s.store.UpdateBookMetadata(u); err != nil {
		return nil, err
	}
	return s.store.GetBook(u.Hash)
}

// ExportBookEPUB writes a copy of the local EPUB file to destPath.
func (s *Service) ExportBookEPUB(hash, destPath string) error {
	book, err := s.store.GetBook(hash)
	if err != nil || book == nil || !book.HasLocalFile || !fileExists(book.LocalPath) {
		return fmt.Errorf("không tìm thấy file sách trên máy để xuất")
	}
	return copyFile(book.LocalPath, destPath)
}

// ExportNotesMarkdown exports all highlights, notes, and bookmarks for a book into a Markdown file.
func (s *Service) ExportNotesMarkdown(hash, destPath string) error {
	book, err := s.store.GetBook(hash)
	if err != nil || book == nil {
		return fmt.Errorf("không tìm thấy sách")
	}
	highlights, err := s.store.ListHighlights(hash)
	if err != nil {
		return err
	}
	bookmarks, err := s.store.ListBookmarks(hash)
	if err != nil {
		return err
	}

	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n\n", book.Title)
	fmt.Fprintf(&b, "- **Tác giả:** %s\n", book.Author)
	if book.Publisher != "" {
		fmt.Fprintf(&b, "- **Nhà xuất bản:** %s\n", book.Publisher)
	}
	fmt.Fprintf(&b, "- **Ngôn ngữ:** %s\n\n", book.Language)

	b.WriteString("## Highlights & Ghi chú\n\n")
	if len(highlights) == 0 {
		b.WriteString("_Chưa có highlight nào._\n\n")
	} else {
		for _, h := range highlights {
			fmt.Fprintf(&b, "> %s\n", h.TextQuote.Exact)
			if h.Note != "" {
				fmt.Fprintf(&b, "\n**Ghi chú:** %s\n", h.Note)
			}
			b.WriteString("\n---\n\n")
		}
	}

	b.WriteString("## Bookmarks\n\n")
	if len(bookmarks) == 0 {
		b.WriteString("_Chưa có bookmark nào._\n")
	} else {
		for _, bm := range bookmarks {
			fmt.Fprintf(&b, "- **%s** (Trang %d)", bm.ChapterTitle, bm.PageEstimate)
			if bm.Excerpt != "" {
				fmt.Fprintf(&b, ": %s", bm.Excerpt)
			}
			b.WriteByte('\n')
		}
	}

	return os.WriteFile(destPath, []byte(b.String()), 0o644)
}

func (s *Service) ListReadingHistory(hash string) ([]db.ReadingHistoryEntry, error) {
	return s.store.ListReadingHistory(hash, 15)
}

func (s *Service) PushReadingHistory(entry db.ReadingHistoryEntry) ([]db.ReadingHistoryEntry, error) {
	return s.store.PushReadingHistory(entry, 15)
}

// OpenBook loads metadata, current chapter, bookmarks, and highlights for reading.
func (s *Service) OpenBook(hash string) (*OpenBookPayload, error) {
	book, err := s.store.GetBook(hash)
	if err != nil || book == nil {
		return nil, fmt.Errorf("không tìm thấy sách %s", hash)
	}
	if !book.HasLocalFile || !fileExists(book.LocalPath) {
		return nil, fmt.Errorf("file sách chưa có trên máy (cần tải từ Cloud)")
	}

	// Auto-enqueue push if book has never been synced to cloud yet
	if !book.CloudSynced {
		_ = s.store.EnqueueSync(hash, "push_book")
	}

	meta, err := s.getOrParseMetadata(book)
	if err != nil {
		return nil, err
	}

	_ = s.store.TouchBookOpened(hash)
	book.LastReadAt = db.NowMillis()

	chIdx := book.CurrentChapter
	if chIdx < 0 || chIdx >= len(meta.Spine) {
		chIdx = 0
	}
	chapter, err := formats.ReadChapter(book.LocalPath, book.Format, meta, chIdx)
	if err != nil {
		return nil, err
	}

	bookmarks, err := s.store.ListBookmarks(hash)
	if err != nil {
		return nil, err
	}
	highlights, err := s.store.ListHighlights(hash)
	if err != nil {
		return nil, err
	}
	history, err := s.store.ListReadingHistory(hash, 15)
	if err != nil {
		return nil, err
	}

	return &OpenBookPayload{
		Book:       book,
		Metadata:   meta,
		Chapter:    chapter,
		Bookmarks:  bookmarks,
		Highlights: highlights,
		History:    history,
	}, nil
}

func (s *Service) GetChapter(hash string, chapterIndex int) (*epub.ChapterContent, error) {
	book, err := s.store.GetBook(hash)
	if err != nil || book == nil {
		return nil, fmt.Errorf("book not found: %s", hash)
	}
	meta, err := s.getOrParseMetadata(book)
	if err != nil {
		return nil, err
	}
	return formats.ReadChapter(book.LocalPath, book.Format, meta, chapterIndex)
}

func (s *Service) SaveProgress(p db.ProgressUpdate) error {
	return s.store.SaveProgress(p)
}

func (s *Service) SearchInBook(hash, query string) ([]epub.SearchHit, error) {
	book, err := s.store.GetBook(hash)
	if err != nil || book == nil {
		return nil, fmt.Errorf("book not found: %s", hash)
	}
	meta, err := s.getOrParseMetadata(book)
	if err != nil {
		return nil, err
	}
	return formats.SearchInBook(book.LocalPath, book.Format, meta, query, 120)
}

// --- Collections ---

func (s *Service) ListCollections() ([]db.Collection, error) {
	return s.store.ListCollections()
}

func (s *Service) CreateCollection(name string) (*db.Collection, error) {
	if strings.TrimSpace(name) == "" {
		return nil, fmt.Errorf("tên kệ sách không được để trống")
	}
	return s.store.CreateCollection(uuid.NewString(), name)
}

func (s *Service) RenameCollection(id, name string) error {
	return s.store.RenameCollection(id, name)
}

func (s *Service) DeleteCollection(id string) error {
	return s.store.DeleteCollection(id)
}

func (s *Service) SetBookCollections(bookHash string, collectionIDs []string) error {
	return s.store.SetBookCollections(bookHash, collectionIDs)
}

// --- Bookmarks & Highlights ---

func (s *Service) AddBookmark(bm db.Bookmark) (*db.Bookmark, error) {
	if bm.ID == "" {
		bm.ID = uuid.NewString()
	}
	if err := s.store.UpsertBookmark(bm); err != nil {
		return nil, err
	}
	return &bm, nil
}

func (s *Service) DeleteBookmark(bookHash, id string) error {
	return s.store.DeleteBookmark(bookHash, id)
}

func (s *Service) SaveHighlight(h db.Highlight) (*db.Highlight, error) {
	if h.ID == "" {
		h.ID = uuid.NewString()
	}
	if h.Style == "" {
		h.Style = "highlight"
	}
	if h.Color == "" {
		h.Color = "yellow"
	}
	if err := s.store.UpsertHighlight(h); err != nil {
		return nil, err
	}
	return &h, nil
}

func (s *Service) DeleteHighlight(bookHash, id string) error {
	return s.store.DeleteHighlight(bookHash, id)
}

// --- Settings ---

func (s *Service) GetReaderSettings() (db.ReaderSettings, error) {
	return s.store.GetReaderSettings()
}

func (s *Service) SaveReaderSettings(cfg db.ReaderSettings) error {
	return s.store.SaveReaderSettings(cfg)
}

// --- Asset serving for Wails AssetServer ---

func (s *Service) ReadCoverAsset(hash string) ([]byte, string, error) {
	rel, err := s.store.GetBookCoverPath(hash)
	if err != nil || rel == "" {
		return nil, "", os.ErrNotExist
	}
	full := filepath.Join(s.coversDir, filepath.Base(rel))
	data, err := os.ReadFile(full)
	if err != nil {
		return nil, "", err
	}
	ct := mime.TypeByExtension(strings.ToLower(filepath.Ext(full)))
	if ct == "" {
		ct = "image/jpeg"
	}
	return data, ct, nil
}

func (s *Service) ReadEPUBAsset(hash, resourcePath string) ([]byte, string, error) {
	book, err := s.store.GetBook(hash)
	if err != nil || book == nil || book.LocalPath == "" {
		return nil, "", os.ErrNotExist
	}
	return formats.ReadResource(book.LocalPath, book.Format, resourcePath)
}

// GetBookLocalFile returns the local path for direct HTTP streaming (e.g., PDF.js).
func (s *Service) GetBookLocalFile(hash string) (string, error) {
	book, err := s.store.GetBook(hash)
	if err != nil || book == nil || !book.HasLocalFile || !fileExists(book.LocalPath) {
		return "", os.ErrNotExist
	}
	return book.LocalPath, nil
}

// --- Internal helpers ---

func (s *Service) getOrParseMetadata(book *db.Book) (*epub.BookMetadata, error) {
	s.mu.RLock()
	meta, ok := s.metaCache[book.Hash]
	s.mu.RUnlock()
	if ok {
		return meta, nil
	}
	// Fast path: load persisted TOC + Spine metadata JSON from SQLite (~2ms)
	if cachedRaw, err := s.store.GetCachedMetadataJSON(book.Hash); err == nil && cachedRaw != "" {
		var cached epub.BookMetadata
		if err := json.Unmarshal([]byte(cachedRaw), &cached); err == nil && len(cached.Spine) > 0 {
			s.mu.Lock()
			s.metaCache[book.Hash] = &cached
			s.mu.Unlock()
			return &cached, nil
		}
	}

	parsed, err := formats.ParseBook(book.LocalPath, book.Format)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	s.metaCache[book.Hash] = parsed
	s.mu.Unlock()
	if rawMeta, err := json.Marshal(parsed); err == nil {
		_ = s.store.SaveCachedMetadataJSON(book.Hash, string(rawMeta))
	}
	return parsed, nil
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer func() { _ = out.Close() }()

	if _, err := io.Copy(out, in); err != nil {
		return err
	}
	return out.Sync()
}

func fileExists(p string) bool {
	if p == "" {
		return false
	}
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}
