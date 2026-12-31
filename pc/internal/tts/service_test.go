package tts

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestVietnameseNormalizerForOfflineTTS(t *testing.T) {
	got := NormalizeVietnameseForTTS("Chương IV: Ngày 12/05/2026 lúc 14:30, nhiệt độ 37°C, tăng 50% (1.000.000đ) ***", true)
	for _, want := range []string{
		"chương bốn",
		"ngày mười hai tháng năm năm hai nghìn không trăm hai mươi sáu",
		"mười bốn giờ ba mươi phút",
		"ba mươi bảy độ xê",
		"năm mươi phần trăm",
		"một triệu đồng",
	} {
		if !strings.Contains(strings.ToLower(got), want) {
			t.Errorf("normalized text missing %q:\n got: %s", want, got)
		}
	}

	svc := NewService()
	if len(svc.ListPiperVoices()) != 6 {
		t.Fatalf("expected 6 VietTiny offline voices, got %d", len(svc.ListPiperVoices()))
	}
	if len(svc.ListVoices()) < 1 {
		t.Fatalf("expected at least system fallback voice")
	}
}

func TestLiveVietTinyOfflineSynthesis(t *testing.T) {
	if testing.Short() {
		t.Skip("skip live download/synthesis test in -short mode")
	}
	appData := filepath.Join(os.TempDir(), "phoenixreader_piper_test")
	mgr := NewPiperManager(appData)
	defer mgr.Close()

	ctx := context.Background()
	if err := mgr.DownloadVoice(ctx, "piper:viettiny-ngoc_huyen"); err != nil {
		t.Fatalf("Download VietTiny failed: %v", err)
	}

	t1 := time.Now()
	wav1, err := mgr.SynthesizeWAV(ctx, "Xin chào PhoenixReader, đây là giọng Ngọc Huyền từ VietTiny.", "piper:viettiny-ngoc_huyen", 1.0)
	if err != nil {
		t.Fatalf("VietTiny Ngọc Huyền synth FAILED: %v", err)
	}
	if len(wav1) < 20000 || string(wav1[:4]) != "RIFF" {
		t.Fatalf("invalid WAV output: %d bytes", len(wav1))
	}
	t.Logf("VietTiny Ngọc Huyền PASS: %d bytes WAV in %v", len(wav1), time.Since(t1))

	t2 := time.Now()
	wav2, err := mgr.SynthesizeWAV(ctx, "Chương IV: Ánh chiều tà dần buông, Linton nằm trên bãi cỏ trước nhà.", "piper:viettiny-hai_dang", 1.15)
	if err != nil {
		t.Fatalf("VietTiny Hải Đăng synth FAILED: %v", err)
	}
	t.Logf("VietTiny Hải Đăng PASS: %d bytes WAV in %v", len(wav2), time.Since(t2))
}
