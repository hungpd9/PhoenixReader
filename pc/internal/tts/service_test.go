package tts

import (
	"context"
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

func TestLiveStatsBlockOnly(t *testing.T) {
	if testing.Short() {
		t.Skip("skip live network test in -short mode")
	}
	svc := NewService()
	text := "Bản chuyển ngữ này được thực hiện trên Novara. Thuộc tính: Sức mạnh: 25 Nhanh nhẹn: 33 Thể chất: 33 Trí tuệ: 20 Tinh thần: 15 Mị lực: A May mắn: E"
	res, err := svc.Synthesize(context.Background(), text, "vi-VN-NamMinhNeural", 1.15)
	if err != nil {
		t.Fatalf("stats_block_7_26 alone FAILED: %v", err)
	}
	t.Logf("stats_block_7_26 alone PASS: %d bytes", len(res.AudioDataURI))
}
