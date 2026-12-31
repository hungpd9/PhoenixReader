package tts

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"html"
	"math"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/gorilla/websocket"
)

const (
	edgeTrustedClientToken = "6A5AA1D4EAFF4E9FB37E23D68491D6F4"
	edgeChromiumFullVer    = "130.0.2849.68"
	edgeWSEndpoint         = "wss://speech.platform.bing.com/consumer/speech/synthesize/readaloud/edge/v1"
)

// VoiceInfo describes a curated TTS voice available in PhoenixReader.
type VoiceInfo struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Language string `json:"language"` // "vi", "en", "zh", "ja", "ko"
	Gender   string `json:"gender"`   // "Female", "Male"
	Engine   string `json:"engine"`   // "edge" | "system"
}

// SynthesizeResult contains base64 MP3 audio ready for instant playback.
type SynthesizeResult struct {
	AudioDataURI string `json:"audioDataUri"`
	VoiceID      string `json:"voiceId"`
	Engine       string `json:"engine"`
}

// Service synthesizes speech using Microsoft Edge Neural TTS with in-memory LRU caching.
type Service struct {
	mu    sync.RWMutex
	cache map[string]string // key -> data:audio/mpeg;base64,...
	order []string
}

func NewService() *Service {
	return &Service{
		cache: make(map[string]string),
	}
}

// ListVoices returns curated high-quality neural voices plus offline system voice option.
func (s *Service) ListVoices() []VoiceInfo {
	return []VoiceInfo{
		{ID: "vi-VN-HoaiMyNeural", Name: "Hoài My (Nữ · Tiếng Việt)", Language: "vi", Gender: "Female", Engine: "edge"},
		{ID: "vi-VN-NamMinhNeural", Name: "Nam Minh (Nam · Tiếng Việt)", Language: "vi", Gender: "Male", Engine: "edge"},
		{ID: "en-US-AriaNeural", Name: "Aria (Female · English US)", Language: "en", Gender: "Female", Engine: "edge"},
		{ID: "en-US-GuyNeural", Name: "Guy (Male · English US)", Language: "en", Gender: "Male", Engine: "edge"},
		{ID: "en-GB-SoniaNeural", Name: "Sonia (Female · English UK)", Language: "en", Gender: "Female", Engine: "edge"},
		{ID: "zh-CN-XiaoxiaoNeural", Name: "Xiaoxiao (女 · 中文)", Language: "zh", Gender: "Female", Engine: "edge"},
		{ID: "ja-JP-NanamiNeural", Name: "Nanami (女性 · 日本語)", Language: "ja", Gender: "Female", Engine: "edge"},
		{ID: "ko-KR-SunHiNeural", Name: "SunHi (여성 · 한국어)", Language: "ko", Gender: "Female", Engine: "edge"},
		{ID: "system", Name: "Giọng hệ thống (Windows Offline)", Language: "all", Gender: "System", Engine: "system"},
	}
}

// Synthesize generates MP3 audio for text using Edge Neural TTS.
func (s *Service) Synthesize(ctx context.Context, text, voiceID string, rate float64) (*SynthesizeResult, error) {
	cleaned := strings.TrimSpace(text)
	if cleaned == "" {
		return nil, errors.New("văn bản đọc đang trống")
	}
	if voiceID == "" || voiceID == "system" {
		voiceID = "vi-VN-HoaiMyNeural"
	}
	if rate <= 0 {
		rate = 1.0
	}
	rateStr := formatSSMLRate(rate)
	cacheKey := fmt.Sprintf("%s|%s|%s", voiceID, rateStr, cleaned)

	s.mu.RLock()
	if cached, ok := s.cache[cacheKey]; ok {
		s.mu.RUnlock()
		return &SynthesizeResult{AudioDataURI: cached, VoiceID: voiceID, Engine: "edge"}, nil
	}
	s.mu.RUnlock()

	mp3Bytes, err := s.synthesizeEdgeWS(ctx, cleaned, voiceID, rateStr)
	if err != nil {
		return nil, err
	}
	if len(mp3Bytes) == 0 {
		return nil, errors.New("Edge TTS không trả về dữ liệu âm thanh")
	}

	dataURI := "data:audio/mpeg;base64," + base64.StdEncoding.EncodeToString(mp3Bytes)
	s.putCache(cacheKey, dataURI)

	return &SynthesizeResult{
		AudioDataURI: dataURI,
		VoiceID:      voiceID,
		Engine:       "edge",
	}, nil
}

func (s *Service) putCache(key, val string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.cache[key]; exists {
		return
	}
	if len(s.order) >= 80 {
		evict := s.order[0]
		s.order = s.order[1:]
		delete(s.cache, evict)
	}
	s.cache[key] = val
	s.order = append(s.order, key)
}

// generateSecMSGEC computes the deterministic SHA-256 token required by Edge TTS WebSocket.
func generateSecMSGEC(now time.Time) string {
	// Windows FileTime epoch offset (seconds between 1601-01-01 and 1970-01-01)
	ticks := now.UTC().Unix() + 11644473600
	ticks -= ticks % 300
	ticks *= 10_000_000
	raw := fmt.Sprintf("%d%s", ticks, edgeTrustedClientToken)
	sum := sha256.Sum256([]byte(raw))
	return strings.ToUpper(hex.EncodeToString(sum[:]))
}

func formatSSMLRate(rate float64) string {
	pct := int(math.Round((rate - 1.0) * 100))
	if pct >= 0 {
		return fmt.Sprintf("+%d%%", pct)
	}
	return fmt.Sprintf("%d%%", pct)
}

func (s *Service) synthesizeEdgeWS(ctx context.Context, text, voiceID, rateStr string) ([]byte, error) {
	connID := strings.ReplaceAll(uuid.NewString(), "-", "")
	gec := generateSecMSGEC(time.Now())
	wsURL := fmt.Sprintf(
		"%s?TrustedClientToken=%s&Sec-MS-GEC=%s&Sec-MS-GEC-Version=1-%s&ConnectionId=%s",
		edgeWSEndpoint, edgeTrustedClientToken, gec, edgeChromiumFullVer, connID,
	)

	headers := http.Header{}
	headers.Set("Origin", "chrome-extension://jdiccldimpdaibmpdkjnbmckianbfold")
	headers.Set("User-Agent", fmt.Sprintf("Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/%s Safari/537.36 Edg/%s", edgeChromiumFullVer, edgeChromiumFullVer))
	headers.Set("Pragma", "no-cache")
	headers.Set("Cache-Control", "no-cache")

	dialCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()

	dialer := websocket.Dialer{
		HandshakeTimeout: 10 * time.Second,
	}
	conn, resp, err := dialer.DialContext(dialCtx, wsURL, headers)
	if err != nil {
		if resp != nil {
			return nil, fmt.Errorf("Edge TTS kết nối lỗi HTTP %d: %w", resp.StatusCode, err)
		}
		return nil, fmt.Errorf("Edge TTS kết nối lỗi: %w", err)
	}
	defer conn.Close()

	_ = conn.SetReadDeadline(time.Now().Add(20 * time.Second))
	ts := time.Now().UTC().Format("Mon Jan 02 2006 15:04:05 GMT+0000 (Coordinated Universal Time)")

	// 1. Send speech.config
	configMsg := fmt.Sprintf(
		"X-Timestamp:%s\r\nContent-Type:application/json; charset=utf-8\r\nPath:speech.config\r\n\r\n"+
			`{"context":{"synthesis":{"audio":{"metadataoptions":{"sentenceBoundaryEnabled":"false","wordBoundaryEnabled":"false"},"outputFormat":"audio-24khz-48kbitrate-mono-mp3"}}}}`,
		ts,
	)
	if err := conn.WriteMessage(websocket.TextMessage, []byte(configMsg)); err != nil {
		return nil, err
	}

	// 2. Send SSML payload
	reqID := strings.ReplaceAll(uuid.NewString(), "-", "")
	escapedText := html.EscapeString(text)
	ssml := fmt.Sprintf(
		"<speak version='1.0' xmlns='http://www.w3.org/2001/10/synthesis' xml:lang='en-US'>"+
			"<voice name='%s'><prosody pitch='+0Hz' rate='%s' volume='+0%%'>%s</prosody></voice></speak>",
		voiceID, rateStr, escapedText,
	)
	ssmlMsg := fmt.Sprintf(
		"X-RequestId:%s\r\nContent-Type:application/ssml+xml\r\nX-Timestamp:%sZ\r\nPath:ssml\r\n\r\n%s",
		reqID, ts, ssml,
	)
	if err := conn.WriteMessage(websocket.TextMessage, []byte(ssmlMsg)); err != nil {
		return nil, err
	}

	// 3. Collect binary MP3 audio frames until turn.end
	var audioBuf bytes.Buffer
	pathAudioSep := []byte("Path:audio\r\n")

	for {
		msgType, data, err := conn.ReadMessage()
		if err != nil {
			if audioBuf.Len() > 0 {
				break
			}
			return nil, err
		}
		switch msgType {
		case websocket.TextMessage:
			if strings.Contains(string(data), "Path:turn.end") {
				return audioBuf.Bytes(), nil
			}
		case websocket.BinaryMessage:
			if len(data) < 2 {
				continue
			}
			// Binary frame starts with 2-byte big-endian header length, followed by header + MP3 payload
			headerLen := int(data[0])<<8 | int(data[1])
			payloadStart := 2 + headerLen
			if payloadStart < len(data) && bytes.Contains(data[2:min(len(data), payloadStart)], []byte("Path:audio")) {
				audioBuf.Write(data[payloadStart:])
			} else if idx := bytes.Index(data, pathAudioSep); idx >= 0 {
				audioBuf.Write(data[idx+len(pathAudioSep):])
			}
		}
	}

	return audioBuf.Bytes(), nil
}
