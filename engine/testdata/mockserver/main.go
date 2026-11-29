// Command mockserver is a configurable HTTP target for testing MaxOut load patterns.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"math"
	"math/rand/v2"
	"net/http"
	"os"
	"os/signal"
	"sync"
	"syscall"
	"time"
)

// Config controls the behavior of the mock target server.
type Config struct {
	Addr            string
	Latency         time.Duration
	Jitter          time.Duration
	ErrorRate       float64
	MaxRPS          float64
	OverloadStatus  int
	OverloadLatency time.Duration
}

// Validate checks that all mockserver configuration values are within valid bounds.
func (c Config) Validate() error {
	if c.Latency < 0 {
		return fmt.Errorf("latency must be >= 0, got %s", c.Latency)
	}
	if c.Jitter < 0 {
		return fmt.Errorf("jitter must be >= 0, got %s", c.Jitter)
	}
	if c.ErrorRate < 0 || c.ErrorRate > 1 {
		return fmt.Errorf("error-rate must be between 0 and 1, got %v", c.ErrorRate)
	}
	if c.MaxRPS < 0 {
		return fmt.Errorf("max-rps must be >= 0, got %v", c.MaxRPS)
	}
	if c.OverloadStatus < 400 || c.OverloadStatus > 599 {
		return fmt.Errorf("overload-status must be 4xx/5xx, got %d", c.OverloadStatus)
	}
	if c.OverloadLatency < 0 {
		return fmt.Errorf("overload-latency must be >= 0, got %s", c.OverloadLatency)
	}
	return nil
}

// tokenBucket enforces an approximate MaxRPS cap with a small burst window.
type tokenBucket struct {
	mu     sync.Mutex
	rate   float64
	burst  float64
	tokens float64
	last   time.Time
}

func newTokenBucket(rps float64, now time.Time) *tokenBucket {
	burst := math.Max(1.0, rps*0.1)
	return &tokenBucket{
		rate:   rps,
		burst:  burst,
		tokens: burst,
		last:   now,
	}
}

func (tb *tokenBucket) allow(now time.Time) bool {
	tb.mu.Lock()
	defer tb.mu.Unlock()

	elapsed := now.Sub(tb.last).Seconds()
	if elapsed > 0 {
		tb.tokens = math.Min(tb.burst, tb.tokens+elapsed*tb.rate)
		tb.last = now
	}
	if tb.tokens < 1.0 {
		return false
	}
	tb.tokens -= 1.0
	return true
}

// NewHandler returns an http.Handler simulating latency, random errors, and an RPS limit.
func NewHandler(cfg Config) (http.Handler, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}

	var limiter *tokenBucket
	if cfg.MaxRPS > 0 {
		limiter = newTokenBucket(cfg.MaxRPS, time.Now())
	}

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		_ = r.Body.Close()

		delay := computeDelay(cfg.Latency, cfg.Jitter)
		overloaded := limiter != nil && !limiter.allow(time.Now())
		if overloaded && cfg.OverloadLatency > 0 {
			delay += cfg.OverloadLatency
		}

		if delay > 0 {
			timer := time.NewTimer(delay)
			select {
			case <-timer.C:
			case <-r.Context().Done():
				timer.Stop()
				return
			}
		}

		w.Header().Set("Content-Type", "application/json")
		if overloaded {
			w.WriteHeader(cfg.OverloadStatus)
			_, _ = w.Write([]byte(`{"error":"overloaded"}`))
			return
		}
		if cfg.ErrorRate > 0 && rand.Float64() < cfg.ErrorRate {
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte(`{"error":"simulated_error"}`))
			return
		}

		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"status":"ok"}`))
	}), nil
}

func computeDelay(base, jitter time.Duration) time.Duration {
	if jitter <= 0 {
		return base
	}
	// Uniform random offset in [-jitter, +jitter].
	span := int64(jitter)*2 + 1
	offset := time.Duration(rand.Int64N(span)) - jitter
	if base+offset < 0 {
		return 0
	}
	return base + offset
}

func main() {
	cfg := Config{}
	flag.StringVar(&cfg.Addr, "addr", "127.0.0.1:8080", "listen address")
	flag.DurationVar(&cfg.Latency, "latency", 10*time.Millisecond, "base response latency")
	flag.DurationVar(&cfg.Jitter, "jitter", 0, "random +/- latency jitter")
	flag.Float64Var(&cfg.ErrorRate, "error-rate", 0, "fraction of requests failing with 500 (0.0-1.0)")
	flag.Float64Var(&cfg.MaxRPS, "max-rps", 0, "maximum sustainable requests per second (0 = unlimited)")
	flag.IntVar(&cfg.OverloadStatus, "overload-status", http.StatusServiceUnavailable, "HTTP status when max-rps is exceeded")
	flag.DurationVar(&cfg.OverloadLatency, "overload-latency", 0, "extra delay added when max-rps is exceeded")
	flag.Parse()

	logger := slog.New(slog.NewTextHandler(os.Stderr, nil))
	handler, err := NewHandler(cfg)
	if err != nil {
		logger.Error("invalid mockserver config", "error", err)
		os.Exit(1)
	}

	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	go func() {
		logger.Info("mockserver listening",
			"addr", cfg.Addr,
			"latency", cfg.Latency,
			"jitter", cfg.Jitter,
			"error_rate", cfg.ErrorRate,
			"max_rps", cfg.MaxRPS,
		)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("mockserver failed", "error", err)
			stop()
		}
	}()

	<-ctx.Done()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		logger.Error("mockserver shutdown failed", "error", err)
	}
}
