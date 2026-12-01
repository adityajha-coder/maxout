// Package config validates RunConfig inputs against the engine API contract.
package config

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/maxout/engine/pkg/api"
)

const (
	DefaultTimeoutMS  = 5000
	MinConcurrency    = 1
	MaxConcurrencyCap = 100000
	PatternConstant   = "constant"
	PatternRamp       = "ramp"
	PatternStep       = "step"
	PatternSpike      = "spike"
	PatternBreakpoint = "breakpoint"
)

var allowedMethods = []string{
	http.MethodGet,
	http.MethodPost,
	http.MethodPut,
	http.MethodPatch,
	http.MethodDelete,
	http.MethodHead,
}

// Validate normalizes defaults and checks cfg against all API validation rules.
func Validate(cfg *api.RunConfig) error {
	if cfg == nil {
		return fmt.Errorf("config must not be nil")
	}

	if err := ValidateTarget(&cfg.Target); err != nil {
		return err
	}
	if cfg.DurationS <= 0 {
		return fmt.Errorf("duration_s must be > 0")
	}
	if cfg.WarmupS < 0 || cfg.WarmupS >= cfg.DurationS {
		return fmt.Errorf("warmup_s must be >= 0 and < duration_s")
	}
	if cfg.AbortOnErrorRatePct < 0 || cfg.AbortOnErrorRatePct > 100 {
		return fmt.Errorf("abort_on_error_rate_pct must be between 0 and 100")
	}
	if cfg.MaxConcurrency < MinConcurrency || cfg.MaxConcurrency > MaxConcurrencyCap {
		return fmt.Errorf("max_concurrency must be between %d and %d", MinConcurrency, MaxConcurrencyCap)
	}
	if cfg.Thresholds != nil {
		if cfg.Thresholds.P95MS < 0 {
			return fmt.Errorf("thresholds.p95_ms must be >= 0")
		}
		if cfg.Thresholds.ErrorRatePct < 0 || cfg.Thresholds.ErrorRatePct > 100 {
			return fmt.Errorf("thresholds.error_rate_pct must be between 0 and 100")
		}
	} else if cfg.Pattern.Type == PatternBreakpoint {
		cfg.Thresholds = &api.ThresholdsConfig{
			P95MS:        500,
			ErrorRatePct: 1.0,
		}
	}

	return validatePattern(cfg.Pattern)
}

// ValidateTarget normalizes defaults and validates TargetConfig for both runs and single probes.
func ValidateTarget(target *api.TargetConfig) error {
	if target == nil {
		return fmt.Errorf("target must not be nil")
	}
	u, err := url.Parse(strings.TrimSpace(target.URL))
	if err != nil || u.Scheme == "" || u.Host == "" {
		return fmt.Errorf("target.url must be a valid http or https URL with a host")
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return fmt.Errorf("target.url scheme must be http or https")
	}

	target.Method = strings.ToUpper(strings.TrimSpace(target.Method))
	if !slices.Contains(allowedMethods, target.Method) {
		return fmt.Errorf("target.method must be one of %v", allowedMethods)
	}

	if target.TimeoutMS == 0 {
		target.TimeoutMS = DefaultTimeoutMS
	} else if target.TimeoutMS < 0 {
		return fmt.Errorf("target.timeout_ms must be >= 0")
	}

	return nil
}

func validatePattern(p api.PatternConfig) error {
	if len(bytes.TrimSpace(p.Params)) == 0 {
		return fmt.Errorf("pattern.params is required")
	}

	switch p.Type {
	case PatternConstant:
		var params api.ConstantParams
		if err := decodeStrict(p.Params, &params); err != nil {
			return fmt.Errorf("invalid constant pattern params: %w", err)
		}
		if params.RPS <= 0 {
			return fmt.Errorf("pattern.params.rps must be > 0")
		}
	case PatternRamp:
		var params api.RampParams
		if err := decodeStrict(p.Params, &params); err != nil {
			return fmt.Errorf("invalid ramp pattern params: %w", err)
		}
		if params.StartRPS <= 0 || params.EndRPS <= 0 {
			return fmt.Errorf("ramp start_rps and end_rps must be > 0")
		}
	case PatternStep:
		var params api.StepParams
		if err := decodeStrict(p.Params, &params); err != nil {
			return fmt.Errorf("invalid step pattern params: %w", err)
		}
		if params.StartRPS <= 0 || params.StepRPS <= 0 || params.StepDurationS <= 0 {
			return fmt.Errorf("step start_rps, step_rps, and step_duration_s must be > 0")
		}
	case PatternSpike:
		var params api.SpikeParams
		if err := decodeStrict(p.Params, &params); err != nil {
			return fmt.Errorf("invalid spike pattern params: %w", err)
		}
		if params.BaseRPS <= 0 || params.SpikeRPS <= 0 || params.SpikeAtS < 0 || params.SpikeDurationS <= 0 {
			return fmt.Errorf("spike params must have positive rates/duration and spike_at_s >= 0")
		}
	case PatternBreakpoint:
		var params api.BreakpointParams
		if err := decodeStrict(p.Params, &params); err != nil {
			return fmt.Errorf("invalid breakpoint pattern params: %w", err)
		}
		if params.StartRPS <= 0 || params.StepRPS <= 0 || params.StepDurationS <= 0 || params.MaxRPS < params.StartRPS {
			return fmt.Errorf("breakpoint requires positive start_rps/step_rps/step_duration_s and max_rps >= start_rps")
		}
	default:
		return fmt.Errorf("unsupported pattern type %q", p.Type)
	}
	return nil
}

func decodeStrict(raw json.RawMessage, dst any) error {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return err
	}
	return nil
}
