package metrics

import (
	"testing"
	"time"

	"github.com/maxout/engine/internal/worker"
	"github.com/maxout/engine/pkg/api"
)

func TestCollectorPercentilesAndCounters(t *testing.T) {
	base := time.Now()
	c := NewCollector(base)

	// Record latencies from 1ms to 100ms evenly.
	for i := 1; i <= 100; i++ {
		status := 200
		errKind := worker.ErrNone
		if i > 95 {
			status = 500
		}
		c.Record(worker.Result{
			Intended: base,
			Start:    base,
			End:      base.Add(time.Duration(i) * time.Millisecond),
			Status:   status,
			ErrKind:  errKind,
		})
	}
	c.RecordDropped()

	snap := c.Snapshot(base.Add(time.Second), 100, 3)
	if snap.Total != 100 {
		t.Fatalf("Total = %d, want 100", snap.Total)
	}
	if snap.Errors != 5 {
		t.Fatalf("Errors = %d, want 5", snap.Errors)
	}
	if snap.Dropped != 1 {
		t.Fatalf("Dropped = %d, want 1", snap.Dropped)
	}
	if snap.StatusCodes[200] != 95 || snap.StatusCodes[500] != 5 {
		t.Fatalf("unexpected StatusCodes: %+v", snap.StatusCodes)
	}
	if snap.LatencyMS.Min < 0.9 || snap.LatencyMS.Min > 1.1 {
		t.Fatalf("Min = %v, want ~1ms", snap.LatencyMS.Min)
	}
	if snap.LatencyMS.P50 < 48 || snap.LatencyMS.P50 > 52 {
		t.Fatalf("P50 = %v, want ~50ms", snap.LatencyMS.P50)
	}
	if snap.LatencyMS.P95 < 93 || snap.LatencyMS.P95 > 97 {
		t.Fatalf("P95 = %v, want ~95ms", snap.LatencyMS.P95)
	}
	if snap.LatencyMS.Max < 99 || snap.LatencyMS.Max > 101 {
		t.Fatalf("Max = %v, want ~100ms", snap.LatencyMS.Max)
	}

	sum := c.Summary("run-1", api.StatusCompleted, base.Add(time.Second), []api.Snapshot{snap})
	if sum.AvgRPS != 100 {
		t.Fatalf("AvgRPS = %v, want 100", sum.AvgRPS)
	}
	if len(sum.Series) != 1 {
		t.Fatalf("len(Series) = %d, want 1", len(sum.Series))
	}
}

func TestCollectorErrorKinds(t *testing.T) {
	base := time.Now()
	c := NewCollector(base)

	c.Record(worker.Result{Intended: base, End: base.Add(time.Millisecond), ErrKind: worker.ErrTimeout})
	c.Record(worker.Result{Intended: base, End: base.Add(time.Millisecond), ErrKind: worker.ErrConnection})
	c.Record(worker.Result{Intended: base, End: base.Add(time.Millisecond), ErrKind: worker.ErrDNS})
	c.Record(worker.Result{Intended: base, End: base.Add(time.Millisecond), ErrKind: worker.ErrOther})

	snap := c.Snapshot(base.Add(time.Second), 10, 0)
	if snap.Errors != 4 {
		t.Fatalf("Errors = %d, want 4", snap.Errors)
	}
	if snap.ErrorKinds != (api.ErrorKinds{Timeout: 1, Connection: 1, DNS: 1, Other: 1}) {
		t.Fatalf("ErrorKinds = %+v, want all 1", snap.ErrorKinds)
	}
}

func TestCollectorDrainWindow(t *testing.T) {
	base := time.Now()
	c := NewCollector(base)

	// Window 1: 10 fast 200 OK responses.
	for range 10 {
		c.Record(worker.Result{Intended: base, End: base.Add(2 * time.Millisecond), Status: 200})
	}
	w1 := c.DrainWindow()
	if w1.Total != 10 || w1.Errors != 0 || w1.ErrorRatePct != 0 || w1.P95MS > 3 {
		t.Fatalf("unexpected w1: %+v", w1)
	}

	// Window 2: 2 slow 500 responses + 1 dropped.
	c.Record(worker.Result{Intended: base, End: base.Add(200 * time.Millisecond), Status: 500})
	c.Record(worker.Result{Intended: base, End: base.Add(300 * time.Millisecond), Status: 500})
	c.RecordDropped()

	w2 := c.DrainWindow()
	if w2.Total != 2 || w2.Errors != 2 || w2.Dropped != 1 {
		t.Fatalf("unexpected w2 counts: %+v", w2)
	}
	if w2.ErrorRatePct != 100 {
		t.Fatalf("w2.ErrorRatePct = %v, want 100", w2.ErrorRatePct)
	}
	if w2.P95MS < 250 {
		t.Fatalf("w2.P95MS = %v, want >= 250ms", w2.P95MS)
	}

	// Empty window after drain.
	w3 := c.DrainWindow()
	if w3.Total != 0 || w3.Errors != 0 || w3.Dropped != 0 {
		t.Fatalf("expected empty w3 after drain, got %+v", w3)
	}
}

func TestCollectorSnapshotUsesIntervalMetrics(t *testing.T) {
	base := time.Now()
	c := NewCollector(base)

	for range 100 {
		start := base
		c.Record(worker.Result{
			Intended: base.Add(-20 * time.Millisecond),
			Start:    start,
			End:      start.Add(2 * time.Millisecond),
			Status:   200,
		})
	}
	s1 := c.Snapshot(base.Add(500*time.Millisecond), 200, 1)
	if s1.LatencyMS.P95 > 5 {
		t.Fatalf("s1.LatencyMS.P95 = %v, want ~2ms (Start should override Intended jitter)", s1.LatencyMS.P95)
	}
	if s1.ErrorRatePct != 0 {
		t.Fatalf("s1.ErrorRatePct = %v, want 0", s1.ErrorRatePct)
	}

	// Second interval degrades completely: interval snapshot must reflect 100% errors and ~150ms p95.
	for range 10 {
		start := base.Add(600 * time.Millisecond)
		c.Record(worker.Result{
			Intended: start,
			Start:    start,
			End:      start.Add(150 * time.Millisecond),
			ErrKind:  worker.ErrTimeout,
		})
	}
	c.RecordDropped()

	s2 := c.Snapshot(base.Add(time.Second), 200, 1)
	if s2.ErrorRatePct != 100 {
		t.Fatalf("s2.ErrorRatePct = %v, want 100 interval error rate", s2.ErrorRatePct)
	}
	if s2.LatencyMS.P95 < 140 {
		t.Fatalf("s2.LatencyMS.P95 = %v, want >= 140ms interval p95", s2.LatencyMS.P95)
	}

	sum := c.Summary("run-interval", api.StatusCompleted, base.Add(time.Second), []api.Snapshot{s1, s2})
	if sum.Dropped != 1 || sum.ErrorKinds.Timeout != 10 {
		t.Fatalf("unexpected Summary dropped=%d errorKinds=%+v", sum.Dropped, sum.ErrorKinds)
	}
}

func TestCollectorWarmupExcludedFromSummary(t *testing.T) {
	base := time.Now()
	c := NewCollector(base)
	c.SetWarmupUntil(base.Add(2 * time.Second))

	// Cold-start warmup error + slow latency before cutoff.
	c.Record(worker.Result{
		Intended: base,
		Start:    base,
		End:      base.Add(400 * time.Millisecond),
		Status:   500,
	})
	// Steady-state requests after warmup cutoff.
	after := base.Add(2500 * time.Millisecond)
	for range 4 {
		c.Record(worker.Result{
			Intended: after,
			Start:    after,
			End:      after.Add(5 * time.Millisecond),
			Status:   200,
		})
	}

	snap := c.Snapshot(base.Add(3*time.Second), 10, 0)
	if snap.Total != 5 || snap.Errors != 1 {
		t.Fatalf("live Snapshot total=%d errors=%d, want 5 and 1", snap.Total, snap.Errors)
	}

	sum := c.Summary("run-warmup", api.StatusCompleted, base.Add(4*time.Second), []api.Snapshot{snap})
	if sum.Total != 4 || sum.Errors != 0 || sum.LatencyMS.Max > 10 {
		t.Fatalf("Summary should exclude warmup: total=%d errors=%d max=%.2f", sum.Total, sum.Errors, sum.LatencyMS.Max)
	}
	if sum.AvgRPS != 2 {
		t.Fatalf("AvgRPS = %v, want 2.0 over 2s steady window", sum.AvgRPS)
	}
}
