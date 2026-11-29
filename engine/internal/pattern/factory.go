package pattern

import (
	"bytes"
	"encoding/json"
	"fmt"
	"time"

	"github.com/maxout/engine/pkg/api"
)

// FromConfig builds a Pattern from a validated RunConfig's pattern and duration fields.
func FromConfig(cfg api.RunConfig) (Pattern, error) {
	totalDuration := secondsToDuration(cfg.DurationS)
	if totalDuration <= 0 {
		return nil, fmt.Errorf("duration_s must be > 0")
	}

	switch cfg.Pattern.Type {
	case "constant":
		var p api.ConstantParams
		if err := decodeStrict(cfg.Pattern.Params, &p); err != nil {
			return nil, fmt.Errorf("invalid constant pattern params: %w", err)
		}
		return NewConstant(p.RPS, totalDuration)

	case "ramp":
		var p api.RampParams
		if err := decodeStrict(cfg.Pattern.Params, &p); err != nil {
			return nil, fmt.Errorf("invalid ramp pattern params: %w", err)
		}
		return NewRamp(p.StartRPS, p.EndRPS, totalDuration)

	case "step":
		var p api.StepParams
		if err := decodeStrict(cfg.Pattern.Params, &p); err != nil {
			return nil, fmt.Errorf("invalid step pattern params: %w", err)
		}
		return NewStep(p.StartRPS, p.StepRPS, secondsToDuration(p.StepDurationS), totalDuration)

	case "spike":
		var p api.SpikeParams
		if err := decodeStrict(cfg.Pattern.Params, &p); err != nil {
			return nil, fmt.Errorf("invalid spike pattern params: %w", err)
		}
		return NewSpike(
			p.BaseRPS,
			p.SpikeRPS,
			secondsToDuration(p.SpikeAtS),
			secondsToDuration(p.SpikeDurationS),
			totalDuration,
		)

	case "breakpoint":
		var p api.BreakpointParams
		if err := decodeStrict(cfg.Pattern.Params, &p); err != nil {
			return nil, fmt.Errorf("invalid breakpoint pattern params: %w", err)
		}
		return NewBreakpoint(
			p.StartRPS,
			p.StepRPS,
			secondsToDuration(p.StepDurationS),
			p.MaxRPS,
			totalDuration,
		)

	default:
		return nil, fmt.Errorf("unsupported pattern type %q", cfg.Pattern.Type)
	}
}

func secondsToDuration(s float64) time.Duration {
	return time.Duration(s * float64(time.Second))
}

func decodeStrict(raw json.RawMessage, dst any) error {
	if len(bytes.TrimSpace(raw)) == 0 {
		return fmt.Errorf("params must not be empty")
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	return dec.Decode(dst)
}
