package api

import (
	"encoding/json"
	"time"
)

// RunStatus represents the lifecycle state of a load-test run.
type RunStatus string

const (
	StatusPending   RunStatus = "pending"
	StatusRunning   RunStatus = "running"
	StatusCompleted RunStatus = "completed"
	StatusStopped   RunStatus = "stopped"
	StatusFailed    RunStatus = "failed"
)

// TargetConfig describes the HTTP endpoint under test.
type TargetConfig struct {
	URL               string            `json:"url"`
	Method            string            `json:"method"`
	Headers           map[string]string `json:"headers,omitempty"`
	Body              string            `json:"body,omitempty"`
	TimeoutMS         int               `json:"timeout_ms"`
	FollowRedirects   *bool             `json:"follow_redirects,omitempty"`
	InsecureTLS       bool              `json:"insecure_tls,omitempty"`
	HTTP2             *bool             `json:"http2,omitempty"`
	DisableKeepAlives bool              `json:"disable_keepalives,omitempty"`
}

// PatternConfig selects a load pattern and its raw JSON parameters.
type PatternConfig struct {
	Type   string          `json:"type"`
	Params json.RawMessage `json:"params"`
}

// ConstantParams configures a fixed-rate load pattern.
type ConstantParams struct {
	RPS float64 `json:"rps"`
}

// RampParams configures a linear ramp load pattern.
type RampParams struct {
	StartRPS float64 `json:"start_rps"`
	EndRPS   float64 `json:"end_rps"`
}

// StepParams configures a stepped load pattern.
type StepParams struct {
	StartRPS      float64 `json:"start_rps"`
	StepRPS       float64 `json:"step_rps"`
	StepDurationS float64 `json:"step_duration_s"`
}

// SpikeParams configures a baseline-with-burst spike pattern.
type SpikeParams struct {
	BaseRPS        float64 `json:"base_rps"`
	SpikeRPS       float64 `json:"spike_rps"`
	SpikeAtS       float64 `json:"spike_at_s"`
	SpikeDurationS float64 `json:"spike_duration_s"`
}

// BreakpointParams configures an automatic breaking-point search pattern.
type BreakpointParams struct {
	StartRPS      float64 `json:"start_rps"`
	StepRPS       float64 `json:"step_rps"`
	StepDurationS float64 `json:"step_duration_s"`
	MaxRPS        float64 `json:"max_rps"`
}

// ThresholdsConfig defines acceptable latency and error-rate limits.
type ThresholdsConfig struct {
	P95MS        float64 `json:"p95_ms"`
	ErrorRatePct float64 `json:"error_rate_pct"`
}

// RunConfig is the payload accepted by POST /runs.
type RunConfig struct {
	Name                string            `json:"name"`
	Target              TargetConfig      `json:"target"`
	Pattern             PatternConfig     `json:"pattern"`
	DurationS           float64           `json:"duration_s"`
	WarmupS             float64           `json:"warmup_s,omitempty"`
	MaxConcurrency      int               `json:"max_concurrency"`
	Thresholds          *ThresholdsConfig `json:"thresholds,omitempty"`
	AbortOnErrorRatePct float64           `json:"abort_on_error_rate_pct,omitempty"`
}

// ProbeResult is returned by POST /probe after checking target connectivity with one request.
type ProbeResult struct {
	OK        bool    `json:"ok"`
	Status    int     `json:"status,omitempty"`
	LatencyMS float64 `json:"latency_ms"`
	Protocol  string  `json:"protocol,omitempty"`
	ErrKind   string  `json:"err_kind,omitempty"`
	Error     string  `json:"error,omitempty"`
}

// LatencyStats summarizes request latencies in milliseconds.
type LatencyStats struct {
	Min  float64 `json:"min"`
	Mean float64 `json:"mean"`
	P50  float64 `json:"p50"`
	P90  float64 `json:"p90"`
	P95  float64 `json:"p95"`
	P99  float64 `json:"p99"`
	Max  float64 `json:"max"`
}

// ErrorKinds breaks down failed requests by failure category.
type ErrorKinds struct {
	Timeout    int64 `json:"timeout"`
	Connection int64 `json:"connection"`
	DNS        int64 `json:"dns"`
	Other      int64 `json:"other"`
}

// Snapshot is an aggregated metrics sample emitted every ~500ms.
type Snapshot struct {
	TMS           int64         `json:"t_ms"`
	TargetRPS     float64       `json:"target_rps"`
	ActualRPS     float64       `json:"actual_rps"`
	ActiveWorkers int           `json:"active_workers"`
	Dropped       int64         `json:"dropped"`
	Total         int64         `json:"total"`
	Errors        int64         `json:"errors"`
	ErrorRatePct  float64       `json:"error_rate_pct"`
	LatencyMS     LatencyStats  `json:"latency_ms"`
	StatusCodes   map[int]int64 `json:"status_codes"`
	ErrorKinds    ErrorKinds    `json:"error_kinds"`
}

// StepEvent is emitted when a step or breakpoint run transitions to a new load level.
type StepEvent struct {
	Step      int     `json:"step"`
	TargetRPS float64 `json:"target_rps"`
}

// Breach records the threshold violation that stopped a breakpoint run.
type Breach struct {
	Reason string  `json:"reason"`
	AtRPS  float64 `json:"at_rps"`
	Value  float64 `json:"value"`
}

// StepResult summarizes observed performance for one discrete load step.
type StepResult struct {
	Step         int     `json:"step"`
	TargetRPS    float64 `json:"target_rps"`
	ActualRPS    float64 `json:"actual_rps"`
	Total        int64   `json:"total"`
	Errors       int64   `json:"errors"`
	Dropped      int64   `json:"dropped"`
	P95MS        float64 `json:"p95_ms"`
	ErrorRatePct float64 `json:"error_rate_pct"`
	Status       string  `json:"status"`
}

// Summary is the final report produced when a run finishes.
type Summary struct {
	RunID             string        `json:"run_id"`
	Status            RunStatus     `json:"status"`
	StartedAt         time.Time     `json:"started_at"`
	FinishedAt        time.Time     `json:"finished_at"`
	Total             int64         `json:"total"`
	Errors            int64         `json:"errors"`
	Dropped           int64         `json:"dropped"`
	AvgRPS            float64       `json:"avg_rps"`
	PeakRPS           float64       `json:"peak_rps,omitempty"`
	LatencyMS         LatencyStats  `json:"latency_ms"`
	StatusCodes       map[int]int64 `json:"status_codes"`
	ErrorKinds        ErrorKinds    `json:"error_kinds"`
	ThresholdsPassed  *bool         `json:"thresholds_passed,omitempty"`
	MaxSustainableRPS *float64      `json:"max_sustainable_rps,omitempty"`
	Breach            *Breach       `json:"breach,omitempty"`
	Steps             []StepResult  `json:"steps,omitempty"`
	Series            []Snapshot    `json:"series"`
}

// HealthResponse is returned by GET /health.
type HealthResponse struct {
	Status  string `json:"status"`
	Version string `json:"version"`
}

// ErrorDetail carries a machine-readable error code and message.
type ErrorDetail struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// ErrorResponse is the standard JSON error envelope.
type ErrorResponse struct {
	Error ErrorDetail `json:"error"`
}

// CreateRunResponse is returned by POST /runs on 201 Created.
type CreateRunResponse struct {
	ID string `json:"id"`
}

// RenameRunRequest is accepted by PATCH /runs/{id}.
type RenameRunRequest struct {
	Name string `json:"name"`
}

// RunListItem represents a run entry returned by GET /runs.
type RunListItem struct {
	ID         string     `json:"id"`
	Name       string     `json:"name"`
	Status     RunStatus  `json:"status"`
	TargetURL  string     `json:"target_url"`
	Pattern    string     `json:"pattern"`
	StartedAt  time.Time  `json:"started_at"`
	FinishedAt *time.Time `json:"finished_at,omitempty"`
	AvgRPS     float64    `json:"avg_rps,omitempty"`
	P95MS      float64    `json:"p95_ms,omitempty"`
}

// RunDetails is returned by GET /runs/{id}.
type RunDetails struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Status    RunStatus `json:"status"`
	Config    RunConfig `json:"config"`
	StartedAt time.Time `json:"started_at"`
	Summary   *Summary  `json:"summary,omitempty"`
	Error     string    `json:"error,omitempty"`
}
