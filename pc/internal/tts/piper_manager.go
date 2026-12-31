package tts

import (
	"archive/tar"
	"archive/zip"
	"compress/bzip2"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"unicode"
)

const (
	sherpaWinRuntimeURL = "https://github.com/k2-fsa/sherpa-onnx/releases/download/v1.13.8/sherpa-onnx-v1.13.8-win-x64-shared-MT-Release-lib.tar.bz2"
	espeakDataZipURL    = "https://github.com/k2-fsa/sherpa-onnx/releases/download/tts-models/espeak-ng-data.zip"
	vietPiperHFBase     = "https://huggingface.co/vnhellboy/vietnamese-piper-voices/resolve/main"
	maiLinhHFBase       = "https://huggingface.co/beyoru/MaiLinh-TTS-CoreML/resolve/main/Mai%20Linh"
	vietTinyHFBase      = "https://huggingface.co/anhnq1130/VietTiny-TTS/resolve/main/sherpa-onnx"
)

// PiperVoiceSpec describes an on-demand downloadable offline neural TTS voice.
type PiperVoiceSpec struct {
	ID           string `json:"id"` // e.g. "piper:viettiny-ngoc_huyen", "piper:mailinh"
	ModelKey     string `json:"modelKey"`
	ModelKind    string `json:"modelKind"` // "viettiny" | "piper_json" | "piper_sherpa"
	SpeakerID    int32  `json:"speakerId"`
	Name         string `json:"name"`
	Description  string `json:"description"`
	Language     string `json:"language"`
	Gender       string `json:"gender"`
	OnnxFileName string `json:"onnxFileName"`
	OnnxURL      string `json:"onnxUrl"`
	TokensURL    string `json:"tokensUrl"`
	LexiconURL   string `json:"lexiconUrl"`
	ConfigURL    string `json:"configUrl"`
	ApproxSizeMB int    `json:"approxSizeMb"`
}

// PiperVoiceStatus represents the installation and download state of a Piper voice.
type PiperVoiceStatus struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Description  string `json:"description"`
	Language     string `json:"language"`
	Gender       string `json:"gender"`
	ApproxSizeMB int    `json:"approxSizeMb"`
	Installed    bool   `json:"installed"`
	Downloading  bool   `json:"downloading"`
	Progress     int    `json:"progress"` // 0..100
	Stage        string `json:"stage"`
	Error        string `json:"error"`
}

var curatedPiperVoices = []PiperVoiceSpec{
	// --- VietTiny-TTS (6.2 MB shared model, ultra-fast 70x CPU, 24 expressive voices) ---
	{
		ID:           "piper:viettiny-ngoc_huyen",
		ModelKey:     "viettiny-sherpa",
		ModelKind:    "viettiny",
		SpeakerID:    1,
		Name:         "Ngọc Huyền (Nữ · VietTiny AI)",
		Description:  "VietTiny-TTS siêu nhẹ (6 MB dùng chung 6 giọng) — tự nhiên, truyền cảm, đọc được cả Anh-Việt",
		Language:     "vi",
		Gender:       "Female",
		OnnxFileName: "model.onnx",
		OnnxURL:      vietTinyHFBase + "/model.onnx",
		TokensURL:    vietTinyHFBase + "/tokens.txt",
		LexiconURL:   vietTinyHFBase + "/lexicon.txt",
		ApproxSizeMB: 7,
	},
	{
		ID:           "piper:viettiny-hai_dang",
		ModelKey:     "viettiny-sherpa",
		ModelKind:    "viettiny",
		SpeakerID:    2,
		Name:         "Hải Đăng (Nam · VietTiny AI)",
		Description:  "Giọng nam trẻ trung, rõ chữ, hợp đọc truyện hiện đại & khoa huyễn (dùng chung gói 6 MB)",
		Language:     "vi",
		Gender:       "Male",
		OnnxFileName: "model.onnx",
		OnnxURL:      vietTinyHFBase + "/model.onnx",
		TokensURL:    vietTinyHFBase + "/tokens.txt",
		LexiconURL:   vietTinyHFBase + "/lexicon.txt",
		ApproxSizeMB: 7,
	},
	{
		ID:           "piper:viettiny-truc_ly",
		ModelKey:     "viettiny-sherpa",
		ModelKind:    "viettiny",
		SpeakerID:    0,
		Name:         "Trúc Ly (Nữ · VietTiny AI)",
		Description:  "Giọng nữ dịu dàng, nhịp đọc tự nhiên (dùng chung gói 6 MB)",
		Language:     "vi",
		Gender:       "Female",
		OnnxFileName: "model.onnx",
		OnnxURL:      vietTinyHFBase + "/model.onnx",
		TokensURL:    vietTinyHFBase + "/tokens.txt",
		LexiconURL:   vietTinyHFBase + "/lexicon.txt",
		ApproxSizeMB: 7,
	},
	{
		ID:           "piper:viettiny-quang_son",
		ModelKey:     "viettiny-sherpa",
		ModelKind:    "viettiny",
		SpeakerID:    3,
		Name:         "Quang Sơn (Nam trầm · VietTiny AI)",
		Description:  "Giọng nam trầm ổn kể chuyện kiếm hiệp / tiên hiệp (dùng chung gói 6 MB)",
		Language:     "vi",
		Gender:       "Male",
		OnnxFileName: "model.onnx",
		OnnxURL:      vietTinyHFBase + "/model.onnx",
		TokensURL:    vietTinyHFBase + "/tokens.txt",
		LexiconURL:   vietTinyHFBase + "/lexicon.txt",
		ApproxSizeMB: 7,
	},
	{
		ID:           "piper:viettiny-mai_anh",
		ModelKey:     "viettiny-sherpa",
		ModelKind:    "viettiny",
		SpeakerID:    9,
		Name:         "Mai Anh (Nữ · VietTiny AI)",
		Description:  "Giọng nữ trong trẻo, dễ nghe khi nghe truyện dài (dùng chung gói 6 MB)",
		Language:     "vi",
		Gender:       "Female",
		OnnxFileName: "model.onnx",
		OnnxURL:      vietTinyHFBase + "/model.onnx",
		TokensURL:    vietTinyHFBase + "/tokens.txt",
		LexiconURL:   vietTinyHFBase + "/lexicon.txt",
		ApproxSizeMB: 7,
	},
	{
		ID:           "piper:viettiny-thai_son",
		ModelKey:     "viettiny-sherpa",
		ModelKind:    "viettiny",
		SpeakerID:    5,
		Name:         "Thái Sơn (Nam · VietTiny AI)",
		Description:  "Giọng nam mạnh mẽ, giàu biểu cảm (dùng chung gói 6 MB)",
		Language:     "vi",
		Gender:       "Male",
		OnnxFileName: "model.onnx",
		OnnxURL:      vietTinyHFBase + "/model.onnx",
		TokensURL:    vietTinyHFBase + "/tokens.txt",
		LexiconURL:   vietTinyHFBase + "/lexicon.txt",
		ApproxSizeMB: 7,
	},

	// --- Mai Linh (Piper VITS chuẩn từ beyoru/MaiLinh-TTS-CoreML) ---
	{
		ID:           "piper:mailinh",
		ModelKey:     "mailinh",
		ModelKind:    "piper_json",
		SpeakerID:    0,
		Name:         "Mai Linh (Nữ · Piper VITS)",
		Description:  "Giọng nữ Việt tự nhiên chất lượng cao (beyoru/MaiLinh-TTS), chạy 100% offline",
		Language:     "vi",
		Gender:       "Female",
		OnnxFileName: "mailinh250626.onnx",
		OnnxURL:      maiLinhHFBase + "/mailinh250626.onnx",
		ConfigURL:    maiLinhHFBase + "/mailinh250626.onnx.json",
		ApproxSizeMB: 63,
	},

	// --- Vietnamese Piper Voices (vnhellboy) ---
	{
		ID:           "piper:vi_VN-tramvang-medium",
		ModelKey:     "vi_VN-tramvang-medium",
		ModelKind:    "piper_sherpa",
		SpeakerID:    0,
		Name:         "Trầm Vang (Nam kể chuyện · Piper)",
		Description:  "Giọng nam miền Bắc trầm vang, thiết kế riêng để đọc truyện offline",
		Language:     "vi",
		Gender:       "Male",
		OnnxFileName: "vi_VN-tramvang-medium.onnx",
		OnnxURL:      vietPiperHFBase + "/vits-piper-vi_VN-tramvang-medium/vi_VN-tramvang-medium.onnx",
		TokensURL:    vietPiperHFBase + "/vits-piper-vi_VN-tramvang-medium/tokens.txt",
		ApproxSizeMB: 63,
	},
	{
		ID:           "piper:vi_VN-diemdam-medium",
		ModelKey:     "vi_VN-diemdam-medium",
		ModelKind:    "piper_sherpa",
		SpeakerID:    0,
		Name:         "Điềm Đạm (Nam ấm áp · Piper)",
		Description:  "Giọng nam miền Bắc điềm đạm, nhẹ nhàng, dễ nghe khi thư giãn",
		Language:     "vi",
		Gender:       "Male",
		OnnxFileName: "vi_VN-diemdam-medium.onnx",
		OnnxURL:      vietPiperHFBase + "/vits-piper-vi_VN-diemdam-medium/vi_VN-diemdam-medium.onnx",
		TokensURL:    vietPiperHFBase + "/vits-piper-vi_VN-diemdam-medium/tokens.txt",
		ApproxSizeMB: 63,
	},
	{
		ID:           "piper:vi_VN-altotram-medium",
		ModelKey:     "vi_VN-altotram-medium",
		ModelKind:    "piper_sherpa",
		SpeakerID:    0,
		Name:         "Alto Trầm (Nữ ấm · Piper)",
		Description:  "Giọng nữ miền Bắc tông trầm ấm, không chói tai khi nghe lâu",
		Language:     "vi",
		Gender:       "Female",
		OnnxFileName: "vi_VN-altotram-medium.onnx",
		OnnxURL:      vietPiperHFBase + "/vits-piper-vi_VN-altotram-medium/vi_VN-altotram-medium.onnx",
		TokensURL:    vietPiperHFBase + "/vits-piper-vi_VN-altotram-medium/tokens.txt",
		ApproxSizeMB: 63,
	},
}

type piperDownloadState struct {
	downloading bool
	progress    int
	stage       string
	errMsg      string
}

// PiperManager manages on-demand downloads of sherpa-onnx runtime, espeak-ng-data,
// Piper VITS voice models, and hosts the native offline TTS engine.
type PiperManager struct {
	mu          sync.RWMutex
	baseDir     string
	states      map[string]*piperDownloadState
	engine      *piperNativeEngine
	client      *http.Client
	vietTinyLex map[string]string
}

func NewPiperManager(baseDir string) *PiperManager {
	if baseDir != "" {
		_ = os.MkdirAll(baseDir, 0o755)
	}
	return &PiperManager{
		baseDir: baseDir,
		states:  make(map[string]*piperDownloadState),
		engine:  newPiperNativeEngine(),
		client:  &http.Client{Timeout: 0}, // large model downloads use ctx cancellation
	}
}

func (m *PiperManager) SetBaseDir(baseDir string) {
	if baseDir != "" {
		_ = os.MkdirAll(baseDir, 0o755)
	}
	m.mu.Lock()
	m.baseDir = baseDir
	m.mu.Unlock()
	m.engine.Release()
}

func (m *PiperManager) Close() {
	m.engine.Release()
}

func (m *PiperManager) runtimeDir() string {
	m.mu.RLock()
	base := m.baseDir
	m.mu.RUnlock()
	return filepath.Join(base, "runtime")
}

func (m *PiperManager) espeakDir() string {
	m.mu.RLock()
	base := m.baseDir
	m.mu.RUnlock()
	return filepath.Join(base, "espeak-ng-data")
}

func (m *PiperManager) voiceDir(spec PiperVoiceSpec) string {
	m.mu.RLock()
	base := m.baseDir
	m.mu.RUnlock()
	return filepath.Join(base, "voices", spec.ModelKey)
}

func (m *PiperManager) isRuntimeReady() bool {
	if m.baseDir == "" {
		return false
	}
	info, err := os.Stat(filepath.Join(m.runtimeDir(), "sherpa-onnx-c-api.dll"))
	return err == nil && info.Size() > 100_000
}

func (m *PiperManager) isEspeakReady() bool {
	if m.baseDir == "" {
		return false
	}
	info, err := os.Stat(filepath.Join(m.espeakDir(), "phontab"))
	return err == nil && info.Size() > 0
}

func (m *PiperManager) isVoiceInstalled(spec PiperVoiceSpec) bool {
	if !m.isRuntimeReady() {
		return false
	}
	vdir := m.voiceDir(spec)
	onnxInfo, err1 := os.Stat(filepath.Join(vdir, spec.OnnxFileName))
	tokInfo, err2 := os.Stat(filepath.Join(vdir, "tokens.txt"))
	if err1 != nil || onnxInfo.Size() < 1_000_000 || err2 != nil || tokInfo.Size() == 0 {
		return false
	}
	if spec.ModelKind == "viettiny" {
		lexInfo, err3 := os.Stat(filepath.Join(vdir, "lexicon.txt"))
		return err3 == nil && lexInfo.Size() > 0
	}
	return m.isEspeakReady()
}

func findPiperSpec(voiceID string) (PiperVoiceSpec, bool) {
	for _, v := range curatedPiperVoices {
		if v.ID == voiceID || v.ModelKey == voiceID {
			return v, true
		}
	}
	return PiperVoiceSpec{}, false
}

// ListVoices returns all curated Piper voices with live install/download status.
func (m *PiperManager) ListVoices() []PiperVoiceStatus {
	out := make([]PiperVoiceStatus, 0, len(curatedPiperVoices))
	m.mu.RLock()
	defer m.mu.RUnlock()
	for _, v := range curatedPiperVoices {
		st := m.states[v.ID]
		status := PiperVoiceStatus{
			ID:           v.ID,
			Name:         v.Name,
			Description:  v.Description,
			Language:     v.Language,
			Gender:       v.Gender,
			ApproxSizeMB: v.ApproxSizeMB,
			Installed:    m.isVoiceInstalled(v),
		}
		if st != nil {
			status.Downloading = st.downloading
			status.Progress = st.progress
			status.Stage = st.stage
			status.Error = st.errMsg
		}
		out = append(out, status)
	}
	return out
}

// InstalledVoiceInfos returns VoiceInfo entries for installed Piper voices to include in the player dropdown.
func (m *PiperManager) InstalledVoiceInfos() []VoiceInfo {
	var out []VoiceInfo
	for _, v := range curatedPiperVoices {
		if m.isVoiceInstalled(v) {
			out = append(out, VoiceInfo{
				ID:       v.ID,
				Name:     v.Name,
				Language: v.Language,
				Gender:   v.Gender,
				Engine:   "piper",
			})
		}
	}
	return out
}

func (m *PiperManager) setDownloadState(voiceID string, downloading bool, progress int, stage, errMsg string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	st, ok := m.states[voiceID]
	if !ok {
		st = &piperDownloadState{}
		m.states[voiceID] = st
	}
	st.downloading = downloading
	st.progress = progress
	st.stage = stage
	st.errMsg = errMsg
}

// DownloadVoice downloads sherpa-onnx runtime (if needed), espeak-ng-data (if needed), and the voice model.
func (m *PiperManager) DownloadVoice(ctx context.Context, voiceID string) error {
	spec, ok := findPiperSpec(voiceID)
	if !ok {
		return fmt.Errorf("không tìm thấy giọng Piper %q", voiceID)
	}
	if m.baseDir == "" {
		return errors.New("chưa cấu hình thư mục lưu giọng Piper")
	}

	m.mu.Lock()
	if st, exists := m.states[spec.ID]; exists && st.downloading {
		m.mu.Unlock()
		return nil
	}
	m.states[spec.ID] = &piperDownloadState{downloading: true, progress: 1, stage: "Đang chuẩn bị..."}
	m.mu.Unlock()

	fail := func(err error) error {
		m.setDownloadState(spec.ID, false, 0, "", err.Error())
		return err
	}

	// 1. Download sherpa-onnx Windows x64 shared runtime (~8 MB) once
	if !m.isRuntimeReady() {
		m.setDownloadState(spec.ID, true, 5, "Đang tải runtime Sherpa-ONNX (~8 MB)...", "")
		if err := m.downloadAndExtractRuntime(ctx, func(pct int) {
			m.setDownloadState(spec.ID, true, 5+(pct*15/100), "Đang tải runtime Sherpa-ONNX...", "")
		}); err != nil {
			return fail(fmt.Errorf("tải runtime Sherpa-ONNX lỗi: %w", err))
		}
	}

	// 2. Download espeak-ng-data (~9 MB) once for Piper VITS models (VietTiny uses lexicon.txt instead)
	if spec.ModelKind != "viettiny" && !m.isEspeakReady() {
		m.setDownloadState(spec.ID, true, 22, "Đang tải dữ liệu phát âm eSpeak-NG (~9 MB)...", "")
		if err := m.downloadAndExtractEspeak(ctx, func(pct int) {
			m.setDownloadState(spec.ID, true, 22+(pct*13/100), "Đang tải dữ liệu phát âm eSpeak-NG...", "")
		}); err != nil {
			return fail(fmt.Errorf("tải eSpeak-NG lỗi: %w", err))
		}
	}

	// 3. Download model assets according to ModelKind
	vdir := m.voiceDir(spec)
	if err := os.MkdirAll(vdir, 0o755); err != nil {
		return fail(err)
	}

	onnxPath := filepath.Join(vdir, spec.OnnxFileName)
	tokensPath := filepath.Join(vdir, "tokens.txt")

	switch spec.ModelKind {
	case "viettiny":
		m.setDownloadState(spec.ID, true, 30, "Đang tải từ điển phát âm VietTiny...", "")
		if err := m.downloadFile(ctx, spec.TokensURL, tokensPath, nil); err != nil {
			return fail(fmt.Errorf("tải tokens.txt lỗi: %w", err))
		}
		if err := m.downloadFile(ctx, spec.LexiconURL, filepath.Join(vdir, "lexicon.txt"), nil); err != nil {
			return fail(fmt.Errorf("tải lexicon.txt lỗi: %w", err))
		}
		m.setDownloadState(spec.ID, true, 45, "Đang tải model VietTiny (~6.2 MB)...", "")
		if err := m.downloadFile(ctx, spec.OnnxURL, onnxPath, func(pct int) {
			m.setDownloadState(spec.ID, true, 45+(pct*54/100), fmt.Sprintf("Đang tải VietTiny (%d%%)...", pct), "")
		}); err != nil {
			return fail(fmt.Errorf("tải model VietTiny lỗi: %w", err))
		}

	case "piper_json":
		jsonPath := onnxPath + ".json"
		m.setDownloadState(spec.ID, true, 36, "Đang tải cấu hình giọng (.onnx.json)...", "")
		if err := m.downloadFile(ctx, spec.ConfigURL, jsonPath, nil); err != nil {
			return fail(fmt.Errorf("tải .onnx.json lỗi: %w", err))
		}
		sr, espeakVoice, nSpk, err := GenerateTokensFromPiperJSON(jsonPath, tokensPath)
		if err != nil {
			return fail(fmt.Errorf("tạo tokens.txt lỗi: %w", err))
		}
		m.setDownloadState(spec.ID, true, 40, fmt.Sprintf("Đang tải giọng %s (~%d MB)...", spec.Name, spec.ApproxSizeMB), "")
		if err := m.downloadFile(ctx, spec.OnnxURL, onnxPath, func(pct int) {
			m.setDownloadState(spec.ID, true, 40+(pct*56/100), fmt.Sprintf("Đang tải giọng (%d%%)...", pct), "")
		}); err != nil {
			return fail(fmt.Errorf("tải model ONNX lỗi: %w", err))
		}
		m.setDownloadState(spec.ID, true, 97, "Đang gắn metadata Sherpa-ONNX...", "")
		if err := EnsurePiperONNXMetadata(onnxPath, sr, espeakVoice, nSpk); err != nil {
			return fail(fmt.Errorf("gắn metadata ONNX lỗi: %w", err))
		}

	default: // "piper_sherpa"
		m.setDownloadState(spec.ID, true, 36, "Đang tải bảng ký tự (tokens.txt)...", "")
		if err := m.downloadFile(ctx, spec.TokensURL, tokensPath, nil); err != nil {
			return fail(fmt.Errorf("tải tokens.txt lỗi: %w", err))
		}
		m.setDownloadState(spec.ID, true, 40, fmt.Sprintf("Đang tải giọng %s (~%d MB)...", spec.Name, spec.ApproxSizeMB), "")
		if err := m.downloadFile(ctx, spec.OnnxURL, onnxPath, func(pct int) {
			m.setDownloadState(spec.ID, true, 40+(pct*59/100), fmt.Sprintf("Đang tải giọng (%d%%)...", pct), "")
		}); err != nil {
			return fail(fmt.Errorf("tải model ONNX lỗi: %w", err))
		}
	}

	m.setDownloadState(spec.ID, false, 100, "Đã cài đặt", "")
	return nil
}

// DeleteVoice removes a downloaded voice model from disk.
func (m *PiperManager) DeleteVoice(voiceID string) error {
	spec, ok := findPiperSpec(voiceID)
	if !ok {
		return fmt.Errorf("không tìm thấy giọng %q", voiceID)
	}
	m.engine.ReleaseIfVoice(spec.ModelKey)
	if err := os.RemoveAll(m.voiceDir(spec)); err != nil {
		return err
	}
	m.setDownloadState(spec.ID, false, 0, "", "")
	return nil
}

// SynthesizeWAV generates 16-bit mono WAV bytes completely offline using sherpa-onnx.
func (m *PiperManager) SynthesizeWAV(ctx context.Context, text, voiceID string, rate float64) ([]byte, error) {
	spec, ok := findPiperSpec(voiceID)
	if !ok {
		return nil, fmt.Errorf("giọng offline không hợp lệ: %s", voiceID)
	}
	if !m.isVoiceInstalled(spec) {
		return nil, fmt.Errorf("giọng %s chưa được tải — hãy mở Cài đặt → Giọng đọc Offline để tải", spec.Name)
	}
	normalized := NormalizeVietnameseForTTS(text, true)
	if normalized == "" {
		return nil, errors.New("văn bản đọc đang trống")
	}
	if rate < 0.55 {
		rate = 0.55
	} else if rate > 2.2 {
		rate = 2.2
	}
	vdir := m.voiceDir(spec)
	lexiconPath := ""
	tokensPath := filepath.Join(vdir, "tokens.txt")
	espeakDir := m.espeakDir()
	inputText := normalized
	if spec.ModelKind == "viettiny" {
		// Map each Vietnamese/English word to a pure-ASCII word key w<idx> backed by
		// lexicon_sherpa.txt ("w<idx> tok1 tok2 ..."). This keeps original tokens.txt intact
		// so sherpa-onnx inserts space token (ID 16) ONLY between words, never between phonemes!
		wordKeys, sherpaLexPath, err := m.ensureVietTinyWordLexicon(vdir)
		if err != nil {
			return nil, fmt.Errorf("nạp từ điển VietTiny lỗi: %w", err)
		}
		inputText = encodeTextToVietTinyKeys(normalized, wordKeys)
		if inputText == "" {
			return nil, errors.New("không chuyển được văn bản sang từ điển VietTiny")
		}
		lexiconPath = sherpaLexPath
		espeakDir = ""
	}
	return m.engine.SynthesizeWAV(
		ctx,
		m.runtimeDir(),
		spec.ModelKey,
		filepath.Join(vdir, spec.OnnxFileName),
		lexiconPath,
		tokensPath,
		espeakDir,
		inputText,
		spec.SpeakerID,
		float32(rate),
	)
}

func (m *PiperManager) ensureVietTinyWordLexicon(vdir string) (map[string]string, string, error) {
	sherpaLexPath := filepath.Join(vdir, "lexicon_sherpa_words.txt")

	m.mu.RLock()
	if len(m.vietTinyLex) > 0 {
		if _, err := os.Stat(sherpaLexPath); err == nil {
			lex := m.vietTinyLex
			m.mu.RUnlock()
			return lex, sherpaLexPath, nil
		}
	}
	m.mu.RUnlock()

	// 1. Parse valid single-rune token symbols from tokens.txt
	tokRaw, err := os.ReadFile(filepath.Join(vdir, "tokens.txt"))
	if err != nil {
		return nil, "", err
	}
	validToks := make(map[rune]bool, 256)
	for _, line := range strings.Split(string(tokRaw), "\n") {
		line = strings.TrimRight(line, "\r")
		if line == "" {
			continue
		}
		lastSpace := strings.LastIndexByte(line, ' ')
		if lastSpace <= 0 {
			continue
		}
		runes := []rune(line[:lastSpace])
		if len(runes) == 1 && runes[0] != ' ' {
			validToks[runes[0]] = true
		}
	}

	// 2. Parse VietTiny's 108k-word lexicon.txt ("word || ipa") -> word -> "w<idx>" + lexicon_sherpa_words.txt
	raw, err := os.ReadFile(filepath.Join(vdir, "lexicon.txt"))
	if err != nil {
		return nil, "", err
	}
	wordToKey := make(map[string]string, 110000)
	var lexOut strings.Builder
	lexOut.Grow(len(raw) * 2)

	idx := 0
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		sep := strings.Index(line, " || ")
		if sep <= 0 {
			continue
		}
		word := strings.TrimSpace(line[:sep])
		ipa := strings.TrimSpace(line[sep+4:])
		if word == "" || ipa == "" {
			continue
		}
		if _, dup := wordToKey[word]; dup {
			continue
		}
		var phs []string
		for _, r := range ipa {
			if validToks[r] {
				phs = append(phs, string(r))
			}
		}
		if len(phs) == 0 {
			continue
		}
		key := fmt.Sprintf("w%d", idx)
		idx++
		wordToKey[word] = key
		lexOut.WriteString(key)
		for _, p := range phs {
			lexOut.WriteByte(' ')
			lexOut.WriteString(p)
		}
		lexOut.WriteByte('\n')
	}

	tmpPath := sherpaLexPath + ".tmp"
	if err := os.WriteFile(tmpPath, []byte(lexOut.String()), 0o644); err != nil {
		return nil, "", err
	}
	if err := os.Rename(tmpPath, sherpaLexPath); err != nil {
		return nil, "", err
	}

	m.mu.Lock()
	m.vietTinyLex = wordToKey
	m.mu.Unlock()
	return wordToKey, sherpaLexPath, nil
}

func encodeTextToVietTinyKeys(text string, wordKeys map[string]string) string {
	var parts []string
	var wordBuf strings.Builder

	flushWord := func() {
		if wordBuf.Len() == 0 {
			return
		}
		w := strings.ToLower(wordBuf.String())
		wordBuf.Reset()
		if key, ok := wordKeys[w]; ok {
			parts = append(parts, key)
		}
	}

	for _, r := range text {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			wordBuf.WriteRune(r)
			continue
		}
		flushWord()
		switch r {
		case ',', '.', '!', '?':
			parts = append(parts, string(r))
		case ';', ':':
			parts = append(parts, ",")
		case '\n':
			parts = append(parts, ".")
		}
	}
	flushWord()
	return strings.Join(parts, " ")
}

func textToVietTinyIPA(text string, lex map[string]string) string {
	var out strings.Builder
	out.Grow(len(text) * 2)

	var wordBuf strings.Builder
	flushWord := func() {
		if wordBuf.Len() == 0 {
			return
		}
		w := strings.ToLower(wordBuf.String())
		wordBuf.Reset()
		if ipa, ok := lex[w]; ok {
			if out.Len() > 0 {
				out.WriteByte(' ')
			}
			out.WriteString(ipa)
		}
	}

	for _, r := range text {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			wordBuf.WriteRune(r)
			continue
		}
		flushWord()
		switch r {
		case ',', '.', '!', '?', ';', ':':
			out.WriteRune(r)
		case '\n':
			out.WriteByte('.')
		}
	}
	flushWord()
	return strings.TrimSpace(out.String())
}

func (m *PiperManager) downloadFile(ctx context.Context, url, destPath string, onProgress func(pct int)) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "PhoenixReader/1.0")
	resp, err := m.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}

	tmpPath := destPath + ".tmp"
	f, err := os.Create(tmpPath)
	if err != nil {
		return err
	}
	total := resp.ContentLength
	var written int64
	buf := make([]byte, 64*1024)
	lastReport := time.Now()
	for {
		n, rerr := resp.Body.Read(buf)
		if n > 0 {
			if _, werr := f.Write(buf[:n]); werr != nil {
				_ = f.Close()
				_ = os.Remove(tmpPath)
				return werr
			}
			written += int64(n)
			if onProgress != nil && total > 0 && time.Since(lastReport) > 150*time.Millisecond {
				onProgress(int((written * 100) / total))
				lastReport = time.Now()
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			_ = f.Close()
			_ = os.Remove(tmpPath)
			return rerr
		}
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	if onProgress != nil {
		onProgress(100)
	}
	return os.Rename(tmpPath, destPath)
}

func (m *PiperManager) downloadAndExtractRuntime(ctx context.Context, onProgress func(pct int)) error {
	rdir := m.runtimeDir()
	if err := os.MkdirAll(rdir, 0o755); err != nil {
		return err
	}
	archivePath := filepath.Join(rdir, "sherpa-runtime.tar.bz2")
	defer os.Remove(archivePath)

	if err := m.downloadFile(ctx, sherpaWinRuntimeURL, archivePath, onProgress); err != nil {
		return err
	}

	f, err := os.Open(archivePath)
	if err != nil {
		return err
	}
	defer f.Close()

	tr := tar.NewReader(bzip2.NewReader(f))
	extracted := 0
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		if hdr.Typeflag != tar.TypeReg {
			continue
		}
		base := filepath.Base(hdr.Name)
		if !strings.HasSuffix(strings.ToLower(base), ".dll") {
			continue
		}
		outPath := filepath.Join(rdir, base)
		outFile, err := os.Create(outPath + ".tmp")
		if err != nil {
			return err
		}
		if _, err := io.Copy(outFile, tr); err != nil {
			_ = outFile.Close()
			_ = os.Remove(outPath + ".tmp")
			return err
		}
		_ = outFile.Close()
		if err := os.Rename(outPath+".tmp", outPath); err != nil {
			return err
		}
		extracted++
	}
	if extracted == 0 {
		return errors.New("không tìm thấy DLL trong gói sherpa-onnx")
	}
	return nil
}

func (m *PiperManager) downloadAndExtractEspeak(ctx context.Context, onProgress func(pct int)) error {
	m.mu.RLock()
	baseDir := m.baseDir
	m.mu.RUnlock()
	if err := os.MkdirAll(baseDir, 0o755); err != nil {
		return err
	}
	zipPath := filepath.Join(baseDir, "espeak-ng-data.zip")
	defer os.Remove(zipPath)

	if err := m.downloadFile(ctx, espeakDataZipURL, zipPath, onProgress); err != nil {
		return err
	}

	zr, err := zip.OpenReader(zipPath)
	if err != nil {
		return err
	}
	defer zr.Close()

	cleanBase := filepath.Clean(baseDir) + string(os.PathSeparator)
	for _, zf := range zr.File {
		target := filepath.Join(baseDir, filepath.FromSlash(zf.Name))
		if !strings.HasPrefix(filepath.Clean(target)+string(os.PathSeparator), cleanBase) && filepath.Clean(target) != filepath.Clean(baseDir) {
			continue // guard zip-slip
		}
		if zf.FileInfo().IsDir() {
			_ = os.MkdirAll(target, 0o755)
			continue
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		rc, err := zf.Open()
		if err != nil {
			return err
		}
		out, err := os.Create(target)
		if err != nil {
			_ = rc.Close()
			return err
		}
		_, copyErr := io.Copy(out, rc)
		_ = out.Close()
		_ = rc.Close()
		if copyErr != nil {
			return copyErr
		}
	}
	return nil
}
