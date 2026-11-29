package pattern

import (
	"encoding/json"
	"math"
	"testing"
	"time"

	"github.com/maxout/engine/pkg/api"
)

func TestConstant(t *testing.T) {
	p, err := NewConstant(250, 10*time.Second)
	if err != nil {
		t.Fatalf("NewConstant() error = %v", err)
	}
	if p.Duration() != 10*time.Second {
		t.Fatalf("Duration() = %s, want 10s", p.Duration())
	}

	tests := []struct {
		t    time.Duration
		want float64
	}{
		{t: -time.Second, want: 0},
		{t: 0, want: 250},
		{t: 5 * time.Second, want: 250},
		{t: 10 * time.Second, want: 0},
		{t: 12 * time.Second, want: 0},
	}

	for _, tc := range tests {
		if got := p.RateAt(tc.t); got != tc.want {
			t.Errorf("RateAt(%s) = %v, want %v", tc.t, got, tc.want)
		}
	}
}

func TestRampRateAt(t *testing.T) {
	p, err := NewRamp(100, 500, 10*time.Second)
	if err != nil {
		t.Fatalf("NewRamp() error = %v", err)
	}

	tests := []struct {
		name string
		t    time.Duration
		want float64
	}{
		{name: "before start", t: -time.Millisecond, want: 0},
		{name: "at start", t: 0, want: 100},
		{name: "quarter", t: 2500 * time.Millisecond, want: 200},
		{name: "midpoint", t: 5 * time.Second, want: 300},
		{name: "three quarters", t: 7500 * time.Millisecond, want: 400},
		{name: "at end", t: 10 * time.Second, want: 0},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := p.RateAt(tc.t); math.Abs(got-tc.want) > 1e-6 {
				t.Fatalf("RateAt(%s) = %v, want %v", tc.t, got, tc.want)
			}
		})
	}
}

func TestRampDownRateAt(t *testing.T) {
	p, err := NewRamp(400, 100, 6*time.Second)
	if err != nil {
		t.Fatalf("NewRamp() error = %v", err)
	}
	if got := p.RateAt(3 * time.Second); math.Abs(got-250) > 1e-6 {
		t.Fatalf("RateAt(3s) = %v, want 250", got)
	}
}

func TestStepRateAtAndSteps(t *testing.T) {
	p, err := NewStep(50, 50, 10*time.Second, 35*time.Second)
	if err != nil {
		t.Fatalf("NewStep() error = %v", err)
	}

	tests := []struct {
		name     string
		t        time.Duration
		wantRPS  float64
		wantStep int
		wantOK   bool
	}{
		{name: "before start", t: -time.Second, wantRPS: 0, wantStep: 0, wantOK: false},
		{name: "step 1 start", t: 0, wantRPS: 50, wantStep: 1, wantOK: true},
		{name: "step 1 end", t: 9999 * time.Millisecond, wantRPS: 50, wantStep: 1, wantOK: true},
		{name: "step 2", t: 10 * time.Second, wantRPS: 100, wantStep: 2, wantOK: true},
		{name: "step 3", t: 25 * time.Second, wantRPS: 150, wantStep: 3, wantOK: true},
		{name: "step 4 partial", t: 32 * time.Second, wantRPS: 200, wantStep: 4, wantOK: true},
		{name: "after duration", t: 35 * time.Second, wantRPS: 0, wantStep: 0, wantOK: false},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := p.RateAt(tc.t); got != tc.wantRPS {
				t.Fatalf("RateAt(%s) = %v, want %v", tc.t, got, tc.wantRPS)
			}
			step, rps, ok := p.StepAt(tc.t)
			if step != tc.wantStep || rps != tc.wantRPS || ok != tc.wantOK {
				t.Fatalf("StepAt(%s) = (%d, %v, %v), want (%d, %v, %v)", tc.t, step, rps, ok, tc.wantStep, tc.wantRPS, tc.wantOK)
			}
		})
	}
}

func TestSpikeRateAt(t *testing.T) {
	p, err := NewSpike(50, 1000, 20*time.Second, 5*time.Second, 30*time.Second)
	if err != nil {
		t.Fatalf("NewSpike() error = %v", err)
	}

	tests := []struct {
		name string
		t    time.Duration
		want float64
	}{
		{name: "before start", t: -time.Second, want: 0},
		{name: "baseline before spike", t: 10 * time.Second, want: 50},
		{name: "just before spike", t: 19999 * time.Millisecond, want: 50},
		{name: "spike start", t: 20 * time.Second, want: 1000},
		{name: "during spike", t: 23 * time.Second, want: 1000},
		{name: "spike end", t: 25 * time.Second, want: 50},
		{name: "baseline after spike", t: 29 * time.Second, want: 50},
		{name: "after duration", t: 30 * time.Second, want: 0},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := p.RateAt(tc.t); got != tc.want {
				t.Fatalf("RateAt(%s) = %v, want %v", tc.t, got, tc.want)
			}
		})
	}
}

func TestFromConfig(t *testing.T) {
	tests := []struct {
		name      string
		cfg       api.RunConfig
		sampleAt  time.Duration
		wantRPS   float64
		wantError bool
	}{
		{
			name: "constant",
			cfg: api.RunConfig{
				DurationS: 10,
				Pattern:   api.PatternConfig{Type: "constant", Params: json.RawMessage(`{"rps":120}`)},
			},
			sampleAt: 2 * time.Second,
			wantRPS:  120,
		},
		{
			name: "ramp",
			cfg: api.RunConfig{
				DurationS: 10,
				Pattern:   api.PatternConfig{Type: "ramp", Params: json.RawMessage(`{"start_rps":100,"end_rps":300}`)},
			},
			sampleAt: 5 * time.Second,
			wantRPS:  200,
		},
		{
			name: "step",
			cfg: api.RunConfig{
				DurationS: 20,
				Pattern:   api.PatternConfig{Type: "step", Params: json.RawMessage(`{"start_rps":50,"step_rps":50,"step_duration_s":5}`)},
			},
			sampleAt: 11 * time.Second,
			wantRPS:  150,
		},
		{
			name: "spike",
			cfg: api.RunConfig{
				DurationS: 20,
				Pattern:   api.PatternConfig{Type: "spike", Params: json.RawMessage(`{"base_rps":40,"spike_rps":400,"spike_at_s":5,"spike_duration_s":3}`)},
			},
			sampleAt: 6 * time.Second,
			wantRPS:  400,
		},
		{
			name: "breakpoint",
			cfg: api.RunConfig{
				DurationS: 30,
				Pattern:   api.PatternConfig{Type: "breakpoint", Params: json.RawMessage(`{"start_rps":50,"step_rps":50,"step_duration_s":10,"max_rps":120}`)},
			},
			sampleAt: 25 * time.Second,
			wantRPS:  120,
		},
		{
			name: "unknown type",
			cfg: api.RunConfig{
				DurationS: 10,
				Pattern:   api.PatternConfig{Type: "unknown", Params: json.RawMessage(`{}`)},
			},
			wantError: true,
		},
		{
			name: "unknown param field",
			cfg: api.RunConfig{
				DurationS: 10,
				Pattern:   api.PatternConfig{Type: "constant", Params: json.RawMessage(`{"rps":100,"extra":1}`)},
			},
			wantError: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			pat, err := FromConfig(tc.cfg)
			if (err != nil) != tc.wantError {
				t.Fatalf("FromConfig() error = %v, wantError = %v", err, tc.wantError)
			}
			if tc.wantError {
				return
			}
			if got := pat.RateAt(tc.sampleAt); math.Abs(got-tc.wantRPS) > 1e-6 {
				t.Fatalf("RateAt(%s) = %v, want %v", tc.sampleAt, got, tc.wantRPS)
			}
		})
	}
}
