package server

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/maxout/engine/internal/runner"
	"github.com/maxout/engine/internal/storage"
	"github.com/maxout/engine/pkg/api"
)

type pipeListener struct {
	conns  chan net.Conn
	closed chan struct{}
	once   sync.Once
}

func newPipeListener() *pipeListener {
	return &pipeListener{
		conns:  make(chan net.Conn, 64),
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

func (l *pipeListener) Addr() net.Addr { return pipeAddr{} }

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

// streamRecorder streams SSE writes into an io.Pipe so tests read live events without TCP sockets.
type streamRecorder struct {
	header     http.Header
	statusCode int
	pw         *io.PipeWriter
}

func newStreamRecorder() (*streamRecorder, *io.PipeReader) {
	pr, pw := io.Pipe()
	return &streamRecorder{
		header: make(http.Header),
		pw:     pw,
	}, pr
}

func (sr *streamRecorder) Header() http.Header { return sr.header }

func (sr *streamRecorder) WriteHeader(code int) {
	sr.statusCode = code
}

func (sr *streamRecorder) Write(p []byte) (int, error) {
	return sr.pw.Write(p)
}

func (sr *streamRecorder) Flush() {}

func (sr *streamRecorder) Close() {
	_ = sr.pw.Close()
}

func newTestTarget(t *testing.T, latency time.Duration) *pipeListener {
	t.Helper()
	ln := newPipeListener()
	srv := &http.Server{
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if latency > 0 {
				timer := time.NewTimer(latency)
				select {
				case <-timer.C:
				case <-r.Context().Done():
					timer.Stop()
					return
				}
			}
			w.WriteHeader(http.StatusOK)
		}),
	}
	go func() { _ = srv.Serve(ln) }()
	t.Cleanup(func() {
		_ = srv.Close()
		_ = ln.Close()
	})
	return ln
}

func doReq(h http.Handler, method, path, token string, body any) *httptest.ResponseRecorder {
	var rdr io.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rdr = bytes.NewReader(b)
	}
	req := httptest.NewRequest(method, path, rdr)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestAuthAndHealth(t *testing.T) {
	mgr := runner.NewManager(runner.ManagerOptions{})
	defer func() { _ = mgr.Shutdown(context.Background()) }()

	srv := New(mgr, Options{Token: "secret-token", Version: "1.2.3"})
	h := srv.Handler()

	// Unauthenticated request -> 401.
	rec := doReq(h, http.MethodGet, "/health", "", nil)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("missing token status = %d, want 401", rec.Code)
	}
	var errResp api.ErrorResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &errResp); err != nil || errResp.Error.Code != "unauthorized" {
		t.Fatalf("unexpected 401 body: %s", rec.Body.String())
	}

	// Wrong token -> 401.
	rec = doReq(h, http.MethodGet, "/health", "wrong", nil)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("wrong token status = %d, want 401", rec.Code)
	}

	// CORS preflight succeeds without auth.
	rec = doReq(h, http.MethodOptions, "/health", "", nil)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("OPTIONS status = %d, want 204", rec.Code)
	}

	// Valid token -> 200.
	rec = doReq(h, http.MethodGet, "/health", "secret-token", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("health status = %d, want 200", rec.Code)
	}
	var health api.HealthResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &health); err != nil {
		t.Fatalf("decode health: %v", err)
	}
	if health.Status != "ok" || health.Version != "1.2.3" {
		t.Fatalf("unexpected health: %+v", health)
	}
}

func TestCreateRunValidationAndConflict(t *testing.T) {
	ln := newTestTarget(t, 20*time.Millisecond)
	mgr := runner.NewManager(runner.ManagerOptions{
		SnapshotInterval: 50 * time.Millisecond,
		DialContext:      ln.DialContext,
	})
	defer func() { _ = mgr.Shutdown(context.Background()) }()

	h := New(mgr, Options{Token: "tok"}).Handler()

	// Invalid config -> 400.
	rec := doReq(h, http.MethodPost, "/runs", "tok", map[string]any{"name": "bad"})
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid config status = %d, want 400", rec.Code)
	}

	// Start valid run -> 201.
	cfg := api.RunConfig{
		Name: "run-1",
		Target: api.TargetConfig{
			URL:       "http://pipe.local/items",
			Method:    http.MethodGet,
			TimeoutMS: 2000,
		},
		Pattern: api.PatternConfig{
			Type:   "constant",
			Params: json.RawMessage(`{"rps":20}`),
		},
		DurationS:      2,
		MaxConcurrency: 10,
	}
	rec = doReq(h, http.MethodPost, "/runs", "tok", cfg)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create run status = %d, want 201: %s", rec.Code, rec.Body.String())
	}
	var created api.CreateRunResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil || created.ID == "" {
		t.Fatalf("unexpected create response: %s", rec.Body.String())
	}

	// Second concurrent run -> 409 conflict.
	rec2 := doReq(h, http.MethodPost, "/runs", "tok", cfg)
	if rec2.Code != http.StatusConflict {
		t.Fatalf("second run status = %d, want 409: %s", rec2.Code, rec2.Body.String())
	}

	// Stop the active run via DELETE -> 200 stopped.
	delRec := doReq(h, http.MethodDelete, "/runs/"+created.ID, "tok", nil)
	if delRec.Code != http.StatusOK {
		t.Fatalf("DELETE active run status = %d, want 200: %s", delRec.Code, delRec.Body.String())
	}

	// Verify GET /runs/{id} reports stopped.
	getRec := doReq(h, http.MethodGet, "/runs/"+created.ID, "tok", nil)
	if getRec.Code != http.StatusOK {
		t.Fatalf("GET run status = %d, want 200", getRec.Code)
	}
	var details api.RunDetails
	if err := json.Unmarshal(getRec.Body.Bytes(), &details); err != nil {
		t.Fatalf("decode run details: %v", err)
	}
	if details.Status != api.StatusStopped {
		t.Fatalf("status = %q, want %q", details.Status, api.StatusStopped)
	}

	// Delete finished run -> 204, then GET -> 404.
	delRec2 := doReq(h, http.MethodDelete, "/runs/"+created.ID, "tok", nil)
	if delRec2.Code != http.StatusNoContent {
		t.Fatalf("DELETE finished run status = %d, want 204", delRec2.Code)
	}
	if getAfter := doReq(h, http.MethodGet, "/runs/"+created.ID, "tok", nil); getAfter.Code != http.StatusNotFound {
		t.Fatalf("GET deleted run status = %d, want 404", getAfter.Code)
	}
}

func TestStreamRunEventsAndDisconnect(t *testing.T) {
	ln := newTestTarget(t, 0)
	mgr := runner.NewManager(runner.ManagerOptions{
		SnapshotInterval: 60 * time.Millisecond,
		DialContext:      ln.DialContext,
	})
	defer func() { _ = mgr.Shutdown(context.Background()) }()

	h := New(mgr, Options{
		Token:             "tok",
		KeepaliveInterval: 35 * time.Millisecond,
	}).Handler()

	cfg := api.RunConfig{
		Name: "stream-step",
		Target: api.TargetConfig{
			URL:       "http://pipe.local/items",
			Method:    http.MethodGet,
			TimeoutMS: 2000,
		},
		Pattern: api.PatternConfig{
			Type:   "step",
			Params: json.RawMessage(`{"start_rps":20,"step_rps":20,"step_duration_s":0.15}`),
		},
		DurationS:      0.35,
		MaxConcurrency: 20,
	}

	rec := doReq(h, http.MethodPost, "/runs", "tok", cfg)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create status = %d, want 201", rec.Code)
	}
	var created api.CreateRunResponse
	_ = json.Unmarshal(rec.Body.Bytes(), &created)

	sr, pr := newStreamRecorder()
	req := httptest.NewRequest(http.MethodGet, "/runs/"+created.ID+"/stream", nil)
	req.Header.Set("Authorization", "Bearer tok")

	go func() {
		defer sr.Close()
		h.ServeHTTP(sr, req)
	}()

	var sawSnapshot, sawStep, sawKeepalive, sawDone bool
	scanner := bufio.NewScanner(pr)
	currentEvent := ""
	for scanner.Scan() {
		line := scanner.Text()
		if line == ": keepalive" {
			sawKeepalive = true
		} else if strings.HasPrefix(line, "event: ") {
			currentEvent = strings.TrimPrefix(line, "event: ")
		} else if strings.HasPrefix(line, "data: ") {
			switch currentEvent {
			case "snapshot":
				sawSnapshot = true
			case "step":
				sawStep = true
			case "done":
				sawDone = true
			}
		}
	}
	if err := scanner.Err(); err != nil {
		t.Fatalf("scanner error: %v", err)
	}
	_ = pr.Close()

	if !sawSnapshot || !sawStep || !sawKeepalive || !sawDone {
		t.Fatalf("missing SSE events: snapshot=%v step=%v keepalive=%v done=%v", sawSnapshot, sawStep, sawKeepalive, sawDone)
	}

	// Now test client disconnect does NOT stop an active run.
	cfg2 := cfg
	cfg2.DurationS = 0.4
	rec2 := doReq(h, http.MethodPost, "/runs", "tok", cfg2)
	if rec2.Code != http.StatusCreated {
		t.Fatalf("create run2 status = %d, want 201", rec2.Code)
	}
	var created2 api.CreateRunResponse
	_ = json.Unmarshal(rec2.Body.Bytes(), &created2)

	sr2, pr2 := newStreamRecorder()
	streamCtx, cancelStream := context.WithCancel(context.Background())
	req2 := httptest.NewRequest(http.MethodGet, "/runs/"+created2.ID+"/stream", nil).WithContext(streamCtx)
	req2.Header.Set("Authorization", "Bearer tok")

	streamDone := make(chan struct{})
	go func() {
		defer close(streamDone)
		defer sr2.Close()
		h.ServeHTTP(sr2, req2)
	}()

	// Disconnect SSE client early.
	time.Sleep(80 * time.Millisecond)
	cancelStream()
	_ = pr2.Close()
	<-streamDone

	// Wait for the run to complete on its own.
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		getRec := doReq(h, http.MethodGet, "/runs/"+created2.ID, "tok", nil)
		var d api.RunDetails
		_ = json.Unmarshal(getRec.Body.Bytes(), &d)
		if d.Status == api.StatusCompleted {
			return
		}
		if d.Status == api.StatusStopped || d.Status == api.StatusFailed {
			t.Fatalf("run2 ended with status %q after client disconnect, want completed", d.Status)
		}
		time.Sleep(30 * time.Millisecond)
	}
	t.Fatal("run2 did not complete after SSE client disconnect")
}

func TestPersistedRunsAcrossRestart(t *testing.T) {
	ln := newTestTarget(t, 0)
	dbPath := t.TempDir() + "/history.db"
	store, err := storage.Open(dbPath)
	if err != nil {
		t.Fatalf("storage.Open() error = %v", err)
	}

	mgr := runner.NewManager(runner.ManagerOptions{
		SnapshotInterval: 50 * time.Millisecond,
		DialContext:      ln.DialContext,
		Store:            store,
	})
	h := New(mgr, Options{Token: "tok"}).Handler()

	cfg := api.RunConfig{
		Name: "persisted-run",
		Target: api.TargetConfig{
			URL:       "http://pipe.local/items",
			Method:    http.MethodGet,
			TimeoutMS: 2000,
		},
		Pattern: api.PatternConfig{
			Type:   "constant",
			Params: json.RawMessage(`{"rps":25}`),
		},
		DurationS:      0.2,
		MaxConcurrency: 10,
	}

	rec := doReq(h, http.MethodPost, "/runs", "tok", cfg)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create status = %d, want 201", rec.Code)
	}
	var created api.CreateRunResponse
	_ = json.Unmarshal(rec.Body.Bytes(), &created)

	// Wait for completion.
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		r := doReq(h, http.MethodGet, "/runs/"+created.ID, "tok", nil)
		var d api.RunDetails
		_ = json.Unmarshal(r.Body.Bytes(), &d)
		if d.Status == api.StatusCompleted {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}

	// Simulate server restart: new Manager backed by the same SQLite database.
	_ = mgr.Shutdown(context.Background())
	_ = store.Close()

	store2, err := storage.Open(dbPath)
	if err != nil {
		t.Fatalf("reopen storage: %v", err)
	}
	defer func() { _ = store2.Close() }()

	// Verify GET /runs after restart, then rename and delete persisted run.
	mgr2 := runner.NewManager(runner.ManagerOptions{Store: store2})
	defer func() { _ = mgr2.Shutdown(context.Background()) }()
	h2 := New(mgr2, Options{Token: "tok"}).Handler()

	patchEmpty := doReq(h2, http.MethodPatch, "/runs/"+created.ID, "tok", api.RenameRunRequest{Name: "   "})
	if patchEmpty.Code != http.StatusBadRequest {
		t.Fatalf("PATCH empty name status = %d, want 400", patchEmpty.Code)
	}

	patchRec := doReq(h2, http.MethodPatch, "/runs/"+created.ID, "tok", api.RenameRunRequest{Name: "  Checkout Burst  "})
	if patchRec.Code != http.StatusOK {
		t.Fatalf("PATCH /runs/{id} status = %d, want 200: %s", patchRec.Code, patchRec.Body.String())
	}
	var renamed api.RunDetails
	if err := json.Unmarshal(patchRec.Body.Bytes(), &renamed); err != nil {
		t.Fatalf("decode renamed details: %v", err)
	}
	if renamed.Name != "Checkout Burst" || renamed.Config.Name != "Checkout Burst" {
		t.Fatalf("expected renamed run details, got name=%q config.name=%q", renamed.Name, renamed.Config.Name)
	}

	listRec := doReq(h2, http.MethodGet, "/runs", "tok", nil)
	if listRec.Code != http.StatusOK {
		t.Fatalf("GET /runs after restart status = %d, want 200", listRec.Code)
	}
	var list []api.RunListItem
	if err := json.Unmarshal(listRec.Body.Bytes(), &list); err != nil {
		t.Fatalf("decode list: %v", err)
	}
	if len(list) != 1 || list[0].ID != created.ID || list[0].Status != api.StatusCompleted || list[0].Name != "Checkout Burst" {
		t.Fatalf("expected renamed persisted run in list, got %+v", list)
	}

	// Delete persisted run after restart.
	delRec := doReq(h2, http.MethodDelete, "/runs/"+created.ID, "tok", nil)
	if delRec.Code != http.StatusNoContent {
		t.Fatalf("DELETE persisted run status = %d, want 204", delRec.Code)
	}
}

func TestProbeEndpoint(t *testing.T) {
	ln := newTestTarget(t, 0)
	mgr := runner.NewManager(runner.ManagerOptions{
		DialContext: ln.DialContext,
	})
	defer func() { _ = mgr.Shutdown(context.Background()) }()

	h := New(mgr, Options{Token: "tok"}).Handler()

	rec := doReq(h, http.MethodPost, "/probe", "tok", api.TargetConfig{
		URL:    "http://pipe.local/health",
		Method: http.MethodGet,
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("POST /probe status = %d, want 200: %s", rec.Code, rec.Body.String())
	}
	var res api.ProbeResult
	if err := json.Unmarshal(rec.Body.Bytes(), &res); err != nil {
		t.Fatalf("decode probe: %v", err)
	}
	if !res.OK || res.Status != http.StatusOK {
		t.Fatalf("unexpected probe result: %+v", res)
	}

	badRec := doReq(h, http.MethodPost, "/probe", "tok", api.TargetConfig{
		URL:    "ftp://pipe.local/health",
		Method: http.MethodGet,
	})
	if badRec.Code != http.StatusBadRequest {
		t.Fatalf("invalid probe target status = %d, want 400", badRec.Code)
	}
}
