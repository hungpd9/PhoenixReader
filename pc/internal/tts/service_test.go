package tts

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSecMSGECAndRateFormatting(t *testing.T) {
	const wantRef = "2CD23A2CA0B2595A-F3C846C370E05F9CC83ACC5F995C5F5D87A4D0F14CE8936A0F902E64099E38A2"
	if gotRef := generateSecMSGECv2(1700000000); gotRef != wantRef {
		t.Fatalf("Sec-MS-GEC v2 mismatch:\n got: %s\nwant: %s", gotRef, wantRef)
	}
	ts := time.Date(2026, 12, 31, 12, 42, 30, 0, time.UTC)
	gec := generateSecMSGECv2(float64(ts.Unix()))
	parts := strings.Split(gec, "-")
	if len(parts) != 2 || len(parts[0]) != 16 || len(parts[1]) != 64 {
		t.Fatalf("expected v2 GEC format <16-hex>-<64-hex>, got %q", gec)
	}
	ts2 := time.Date(2026, 12, 31, 12, 44, 59, 0, time.UTC)
	if gec != generateSecMSGECv2(float64(ts2.Unix())) {
		t.Fatalf("expected same GEC within 5-minute bucket")
	}

	if got := formatSSMLRate(1.0); got != "+0%" {
		t.Fatalf("expected +0%%, got %q", got)
	}
	if got := formatSSMLRate(1.25); got != "+25%" {
		t.Fatalf("expected +25%%, got %q", got)
	}
	if got := formatSSMLRate(0.8); got != "-20%" {
		t.Fatalf("expected -20%%, got %q", got)
	}

	svc := NewService()
	if len(svc.ListVoices()) < 5 {
		t.Fatalf("expected curated voices list")
	}
}

func TestLiveEdgeTTSVietnamese(t *testing.T) {
	if testing.Short() {
		t.Skip("skip live network test in -short mode")
	}
	svc := NewService()
	res, err := svc.Synthesize(context.Background(), "Xin chào PhoenixReader, đây là giọng đọc tiếng Việt.", "vi-VN-HoaiMyNeural", 1.0)
	if err != nil {
		t.Fatalf("live Edge TTS failed: %v", err)
	}
	if !strings.HasPrefix(res.AudioDataURI, "data:audio/mpeg;base64,") || len(res.AudioDataURI) < 1000 {
		t.Fatalf("unexpected audio response length: %d", len(res.AudioDataURI))
	}
	t.Logf("SUCCESS! Received %d bytes of base64 MP3 audio from Edge Neural TTS", len(res.AudioDataURI))
}

func TestVietnameseNormalizerForPiper(t *testing.T) {
	got := NormalizeVietnameseForTTS("Chương IV: Ngày 12/05/2026 lúc 14:30, nhiệt độ 37°C, tăng 50% (1.000.000đ) ***", true)
	for _, want := range []string{"chương bốn", "ngày mười hai tháng năm năm hai nghìn không trăm hai mươi sáu", "mười bốn giờ ba mươi phút", "ba mươi bảy độ xê", "năm mươi phần trăm", "một triệu đồng"} {
		if !strings.Contains(strings.ToLower(got), want) {
			t.Errorf("normalized text missing %q:\n got: %s", want, got)
		}
	}
}

func TestLivePiperOfflineSynthesis(t *testing.T) {
	if testing.Short() {
		t.Skip("skip live Piper download/synthesis test in -short mode")
	}
	// Use a dedicated temp cache dir (Windows keeps loaded DLLs locked until process exit, so avoid t.TempDir cleanup failure)
	appData := filepath.Join(os.TempDir(), "phoenixreader_piper_test")
	mgr := NewPiperManager(appData)
	defer mgr.Close()

	ctx := context.Background()
	t0 := time.Now()
	if err := mgr.DownloadVoice(ctx, "piper:vi_VN-tramvang-medium"); err != nil {
		t.Fatalf("DownloadVoice failed: %v", err)
	}
	t.Logf("Downloaded Piper runtime + espeak + Trầm Vang in %v", time.Since(t0))

	t1 := time.Now()
	wav1, err := mgr.SynthesizeWAV(ctx, "Chương IV: Ánh chiều tà dần buông, Linton nằm trên bãi cỏ trước nhà.", "piper:vi_VN-tramvang-medium", 1.15)
	if err != nil {
		t.Fatalf("SynthesizeWAV #1 failed: %v", err)
	}
	t.Logf("Piper synth #1 (incl. model load): %d bytes WAV in %v", len(wav1), time.Since(t1))

	t2 := time.Now()
	wav2, err := mgr.SynthesizeWAV(ctx, "Thuộc tính: Sức mạnh: 25, Nhanh nhẹn: 33, Thể chất: 33, Trí tuệ: 20.", "piper:vi_VN-tramvang-medium", 1.15)
	if err != nil {
		t.Fatalf("SynthesizeWAV #2 failed: %v", err)
	}
	if len(wav2) < 10000 || string(wav2[:4]) != "RIFF" {
		t.Fatalf("invalid WAV header/size: %d", len(wav2))
	}
	t.Logf("Piper synth #2 (warm RAM model): %d bytes WAV in %v", len(wav2), time.Since(t2))
}

func TestLiveMaiLinhAndVietTiny(t *testing.T) {
	if testing.Short() {
		t.Skip("skip live download/synthesis test in -short mode")
	}
	appData := filepath.Join(os.TempDir(), "phoenixreader_piper_test")
	mgr := NewPiperManager(appData)
	defer mgr.Close()

	ctx := context.Background()

	// 1. Test VietTiny-TTS (6.2 MB shared model, 24 voices)
	t0 := time.Now()
	if err := mgr.DownloadVoice(ctx, "piper:viettiny-ngoc_huyen"); err != nil {
		t.Fatalf("Download VietTiny failed: %v", err)
	}
	t.Logf("Downloaded VietTiny-TTS in %v", time.Since(t0))

	t1 := time.Now()
	wavVT1, err := mgr.SynthesizeWAV(ctx, "Xin chào PhoenixReader, đây là giọng Ngọc Huyền từ VietTiny.", "piper:viettiny-ngoc_huyen", 1.0)
	if err != nil {
		t.Errorf("VietTiny Ngọc Huyền synth FAILED: %v", err)
	} else {
		t.Logf("VietTiny Ngọc Huyền PASS: %d bytes WAV in %v", len(wavVT1), time.Since(t1))
	}

	t2 := time.Now()
	wavVT2, err := mgr.SynthesizeWAV(ctx, "Chương IV: Ánh chiều tà dần buông, Linton nằm trên bãi cỏ trước nhà.", "piper:viettiny-hai_dang", 1.15)
	if err != nil {
		t.Errorf("VietTiny Hải Đăng synth FAILED: %v", err)
	} else {
		t.Logf("VietTiny Hải Đăng (warm switch) PASS: %d bytes WAV in %v", len(wavVT2), time.Since(t2))
	}

	// 2. Test Mai Linh (raw Piper .onnx + .onnx.json with auto metadata patch)
	t3 := time.Now()
	if err := mgr.DownloadVoice(ctx, "piper:mailinh"); err != nil {
		t.Fatalf("Download Mai Linh failed: %v", err)
	}
	t.Logf("Downloaded Mai Linh in %v", time.Since(t3))

	t4 := time.Now()
	wavML, err := mgr.SynthesizeWAV(ctx, "Chương IV: Ánh chiều tà dần buông, Linton nằm trên bãi cỏ trước nhà.", "piper:mailinh", 1.05)
	if err != nil {
		t.Errorf("Mai Linh synth FAILED: %v", err)
	} else {
		t.Logf("Mai Linh PASS: %d bytes WAV in %v", len(wavML), time.Since(t4))
	}
}
