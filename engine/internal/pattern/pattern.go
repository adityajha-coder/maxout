// Package pattern defines load-rate curves over elapsed test time.
package pattern

import (
	"fmt"
	"time"
)

// Pattern produces a target request rate over time.
type Pattern interface {
	// RateAt returns desired requests/sec at elapsed time t.
	RateAt(t time.Duration) float64
	// Duration returns total planned duration (0 = open-ended).
	Duration() time.Duration
}

// StepProvider is implemented by patterns that progress through discrete load levels.
type StepProvider interface {
	// StepAt returns the 1-based step index and target RPS at elapsed time t.
	StepAt(t time.Duration) (step int, targetRPS float64, ok bool)
}

// Constant emits a fixed request rate for the configured duration.
type Constant struct {
	rps      float64
	duration time.Duration
}

// NewConstant constructs a Constant load pattern.
func NewConstant(rps float64, duration time.Duration) (*Constant, error) {
	if rps <= 0 {
		return nil, fmt.Errorf("rps must be > 0, got %v", rps)
	}
	if duration < 0 {
		return nil, fmt.Errorf("duration must be >= 0, got %s", duration)
	}
	return &Constant{rps: rps, duration: duration}, nil
}

// RateAt returns the constant RPS while t is within [0, Duration).
func (c *Constant) RateAt(t time.Duration) float64 {
	if t < 0 {
		return 0
	}
	if c.duration > 0 && t >= c.duration {
		return 0
	}
	return c.rps
}

// Duration returns the total planned duration.
func (c *Constant) Duration() time.Duration {
	return c.duration
}

// Ramp linearly interpolates request rate from StartRPS to EndRPS over Duration.
type Ramp struct {
	startRPS float64
	endRPS   float64
	duration time.Duration
}

// NewRamp constructs a Ramp load pattern.
func NewRamp(startRPS, endRPS float64, duration time.Duration) (*Ramp, error) {
	if startRPS <= 0 || endRPS <= 0 {
		return nil, fmt.Errorf("start_rps and end_rps must be > 0")
	}
	if duration <= 0 {
		return nil, fmt.Errorf("ramp duration must be > 0, got %s", duration)
	}
	return &Ramp{
		startRPS: startRPS,
		endRPS:   endRPS,
		duration: duration,
	}, nil
}

// RateAt returns the linearly interpolated RPS at elapsed time t.
func (r *Ramp) RateAt(t time.Duration) float64 {
	if t < 0 || t >= r.duration {
		return 0
	}
	progress := float64(t) / float64(r.duration)
	return r.startRPS + (r.endRPS-r.startRPS)*progress
}

// Duration returns the total planned ramp duration.
func (r *Ramp) Duration() time.Duration {
	return r.duration
}

// Step increases request rate by StepRPS every StepDuration starting at StartRPS.
type Step struct {
	startRPS     float64
	stepRPS      float64
	stepDuration time.Duration
	duration     time.Duration
}

// NewStep constructs a Step load pattern.
func NewStep(startRPS, stepRPS float64, stepDuration, totalDuration time.Duration) (*Step, error) {
	if startRPS <= 0 || stepRPS <= 0 {
		return nil, fmt.Errorf("start_rps and step_rps must be > 0")
	}
	if stepDuration <= 0 {
		return nil, fmt.Errorf("step_duration must be > 0, got %s", stepDuration)
	}
	if totalDuration < 0 {
		return nil, fmt.Errorf("duration must be >= 0, got %s", totalDuration)
	}
	return &Step{
		startRPS:     startRPS,
		stepRPS:      stepRPS,
		stepDuration: stepDuration,
		duration:     totalDuration,
	}, nil
}

// StepAt returns the 1-based step number and target RPS for elapsed time t.
func (s *Step) StepAt(t time.Duration) (int, float64, bool) {
	if t < 0 || (s.duration > 0 && t >= s.duration) {
		return 0, 0, false
	}
	idx := int(t / s.stepDuration)
	return idx + 1, s.startRPS + float64(idx)*s.stepRPS, true
}

// RateAt returns the stepped RPS at elapsed time t.
func (s *Step) RateAt(t time.Duration) float64 {
	_, rps, ok := s.StepAt(t)
	if !ok {
		return 0
	}
	return rps
}

// Duration returns the total planned duration.
func (s *Step) Duration() time.Duration {
	return s.duration
}

// Spike maintains BaseRPS except for a temporary burst to SpikeRPS.
type Spike struct {
	baseRPS       float64
	spikeRPS      float64
	spikeAt       time.Duration
	spikeDuration time.Duration
	duration      time.Duration
}

// NewSpike constructs a Spike load pattern.
func NewSpike(baseRPS, spikeRPS float64, spikeAt, spikeDuration, totalDuration time.Duration) (*Spike, error) {
	if baseRPS <= 0 || spikeRPS <= 0 {
		return nil, fmt.Errorf("base_rps and spike_rps must be > 0")
	}
	if spikeAt < 0 {
		return nil, fmt.Errorf("spike_at must be >= 0, got %s", spikeAt)
	}
	if spikeDuration <= 0 {
		return nil, fmt.Errorf("spike_duration must be > 0, got %s", spikeDuration)
	}
	if totalDuration < 0 {
		return nil, fmt.Errorf("duration must be >= 0, got %s", totalDuration)
	}
	return &Spike{
		baseRPS:       baseRPS,
		spikeRPS:      spikeRPS,
		spikeAt:       spikeAt,
		spikeDuration: spikeDuration,
		duration:      totalDuration,
	}, nil
}

// RateAt returns SpikeRPS during [spikeAt, spikeAt+spikeDuration) and BaseRPS otherwise.
func (s *Spike) RateAt(t time.Duration) float64 {
	if t < 0 || (s.duration > 0 && t >= s.duration) {
		return 0
	}
	if t >= s.spikeAt && t < s.spikeAt+s.spikeDuration {
		return s.spikeRPS
	}
	return s.baseRPS
}

// Duration returns the total planned duration.
func (s *Spike) Duration() time.Duration {
	return s.duration
}

// Breakpoint ramps load in discrete steps up to MaxRPS for breakpoint discovery.
type Breakpoint struct {
	startRPS     float64
	stepRPS      float64
	stepDuration time.Duration
	maxRPS       float64
	duration     time.Duration
}

// NewBreakpoint constructs a Breakpoint pattern.
func NewBreakpoint(startRPS, stepRPS float64, stepDuration time.Duration, maxRPS float64, totalDuration time.Duration) (*Breakpoint, error) {
	if startRPS <= 0 || stepRPS <= 0 {
		return nil, fmt.Errorf("start_rps and step_rps must be > 0")
	}
	if stepDuration <= 0 {
		return nil, fmt.Errorf("step_duration must be > 0, got %s", stepDuration)
	}
	if maxRPS < startRPS {
		return nil, fmt.Errorf("max_rps (%v) must be >= start_rps (%v)", maxRPS, startRPS)
	}
	if totalDuration < 0 {
		return nil, fmt.Errorf("duration must be >= 0, got %s", totalDuration)
	}
	return &Breakpoint{
		startRPS:     startRPS,
		stepRPS:      stepRPS,
		stepDuration: stepDuration,
		maxRPS:       maxRPS,
		duration:     totalDuration,
	}, nil
}

// StepDuration returns how long each load step runs before stepping up.
func (b *Breakpoint) StepDuration() time.Duration {
	return b.stepDuration
}

// StepAt returns the 1-based step number and target RPS capped at MaxRPS.
func (b *Breakpoint) StepAt(t time.Duration) (int, float64, bool) {
	if t < 0 || (b.duration > 0 && t >= b.duration) {
		return 0, 0, false
	}
	idx := int(t / b.stepDuration)
	rps := b.startRPS + float64(idx)*b.stepRPS
	if rps >= b.maxRPS {
		maxIdx := int((b.maxRPS - b.startRPS) / b.stepRPS)
		if b.startRPS+float64(maxIdx)*b.stepRPS < b.maxRPS {
			maxIdx++
		}
		return maxIdx + 1, b.maxRPS, true
	}
	return idx + 1, rps, true
}

// RateAt returns the target RPS at elapsed time t.
func (b *Breakpoint) RateAt(t time.Duration) float64 {
	_, rps, ok := b.StepAt(t)
	if !ok {
		return 0
	}
	return rps
}

// Duration returns the maximum duration cap (0 = open-ended).
func (b *Breakpoint) Duration() time.Duration {
	return b.duration
}
