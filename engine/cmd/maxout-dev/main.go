// Temporary dev CLI for running a constant-load test against a target URL.
package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/maxout/engine/internal/config"
	"github.com/maxout/engine/internal/pattern"
	"github.com/maxout/engine/internal/runner"
	"github.com/maxout/engine/pkg/api"
)

func main() {
	var (
		targetURL      = flag.String("url", "http://127.0.0.1:8080/api/items", "target HTTP/HTTPS URL")
		method         = flag.String("method", "GET", "HTTP method")
		rps            = flag.Float64("rps", 100, "constant requests per second")
		duration       = flag.Duration("duration", 5*time.Second, "total test duration")
		maxConcurrency = flag.Int("concurrency", 500, "max concurrent in-flight requests")
		timeoutMS      = flag.Int("timeout-ms", 5000, "per-request timeout in ms")
	)
	flag.Parse()

	logger := slog.New(slog.NewTextHandler(os.Stderr, nil))

	params, err := json.Marshal(api.ConstantParams{RPS: *rps})
	if err != nil {
		logger.Error("marshal params failed", "error", err)
		os.Exit(1)
	}

	cfg := api.RunConfig{
		Name: "dev-constant",
		Target: api.TargetConfig{
			URL:       *targetURL,
			Method:    *method,
			TimeoutMS: *timeoutMS,
		},
		Pattern: api.PatternConfig{
			Type:   config.PatternConstant,
			Params: params,
		},
		DurationS:      duration.Seconds(),
		MaxConcurrency: *maxConcurrency,
	}

	if err := config.Validate(&cfg); err != nil {
		logger.Error("invalid config", "error", err)
		os.Exit(1)
	}

	pat, err := pattern.NewConstant(*rps, *duration)
	if err != nil {
		logger.Error("invalid pattern", "error", err)
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	summary, err := runner.Run(ctx, cfg, pat, runner.Options{
		RunID: "dev-run",
		OnSnapshot: func(s api.Snapshot) {
			logger.Info("snapshot",
				"t_ms", s.TMS,
				"target_rps", s.TargetRPS,
				"actual_rps", s.ActualRPS,
				"p95_ms", s.LatencyMS.P95,
				"errors", s.Errors,
				"dropped", s.Dropped,
			)
		},
	})
	if err != nil {
		logger.Error("run failed", "error", err)
		os.Exit(1)
	}

	out, err := json.MarshalIndent(summary, "", "  ")
	if err != nil {
		logger.Error("marshal summary failed", "error", err)
		os.Exit(1)
	}
	fmt.Println(string(out))
}

