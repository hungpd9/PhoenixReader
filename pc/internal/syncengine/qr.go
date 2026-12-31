package syncengine

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"

	"PhoenixReader/internal/db"

	qrcode "github.com/skip2/go-qrcode"
)

// PairingConfig is the compact JSON encoded inside the Android QR Sync payload.
type PairingConfig struct {
	Version      int    `json:"v"`
	Provider     string `json:"provider"`
	ClientID     string `json:"clientId"`
	ClientSecret string `json:"clientSecret,omitempty"`
	RefreshToken string `json:"refreshToken,omitempty"`
	AccountEmail string `json:"accountEmail,omitempty"`
	Theme        string `json:"theme,omitempty"`
	FontFamily   string `json:"fontFamily,omitempty"`
	FontSize     int    `json:"fontSize,omitempty"`
}

// PairingQRResult returns a locally rendered PNG data URI and metadata for Android scanning.
type PairingQRResult struct {
	PNGDataURI   string `json:"pngDataUri"`
	DeepLink     string `json:"deepLink"`
	Provider     string `json:"provider"`
	AccountEmail string `json:"accountEmail"`
	IncludeToken bool   `json:"includeToken"`
}

// GeneratePairingQR builds an offline QR code containing the active Cloud OAuth configuration
// and reading preferences so PhoenixReader Android can pair with a single scan.
func (e *Engine) GeneratePairingQR(includeToken bool, settings db.ReaderSettings) (*PairingQRResult, error) {
	cfg := e.tokens.GetConfig()
	if cfg == nil || cfg.ClientID == "" {
		return nil, errors.New("chưa kết nối tài khoản Cloud để tạo mã QR ghép nối")
	}

	payload := PairingConfig{
		Version:      1,
		Provider:     cfg.Provider,
		ClientID:     cfg.ClientID,
		ClientSecret: cfg.ClientSecret,
		AccountEmail: cfg.AccountEmail,
		Theme:        settings.Theme,
		FontFamily:   settings.FontFamily,
		FontSize:     settings.FontSize,
	}
	if includeToken {
		payload.RefreshToken = cfg.RefreshToken
	}

	rawJSON, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	encoded := base64.RawURLEncoding.EncodeToString(rawJSON)
	deepLink := fmt.Sprintf("phoenixreader://pair?v=1&d=%s", encoded)

	pngBytes, err := qrcode.Encode(deepLink, qrcode.Medium, 320)
	if err != nil {
		return nil, fmt.Errorf("không thể tạo mã QR: %w", err)
	}

	return &PairingQRResult{
		PNGDataURI:   "data:image/png;base64," + base64.StdEncoding.EncodeToString(pngBytes),
		DeepLink:     deepLink,
		Provider:     cfg.Provider,
		AccountEmail: cfg.AccountEmail,
		IncludeToken: includeToken,
	}, nil
}
