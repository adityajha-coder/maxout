// Package worker: HTTP requests against the target.
package worker

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"io"
	"math"
	"math/rand/v2"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/google/uuid"

	"github.com/maxout/engine/pkg/api"
)

// ErrKind categorizes transport-level request failures.
type ErrKind string

const (
	ErrNone       ErrKind = ""
	ErrTimeout    ErrKind = "timeout"
	ErrConnection ErrKind = "connection"
	ErrDNS        ErrKind = "dns"
	ErrCanceled   ErrKind = "canceled"
	ErrOther      ErrKind = "other"
)

// Result captures the timing and outcome of a single HTTP request.
type Result struct {
	Intended time.Time
	Start    time.Time
	End      time.Time
	Status   int
	ErrKind  ErrKind
}

// Client sends HTTP requests using a single connection-reusing transport.
type Client struct {
	target          api.TargetConfig
	body            []byte
	timeout         time.Duration
	transport       *http.Transport
	httpClient      *http.Client
	urlTemplated    bool
	bodyTemplated   bool
	headerTemplated bool
	seq             atomic.Uint64
}

// NewClient creates a worker Client tuned for the configured concurrency cap.
func NewClient(target api.TargetConfig, maxConcurrency int) *Client {
	idlePool := max(100, maxConcurrency)
	http2Enabled := target.HTTP2 == nil || *target.HTTP2
	dialer := &net.Dialer{
		Timeout:   5 * time.Second,
		KeepAlive: 30 * time.Second,
	}
	transport := &http.Transport{
		DialContext:           dialer.DialContext,
		ForceAttemptHTTP2:     http2Enabled,
		DisableKeepAlives:     target.DisableKeepAlives,
		MaxIdleConns:          idlePool,
		MaxIdleConnsPerHost:   idlePool,
		MaxConnsPerHost:       maxConcurrency,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
	}
	if !http2Enabled {
		transport.TLSNextProto = make(map[string]func(authority string, c *tls.Conn) http.RoundTripper)
	}
	if target.InsecureTLS {
		transport.TLSClientConfig = &tls.Config{InsecureSkipVerify: true} //nolint:gosec // Explicit user opt-in for staging/dev self-signed TLS certs.
	}

	httpClient := &http.Client{Transport: transport}
	if target.FollowRedirects != nil && !*target.FollowRedirects {
		httpClient.CheckRedirect = func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		}
	}

	headerTemplated := false
	for _, v := range target.Headers {
		if strings.Contains(v, "{{") {
			headerTemplated = true
			break
		}
	}

	timeout := time.Duration(target.TimeoutMS) * time.Millisecond
	return &Client{
		target:          target,
		body:            []byte(target.Body),
		timeout:         timeout,
		transport:       transport,
		httpClient:      httpClient,
		urlTemplated:    strings.Contains(target.URL, "{{"),
		bodyTemplated:   strings.Contains(target.Body, "{{"),
		headerTemplated: headerTemplated,
	}
}

// Close releases idle connections held by the client transport.
func (c *Client) Close() {
	c.transport.CloseIdleConnections()
}

// SetDialContext overrides the transport dialer (intended for in-memory tests).
func (c *Client) SetDialContext(dial func(ctx context.Context, network, addr string) (net.Conn, error)) {
	c.transport.DialContext = dial
}

// Execute performs one HTTP request, drains and closes the body, and returns its Result.
func (c *Client) Execute(ctx context.Context, intended time.Time) Result {
	req, start, err := c.buildRequest(ctx)
	if err != nil {
		return Result{
			Intended: intended,
			Start:    start,
			End:      time.Now(),
			ErrKind:  ErrOther,
		}
	}

	reqCtx := req.Context()
	if c.timeout > 0 {
		var cancel context.CancelFunc
		reqCtx, cancel = context.WithTimeout(reqCtx, c.timeout)
		defer cancel()
		req = req.WithContext(reqCtx)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return Result{
			Intended: intended,
			Start:    start,
			End:      time.Now(),
			ErrKind:  classifyRequestError(ctx, err),
		}
	}

	_, copyErr := io.Copy(io.Discard, resp.Body)
	_ = resp.Body.Close()
	if copyErr != nil {
		return Result{
			Intended: intended,
			Start:    start,
			End:      time.Now(),
			ErrKind:  classifyRequestError(ctx, copyErr),
		}
	}

	return Result{
		Intended: intended,
		Start:    start,
		End:      time.Now(),
		Status:   resp.StatusCode,
		ErrKind:  ErrNone,
	}
}

// Probe performs a single pre-flight request and returns status, latency, protocol, and error details.
func (c *Client) Probe(ctx context.Context) api.ProbeResult {
	req, start, err := c.buildRequest(ctx)
	if err != nil {
		return api.ProbeResult{
			OK:        false,
			LatencyMS: round2MS(time.Since(start)),
			ErrKind:   string(ErrOther),
			Error:     err.Error(),
		}
	}

	if c.timeout > 0 {
		var cancel context.CancelFunc
		reqCtx, cancel := context.WithTimeout(req.Context(), c.timeout)
		defer cancel()
		req = req.WithContext(reqCtx)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return api.ProbeResult{
			OK:        false,
			LatencyMS: round2MS(time.Since(start)),
			ErrKind:   string(classifyRequestError(ctx, err)),
			Error:     err.Error(),
		}
	}

	_, copyErr := io.Copy(io.Discard, resp.Body)
	_ = resp.Body.Close()
	if copyErr != nil {
		return api.ProbeResult{
			OK:        false,
			Status:    resp.StatusCode,
			LatencyMS: round2MS(time.Since(start)),
			Protocol:  resp.Proto,
			ErrKind:   string(classifyRequestError(ctx, copyErr)),
			Error:     copyErr.Error(),
		}
	}

	return api.ProbeResult{
		OK:        resp.StatusCode < 400,
		Status:    resp.StatusCode,
		LatencyMS: round2MS(time.Since(start)),
		Protocol:  resp.Proto,
	}
}

func (c *Client) buildRequest(ctx context.Context) (*http.Request, time.Time, error) {
	seq := c.seq.Add(1)
	now := time.Now()

	targetURL := c.target.URL
	if c.urlTemplated {
		targetURL = expandTemplate(targetURL, seq, now)
	}

	var bodyReader io.Reader
	if c.bodyTemplated {
		expanded := expandTemplate(c.target.Body, seq, now)
		if len(expanded) > 0 {
			bodyReader = strings.NewReader(expanded)
		}
	} else if len(c.body) > 0 {
		bodyReader = bytes.NewReader(c.body)
	}

	start := time.Now()
	req, err := http.NewRequestWithContext(ctx, c.target.Method, targetURL, bodyReader)
	if err != nil {
		return nil, start, err
	}

	for k, v := range c.target.Headers {
		if c.headerTemplated && strings.Contains(v, "{{") {
			v = expandTemplate(v, seq, now)
		}
		if strings.EqualFold(k, "Host") {
			req.Host = v
			continue
		}
		req.Header.Set(k, v)
	}
	if req.Header.Get("User-Agent") == "" {
		req.Header.Set("User-Agent", "MaxOut/0.1")
	}

	return req, start, nil
}

func expandTemplate(input string, seq uint64, now time.Time) string {
	var b strings.Builder
	b.Grow(len(input))

	for i := 0; i < len(input); {
		rel := strings.Index(input[i:], "{{")
		if rel < 0 {
			b.WriteString(input[i:])
			break
		}
		b.WriteString(input[i : i+rel])
		start := i + rel + 2
		endRel := strings.Index(input[start:], "}}")
		if endRel < 0 {
			b.WriteString(input[i+rel:])
			break
		}
		token := strings.TrimSpace(input[start : start+endRel])
		if val, ok := evalTemplateToken(token, seq, now); ok {
			b.WriteString(val)
		} else {
			b.WriteString(input[i+rel : start+endRel+2])
		}
		i = start + endRel + 2
	}
	return b.String()
}

func evalTemplateToken(token string, seq uint64, now time.Time) (string, bool) {
	switch token {
	case "uuid":
		return uuid.NewString(), true
	case "seq":
		return strconv.FormatUint(seq, 10), true
	case "timestamp":
		return strconv.FormatInt(now.UnixMilli(), 10), true
	}
	if strings.HasPrefix(token, "rand:") {
		parts := strings.Split(strings.TrimPrefix(token, "rand:"), ":")
		if len(parts) == 2 {
			minVal, err1 := strconv.ParseInt(strings.TrimSpace(parts[0]), 10, 64)
			maxVal, err2 := strconv.ParseInt(strings.TrimSpace(parts[1]), 10, 64)
			if err1 == nil && err2 == nil && maxVal >= minVal {
				span := maxVal - minVal + 1
				if span > 0 {
					return strconv.FormatInt(minVal+rand.Int64N(span), 10), true //nolint:gosec // Non-cryptographic load test payload randomness.
				}
			}
		}
	}
	return "", false
}

func round2MS(d time.Duration) float64 {
	return math.Round(float64(d.Microseconds())/10.0) / 100.0
}

func classifyRequestError(ctx context.Context, err error) ErrKind {
	if errors.Is(ctx.Err(), context.Canceled) {
		return ErrCanceled
	}
	return classifyError(err)
}

func classifyError(err error) ErrKind {
	if errors.Is(err, context.Canceled) {
		return ErrCanceled
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return ErrTimeout
	}
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return ErrTimeout
	}
	var dnsErr *net.DNSError
	if errors.As(err, &dnsErr) {
		return ErrDNS
	}
	var opErr *net.OpError
	if errors.As(err, &opErr) || errors.Is(err, syscall.ECONNREFUSED) || errors.Is(err, io.EOF) {
		return ErrConnection
	}
	return ErrOther
}
