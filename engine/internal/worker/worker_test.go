package worker

import (
	"context"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/maxout/engine/pkg/api"
)

// pipeListener serves net/http in-memory over net.Pipe without opening OS sockets.
type pipeListener struct {
	conns  chan net.Conn
	closed chan struct{}
	once   sync.Once
}

func newPipeListener() *pipeListener {
	return &pipeListener{
		conns:  make(chan net.Conn, 16),
		closed: make(chan struct{}),
	}
}

func (l *pipeListener) Accept() (net.Conn, error) {
	select {
	case c := <-l.conns:
		return c, nil
	case <-l.closed:
		return nil, net.ErrClosed
	}
}

func (l *pipeListener) Close() error {
	l.once.Do(func() { close(l.closed) })
	return nil
}

func (l *pipeListener) Addr() net.Addr {
	return pipeAddr{}
}

func (l *pipeListener) DialContext(_ context.Context, _, _ string) (net.Conn, error) {
	c1, c2 := net.Pipe()
	select {
	case l.conns <- c2:
		return c1, nil
	case <-l.closed:
		_ = c1.Close()
		_ = c2.Close()
		return nil, net.ErrClosed
	}
}

type pipeAddr struct{}

func (pipeAddr) Network() string { return "pipe" }
func (pipeAddr) String() string  { return "pipe" }

func TestClientExecute(t *testing.T) {
	ln := newPipeListener()
	defer func() { _ = ln.Close() }()

	var gotHeader string
	var gotBody string
	srv := &http.Server{
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			gotHeader = r.Header.Get("X-Test")
			b, _ := io.ReadAll(r.Body)
			gotBody = string(b)
			w.WriteHeader(http.StatusCreated)
			_, _ = w.Write([]byte("ok"))
		}),
	}
	go func() { _ = srv.Serve(ln) }()
	defer func() { _ = srv.Close() }()

	client := NewClient(api.TargetConfig{
		URL:       "http://pipe.local/items",
		Method:    http.MethodPost,
		Headers:   map[string]string{"X-Test": "abc"},
		Body:      `{"hello":"world"}`,
		TimeoutMS: 2000,
	}, 10)
	client.SetDialContext(ln.DialContext)
	defer client.Close()

	intended := time.Now()
	res := client.Execute(context.Background(), intended)
	if res.ErrKind != ErrNone {
		t.Fatalf("ErrKind = %q, want empty", res.ErrKind)
	}
	if res.Status != http.StatusCreated {
		t.Fatalf("Status = %d, want %d", res.Status, http.StatusCreated)
	}
	if gotHeader != "abc" || gotBody != `{"hello":"world"}` {
		t.Fatalf("unexpected header=%q body=%q", gotHeader, gotBody)
	}
}

func TestClientTimeout(t *testing.T) {
	ln := newPipeListener()
	defer func() { _ = ln.Close() }()

	srv := &http.Server{
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			select {
			case <-time.After(200 * time.Millisecond):
				w.WriteHeader(http.StatusOK)
			case <-r.Context().Done():
			}
		}),
	}
	go func() { _ = srv.Serve(ln) }()
	defer func() { _ = srv.Close() }()

	client := NewClient(api.TargetConfig{
		URL:       "http://pipe.local/slow",
		Method:    http.MethodGet,
		TimeoutMS: 25,
	}, 4)
	client.SetDialContext(ln.DialContext)
	defer client.Close()

	res := client.Execute(context.Background(), time.Now())
	if res.ErrKind != ErrTimeout {
		t.Fatalf("ErrKind = %q, want %q", res.ErrKind, ErrTimeout)
	}
}

func TestClientHostRedirectAndBodyTimeout(t *testing.T) {
	ln := newPipeListener()
	defer func() { _ = ln.Close() }()

	var gotHost string
	var gotUA string
	srv := &http.Server{
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/host":
				gotHost = r.Host
				gotUA = r.Header.Get("User-Agent")
				w.WriteHeader(http.StatusOK)
			case "/redirect":
				http.Redirect(w, r, "/host", http.StatusFound)
			case "/stalled-body":
				w.Header().Set("Content-Length", "1024")
				w.WriteHeader(http.StatusOK)
				_, _ = w.Write([]byte("part"))
				if f, ok := w.(http.Flusher); ok {
					f.Flush()
				}
				select {
				case <-time.After(200 * time.Millisecond):
				case <-r.Context().Done():
				}
			}
		}),
	}
	go func() { _ = srv.Serve(ln) }()
	defer func() { _ = srv.Close() }()

	noRedirect := false
	client := NewClient(api.TargetConfig{
		URL:             "http://pipe.local/host",
		Method:          http.MethodGet,
		Headers:         map[string]string{"Host": "api.prod.internal"},
		TimeoutMS:       40,
		FollowRedirects: &noRedirect,
	}, 4)
	client.SetDialContext(ln.DialContext)
	defer client.Close()

	res := client.Execute(context.Background(), time.Now())
	if res.ErrKind != ErrNone || res.Status != http.StatusOK {
		t.Fatalf("host test got err=%q status=%d", res.ErrKind, res.Status)
	}
	if gotHost != "api.prod.internal" {
		t.Fatalf("server saw Host=%q, want api.prod.internal", gotHost)
	}
	if gotUA != "MaxOut/0.1" {
		t.Fatalf("server saw User-Agent=%q, want MaxOut/0.1", gotUA)
	}

	client.target.URL = "http://pipe.local/redirect"
	redirRes := client.Execute(context.Background(), time.Now())
	if redirRes.ErrKind != ErrNone || redirRes.Status != http.StatusFound {
		t.Fatalf("redirect test got err=%q status=%d, want 302", redirRes.ErrKind, redirRes.Status)
	}

	client.target.URL = "http://pipe.local/stalled-body"
	bodyErrRes := client.Execute(context.Background(), time.Now())
	if bodyErrRes.ErrKind != ErrTimeout || bodyErrRes.Status != 0 {
		t.Fatalf("stalled-body got err=%q status=%d, want timeout and status 0", bodyErrRes.ErrKind, bodyErrRes.Status)
	}
}

func TestClientTemplatesAndProbe(t *testing.T) {
	ln := newPipeListener()
	defer func() { _ = ln.Close() }()

	var gotQuery string
	var gotHeader string
	var gotBody string
	srv := &http.Server{
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			gotQuery = r.URL.RawQuery
			gotHeader = r.Header.Get("X-Req-Seq")
			b, _ := io.ReadAll(r.Body)
			gotBody = string(b)
			w.WriteHeader(http.StatusOK)
		}),
	}
	go func() { _ = srv.Serve(ln) }()
	defer func() { _ = srv.Close() }()

	client := NewClient(api.TargetConfig{
		URL:       "http://pipe.local/items?n={{rand:10:20}}&ts={{timestamp}}",
		Method:    http.MethodPost,
		Headers:   map[string]string{"X-Req-Seq": "{{seq}}"},
		Body:      `{"id":"{{uuid}}"}`,
		TimeoutMS: 1000,
	}, 2)
	client.SetDialContext(ln.DialContext)
	defer client.Close()

	probe := client.Probe(context.Background())
	if !probe.OK || probe.Status != http.StatusOK || probe.Protocol == "" {
		t.Fatalf("unexpected probe result: %+v", probe)
	}
	if !strings.Contains(gotQuery, "n=") || !strings.Contains(gotQuery, "ts=") || strings.Contains(gotQuery, "{{") {
		t.Fatalf("expected expanded URL query, got %q", gotQuery)
	}
	if gotHeader != "1" {
		t.Fatalf("X-Req-Seq = %q, want 1", gotHeader)
	}
	if strings.Contains(gotBody, "{{uuid}}") || len(gotBody) < 40 {
		t.Fatalf("expected expanded uuid body, got %q", gotBody)
	}

	// Verify rand range bounds from query string.
	nStr := strings.TrimPrefix(strings.Split(gotQuery, "&")[0], "n=")
	nVal, err := strconv.Atoi(nStr)
	if err != nil || nVal < 10 || nVal > 20 {
		t.Fatalf("rand value = %q, want 10..20", nStr)
	}
}

func TestClientCancelClassifiesAsCanceled(t *testing.T) {
	ln := newPipeListener()
	defer func() { _ = ln.Close() }()

	started := make(chan struct{})
	srv := &http.Server{
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			close(started)
			<-r.Context().Done()
		}),
	}
	go func() { _ = srv.Serve(ln) }()
	defer func() { _ = srv.Close() }()

	client := NewClient(api.TargetConfig{
		URL:       "http://pipe.local/slow",
		Method:    http.MethodGet,
		TimeoutMS: 2000,
	}, 2)
	client.SetDialContext(ln.DialContext)
	defer client.Close()

	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		<-started
		cancel()
	}()

	res := client.Execute(ctx, time.Now())
	if res.ErrKind != ErrCanceled {
		t.Fatalf("ErrKind = %q, want %q", res.ErrKind, ErrCanceled)
	}
}
