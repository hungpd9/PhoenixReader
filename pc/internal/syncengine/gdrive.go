package syncengine

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const (
	gdriveAPIBase    = "https://www.googleapis.com/drive/v3"
	gdriveUploadBase = "https://www.googleapis.com/upload/drive/v3"
	gdriveFolderMime = "application/vnd.google-apps.folder"
)

// GoogleDriveProvider implements Provider using Google Drive REST API v3.
type GoogleDriveProvider struct {
	tokens *TokenManager
	client *http.Client

	mu          sync.RWMutex
	folderCache map[string]string
}

func NewGoogleDriveProvider(tokens *TokenManager) *GoogleDriveProvider {
	return &GoogleDriveProvider{
		tokens:      tokens,
		client:      &http.Client{Timeout: 90 * time.Second},
		folderCache: make(map[string]string),
	}
}

func (g *GoogleDriveProvider) Name() string { return "gdrive" }

func (g *GoogleDriveProvider) doAuthRequest(ctx context.Context, method, rawURL string, body io.Reader, contentType string) (*http.Response, error) {
	tok, err := g.tokens.GetValidAccessToken(ctx)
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
	return g.client.Do(req)
}

func (g *GoogleDriveProvider) EnsureFolderPath(ctx context.Context, segments ...string) (string, error) {
	cacheKey := strings.Join(segments, "/")
	g.mu.RLock()
	if id, ok := g.folderCache[cacheKey]; ok {
		g.mu.RUnlock()
		return id, nil
	}
	g.mu.RUnlock()

	parentID := "root"
	var built []string
	for _, seg := range segments {
		built = append(built, seg)
		subKey := strings.Join(built, "/")
		g.mu.RLock()
		cached, ok := g.folderCache[subKey]
		g.mu.RUnlock()
		if ok {
			parentID = cached
			continue
		}

		existing, err := g.findChild(ctx, parentID, seg, true)
		if err != nil {
			return "", err
		}
		if existing != nil {
			parentID = existing.ID
		} else {
			createdID, err := g.createFolder(ctx, parentID, seg)
			if err != nil {
				return "", err
			}
			parentID = createdID
		}

		g.mu.Lock()
		g.folderCache[subKey] = parentID
		g.mu.Unlock()
	}
	return parentID, nil
}

func (g *GoogleDriveProvider) createFolder(ctx context.Context, parentID, name string) (string, error) {
	meta := map[string]any{
		"name":     name,
		"mimeType": gdriveFolderMime,
		"parents":  []string{parentID},
	}
	raw, _ := json.Marshal(meta)
	resp, err := g.doAuthRequest(ctx, http.MethodPost, gdriveAPIBase+"/files?fields=id", bytes.NewReader(raw), "application/json")
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return "", fmt.Errorf("gdrive create folder HTTP %d: %s", resp.StatusCode, string(b))
	}
	var out struct {
		ID string `json:"id"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		return "", err
	}
	return out.ID, nil
}

func (g *GoogleDriveProvider) findChild(ctx context.Context, folderID, name string, onlyFolder bool) (*CloudFile, error) {
	escaped := strings.ReplaceAll(name, "'", "\\'")
	q := fmt.Sprintf("name = '%s' and '%s' in parents and trashed = false", escaped, folderID)
	if onlyFolder {
		q += fmt.Sprintf(" and mimeType = '%s'", gdriveFolderMime)
	} else {
		q += fmt.Sprintf(" and mimeType != '%s'", gdriveFolderMime)
	}

	u := fmt.Sprintf("%s/files?q=%s&fields=files(id,name,size,modifiedTime)&pageSize=1", gdriveAPIBase, url.QueryEscape(q))
	resp, err := g.doAuthRequest(ctx, http.MethodGet, u, nil, "")
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return nil, fmt.Errorf("gdrive find HTTP %d: %s", resp.StatusCode, string(b))
	}
	var parsed struct {
		Files []gdriveFileItem `json:"files"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil {
		return nil, err
	}
	if len(parsed.Files) == 0 {
		return nil, nil
	}
	cf := parsed.Files[0].toCloudFile()
	return &cf, nil
}

func (g *GoogleDriveProvider) FindFile(ctx context.Context, folderID, name string) (*CloudFile, error) {
	return g.findChild(ctx, folderID, name, false)
}

func (g *GoogleDriveProvider) ListFiles(ctx context.Context, folderID string) ([]CloudFile, error) {
	q := fmt.Sprintf("'%s' in parents and trashed = false and mimeType != '%s'", folderID, gdriveFolderMime)
	u := fmt.Sprintf("%s/files?q=%s&fields=files(id,name,size,modifiedTime)&pageSize=1000", gdriveAPIBase, url.QueryEscape(q))
	resp, err := g.doAuthRequest(ctx, http.MethodGet, u, nil, "")
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return nil, fmt.Errorf("gdrive list HTTP %d: %s", resp.StatusCode, string(b))
	}
	var parsed struct {
		Files []gdriveFileItem `json:"files"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil {
		return nil, err
	}
	out := make([]CloudFile, 0, len(parsed.Files))
	for _, f := range parsed.Files {
		out = append(out, f.toCloudFile())
	}
	return out, nil
}

func (g *GoogleDriveProvider) DownloadBytes(ctx context.Context, fileID string) ([]byte, error) {
	u := fmt.Sprintf("%s/files/%s?alt=media", gdriveAPIBase, url.PathEscape(fileID))
	resp, err := g.doAuthRequest(ctx, http.MethodGet, u, nil, "")
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return nil, fmt.Errorf("gdrive download HTTP %d", resp.StatusCode)
	}
	return io.ReadAll(resp.Body)
}

func (g *GoogleDriveProvider) DownloadToFile(ctx context.Context, fileID, destPath string) error {
	u := fmt.Sprintf("%s/files/%s?alt=media", gdriveAPIBase, url.PathEscape(fileID))
	resp, err := g.doAuthRequest(ctx, http.MethodGet, u, nil, "")
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return fmt.Errorf("gdrive download file HTTP %d", resp.StatusCode)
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

func (g *GoogleDriveProvider) UploadBytes(ctx context.Context, folderID, name, mimeType string, data []byte) (*CloudFile, error) {
	if mimeType == "" {
		mimeType = "application/octet-stream"
	}
	existing, err := g.FindFile(ctx, folderID, name)
	if err != nil {
		return nil, err
	}
	if existing != nil {
		u := fmt.Sprintf("%s/files/%s?uploadType=media&fields=id,name,size,modifiedTime", gdriveUploadBase, url.PathEscape(existing.ID))
		resp, err := g.doAuthRequest(ctx, http.MethodPatch, u, bytes.NewReader(data), mimeType)
		if err != nil {
			return nil, err
		}
		defer resp.Body.Close()
		if resp.StatusCode >= 400 {
			b, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
			return nil, fmt.Errorf("gdrive patch HTTP %d: %s", resp.StatusCode, string(b))
		}
		var item gdriveFileItem
		_ = json.NewDecoder(resp.Body).Decode(&item)
		cf := item.toCloudFile()
		return &cf, nil
	}

	var body bytes.Buffer
	mw := multipart.NewWriter(&body)

	metaHeader := make(textproto.MIMEHeader)
	metaHeader.Set("Content-Type", "application/json; charset=UTF-8")
	metaPart, _ := mw.CreatePart(metaHeader)
	metaJSON, _ := json.Marshal(map[string]any{
		"name":    name,
		"parents": []string{folderID},
	})
	_, _ = metaPart.Write(metaJSON)

	mediaHeader := make(textproto.MIMEHeader)
	mediaHeader.Set("Content-Type", mimeType)
	mediaPart, _ := mw.CreatePart(mediaHeader)
	_, _ = mediaPart.Write(data)
	_ = mw.Close()

	u := gdriveUploadBase + "/files?uploadType=multipart&fields=id,name,size,modifiedTime"
	resp, err := g.doAuthRequest(ctx, http.MethodPost, u, &body, "multipart/related; boundary="+mw.Boundary())
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return nil, fmt.Errorf("gdrive upload HTTP %d: %s", resp.StatusCode, string(b))
	}
	var item gdriveFileItem
	_ = json.NewDecoder(resp.Body).Decode(&item)
	cf := item.toCloudFile()
	return &cf, nil
}

func (g *GoogleDriveProvider) UploadFromFile(ctx context.Context, folderID, name, mimeType, srcPath string) (*CloudFile, error) {
	data, err := os.ReadFile(srcPath)
	if err != nil {
		return nil, err
	}
	return g.UploadBytes(ctx, folderID, name, mimeType, data)
}

func (g *GoogleDriveProvider) DeleteFile(ctx context.Context, fileID string) error {
	u := fmt.Sprintf("%s/files/%s", gdriveAPIBase, url.PathEscape(fileID))
	resp, err := g.doAuthRequest(ctx, http.MethodDelete, u, nil, "")
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 && resp.StatusCode != http.StatusNotFound {
		return fmt.Errorf("gdrive delete HTTP %d", resp.StatusCode)
	}
	return nil
}

func (g *GoogleDriveProvider) CreateExpiringShareLink(ctx context.Context, fileID string, ttlHours int) (*ShareLinkResult, error) {
	if ttlHours <= 0 {
		ttlHours = 24
	}
	expiresAt := time.Now().UTC().Add(time.Duration(ttlHours) * time.Hour)

	// Create anyone-reader permission (note: Google consumer Drive ignores expirationTime on 'anyone' permissions,
	// so we attach a clear note if server-side expiration is not enforced by Google).
	permBody, _ := json.Marshal(map[string]any{
		"role": "reader",
		"type": "anyone",
	})
	permURL := fmt.Sprintf("%s/files/%s/permissions", gdriveAPIBase, url.PathEscape(fileID))
	resp, err := g.doAuthRequest(ctx, http.MethodPost, permURL, bytes.NewReader(permBody), "application/json")
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return nil, fmt.Errorf("gdrive share permission HTTP %d: %s", resp.StatusCode, string(b))
	}

	linkURL := fmt.Sprintf("%s/files/%s?fields=webViewLink", gdriveAPIBase, url.PathEscape(fileID))
	lResp, err := g.doAuthRequest(ctx, http.MethodGet, linkURL, nil, "")
	if err != nil {
		return nil, err
	}
	defer lResp.Body.Close()
	var parsed struct {
		WebViewLink string `json:"webViewLink"`
	}
	_ = json.NewDecoder(lResp.Body).Decode(&parsed)
	if parsed.WebViewLink == "" {
		parsed.WebViewLink = fmt.Sprintf("https://drive.google.com/file/d/%s/view?usp=sharing", fileID)
	}

	return &ShareLinkResult{
		URL:       parsed.WebViewLink,
		ExpiresAt: expiresAt.UnixMilli(),
		Provider:  "gdrive",
		FileID:    fileID,
		Note:      "Google Drive cá nhân tạo link đọc công khai; dùng Box.com để tự động hủy link phía server đúng hạn.",
	}, nil
}

type gdriveFileItem struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Size         string `json:"size"`
	ModifiedTime string `json:"modifiedTime"`
}

func (f gdriveFileItem) toCloudFile() CloudFile {
	var sz int64
	_, _ = fmt.Sscanf(f.Size, "%d", &sz)
	var modMs int64
	if t, err := time.Parse(time.RFC3339, f.ModifiedTime); err == nil {
		modMs = t.UnixMilli()
	}
	return CloudFile{
		ID:         f.ID,
		Name:       f.Name,
		Size:       sz,
		ModifiedAt: modMs,
	}
}
