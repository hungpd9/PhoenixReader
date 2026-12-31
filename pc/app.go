package main

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"PhoenixReader/internal/db"
	"PhoenixReader/internal/epub"
	"PhoenixReader/internal/formats"
	"PhoenixReader/internal/library"
	"PhoenixReader/internal/storage"
	"PhoenixReader/internal/syncengine"
	"PhoenixReader/internal/translate"
	"PhoenixReader/internal/tts"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// BatchImportResponse summarizes a multi-file book import operation.
type BatchImportResponse struct {
	Imported []library.ImportResult `json:"imported"`
	Errors   []string               `json:"errors"`
}

// App is the Wails-bound backend facade for PhoenixReader PC.
type App struct {
	ctx         context.Context
	mu          sync.RWMutex
	lib         *library.Service
	syncEng     *syncengine.Engine
	storageMode string
	exeDir      string
	defaultDir  string
	translator  *translate.Service
	ttsSvc      *tts.Service
}

// NewApp creates a new App instance and initializes the local library service.
func NewApp() (*App, error) {
	exeDir := storage.ExecutableDir()
	defaultDir := storage.DefaultConfigDir()
	dataDir, mode := storage.ResolveDataDir(exeDir, defaultDir)

	// One-time seamless migration if upgrading from earlier EbookSync build
	if mode == "default" {
		legacyDir := filepath.Join(filepath.Dir(defaultDir), "EbookSync")
		if _, err := os.Stat(filepath.Join(dataDir, "phoenixreader.db")); os.IsNotExist(err) {
			if _, lerr := os.Stat(filepath.Join(legacyDir, "ebooksync.db")); lerr == nil {
				_ = storage.MigrateData(legacyDir, dataDir)
			}
		}
	}

	svc, err := library.NewService(dataDir)
	if err != nil {
		return nil, err
	}
	eng := syncengine.NewEngine(svc.Store(), svc.DataDir(), svc.BooksDir(), svc.CoversDir())
	return &App{
		lib:         svc,
		syncEng:     eng,
		storageMode: mode,
		exeDir:      exeDir,
		defaultDir:  defaultDir,
		translator:  translate.NewService(),
		ttsSvc:      tts.NewServiceWithCacheDir(filepath.Join(svc.DataDir(), "tts_cache")),
	}, nil
}

func (a *App) currentLib() *library.Service {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.lib
}

func (a *App) currentSync() *syncengine.Engine {
	a.mu.RLock()
	defer a.mu.RUnlock()
	return a.syncEng
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
}

func (a *App) shutdown(_ context.Context) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.ttsSvc != nil {
		a.ttsSvc.Close()
	}
	if a.lib != nil {
		_ = a.lib.Close()
	}
}

// assetHandler serves local book covers and internal EPUB resources over HTTP.
func (a *App) assetHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path
		lib := a.currentLib()
		switch {
		case strings.HasPrefix(p, "/covers/"):
			hash := strings.TrimPrefix(p, "/covers/")
			data, ct, err := lib.ReadCoverAsset(hash)
			if err != nil {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Content-Type", ct)
			w.Header().Set("Cache-Control", "public, max-age=86400")
			_, _ = w.Write(data)
			return

		case strings.HasPrefix(p, "/epub/"):
			rest := strings.TrimPrefix(p, "/epub/")
			parts := strings.SplitN(rest, "/", 2)
			if len(parts) != 2 {
				http.NotFound(w, r)
				return
			}
			data, ct, err := lib.ReadEPUBAsset(parts[0], parts[1])
			if err != nil {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Content-Type", ct)
			w.Header().Set("Cache-Control", "public, max-age=3600")
			_, _ = w.Write(data)
			return

		case strings.HasPrefix(p, "/book-file/"):
			hash := strings.TrimPrefix(p, "/book-file/")
			fp, err := lib.GetBookLocalFile(hash)
			if err != nil {
				http.NotFound(w, r)
				return
			}
			w.Header().Set("Cache-Control", "public, max-age=3600")
			http.ServeFile(w, r, fp)
			return

		default:
			http.NotFound(w, r)
		}
	})
}

// --- Storage Location & Portable Mode ---

func (a *App) GetStorageInfo() storage.StorageInfo {
	a.mu.RLock()
	dataDir := a.lib.DataDir()
	mode := a.storageMode
	a.mu.RUnlock()
	return storage.Inspect(dataDir, mode, a.exeDir, a.defaultDir)
}

func (a *App) OpenStorageFolder() error {
	return storage.OpenInFileManager(a.currentLib().DataDir())
}

func (a *App) ChooseAndChangeStorageDir(moveExisting bool) (*storage.StorageInfo, error) {
	chosen, err := runtime.OpenDirectoryDialog(a.ctx, runtime.OpenDialogOptions{
		Title:            "Chọn thư mục lưu trữ sách và dữ liệu PhoenixReader",
		DefaultDirectory: a.currentLib().DataDir(),
	})
	if err != nil || strings.TrimSpace(chosen) == "" {
		return nil, err
	}
	return a.relocateStorage(chosen, "custom", moveExisting)
}

func (a *App) TogglePortableMode(enable bool, moveExisting bool) (*storage.StorageInfo, error) {
	if enable {
		target := filepath.Join(a.exeDir, storage.PortableDirName)
		return a.relocateStorage(target, "portable", moveExisting)
	}
	return a.relocateStorage(a.defaultDir, "default", moveExisting)
}

func (a *App) relocateStorage(targetDir, targetMode string, moveExisting bool) (*storage.StorageInfo, error) {
	a.mu.Lock()
	defer a.mu.Unlock()

	oldDir := a.lib.DataDir()
	cleanTarget := filepath.Clean(targetDir)
	if strings.EqualFold(oldDir, cleanTarget) {
		info := storage.Inspect(oldDir, a.storageMode, a.exeDir, a.defaultDir)
		return &info, nil
	}

	// Close SQLite cleanly so WAL is checkpointed before copying
	_ = a.lib.Close()

	if moveExisting {
		if err := storage.MigrateData(oldDir, cleanTarget); err != nil {
			// Roll back: reopen old service
			a.lib, _ = library.NewService(oldDir)
			return nil, err
		}
	}

	newSvc, err := library.NewService(cleanTarget)
	if err != nil {
		// Roll back: reopen old service
		a.lib, _ = library.NewService(oldDir)
		return nil, fmt.Errorf("khởi tạo thư mục lưu trữ mới thất bại: %w", err)
	}

	// Persist configuration flags
	switch targetMode {
	case "portable":
		_ = storage.SetPortableFlag(a.exeDir, true)
	case "default":
		_ = storage.SetPortableFlag(a.exeDir, false)
		_ = storage.SaveBootstrap(a.defaultDir, "")
	default:
		_ = storage.SetPortableFlag(a.exeDir, false)
		_ = storage.SaveBootstrap(a.defaultDir, cleanTarget)
	}

	a.lib = newSvc
	a.syncEng = syncengine.NewEngine(newSvc.Store(), newSvc.DataDir(), newSvc.BooksDir(), newSvc.CoversDir())
	a.storageMode = targetMode

	if moveExisting {
		storage.CleanupOldData(oldDir)
	}

	info := storage.Inspect(cleanTarget, targetMode, a.exeDir, a.defaultDir)
	return &info, nil
}

// --- Library & Import ---

func (a *App) SelectAndImportBooks() (*BatchImportResponse, error) {
	files, err := runtime.OpenMultipleFilesDialog(a.ctx, runtime.OpenDialogOptions{
		Title: "Chọn sách / tài liệu để thêm vào thư viện",
		Filters: []runtime.FileFilter{
			{
				DisplayName: "All Supported Books (EPUB, PDF, MOBI, AZW3, TXT, MD, DOCX, DOC, CBZ)",
				Pattern:     "*.epub;*.pdf;*.mobi;*.azw3;*.azw;*.prc;*.txt;*.md;*.markdown;*.docx;*.doc;*.cbz",
			},
			{DisplayName: "EPUB (*.epub)", Pattern: "*.epub"},
			{DisplayName: "PDF (*.pdf)", Pattern: "*.pdf"},
			{DisplayName: "Kindle (*.mobi, *.azw3)", Pattern: "*.mobi;*.azw3;*.azw;*.prc"},
			{DisplayName: "Documents (*.txt, *.md, *.docx, *.doc)", Pattern: "*.txt;*.md;*.markdown;*.docx;*.doc"},
			{DisplayName: "Comics (*.cbz)", Pattern: "*.cbz"},
		},
	})
	if err != nil {
		return nil, err
	}
	if len(files) == 0 {
		return &BatchImportResponse{Imported: []library.ImportResult{}, Errors: []string{}}, nil
	}
	return a.ImportBookPaths(files), nil
}

func (a *App) ImportBookPaths(paths []string) *BatchImportResponse {
	res := &BatchImportResponse{
		Imported: make([]library.ImportResult, 0, len(paths)),
		Errors:   make([]string, 0),
	}
	for _, p := range paths {
		item, err := a.currentLib().ImportEPUB(p)
		if err != nil {
			res.Errors = append(res.Errors, fmt.Sprintf("%s: %v", filepath.Base(p), err))
			continue
		}
		res.Imported = append(res.Imported, *item)
		// Auto-check & auto-push newly imported book to Cloud in the background
		if se := a.currentSync(); se != nil && se.IsConnected() && item.Book != nil {
			bookHash := item.Book.Hash
			go func() {
				_, _ = se.EnsureBookUploaded(context.Background(), bookHash)
			}()
		}
	}
	return res
}

func (a *App) ListBooks(filter db.ListBooksFilter) ([]db.Book, error) {
	return a.currentLib().ListBooks(filter)
}

func (a *App) DeleteBooks(hashes []string) error {
	return a.currentLib().DeleteBooks(hashes)
}

func (a *App) DeleteBooksWithOptions(opts db.DeleteBookOptions) error {
	return a.currentLib().DeleteBooksWithOptions(opts)
}

func (a *App) GetBookDetails(hash string) (*db.Book, error) {
	return a.currentLib().GetBookDetails(hash)
}

func (a *App) UpdateBookMetadata(u db.BookMetadataUpdate) (*db.Book, error) {
	return a.currentLib().UpdateBookMetadata(u)
}

func (a *App) ExportBookDialog(hash string) (string, error) {
	book, err := a.currentLib().GetBookDetails(hash)
	if err != nil {
		return "", err
	}
	ext := formats.FileExtForFormat(book.Format)
	safeName := sanitizeFilename(book.Title) + ext
	dest, err := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{
		Title:           "Xuất file sách",
		DefaultFilename: safeName,
		Filters: []runtime.FileFilter{
			{DisplayName: fmt.Sprintf("%s File (*%s)", strings.ToUpper(book.Format), ext), Pattern: "*" + ext},
		},
	})
	if err != nil || dest == "" {
		return "", err
	}
	if err := a.currentLib().ExportBookEPUB(hash, dest); err != nil {
		return "", err
	}
	return dest, nil
}

func (a *App) ExportNotesMarkdownDialog(hash string) (string, error) {
	book, err := a.currentLib().GetBookDetails(hash)
	if err != nil {
		return "", err
	}
	safeName := sanitizeFilename(book.Title) + " - Notes.md"
	dest, err := runtime.SaveFileDialog(a.ctx, runtime.SaveDialogOptions{
		Title:           "Xuất Highlights & Ghi chú (Markdown)",
		DefaultFilename: safeName,
		Filters: []runtime.FileFilter{
			{DisplayName: "Markdown (*.md)", Pattern: "*.md"},
		},
	})
	if err != nil || dest == "" {
		return "", err
	}
	if err := a.currentLib().ExportNotesMarkdown(hash, dest); err != nil {
		return "", err
	}
	return dest, nil
}

func sanitizeFilename(name string) string {
	replacer := strings.NewReplacer("\\", "_", "/", "_", ":", "_", "*", "_", "?", "_", "\"", "_", "<", "_", ">", "_", "|", "_")
	out := strings.TrimSpace(replacer.Replace(name))
	if out == "" {
		return "ebook"
	}
	return out
}

// --- Reader ---

func (a *App) ListReadingHistory(hash string) ([]db.ReadingHistoryEntry, error) {
	return a.currentLib().ListReadingHistory(hash)
}

func (a *App) PushReadingHistory(entry db.ReadingHistoryEntry) ([]db.ReadingHistoryEntry, error) {
	return a.currentLib().PushReadingHistory(entry)
}

func (a *App) OpenBook(hash string) (*library.OpenBookPayload, error) {
	lib := a.currentLib()
	se := a.currentSync()
	if se != nil && se.IsConnected() {
		// If cloud-only book (☁↓), lazily download before opening
		if b, err := lib.Store().GetBook(hash); err == nil && b != nil && !b.HasLocalFile {
			if _, dlErr := se.DownloadBookFromCloud(context.Background(), hash); dlErr != nil {
				return nil, fmt.Errorf("không thể tải sách từ Cloud: %w", dlErr)
			}
		}
		// Pull & merge latest state from Cloud (best-effort)
		_ = se.SyncBookState(context.Background(), hash)
	}

	payload, err := lib.OpenBook(hash)
	if err != nil {
		return nil, err
	}

	// Auto-push local book in background if it hasn't been synced to Cloud yet
	if se != nil && se.IsConnected() && payload.Book != nil && !payload.Book.CloudSynced {
		go func() {
			_, _ = se.EnsureBookUploaded(context.Background(), hash)
		}()
	}
	return payload, nil
}

func (a *App) GetChapter(hash string, chapterIndex int) (*epub.ChapterContent, error) {
	return a.currentLib().GetChapter(hash, chapterIndex)
}

func (a *App) SaveProgress(p db.ProgressUpdate) error {
	return a.currentLib().SaveProgress(p)
}

func (a *App) SearchInBook(hash, query string) ([]epub.SearchHit, error) {
	return a.currentLib().SearchInBook(hash, query)
}

// --- Collections / Groups ---

func (a *App) ListCollections() ([]db.Collection, error) {
	return a.currentLib().ListCollections()
}

func (a *App) CreateCollection(name string) (*db.Collection, error) {
	return a.currentLib().CreateCollection(name)
}

func (a *App) RenameCollection(id, name string) error {
	return a.currentLib().RenameCollection(id, name)
}

func (a *App) DeleteCollection(id string) error {
	return a.currentLib().DeleteCollection(id)
}

func (a *App) SetBookCollections(bookHash string, collectionIDs []string) error {
	return a.currentLib().SetBookCollections(bookHash, collectionIDs)
}

// --- Bookmarks & Highlights ---

func (a *App) AddBookmark(bm db.Bookmark) (*db.Bookmark, error) {
	return a.currentLib().AddBookmark(bm)
}

func (a *App) DeleteBookmark(bookHash, id string) error {
	return a.currentLib().DeleteBookmark(bookHash, id)
}

func (a *App) SaveHighlight(h db.Highlight) (*db.Highlight, error) {
	return a.currentLib().SaveHighlight(h)
}

func (a *App) DeleteHighlight(bookHash, id string) error {
	return a.currentLib().DeleteHighlight(bookHash, id)
}

// --- Translation (Google + Microsoft Free) ---

func (a *App) Translate(text, provider, targetLang string) (*translate.Result, error) {
	ctx := a.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	return a.translator.Translate(ctx, text, provider, targetLang)
}

// --- Cloud Sync (Google Drive & Box.com) ---

func (a *App) GetCloudSyncStatus() syncengine.SyncStatus {
	return a.currentSync().GetStatus()
}

func (a *App) ConnectCloudProvider(provider, clientID, clientSecret string) (syncengine.SyncStatus, error) {
	ctx := a.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	return a.currentSync().Connect(ctx, provider, clientID, clientSecret, func(u string) {
		runtime.BrowserOpenURL(a.ctx, u)
	})
}

func (a *App) DisconnectCloudProvider() error {
	return a.currentSync().Disconnect()
}

func (a *App) SyncCloudNow() (*syncengine.SyncReport, error) {
	ctx := a.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	return a.currentSync().SyncAll(ctx)
}

func (a *App) UploadBookToCloud(hash string) (bool, error) {
	ctx := a.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	return a.currentSync().EnsureBookUploaded(ctx, hash)
}

func (a *App) DownloadBookFromCloud(hash string) error {
	ctx := a.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	_, err := a.currentSync().DownloadBookFromCloud(ctx, hash)
	return err
}

func (a *App) CreateBookShareLink(hash string, ttlHours int) (*syncengine.ShareLinkResult, error) {
	ctx := a.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	return a.currentSync().CreateBookShareLink(ctx, hash, ttlHours)
}

func (a *App) GeneratePairingQR(includeToken bool) (*syncengine.PairingQRResult, error) {
	settings, _ := a.currentLib().GetReaderSettings()
	return a.currentSync().GeneratePairingQR(includeToken, settings)
}

// --- Text-to-Speech (Piper Offline AI + Edge Neural TTS) ---

func (a *App) ListTTSVoices() []tts.VoiceInfo {
	return a.ttsSvc.ListVoices()
}

func (a *App) SynthesizeTTS(text, voiceID string, rate float64) (*tts.SynthesizeResult, error) {
	ctx := a.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	return a.ttsSvc.Synthesize(ctx, text, voiceID, rate)
}

func (a *App) ListPiperVoices() []tts.PiperVoiceStatus {
	return a.ttsSvc.ListPiperVoices()
}

func (a *App) DownloadPiperVoice(voiceID string) error {
	ctx := a.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	return a.ttsSvc.DownloadPiperVoice(ctx, voiceID)
}

func (a *App) DeletePiperVoice(voiceID string) error {
	return a.ttsSvc.DeletePiperVoice(voiceID)
}

// --- Settings ---

func (a *App) GetReaderSettings() (db.ReaderSettings, error) {
	return a.currentLib().GetReaderSettings()
}

func (a *App) SaveReaderSettings(cfg db.ReaderSettings) error {
	return a.currentLib().SaveReaderSettings(cfg)
}
