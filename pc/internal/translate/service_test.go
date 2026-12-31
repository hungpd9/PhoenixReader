package translate

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestTranslateGoogleMicrosoftAndFallback(t *testing.T) {
	googleOK := true
	googleSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !googleOK {
			w.WriteHeader(http.StatusTooManyRequests)
			return
		}
		_, _ = w.Write([]byte(`[[["Xin chào thế giới","Hello world",null,null,10]],null,"en"]`))
	}))
	defer googleSrv.Close()

	msAuthSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("mock-jwt-token"))
	}))
	defer msAuthSrv.Close()

	msTrSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer mock-jwt-token" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		_, _ = w.Write([]byte(`[{"detectedLanguage":{"language":"en","score":1.0},"translations":[{"text":"Chào thế giới (MS)","to":"vi"}]}]`))
	}))
	defer msTrSrv.Close()

	svc := NewService()
	svc.googleBaseURL = googleSrv.URL
	svc.msAuthURL = msAuthSrv.URL
	svc.msTranslateBase = msTrSrv.URL

	// 1. Google Translate success
	res, err := svc.Translate(context.Background(), "Hello world", "google", "vi")
	if err != nil {
		t.Fatalf("Google translate failed: %v", err)
	}
	if res.TranslatedText != "Xin chào thế giới" || res.ProviderUsed != "google" || res.Fallback {
		t.Fatalf("unexpected google result: %+v", res)
	}

	// 2. Microsoft Translate success
	resMS, err := svc.Translate(context.Background(), "Hello world", "microsoft", "vi")
	if err != nil {
		t.Fatalf("Microsoft translate failed: %v", err)
	}
	if resMS.TranslatedText != "Chào thế giới (MS)" || resMS.ProviderUsed != "microsoft" || resMS.Fallback {
		t.Fatalf("unexpected microsoft result: %+v", resMS)
	}

	// 3. Automatic fallback Google -> Microsoft when Google rate-limits
	googleOK = false
	resFB, err := svc.Translate(context.Background(), "Fallback test", "google", "vi")
	if err != nil {
		t.Fatalf("Fallback translate failed: %v", err)
	}
	if resFB.ProviderUsed != "microsoft" || !resFB.Fallback {
		t.Fatalf("expected fallback to microsoft, got %+v", resFB)
	}
}
