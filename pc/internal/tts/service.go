package tts

import (
	"bytes"
	"context"
	"encoding/base64"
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
	edgeChromiumFullVer    = "143.0.3650.75"
	edgeChromiumMajorVer   = "143"
	edgeSecMSGECVersion    = "2-" + edgeChromiumFullVer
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
	mu        sync.RWMutex
	dialMu    sync.Mutex // serialize WebSocket requests so prefetch & voice switches never collide
	cache     map[string]string
	order     []string
	clockSkew float64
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

func (s *Service) currentAdjustedUnix() float64 {
	s.mu.RLock()
	skew := s.clockSkew
	s.mu.RUnlock()
	return float64(time.Now().UTC().Unix()) + skew
}

func (s *Service) adjustClockSkewFromHeader(dateHeader string) bool {
	srvSec, ok := parseServerDateSeconds(dateHeader)
	if !ok {
		return false
	}
	clientSec := float64(time.Now().UTC().Unix())
	s.mu.Lock()
	s.clockSkew = srvSec - clientSec
	s.mu.Unlock()
	return true
}

func formatSSMLRate(rate float64) string {
	pct := int(math.Round((rate - 1.0) * 100))
	if pct >= 0 {
		return fmt.Sprintf("+%d%%", pct)
	}
	return fmt.Sprintf("%d%%", pct)
}

// formatFullVoiceName converts short voice IDs like "vi-VN-HoaiMyNeural"
// into "Microsoft Server Speech Text to Speech Voice (vi-VN, HoaiMyNeural)".
func formatFullVoiceName(voiceID string) string {
	if strings.HasPrefix(voiceID, "Microsoft Server Speech") {
		return voiceID
	}
	parts := strings.SplitN(voiceID, "-", 3)
	if len(parts) == 3 {
		return fmt.Sprintf("Microsoft Server Speech Text to Speech Voice (%s-%s, %s)", parts[0], parts[1], parts[2])
	}
	return voiceID
}

func (s *Service) synthesizeEdgeWS(ctx context.Context, text, voiceID, rateStr string) ([]byte, error) {
	s.dialMu.Lock()
	defer s.dialMu.Unlock()

	var lastErr error
	// Up to 3 attempts with short backoff to absorb transient Edge node resets or clock-skew 403
	for attempt := 0; attempt < 3; attempt++ {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if attempt > 0 {
			select {
			case <-time.After(time.Duration(attempt) * 300 * time.Millisecond):
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}
		audio, _, err := s.synthesizeEdgeWSOnce(ctx, text, voiceID, rateStr)
		if err == nil && len(audio) > 0 {
			return audio, nil
		}
		if err != nil {
			lastErr = err
		} else {
			lastErr = errors.New("empty audio from Edge TTS")
		}
	}
	return nil, lastErr
}

func (s *Service) synthesizeEdgeWSOnce(ctx context.Context, text, voiceID, rateStr string) ([]byte, bool, error) {
	connID := strings.ReplaceAll(uuid.NewString(), "-", "")
	gec := generateSecMSGECv2(s.currentAdjustedUnix())
	wsURL := fmt.Sprintf(
		"%s?TrustedClientToken=%s&ConnectionId=%s&Sec-MS-GEC=%s&Sec-MS-GEC-Version=%s",
		edgeWSEndpoint, edgeTrustedClientToken, connID, gec, edgeSecMSGECVersion,
	)

	headers := http.Header{}
	headers.Set("Origin", "chrome-extension://jdiccldimpdaibmpdkjnbmckianbfold")
	headers.Set("User-Agent", fmt.Sprintf("Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/%s.0.0.0 Safari/537.36 Edg/%s.0.0.0", edgeChromiumMajorVer, edgeChromiumMajorVer))
	headers.Set("Accept-Language", "en-US,en;q=0.9")
	headers.Set("Pragma", "no-cache")
	headers.Set("Cache-Control", "no-cache")
	headers.Set("Cookie", fmt.Sprintf("muid=%s;", generateMUID()))

	dialCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()

	dialer := *websocket.DefaultDialer
	dialer.HandshakeTimeout = 10 * time.Second
	conn, resp, err := dialer.DialContext(dialCtx, wsURL, headers)
	if err != nil {
		if resp != nil {
			if resp.StatusCode == http.StatusForbidden && s.adjustClockSkewFromHeader(resp.Header.Get("Date")) {
				return nil, true, fmt.Errorf("Edge TTS HTTP 403 (đang đồng bộ giờ máy chủ)")
			}
			return nil, false, fmt.Errorf("Edge TTS kết nối lỗi HTTP %d: %w", resp.StatusCode, err)
		}
		return nil, false, fmt.Errorf("Edge TTS kết nối lỗi: %w", err)
	}
	defer conn.Close()

	_ = conn.SetReadDeadline(time.Now().Add(20 * time.Second))
	ts := time.Unix(int64(s.currentAdjustedUnix()), 0).UTC().Format("Mon Jan 02 2006 15:04:05 GMT+0000 (Coordinated Universal Time)")

	// 1. Send speech.config
	configMsg := fmt.Sprintf(
		"X-Timestamp:%s\r\nContent-Type:application/json; charset=utf-8\r\nPath:speech.config\r\n\r\n"+
			`{"context":{"synthesis":{"audio":{"metadataoptions":{"sentenceBoundaryEnabled":"true","wordBoundaryEnabled":"false"},"outputFormat":"audio-24khz-48kbitrate-mono-mp3"}}}}`+"\r\n",
		ts,
	)
	if err := conn.WriteMessage(websocket.TextMessage, []byte(configMsg)); err != nil {
		return nil, false, err
	}

	// 2. Send SSML payload (Edge TTS requires full Microsoft Server Speech voice name)
	reqID := strings.ReplaceAll(uuid.NewString(), "-", "")
	escapedText := html.EscapeString(text)
	fullVoice := formatFullVoiceName(voiceID)
	ssml := fmt.Sprintf(
		"<speak version='1.0' xmlns='http://www.w3.org/2001/10/synthesis' xml:lang='en-US'>"+
			"<voice name='%s'><prosody pitch='+0Hz' rate='%s' volume='+0%%'>%s</prosody></voice></speak>",
		fullVoice, rateStr, escapedText,
	)
	ssmlMsg := fmt.Sprintf(
		"X-RequestId:%s\r\nContent-Type:application/ssml+xml\r\nX-Timestamp:%sZ\r\nPath:ssml\r\n\r\n%s",
		reqID, ts, ssml,
	)
	if err := conn.WriteMessage(websocket.TextMessage, []byte(ssmlMsg)); err != nil {
		return nil, false, err
	}

	// 3. Collect binary MP3 audio frames until explicit Path:turn.end
	var audioBuf bytes.Buffer
	pathAudioSep := []byte("Path:audio\r\n")
	turnEnded := false

	for {
		_ = conn.SetReadDeadline(time.Now().Add(20 * time.Second))
		msgType, data, err := conn.ReadMessage()
		if err != nil {
			// Never return partial/truncated MP3 when the stream drops before Path:turn.end
			return nil, false, fmt.Errorf("Edge TTS stream interrupted before turn.end: %w", err)
		}
		switch msgType {
		case websocket.TextMessage:
			if strings.Contains(string(data), "Path:turn.end") {
				turnEnded = true
			}
		case websocket.BinaryMessage:
			if len(data) < 2 {
				continue
			}
			headerLen := int(data[0])<<8 | int(data[1])
			payloadStart := 2 + headerLen
			if payloadStart < len(data) && bytes.Contains(data[2:min(len(data), payloadStart)], []byte("Path:audio")) {
				audioBuf.Write(data[payloadStart:])
			} else if idx := bytes.Index(data, pathAudioSep); idx >= 0 {
				audioBuf.Write(data[idx+len(pathAudioSep):])
			}
		}
		if turnEnded {
			return audioBuf.Bytes(), false, nil
		}
	}
}
