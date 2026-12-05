package runner

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/maxout/engine/internal/pattern"
	"github.com/maxout/engine/pkg/api"
)

type pipeListener struct {
	conns  chan net.Conn
	closed chan struct{}
	once   sync.Once
}

func newPipeListener() *pipeListener {
	return &pipeListener{
		conns:  make(chan net.Conn, 64),
		closed: make(chan struct{}),
	}
}

func (l *pipeListener) Accept() (net.Conn, error) {
	select {
	case c := <-l.conns:
		return c, nil
	case <-l.closed:
		return nil, net.ErrClosed
	}
}

func (l *pipeListener) Close() error {
	l.once.Do(func() { close(l.closed) })
	return nil
}

func (l *pipeListener) Addr() net.Addr { return pipeAddr{} }

func (l *pipeListener) DialContext(_ context.Context, _, _ string) (net.Conn, error) {
	c1, c2 := net.Pipe()
	select {
	case l.conns <- c2:
		return c1, nil
	case <-l.closed:
		_ = c1.Close()
		_ = c2.Close()
		return nil, net.ErrClosed
	}
}

type pipeAddr struct{}

func (pipeAddr) Network() string { return "pipe" }
func (pipeAddr) String() string  { return "pipe" }

func TestRunnerConstantLoad(t *testing.T) {
	ln := newPipeListener()
	defer func() { _ = ln.Close() }()

	var hits atomic.Int64
	srv := &http.Server{
		Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			hits.Add(1)
			w.WriteHeader(http.StatusOK)
		}),
	}
	go func() { _ = srv.Serve(ln) }()
	defer func() { _ = srv.Close() }()

	pat, err := pattern.NewConstant(100, 500*time.Millisecond)
	if err != nil {
		t.Fatalf("NewConstant() error = %v", err)
	}

	cfg := api.RunConfig{
		Name: "const-test",
		Target: api.TargetConfig{
			URL:       "http://pipe.local/test",
			Method:    http.MethodGet,
			TimeoutMS: 2000,
		},
		Pattern: api.PatternConfig{
			Type:   "constant",
			Params: json.RawMessage(`{"rps":100}`),
		},
		DurationS:      0.5,
		MaxConcurrency: 20,
	}

	var snapCount atomic.Int64
	summary, err := Run(context.Background(), cfg, pat, Options{
		RunID:            "run-const",
		SnapshotInterval: 150 * time.Millisecond,
		DialContext:      ln.DialContext,
		OnSnapshot: func(_ api.Snapshot) {
			snapCount.Add(1)
		},
	})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}

	if summary.Status != api.StatusCompleted {
		t.Fatalf("Status = %q, want %q", summary.Status, api.StatusCompleted)
	}
	if summary.Total < 35 || summary.Total > 60 {
		t.Fatalf("Total = %d, want ~50 requests in 500ms at 100 RPS", summary.Total)
	}
	if summary.Errors != 0 {
		t.Fatalf("Errors = %d, want 0", summary.Errors)
	}
	if hits.Load() != summary.Total {
		t.Fatalf("server hits = %d, summary.Total = %d", hits.Load(), summary.Total)
	}
	if snapCount.Load() < 2 {
		t.Fatalf("expected >= 2 snapshots, got %d", snapCount.Load())
	}
}

func TestRunnerStopOnContextCancel(t *testing.T) {
	ln := newPipeListener()
	defer func() { _ = ln.Close() }()

	srv := &http.Server{
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			select {
			case <-time.After(100 * time.Millisecond):
				w.WriteHeader(http.StatusOK)
			case <-r.Context().Done():
			}
		}),
	}
	go func() { _ = srv.Serve(ln) }()
	defer func() { _ = srv.Close() }()

	pat, err := pattern.NewConstant(50, 10*time.Second)
	if err != nil {
		t.Fatalf("NewConstant() error = %v", err)
	}

	cfg := api.RunConfig{
		Target:         api.TargetConfig{URL: "http://pipe.local", Method: http.MethodGet, TimeoutMS: 2000},
		MaxConcurrency: 10,
	}

	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(120*time.Millisecond, cancel)

	start := time.Now()
	summary, err := Run(ctx, cfg, pat, Options{
		RunID:       "run-stop",
		DialContext: ln.DialContext,
	})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if summary.Status != api.StatusStopped {
		t.Fatalf("Status = %q, want %q", summary.Status, api.StatusStopped)
	}
	if summary.Errors != 0 || summary.ErrorKinds != (api.ErrorKinds{}) {
		t.Fatalf("canceled requests recorded as errors: Errors=%d ErrorKinds=%+v", summary.Errors, summary.ErrorKinds)
	}
	if summary.Breach != nil {
		t.Fatalf("unexpected Breach on stopped run: %+v", summary.Breach)
	}
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Fatalf("stop took %s, want < 1s", elapsed)
	}
}

func TestRunnerStopDoesNotTriggerFalseBreach(t *testing.T) {
	ln := newPipeListener()
	defer func() { _ = ln.Close() }()

	srv := &http.Server{
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			select {
			case <-time.After(120 * time.Millisecond):
				w.WriteHeader(http.StatusOK)
			case <-r.Context().Done():
			}
		}),
	}
	go func() { _ = srv.Serve(ln) }()
	defer func() { _ = srv.Close() }()

	pat, err := pattern.NewBreakpoint(40, 40, 200*time.Millisecond, 400, 10*time.Second)
	if err != nil {
		t.Fatalf("NewBreakpoint() error = %v", err)
	}

	cfg := api.RunConfig{
		Target:         api.TargetConfig{URL: "http://pipe.local", Method: http.MethodGet, TimeoutMS: 2000},
		MaxConcurrency: 20,
		Thresholds:     &api.ThresholdsConfig{P95MS: 500, ErrorRatePct: 1},
	}

	ctx, cancel := context.WithCancel(context.Background())
	time.AfterFunc(180*time.Millisecond, cancel)

	summary, err := Run(ctx, cfg, pat, Options{
		RunID:       "run-bp-stop",
		DialContext: ln.DialContext,
	})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if summary.Status != api.StatusStopped {
		t.Fatalf("Status = %q, want %q", summary.Status, api.StatusStopped)
	}
	if summary.Breach != nil {
		t.Fatalf("Breach = %+v, want nil on user stop", summary.Breach)
	}
	if summary.Errors != 0 || summary.ErrorKinds != (api.ErrorKinds{}) {
		t.Fatalf("expected 0 errors on stopped breakpoint run, got Errors=%d ErrorKinds=%+v", summary.Errors, summary.ErrorKinds)
	}
}

func TestRunnerDroppedUnderSaturation(t *testing.T) {
	ln := newPipeListener()
	defer func() { _ = ln.Close() }()

	release := make(chan struct{})
	srv := &http.Server{
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			select {
			case <-release:
				w.WriteHeader(http.StatusOK)
			case <-r.Context().Done():
			}
		}),
	}
	go func() { _ = srv.Serve(ln) }()
	defer func() {
		close(release)
		_ = srv.Close()
	}()

	pat, err := pattern.NewConstant(100, 200*time.Millisecond)
	if err != nil {
		t.Fatalf("NewConstant() error = %v", err)
	}

	cfg := api.RunConfig{
		Target:         api.TargetConfig{URL: "http://pipe.local", Method: http.MethodGet, TimeoutMS: 100},
		MaxConcurrency: 1,
	}

	var lastSnap api.Snapshot
	_, err = Run(context.Background(), cfg, pat, Options{
		RunID:            "run-drop",
		SnapshotInterval: 50 * time.Millisecond,
		DialContext:      ln.DialContext,
		OnSnapshot: func(s api.Snapshot) {
			lastSnap = s
		},
	})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if lastSnap.Dropped == 0 {
		t.Fatalf("expected dropped > 0 when max_concurrency=1 is saturated")
	}
}

func TestRunnerEmitsStepEvents(t *testing.T) {
	ln := newPipeListener()
	defer func() { _ = ln.Close() }()

	srv := &http.Server{
		Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusOK)
		}),
	}
	go func() { _ = srv.Serve(ln) }()
	defer func() { _ = srv.Close() }()

	pat, err := pattern.NewStep(50, 50, 120*time.Millisecond, 360*time.Millisecond)
	if err != nil {
		t.Fatalf("NewStep() error = %v", err)
	}

	cfg := api.RunConfig{
		Target:         api.TargetConfig{URL: "http://pipe.local", Method: http.MethodGet, TimeoutMS: 2000},
		MaxConcurrency: 20,
	}

	var mu sync.Mutex
	var events []api.StepEvent
	summary, err := Run(context.Background(), cfg, pat, Options{
		RunID:       "run-steps",
		DialContext: ln.DialContext,
		OnStep: func(ev api.StepEvent) {
			mu.Lock()
			events = append(events, ev)
			mu.Unlock()
		},
	})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if summary.Status != api.StatusCompleted {
		t.Fatalf("Status = %q, want %q", summary.Status, api.StatusCompleted)
	}

	mu.Lock()
	defer mu.Unlock()
	want := []api.StepEvent{
		{Step: 1, TargetRPS: 50},
		{Step: 2, TargetRPS: 100},
		{Step: 3, TargetRPS: 150},
	}
	if len(events) != len(want) {
		t.Fatalf("got %d step events %+v, want %+v", len(events), events, want)
	}
	for i := range want {
		if events[i] != want[i] {
			t.Fatalf("step event[%d] = %+v, want %+v", i, events[i], want[i])
		}
	}
}

func TestRunnerBreakpointStopsOnBreach(t *testing.T) {
	ln := newPipeListener()
	defer func() { _ = ln.Close() }()

	// Fail every request once total hits exceed ~60 (happens during step 2+ at 200 RPS).
	var hits atomic.Int64
	srv := &http.Server{
		Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			if hits.Add(1) > 40 {
				w.WriteHeader(http.StatusServiceUnavailable)
				return
			}
			w.WriteHeader(http.StatusOK)
		}),
	}
	go func() { _ = srv.Serve(ln) }()
	defer func() { _ = srv.Close() }()

	pat, err := pattern.NewBreakpoint(50, 100, 300*time.Millisecond, 500, 5*time.Second)
	if err != nil {
		t.Fatalf("NewBreakpoint() error = %v", err)
	}

	cfg := api.RunConfig{
		Target:         api.TargetConfig{URL: "http://pipe.local", Method: http.MethodGet, TimeoutMS: 2000},
		MaxConcurrency: 50,
		Thresholds:     &api.ThresholdsConfig{P95MS: 500, ErrorRatePct: 5},
	}

	start := time.Now()
	summary, err := Run(context.Background(), cfg, pat, Options{
		RunID:       "run-bp",
		DialContext: ln.DialContext,
	})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if summary.Status != api.StatusCompleted {
		t.Fatalf("Status = %q, want %q", summary.Status, api.StatusCompleted)
	}
	if time.Since(start) >= 3*time.Second {
		t.Fatalf("expected early stop before 5s cap, took %s", time.Since(start))
	}
	if summary.MaxSustainableRPS == nil || summary.Breach == nil {
		t.Fatalf("expected MaxSustainableRPS and Breach to be set, got max=%v breach=%+v", summary.MaxSustainableRPS, summary.Breach)
	}
	if summary.Breach.Reason != "error_rate_pct" {
		t.Fatalf("Breach.Reason = %q, want error_rate_pct", summary.Breach.Reason)
	}
}

func TestRunnerThresholdsAndTailSnapshotOnShortRun(t *testing.T) {
	ln := newPipeListener()
	defer func() { _ = ln.Close() }()

	srv := &http.Server{
		Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusInternalServerError)
		}),
	}
	go func() { _ = srv.Serve(ln) }()
	defer func() { _ = srv.Close() }()

	pat, err := pattern.NewConstant(50, 150*time.Millisecond)
	if err != nil {
		t.Fatalf("NewConstant() error = %v", err)
	}

	cfg := api.RunConfig{
		Target:         api.TargetConfig{URL: "http://pipe.local", Method: http.MethodGet, TimeoutMS: 2000},
		MaxConcurrency: 10,
		Thresholds:     &api.ThresholdsConfig{P95MS: 500, ErrorRatePct: 5},
	}

	summary, err := Run(context.Background(), cfg, pat, Options{
		RunID:            "run-short-sla",
		SnapshotInterval: 5 * time.Second,
		DialContext:      ln.DialContext,
	})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if len(summary.Series) == 0 {
		t.Fatalf("expected at least 1 trailing snapshot in Series on short run")
	}
	if summary.ThresholdsPassed == nil || *summary.ThresholdsPassed {
		t.Fatalf("ThresholdsPassed = %v, want false", summary.ThresholdsPassed)
	}
	if summary.Breach == nil || summary.Breach.Reason != "error_rate_pct" {
		t.Fatalf("Breach = %+v, want error_rate_pct", summary.Breach)
	}
}

func TestRunnerSafetyAbortStopsFailingDeployedRun(t *testing.T) {
	ln := newPipeListener()
	defer func() { _ = ln.Close() }()

	srv := &http.Server{
		Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusBadGateway)
		}),
	}
	go func() { _ = srv.Serve(ln) }()
	defer func() { _ = srv.Close() }()

	pat, err := pattern.NewConstant(60, 10*time.Second)
	if err != nil {
		t.Fatalf("NewConstant() error = %v", err)
	}

	cfg := api.RunConfig{
		Target:              api.TargetConfig{URL: "http://pipe.local", Method: http.MethodGet, TimeoutMS: 1000},
		MaxConcurrency:      20,
		AbortOnErrorRatePct: 20,
	}

	start := time.Now()
	summary, err := Run(context.Background(), cfg, pat, Options{
		RunID:       "run-safety-abort",
		DialContext: ln.DialContext,
	})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if time.Since(start) >= 4*time.Second {
		t.Fatalf("expected early safety abort well before 10s, took %s", time.Since(start))
	}
	if summary.Status != api.StatusStopped {
		t.Fatalf("Status = %q, want stopped", summary.Status)
	}
	if summary.Breach == nil || summary.Breach.Reason != "safety_abort_error_rate" {
		t.Fatalf("Breach = %+v, want safety_abort_error_rate", summary.Breach)
	}
	if summary.ThresholdsPassed == nil || *summary.ThresholdsPassed {
		t.Fatalf("ThresholdsPassed = %v, want false", summary.ThresholdsPassed)
	}
}

func TestRunnerStepBreakdownAndPeakRPS(t *testing.T) {
	ln := newPipeListener()
	defer func() { _ = ln.Close() }()

	srv := &http.Server{
		Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusOK)
		}),
	}
	go func() { _ = srv.Serve(ln) }()
	defer func() { _ = srv.Close() }()

	pat, err := pattern.NewStep(50, 50, 150*time.Millisecond, 450*time.Millisecond)
	if err != nil {
		t.Fatalf("NewStep() error = %v", err)
	}

	cfg := api.RunConfig{
		Target:         api.TargetConfig{URL: "http://pipe.local", Method: http.MethodGet, TimeoutMS: 1000},
		MaxConcurrency: 20,
	}

	summary, err := Run(context.Background(), cfg, pat, Options{
		RunID:            "run-step-summary",
		SnapshotInterval: 100 * time.Millisecond,
		DialContext:      ln.DialContext,
	})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if summary.PeakRPS <= 0 {
		t.Fatalf("PeakRPS = %v, want > 0", summary.PeakRPS)
	}
	if len(summary.Steps) < 2 {
		t.Fatalf("len(Steps) = %d, want >= 2 (%+v)", len(summary.Steps), summary.Steps)
	}
}

func TestRunnerBreakpointStopsWhenTargetCrashes(t *testing.T) {
	ln := newPipeListener()
	srv := &http.Server{
		Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusOK)
		}),
	}
	go func() { _ = srv.Serve(ln) }()

	// Simulate server process crash after 250ms by closing both server and listener.
	time.AfterFunc(250*time.Millisecond, func() {
		_ = srv.Close()
		_ = ln.Close()
	})

	pat, err := pattern.NewBreakpoint(50, 50, 200*time.Millisecond, 1000, 10*time.Second)
	if err != nil {
		t.Fatalf("NewBreakpoint() error = %v", err)
	}

	cfg := api.RunConfig{
		Target:         api.TargetConfig{URL: "http://pipe.local", Method: http.MethodGet, TimeoutMS: 500},
		MaxConcurrency: 20,
		Thresholds:     &api.ThresholdsConfig{P95MS: 0, ErrorRatePct: 25},
	}

	start := time.Now()
	summary, err := Run(context.Background(), cfg, pat, Options{
		RunID:       "run-crash-bp",
		DialContext: ln.DialContext,
	})
	if err != nil {
		t.Fatalf("Run() error = %v", err)
	}
	if time.Since(start) >= 3*time.Second {
		t.Fatalf("expected fast detection after crash, took %s", time.Since(start))
	}
	if summary.Breach == nil || (summary.Breach.Reason != "target_unreachable" && summary.Breach.Reason != "error_rate_pct") {
		t.Fatalf("Breach = %+v, want target_unreachable or error_rate_pct", summary.Breach)
	}
	if len(summary.Steps) == 0 {
		t.Fatalf("expected recorded steps before crash")
	}
}

func TestRunnerLowRateRampAccuracy(t *testing.T) {
	ln := newPipeListener()
	defer func() { _ = ln.Close() }()

	srv := &http.Server{
		Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusOK)
		}),
	}
	go func() { _ = srv.Serve(ln) }()
	defer func() { _ = srv.Close() }()

	// Rising low-rate ramp: 10 -> 20 req/s over 1s expects ~15 requests (buggy pull-forward sent ~51).
	patUp, err := pattern.NewRamp(10, 20, time.Second)
	if err != nil {
		t.Fatalf("NewRamp() error = %v", err)
	}
	cfg := api.RunConfig{
		Target:         api.TargetConfig{URL: "http://pipe.local", Method: http.MethodGet, TimeoutMS: 2000},
		MaxConcurrency: 20,
	}

	upSummary, err := Run(context.Background(), cfg, patUp, Options{
		RunID:       "run-ramp-up",
		DialContext: ln.DialContext,
	})
	if err != nil {
		t.Fatalf("Run(ramp up) error = %v", err)
	}
	if upSummary.Total < 11 || upSummary.Total > 21 {
		t.Fatalf("rising ramp Total = %d, want ~15 (between 11 and 21)", upSummary.Total)
	}

	// Falling low-rate ramp: 20 -> 10 req/s over 1s expects ~15 requests.
	patDown, err := pattern.NewRamp(20, 10, time.Second)
	if err != nil {
		t.Fatalf("NewRamp(down) error = %v", err)
	}
	downSummary, err := Run(context.Background(), cfg, patDown, Options{
		RunID:       "run-ramp-down",
		DialContext: ln.DialContext,
	})
	if err != nil {
		t.Fatalf("Run(ramp down) error = %v", err)
	}
	if downSummary.Total < 11 || downSummary.Total > 21 {
		t.Fatalf("falling ramp Total = %d, want ~15 (between 11 and 21)", downSummary.Total)
	}
}

func TestRunnerSpikeTransitionAccuracy(t *testing.T) {
	ln := newPipeListener()
	defer func() { _ = ln.Close() }()

	srv := &http.Server{
		Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusOK)
		}),
	}
	go func() { _ = srv.Serve(ln) }()
	defer func() { _ = srv.Close() }()

	// 10 req/s for 0.5s + 200 req/s for 0.2s = ~45 expected requests.
	pat, err := pattern.NewSpike(10, 200, 250*time.Millisecond, 200*time.Millisecond, 700*time.Millisecond)
	if err != nil {
		t.Fatalf("NewSpike() error = %v", err)
	}
	cfg := api.RunConfig{
		Target:         api.TargetConfig{URL: "http://pipe.local", Method: http.MethodGet, TimeoutMS: 2000},
		MaxConcurrency: 50,
	}

	summary, err := Run(context.Background(), cfg, pat, Options{
		RunID:       "run-spike",
		DialContext: ln.DialContext,
	})
	if err != nil {
		t.Fatalf("Run(spike) error = %v", err)
	}
	if summary.Total < 30 || summary.Total > 65 {
		t.Fatalf("spike Total = %d, want ~45 (between 30 and 65)", summary.Total)
	}
}
