// Package metrics aggregates request outcomes into an HDR histogram and snapshots.
package metrics

import (
	"maps"
	"math"
	"sync"
	"time"

	"github.com/HdrHistogram/hdrhistogram-go"

	"github.com/maxout/engine/internal/worker"
	"github.com/maxout/engine/pkg/api"
)

const (
	minLatencyUS int64 = 1           // 1 µs
	maxLatencyUS int64 = 600_000_000 // 10 minutes
	histSigFigs  int   = 3
)

// WindowStats holds aggregated metrics for a single evaluation window.
type WindowStats struct {
	Total            int64
	Errors           int64
	Dropped          int64
	ConnectionErrors int64
	P95MS            float64
	ErrorRatePct     float64
	DroppedPct       float64
}

// Collector safely aggregates worker Results across concurrent goroutines.
type Collector struct {
	mu            sync.Mutex
	hist          *hdrhistogram.Histogram
	total         int64
	errors        int64
	dropped       int64
	statusCodes   map[int]int64
	errorKinds    api.ErrorKinds
	startedAt     time.Time
	warmupUntil   time.Time
	lastSnapAt    time.Time
	lastSnapTotal int64
	peakActualRPS float64

	sumHist        *hdrhistogram.Histogram
	sumTotal       int64
	sumErrors      int64
	sumDropped     int64
	sumStatusCodes map[int]int64
	sumErrorKinds  api.ErrorKinds

	snapHist   *hdrhistogram.Histogram
	snapErrors int64

	winHist       *hdrhistogram.Histogram
	winTotal      int64
	winErrors     int64
	winDropped    int64
	winConnErrors int64

	stepHist    *hdrhistogram.Histogram
	stepTotal   int64
	stepErrors  int64
	stepDropped int64
	stepStart   time.Time
}

// NewCollector creates a metrics Collector anchored at startedAt.
func NewCollector(startedAt time.Time) *Collector {
	return &Collector{
		hist:           hdrhistogram.New(minLatencyUS, maxLatencyUS, histSigFigs),
		sumHist:        hdrhistogram.New(minLatencyUS, maxLatencyUS, histSigFigs),
		snapHist:       hdrhistogram.New(minLatencyUS, maxLatencyUS, histSigFigs),
		winHist:        hdrhistogram.New(minLatencyUS, maxLatencyUS, histSigFigs),
		stepHist:       hdrhistogram.New(minLatencyUS, maxLatencyUS, histSigFigs),
		statusCodes:    make(map[int]int64),
		sumStatusCodes: make(map[int]int64),
		startedAt:      startedAt,
		lastSnapAt:     startedAt,
		stepStart:      startedAt,
	}
}

// SetWarmupUntil excludes requests completing before cutoff from Summary aggregates while preserving live telemetry.
func (c *Collector) SetWarmupUntil(cutoff time.Time) {
	c.mu.Lock()
	c.warmupUntil = cutoff
	c.mu.Unlock()
}

// Record records a single completed request Result, measuring latency from request start
// (falling back to Intended when Start is unset).
func (c *Collector) Record(res worker.Result) {
	start := res.Start
	if start.IsZero() {
		start = res.Intended
	}
	latencyUS := res.End.Sub(start).Microseconds()
	if latencyUS < minLatencyUS {
		latencyUS = minLatencyUS
	} else if latencyUS > maxLatencyUS {
		latencyUS = maxLatencyUS
	}

	c.mu.Lock()
	defer c.mu.Unlock()

	c.total++
	c.winTotal++
	c.stepTotal++
	_ = c.hist.RecordValue(latencyUS)
	_ = c.snapHist.RecordValue(latencyUS)
	_ = c.winHist.RecordValue(latencyUS)
	_ = c.stepHist.RecordValue(latencyUS)

	if res.Status > 0 {
		c.statusCodes[res.Status]++
	}
	isErr := res.ErrKind != worker.ErrNone || res.Status >= 400 || res.Status == 0
	if isErr {
		c.errors++
		c.snapErrors++
		c.winErrors++
		c.stepErrors++
	}

	switch res.ErrKind {
	case worker.ErrTimeout:
		c.errorKinds.Timeout++
	case worker.ErrConnection:
		c.errorKinds.Connection++
		c.winConnErrors++
	case worker.ErrDNS:
		c.errorKinds.DNS++
	case worker.ErrOther:
		c.errorKinds.Other++
	}

	if c.warmupUntil.IsZero() || !res.End.Before(c.warmupUntil) {
		c.sumTotal++
		_ = c.sumHist.RecordValue(latencyUS)
		if res.Status > 0 {
			c.sumStatusCodes[res.Status]++
		}
		if isErr {
			c.sumErrors++
		}
		switch res.ErrKind {
		case worker.ErrTimeout:
			c.sumErrorKinds.Timeout++
		case worker.ErrConnection:
			c.sumErrorKinds.Connection++
		case worker.ErrDNS:
			c.sumErrorKinds.DNS++
		case worker.ErrOther:
			c.sumErrorKinds.Other++
		}
	}
}

// RecordDropped increments the dropped-request counter when workers are saturated.
func (c *Collector) RecordDropped() {
	now := time.Now()
	c.mu.Lock()
	c.dropped++
	c.winDropped++
	c.stepDropped++
	if c.warmupUntil.IsZero() || !now.Before(c.warmupUntil) {
		c.sumDropped++
	}
	c.mu.Unlock()
}

// DrainWindow returns the metrics accumulated in the current evaluation window and resets it.
func (c *Collector) DrainWindow() WindowStats {
	c.mu.Lock()
	defer c.mu.Unlock()

	var p95MS float64
	if c.winHist.TotalCount() > 0 {
		p95MS = usToMS(float64(c.winHist.ValueAtQuantile(95)))
	}
	attempts := c.winTotal + c.winDropped
	stats := WindowStats{
		Total:            c.winTotal,
		Errors:           c.winErrors,
		Dropped:          c.winDropped,
		ConnectionErrors: c.winConnErrors,
		P95MS:            p95MS,
		ErrorRatePct:     errorRatePct(c.winErrors, c.winTotal),
		DroppedPct:       errorRatePct(c.winDropped, attempts),
	}

	c.winHist.Reset()
	c.winTotal = 0
	c.winErrors = 0
	c.winDropped = 0
	c.winConnErrors = 0
	return stats
}

// DrainStep records aggregated performance for a completed load step and resets the step accumulators.
func (c *Collector) DrainStep(now time.Time, step int, targetRPS float64, status string) api.StepResult {
	c.mu.Lock()
	defer c.mu.Unlock()

	elapsed := now.Sub(c.stepStart).Seconds()
	actualRPS := 0.0
	if elapsed > 0 {
		actualRPS = float64(c.stepTotal) / elapsed
	}
	p95MS := 0.0
	if c.stepHist.TotalCount() > 0 {
		p95MS = usToMS(float64(c.stepHist.ValueAtQuantile(95)))
	}

	res := api.StepResult{
		Step:         step,
		TargetRPS:    targetRPS,
		ActualRPS:    round2(actualRPS),
		Total:        c.stepTotal,
		Errors:       c.stepErrors,
		Dropped:      c.stepDropped,
		P95MS:        p95MS,
		ErrorRatePct: errorRatePct(c.stepErrors, c.stepTotal),
		Status:       status,
	}

	c.stepHist.Reset()
	c.stepTotal = 0
	c.stepErrors = 0
	c.stepDropped = 0
	c.stepStart = now
	return res
}

// Total returns the total number of completed requests recorded so far.
func (c *Collector) Total() int64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.total
}

// Snapshot returns an interval-accurate latency/RPS snapshot alongside cumulative totals.
func (c *Collector) Snapshot(now time.Time, targetRPS float64, activeWorkers int) api.Snapshot {
	c.mu.Lock()
	defer c.mu.Unlock()

	elapsedWindow := now.Sub(c.lastSnapAt).Seconds()
	intervalTotal := c.total - c.lastSnapTotal
	intervalErrors := c.snapErrors
	var actualRPS float64
	if elapsedWindow > 0 {
		actualRPS = float64(intervalTotal) / elapsedWindow
	}
	if actualRPS > c.peakActualRPS {
		c.peakActualRPS = actualRPS
	}
	latency := latencyStatsFromHist(c.snapHist)

	c.lastSnapAt = now
	c.lastSnapTotal = c.total
	c.snapErrors = 0
	c.snapHist.Reset()

	return api.Snapshot{
		TMS:           max(int64(0), now.Sub(c.startedAt).Milliseconds()),
		TargetRPS:     targetRPS,
		ActualRPS:     round2(actualRPS),
		ActiveWorkers: activeWorkers,
		Dropped:       c.dropped,
		Total:         c.total,
		Errors:        c.errors,
		ErrorRatePct:  errorRatePct(intervalErrors, intervalTotal),
		LatencyMS:     latency,
		StatusCodes:   maps.Clone(c.statusCodes),
		ErrorKinds:    c.errorKinds,
	}
}

// Summary returns the finalized run summary using post-warmup metrics (or all metrics if warmup_s == 0).
func (c *Collector) Summary(runID string, status api.RunStatus, finishedAt time.Time, series []api.Snapshot) api.Summary {
	c.mu.Lock()
	defer c.mu.Unlock()

	measureStart := c.startedAt
	if !c.warmupUntil.IsZero() && c.warmupUntil.Before(finishedAt) {
		measureStart = c.warmupUntil
	}
	elapsed := finishedAt.Sub(measureStart).Seconds()
	var avgRPS float64
	if elapsed > 0 {
		avgRPS = float64(c.sumTotal) / elapsed
	}
	if series == nil {
		series = []api.Snapshot{}
	}

	peakRPS := max(avgRPS, c.peakActualRPS)

	return api.Summary{
		RunID:       runID,
		Status:      status,
		StartedAt:   c.startedAt.UTC(),
		FinishedAt:  finishedAt.UTC(),
		Total:       c.sumTotal,
		Errors:      c.sumErrors,
		Dropped:     c.sumDropped,
		AvgRPS:      round2(avgRPS),
		PeakRPS:     round2(peakRPS),
		LatencyMS:   latencyStatsFromHist(c.sumHist),
		StatusCodes: maps.Clone(c.sumStatusCodes),
		ErrorKinds:  c.sumErrorKinds,
		Series:      series,
	}
}

func latencyStatsFromHist(h *hdrhistogram.Histogram) api.LatencyStats {
	if h.TotalCount() == 0 {
		return api.LatencyStats{}
	}
	return api.LatencyStats{
		Min:  usToMS(float64(h.Min())),
		Mean: usToMS(h.Mean()),
		P50:  usToMS(float64(h.ValueAtQuantile(50))),
		P90:  usToMS(float64(h.ValueAtQuantile(90))),
		P95:  usToMS(float64(h.ValueAtQuantile(95))),
		P99:  usToMS(float64(h.ValueAtQuantile(99))),
		Max:  usToMS(float64(h.Max())),
	}
}

func usToMS(us float64) float64 {
	return round2(us / 1000.0)
}

func errorRatePct(errors, total int64) float64 {
	if total == 0 {
		return 0
	}
	return round2(float64(errors) * 100.0 / float64(total))
}

func round2(v float64) float64 {
	return math.Round(v*100) / 100
}
