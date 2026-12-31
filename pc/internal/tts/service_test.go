package tts

import (
	"testing"
	"time"
)

func TestSecMSGECAndRateFormatting(t *testing.T) {
	ts := time.Date(2026, 12, 31, 12, 42, 30, 0, time.UTC)
	gec := generateSecMSGEC(ts)
	if len(gec) != 64 {
		t.Fatalf("expected 64-char uppercase hex SHA-256, got %q", gec)
	}
	// Two timestamps in the same 5-minute window must yield identical GEC
	ts2 := time.Date(2026, 12, 31, 12, 44, 59, 0, time.UTC)
	if gec != generateSecMSGEC(ts2) {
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
