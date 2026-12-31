package tts

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

const (
	maxDiskCacheBytes    = 200 * 1024 * 1024 // 200 MB LRU disk cache for generated WAV segments
	targetDiskCacheBytes = 160 * 1024 * 1024
)

// VoiceInfo describes a curated offline TTS voice available in PhoenixReader.
type VoiceInfo struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Language string `json:"language"` // "vi", "all"
	Gender   string `json:"gender"`   // "Female", "Male", "System"
	Engine   string `json:"engine"`   // "piper" | "system"
}

// SynthesizeResult contains base64 WAV audio ready for instant playback.
type SynthesizeResult struct {
	AudioDataURI string `json:"audioDataUri"`
	VoiceID      string `json:"voiceId"`
	Engine       string `json:"engine"`
}

type inflightCall struct {
	done chan struct{}
	res  *SynthesizeResult
	err  error
}

// Service synthesizes speech 100% offline using VietTiny-TTS (via sherpa-onnx)
// with RAM + Disk LRU caching. (ViVut 1.0 runs directly in WebView2 WASM.)
type Service struct {
	mu       sync.RWMutex
	cache    map[string]string
	order    []string
	inflight map[string]*inflightCall
	cacheDir string
	piper    *PiperManager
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
		cacheDir: cacheDir,
		piper:    NewPiperManager(piperDir),
	}
}

// SetCacheDir updates the disk cache and offline model directories (e.g. after storage relocation).
func (s *Service) SetCacheDir(cacheDir string) {
	if cacheDir != "" {
		_ = os.MkdirAll(cacheDir, 0o755)
		s.piper.SetBaseDir(filepath.Join(filepath.Dir(cacheDir), "tts_piper"))
	}
	s.mu.Lock()
	s.cacheDir = cacheDir
	s.mu.Unlock()
}

// Close releases native sherpa-onnx engine resources.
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

// ListVoices returns installed offline VietTiny AI voices plus Windows System offline fallback.
func (s *Service) ListVoices() []VoiceInfo {
	voices := make([]VoiceInfo, 0, 8)
	if s.piper != nil {
		voices = append(voices, s.piper.InstalledVoiceInfos()...)
	}
	voices = append(voices, VoiceInfo{
		ID:       "system",
		Name:     "Giọng hệ thống (Windows Offline)",
		Language: "all",
		Gender:   "System",
		Engine:   "system",
	})
	return voices
}

// sanitizeTTSText strips ASCII control characters from book text.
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

// Synthesize generates 100% offline WAV audio via VietTiny-TTS (sherpa-onnx) with RAM + Disk cache.
func (s *Service) Synthesize(ctx context.Context, text, voiceID string, rate float64) (*SynthesizeResult, error) {
	cleaned := sanitizeTTSText(text)
	if cleaned == "" {
		return nil, errors.New("văn bản đọc đang trống")
	}
	if !strings.HasPrefix(voiceID, "piper:") {
		return nil, fmt.Errorf("giọng đọc không hỗ trợ tổng hợp offline backend: %s", voiceID)
	}
	if rate <= 0 {
		rate = 1.0
	}

	rateStr := fmt.Sprintf("%.2f", rate)
	hashKey := cacheHashKey(voiceID+":v2", rateStr, cleaned)

	// 1. RAM cache (<1ms)
	s.mu.RLock()
	if cached, ok := s.cache[hashKey]; ok {
		s.mu.RUnlock()
		return &SynthesizeResult{AudioDataURI: cached, VoiceID: voiceID, Engine: "piper"}, nil
	}
	cacheDir := s.cacheDir
	s.mu.RUnlock()

	// 2. Disk WAV cache (~2ms)
	if cacheDir != "" {
		diskPath := filepath.Join(cacheDir, hashKey+".wav")
		if audioBytes, err := os.ReadFile(diskPath); err == nil && len(audioBytes) > 0 {
			now := time.Now()
			_ = os.Chtimes(diskPath, now, now)
			dataURI := "data:audio/wav;base64," + base64.StdEncoding.EncodeToString(audioBytes)
			s.putCache(hashKey, dataURI)
			return &SynthesizeResult{AudioDataURI: dataURI, VoiceID: voiceID, Engine: "piper"}, nil
		}
	}

	// 3. Singleflight deduplication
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

	// 4. Local offline neural synthesis via VietTiny-TTS (sherpa-onnx)
	audioBytes, err := s.piper.SynthesizeWAV(ctx, cleaned, voiceID, rate)
	if err != nil {
		call.err = err
		return nil, err
	}
	if len(audioBytes) == 0 {
		call.err = errors.New("TTS không trả về dữ liệu âm thanh")
		return nil, call.err
	}

	if cacheDir != "" {
		s.writeDiskCache(cacheDir, hashKey, audioBytes)
	}

	dataURI := "data:audio/wav;base64," + base64.StdEncoding.EncodeToString(audioBytes)
	s.putCache(hashKey, dataURI)

	call.res = &SynthesizeResult{
		AudioDataURI: dataURI,
		VoiceID:      voiceID,
		Engine:       "piper",
	}
	return call.res, nil
}

func (s *Service) writeDiskCache(cacheDir, hashKey string, audioBytes []byte) {
	finalPath := filepath.Join(cacheDir, hashKey+".wav")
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
		if e.IsDir() || (!strings.HasSuffix(e.Name(), ".wav") && !strings.HasSuffix(e.Name(), ".mp3")) {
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
