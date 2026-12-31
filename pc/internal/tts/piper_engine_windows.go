//go:build windows

package tts

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"path/filepath"
	"runtime"
	"sync"
	"syscall"
	"unsafe"
)

// C-API struct definitions matching sherpa-onnx v1.13.8 (sherpa-onnx/c-api/c-api.h)
// Verified against Windows x64 MSVC natural alignment.

type cVitsModelConfig struct {
	model       *byte
	lexicon     *byte
	tokens      *byte
	dataDir     *byte
	noiseScale  float32
	noiseScaleW float32
	lengthScale float32
	dictDir     *byte
}

type cMatchaModelConfig struct {
	acousticModel *byte
	vocoder       *byte
	lexicon       *byte
	tokens        *byte
	dataDir       *byte
	noiseScale    float32
	lengthScale   float32
	dictDir       *byte
}

type cKokoroModelConfig struct {
	model       *byte
	voices      *byte
	tokens      *byte
	dataDir     *byte
	lengthScale float32
	dictDir     *byte
	lexicon     *byte
	lang        *byte
}

type cKittenModelConfig struct {
	model       *byte
	voices      *byte
	tokens      *byte
	dataDir     *byte
	lengthScale float32
}

type cZipvoiceModelConfig struct {
	tokens        *byte
	encoder       *byte
	decoder       *byte
	vocoder       *byte
	dataDir       *byte
	lexicon       *byte
	featScale     float32
	tShift        float32
	targetRMS     float32
	guidanceScale float32
}

type cPocketModelConfig struct {
	lmFlow                      *byte
	lmMain                      *byte
	encoder                     *byte
	decoder                     *byte
	textConditioner             *byte
	vocabJSON                   *byte
	tokenScoresJSON             *byte
	voiceEmbeddingCacheCapacity int32
}

type cSupertonicModelConfig struct {
	durationPredictor *byte
	textEncoder       *byte
	vectorEstimator   *byte
	vocoder           *byte
	ttsJSON           *byte
	unicodeIndexer    *byte
	voiceStyle        *byte
}

type cOfflineTtsModelConfig struct {
	vits       cVitsModelConfig
	numThreads int32
	debug      int32
	provider   *byte
	matcha     cMatchaModelConfig
	kokoro     cKokoroModelConfig
	kitten     cKittenModelConfig
	zipvoice   cZipvoiceModelConfig
	pocket     cPocketModelConfig
	supertonic cSupertonicModelConfig
}

type cOfflineTtsConfig struct {
	model           cOfflineTtsModelConfig
	ruleFsts        *byte
	maxNumSentences int32
	ruleFars        *byte
	silenceScale    float32
}

type cGenerationConfig struct {
	silenceScale        float32
	speed               float32
	sid                 int32
	referenceAudio      *float32
	referenceAudioLen   int32
	referenceSampleRate int32
	referenceText       *byte
	numSteps            int32
	extra               *byte
}

type cGeneratedAudio struct {
	samples    *float32
	n          int32
	sampleRate int32
}

type piperNativeEngine struct {
	mu            sync.Mutex
	dll           *syscall.LazyDLL
	procCreate    *syscall.LazyProc
	procDestroy   *syscall.LazyProc
	procGenConfig *syscall.LazyProc
	procDestroyAu *syscall.LazyProc
	loadedVoiceID string
	ttsHandle     uintptr
}

func newPiperNativeEngine() *piperNativeEngine {
	return &piperNativeEngine{}
}

func cStringBytes(s string) []byte {
	b := make([]byte, len(s)+1)
	copy(b, s)
	return b
}

func (e *piperNativeEngine) ensureDLLLocked(runtimeDir string) error {
	if e.dll != nil {
		return nil
	}
	// Tell Windows DLL loader to search runtimeDir for onnxruntime.dll alongside sherpa-onnx-c-api.dll
	k32 := syscall.NewLazyDLL("kernel32.dll")
	setDllDir := k32.NewProc("SetDllDirectoryW")
	if utf16Dir, err := syscall.UTF16PtrFromString(runtimeDir); err == nil {
		_, _, _ = setDllDir.Call(uintptr(unsafe.Pointer(utf16Dir)))
	}

	dllPath := filepath.Join(runtimeDir, "sherpa-onnx-c-api.dll")
	dll := syscall.NewLazyDLL(dllPath)
	if err := dll.Load(); err != nil {
		return fmt.Errorf("không thể nạp sherpa-onnx-c-api.dll: %w", err)
	}
	e.dll = dll
	e.procCreate = dll.NewProc("SherpaOnnxCreateOfflineTts")
	e.procDestroy = dll.NewProc("SherpaOnnxDestroyOfflineTts")
	e.procGenConfig = dll.NewProc("SherpaOnnxOfflineTtsGenerateWithConfig")
	e.procDestroyAu = dll.NewProc("SherpaOnnxDestroyOfflineTtsGeneratedAudio")
	return nil
}

func (e *piperNativeEngine) ensureModelLocked(runtimeDir, modelKey, modelPath, lexiconPath, tokensPath, espeakDir string) error {
	if err := e.ensureDLLLocked(runtimeDir); err != nil {
		return err
	}
	if e.ttsHandle != 0 && e.loadedVoiceID == modelKey {
		return nil
	}
	if e.ttsHandle != 0 {
		_, _, _ = e.procDestroy.Call(e.ttsHandle)
		e.ttsHandle = 0
		e.loadedVoiceID = ""
	}

	threads := int32(runtime.NumCPU() / 2)
	if threads < 2 {
		threads = 2
	} else if threads > 6 {
		threads = 6
	}

	// Keep Go byte slices alive until SherpaOnnxCreateOfflineTts returns
	bModel := cStringBytes(filepath.ToSlash(modelPath))
	bLexicon := cStringBytes(filepath.ToSlash(lexiconPath))
	bTokens := cStringBytes(filepath.ToSlash(tokensPath))
	bDataDir := cStringBytes(filepath.ToSlash(espeakDir))
	bEmpty := cStringBytes("")
	bProvider := cStringBytes("cpu")

	cfg := cOfflineTtsConfig{
		model: cOfflineTtsModelConfig{
			vits: cVitsModelConfig{
				model:       &bModel[0],
				lexicon:     &bLexicon[0],
				tokens:      &bTokens[0],
				dataDir:     &bDataDir[0],
				noiseScale:  0.667,
				noiseScaleW: 0.8,
				lengthScale: 1.0,
				dictDir:     &bEmpty[0],
			},
			numThreads: threads,
			debug:      0,
			provider:   &bProvider[0],
		},
		ruleFsts:        &bEmpty[0],
		maxNumSentences: 2,
		ruleFars:        &bEmpty[0],
		silenceScale:    0.2,
	}

	handle, _, callErr := e.procCreate.Call(uintptr(unsafe.Pointer(&cfg)))
	runtime.KeepAlive(bModel)
	runtime.KeepAlive(bLexicon)
	runtime.KeepAlive(bTokens)
	runtime.KeepAlive(bDataDir)
	runtime.KeepAlive(bEmpty)
	runtime.KeepAlive(bProvider)

	if handle == 0 {
		return fmt.Errorf("khởi tạo Sherpa-ONNX TTS thất bại (%v)", callErr)
	}
	e.ttsHandle = handle
	e.loadedVoiceID = modelKey
	return nil
}

func (e *piperNativeEngine) SynthesizeWAV(
	ctx context.Context,
	runtimeDir, modelKey, modelPath, lexiconPath, tokensPath, espeakDir, text string,
	sid int32,
	speed float32,
) ([]byte, error) {
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}

	e.mu.Lock()
	defer e.mu.Unlock()

	if err := e.ensureModelLocked(runtimeDir, modelKey, modelPath, lexiconPath, tokensPath, espeakDir); err != nil {
		return nil, err
	}

	bText := cStringBytes(text)
	genCfg := cGenerationConfig{
		silenceScale: 0.2,
		speed:        speed,
		sid:          sid,
	}

	// All 5 arguments are pointer-sized integers -> 100% Windows x64 ABI safe with syscall.LazyProc.Call
	audioPtr, _, callErr := e.procGenConfig.Call(
		e.ttsHandle,
		uintptr(unsafe.Pointer(&bText[0])),
		uintptr(unsafe.Pointer(&genCfg)),
		0,
		0,
	)
	runtime.KeepAlive(bText)
	runtime.KeepAlive(&genCfg)

	if audioPtr == 0 {
		return nil, fmt.Errorf("Piper không sinh được âm thanh (%v)", callErr)
	}
	defer e.procDestroyAu.Call(audioPtr)

	ga := (*cGeneratedAudio)(ptrFromUintptr(audioPtr))
	if ga.samples == nil || ga.n <= 0 || ga.sampleRate <= 0 {
		return nil, errors.New("Piper trả về 0 mẫu âm thanh")
	}

	samples := unsafe.Slice(ga.samples, int(ga.n))
	return encodeFloat32ToWAV(samples, int(ga.sampleRate)), nil
}

// ptrFromUintptr converts a C heap pointer returned by a Windows DLL syscall into unsafe.Pointer.
// The pointer lives on the native C heap (never moved by Go's GC) and is freed via SherpaOnnxDestroyOfflineTtsGeneratedAudio.
func ptrFromUintptr(u uintptr) unsafe.Pointer {
	return *(*unsafe.Pointer)(unsafe.Pointer(&u))
}

func (e *piperNativeEngine) ReleaseIfVoice(voiceID string) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.ttsHandle != 0 && e.loadedVoiceID == voiceID {
		_, _, _ = e.procDestroy.Call(e.ttsHandle)
		e.ttsHandle = 0
		e.loadedVoiceID = ""
	}
}

func (e *piperNativeEngine) Release() {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.ttsHandle != 0 && e.procDestroy != nil {
		_, _, _ = e.procDestroy.Call(e.ttsHandle)
		e.ttsHandle = 0
		e.loadedVoiceID = ""
	}
}

func encodeFloat32ToWAV(samples []float32, sampleRate int) []byte {
	dataSize := len(samples) * 2
	buf := bytes.NewBuffer(make([]byte, 0, 44+dataSize))

	// Standard 44-byte PCM16 mono WAV header
	buf.WriteString("RIFF")
	_ = binary.Write(buf, binary.LittleEndian, uint32(36+dataSize))
	buf.WriteString("WAVE")
	buf.WriteString("fmt ")
	_ = binary.Write(buf, binary.LittleEndian, uint32(16))           // PCM subchunk size
	_ = binary.Write(buf, binary.LittleEndian, uint16(1))            // PCM format
	_ = binary.Write(buf, binary.LittleEndian, uint16(1))            // mono
	_ = binary.Write(buf, binary.LittleEndian, uint32(sampleRate))   // sample rate
	_ = binary.Write(buf, binary.LittleEndian, uint32(sampleRate*2)) // byte rate
	_ = binary.Write(buf, binary.LittleEndian, uint16(2))            // block align
	_ = binary.Write(buf, binary.LittleEndian, uint16(16))           // bits per sample
	buf.WriteString("data")
	_ = binary.Write(buf, binary.LittleEndian, uint32(dataSize))

	for _, s := range samples {
		if s > 1.0 {
			s = 1.0
		} else if s < -1.0 {
			s = -1.0
		}
		v := int16(math.Round(float64(s) * 32767.0))
		_ = binary.Write(buf, binary.LittleEndian, v)
	}
	return buf.Bytes()
}
