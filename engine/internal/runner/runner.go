// Package runner orchestrates open-loop load generation, worker pools, and metrics snapshots.
package runner

import (
	"context"
	"fmt"
	"net"
	"sync"
	"sync/atomic"
	"time"

	"github.com/maxout/engine/internal/breakpoint"
	"github.com/maxout/engine/internal/metrics"
	"github.com/maxout/engine/internal/pattern"
	"github.com/maxout/engine/internal/worker"
	"github.com/maxout/engine/pkg/api"
)

const (
	defaultSnapshotInterval = 500 * time.Millisecond
	maxSchedulerSleep       = 20 * time.Millisecond
	maxCatchUpLag           = 100 * time.Millisecond
)

// Options configures optional hooks and test overrides for a run.
type Options struct {
	RunID            string
	SnapshotInterval time.Duration
	OnSnapshot       func(api.Snapshot)
	OnStep           func(api.StepEvent)
	DialContext      func(ctx context.Context, network, addr string) (net.Conn, error)
}

// Run executes a load-test run using an open-loop scheduler until pat finishes,
// breakpoint thresholds breach, or ctx is cancelled.
func Run(ctx context.Context, cfg api.RunConfig, pat pattern.Pattern, opts Options) (api.Summary, error) {
	if pat == nil {
		return api.Summary{}, fmt.Errorf("pattern must not be nil")
	}
	if cfg.MaxConcurrency < 1 {
		return api.Summary{}, fmt.Errorf("max_concurrency must be >= 1")
	}

	snapInterval := opts.SnapshotInterval
	if snapInterval <= 0 {
		snapInterval = defaultSnapshotInterval
	}

	client := worker.NewClient(cfg.Target, cfg.MaxConcurrency)
	if opts.DialContext != nil {
		client.SetDialContext(opts.DialContext)
	}
	defer client.Close()

	runCtx, runCancel := context.WithCancel(ctx)
	defer runCancel()

	startedAt := time.Now()
	collector := metrics.NewCollector(startedAt)

	tokens := make(chan time.Time, cfg.MaxConcurrency)
	var activeWorkers atomic.Int64
	var idleWorkers atomic.Int64
	var inFlight atomic.Int64
	var wg sync.WaitGroup

	// Snapshot loop runs independently of the scheduler and stops cleanly on run completion.
	auxCtx, stopAux := context.WithCancel(context.Background())
	var auxWG sync.WaitGroup
	var seriesMu sync.Mutex
	series := make([]api.Snapshot, 0)
	var lastSnapTotal int64

	auxWG.Add(1)
	go func() {
		defer auxWG.Done()
		ticker := time.NewTicker(snapInterval)
		defer ticker.Stop()

		for {
			select {
			case <-auxCtx.Done():
				return
			case now := <-ticker.C:
				rate := pat.RateAt(now.Sub(startedAt))
				snap := collector.Snapshot(now, rate, int(activeWorkers.Load()))
				seriesMu.Lock()
				series = append(series, snap)
				lastSnapTotal = snap.Total
				seriesMu.Unlock()
				if opts.OnSnapshot != nil {
					opts.OnSnapshot(snap)
				}
			}
		}
	}()

	bpPat, isBP := pat.(*pattern.Breakpoint)
	var ev *breakpoint.Evaluator
	var bpTriggered atomic.Bool
	if isBP {
		thresholds := breakpoint.DefaultThresholds()
		if cfg.Thresholds != nil {
			thresholds = *cfg.Thresholds
		}
		ev = breakpoint.NewEvaluator(breakpoint.Config{Thresholds: thresholds})
		evalInterval := breakpoint.EvalInterval(bpPat.StepDuration())

		auxWG.Add(1)
		go func() {
			defer auxWG.Done()
			prevStep, prevRPS, ok := bpPat.StepAt(0)
			if ok {
				ev.BeginStep(prevStep, prevRPS)
			}

			ticker := time.NewTicker(evalInterval)
			defer ticker.Stop()

			for {
				select {
				case <-auxCtx.Done():
					return
				case now := <-ticker.C:
					win := collector.DrainWindow()
					if prevStep > 0 && ev.Evaluate(prevStep, prevRPS, win) {
						bpTriggered.Store(true)
						runCancel()
						return
					}
					if step, rps, ok := bpPat.StepAt(now.Sub(startedAt)); ok && step != prevStep {
						ev.BeginStep(step, rps)
						prevStep = step
						prevRPS = rps
					}
				}
			}
		}()
	}

	stoppedByCancel := runOpenLoop(runCtx, startedAt, pat, cfg.MaxConcurrency, client, collector, tokens, &activeWorkers, &idleWorkers, &inFlight, &wg, opts.OnStep)

	close(tokens)
	wg.Wait()

	stopAux()
	auxWG.Wait()

	finishedAt := time.Now()
	status := api.StatusCompleted
	if stoppedByCancel && !bpTriggered.Load() {
		status = api.StatusStopped
	}

	seriesMu.Lock()
	finalSeries := append([]api.Snapshot(nil), series...)
	flushedTotal := lastSnapTotal
	seriesMu.Unlock()

	if collector.Total() > flushedTotal || len(finalSeries) == 0 {
		rate := pat.RateAt(finishedAt.Sub(startedAt))
		if rate <= 0 && pat.Duration() > 0 {
			rate = pat.RateAt(max(time.Duration(0), pat.Duration()-time.Millisecond))
		}
		tailSnap := collector.Snapshot(finishedAt, rate, 0)
		finalSeries = append(finalSeries, tailSnap)
		if opts.OnSnapshot != nil {
			opts.OnSnapshot(tailSnap)
		}
	}

	summary := collector.Summary(opts.RunID, status, finishedAt, finalSeries)
	if isBP {
		completedWithoutBreach := status == api.StatusCompleted && !bpTriggered.Load()
		maxRPS, breach := ev.Result(completedWithoutBreach)
		passed := breach == nil && status == api.StatusCompleted
		summary.ThresholdsPassed = &passed
		summary.MaxSustainableRPS = &maxRPS
		summary.Breach = breach
	} else if cfg.Thresholds != nil {
		breach := evaluateFinalThresholds(summary, *cfg.Thresholds)
		passed := breach == nil
		summary.ThresholdsPassed = &passed
		summary.Breach = breach
	}

	return summary, nil
}

func evaluateFinalThresholds(summary api.Summary, thresholds api.ThresholdsConfig) *api.Breach {
	errRatePct := 0.0
	if summary.Total > 0 {
		errRatePct = float64(summary.Errors) * 100.0 / float64(summary.Total)
	}
	if thresholds.ErrorRatePct > 0 && errRatePct > thresholds.ErrorRatePct {
		return &api.Breach{
			Reason: "error_rate_pct",
			AtRPS:  summary.AvgRPS,
			Value:  errRatePct,
		}
	}
	if thresholds.P95MS > 0 && summary.LatencyMS.P95 > thresholds.P95MS {
		return &api.Breach{
			Reason: "p95_ms",
			AtRPS:  summary.AvgRPS,
			Value:  summary.LatencyMS.P95,
		}
	}
	return nil
}

func runOpenLoop(
	ctx context.Context,
	startedAt time.Time,
	pat pattern.Pattern,
	maxConcurrency int,
	client *worker.Client,
	collector *metrics.Collector,
	tokens chan time.Time,
	activeWorkers *atomic.Int64,
	idleWorkers *atomic.Int64,
	inFlight *atomic.Int64,
	wg *sync.WaitGroup,
	onStep func(api.StepEvent),
) bool {
	planned := pat.Duration()
	stepProvider, hasSteps := pat.(pattern.StepProvider)
	lastStep := 0
	nextSend := startedAt
	lastRate := 0.0
	spawned := 0

	timer := time.NewTimer(0)
	if !timer.Stop() {
		select {
		case <-timer.C:
		default:
		}
	}
	defer timer.Stop()

	for {
		if ctx.Err() != nil {
			return true
		}

		now := time.Now()
		// If OS sleep/GC stalls far past nextSend, cap backlog catch-up to avoid artificial bursts.
		if now.Sub(nextSend) > maxCatchUpLag {
			nextSend = now.Add(-maxCatchUpLag)
		}
		// If a variable pattern (e.g. spike) jumped up while sleeping, pull nextSend forward.
		if currentRate := pat.RateAt(now.Sub(startedAt)); currentRate > lastRate && nextSend.After(now) {
			nextSend = now
		}

		for !nextSend.After(now) {
			elapsed := nextSend.Sub(startedAt)
			if planned > 0 && elapsed >= planned {
				return false
			}

			rate := pat.RateAt(elapsed)
			if rate <= 0 {
				return false
			}
			lastRate = rate

			if hasSteps {
				if step, stepRPS, ok := stepProvider.StepAt(elapsed); ok && step != lastStep {
					lastStep = step
					if onStep != nil {
						onStep(api.StepEvent{Step: step, TargetRPS: stepRPS})
					}
				}
			}

			if inFlight.Add(1) > int64(maxConcurrency) {
				inFlight.Add(-1)
				collector.RecordDropped()
			} else if idleWorkers.Load() > 0 || spawned >= maxConcurrency {
				select {
				case tokens <- nextSend:
				case <-ctx.Done():
					inFlight.Add(-1)
					return true
				}
			} else {
				spawned++
				wg.Add(1)
				go workerLoop(ctx, client, collector, tokens, activeWorkers, idleWorkers, inFlight, wg, nextSend)
			}

			step := time.Duration(float64(time.Second) / rate)
			if step < time.Microsecond {
				step = time.Microsecond
			}
			nextSend = nextSend.Add(step)
		}

		wait := nextSend.Sub(now)
		if planned > 0 {
			remaining := startedAt.Add(planned).Sub(now)
			if remaining <= 0 {
				return false
			}
			if wait > remaining {
				wait = remaining
			}
		}
		if wait > maxSchedulerSleep {
			wait = maxSchedulerSleep
		}

		timer.Reset(wait)
		select {
		case <-ctx.Done():
			return true
		case <-timer.C:
		}
	}
}

func workerLoop(
	ctx context.Context,
	client *worker.Client,
	collector *metrics.Collector,
	tokens <-chan time.Time,
	activeWorkers *atomic.Int64,
	idleWorkers *atomic.Int64,
	inFlight *atomic.Int64,
	wg *sync.WaitGroup,
	first time.Time,
) {
	defer wg.Done()

	execOne := func(intended time.Time) {
		activeWorkers.Add(1)
		res := client.Execute(ctx, intended)
		activeWorkers.Add(-1)
		collector.Record(res)
		inFlight.Add(-1)
	}

	execOne(first)
	for {
		idleWorkers.Add(1)
		intended, ok := <-tokens
		idleWorkers.Add(-1)
		if !ok || ctx.Err() != nil {
			if ok {
				inFlight.Add(-1)
			}
			return
		}
		execOne(intended)
	}
}
