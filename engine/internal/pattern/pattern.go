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

