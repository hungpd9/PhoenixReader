package syncengine

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"PhoenixReader/internal/db"
)

type memoryProvider struct {
	mu    sync.Mutex
	files map[string][]byte // "folder/name" -> bytes
}

func newMemoryProvider() *memoryProvider {
	return &memoryProvider{files: make(map[string][]byte)}
}

func (m *memoryProvider) Name() string { return "mock" }

func (m *memoryProvider) EnsureFolderPath(_ context.Context, segments ...string) (string, error) {
	return strings.Join(segments, "/"), nil
}

func (m *memoryProvider) ListFiles(_ context.Context, folderID string) ([]CloudFile, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	prefix := folderID + "/"
	var out []CloudFile
	for k, v := range m.files {
		if strings.HasPrefix(k, prefix) {
			name := strings.TrimPrefix(k, prefix)
			if !strings.Contains(name, "/") {
				out = append(out, CloudFile{ID: k, Name: name, Size: int64(len(v))})
			}
		}
	}
	return out, nil
}

func (m *memoryProvider) FindFile(_ context.Context, folderID, name string) (*CloudFile, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	key := folderID + "/" + name
	v, ok := m.files[key]
	if !ok {
		return nil, nil
	}
	return &CloudFile{ID: key, Name: name, Size: int64(len(v))}, nil
}

func (m *memoryProvider) DownloadBytes(_ context.Context, fileID string) ([]byte, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]byte(nil), m.files[fileID]...), nil
}

func (m *memoryProvider) DownloadToFile(_ context.Context, fileID, destPath string) error {
	m.mu.Lock()
	data := append([]byte(nil), m.files[fileID]...)
	m.mu.Unlock()
	return os.WriteFile(destPath, data, 0o644)
}

func (m *memoryProvider) UploadBytes(_ context.Context, folderID, name, _ string, data []byte) (*CloudFile, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	key := folderID + "/" + name
	m.files[key] = append([]byte(nil), data...)
	return &CloudFile{ID: key, Name: name, Size: int64(len(data))}, nil
}

func (m *memoryProvider) UploadFromFile(ctx context.Context, folderID, name, mime, srcPath string) (*CloudFile, error) {
	data, err := os.ReadFile(srcPath)
	if err != nil {
		return nil, err
	}
	return m.UploadBytes(ctx, folderID, name, mime, data)
}

func (m *memoryProvider) DeleteFile(_ context.Context, fileID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.files, fileID)
	return nil
}

func (m *memoryProvider) CreateExpiringShareLink(_ context.Context, fileID string, ttlHours int) (*ShareLinkResult, error) {
	return &ShareLinkResult{
		URL:      "https://mock.cloud/share/" + fileID,
		Provider: "mock",
		FileID:   fileID,
	}, nil
}

func TestMergeAndFullSyncCycle(t *testing.T) {
	dataDir := t.TempDir()
	booksDir := filepath.Join(dataDir, "books")
	coversDir := filepath.Join(dataDir, "covers")
	_ = os.MkdirAll(booksDir, 0o755)
	_ = os.MkdirAll(coversDir, 0o755)

	store, err := db.Open(filepath.Join(dataDir, "test.db"))
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	defer store.Close()

	// Seed 1 local book that is not yet on Cloud
	localBookPath := filepath.Join(booksDir, "hash_local.epub")
	_ = os.WriteFile(localBookPath, []byte("local-epub-bytes"), 0o644)
	_ = store.UpsertBook(&db.Book{
		Hash: "hash_local", Title: "Local Novel", Author: "Author 1", Format: "epub",
		LocalPath: localBookPath, HasLocalFile: true, CloudSynced: false, AddedAt: 1000, UpdatedAt: 1000,
	}, "")
	_ = store.EnqueueSync("hash_local", "push_book")

	// Seed 1 remote-only book in mock Cloud library.json
	prov := newMemoryProvider()
	remoteLib := CloudLibrary{
		SchemaVersion: 1,
		UpdatedAt:     2000,
		Books: map[string]CloudBook{
			"hash_remote": {
				Hash: "hash_remote", Title: "Android Novel", Author: "Author 2",
				Format: "epub", AddedAt: 1500, LastReadAt: 1900, ProgressPercent: 34.5, UpdatedAt: 1900,
			},
		},
	}
	rawLib, _ := json.Marshal(remoteLib)
	_, _ = prov.UploadBytes(context.Background(), rootCloudFolder, "library.json", "application/json", rawLib)
	_, _ = prov.UploadBytes(context.Background(), rootCloudFolder+"/books", "hash_remote.epub", "application/octet-stream", []byte("remote-epub-bytes"))

	eng := NewEngineWithProvider(store, dataDir, booksDir, coversDir, prov)

	// 1. Run full SyncAll
	report, err := eng.SyncAll(context.Background())
	if err != nil {
		t.Fatalf("SyncAll failed: %v", err)
	}
	if report.UploadedBooks != 1 || report.DownloadedMeta != 1 {
		t.Fatalf("unexpected sync report: %+v", report)
	}

	// Verify local book is now marked cloud_synced = true & present on mock provider
	localAfter, _ := store.GetBook("hash_local")
	if !localAfter.CloudSynced {
		t.Fatalf("expected hash_local to be marked CloudSynced")
	}
	if f, _ := prov.FindFile(context.Background(), rootCloudFolder+"/books", "hash_local.epub"); f == nil {
		t.Fatalf("expected hash_local.epub uploaded to cloud")
	}

	// Verify remote-only book appears locally with HasLocalFile = false (☁↓)
	remoteAfter, _ := store.GetBook("hash_remote")
	if remoteAfter == nil || remoteAfter.HasLocalFile || !remoteAfter.CloudSynced {
		t.Fatalf("expected hash_remote as cloud-only book, got %+v", remoteAfter)
	}

	// 2. Lazy download remote book on open
	dlPath, err := eng.DownloadBookFromCloud(context.Background(), "hash_remote")
	if err != nil || dlPath == "" {
		t.Fatalf("DownloadBookFromCloud failed: %v", err)
	}
	remoteDownloaded, _ := store.GetBook("hash_remote")
	if !remoteDownloaded.HasLocalFile {
		t.Fatalf("expected hash_remote HasLocalFile = true after download")
	}

	// 3. Expiring Share Link
	share, err := eng.CreateBookShareLink(context.Background(), "hash_local", 24)
	if err != nil || !strings.Contains(share.URL, "hash_local.epub") {
		t.Fatalf("CreateBookShareLink failed: %+v (%v)", share, err)
	}

	// 4. QR Sync Pairing payload generation
	_ = eng.tokens.Save(&AuthConfig{
		Provider:     "gdrive",
		ClientID:     "test-client-id",
		ClientSecret: "test-secret",
		RefreshToken: "1//mock-refresh-token",
		AccountEmail: "reader@example.com",
	})
	qrRes, err := eng.GeneratePairingQR(true, db.DefaultReaderSettings())
	if err != nil || !strings.HasPrefix(qrRes.PNGDataURI, "data:image/png;base64,") || !strings.HasPrefix(qrRes.DeepLink, "phoenixreader://pair?v=1&d=") {
		t.Fatalf("GeneratePairingQR failed: %+v (%v)", qrRes, err)
	}
}
