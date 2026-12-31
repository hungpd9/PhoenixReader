package translate

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

// Result contains the translated text and metadata about which provider handled it.
type Result struct {
	TranslatedText string `json:"translatedText"`
	DetectedLang   string `json:"detectedLang"`
	ProviderUsed   string `json:"providerUsed"` // "google" or "microsoft"
	Fallback       bool   `json:"fallback"`
}

// Service provides free translation via Google Translate and Microsoft Edge Translate
// with automatic fallback and in-memory caching.
type Service struct {
	client *http.Client

	googleBaseURL   string
	msAuthURL       string
	msTranslateBase string

	mu            sync.RWMutex
	msToken       string
	msTokenExpiry time.Time
	cache         map[string]Result
}

// NewService creates a translation service using the default free endpoints.
func NewService() *Service {
	return &Service{
		client: &http.Client{
			Timeout: 12 * time.Second,
		},
		googleBaseURL:   "https://translate.googleapis.com/translate_a/single",
		msAuthURL:       "https://edge.microsoft.com/translate/auth",
		msTranslateBase: "https://api-edge.cognitive.microsofttranslator.com/translate",
		cache:           make(map[string]Result),
	}
}

// Translate translates text using the requested provider ("google" or "microsoft"),
// falling back automatically to the alternate provider on transient errors.
func (s *Service) Translate(ctx context.Context, text, provider, targetLang string) (*Result, error) {
	cleaned := strings.TrimSpace(text)
	if cleaned == "" {
		return nil, errors.New("văn bản cần dịch đang trống")
	}
	if len([]rune(cleaned)) > 4500 {
		cleaned = string([]rune(cleaned)[:4500])
	}
	if targetLang == "" {
		targetLang = "vi"
	}
	provider = strings.ToLower(strings.TrimSpace(provider))
	if provider != "microsoft" {
		provider = "google"
	}

	cacheKey := provider + "|" + targetLang + "|" + cleaned
	s.mu.RLock()
	if hit, ok := s.cache[cacheKey]; ok {
		s.mu.RUnlock()
		return &hit, nil
	}
	s.mu.RUnlock()

	primaryFn := s.translateGoogle
	secondaryFn := s.translateMicrosoft
	secondaryName := "microsoft"
	if provider == "microsoft" {
		primaryFn = s.translateMicrosoft
		secondaryFn = s.translateGoogle
		secondaryName = "google"
	}

	res, err := primaryFn(ctx, cleaned, targetLang)
	if err == nil {
		s.putCache(cacheKey, *res)
		return res, nil
	}

	// Automatic fallback to the other free provider
	fallbackRes, fbErr := secondaryFn(ctx, cleaned, targetLang)
	if fbErr != nil {
		return nil, fmt.Errorf("%s lỗi (%v); dự phòng %s cũng lỗi (%v)", provider, err, secondaryName, fbErr)
	}
	fallbackRes.Fallback = true
	s.putCache(cacheKey, *fallbackRes)
	return fallbackRes, nil
}

func (s *Service) putCache(key string, val Result) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.cache) > 400 {
		// Simple eviction when cache gets large
		s.cache = make(map[string]Result)
	}
	s.cache[key] = val
}

func (s *Service) translateGoogle(ctx context.Context, text, targetLang string) (*Result, error) {
	u, err := url.Parse(s.googleBaseURL)
	if err != nil {
		return nil, err
	}
	q := u.Query()
	q.Set("client", "gtx")
	q.Set("sl", "auto")
	q.Set("tl", targetLang)
	q.Set("dt", "t")
	q.Set("q", text)
	u.RawQuery = q.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36")

	resp, err := s.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("google HTTP %d", resp.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, 512*1024))
	if err != nil {
		return nil, err
	}

	var raw []any
	if err := json.Unmarshal(body, &raw); err != nil {
		return nil, fmt.Errorf("decode google response: %w", err)
	}
	if len(raw) == 0 {
		return nil, errors.New("empty google response")
	}

	var translated strings.Builder
	if segments, ok := raw[0].([]any); ok {
		for _, seg := range segments {
			if pair, ok := seg.([]any); ok && len(pair) > 0 {
				if piece, ok := pair[0].(string); ok {
					translated.WriteString(piece)
				}
			}
		}
	}

	detected := ""
	if len(raw) > 2 {
		if lang, ok := raw[2].(string); ok {
			detected = lang
		}
	}

	out := strings.TrimSpace(translated.String())
	if out == "" {
		return nil, errors.New("google returned empty translation")
	}

	return &Result{
		TranslatedText: out,
		DetectedLang:   detected,
		ProviderUsed:   "google",
	}, nil
}

func (s *Service) getMicrosoftToken(ctx context.Context) (string, error) {
	s.mu.RLock()
	if s.msToken != "" && time.Now().Before(s.msTokenExpiry) {
		tok := s.msToken
		s.mu.RUnlock()
		return tok, nil
	}
	s.mu.RUnlock()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.msAuthURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 Edg/131.0.0.0")

	resp, err := s.client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("microsoft auth HTTP %d", resp.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
	if err != nil {
		return "", err
	}
	tok := strings.TrimSpace(string(b))
	if tok == "" {
		return "", errors.New("empty microsoft auth token")
	}

	s.mu.Lock()
	s.msToken = tok
	s.msTokenExpiry = time.Now().Add(7 * time.Minute)
	s.mu.Unlock()
	return tok, nil
}

func (s *Service) translateMicrosoft(ctx context.Context, text, targetLang string) (*Result, error) {
	tok, err := s.getMicrosoftToken(ctx)
	if err != nil {
		return nil, err
	}

	u, err := url.Parse(s.msTranslateBase)
	if err != nil {
		return nil, err
	}
	q := u.Query()
	q.Set("api-version", "3.0")
	q.Set("to", normalizeMSTargetLang(targetLang))
	u.RawQuery = q.Encode()

	payload, err := json.Marshal([]map[string]string{{"Text": text}})
	if err != nil {
		return nil, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u.String(), bytes.NewReader(payload))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Authorization", "Bearer "+tok)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 Edg/131.0.0.0")

	resp, err := s.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusUnauthorized {
		// Invalidate cached token so next attempt fetches a fresh one
		s.mu.Lock()
		s.msToken = ""
		s.mu.Unlock()
		return nil, errors.New("microsoft token expired")
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("microsoft HTTP %d", resp.StatusCode)
	}

	var parsed []struct {
		DetectedLanguage struct {
			Language string `json:"language"`
		} `json:"detectedLanguage"`
		Translations []struct {
			Text string `json:"text"`
			To   string `json:"to"`
		} `json:"translations"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 512*1024)).Decode(&parsed); err != nil {
		return nil, fmt.Errorf("decode microsoft response: %w", err)
	}
	if len(parsed) == 0 || len(parsed[0].Translations) == 0 {
		return nil, errors.New("empty microsoft translation")
	}

	out := strings.TrimSpace(parsed[0].Translations[0].Text)
	if out == "" {
		return nil, errors.New("microsoft returned empty text")
	}

	return &Result{
		TranslatedText: out,
		DetectedLang:   parsed[0].DetectedLanguage.Language,
		ProviderUsed:   "microsoft",
	}, nil
}

func normalizeMSTargetLang(code string) string {
	switch strings.ToLower(code) {
	case "zh", "zh-cn":
		return "zh-Hans"
	case "zh-tw":
		return "zh-Hant"
	default:
		return code
	}
}
