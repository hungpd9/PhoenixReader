package syncengine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"PhoenixReader/internal/db"
	"PhoenixReader/internal/formats"
)

const rootCloudFolder = "PhoenixReader"

// Engine orchestrates local-first synchronization with Google Drive or Box.com.
type Engine struct {
	mu        sync.Mutex
	store     *db.Store
	dataDir   string
	booksDir  string
	coversDir string
	tokens    *TokenManager
	provider  Provider

	syncing   bool
	lastError string
}

// NewEngine creates a sync engine backed by the active SQLite store and data directories.
func NewEngine(store *db.Store, dataDir, booksDir, coversDir string) *Engine {
	tm := NewTokenManager(dataDir)
	eng := &Engine{
		store:     store,
		dataDir:   dataDir,
		booksDir:  booksDir,
		coversDir: coversDir,
		tokens:    tm,
	}
	eng.initProviderFromTokens()
	return eng
}

// NewEngineWithProvider creates an engine with an injected Provider (useful for unit tests).
func NewEngineWithProvider(store *db.Store, dataDir, booksDir, coversDir string, p Provider) *Engine {
	return &Engine{
		store:     store,
		dataDir:   dataDir,
		booksDir:  booksDir,
		coversDir: coversDir,
		tokens:    NewTokenManager(dataDir),
		provider:  p,
	}
}

func (e *Engine) initProviderFromTokens() {
	cfg := e.tokens.GetConfig()
	if cfg == nil || cfg.AccessToken == "" {
		e.provider = nil
		return
	}
	switch cfg.Provider {
	case "box":
		e.provider = NewBoxProvider(e.tokens)
	default:
		e.provider = NewGoogleDriveProvider(e.tokens)
	}
}

func (e *Engine) IsConnected() bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.provider != nil
}

func (e *Engine) GetStatus() SyncStatus {
	e.mu.Lock()
	defer e.mu.Unlock()
	st := SyncStatus{
		Syncing:      e.syncing,
		LastError:    e.lastError,
		PendingQueue: e.store.CountSyncQueue(),
		RedirectURI:  OAuthRedirectURI,
	}
	if cfg := e.tokens.GetConfig(); cfg != nil {
		st.Connected = cfg.AccessToken != ""
		st.Provider = cfg.Provider
		st.AccountEmail = cfg.AccountEmail
		st.LastSyncAt = cfg.LastSyncAt
		st.ClientID = cfg.ClientID
		st.HasClientSecret = cfg.ClientSecret != ""
	}
	return st
}

// Connect runs the interactive OAuth 2.0 PKCE browser login and persists the token.
func (e *Engine) Connect(ctx context.Context, provider, clientID, clientSecret string, openBrowser func(string)) (SyncStatus, error) {
	cfg, err := RunPKCEAuthFlow(ctx, provider, clientID, clientSecret, openBrowser)
	if err != nil {
		e.mu.Lock()
		e.lastError = err.Error()
		e.mu.Unlock()
		return e.GetStatus(), err
	}
	if err := e.tokens.Save(cfg); err != nil {
		return e.GetStatus(), err
	}
	e.mu.Lock()
	e.lastError = ""
	e.initProviderFromTokens()
	e.mu.Unlock()
	return e.GetStatus(), nil
}

func (e *Engine) Disconnect() error {
	e.mu.Lock()
	e.provider = nil
	e.lastError = ""
	e.mu.Unlock()
	return e.tokens.Save(nil)
}

func (e *Engine) activeProvider() (Provider, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.provider == nil {
		return nil, errors.New("chưa kết nối Google Drive hoặc Box.com")
	}
	return e.provider, nil
}

// SyncAll performs a full bidirectional sync: library manifest, pending uploads/deletes, covers, and states.
func (e *Engine) SyncAll(ctx context.Context) (*SyncReport, error) {
	prov, err := e.activeProvider()
	if err != nil {
		return nil, err
	}

	e.mu.Lock()
	if e.syncing {
		e.mu.Unlock()
		return nil, errors.New("đang đồng bộ, vui lòng chờ")
	}
	e.syncing = true
	e.lastError = ""
	e.mu.Unlock()

	defer func() {
		e.mu.Lock()
		e.syncing = false
		e.mu.Unlock()
	}()

	report := &SyncReport{}
	rootID, err := prov.EnsureFolderPath(ctx, rootCloudFolder)
	if err != nil {
		e.recordError(err)
		return nil, err
	}
	booksFolderID, err := prov.EnsureFolderPath(ctx, rootCloudFolder, "books")
	if err != nil {
		e.recordError(err)
		return nil, err
	}
	coversFolderID, err := prov.EnsureFolderPath(ctx, rootCloudFolder, "covers")
	if err != nil {
		e.recordError(err)
		return nil, err
	}
	stateFolderID, err := prov.EnsureFolderPath(ctx, rootCloudFolder, "state")
	if err != nil {
		e.recordError(err)
		return nil, err
	}

	// 1. Pull remote library.json & merge with local library
	remoteLib, err := e.downloadLibraryJSON(ctx, prov, rootID)
	if err != nil {
		e.recordError(err)
		return nil, err
	}
	localLib, err := e.buildLocalLibraryJSON()
	if err != nil {
		e.recordError(err)
		return nil, err
	}
	mergedLib := MergeLibrary(localLib, remoteLib)

	// Apply remote collections and remote-only books to local SQLite
	if err := e.applyMergedLibraryLocally(ctx, prov, coversFolderID, mergedLib, report); err != nil {
		e.recordError(err)
		return nil, err
	}

	// 2. Process sync_queue (auto-check/auto-push books, states, and cloud deletes)
	queue, err := e.store.ListSyncQueue()
	if err != nil {
		e.recordError(err)
		return nil, err
	}
	for _, item := range queue {
		switch item.Action {
		case "push_book":
			uploaded, err := e.ensureBookUploadedLocked(ctx, prov, booksFolderID, coversFolderID, item.BookHash)
			if err != nil {
				continue
			}
			if uploaded {
				report.UploadedBooks++
			}
			_ = e.store.DeleteSyncQueueItem(item.ID)

		case "push_state":
			if err := e.syncBookStateLocked(ctx, prov, stateFolderID, item.BookHash); err != nil {
				continue
			}
			report.SyncedStates++
			_ = e.store.DeleteSyncQueueItem(item.ID)

		case "delete_book_cloud":
			if err := e.deleteRemoteBookFiles(ctx, prov, booksFolderID, coversFolderID, item.BookHash); err == nil {
				report.DeletedRemote++
				_ = e.store.DeleteSyncQueueItem(item.ID)
			}

		case "delete_state_cloud":
			if f, _ := prov.FindFile(ctx, stateFolderID, item.BookHash+".json"); f != nil {
				_ = prov.DeleteFile(ctx, f.ID)
			}
			_ = e.store.DeleteSyncQueueItem(item.ID)

		case "push_library":
			_ = e.store.DeleteSyncQueueItem(item.ID)
		}
	}

	// 3. Also auto-push any local unsynced non-deleted books that aren't on cloud yet
	allBooks, _ := e.store.ListAllBooksIncludingDeleted()
	for _, b := range allBooks {
		if b.Deleted || !b.HasLocalFile || b.CloudSynced {
			continue
		}
		uploaded, err := e.ensureBookUploadedLocked(ctx, prov, booksFolderID, coversFolderID, b.Hash)
		if err == nil && uploaded {
			report.UploadedBooks++
		}
	}

	// 4. Re-build final library.json and upload to Cloud
	finalLocal, err := e.buildLocalLibraryJSON()
	if err == nil {
		finalMerged := MergeLibrary(finalLocal, mergedLib)
		if raw, err := json.MarshalIndent(finalMerged, "", "  "); err == nil {
			if _, err := prov.UploadBytes(ctx, rootID, "library.json", "application/json", raw); err != nil {
				e.recordError(err)
				return nil, err
			}
		}
	}

	report.CompletedAt = db.NowMillis()
	e.tokens.UpdateLastSync(report.CompletedAt)
	return report, nil
}

// EnsureBookUploaded checks if the book already exists on Cloud; if not, uploads book + cover.
func (e *Engine) EnsureBookUploaded(ctx context.Context, hash string) (bool, error) {
	prov, err := e.activeProvider()
	if err != nil {
		return false, err
	}
	booksFolderID, err := prov.EnsureFolderPath(ctx, rootCloudFolder, "books")
	if err != nil {
		return false, err
	}
	coversFolderID, err := prov.EnsureFolderPath(ctx, rootCloudFolder, "covers")
	if err != nil {
		return false, err
	}
	uploaded, err := e.ensureBookUploadedLocked(ctx, prov, booksFolderID, coversFolderID, hash)
	if err != nil {
		return false, err
	}
	// Update library.json manifest so other devices immediately see the new book
	if rootID, err := prov.EnsureFolderPath(ctx, rootCloudFolder); err == nil {
		if localLib, err := e.buildLocalLibraryJSON(); err == nil {
			remoteLib, _ := e.downloadLibraryJSON(ctx, prov, rootID)
			merged := MergeLibrary(localLib, remoteLib)
			if raw, err := json.MarshalIndent(merged, "", "  "); err == nil {
				_, _ = prov.UploadBytes(ctx, rootID, "library.json", "application/json", raw)
			}
		}
	}
	return uploaded, nil
}

func (e *Engine) ensureBookUploadedLocked(ctx context.Context, prov Provider, booksFolderID, coversFolderID, hash string) (bool, error) {
	book, err := e.store.GetBook(hash)
	if err != nil || book == nil || book.Deleted || !book.HasLocalFile || book.LocalPath == "" {
		return false, nil
	}

	remoteName := hash + formats.FileExtForFormat(book.Format)
	existing, err := prov.FindFile(ctx, booksFolderID, remoteName)
	if err != nil {
		return false, err
	}
	uploaded := false
	if existing == nil {
		if _, err := prov.UploadFromFile(ctx, booksFolderID, remoteName, "application/octet-stream", book.LocalPath); err != nil {
			return false, err
		}
		uploaded = true
	}

	// Upload cover if local cover exists and remote cover is absent
	if coverRel, err := e.store.GetBookCoverPath(hash); err == nil && coverRel != "" {
		coverPath := filepath.Join(e.coversDir, filepath.Base(coverRel))
		if _, stErr := os.Stat(coverPath); stErr == nil {
			if covExisting, _ := prov.FindFile(ctx, coversFolderID, filepath.Base(coverRel)); covExisting == nil {
				_, _ = prov.UploadFromFile(ctx, coversFolderID, filepath.Base(coverRel), "image/jpeg", coverPath)
			}
		}
	}

	_ = e.store.MarkBookCloudSynced(hash, true)
	return uploaded, nil
}

// DownloadBookFromCloud downloads a cloud-only book file to local storage.
func (e *Engine) DownloadBookFromCloud(ctx context.Context, hash string) (string, error) {
	prov, err := e.activeProvider()
	if err != nil {
		return "", err
	}
	book, err := e.store.GetBook(hash)
	if err != nil || book == nil {
		return "", fmt.Errorf("không tìm thấy sách %s", hash)
	}
	booksFolderID, err := prov.EnsureFolderPath(ctx, rootCloudFolder, "books")
	if err != nil {
		return "", err
	}
	remoteName := hash + formats.FileExtForFormat(book.Format)
	f, err := prov.FindFile(ctx, booksFolderID, remoteName)
	if err != nil {
		return "", err
	}
	if f == nil {
		return "", fmt.Errorf("không tìm thấy file %s trên Cloud", remoteName)
	}

	destPath := filepath.Join(e.booksDir, remoteName)
	if err := prov.DownloadToFile(ctx, f.ID, destPath); err != nil {
		return "", err
	}
	_ = e.store.MarkBookLocalFile(hash, destPath, true)
	_ = e.store.MarkBookCloudSynced(hash, true)
	return destPath, nil
}

// SyncBookState pulls, merges, and pushes state/{hash}.json for a single book.
func (e *Engine) SyncBookState(ctx context.Context, hash string) error {
	prov, err := e.activeProvider()
	if err != nil {
		return err
	}
	stateFolderID, err := prov.EnsureFolderPath(ctx, rootCloudFolder, "state")
	if err != nil {
		return err
	}
	return e.syncBookStateLocked(ctx, prov, stateFolderID, hash)
}

func (e *Engine) syncBookStateLocked(ctx context.Context, prov Provider, stateFolderID, hash string) error {
	book, err := e.store.GetBook(hash)
	if err != nil || book == nil {
		return nil
	}

	localState, err := e.buildLocalBookState(book)
	if err != nil {
		return err
	}

	var remoteState *CloudBookState
	if rf, err := prov.FindFile(ctx, stateFolderID, hash+".json"); err == nil && rf != nil {
		if raw, err := prov.DownloadBytes(ctx, rf.ID); err == nil {
			var parsed CloudBookState
			if json.Unmarshal(raw, &parsed) == nil {
				remoteState = &parsed
			}
		}
	}

	merged := MergeBookState(localState, remoteState)
	// Apply merged state back to local SQLite
	if merged.Progress != nil {
		_ = e.store.ApplySyncedProgress(
			hash,
			merged.Progress.ChapterIndex,
			merged.Progress.ChapterHref,
			merged.Progress.ChapterTitle,
			merged.Progress.CharOffset,
			merged.Progress.ProgressPercent,
			merged.Progress.UpdatedAt,
		)
	}
	for _, h := range merged.Highlights {
		_ = e.store.ApplySyncedHighlight(h)
	}
	for _, bm := range merged.Bookmarks {
		_ = e.store.ApplySyncedBookmark(bm)
	}

	raw, err := json.MarshalIndent(merged, "", "  ")
	if err != nil {
		return err
	}
	_, err = prov.UploadBytes(ctx, stateFolderID, hash+".json", "application/json", raw)
	return err
}

// CreateBookShareLink ensures the book is on Cloud and creates an expiring share link.
func (e *Engine) CreateBookShareLink(ctx context.Context, hash string, ttlHours int) (*ShareLinkResult, error) {
	prov, err := e.activeProvider()
	if err != nil {
		return nil, err
	}
	book, err := e.store.GetBook(hash)
	if err != nil || book == nil {
		return nil, fmt.Errorf("không tìm thấy sách")
	}

	booksFolderID, err := prov.EnsureFolderPath(ctx, rootCloudFolder, "books")
	if err != nil {
		return nil, err
	}
	coversFolderID, err := prov.EnsureFolderPath(ctx, rootCloudFolder, "covers")
	if err != nil {
		return nil, err
	}

	// Auto-upload first if not yet on Cloud
	if _, err := e.ensureBookUploadedLocked(ctx, prov, booksFolderID, coversFolderID, hash); err != nil {
		return nil, err
	}

	remoteName := hash + formats.FileExtForFormat(book.Format)
	f, err := prov.FindFile(ctx, booksFolderID, remoteName)
	if err != nil || f == nil {
		return nil, fmt.Errorf("không tìm thấy file sách trên Cloud để chia sẻ")
	}
	return prov.CreateExpiringShareLink(ctx, f.ID, ttlHours)
}

// --- Internal helpers ---

func (e *Engine) recordError(err error) {
	if err == nil {
		return
	}
	e.mu.Lock()
	e.lastError = err.Error()
	e.mu.Unlock()
}

func (e *Engine) downloadLibraryJSON(ctx context.Context, prov Provider, rootID string) (*CloudLibrary, error) {
	f, err := prov.FindFile(ctx, rootID, "library.json")
	if err != nil || f == nil {
		return nil, err
	}
	raw, err := prov.DownloadBytes(ctx, f.ID)
	if err != nil {
		return nil, err
	}
	var lib CloudLibrary
	if err := json.Unmarshal(raw, &lib); err != nil {
		return nil, err
	}
	if lib.Books == nil {
		lib.Books = make(map[string]CloudBook)
	}
	return &lib, nil
}

func (e *Engine) buildLocalLibraryJSON() (*CloudLibrary, error) {
	books, err := e.store.ListAllBooksIncludingDeleted()
	if err != nil {
		return nil, err
	}
	cols, err := e.store.ListAllCollectionsIncludingDeleted()
	if err != nil {
		return nil, err
	}

	lib := &CloudLibrary{
		SchemaVersion: 1,
		UpdatedAt:     db.NowMillis(),
		Collections:   make([]CloudCollection, 0, len(cols)),
		Books:         make(map[string]CloudBook, len(books)),
	}
	for _, c := range cols {
		lib.Collections = append(lib.Collections, CloudCollection{
			ID:        c.ID,
			Name:      c.Name,
			SortOrder: c.SortOrder,
			CreatedAt: c.CreatedAt,
			UpdatedAt: c.UpdatedAt,
			Deleted:   c.Deleted,
		})
	}
	for _, b := range books {
		covExt := ""
		if covRel, err := e.store.GetBookCoverPath(b.Hash); err == nil && covRel != "" {
			covExt = filepath.Ext(covRel)
		}
		lib.Books[b.Hash] = CloudBook{
			Hash:            b.Hash,
			Title:           b.Title,
			Author:          b.Author,
			Publisher:       b.Publisher,
			PublishedAt:     b.PublishedAt,
			Identifier:      b.Identifier,
			Language:        b.Language,
			Description:     b.Description,
			Subjects:        b.Subjects,
			Tags:            b.Tags,
			Series:          b.Series,
			SeriesIndex:     b.SeriesIndex,
			Format:          b.Format,
			FileSize:        b.FileSize,
			ChapterCount:    b.ChapterCount,
			TotalPages:      b.TotalPages,
			HasCover:        b.HasCover,
			CoverExt:        covExt,
			CollectionIDs:   b.CollectionIDs,
			AddedAt:         b.AddedAt,
			LastReadAt:      b.LastReadAt,
			ProgressPercent: b.ProgressPercent,
			UpdatedAt:       b.UpdatedAt,
			Deleted:         b.Deleted,
		}
	}
	return lib, nil
}

func (e *Engine) applyMergedLibraryLocally(ctx context.Context, prov Provider, coversFolderID string, merged *CloudLibrary, report *SyncReport) error {
	for _, c := range merged.Collections {
		_ = e.store.ApplySyncedCollection(db.Collection{
			ID:        c.ID,
			Name:      c.Name,
			SortOrder: c.SortOrder,
			CreatedAt: c.CreatedAt,
			UpdatedAt: c.UpdatedAt,
			Deleted:   c.Deleted,
		})
	}

	for hash, cb := range merged.Books {
		existing, _ := e.store.GetBook(hash)
		if existing == nil {
			if cb.Deleted {
				continue
			}
			// Remote-only book: register in SQLite with HasLocalFile = false (displays ☁↓ on shelf)
			coverRel := ""
			if cb.HasCover {
				ext := cb.CoverExt
				if ext == "" {
					ext = ".jpg"
				}
				covName := hash + ext
				if cf, err := prov.FindFile(ctx, coversFolderID, covName); err == nil && cf != nil {
					dest := filepath.Join(e.coversDir, covName)
					if err := prov.DownloadToFile(ctx, cf.ID, dest); err == nil {
						coverRel = covName
					}
				}
			}
			newBook := &db.Book{
				Hash:            cb.Hash,
				Title:           cb.Title,
				Author:          cb.Author,
				Publisher:       cb.Publisher,
				PublishedAt:     cb.PublishedAt,
				Identifier:      cb.Identifier,
				Language:        cb.Language,
				Description:     cb.Description,
				Subjects:        cb.Subjects,
				Tags:            cb.Tags,
				Series:          cb.Series,
				SeriesIndex:     cb.SeriesIndex,
				Format:          cb.Format,
				FileSize:        cb.FileSize,
				ChapterCount:    cb.ChapterCount,
				TotalPages:      cb.TotalPages,
				HasCover:        coverRel != "",
				HasLocalFile:    false,
				CloudSynced:     true,
				AddedAt:         cb.AddedAt,
				LastReadAt:      cb.LastReadAt,
				ProgressPercent: cb.ProgressPercent,
				UpdatedAt:       cb.UpdatedAt,
				Deleted:         false,
			}
			if err := e.store.UpsertBook(newBook, coverRel); err == nil {
				if len(cb.CollectionIDs) > 0 {
					_ = e.store.SetBookCollections(hash, cb.CollectionIDs)
				}
				report.DownloadedMeta++
			}
		} else if cb.UpdatedAt > existing.UpdatedAt {
			// Apply newer metadata/progress from remote device
			existing.Title = cb.Title
			existing.Author = cb.Author
			existing.Publisher = cb.Publisher
			existing.PublishedAt = cb.PublishedAt
			existing.Identifier = cb.Identifier
			existing.Language = cb.Language
			existing.Description = cb.Description
			existing.Subjects = cb.Subjects
			existing.Tags = cb.Tags
			existing.Series = cb.Series
			existing.SeriesIndex = cb.SeriesIndex
			existing.LastReadAt = max(existing.LastReadAt, cb.LastReadAt)
			if cb.LastReadAt >= existing.LastReadAt {
				existing.ProgressPercent = cb.ProgressPercent
			}
			existing.Deleted = cb.Deleted
			existing.UpdatedAt = cb.UpdatedAt
			covRel, _ := e.store.GetBookCoverPath(hash)
			_ = e.store.UpsertBook(existing, covRel)
		}
	}
	return nil
}

func (e *Engine) buildLocalBookState(book *db.Book) (*CloudBookState, error) {
	hls, err := e.store.ListAllHighlightsIncludingDeleted(book.Hash)
	if err != nil {
		return nil, err
	}
	bms, err := e.store.ListAllBookmarksIncludingDeleted(book.Hash)
	if err != nil {
		return nil, err
	}
	st := &CloudBookState{
		SchemaVersion: 1,
		BookHash:      book.Hash,
		UpdatedAt:     book.UpdatedAt,
		Highlights:    hls,
		Bookmarks:     bms,
	}
	if book.LastReadAt > 0 || book.ProgressPercent > 0 {
		st.Progress = &CloudProgress{
			ChapterHref:     book.CurrentChapterHref,
			ChapterIndex:    book.CurrentChapter,
			ChapterTitle:    book.CurrentChapterTitle,
			CharOffset:      book.CurrentCharOffset,
			ProgressPercent: book.ProgressPercent,
			DeviceID:        "pc-windows",
			UpdatedAt:       book.LastReadAt,
		}
	}
	return st, nil
}

func (e *Engine) deleteRemoteBookFiles(ctx context.Context, prov Provider, booksFolderID, coversFolderID, hash string) error {
	book, _ := e.store.GetBook(hash)
	ext := ".epub"
	if book != nil && book.Format != "" {
		ext = formats.FileExtForFormat(book.Format)
	}
	if f, _ := prov.FindFile(ctx, booksFolderID, hash+ext); f != nil {
		if err := prov.DeleteFile(ctx, f.ID); err != nil {
			return err
		}
	}
	for _, cExt := range []string{".jpg", ".png", ".webp"} {
		if cf, _ := prov.FindFile(ctx, coversFolderID, hash+cExt); cf != nil {
			_ = prov.DeleteFile(ctx, cf.ID)
		}
	}
	return nil
}
