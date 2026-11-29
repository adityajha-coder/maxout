package main

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestConfigValidate(t *testing.T) {
	tests := []struct {
		name    string
		cfg     Config
		wantErr bool
	}{
		{name: "valid defaults", cfg: Config{Latency: 10 * time.Millisecond, OverloadStatus: 503}},
		{name: "negative latency", cfg: Config{Latency: -time.Millisecond, OverloadStatus: 503}, wantErr: true},
		{name: "negative jitter", cfg: Config{Jitter: -time.Millisecond, OverloadStatus: 503}, wantErr: true},
		{name: "error rate above 1", cfg: Config{ErrorRate: 1.5, OverloadStatus: 503}, wantErr: true},
		{name: "negative max rps", cfg: Config{MaxRPS: -1, OverloadStatus: 503}, wantErr: true},
		{name: "invalid overload status", cfg: Config{OverloadStatus: 200}, wantErr: true},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.cfg.Validate()
			if (err != nil) != tc.wantErr {
				t.Fatalf("Validate() error = %v, wantErr = %v", err, tc.wantErr)
			}
		})
	}
}

func TestHandlerLatencyAndSuccess(t *testing.T) {
	h, err := NewHandler(Config{
		Latency:        25 * time.Millisecond,
		OverloadStatus: http.StatusServiceUnavailable,
	})
	if err != nil {
		t.Fatalf("NewHandler() error = %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/items", nil)
	rec := httptest.NewRecorder()
	start := time.Now()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusOK)
	}
	if elapsed := time.Since(start); elapsed < 20*time.Millisecond {
		t.Fatalf("elapsed = %s, want >= 20ms", elapsed)
	}
}

func TestHandlerErrorRate(t *testing.T) {
	h, err := NewHandler(Config{
		ErrorRate:      1.0,
		OverloadStatus: http.StatusServiceUnavailable,
	})
	if err != nil {
		t.Fatalf("NewHandler() error = %v", err)
	}

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("status = %d, want %d", rec.Code, http.StatusInternalServerError)
	}
}

func TestHandlerMaxRPS(t *testing.T) {
	h, err := NewHandler(Config{
		MaxRPS:         5,
		OverloadStatus: http.StatusServiceUnavailable,
	})
	if err != nil {
		t.Fatalf("NewHandler() error = %v", err)
	}

	var okCount, overloadCount int
	for range 10 {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)

		switch rec.Code {
		case http.StatusOK:
			okCount++
		case http.StatusServiceUnavailable:
			overloadCount++
		default:
			t.Fatalf("unexpected status %d", rec.Code)
		}
	}

	if okCount == 0 || overloadCount == 0 {
		t.Fatalf("expected mix of 200 and 503 under burst, got ok=%d overload=%d", okCount, overloadCount)
	}
}
