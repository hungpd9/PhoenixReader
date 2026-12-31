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
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sort"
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
	maxDiskCacheBytes      = 200 * 1024 * 1024 // 200 MB LRU disk cache for generated MP3 segments
	targetDiskCacheBytes   = 160 * 1024 * 1024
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

// Service synthesizes speech using Microsoft Edge Neural TTS with RAM + Disk LRU caching
// and a persistent IPv4 WebSocket connection for gapless, resilient playback.
type Service struct {
	mu        sync.RWMutex
	dialMu    sync.Mutex // serialize WebSocket requests so prefetch & voice switches never collide
	cache     map[string]string
	order     []string
	cacheDir  string
	clockSkew float64
	muid      string
	wsConn    *websocket.Conn
	wsLastUse time.Time
}

func NewService() *Service {
	return NewServiceWithCacheDir("")
}

func NewServiceWithCacheDir(cacheDir string) *Service {
	if cacheDir != "" {
		_ = os.MkdirAll(cacheDir, 0o755)
	}
	return &Service{
		cache:    make(map[string]string),
		cacheDir: cacheDir,
		muid:     generateMUID(),
	}
}

// SetCacheDir updates the disk cache directory (e.g. after storage relocation).
func (s *Service) SetCacheDir(cacheDir string) {
	if cacheDir != "" {
		_ = os.MkdirAll(cacheDir, 0o755)
	}
	s.mu.Lock()
	s.cacheDir = cacheDir
	s.mu.Unlock()
}

// Close releases any open persistent WebSocket connection.
func (s *Service) Close() {
	s.dialMu.Lock()
	defer s.dialMu.Unlock()
	s.closeWSLocked()
}

func (s *Service) closeWSLocked() {
	if s.wsConn != nil {
		_ = s.wsConn.Close()
		s.wsConn = nil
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

// sanitizeTTSText strips ASCII control characters that would cause Edge SSML XML rejection.
func sanitizeTTSText(text string) string {
	var b strings.Builder
	b.Grow(len(text))
	for _, r := range text {
		if r == '\t' || r == '\n' || r == '\r' || r >= 0x20 {
			b.WriteRune(r)
		}
	}
	return strings.TrimSpace(b.String())
}

func cacheHashKey(voiceID, rateStr, text string) string {
	sum := sha256.Sum256([]byte(voiceID + "|" + rateStr + "|" + text))
	return hex.EncodeToString(sum[:])
}

// Synthesize generates MP3 audio for text using Edge Neural TTS with RAM + Disk cache.
func (s *Service) Synthesize(ctx context.Context, text, voiceID string, rate float64) (*SynthesizeResult, error) {
	cleaned := sanitizeTTSText(text)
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
	hashKey := cacheHashKey(voiceID, rateStr, cleaned)

	// 1. RAM cache (<1ms)
	s.mu.RLock()
	if cached, ok := s.cache[hashKey]; ok {
		s.mu.RUnlock()
		return &SynthesizeResult{AudioDataURI: cached, VoiceID: voiceID, Engine: "edge"}, nil
	}
	cacheDir := s.cacheDir
	s.mu.RUnlock()

	// 2. Disk MP3 cache (~2ms, works even when offline!)
	if cacheDir != "" {
		diskPath := filepath.Join(cacheDir, hashKey+".mp3")
		if mp3Bytes, err := os.ReadFile(diskPath); err == nil && len(mp3Bytes) > 0 {
			now := time.Now()
			_ = os.Chtimes(diskPath, now, now)
			dataURI := "data:audio/mpeg;base64," + base64.StdEncoding.EncodeToString(mp3Bytes)
			s.putCache(hashKey, dataURI)
			return &SynthesizeResult{AudioDataURI: dataURI, VoiceID: voiceID, Engine: "edge"}, nil
		}
	}

	// 3. Edge Neural TTS over persistent IPv4 WebSocket with retry
	mp3Bytes, err := s.synthesizeEdgeWS(ctx, cleaned, voiceID, rateStr)
	if err != nil {
		return nil, err
	}
	if len(mp3Bytes) == 0 {
		return nil, errors.New("Edge TTS không trả về dữ liệu âm thanh")
	}

	// Persist MP3 to disk atomically so replay, pause/resume, and chapter revisits are instant
	if cacheDir != "" {
		s.writeDiskCache(cacheDir, hashKey, mp3Bytes)
	}

	dataURI := "data:audio/mpeg;base64," + base64.StdEncoding.EncodeToString(mp3Bytes)
	s.putCache(hashKey, dataURI)

	return &SynthesizeResult{
		AudioDataURI: dataURI,
		VoiceID:      voiceID,
		Engine:       "edge",
	}, nil
}

func (s *Service) writeDiskCache(cacheDir, hashKey string, mp3Bytes []byte) {
	finalPath := filepath.Join(cacheDir, hashKey+".mp3")
	tmpPath := finalPath + ".tmp"
	if err := os.WriteFile(tmpPath, mp3Bytes, 0o644); err == nil {
		_ = os.Rename(tmpPath, finalPath)
		go pruneDiskCache(cacheDir, maxDiskCacheBytes, targetDiskCacheBytes)
	}
}

func pruneDiskCache(dir string, maxBytes, targetBytes int64) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	type fileStat struct {
		path    string
		size    int64
		modTime time.Time
	}
	var files []fileStat
	var total int64
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".mp3") {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		total += info.Size()
		files = append(files, fileStat{
			path:    filepath.Join(dir, e.Name()),
			size:    info.Size(),
			modTime: info.ModTime(),
		})
	}
	if total <= maxBytes {
		return
	}
	sort.Slice(files, func(i, j int) bool {
		return files[i].modTime.Before(files[j].modTime)
	})
	for _, f := range files {
		if total <= targetBytes {
			break
		}
		if os.Remove(f.path) == nil {
			total -= f.size
		}
	}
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
	// Up to 4 attempts with short backoff; reuses healthy persistent WS and redials on drop
	backoffs := []time.Duration{0, 200 * time.Millisecond, 450 * time.Millisecond, 800 * time.Millisecond}
	for attempt := 0; attempt < len(backoffs); attempt++ {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if backoffs[attempt] > 0 {
			select {
			case <-time.After(backoffs[attempt]):
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}
		audio, err := s.synthesizeEdgeWSOnceLocked(ctx, text, voiceID, rateStr)
		if err == nil && len(audio) > 0 {
			return audio, nil
		}
		// Any error invalidates the persistent socket so next attempt gets a fresh Edge node
		s.closeWSLocked()
		if err != nil {
			lastErr = err
		} else {
			lastErr = errors.New("empty audio from Edge TTS")
		}
	}
	return nil, lastErr
}

func (s *Service) ensureWSConnLocked(ctx context.Context) (*websocket.Conn, error) {
	// Reuse existing persistent WebSocket if used recently (< 45s idle)
	if s.wsConn != nil && time.Since(s.wsLastUse) < 45*time.Second {
		return s.wsConn, nil
	}
	s.closeWSLocked()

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
	headers.Set("Cookie", fmt.Sprintf("muid=%s;", s.muid))

	dialCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	defer cancel()

	dialer := *websocket.DefaultDialer
	dialer.HandshakeTimeout = 8 * time.Second
	// Prefer IPv4: Microsoft Edge Anycast IPv6 nodes in VN/SEA frequently TCP-RST WebSockets mid-stream.
	netDialer := &net.Dialer{Timeout: 8 * time.Second, KeepAlive: 30 * time.Second}
	dialer.NetDialContext = func(dctx context.Context, network, addr string) (net.Conn, error) {
		if c, err := netDialer.DialContext(dctx, "tcp4", addr); err == nil {
			return c, nil
		}
		return netDialer.DialContext(dctx, network, addr)
	}

	conn, resp, err := dialer.DialContext(dialCtx, wsURL, headers)
	if err != nil {
		if resp != nil {
			if resp.StatusCode == http.StatusForbidden && s.adjustClockSkewFromHeader(resp.Header.Get("Date")) {
				return nil, fmt.Errorf("Edge TTS HTTP 403 (đang đồng bộ giờ máy chủ)")
			}
			return nil, fmt.Errorf("Edge TTS kết nối lỗi HTTP %d: %w", resp.StatusCode, err)
		}
		return nil, fmt.Errorf("Edge TTS kết nối lỗi: %w", err)
	}

	ts := time.Unix(int64(s.currentAdjustedUnix()), 0).UTC().Format("Mon Jan 02 2006 15:04:05 GMT+0000 (Coordinated Universal Time)")
	configMsg := fmt.Sprintf(
		"X-Timestamp:%s\r\nContent-Type:application/json; charset=utf-8\r\nPath:speech.config\r\n\r\n"+
			`{"context":{"synthesis":{"audio":{"metadataoptions":{"sentenceBoundaryEnabled":"true","wordBoundaryEnabled":"false"},"outputFormat":"audio-24khz-48kbitrate-mono-mp3"}}}}`+"\r\n",
		ts,
	)
	_ = conn.SetWriteDeadline(time.Now().Add(8 * time.Second))
	if err := conn.WriteMessage(websocket.TextMessage, []byte(configMsg)); err != nil {
		_ = conn.Close()
		return nil, err
	}

	s.wsConn = conn
	s.wsLastUse = time.Now()
	return conn, nil
}

func (s *Service) synthesizeEdgeWSOnceLocked(ctx context.Context, text, voiceID, rateStr string) ([]byte, error) {
	conn, err := s.ensureWSConnLocked(ctx)
	if err != nil {
		return nil, err
	}

	ts := time.Unix(int64(s.currentAdjustedUnix()), 0).UTC().Format("Mon Jan 02 2006 15:04:05 GMT+0000 (Coordinated Universal Time)")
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
	_ = conn.SetWriteDeadline(time.Now().Add(8 * time.Second))
	if err := conn.WriteMessage(websocket.TextMessage, []byte(ssmlMsg)); err != nil {
		return nil, err
	}

	// Collect binary MP3 audio frames until explicit Path:turn.end
	var audioBuf bytes.Buffer
	pathAudioSep := []byte("Path:audio\r\n")

	for {
		_ = conn.SetReadDeadline(time.Now().Add(10 * time.Second))
		msgType, data, err := conn.ReadMessage()
		if err != nil {
			// Never return partial/truncated MP3 when the stream drops before Path:turn.end
			return nil, fmt.Errorf("Edge TTS stream interrupted before turn.end: %w", err)
		}
		switch msgType {
		case websocket.TextMessage:
			if strings.Contains(string(data), "Path:turn.end") {
				s.wsLastUse = time.Now()
				return audioBuf.Bytes(), nil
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
	}
}
