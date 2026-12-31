package db

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

// Store wraps the local SQLite database connection.
type Store struct {
	sqlDB *sql.DB
}

// Open initializes the SQLite database and applies schema migrations.
func Open(dbPath string) (*Store, error) {
	conn, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, fmt.Errorf("open sqlite %s: %w", dbPath, err)
	}
	conn.SetMaxOpenConns(1)

	pragmas := []string{
		"PRAGMA journal_mode=WAL;",
		"PRAGMA foreign_keys=ON;",
		"PRAGMA busy_timeout=5000;",
		"PRAGMA synchronous=NORMAL;",
	}
	for _, p := range pragmas {
		if _, err := conn.Exec(p); err != nil {
			_ = conn.Close()
			return nil, fmt.Errorf("exec pragma %q: %w", p, err)
		}
	}

	s := &Store{sqlDB: conn}
	if err := s.migrate(); err != nil {
		_ = conn.Close()
		return nil, err
	}
	return s, nil
}

// Close closes the underlying SQLite connection.
func (s *Store) Close() error {
	if s.sqlDB == nil {
		return nil
	}
	return s.sqlDB.Close()
}

func (s *Store) migrate() error {
	const schema = `
CREATE TABLE IF NOT EXISTS books (
	hash TEXT PRIMARY KEY,
	title TEXT NOT NULL,
	author TEXT NOT NULL DEFAULT '',
	language TEXT NOT NULL DEFAULT 'vi',
	description TEXT NOT NULL DEFAULT '',
	publisher TEXT NOT NULL DEFAULT '',
	format TEXT NOT NULL DEFAULT 'epub',
	file_size INTEGER NOT NULL DEFAULT 0,
	chapter_count INTEGER NOT NULL DEFAULT 0,
	total_pages INTEGER NOT NULL DEFAULT 1,
	local_path TEXT NOT NULL DEFAULT '',
	cover_path TEXT NOT NULL DEFAULT '',
	has_local_file INTEGER NOT NULL DEFAULT 1,
	cloud_synced INTEGER NOT NULL DEFAULT 0,
	added_at INTEGER NOT NULL,
	last_read_at INTEGER NOT NULL DEFAULT 0,
	progress_percent REAL NOT NULL DEFAULT 0,
	current_chapter INTEGER NOT NULL DEFAULT 0,
	current_char_offset INTEGER NOT NULL DEFAULT 0,
	current_chapter_href TEXT NOT NULL DEFAULT '',
	current_chapter_title TEXT NOT NULL DEFAULT '',
	current_quote_json TEXT NOT NULL DEFAULT '',
	updated_at INTEGER NOT NULL,
	deleted INTEGER NOT NULL DEFAULT 0
);

CREATE INDEX IF NOT EXISTS idx_books_activity ON books(deleted, last_read_at DESC, added_at DESC);

CREATE TABLE IF NOT EXISTS collections (
	id TEXT PRIMARY KEY,
	name TEXT NOT NULL,
	sort_order INTEGER NOT NULL DEFAULT 0,
	created_at INTEGER NOT NULL,
	updated_at INTEGER NOT NULL,
	deleted INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE IF NOT EXISTS book_collections (
	book_hash TEXT NOT NULL,
	collection_id TEXT NOT NULL,
	PRIMARY KEY (book_hash, collection_id),
	FOREIGN KEY (book_hash) REFERENCES books(hash) ON DELETE CASCADE,
	FOREIGN KEY (collection_id) REFERENCES collections(id) ON DELETE CASCADE
);

CREATE TABLE IF NOT EXISTS highlights (
	id TEXT PRIMARY KEY,
	book_hash TEXT NOT NULL,
	chapter_href TEXT NOT NULL,
	chapter_index INTEGER NOT NULL,
	start_offset INTEGER NOT NULL,
	end_offset INTEGER NOT NULL,
	quote_prefix TEXT NOT NULL DEFAULT '',
	quote_exact TEXT NOT NULL DEFAULT '',
	quote_suffix TEXT NOT NULL DEFAULT '',
	style TEXT NOT NULL DEFAULT 'highlight',
	color TEXT NOT NULL DEFAULT 'yellow',
	note TEXT NOT NULL DEFAULT '',
	created_at INTEGER NOT NULL,
	updated_at INTEGER NOT NULL,
	deleted INTEGER NOT NULL DEFAULT 0,
	FOREIGN KEY (book_hash) REFERENCES books(hash) ON DELETE CASCADE
);

CREATE INDEX IF NOT EXISTS idx_highlights_book ON highlights(book_hash, deleted, chapter_index);

CREATE TABLE IF NOT EXISTS bookmarks (
	id TEXT PRIMARY KEY,
	book_hash TEXT NOT NULL,
	chapter_href TEXT NOT NULL,
	chapter_index INTEGER NOT NULL,
	chapter_title TEXT NOT NULL DEFAULT '',
	char_offset INTEGER NOT NULL DEFAULT 0,
	page_estimate INTEGER NOT NULL DEFAULT 1,
	excerpt TEXT NOT NULL DEFAULT '',
	created_at INTEGER NOT NULL,
	updated_at INTEGER NOT NULL,
	deleted INTEGER NOT NULL DEFAULT 0,
	FOREIGN KEY (book_hash) REFERENCES books(hash) ON DELETE CASCADE
);

CREATE INDEX IF NOT EXISTS idx_bookmarks_book ON bookmarks(book_hash, deleted, chapter_index);

CREATE TABLE IF NOT EXISTS sync_queue (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	book_hash TEXT NOT NULL,
	action TEXT NOT NULL,
	created_at INTEGER NOT NULL,
	attempts INTEGER NOT NULL DEFAULT 0,
	last_error TEXT NOT NULL DEFAULT '',
	UNIQUE(book_hash, action)
);

CREATE TABLE IF NOT EXISTS settings (
	key TEXT PRIMARY KEY,
	value TEXT NOT NULL
);

CREATE TABLE IF NOT EXISTS reading_history (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	book_hash TEXT NOT NULL,
	chapter_index INTEGER NOT NULL,
	chapter_href TEXT NOT NULL DEFAULT '',
	chapter_title TEXT NOT NULL DEFAULT '',
	char_offset INTEGER NOT NULL DEFAULT 0,
	page_estimate INTEGER NOT NULL DEFAULT 1,
	excerpt TEXT NOT NULL DEFAULT '',
	created_at INTEGER NOT NULL,
	FOREIGN KEY (book_hash) REFERENCES books(hash) ON DELETE CASCADE
);

CREATE INDEX IF NOT EXISTS idx_reading_history_book ON reading_history(book_hash, created_at DESC, id DESC);
`
	if _, err := s.sqlDB.Exec(schema); err != nil {
		return fmt.Errorf("apply schema migration: %w", err)
	}

	// Safe additive columns for existing databases
	extraCols := []struct {
		name string
		def  string
	}{
		{"published_at", "TEXT NOT NULL DEFAULT ''"},
		{"identifier", "TEXT NOT NULL DEFAULT ''"},
		{"subjects_json", "TEXT NOT NULL DEFAULT '[]'"},
		{"tags_json", "TEXT NOT NULL DEFAULT '[]'"},
		{"series", "TEXT NOT NULL DEFAULT ''"},
		{"series_index", "TEXT NOT NULL DEFAULT ''"},
		{"metadata_json", "TEXT NOT NULL DEFAULT ''"},
	}
	for _, col := range extraCols {
		if err := s.ensureColumn("books", col.name, col.def); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) ensureColumn(table, column, definition string) error {
	rows, err := s.sqlDB.Query(fmt.Sprintf("PRAGMA table_info(%s)", table))
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var cid int
		var name, ctype string
		var notnull, pk int
		var dflt sql.NullString
		if err := rows.Scan(&cid, &name, &ctype, &notnull, &dflt, &pk); err != nil {
			return err
		}
		if strings.EqualFold(name, column) {
			return nil
		}
	}
	_, err = s.sqlDB.Exec(fmt.Sprintf("ALTER TABLE %s ADD COLUMN %s %s", table, column, definition))
	return err
}

// NowMillis returns current UTC timestamp in milliseconds.
func NowMillis() int64 {
	return time.Now().UTC().UnixMilli()
}

// --- Books ---

func (s *Store) GetBook(hash string) (*Book, error) {
	row := s.sqlDB.QueryRow(`
		SELECT hash, title, author, language, description, publisher,
			published_at, identifier, subjects_json, tags_json, series, series_index, format,
			file_size, chapter_count, total_pages, local_path, cover_path,
			has_local_file, cloud_synced, added_at, last_read_at, progress_percent,
			current_chapter, current_char_offset, current_chapter_href, current_chapter_title,
			updated_at, deleted
		FROM books WHERE hash = ?`, hash)

	b, coverPath, err := scanBookRow(row)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	if coverPath != "" {
		b.HasCover = true
		b.CoverURL = "/covers/" + b.Hash
	}
	ids, err := s.getBookCollectionIDs(b.Hash)
	if err != nil {
		return nil, err
	}
	b.CollectionIDs = ids
	return b, nil
}

func (s *Store) GetBookCoverPath(hash string) (string, error) {
	var p string
	err := s.sqlDB.QueryRow(`SELECT cover_path FROM books WHERE hash = ?`, hash).Scan(&p)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return p, err
}

func (s *Store) GetCachedMetadataJSON(hash string) (string, error) {
	var raw string
	err := s.sqlDB.QueryRow(`SELECT metadata_json FROM books WHERE hash = ?`, hash).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return raw, err
}

func (s *Store) SaveCachedMetadataJSON(hash, raw string) error {
	_, err := s.sqlDB.Exec(`UPDATE books SET metadata_json = ? WHERE hash = ?`, raw, hash)
	return err
}

// RebaseLocalBookPaths updates stored local_path entries after relocating the data folder or moving a Portable installation.
func (s *Store) RebaseLocalBookPaths(booksDir string, existsFn func(string) bool) error {
	rows, err := s.sqlDB.Query(`SELECT hash, format, local_path FROM books WHERE has_local_file = 1`)
	if err != nil {
		return err
	}
	type pair struct {
		hash string
		path string
	}
	var updates []pair
	for rows.Next() {
		var h, fmtName, lp string
		if err := rows.Scan(&h, &fmtName, &lp); err != nil {
			_ = rows.Close()
			return err
		}
		ext := "." + strings.ToLower(strings.TrimSpace(fmtName))
		if ext == "." {
			ext = ".epub"
		}
		expected := filepath.Join(booksDir, h+ext)
		if existsFn(expected) && lp != expected {
			updates = append(updates, pair{hash: h, path: expected})
		}
	}
	_ = rows.Close()

	for _, u := range updates {
		if _, err := s.sqlDB.Exec(`UPDATE books SET local_path = ? WHERE hash = ?`, u.path, u.hash); err != nil {
			return err
		}
	}
	return nil
}

func (s *Store) UpsertBook(b *Book, coverPath string) error {
	now := NowMillis()
	if b.AddedAt == 0 {
		b.AddedAt = now
	}
	if b.UpdatedAt == 0 {
		b.UpdatedAt = now
	}
	subjJSON := marshalStringSlice(b.Subjects)
	tagsJSON := marshalStringSlice(b.Tags)
	_, err := s.sqlDB.Exec(`
		INSERT INTO books (
			hash, title, author, language, description, publisher,
			published_at, identifier, subjects_json, tags_json, series, series_index, format,
			file_size, chapter_count, total_pages, local_path, cover_path,
			has_local_file, cloud_synced, added_at, last_read_at, progress_percent,
			current_chapter, current_char_offset, current_chapter_href, current_chapter_title,
			updated_at, deleted
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(hash) DO UPDATE SET
			title = excluded.title,
			author = excluded.author,
			language = excluded.language,
			description = excluded.description,
			publisher = excluded.publisher,
			published_at = CASE WHEN excluded.published_at != '' THEN excluded.published_at ELSE books.published_at END,
			identifier = CASE WHEN excluded.identifier != '' THEN excluded.identifier ELSE books.identifier END,
			subjects_json = CASE WHEN excluded.subjects_json != '[]' THEN excluded.subjects_json ELSE books.subjects_json END,
			tags_json = CASE WHEN excluded.tags_json != '[]' THEN excluded.tags_json ELSE books.tags_json END,
			series = CASE WHEN excluded.series != '' THEN excluded.series ELSE books.series END,
			series_index = CASE WHEN excluded.series_index != '' THEN excluded.series_index ELSE books.series_index END,
			file_size = excluded.file_size,
			chapter_count = excluded.chapter_count,
			total_pages = excluded.total_pages,
			local_path = CASE WHEN excluded.local_path != '' THEN excluded.local_path ELSE books.local_path END,
			cover_path = CASE WHEN excluded.cover_path != '' THEN excluded.cover_path ELSE books.cover_path END,
			has_local_file = excluded.has_local_file,
			updated_at = excluded.updated_at,
			deleted = excluded.deleted
	`,
		b.Hash, b.Title, b.Author, b.Language, b.Description, b.Publisher,
		b.PublishedAt, b.Identifier, subjJSON, tagsJSON, b.Series, b.SeriesIndex, b.Format,
		b.FileSize, b.ChapterCount, b.TotalPages, b.LocalPath, coverPath,
		boolToInt(b.HasLocalFile), boolToInt(b.CloudSynced), b.AddedAt, b.LastReadAt, b.ProgressPercent,
		b.CurrentChapter, b.CurrentCharOffset, b.CurrentChapterHref, b.CurrentChapterTitle,
		b.UpdatedAt, boolToInt(b.Deleted),
	)
	return err
}

func (s *Store) UpdateBookMetadata(u BookMetadataUpdate) error {
	now := NowMillis()
	_, err := s.sqlDB.Exec(`
		UPDATE books SET
			title = ?,
			author = ?,
			publisher = ?,
			published_at = ?,
			language = ?,
			identifier = ?,
			description = ?,
			subjects_json = ?,
			tags_json = ?,
			series = ?,
			series_index = ?,
			updated_at = ?
		WHERE hash = ?
	`,
		strings.TrimSpace(u.Title),
		strings.TrimSpace(u.Author),
		strings.TrimSpace(u.Publisher),
		strings.TrimSpace(u.PublishedAt),
		strings.TrimSpace(u.Language),
		strings.TrimSpace(u.Identifier),
		strings.TrimSpace(u.Description),
		marshalStringSlice(u.Subjects),
		marshalStringSlice(u.Tags),
		strings.TrimSpace(u.Series),
		strings.TrimSpace(u.SeriesIndex),
		now,
		u.Hash,
	)
	if err == nil {
		_ = s.EnqueueSync("*", "push_library")
	}
	return err
}

func (s *Store) ListBooks(f ListBooksFilter) ([]Book, error) {
	where := []string{"b.deleted = 0"}
	var args []any

	if q := strings.TrimSpace(f.Query); q != "" {
		like := "%" + strings.ToLower(q) + "%"
		where = append(where, "(LOWER(b.title) LIKE ? OR LOWER(b.author) LIKE ?)")
		args = append(args, like, like)
	}
	if f.CollectionID != "" {
		where = append(where, "EXISTS (SELECT 1 FROM book_collections bc WHERE bc.book_hash = b.hash AND bc.collection_id = ?)")
		args = append(args, f.CollectionID)
	}
	switch f.Status {
	case "unread":
		where = append(where, "b.last_read_at = 0 AND b.progress_percent <= 0")
	case "reading":
		where = append(where, "(b.last_read_at > 0 OR b.progress_percent > 0) AND b.progress_percent < 99.5")
	case "finished":
		where = append(where, "b.progress_percent >= 99.5")
	}

	dir := "DESC"
	if strings.EqualFold(f.SortDir, "asc") {
		dir = "ASC"
	}

	// Default sort ("activity"): most recently read book rises to Top 1, followed by newly added books.
	orderBy := "MAX(b.last_read_at, b.added_at) DESC, b.added_at DESC"
	switch f.SortBy {
	case "last_read":
		orderBy = fmt.Sprintf("b.last_read_at %s, b.added_at DESC", dir)
	case "added_at":
		orderBy = fmt.Sprintf("b.added_at %s", dir)
	case "title":
		orderBy = fmt.Sprintf("LOWER(b.title) %s", dir)
	case "author":
		orderBy = fmt.Sprintf("LOWER(b.author) %s, LOWER(b.title) ASC", dir)
	case "progress":
		orderBy = fmt.Sprintf("b.progress_percent %s, b.last_read_at DESC", dir)
	default:
		if dir == "ASC" {
			orderBy = "MAX(b.last_read_at, b.added_at) ASC, b.added_at ASC"
		}
	}

	query := fmt.Sprintf(`
		SELECT b.hash, b.title, b.author, b.language, b.description, b.publisher,
			b.published_at, b.identifier, b.subjects_json, b.tags_json, b.series, b.series_index, b.format,
			b.file_size, b.chapter_count, b.total_pages, b.local_path, b.cover_path,
			b.has_local_file, b.cloud_synced, b.added_at, b.last_read_at, b.progress_percent,
			b.current_chapter, b.current_char_offset, b.current_chapter_href, b.current_chapter_title,
			b.updated_at, b.deleted
		FROM books b
		WHERE %s
		ORDER BY %s
	`, strings.Join(where, " AND "), orderBy)

	rows, err := s.sqlDB.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	books := make([]Book, 0)
	for rows.Next() {
		b, coverPath, err := scanBookRow(rows)
		if err != nil {
			return nil, err
		}
		if coverPath != "" {
			b.HasCover = true
			b.CoverURL = "/covers/" + b.Hash
		}
		b.CollectionIDs = []string{}
		books = append(books, *b)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	// Attach collection IDs in a single query to avoid N+1
	colMap, err := s.getAllBookCollectionIDs()
	if err != nil {
		return nil, err
	}
	for i := range books {
		if ids, ok := colMap[books[i].Hash]; ok {
			books[i].CollectionIDs = ids
		}
	}
	return books, nil
}

func (s *Store) TouchBookOpened(hash string) error {
	now := NowMillis()
	_, err := s.sqlDB.Exec(`UPDATE books SET last_read_at = ?, updated_at = ? WHERE hash = ?`, now, now, hash)
	return err
}

func (s *Store) SaveProgress(p ProgressUpdate) error {
	now := NowMillis()
	quoteBytes, _ := json.Marshal(p.TextQuote)
	_, err := s.sqlDB.Exec(`
		UPDATE books SET
			current_chapter = ?,
			current_chapter_href = ?,
			current_chapter_title = ?,
			current_char_offset = ?,
			progress_percent = ?,
			current_quote_json = ?,
			last_read_at = ?,
			updated_at = ?
		WHERE hash = ?
	`, p.ChapterIndex, p.ChapterHref, p.ChapterTitle, p.CharOffset, p.ProgressPercent, string(quoteBytes), now, now, p.BookHash)
	if err != nil {
		return err
	}
	return s.EnqueueSync(p.BookHash, "push_state")
}

func (s *Store) SoftDeleteBooks(hashes []string) error {
	_, err := s.DeleteBooksWithOptions(DeleteBookOptions{
		Hashes:         hashes,
		Scope:          "local",
		DeleteReadData: false,
	})
	return err
}

// DeleteBooksWithOptions performs granular deletion and returns local file paths to clean up on disk.
func (s *Store) DeleteBooksWithOptions(opts DeleteBookOptions) ([]string, error) {
	if len(opts.Hashes) == 0 {
		return nil, nil
	}
	now := NowMillis()
	tx, err := s.sqlDB.Begin()
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	localFiles := make([]string, 0, len(opts.Hashes))
	isCloudDelete := opts.Scope == "local_and_cloud"

	for _, h := range opts.Hashes {
		var localPath string
		var cloudSynced int
		err := tx.QueryRow(`SELECT local_path, cloud_synced FROM books WHERE hash = ?`, h).Scan(&localPath, &cloudSynced)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if localPath != "" {
			localFiles = append(localFiles, localPath)
		}

		if !isCloudDelete && cloudSynced != 0 {
			if _, err := tx.Exec(`UPDATE books SET has_local_file = 0, local_path = '', updated_at = ? WHERE hash = ?`, now, h); err != nil {
				return nil, err
			}
		} else {
			if _, err := tx.Exec(`UPDATE books SET deleted = 1, has_local_file = 0, local_path = '', updated_at = ? WHERE hash = ?`, now, h); err != nil {
				return nil, err
			}
		}

		if opts.DeleteReadData {
			if _, err := tx.Exec(`UPDATE highlights SET deleted = 1, updated_at = ? WHERE book_hash = ?`, now, h); err != nil {
				return nil, err
			}
			if _, err := tx.Exec(`UPDATE bookmarks SET deleted = 1, updated_at = ? WHERE book_hash = ?`, now, h); err != nil {
				return nil, err
			}
			if _, err := tx.Exec(`DELETE FROM reading_history WHERE book_hash = ?`, h); err != nil {
				return nil, err
			}
			if _, err := tx.Exec(`
				UPDATE books SET progress_percent = 0, last_read_at = 0, current_chapter = 0,
					current_char_offset = 0, current_chapter_href = '', current_chapter_title = '', current_quote_json = ''
				WHERE hash = ?`, h); err != nil {
				return nil, err
			}
		}

		if isCloudDelete {
			if _, err := tx.Exec(`INSERT OR REPLACE INTO sync_queue(book_hash, action, created_at) VALUES (?, 'delete_book_cloud', ?)`, h, now); err != nil {
				return nil, err
			}
			if opts.DeleteReadData {
				if _, err := tx.Exec(`INSERT OR REPLACE INTO sync_queue(book_hash, action, created_at) VALUES (?, 'delete_state_cloud', ?)`, h, now); err != nil {
					return nil, err
				}
			}
		}
	}

	if _, err := tx.Exec(`INSERT OR REPLACE INTO sync_queue(book_hash, action, created_at) VALUES ('*', 'push_library', ?)`, now); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return localFiles, nil
}

// --- Reading Jump History (capped at maxEntries per book) ---

func (s *Store) ListReadingHistory(bookHash string, limit int) ([]ReadingHistoryEntry, error) {
	if limit <= 0 {
		limit = 15
	}
	rows, err := s.sqlDB.Query(`
		SELECT id, book_hash, chapter_index, chapter_href, chapter_title, char_offset, page_estimate, excerpt, created_at
		FROM reading_history
		WHERE book_hash = ?
		ORDER BY created_at DESC, id DESC
		LIMIT ?
	`, bookHash, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]ReadingHistoryEntry, 0)
	for rows.Next() {
		var e ReadingHistoryEntry
		if err := rows.Scan(&e.ID, &e.BookHash, &e.ChapterIndex, &e.ChapterHref, &e.ChapterTitle, &e.CharOffset, &e.PageEstimate, &e.Excerpt, &e.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func (s *Store) PushReadingHistory(entry ReadingHistoryEntry, maxEntries int) ([]ReadingHistoryEntry, error) {
	if maxEntries <= 0 {
		maxEntries = 15
	}
	var lastCh, lastPage int
	err := s.sqlDB.QueryRow(`
		SELECT chapter_index, page_estimate
		FROM reading_history
		WHERE book_hash = ?
		ORDER BY created_at DESC, id DESC
		LIMIT 1
	`, entry.BookHash).Scan(&lastCh, &lastPage)
	if err == nil && lastCh == entry.ChapterIndex && lastPage == entry.PageEstimate {
		return s.ListReadingHistory(entry.BookHash, maxEntries)
	}

	now := NowMillis()
	if entry.CreatedAt == 0 {
		entry.CreatedAt = now
	}
	_, err = s.sqlDB.Exec(`
		INSERT INTO reading_history(book_hash, chapter_index, chapter_href, chapter_title, char_offset, page_estimate, excerpt, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
	`, entry.BookHash, entry.ChapterIndex, entry.ChapterHref, entry.ChapterTitle, entry.CharOffset, entry.PageEstimate, entry.Excerpt, entry.CreatedAt)
	if err != nil {
		return nil, err
	}

	_, _ = s.sqlDB.Exec(`
		DELETE FROM reading_history
		WHERE book_hash = ? AND id NOT IN (
			SELECT id FROM reading_history
			WHERE book_hash = ?
			ORDER BY created_at DESC, id DESC
			LIMIT ?
		)
	`, entry.BookHash, entry.BookHash, maxEntries)

	return s.ListReadingHistory(entry.BookHash, maxEntries)
}

// --- Collections ---

func (s *Store) ListCollections() ([]Collection, error) {
	rows, err := s.sqlDB.Query(`
		SELECT c.id, c.name, c.sort_order, c.created_at, c.updated_at, c.deleted,
			COUNT(b.hash) AS book_count
		FROM collections c
		LEFT JOIN book_collections bc ON bc.collection_id = c.id
		LEFT JOIN books b ON b.hash = bc.book_hash AND b.deleted = 0
		WHERE c.deleted = 0
		GROUP BY c.id
		ORDER BY c.sort_order ASC, LOWER(c.name) ASC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]Collection, 0)
	for rows.Next() {
		var c Collection
		var del int
		if err := rows.Scan(&c.ID, &c.Name, &c.SortOrder, &c.CreatedAt, &c.UpdatedAt, &del, &c.BookCount); err != nil {
			return nil, err
		}
		c.Deleted = del != 0
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *Store) CreateCollection(id, name string) (*Collection, error) {
	now := NowMillis()
	var maxOrder int
	_ = s.sqlDB.QueryRow(`SELECT COALESCE(MAX(sort_order), -1) FROM collections WHERE deleted = 0`).Scan(&maxOrder)
	c := &Collection{
		ID:        id,
		Name:      strings.TrimSpace(name),
		SortOrder: maxOrder + 1,
		CreatedAt: now,
		UpdatedAt: now,
	}
	_, err := s.sqlDB.Exec(`
		INSERT INTO collections(id, name, sort_order, created_at, updated_at, deleted)
		VALUES (?, ?, ?, ?, ?, 0)
	`, c.ID, c.Name, c.SortOrder, c.CreatedAt, c.UpdatedAt)
	if err != nil {
		return nil, err
	}
	_ = s.EnqueueSync("*", "push_library")
	return c, nil
}

func (s *Store) RenameCollection(id, name string) error {
	now := NowMillis()
	_, err := s.sqlDB.Exec(`UPDATE collections SET name = ?, updated_at = ? WHERE id = ?`, strings.TrimSpace(name), now, id)
	if err == nil {
		_ = s.EnqueueSync("*", "push_library")
	}
	return err
}

func (s *Store) DeleteCollection(id string) error {
	now := NowMillis()
	tx, err := s.sqlDB.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.Exec(`DELETE FROM book_collections WHERE collection_id = ?`, id); err != nil {
		return err
	}
	if _, err := tx.Exec(`UPDATE collections SET deleted = 1, updated_at = ? WHERE id = ?`, now, id); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	_ = s.EnqueueSync("*", "push_library")
	return nil
}

func (s *Store) SetBookCollections(bookHash string, collectionIDs []string) error {
	tx, err := s.sqlDB.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.Exec(`DELETE FROM book_collections WHERE book_hash = ?`, bookHash); err != nil {
		return err
	}
	for _, cid := range collectionIDs {
		if _, err := tx.Exec(`INSERT OR IGNORE INTO book_collections(book_hash, collection_id) VALUES (?, ?)`, bookHash, cid); err != nil {
			return err
		}
	}
	now := NowMillis()
	if _, err := tx.Exec(`UPDATE books SET updated_at = ? WHERE hash = ?`, now, bookHash); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	_ = s.EnqueueSync("*", "push_library")
	return nil
}

// --- Bookmarks ---

func (s *Store) ListBookmarks(bookHash string) ([]Bookmark, error) {
	rows, err := s.sqlDB.Query(`
		SELECT id, book_hash, chapter_href, chapter_index, chapter_title, char_offset, page_estimate, excerpt, created_at, updated_at, deleted
		FROM bookmarks
		WHERE book_hash = ? AND deleted = 0
		ORDER BY chapter_index ASC, char_offset ASC, created_at DESC
	`, bookHash)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]Bookmark, 0)
	for rows.Next() {
		var bm Bookmark
		var del int
		if err := rows.Scan(&bm.ID, &bm.BookHash, &bm.ChapterHref, &bm.ChapterIndex, &bm.ChapterTitle, &bm.CharOffset, &bm.PageEstimate, &bm.Excerpt, &bm.CreatedAt, &bm.UpdatedAt, &del); err != nil {
			return nil, err
		}
		bm.Deleted = del != 0
		out = append(out, bm)
	}
	return out, rows.Err()
}

func (s *Store) UpsertBookmark(bm Bookmark) error {
	now := NowMillis()
	if bm.CreatedAt == 0 {
		bm.CreatedAt = now
	}
	bm.UpdatedAt = now
	_, err := s.sqlDB.Exec(`
		INSERT INTO bookmarks(id, book_hash, chapter_href, chapter_index, chapter_title, char_offset, page_estimate, excerpt, created_at, updated_at, deleted)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 0)
		ON CONFLICT(id) DO UPDATE SET
			chapter_href = excluded.chapter_href,
			chapter_index = excluded.chapter_index,
			chapter_title = excluded.chapter_title,
			char_offset = excluded.char_offset,
			page_estimate = excluded.page_estimate,
			excerpt = excluded.excerpt,
			updated_at = excluded.updated_at,
			deleted = 0
	`, bm.ID, bm.BookHash, bm.ChapterHref, bm.ChapterIndex, bm.ChapterTitle, bm.CharOffset, bm.PageEstimate, bm.Excerpt, bm.CreatedAt, bm.UpdatedAt)
	if err == nil {
		_ = s.EnqueueSync(bm.BookHash, "push_state")
	}
	return err
}

func (s *Store) DeleteBookmark(bookHash, id string) error {
	now := NowMillis()
	_, err := s.sqlDB.Exec(`UPDATE bookmarks SET deleted = 1, updated_at = ? WHERE id = ? AND book_hash = ?`, now, id, bookHash)
	if err == nil {
		_ = s.EnqueueSync(bookHash, "push_state")
	}
	return err
}

// --- Highlights ---

func (s *Store) ListHighlights(bookHash string) ([]Highlight, error) {
	rows, err := s.sqlDB.Query(`
		SELECT id, book_hash, chapter_href, chapter_index, start_offset, end_offset,
			quote_prefix, quote_exact, quote_suffix, style, color, note, created_at, updated_at, deleted
		FROM highlights
		WHERE book_hash = ? AND deleted = 0
		ORDER BY chapter_index ASC, start_offset ASC
	`, bookHash)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]Highlight, 0)
	for rows.Next() {
		var h Highlight
		var del int
		if err := rows.Scan(
			&h.ID, &h.BookHash, &h.ChapterHref, &h.ChapterIndex, &h.StartOffset, &h.EndOffset,
			&h.TextQuote.Prefix, &h.TextQuote.Exact, &h.TextQuote.Suffix,
			&h.Style, &h.Color, &h.Note, &h.CreatedAt, &h.UpdatedAt, &del,
		); err != nil {
			return nil, err
		}
		h.Deleted = del != 0
		out = append(out, h)
	}
	return out, rows.Err()
}

func (s *Store) UpsertHighlight(h Highlight) error {
	now := NowMillis()
	if h.CreatedAt == 0 {
		h.CreatedAt = now
	}
	h.UpdatedAt = now
	_, err := s.sqlDB.Exec(`
		INSERT INTO highlights(
			id, book_hash, chapter_href, chapter_index, start_offset, end_offset,
			quote_prefix, quote_exact, quote_suffix, style, color, note, created_at, updated_at, deleted
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 0)
		ON CONFLICT(id) DO UPDATE SET
			style = excluded.style,
			color = excluded.color,
			note = excluded.note,
			updated_at = excluded.updated_at,
			deleted = 0
	`, h.ID, h.BookHash, h.ChapterHref, h.ChapterIndex, h.StartOffset, h.EndOffset,
		h.TextQuote.Prefix, h.TextQuote.Exact, h.TextQuote.Suffix,
		h.Style, h.Color, h.Note, h.CreatedAt, h.UpdatedAt)
	if err == nil {
		_ = s.EnqueueSync(h.BookHash, "push_state")
	}
	return err
}

func (s *Store) DeleteHighlight(bookHash, id string) error {
	now := NowMillis()
	_, err := s.sqlDB.Exec(`UPDATE highlights SET deleted = 1, updated_at = ? WHERE id = ? AND book_hash = ?`, now, id, bookHash)
	if err == nil {
		_ = s.EnqueueSync(bookHash, "push_state")
	}
	return err
}

// --- Settings & Sync Queue ---

func (s *Store) GetReaderSettings() (ReaderSettings, error) {
	cfg := DefaultReaderSettings()
	var raw string
	err := s.sqlDB.QueryRow(`SELECT value FROM settings WHERE key = 'reader_settings'`).Scan(&raw)
	if errors.Is(err, sql.ErrNoRows) {
		return cfg, nil
	}
	if err != nil {
		return cfg, err
	}
	_ = json.Unmarshal([]byte(raw), &cfg)
	return cfg, nil
}

func (s *Store) SaveReaderSettings(cfg ReaderSettings) error {
	raw, err := json.Marshal(cfg)
	if err != nil {
		return err
	}
	_, err = s.sqlDB.Exec(`INSERT OR REPLACE INTO settings(key, value) VALUES ('reader_settings', ?)`, string(raw))
	return err
}

func (s *Store) EnqueueSync(bookHash, action string) error {
	_, err := s.sqlDB.Exec(`
		INSERT OR REPLACE INTO sync_queue(book_hash, action, created_at, attempts, last_error)
		VALUES (?, ?, ?, 0, '')
	`, bookHash, action, NowMillis())
	return err
}

func (s *Store) ListSyncQueue() ([]SyncQueueItem, error) {
	rows, err := s.sqlDB.Query(`SELECT id, book_hash, action, created_at, attempts, last_error FROM sync_queue ORDER BY created_at ASC, id ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]SyncQueueItem, 0)
	for rows.Next() {
		var it SyncQueueItem
		if err := rows.Scan(&it.ID, &it.BookHash, &it.Action, &it.CreatedAt, &it.Attempts, &it.LastError); err != nil {
			return nil, err
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

func (s *Store) DeleteSyncQueueItem(id int64) error {
	_, err := s.sqlDB.Exec(`DELETE FROM sync_queue WHERE id = ?`, id)
	return err
}

func (s *Store) CountSyncQueue() int {
	var n int
	_ = s.sqlDB.QueryRow(`SELECT COUNT(*) FROM sync_queue`).Scan(&n)
	return n
}

func (s *Store) MarkBookCloudSynced(hash string, synced bool) error {
	_, err := s.sqlDB.Exec(`UPDATE books SET cloud_synced = ? WHERE hash = ?`, boolToInt(synced), hash)
	return err
}

func (s *Store) MarkBookLocalFile(hash, localPath string, hasLocal bool) error {
	_, err := s.sqlDB.Exec(`UPDATE books SET local_path = ?, has_local_file = ? WHERE hash = ?`, localPath, boolToInt(hasLocal), hash)
	return err
}

func (s *Store) ListAllBooksIncludingDeleted() ([]Book, error) {
	rows, err := s.sqlDB.Query(`
		SELECT hash, title, author, language, description, publisher,
			published_at, identifier, subjects_json, tags_json, series, series_index, format,
			file_size, chapter_count, total_pages, local_path, cover_path,
			has_local_file, cloud_synced, added_at, last_read_at, progress_percent,
			current_chapter, current_char_offset, current_chapter_href, current_chapter_title,
			updated_at, deleted
		FROM books
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	books := make([]Book, 0)
	for rows.Next() {
		b, coverPath, err := scanBookRow(rows)
		if err != nil {
			return nil, err
		}
		if coverPath != "" {
			b.HasCover = true
			b.CoverURL = "/covers/" + b.Hash
		}
		books = append(books, *b)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	colMap, err := s.getAllBookCollectionIDs()
	if err != nil {
		return nil, err
	}
	for i := range books {
		if ids, ok := colMap[books[i].Hash]; ok {
			books[i].CollectionIDs = ids
		} else {
			books[i].CollectionIDs = []string{}
		}
	}
	return books, nil
}

func (s *Store) ListAllCollectionsIncludingDeleted() ([]Collection, error) {
	rows, err := s.sqlDB.Query(`SELECT id, name, sort_order, created_at, updated_at, deleted FROM collections`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Collection, 0)
	for rows.Next() {
		var c Collection
		var del int
		if err := rows.Scan(&c.ID, &c.Name, &c.SortOrder, &c.CreatedAt, &c.UpdatedAt, &del); err != nil {
			return nil, err
		}
		c.Deleted = del != 0
		out = append(out, c)
	}
	return out, rows.Err()
}

func (s *Store) ApplySyncedCollection(c Collection) error {
	_, err := s.sqlDB.Exec(`
		INSERT INTO collections(id, name, sort_order, created_at, updated_at, deleted)
		VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			name = excluded.name,
			sort_order = excluded.sort_order,
			updated_at = excluded.updated_at,
			deleted = excluded.deleted
		WHERE excluded.updated_at >= collections.updated_at
	`, c.ID, c.Name, c.SortOrder, c.CreatedAt, c.UpdatedAt, boolToInt(c.Deleted))
	return err
}

func (s *Store) ListAllHighlightsIncludingDeleted(bookHash string) ([]Highlight, error) {
	rows, err := s.sqlDB.Query(`
		SELECT id, book_hash, chapter_href, chapter_index, start_offset, end_offset,
			quote_prefix, quote_exact, quote_suffix, style, color, note, created_at, updated_at, deleted
		FROM highlights WHERE book_hash = ?
	`, bookHash)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Highlight, 0)
	for rows.Next() {
		var h Highlight
		var del int
		if err := rows.Scan(
			&h.ID, &h.BookHash, &h.ChapterHref, &h.ChapterIndex, &h.StartOffset, &h.EndOffset,
			&h.TextQuote.Prefix, &h.TextQuote.Exact, &h.TextQuote.Suffix,
			&h.Style, &h.Color, &h.Note, &h.CreatedAt, &h.UpdatedAt, &del,
		); err != nil {
			return nil, err
		}
		h.Deleted = del != 0
		out = append(out, h)
	}
	return out, rows.Err()
}

func (s *Store) ListAllBookmarksIncludingDeleted(bookHash string) ([]Bookmark, error) {
	rows, err := s.sqlDB.Query(`
		SELECT id, book_hash, chapter_href, chapter_index, chapter_title, char_offset, page_estimate, excerpt, created_at, updated_at, deleted
		FROM bookmarks WHERE book_hash = ?
	`, bookHash)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]Bookmark, 0)
	for rows.Next() {
		var bm Bookmark
		var del int
		if err := rows.Scan(&bm.ID, &bm.BookHash, &bm.ChapterHref, &bm.ChapterIndex, &bm.ChapterTitle, &bm.CharOffset, &bm.PageEstimate, &bm.Excerpt, &bm.CreatedAt, &bm.UpdatedAt, &del); err != nil {
			return nil, err
		}
		bm.Deleted = del != 0
		out = append(out, bm)
	}
	return out, rows.Err()
}

func (s *Store) ApplySyncedHighlight(h Highlight) error {
	_, err := s.sqlDB.Exec(`
		INSERT INTO highlights(
			id, book_hash, chapter_href, chapter_index, start_offset, end_offset,
			quote_prefix, quote_exact, quote_suffix, style, color, note, created_at, updated_at, deleted
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			style = excluded.style,
			color = excluded.color,
			note = excluded.note,
			updated_at = excluded.updated_at,
			deleted = excluded.deleted
		WHERE excluded.updated_at >= highlights.updated_at
	`, h.ID, h.BookHash, h.ChapterHref, h.ChapterIndex, h.StartOffset, h.EndOffset,
		h.TextQuote.Prefix, h.TextQuote.Exact, h.TextQuote.Suffix,
		h.Style, h.Color, h.Note, h.CreatedAt, h.UpdatedAt, boolToInt(h.Deleted))
	return err
}

func (s *Store) ApplySyncedBookmark(bm Bookmark) error {
	_, err := s.sqlDB.Exec(`
		INSERT INTO bookmarks(id, book_hash, chapter_href, chapter_index, chapter_title, char_offset, page_estimate, excerpt, created_at, updated_at, deleted)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			chapter_href = excluded.chapter_href,
			chapter_index = excluded.chapter_index,
			chapter_title = excluded.chapter_title,
			char_offset = excluded.char_offset,
			page_estimate = excluded.page_estimate,
			excerpt = excluded.excerpt,
			updated_at = excluded.updated_at,
			deleted = excluded.deleted
		WHERE excluded.updated_at >= bookmarks.updated_at
	`, bm.ID, bm.BookHash, bm.ChapterHref, bm.ChapterIndex, bm.ChapterTitle, bm.CharOffset, bm.PageEstimate, bm.Excerpt, bm.CreatedAt, bm.UpdatedAt, boolToInt(bm.Deleted))
	return err
}

func (s *Store) ApplySyncedProgress(bookHash string, chapterIdx int, chapterHref, chapterTitle string, charOffset int, progressPercent float64, updatedAt int64) error {
	_, err := s.sqlDB.Exec(`
		UPDATE books SET
			current_chapter = ?,
			current_chapter_href = ?,
			current_chapter_title = ?,
			current_char_offset = ?,
			progress_percent = ?,
			last_read_at = MAX(last_read_at, ?),
			updated_at = MAX(updated_at, ?)
		WHERE hash = ? AND last_read_at <= ?
	`, chapterIdx, chapterHref, chapterTitle, charOffset, progressPercent, updatedAt, updatedAt, bookHash, updatedAt)
	return err
}

// --- Internal helpers ---

type rowScanner interface {
	Scan(dest ...any) error
}

func scanBookRow(row rowScanner) (*Book, string, error) {
	var b Book
	var coverPath, subjectsJSON, tagsJSON string
	var hasLocal, cloudSynced, deleted int
	err := row.Scan(
		&b.Hash, &b.Title, &b.Author, &b.Language, &b.Description, &b.Publisher,
		&b.PublishedAt, &b.Identifier, &subjectsJSON, &tagsJSON, &b.Series, &b.SeriesIndex, &b.Format,
		&b.FileSize, &b.ChapterCount, &b.TotalPages, &b.LocalPath, &coverPath,
		&hasLocal, &cloudSynced, &b.AddedAt, &b.LastReadAt, &b.ProgressPercent,
		&b.CurrentChapter, &b.CurrentCharOffset, &b.CurrentChapterHref, &b.CurrentChapterTitle,
		&b.UpdatedAt, &deleted,
	)
	if err != nil {
		return nil, "", err
	}
	b.Subjects = unmarshalStringSlice(subjectsJSON)
	b.Tags = unmarshalStringSlice(tagsJSON)
	b.HasLocalFile = hasLocal != 0
	b.CloudSynced = cloudSynced != 0
	b.Deleted = deleted != 0
	return &b, coverPath, nil
}

func marshalStringSlice(list []string) string {
	cleaned := make([]string, 0, len(list))
	for _, s := range list {
		if t := strings.TrimSpace(s); t != "" {
			cleaned = append(cleaned, t)
		}
	}
	raw, err := json.Marshal(cleaned)
	if err != nil {
		return "[]"
	}
	return string(raw)
}

func unmarshalStringSlice(raw string) []string {
	var out []string
	if raw == "" {
		return []string{}
	}
	if err := json.Unmarshal([]byte(raw), &out); err != nil || out == nil {
		return []string{}
	}
	return out
}

func (s *Store) getBookCollectionIDs(bookHash string) ([]string, error) {
	rows, err := s.sqlDB.Query(`SELECT collection_id FROM book_collections WHERE book_hash = ?`, bookHash)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	ids := []string{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func (s *Store) getAllBookCollectionIDs() (map[string][]string, error) {
	rows, err := s.sqlDB.Query(`SELECT book_hash, collection_id FROM book_collections`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	m := make(map[string][]string)
	for rows.Next() {
		var bh, cid string
		if err := rows.Scan(&bh, &cid); err != nil {
			return nil, err
		}
		m[bh] = append(m[bh], cid)
	}
	return m, rows.Err()
}

func boolToInt(v bool) int {
	if v {
		return 1
	}
	return 0
}
