// Package breakpoint implements stabilization-window threshold evaluation for breaking-point discovery.
package breakpoint

import (
	"math"
	"sync"
	"time"

	"github.com/maxout/engine/internal/metrics"
	"github.com/maxout/engine/pkg/api"
)

const (
	DefaultP95MS          = 500.0
	DefaultErrorRatePct   = 1.0
	DefaultMaxDroppedPct  = 5.0
	DefaultBreachWindows  = 2
	minEvalInterval       = 50 * time.Millisecond
	targetEvalWindowFloat = 2.0
)

// Config configures threshold limits and consecutive-window requirements.
type Config struct {
	Thresholds       api.ThresholdsConfig
	MaxDroppedPct    float64
	RequiredBreaches int
}

// DefaultThresholds returns sensible thresholds when none are supplied.
func DefaultThresholds() api.ThresholdsConfig {
	return api.ThresholdsConfig{
		P95MS:        DefaultP95MS,
		ErrorRatePct: DefaultErrorRatePct,
	}
}

// EvalInterval chooses an evaluation window that divides stepDuration evenly into at least 2 windows.
func EvalInterval(stepDuration time.Duration) time.Duration {
	if stepDuration <= 0 {
		return minEvalInterval
	}
	div := max(2, int(math.Ceil(stepDuration.Seconds()/targetEvalWindowFloat)))
	interval := stepDuration / time.Duration(div)
	if interval < minEvalInterval {
		return minEvalInterval
	}
	return interval
}

// Evaluator tracks per-step health across consecutive windows to find the breaking point.
type Evaluator struct {
	mu               sync.Mutex
	thresholds       api.ThresholdsConfig
	maxDroppedPct    float64
	requiredBreaches int

	lastPassingRPS      float64
	currentStep         int
	currentStepRPS      float64
	currentStepBreached bool
	currentStepSampled  bool
	consecutiveBreaches int
	breach              *api.Breach
}

// NewEvaluator constructs an Evaluator with defaults applied for unset limits.
func NewEvaluator(cfg Config) *Evaluator {
	maxDropped := cfg.MaxDroppedPct
	if maxDropped <= 0 {
		maxDropped = DefaultMaxDroppedPct
	}
	reqBreaches := cfg.RequiredBreaches
	if reqBreaches <= 0 {
		reqBreaches = DefaultBreachWindows
	}
	return &Evaluator{
		thresholds:       cfg.Thresholds,
		maxDroppedPct:    maxDropped,
		requiredBreaches: reqBreaches,
	}
}

// BeginStep transitions the evaluator to a new load step, promoting the prior step if it fully passed.
func (e *Evaluator) BeginStep(step int, rps float64) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.beginStepLocked(step, rps)
}

func (e *Evaluator) beginStepLocked(step int, rps float64) {
	if step == e.currentStep {
		return
	}
	if e.currentStep > 0 && !e.currentStepBreached && e.currentStepSampled {
		e.lastPassingRPS = e.currentStepRPS
	}
	e.currentStep = step
	e.currentStepRPS = rps
	e.currentStepBreached = false
	e.currentStepSampled = false
}

// Evaluate checks one window's metrics for step/rps and returns true if consecutive breaches trigger stop.
func (e *Evaluator) Evaluate(step int, rps float64, win metrics.WindowStats) bool {
	e.mu.Lock()
	defer e.mu.Unlock()

	if e.breach != nil {
		return true
	}

	e.beginStepLocked(step, rps)

	if win.Total == 0 && win.Dropped == 0 {
		return false
	}
	e.currentStepSampled = true

	// Total connection refusal across a window means the target crashed or stopped listening.
	if win.Total >= 5 && win.ConnectionErrors == win.Total {
		e.currentStepBreached = true
		e.breach = &api.Breach{
			Reason: "target_unreachable",
			AtRPS:  rps,
			Value:  100,
		}
		return true
	}

	reason, value, breached := e.checkBreachLocked(win)
	if !breached {
		e.consecutiveBreaches = 0
		return false
	}

	e.currentStepBreached = true
	e.consecutiveBreaches++
	if e.consecutiveBreaches >= e.requiredBreaches {
		e.breach = &api.Breach{
			Reason: reason,
			AtRPS:  rps,
			Value:  value,
		}
		return true
	}
	return false
}

// Result returns the max sustainable RPS and the breach details (nil if no breakpoint was triggered).
func (e *Evaluator) Result(completedWithoutBreach bool) (float64, *api.Breach) {
	e.mu.Lock()
	defer e.mu.Unlock()

	if e.breach != nil {
		b := *e.breach
		return e.lastPassingRPS, &b
	}

	lastPassing := e.lastPassingRPS
	if completedWithoutBreach && e.currentStep > 0 && !e.currentStepBreached && e.currentStepSampled {
		lastPassing = e.currentStepRPS
	}
	return lastPassing, nil
}

func (e *Evaluator) checkBreachLocked(win metrics.WindowStats) (string, float64, bool) {
	if e.thresholds.ErrorRatePct > 0 && win.ErrorRatePct > e.thresholds.ErrorRatePct {
		return "error_rate_pct", win.ErrorRatePct, true
	}
	if e.thresholds.P95MS > 0 && win.P95MS > e.thresholds.P95MS {
		return "p95_ms", win.P95MS, true
	}
	if e.maxDroppedPct > 0 && win.DroppedPct > e.maxDroppedPct {
		return "dropped_pct", win.DroppedPct, true
	}
	return "", 0, false
}
