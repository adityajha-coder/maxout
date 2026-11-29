// Package worker: HTTP requests against the target.
package worker

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"syscall"
	"time"

	"github.com/maxout/engine/pkg/api"
)

// ErrKind categorizes transport-level request failures.
type ErrKind string

const (
	ErrNone       ErrKind = ""
	ErrTimeout    ErrKind = "timeout"
	ErrConnection ErrKind = "connection"
	ErrDNS        ErrKind = "dns"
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
	target     api.TargetConfig
	body       []byte
	timeout    time.Duration
	transport  *http.Transport
	httpClient *http.Client
}

// NewClient creates a worker Client tuned for the configured concurrency cap.
func NewClient(target api.TargetConfig, maxConcurrency int) *Client {
	idlePool := max(100, maxConcurrency)
	dialer := &net.Dialer{
		Timeout:   5 * time.Second,
		KeepAlive: 30 * time.Second,
	}
	transport := &http.Transport{
		DialContext:           dialer.DialContext,
		MaxIdleConns:          idlePool,
		MaxIdleConnsPerHost:   idlePool,
		MaxConnsPerHost:       maxConcurrency,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ExpectContinueTimeout: 1 * time.Second,
	}

	timeout := time.Duration(target.TimeoutMS) * time.Millisecond
	return &Client{
		target:     target,
		body:       []byte(target.Body),
		timeout:    timeout,
		transport:  transport,
		httpClient: &http.Client{Transport: transport},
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
	reqCtx := ctx
	var cancel context.CancelFunc
	if c.timeout > 0 {
		reqCtx, cancel = context.WithTimeout(ctx, c.timeout)
		defer cancel()
	}

	var bodyReader io.Reader
	if len(c.body) > 0 {
		bodyReader = bytes.NewReader(c.body)
	}

	start := time.Now()
	req, err := http.NewRequestWithContext(reqCtx, c.target.Method, c.target.URL, bodyReader)
	if err != nil {
		return Result{
			Intended: intended,
			Start:    start,
			End:      time.Now(),
			ErrKind:  ErrOther,
		}
	}

	for k, v := range c.target.Headers {
		req.Header.Set(k, v)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return Result{
			Intended: intended,
			Start:    start,
			End:      time.Now(),
			ErrKind:  classifyError(err),
		}
	}

	_, _ = io.Copy(io.Discard, resp.Body)
	_ = resp.Body.Close()

	return Result{
		Intended: intended,
		Start:    start,
		End:      time.Now(),
		Status:   resp.StatusCode,
		ErrKind:  ErrNone,
	}
}

func classifyError(err error) ErrKind {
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
