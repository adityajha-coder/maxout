// Temporary dev CLI for running a load test against a target URL.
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
		patternType    = flag.String("pattern", "constant", "pattern type: constant, ramp, step, spike, breakpoint")
		rps            = flag.Float64("rps", 100, "constant RPS")
		startRPS       = flag.Float64("start-rps", 100, "start RPS for ramp/step/breakpoint")
		endRPS         = flag.Float64("end-rps", 500, "end RPS for ramp")
		stepRPS        = flag.Float64("step-rps", 100, "step increment RPS for step/breakpoint")
		stepDuration   = flag.Duration("step-duration", 2*time.Second, "step duration for step/breakpoint")
		maxRPS         = flag.Float64("max-rps", 2000, "max RPS cap for breakpoint")
		baseRPS        = flag.Float64("base-rps", 50, "baseline RPS for spike")
		spikeRPS       = flag.Float64("spike-rps", 500, "spike RPS for spike")
		spikeAt        = flag.Duration("spike-at", 2*time.Second, "spike start time")
		spikeDuration  = flag.Duration("spike-duration", 1*time.Second, "spike duration")
		duration       = flag.Duration("duration", 5*time.Second, "total test duration")
		maxConcurrency = flag.Int("concurrency", 500, "max concurrent in-flight requests")
		timeoutMS      = flag.Int("timeout-ms", 5000, "per-request timeout in ms")
		p95MS          = flag.Float64("p95-ms", 500, "max p95 latency threshold in ms")
		errorRatePct   = flag.Float64("error-rate-pct", 1.0, "max error rate threshold in %")
	)
	flag.Parse()

	logger := slog.New(slog.NewTextHandler(os.Stderr, nil))

	var rawParams any
	switch *patternType {
	case config.PatternConstant:
		rawParams = api.ConstantParams{RPS: *rps}
	case config.PatternRamp:
		rawParams = api.RampParams{StartRPS: *startRPS, EndRPS: *endRPS}
	case config.PatternStep:
		rawParams = api.StepParams{StartRPS: *startRPS, StepRPS: *stepRPS, StepDurationS: stepDuration.Seconds()}
	case config.PatternSpike:
		rawParams = api.SpikeParams{
			BaseRPS:        *baseRPS,
			SpikeRPS:       *spikeRPS,
			SpikeAtS:       spikeAt.Seconds(),
			SpikeDurationS: spikeDuration.Seconds(),
		}
	case config.PatternBreakpoint:
		rawParams = api.BreakpointParams{
			StartRPS:      *startRPS,
			StepRPS:       *stepRPS,
			StepDurationS: stepDuration.Seconds(),
			MaxRPS:        *maxRPS,
		}
	default:
		logger.Error("unsupported pattern", "pattern", *patternType)
		os.Exit(1)
	}

	params, err := json.Marshal(rawParams)
	if err != nil {
		logger.Error("marshal params failed", "error", err)
		os.Exit(1)
	}

	cfg := api.RunConfig{
		Name: "dev-" + *patternType,
		Target: api.TargetConfig{
			URL:       *targetURL,
			Method:    *method,
			TimeoutMS: *timeoutMS,
		},
		Pattern: api.PatternConfig{
			Type:   *patternType,
			Params: params,
		},
		DurationS:      duration.Seconds(),
		MaxConcurrency: *maxConcurrency,
		Thresholds: &api.ThresholdsConfig{
			P95MS:        *p95MS,
			ErrorRatePct: *errorRatePct,
		},
	}

	if err := config.Validate(&cfg); err != nil {
		logger.Error("invalid config", "error", err)
		os.Exit(1)
	}

	pat, err := pattern.FromConfig(cfg)
	if err != nil {
		logger.Error("invalid pattern", "error", err)
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	summary, err := runner.Run(ctx, cfg, pat, runner.Options{
		RunID: "dev-run",
		OnStep: func(ev api.StepEvent) {
			logger.Info("step", "step", ev.Step, "target_rps", ev.TargetRPS)
		},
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
