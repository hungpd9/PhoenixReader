package syncengine

import (
	"context"

	"PhoenixReader/internal/db"
)

// CloudFile represents a remote file stored on Google Drive or Box.
type CloudFile struct {
	ID         string `json:"id"`
	Name       string `json:"name"`
	Size       int64  `json:"size"`
	ModifiedAt int64  `json:"modifiedAt"`
	ETag       string `json:"etag"`
}

// ShareLinkResult holds a generated Cloud share link with expiration metadata.
type ShareLinkResult struct {
	URL       string `json:"url"`
	ExpiresAt int64  `json:"expiresAt"` // Unix ms UTC
	Provider  string `json:"provider"`  // "gdrive" | "box"
	FileID    string `json:"fileId"`
	Note      string `json:"note,omitempty"`
}

// Provider abstracts Google Drive API v3 and Box API v2.0 behind a uniform storage contract.
type Provider interface {
	Name() string
	EnsureFolderPath(ctx context.Context, segments ...string) (string, error)
	ListFiles(ctx context.Context, folderID string) ([]CloudFile, error)
	FindFile(ctx context.Context, folderID, name string) (*CloudFile, error)
	DownloadBytes(ctx context.Context, fileID string) ([]byte, error)
	DownloadToFile(ctx context.Context, fileID, destPath string) error
	UploadBytes(ctx context.Context, folderID, name, mimeType string, data []byte) (*CloudFile, error)
	UploadFromFile(ctx context.Context, folderID, name, mimeType, srcPath string) (*CloudFile, error)
	DeleteFile(ctx context.Context, fileID string) error
	CreateExpiringShareLink(ctx context.Context, fileID string, ttlHours int) (*ShareLinkResult, error)
}

// --- Shared JSON Schemas (100% compliant with docs/sync-spec.md) ---

type CloudLibrary struct {
	SchemaVersion int                  `json:"schemaVersion"`
	UpdatedAt     int64                `json:"updatedAt"`
	Collections   []CloudCollection    `json:"collections"`
	Books         map[string]CloudBook `json:"books"`
}

type CloudCollection struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	SortOrder int    `json:"sortOrder"`
	CreatedAt int64  `json:"createdAt"`
	UpdatedAt int64  `json:"updatedAt"`
	Deleted   bool   `json:"deleted"`
}

type CloudBook struct {
	Hash            string   `json:"hash"`
	Title           string   `json:"title"`
	Author          string   `json:"author"`
	Publisher       string   `json:"publisher,omitempty"`
	PublishedAt     string   `json:"publishedAt,omitempty"`
	Identifier      string   `json:"identifier,omitempty"`
	Language        string   `json:"language"`
	Description     string   `json:"description,omitempty"`
	Subjects        []string `json:"subjects,omitempty"`
	Tags            []string `json:"tags,omitempty"`
	Series          string   `json:"series,omitempty"`
	SeriesIndex     string   `json:"seriesIndex,omitempty"`
	Format          string   `json:"format"`
	FileSize        int64    `json:"fileSize"`
	ChapterCount    int      `json:"chapterCount"`
	TotalPages      int      `json:"totalPages"`
	HasCover        bool     `json:"hasCover"`
	CoverExt        string   `json:"coverExt,omitempty"`
	CollectionIDs   []string `json:"collectionIds"`
	AddedAt         int64    `json:"addedAt"`
	LastReadAt      int64    `json:"lastReadAt"`
	ProgressPercent float64  `json:"progressPercent"`
	UpdatedAt       int64    `json:"updatedAt"`
	Deleted         bool     `json:"deleted"`
}

type CloudBookState struct {
	SchemaVersion int             `json:"schemaVersion"`
	BookHash      string          `json:"bookHash"`
	UpdatedAt     int64           `json:"updatedAt"`
	Progress      *CloudProgress  `json:"progress,omitempty"`
	Highlights    []db.Highlight  `json:"highlights"`
	Bookmarks     []db.Bookmark   `json:"bookmarks"`
}

type CloudProgress struct {
	ChapterHref     string       `json:"chapterHref"`
	ChapterIndex    int          `json:"chapterIndex"`
	ChapterTitle    string       `json:"chapterTitle"`
	CharOffset      int          `json:"charOffset"`
	ProgressPercent float64      `json:"progressPercent"`
	TextQuote       db.TextQuote `json:"textQuote"`
	DeviceID        string       `json:"deviceId"`
	UpdatedAt       int64        `json:"updatedAt"`
}

// SyncStatus summarizes the current Cloud Sync configuration and last sync state for UI.
type SyncStatus struct {
	Connected       bool   `json:"connected"`
	Provider        string `json:"provider"` // "", "gdrive", "box"
	AccountEmail    string `json:"accountEmail"`
	Syncing         bool   `json:"syncing"`
	LastSyncAt      int64  `json:"lastSyncAt"`
	LastError       string `json:"lastError"`
	PendingQueue    int    `json:"pendingQueue"`
	RedirectURI     string `json:"redirectUri"`
	ClientID        string `json:"clientId"`
	HasClientSecret bool   `json:"hasClientSecret"`
}

// SyncReport summarizes what changed during a sync cycle.
type SyncReport struct {
	UploadedBooks   int   `json:"uploadedBooks"`
	DownloadedMeta  int   `json:"downloadedMeta"`
	SyncedStates    int   `json:"syncedStates"`
	DeletedRemote   int   `json:"deletedRemote"`
	CompletedAt     int64 `json:"completedAt"`
}
