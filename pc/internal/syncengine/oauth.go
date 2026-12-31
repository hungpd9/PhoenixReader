package syncengine

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const (
	OAuthCallbackAddr = "127.0.0.1:43821"
	OAuthRedirectURI  = "http://127.0.0.1:43821/oauth/callback"
	AuthFileName      = "cloud_auth.json"
)

// AuthConfig persists OAuth 2.0 client configuration and tokens locally.
type AuthConfig struct {
	Provider     string `json:"provider"` // "gdrive" | "box"
	ClientID     string `json:"clientId"`
	ClientSecret string `json:"clientSecret,omitempty"`
	AccessToken  string `json:"accessToken"`
	RefreshToken string `json:"refreshToken"`
	ExpiresAt    int64  `json:"expiresAt"` // Unix seconds
	AccountEmail string `json:"accountEmail"`
	LastSyncAt   int64  `json:"lastSyncAt"`
}

type OAuthEndpoints struct {
	AuthURL  string
	TokenURL string
	Scopes   []string
	Extra    map[string]string
}

func GoogleDriveEndpoints() OAuthEndpoints {
	return OAuthEndpoints{
		AuthURL:  "https://accounts.google.com/o/oauth2/v2/auth",
		TokenURL: "https://oauth2.googleapis.com/token",
		Scopes: []string{
			"https://www.googleapis.com/auth/drive.file",
			"https://www.googleapis.com/auth/userinfo.email",
		},
		Extra: map[string]string{
			"access_type": "offline",
			"prompt":      "consent",
		},
	}
}

func BoxEndpoints() OAuthEndpoints {
	return OAuthEndpoints{
		AuthURL:  "https://account.box.com/api/oauth2/authorize",
		TokenURL: "https://api.box.com/oauth2/token",
		Scopes:   nil, // Box scopes are configured in the Box Developer Console app
	}
}

// TokenManager handles local persistence and automatic refresh of OAuth 2.0 tokens.
type TokenManager struct {
	mu       sync.Mutex
	filePath string
	cfg      *AuthConfig
	client   *http.Client
}

func NewTokenManager(dataDir string) *TokenManager {
	tm := &TokenManager{
		filePath: filepath.Join(dataDir, AuthFileName),
		client:   &http.Client{Timeout: 20 * time.Second},
	}
	_ = tm.Load()
	return tm
}

func (tm *TokenManager) Load() error {
	tm.mu.Lock()
	defer tm.mu.Unlock()
	raw, err := os.ReadFile(tm.filePath)
	if err != nil {
		tm.cfg = nil
		return err
	}
	var c AuthConfig
	if err := json.Unmarshal(raw, &c); err != nil {
		return err
	}
	tm.cfg = &c
	return nil
}

func (tm *TokenManager) Save(c *AuthConfig) error {
	tm.mu.Lock()
	defer tm.mu.Unlock()
	tm.cfg = c
	if c == nil {
		_ = os.Remove(tm.filePath)
		return nil
	}
	raw, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(tm.filePath, raw, 0o600)
}

func (tm *TokenManager) GetConfig() *AuthConfig {
	tm.mu.Lock()
	defer tm.mu.Unlock()
	if tm.cfg == nil {
		return nil
	}
	cp := *tm.cfg
	return &cp
}

func (tm *TokenManager) UpdateLastSync(ts int64) {
	tm.mu.Lock()
	defer tm.mu.Unlock()
	if tm.cfg == nil {
		return
	}
	tm.cfg.LastSyncAt = ts
	raw, err := json.MarshalIndent(tm.cfg, "", "  ")
	if err == nil {
		_ = os.WriteFile(tm.filePath, raw, 0o600)
	}
}

// GetValidAccessToken returns a fresh access token, refreshing automatically if near expiry.
func (tm *TokenManager) GetValidAccessToken(ctx context.Context) (string, error) {
	tm.mu.Lock()
	defer tm.mu.Unlock()
	if tm.cfg == nil || tm.cfg.AccessToken == "" {
		return "", errors.New("chưa kết nối tài khoản Cloud")
	}
	if time.Now().Unix() < tm.cfg.ExpiresAt-60 {
		return tm.cfg.AccessToken, nil
	}
	if tm.cfg.RefreshToken == "" {
		return tm.cfg.AccessToken, nil
	}

	ep := GoogleDriveEndpoints()
	if tm.cfg.Provider == "box" {
		ep = BoxEndpoints()
	}

	form := url.Values{
		"grant_type":    {"refresh_token"},
		"refresh_token": {tm.cfg.RefreshToken},
		"client_id":     {tm.cfg.ClientID},
	}
	if tm.cfg.ClientSecret != "" {
		form.Set("client_secret", tm.cfg.ClientSecret)
	}

	tokResp, err := postTokenExchange(ctx, tm.client, ep.TokenURL, form)
	if err != nil {
		return "", fmt.Errorf("làm mới token %s thất bại: %w", tm.cfg.Provider, err)
	}
	tm.cfg.AccessToken = tokResp.AccessToken
	if tokResp.RefreshToken != "" {
		tm.cfg.RefreshToken = tokResp.RefreshToken
	}
	expiresIn := tokResp.ExpiresIn
	if expiresIn <= 0 {
		expiresIn = 3600
	}
	tm.cfg.ExpiresAt = time.Now().Unix() + expiresIn
	if raw, err := json.MarshalIndent(tm.cfg, "", "  "); err == nil {
		_ = os.WriteFile(tm.filePath, raw, 0o600)
	}
	return tm.cfg.AccessToken, nil
}

// RunPKCEAuthFlow opens the browser for OAuth 2.0 PKCE consent, listens on localhost, and exchanges the code.
func RunPKCEAuthFlow(
	ctx context.Context,
	provider, clientID, clientSecret string,
	openBrowser func(string),
) (*AuthConfig, error) {
	if strings.TrimSpace(clientID) == "" {
		return nil, errors.New("Client ID không được để trống")
	}
	ep := GoogleDriveEndpoints()
	if provider == "box" {
		ep = BoxEndpoints()
	} else {
		provider = "gdrive"
	}

	verifier, challenge, err := generatePKCE()
	if err != nil {
		return nil, err
	}
	state, err := randomBase64URL(24)
	if err != nil {
		return nil, err
	}

	ln, err := net.Listen("tcp", OAuthCallbackAddr)
	if err != nil {
		return nil, fmt.Errorf("không thể mở cổng callback %s: %w", OAuthCallbackAddr, err)
	}

	codeCh := make(chan string, 1)
	errCh := make(chan error, 1)

	mux := http.NewServeMux()
	mux.HandleFunc("/oauth/callback", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		if errMsg := q.Get("error"); errMsg != "" {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = fmt.Fprintf(w, "<html><body style='font-family:sans-serif;background:#1c1c1e;color:#e5e5e7;padding:40px;text-align:center'><h2>Đăng nhập bị hủy</h2><p>%s</p><p>Bạn có thể đóng tab này.</p></body></html>", errMsg)
			errCh <- fmt.Errorf("OAuth từ chối: %s", errMsg)
			return
		}
		if q.Get("state") != state {
			errCh <- errors.New("OAuth state không khớp")
			http.Error(w, "Invalid state", http.StatusBadRequest)
			return
		}
		code := q.Get("code")
		if code == "" {
			errCh <- errors.New("không nhận được authorization code")
			http.Error(w, "Missing code", http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = fmt.Fprint(w, "<html><body style='font-family:sans-serif;background:#1c1c1e;color:#e5e5e7;padding:48px;text-align:center'><h2 style='color:#4ade80'>✓ Kết nối PhoenixReader thành công!</h2><p>Bạn có thể đóng tab này và quay lại ứng dụng PhoenixReader.</p></body></html>")
		codeCh <- code
	})

	srv := &http.Server{Handler: mux}
	go func() {
		_ = srv.Serve(ln)
	}()
	defer func() {
		shutCtx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutCtx)
	}()

	authURL, _ := url.Parse(ep.AuthURL)
	q := authURL.Query()
	q.Set("response_type", "code")
	q.Set("client_id", strings.TrimSpace(clientID))
	q.Set("redirect_uri", OAuthRedirectURI)
	q.Set("state", state)
	if provider == "gdrive" {
		q.Set("code_challenge", challenge)
		q.Set("code_challenge_method", "S256")
	}
	if len(ep.Scopes) > 0 {
		q.Set("scope", strings.Join(ep.Scopes, " "))
	}
	for k, v := range ep.Extra {
		q.Set(k, v)
	}
	authURL.RawQuery = q.Encode()

	openBrowser(authURL.String())

	waitCtx, cancel := context.WithTimeout(ctx, 3*time.Minute)
	defer cancel()

	var authCode string
	select {
	case authCode = <-codeCh:
	case err := <-errCh:
		return nil, err
	case <-waitCtx.Done():
		return nil, errors.New("hết thời gian chờ đăng nhập trình duyệt (3 phút)")
	}

	form := url.Values{
		"grant_type":   {"authorization_code"},
		"code":         {authCode},
		"client_id":    {strings.TrimSpace(clientID)},
		"redirect_uri": {OAuthRedirectURI},
	}
	if provider == "gdrive" {
		form.Set("code_verifier", verifier)
	}
	if strings.TrimSpace(clientSecret) != "" {
		form.Set("client_secret", strings.TrimSpace(clientSecret))
	}

	httpClient := &http.Client{Timeout: 20 * time.Second}
	tokResp, err := postTokenExchange(ctx, httpClient, ep.TokenURL, form)
	if err != nil {
		return nil, err
	}

	expiresIn := tokResp.ExpiresIn
	if expiresIn <= 0 {
		expiresIn = 3600
	}

	email := fetchAccountEmail(ctx, httpClient, provider, tokResp.AccessToken)
	return &AuthConfig{
		Provider:     provider,
		ClientID:     strings.TrimSpace(clientID),
		ClientSecret: strings.TrimSpace(clientSecret),
		AccessToken:  tokResp.AccessToken,
		RefreshToken: tokResp.RefreshToken,
		ExpiresAt:    time.Now().Unix() + expiresIn,
		AccountEmail: email,
	}, nil
}

type tokenResponse struct {
	AccessToken  string `json:"access_token"`
	RefreshToken string `json:"refresh_token"`
	ExpiresIn    int64  `json:"expires_in"`
	TokenType    string `json:"token_type"`
	Error        string `json:"error"`
	ErrorDesc    string `json:"error_description"`
}

func postTokenExchange(ctx context.Context, client *http.Client, tokenURL string, form url.Values) (*tokenResponse, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, tokenURL, strings.NewReader(form.Encode()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	body, _ := io.ReadAll(io.LimitReader(resp.Body, 128*1024))
	var tr tokenResponse
	if err := json.Unmarshal(body, &tr); err != nil {
		return nil, fmt.Errorf("HTTP %d: %s", resp.StatusCode, string(body))
	}
	if resp.StatusCode >= 400 || tr.Error != "" {
		return nil, fmt.Errorf("%s (%s)", tr.Error, tr.ErrorDesc)
	}
	if tr.AccessToken == "" {
		return nil, errors.New("không nhận được access_token")
	}
	return &tr, nil
}

func fetchAccountEmail(ctx context.Context, client *http.Client, provider, accessToken string) string {
	endpoint := "https://www.googleapis.com/oauth2/v2/userinfo"
	if provider == "box" {
		endpoint = "https://api.box.com/2.0/users/me?fields=login,name"
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return ""
	}
	req.Header.Set("Authorization", "Bearer "+accessToken)
	resp, err := client.Do(req)
	if err != nil || resp.StatusCode != http.StatusOK {
		return ""
	}
	defer resp.Body.Close()
	var parsed struct {
		Email string `json:"email"`
		Login string `json:"login"`
	}
	if json.NewDecoder(resp.Body).Decode(&parsed) == nil {
		if parsed.Email != "" {
			return parsed.Email
		}
		return parsed.Login
	}
	return ""
}

func generatePKCE() (verifier, challenge string, err error) {
	verifier, err = randomBase64URL(48)
	if err != nil {
		return "", "", err
	}
	sum := sha256.Sum256([]byte(verifier))
	challenge = base64.RawURLEncoding.EncodeToString(sum[:])
	return verifier, challenge, nil
}

func randomBase64URL(n int) (string, error) {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}
