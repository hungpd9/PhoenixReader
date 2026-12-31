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

// Service synthesizes speech using Microsoft Edge Neural TTS with RAM + Disk LRU caching.
type Service struct {
	mu        sync.RWMutex
	cache     map[string]string
	order     []string
	inflight  map[string]*inflightCall
	sem       chan struct{} // limit concurrent Edge WS dials to 3 to avoid rate-limiting while never deadlocking foreground
	cacheDir  string
	clockSkew float64
	muid      string
	piper     *PiperManager
}

type inflightCall struct {
	done chan struct{}
	res  *SynthesizeResult
	err  error
}

func NewService() *Service {
	return NewServiceWithCacheDir("")
}

func NewServiceWithCacheDir(cacheDir string) *Service {
	var piperDir string
	if cacheDir != "" {
		_ = os.MkdirAll(cacheDir, 0o755)
		piperDir = filepath.Join(filepath.Dir(cacheDir), "tts_piper")
	}
	return &Service{
		cache:    make(map[string]string),
		inflight: make(map[string]*inflightCall),
		sem:      make(chan struct{}, 3),
		cacheDir: cacheDir,
		muid:     generateMUID(),
		piper:    NewPiperManager(piperDir),
	}
}

// SetCacheDir updates the disk cache and Piper model directories (e.g. after storage relocation).
func (s *Service) SetCacheDir(cacheDir string) {
	if cacheDir != "" {
		_ = os.MkdirAll(cacheDir, 0o755)
		s.piper.SetBaseDir(filepath.Join(filepath.Dir(cacheDir), "tts_piper"))
	}
	s.mu.Lock()
	s.cacheDir = cacheDir
	s.mu.Unlock()
}

// Close releases native Piper TTS engine resources.
func (s *Service) Close() {
	if s.piper != nil {
		s.piper.Close()
	}
}

func (s *Service) ListPiperVoices() []PiperVoiceStatus {
	return s.piper.ListVoices()
}

func (s *Service) DownloadPiperVoice(ctx context.Context, voiceID string) error {
	return s.piper.DownloadVoice(ctx, voiceID)
}

func (s *Service) DeletePiperVoice(voiceID string) error {
	return s.piper.DeleteVoice(voiceID)
}

// ListVoices returns installed offline Piper AI voices, Edge Neural online voices, and system voice.
func (s *Service) ListVoices() []VoiceInfo {
	voices := make([]VoiceInfo, 0, 14)
	if s.piper != nil {
		voices = append(voices, s.piper.InstalledVoiceInfos()...)
	}
	voices = append(voices,
		VoiceInfo{ID: "vi-VN-HoaiMyNeural", Name: "Hoài My (Nữ · Edge Online)", Language: "vi", Gender: "Female", Engine: "edge"},
		VoiceInfo{ID: "vi-VN-NamMinhNeural", Name: "Nam Minh (Nam · Edge Online)", Language: "vi", Gender: "Male", Engine: "edge"},
		VoiceInfo{ID: "en-US-AriaNeural", Name: "Aria (Female · English US)", Language: "en", Gender: "Female", Engine: "edge"},
		VoiceInfo{ID: "en-US-GuyNeural", Name: "Guy (Male · English US)", Language: "en", Gender: "Male", Engine: "edge"},
		VoiceInfo{ID: "en-GB-SoniaNeural", Name: "Sonia (Female · English UK)", Language: "en", Gender: "Female", Engine: "edge"},
		VoiceInfo{ID: "zh-CN-XiaoxiaoNeural", Name: "Xiaoxiao (女 · 中文)", Language: "zh", Gender: "Female", Engine: "edge"},
		VoiceInfo{ID: "ja-JP-NanamiNeural", Name: "Nanami (女性 · 日本語)", Language: "ja", Gender: "Female", Engine: "edge"},
		VoiceInfo{ID: "ko-KR-SunHiNeural", Name: "SunHi (여성 · 한국어)", Language: "ko", Gender: "Female", Engine: "edge"},
		VoiceInfo{ID: "system", Name: "Giọng hệ thống (Windows Offline)", Language: "all", Gender: "System", Engine: "system"},
	)
	return voices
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

// Synthesize generates audio (MP3 via Edge Neural or WAV via local Piper AI) with RAM + Disk cache.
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
	isPiper := strings.HasPrefix(voiceID, "piper:")
	engineName := "edge"
	fileExt := ".mp3"
	mimePrefix := "data:audio/mpeg;base64,"
	if isPiper {
		engineName = "piper"
		fileExt = ".wav"
		mimePrefix = "data:audio/wav;base64,"
	}

	rateStr := formatSSMLRate(rate)
	cacheSalt := voiceID
	if strings.HasPrefix(voiceID, "piper:viettiny-") {
		cacheSalt = voiceID + ":v2"
	}
	hashKey := cacheHashKey(cacheSalt, rateStr, cleaned)

	// 1. RAM cache (<1ms)
	s.mu.RLock()
	if cached, ok := s.cache[hashKey]; ok {
		s.mu.RUnlock()
		return &SynthesizeResult{AudioDataURI: cached, VoiceID: voiceID, Engine: engineName}, nil
	}
	cacheDir := s.cacheDir
	s.mu.RUnlock()

	// 2. Disk audio cache (~2ms, works even when offline!)
	if cacheDir != "" {
		diskPath := filepath.Join(cacheDir, hashKey+fileExt)
		if audioBytes, err := os.ReadFile(diskPath); err == nil && len(audioBytes) > 0 {
			now := time.Now()
			_ = os.Chtimes(diskPath, now, now)
			dataURI := mimePrefix + base64.StdEncoding.EncodeToString(audioBytes)
			s.putCache(hashKey, dataURI)
			return &SynthesizeResult{AudioDataURI: dataURI, VoiceID: voiceID, Engine: engineName}, nil
		}
	}

	// 3. Singleflight deduplication: if the exact same segment is already being synthesized, wait for it
	s.mu.Lock()
	if call, ok := s.inflight[hashKey]; ok {
		s.mu.Unlock()
		select {
		case <-call.done:
			return call.res, call.err
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	call := &inflightCall{done: make(chan struct{})}
	s.inflight[hashKey] = call
	s.mu.Unlock()

	defer func() {
		s.mu.Lock()
		delete(s.inflight, hashKey)
		s.mu.Unlock()
		close(call.done)
	}()

	// 4. Synthesize via local Piper AI (100% offline) OR Edge Neural TTS (IPv4 hedged)
	var audioBytes []byte
	var err error
	if isPiper {
		audioBytes, err = s.piper.SynthesizeWAV(ctx, cleaned, voiceID, rate)
	} else {
		audioBytes, err = s.synthesizeEdgeWS(ctx, cleaned, voiceID, rateStr)
	}
	if err != nil {
		call.err = err
		return nil, err
	}
	if len(audioBytes) == 0 {
		call.err = errors.New("TTS không trả về dữ liệu âm thanh")
		return nil, call.err
	}

	// Persist audio to disk atomically so replay, pause/resume, and chapter revisits are instant
	if cacheDir != "" {
		s.writeDiskCacheExt(cacheDir, hashKey, fileExt, audioBytes)
	}

	dataURI := mimePrefix + base64.StdEncoding.EncodeToString(audioBytes)
	s.putCache(hashKey, dataURI)

	call.res = &SynthesizeResult{
		AudioDataURI: dataURI,
		VoiceID:      voiceID,
		Engine:       engineName,
	}
	return call.res, nil
}

func (s *Service) writeDiskCacheExt(cacheDir, hashKey, ext string, audioBytes []byte) {
	finalPath := filepath.Join(cacheDir, hashKey+ext)
	tmpPath := finalPath + ".tmp"
	if err := os.WriteFile(tmpPath, audioBytes, 0o644); err == nil {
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
		if e.IsDir() || (!strings.HasSuffix(e.Name(), ".mp3") && !strings.HasSuffix(e.Name(), ".wav")) {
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
	// Acquire one of 3 concurrency slots so prefetch never blocks foreground play
	select {
	case s.sem <- struct{}{}:
		defer func() { <-s.sem }()
	case <-ctx.Done():
		return nil, ctx.Err()
	}

	var lastErr error
	// Up to 2 hedged rounds (up to 4 total connections):
	// Each round fires attempt A immediately; if A hasn't finished in 1.6s, fires attempt B in parallel
	// and takes whichever completes first. Cuts 15-40s tail stalls down to ~1-3s.
	for round := 0; round < 2; round++ {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if round > 0 {
			select {
			case <-time.After(300 * time.Millisecond):
			case <-ctx.Done():
				return nil, ctx.Err()
			}
		}
		audio, err := s.synthesizeHedgedRound(ctx, text, voiceID, rateStr)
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

func (s *Service) synthesizeHedgedRound(ctx context.Context, text, voiceID, rateStr string) ([]byte, error) {
	roundCtx, cancel := context.WithCancel(ctx)
	defer cancel()

	type wsResult struct {
		audio []byte
		err   error
	}
	ch := make(chan wsResult, 2)

	launch := func() {
		go func() {
			audio, err := s.synthesizeEdgeWSOnce(roundCtx, text, voiceID, rateStr)
			ch <- wsResult{audio: audio, err: err}
		}()
	}

	// Fire primary connection immediately
	launch()

	hedgeTimer := time.NewTimer(1600 * time.Millisecond)
	defer hedgeTimer.Stop()

	launchedSecond := false
	pending := 1
	var lastErr error

	for pending > 0 {
		select {
		case res := <-ch:
			pending--
			if res.err == nil && len(res.audio) > 0 {
				cancel()
				return res.audio, nil
			}
			lastErr = res.err
			// If primary failed quickly before hedge timer fired, launch backup immediately
			if !launchedSecond {
				launchedSecond = true
				pending++
				launch()
			}
		case <-hedgeTimer.C:
			if !launchedSecond {
				launchedSecond = true
				pending++
				launch()
			}
		case <-ctx.Done():
			cancel()
			return nil, ctx.Err()
		}
	}
	return nil, lastErr
}

func (s *Service) synthesizeEdgeWSOnce(ctx context.Context, text, voiceID, rateStr string) ([]byte, error) {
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

	dialCtx, cancel := context.WithTimeout(ctx, 6*time.Second)
	defer cancel()

	dialer := *websocket.DefaultDialer
	dialer.HandshakeTimeout = 5 * time.Second
	// Prefer IPv4: Microsoft Edge Anycast IPv6 nodes in VN/SEA frequently TCP-RST WebSockets mid-stream.
	netDialer := &net.Dialer{Timeout: 5 * time.Second, KeepAlive: 15 * time.Second}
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
	defer conn.Close()

	ts := time.Unix(int64(s.currentAdjustedUnix()), 0).UTC().Format("Mon Jan 02 2006 15:04:05 GMT+0000 (Coordinated Universal Time)")
	configMsg := fmt.Sprintf(
		"X-Timestamp:%s\r\nContent-Type:application/json; charset=utf-8\r\nPath:speech.config\r\n\r\n"+
			`{"context":{"synthesis":{"audio":{"metadataoptions":{"sentenceBoundaryEnabled":"true","wordBoundaryEnabled":"false"},"outputFormat":"audio-24khz-48kbitrate-mono-mp3"}}}}`+"\r\n",
		ts,
	)
	_ = conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
	if err := conn.WriteMessage(websocket.TextMessage, []byte(configMsg)); err != nil {
		return nil, err
	}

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
	_ = conn.SetWriteDeadline(time.Now().Add(5 * time.Second))
	if err := conn.WriteMessage(websocket.TextMessage, []byte(ssmlMsg)); err != nil {
		return nil, err
	}

	// Collect binary MP3 audio frames until explicit Path:turn.end (fast 6s per-frame deadline)
	var audioBuf bytes.Buffer
	pathAudioSep := []byte("Path:audio\r\n")

	for {
		_ = conn.SetReadDeadline(time.Now().Add(6 * time.Second))
		msgType, data, err := conn.ReadMessage()
		if err != nil {
			return nil, fmt.Errorf("Edge TTS stream interrupted before turn.end: %w", err)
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
