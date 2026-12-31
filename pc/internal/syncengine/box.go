package syncengine

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const (
	boxAPIBase    = "https://api.box.com/2.0"
	boxUploadBase = "https://upload.box.com/api/2.0"
)

// BoxProvider implements Provider using Box.com REST API v2.0 (including native expiring share links).
type BoxProvider struct {
	tokens *TokenManager
	client *http.Client

	mu          sync.RWMutex
	folderCache map[string]string
}

func NewBoxProvider(tokens *TokenManager) *BoxProvider {
	return &BoxProvider{
		tokens:      tokens,
		client:      &http.Client{Timeout: 90 * time.Second},
		folderCache: make(map[string]string),
	}
}

func (b *BoxProvider) Name() string { return "box" }

func (b *BoxProvider) doAuthRequest(ctx context.Context, method, rawURL string, body io.Reader, contentType string) (*http.Response, error) {
	tok, err := b.tokens.GetValidAccessToken(ctx)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, method, rawURL, body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+tok)
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	return b.client.Do(req)
}

func (b *BoxProvider) EnsureFolderPath(ctx context.Context, segments ...string) (string, error) {
	cacheKey := strings.Join(segments, "/")
	b.mu.RLock()
	if id, ok := b.folderCache[cacheKey]; ok {
		b.mu.RUnlock()
		return id, nil
	}
	b.mu.RUnlock()

	parentID := "0"
	var built []string
	for _, seg := range segments {
		built = append(built, seg)
		subKey := strings.Join(built, "/")
		b.mu.RLock()
		cached, ok := b.folderCache[subKey]
		b.mu.RUnlock()
		if ok {
			parentID = cached
			continue
		}

		items, err := b.listFolderEntries(ctx, parentID)
		if err != nil {
			return "", err
		}
		foundID := ""
		for _, it := range items {
			if it.Type == "folder" && strings.EqualFold(it.Name, seg) {
				foundID = it.ID
				break
			}
		}
		if foundID == "" {
			created, err := b.createFolder(ctx, parentID, seg)
			if err != nil {
				return "", err
			}
			foundID = created
		}
		parentID = foundID

		b.mu.Lock()
		b.folderCache[subKey] = parentID
		b.mu.Unlock()
	}
	return parentID, nil
}

type boxEntry struct {
	Type       string `json:"type"`
	ID         string `json:"id"`
	Name       string `json:"name"`
	Size       int64  `json:"size"`
	ETag       string `json:"etag"`
	ModifiedAt string `json:"modified_at"`
}

func (b *BoxProvider) listFolderEntries(ctx context.Context, folderID string) ([]boxEntry, error) {
	u := fmt.Sprintf("%s/folders/%s/items?fields=id,name,size,etag,modified_at&limit=1000", boxAPIBase, url.PathEscape(folderID))
	resp, err := b.doAuthRequest(ctx, http.MethodGet, u, nil, "")
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return nil, fmt.Errorf("box list HTTP %d: %s", resp.StatusCode, string(raw))
	}
	var parsed struct {
		Entries []boxEntry `json:"entries"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil {
		return nil, err
	}
	return parsed.Entries, nil
}

func (b *BoxProvider) createFolder(ctx context.Context, parentID, name string) (string, error) {
	payload, _ := json.Marshal(map[string]any{
		"name":   name,
		"parent": map[string]string{"id": parentID},
	})
	resp, err := b.doAuthRequest(ctx, http.MethodPost, boxAPIBase+"/folders", bytes.NewReader(payload), "application/json")
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return "", fmt.Errorf("box create folder HTTP %d: %s", resp.StatusCode, string(raw))
	}
	var out struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return "", err
	}
	return out.ID, nil
}

func (b *BoxProvider) ListFiles(ctx context.Context, folderID string) ([]CloudFile, error) {
	entries, err := b.listFolderEntries(ctx, folderID)
	if err != nil {
		return nil, err
	}
	out := make([]CloudFile, 0, len(entries))
	for _, e := range entries {
		if e.Type != "file" {
			continue
		}
		var modMs int64
		if t, err := time.Parse(time.RFC3339, e.ModifiedAt); err == nil {
			modMs = t.UnixMilli()
		}
		out = append(out, CloudFile{
			ID:         e.ID,
			Name:       e.Name,
			Size:       e.Size,
			ModifiedAt: modMs,
			ETag:       e.ETag,
		})
	}
	return out, nil
}

func (b *BoxProvider) FindFile(ctx context.Context, folderID, name string) (*CloudFile, error) {
	files, err := b.ListFiles(ctx, folderID)
	if err != nil {
		return nil, err
	}
	for i := range files {
		if files[i].Name == name {
			return &files[i], nil
		}
	}
	return nil, nil
}

func (b *BoxProvider) DownloadBytes(ctx context.Context, fileID string) ([]byte, error) {
	u := fmt.Sprintf("%s/files/%s/content", boxAPIBase, url.PathEscape(fileID))
	resp, err := b.doAuthRequest(ctx, http.MethodGet, u, nil, "")
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("box download HTTP %d", resp.StatusCode)
	}
	return io.ReadAll(resp.Body)
}

func (b *BoxProvider) DownloadToFile(ctx context.Context, fileID, destPath string) error {
	u := fmt.Sprintf("%s/files/%s/content", boxAPIBase, url.PathEscape(fileID))
	resp, err := b.doAuthRequest(ctx, http.MethodGet, u, nil, "")
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return fmt.Errorf("box download file HTTP %d", resp.StatusCode)
	}
	if err := os.MkdirAll(filepath.Dir(destPath), 0o755); err != nil {
		return err
	}
	tmp := destPath + ".downloading"
	f, err := os.Create(tmp)
	if err != nil {
		return err
	}
	if _, err := io.Copy(f, resp.Body); err != nil {
		_ = f.Close()
		_ = os.Remove(tmp)
		return err
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, destPath)
}

func (b *BoxProvider) UploadBytes(ctx context.Context, folderID, name, _ string, data []byte) (*CloudFile, error) {
	existing, err := b.FindFile(ctx, folderID, name)
	if err != nil {
		return nil, err
	}

	var body bytes.Buffer
	mw := multipart.NewWriter(&body)

	attrsJSON, _ := json.Marshal(map[string]any{
		"name":   name,
		"parent": map[string]string{"id": folderID},
	})
	_ = mw.WriteField("attributes", string(attrsJSON))
	fw, _ := mw.CreateFormFile("file", name)
	_, _ = fw.Write(data)
	_ = mw.Close()

	uploadURL := boxUploadBase + "/files/content"
	if existing != nil {
		uploadURL = fmt.Sprintf("%s/files/%s/content", boxUploadBase, url.PathEscape(existing.ID))
	}

	resp, err := b.doAuthRequest(ctx, http.MethodPost, uploadURL, &body, mw.FormDataContentType())
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return nil, fmt.Errorf("box upload HTTP %d: %s", resp.StatusCode, string(raw))
	}

	var parsed struct {
		Entries []boxEntry `json:"entries"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil {
		return nil, err
	}
	if len(parsed.Entries) == 0 {
		return &CloudFile{Name: name, Size: int64(len(data))}, nil
	}
	e := parsed.Entries[0]
	return &CloudFile{ID: e.ID, Name: e.Name, Size: e.Size, ETag: e.ETag}, nil
}

func (b *BoxProvider) UploadFromFile(ctx context.Context, folderID, name, mimeType, srcPath string) (*CloudFile, error) {
	data, err := os.ReadFile(srcPath)
	if err != nil {
		return nil, err
	}
	return b.UploadBytes(ctx, folderID, name, mimeType, data)
}

func (b *BoxProvider) DeleteFile(ctx context.Context, fileID string) error {
	u := fmt.Sprintf("%s/files/%s", boxAPIBase, url.PathEscape(fileID))
	resp, err := b.doAuthRequest(ctx, http.MethodDelete, u, nil, "")
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 && resp.StatusCode != http.StatusNotFound {
		return fmt.Errorf("box delete HTTP %d", resp.StatusCode)
	}
	return nil
}

// CreateExpiringShareLink uses Box's native unshared_at field for true server-side link expiration.
func (b *BoxProvider) CreateExpiringShareLink(ctx context.Context, fileID string, ttlHours int) (*ShareLinkResult, error) {
	if ttlHours <= 0 {
		ttlHours = 24
	}
	expiresAt := time.Now().UTC().Add(time.Duration(ttlHours) * time.Hour)

	payload, _ := json.Marshal(map[string]any{
		"shared_link": map[string]any{
			"access":      "open",
			"unshared_at": expiresAt.Format(time.RFC3339),
			"permissions": map[string]bool{"can_download": true},
		},
	})
	u := fmt.Sprintf("%s/files/%s?fields=shared_link", boxAPIBase, url.PathEscape(fileID))
	resp, err := b.doAuthRequest(ctx, http.MethodPut, u, bytes.NewReader(payload), "application/json")
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return nil, fmt.Errorf("box share link HTTP %d: %s", resp.StatusCode, string(raw))
	}
	var parsed struct {
		SharedLink struct {
			URL string `json:"url"`
		} `json:"shared_link"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil {
		return nil, err
	}
	return &ShareLinkResult{
		URL:       parsed.SharedLink.URL,
		ExpiresAt: expiresAt.UnixMilli(),
		Provider:  "box",
		FileID:    fileID,
		Note:      "Box.com sẽ tự động hủy link chia sẻ khi hết hạn.",
	}, nil
}
