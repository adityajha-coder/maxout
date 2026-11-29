package config

import (
	"encoding/json"
	"testing"

	"github.com/maxout/engine/pkg/api"
)

func validBaseConfig() api.RunConfig {
	return api.RunConfig{
		Name: "test run",
		Target: api.TargetConfig{
			URL:       "http://127.0.0.1:8080/items",
			Method:    "get",
			TimeoutMS: 2000,
		},
		Pattern: api.PatternConfig{
			Type:   PatternConstant,
			Params: json.RawMessage(`{"rps":100}`),
		},
		DurationS:      10,
		MaxConcurrency: 100,
	}
}

func TestValidate(t *testing.T) {
	tests := []struct {
		name    string
		mutate  func(*api.RunConfig)
		wantErr bool
	}{
		{name: "valid constant", mutate: func(_ *api.RunConfig) {}},
		{
			name:   "defaults timeout when zero",
			mutate: func(c *api.RunConfig) { c.Target.TimeoutMS = 0 },
		},
		{
			name:    "missing url host",
			mutate:  func(c *api.RunConfig) { c.Target.URL = "http://" },
			wantErr: true,
		},
		{
			name:    "unsupported scheme",
			mutate:  func(c *api.RunConfig) { c.Target.URL = "ftp://localhost/file" },
			wantErr: true,
		},
		{
			name:    "invalid method",
			mutate:  func(c *api.RunConfig) { c.Target.Method = "TRACE" },
			wantErr: true,
		},
		{
			name:    "non-positive duration",
			mutate:  func(c *api.RunConfig) { c.DurationS = 0 },
			wantErr: true,
		},
		{
			name:    "concurrency too low",
			mutate:  func(c *api.RunConfig) { c.MaxConcurrency = 0 },
			wantErr: true,
		},
		{
			name:    "concurrency too high",
			mutate:  func(c *api.RunConfig) { c.MaxConcurrency = 100001 },
			wantErr: true,
		},
		{
			name:    "constant rps must be positive",
			mutate:  func(c *api.RunConfig) { c.Pattern.Params = json.RawMessage(`{"rps":0}`) },
			wantErr: true,
		},
		{
			name:    "unknown pattern type",
			mutate:  func(c *api.RunConfig) { c.Pattern.Type = "wave" },
			wantErr: true,
		},
		{
			name: "valid breakpoint",
			mutate: func(c *api.RunConfig) {
				c.Pattern = api.PatternConfig{
					Type:   PatternBreakpoint,
					Params: json.RawMessage(`{"start_rps":50,"step_rps":50,"step_duration_s":10,"max_rps":1000}`),
				}
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			cfg := validBaseConfig()
			tc.mutate(&cfg)
			err := Validate(&cfg)
			if (err != nil) != tc.wantErr {
				t.Fatalf("Validate() error = %v, wantErr = %v", err, tc.wantErr)
			}
			if !tc.wantErr && cfg.Target.TimeoutMS == 0 {
				t.Fatalf("expected TimeoutMS default to be applied")
			}
		})
	}
}

