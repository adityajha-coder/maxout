package breakpoint

import (
	"testing"
	"time"

	"github.com/maxout/engine/internal/metrics"
	"github.com/maxout/engine/pkg/api"
)

func TestEvaluatorTwoConsecutiveBreaches(t *testing.T) {
	ev := NewEvaluator(Config{
		Thresholds: api.ThresholdsConfig{
			P95MS:        200,
			ErrorRatePct: 2.0,
		},
	})

	healthy := metrics.WindowStats{Total: 100, P95MS: 20, ErrorRatePct: 0}
	if ev.Evaluate(1, 100, healthy) {
		t.Fatal("step 1 window 1 should not stop")
	}
	if ev.Evaluate(1, 100, healthy) {
		t.Fatal("step 1 window 2 should not stop")
	}

	// Step 2: transient single breach, then recovers.
	if ev.Evaluate(2, 200, metrics.WindowStats{Total: 100, P95MS: 250, ErrorRatePct: 0}) {
		t.Fatal("single transient breach must not stop")
	}
	if ev.Evaluate(2, 200, healthy) {
		t.Fatal("recovered window must not stop")
	}

	// Step 3: two consecutive breaches stop immediately, and step 1 (100) was the last fully clean step
	// because step 2 had a breached window.
	if ev.Evaluate(3, 300, metrics.WindowStats{Total: 100, P95MS: 50, ErrorRatePct: 5.0}) {
		t.Fatal("first consecutive breach must not stop")
	}
	if !ev.Evaluate(3, 300, metrics.WindowStats{Total: 100, P95MS: 50, ErrorRatePct: 6.5}) {
		t.Fatal("second consecutive breach should stop")
	}

	maxRPS, breach := ev.Result(false)
	if maxRPS != 100 {
		t.Fatalf("maxSustainableRPS = %v, want 100", maxRPS)
	}
	if breach == nil || breach.Reason != "error_rate_pct" || breach.AtRPS != 300 || breach.Value != 6.5 {
		t.Fatalf("unexpected breach = %+v", breach)
	}
}

func TestEvaluatorAllStepsPass(t *testing.T) {
	ev := NewEvaluator(Config{
		Thresholds: api.ThresholdsConfig{P95MS: 500, ErrorRatePct: 1.0},
	})

	healthy := metrics.WindowStats{Total: 50, P95MS: 15}
	ev.Evaluate(1, 100, healthy)
	ev.Evaluate(2, 200, healthy)

	maxRPS, breach := ev.Result(true)
	if breach != nil {
		t.Fatalf("expected nil breach, got %+v", breach)
	}
	if maxRPS != 200 {
		t.Fatalf("maxSustainableRPS = %v, want 200", maxRPS)
	}
}

func TestEvaluatorImmediateBreachAtStart(t *testing.T) {
	ev := NewEvaluator(Config{
		Thresholds: api.ThresholdsConfig{P95MS: 100, ErrorRatePct: 1.0},
	})

	overloaded := metrics.WindowStats{Total: 20, P95MS: 180}
	if ev.Evaluate(1, 500, overloaded) {
		t.Fatal("first breach should not stop")
	}
	if !ev.Evaluate(1, 500, overloaded) {
		t.Fatal("second breach should stop")
	}

	maxRPS, breach := ev.Result(false)
	if maxRPS != 0 {
		t.Fatalf("maxSustainableRPS = %v, want 0", maxRPS)
	}
	if breach == nil || breach.Reason != "p95_ms" || breach.AtRPS != 500 {
		t.Fatalf("unexpected breach = %+v", breach)
	}
}

func TestEvalInterval(t *testing.T) {
	if got := EvalInterval(10 * time.Second); got != 2*time.Second {
		t.Fatalf("EvalInterval(10s) = %s, want 2s", got)
	}
	if got := EvalInterval(1 * time.Second); got != 500*time.Millisecond {
		t.Fatalf("EvalInterval(1s) = %s, want 500ms", got)
	}
	if got := EvalInterval(40 * time.Millisecond); got != 50*time.Millisecond {
		t.Fatalf("EvalInterval(40ms) = %s, want 50ms", got)
	}
}

func TestEvaluatorImmediateStopOnTargetUnreachable(t *testing.T) {
	ev := NewEvaluator(Config{
		Thresholds: api.ThresholdsConfig{P95MS: 500, ErrorRatePct: 25},
	})

	ev.Evaluate(1, 100, metrics.WindowStats{Total: 50, P95MS: 10})
	stopped := ev.Evaluate(2, 200, metrics.WindowStats{
		Total:            10,
		Errors:           10,
		ConnectionErrors: 10,
		ErrorRatePct:     100,
	})
	if !stopped {
		t.Fatal("expected immediate stop when all connections fail (target unreachable)")
	}
	maxRPS, breach := ev.Result(false)
	if maxRPS != 100 {
		t.Fatalf("maxRPS = %v, want 100", maxRPS)
	}
	if breach == nil || breach.Reason != "target_unreachable" {
		t.Fatalf("Breach = %+v, want target_unreachable", breach)
	}
}
