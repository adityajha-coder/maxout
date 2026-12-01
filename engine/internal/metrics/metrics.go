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
	Total        int64
	Errors       int64
	Dropped      int64
	P95MS        float64
	ErrorRatePct float64
	DroppedPct   float64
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
	lastSnapAt    time.Time
	lastSnapTotal int64

	snapHist   *hdrhistogram.Histogram
	snapErrors int64

	winHist    *hdrhistogram.Histogram
	winTotal   int64
	winErrors  int64
	winDropped int64
}

// NewCollector creates a metrics Collector anchored at startedAt.
func NewCollector(startedAt time.Time) *Collector {
	return &Collector{
		hist:        hdrhistogram.New(minLatencyUS, maxLatencyUS, histSigFigs),
		snapHist:    hdrhistogram.New(minLatencyUS, maxLatencyUS, histSigFigs),
		winHist:     hdrhistogram.New(minLatencyUS, maxLatencyUS, histSigFigs),
		statusCodes: make(map[int]int64),
		startedAt:   startedAt,
		lastSnapAt:  startedAt,
	}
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
	_ = c.hist.RecordValue(latencyUS)
	_ = c.snapHist.RecordValue(latencyUS)
	_ = c.winHist.RecordValue(latencyUS)

	if res.Status > 0 {
		c.statusCodes[res.Status]++
	}
	if res.ErrKind != worker.ErrNone || res.Status >= 400 || res.Status == 0 {
		c.errors++
		c.snapErrors++
		c.winErrors++
	}

	switch res.ErrKind {
	case worker.ErrTimeout:
		c.errorKinds.Timeout++
	case worker.ErrConnection:
		c.errorKinds.Connection++
	case worker.ErrDNS:
		c.errorKinds.DNS++
	case worker.ErrOther:
		c.errorKinds.Other++
	}
}

// RecordDropped increments the dropped-request counter when workers are saturated.
func (c *Collector) RecordDropped() {
	c.mu.Lock()
	c.dropped++
	c.winDropped++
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
		Total:        c.winTotal,
		Errors:       c.winErrors,
		Dropped:      c.winDropped,
		P95MS:        p95MS,
		ErrorRatePct: errorRatePct(c.winErrors, c.winTotal),
		DroppedPct:   errorRatePct(c.winDropped, attempts),
	}

	c.winHist.Reset()
	c.winTotal = 0
	c.winErrors = 0
	c.winDropped = 0
	return stats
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

// Summary returns the finalized run summary using all recorded metrics.
func (c *Collector) Summary(runID string, status api.RunStatus, finishedAt time.Time, series []api.Snapshot) api.Summary {
	c.mu.Lock()
	defer c.mu.Unlock()

	elapsed := finishedAt.Sub(c.startedAt).Seconds()
	var avgRPS float64
	if elapsed > 0 {
		avgRPS = float64(c.total) / elapsed
	}
	if series == nil {
		series = []api.Snapshot{}
	}

	return api.Summary{
		RunID:       runID,
		Status:      status,
		StartedAt:   c.startedAt.UTC(),
		FinishedAt:  finishedAt.UTC(),
		Total:       c.total,
		Errors:      c.errors,
		Dropped:     c.dropped,
		AvgRPS:      round2(avgRPS),
		LatencyMS:   latencyStatsFromHist(c.hist),
		StatusCodes: maps.Clone(c.statusCodes),
		ErrorKinds:  c.errorKinds,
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
