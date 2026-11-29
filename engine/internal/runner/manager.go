package runner

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"sync"
	"time"

	"github.com/maxout/engine/internal/config"
	"github.com/maxout/engine/internal/pattern"
	"github.com/maxout/engine/pkg/api"
)

var (
	// ErrRunConflict indicates another run is currently active.
	ErrRunConflict = errors.New("a run is already active")
	// ErrRunNotFound indicates the requested run ID does not exist.
	ErrRunNotFound = errors.New("run not found")
)

// StreamEvent represents one server-sent event emitted by an active run.
type StreamEvent struct {
	Event string
	Data  any
}

// ManagerOptions configures run execution defaults and hooks for Manager.
type ManagerOptions struct {
	SnapshotInterval time.Duration
	DialContext      func(ctx context.Context, network, addr string) (net.Conn, error)
	Logger           *slog.Logger
}

type managedRun struct {
	id        string
	config    api.RunConfig
	status    api.RunStatus
	startedAt time.Time
	summary   *api.Summary
	errMsg    string
	cancel    context.CancelFunc
	doneCh    chan struct{}
	subs      map[chan StreamEvent]struct{}
	closed    bool
}

// Manager coordinates run lifecycles, single-active-run enforcement, and live event streams.
type Manager struct {
	mu       sync.Mutex
	runs     map[string]*managedRun
	order    []string
	activeID string
	opts     ManagerOptions
	baseCtx  context.Context
	cancel   context.CancelFunc
	wg       sync.WaitGroup
}

// NewManager creates a Manager backed by an internal lifecycle context.
func NewManager(opts ManagerOptions) *Manager {
	if opts.Logger == nil {
		opts.Logger = slog.New(slog.DiscardHandler)
	}
	baseCtx, cancel := context.WithCancel(context.Background())
	return &Manager{
		runs:    make(map[string]*managedRun),
		opts:    opts,
		baseCtx: baseCtx,
		cancel:  cancel,
	}
}

// Start validates cfg, enforces single-active-run, and launches the run asynchronously.
func (m *Manager) Start(cfg api.RunConfig) (string, error) {
	if err := config.Validate(&cfg); err != nil {
		return "", err
	}
	pat, err := pattern.FromConfig(cfg)
	if err != nil {
		return "", err
	}

	id := newRunID()
	runCtx, runCancel := context.WithCancel(m.baseCtx)

	m.mu.Lock()
	if m.activeID != "" {
		m.mu.Unlock()
		runCancel()
		return "", ErrRunConflict
	}

	mr := &managedRun{
		id:        id,
		config:    cfg,
		status:    api.StatusRunning,
		startedAt: time.Now().UTC(),
		cancel:    runCancel,
		doneCh:    make(chan struct{}),
		subs:      make(map[chan StreamEvent]struct{}),
	}
	m.runs[id] = mr
	m.order = append(m.order, id)
	m.activeID = id
	m.mu.Unlock()

	m.wg.Add(1)
	go m.execute(runCtx, mr, pat)

	return id, nil
}

func (m *Manager) execute(ctx context.Context, mr *managedRun, pat pattern.Pattern) {
	defer m.wg.Done()
	defer mr.cancel()

	summary, err := Run(ctx, mr.config, pat, Options{
		RunID:            mr.id,
		SnapshotInterval: m.opts.SnapshotInterval,
		DialContext:      m.opts.DialContext,
		OnSnapshot: func(s api.Snapshot) {
			m.broadcast(mr, StreamEvent{Event: "snapshot", Data: s})
		},
		OnStep: func(ev api.StepEvent) {
			m.broadcast(mr, StreamEvent{Event: "step", Data: ev})
		},
	})

	m.mu.Lock()
	if err != nil {
		mr.status = api.StatusFailed
		mr.errMsg = err.Error()
		m.opts.Logger.Error("run failed", "run_id", mr.id, "error", err)
	} else {
		mr.status = summary.Status
		mr.summary = &summary
	}
	if m.activeID == mr.id {
		m.activeID = ""
	}

	terminal := StreamEvent{Event: "done", Data: summary}
	if err != nil {
		terminal = StreamEvent{
			Event: "error",
			Data:  api.ErrorDetail{Code: "run_failed", Message: err.Error()},
		}
	}

	for ch := range mr.subs {
		// Ensure terminal event fits even if a slow client filled its buffer.
		select {
		case ch <- terminal:
		default:
			select {
			case <-ch:
			default:
			}
			select {
			case ch <- terminal:
			default:
			}
		}
		close(ch)
	}
	mr.subs = nil
	mr.closed = true
	close(mr.doneCh)
	m.mu.Unlock()
}

func (m *Manager) broadcast(mr *managedRun, ev StreamEvent) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if mr.closed {
		return
	}
	for ch := range mr.subs {
		select {
		case ch <- ev:
		default:
			// Drop sample for slow subscriber so load generation never stalls.
		}
	}
}

// Get returns full details for a run by ID.
func (m *Manager) Get(id string) (api.RunDetails, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	mr, ok := m.runs[id]
	if !ok {
		return api.RunDetails{}, ErrRunNotFound
	}
	details := api.RunDetails{
		ID:        mr.id,
		Name:      mr.config.Name,
		Status:    mr.status,
		Config:    mr.config,
		StartedAt: mr.startedAt,
		Error:     mr.errMsg,
	}
	if mr.summary != nil {
		s := *mr.summary
		details.Summary = &s
	}
	return details, nil
}

// List returns summary entries for all known runs, newest first.
func (m *Manager) List() []api.RunListItem {
	m.mu.Lock()
	defer m.mu.Unlock()

	items := make([]api.RunListItem, 0, len(m.order))
	for i := len(m.order) - 1; i >= 0; i-- {
		mr, ok := m.runs[m.order[i]]
		if !ok {
			continue
		}
		item := api.RunListItem{
			ID:        mr.id,
			Name:      mr.config.Name,
			Status:    mr.status,
			TargetURL: mr.config.Target.URL,
			Pattern:   mr.config.Pattern.Type,
			StartedAt: mr.startedAt,
		}
		if mr.summary != nil {
			fin := mr.summary.FinishedAt
			item.FinishedAt = &fin
			item.AvgRPS = mr.summary.AvgRPS
			item.P95MS = mr.summary.LatencyMS.P95
		}
		items = append(items, item)
	}
	return items
}

// StopOrDelete cancels an active run (waiting for completion) or deletes a finished run.
func (m *Manager) StopOrDelete(ctx context.Context, id string) (stopped bool, err error) {
	m.mu.Lock()
	mr, ok := m.runs[id]
	if !ok {
		m.mu.Unlock()
		return false, ErrRunNotFound
	}

	if mr.status == api.StatusPending || mr.status == api.StatusRunning {
		cancel := mr.cancel
		doneCh := mr.doneCh
		m.mu.Unlock()

		cancel()
		select {
		case <-doneCh:
			return true, nil
		case <-ctx.Done():
			return true, ctx.Err()
		}
	}

	delete(m.runs, id)
	for i, oid := range m.order {
		if oid == id {
			m.order = append(m.order[:i], m.order[i+1:]...)
			break
		}
	}
	m.mu.Unlock()
	return false, nil
}

// Subscribe attaches a listener to live SSE events for a run, or returns its terminal event if finished.
func (m *Manager) Subscribe(id string) (events <-chan StreamEvent, terminal *StreamEvent, unsubscribe func(), err error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	mr, ok := m.runs[id]
	if !ok {
		return nil, nil, nil, ErrRunNotFound
	}

	if mr.closed {
		if mr.status == api.StatusFailed {
			ev := StreamEvent{
				Event: "error",
				Data:  api.ErrorDetail{Code: "run_failed", Message: mr.errMsg},
			}
			return nil, &ev, func() {}, nil
		}
		var sum api.Summary
		if mr.summary != nil {
			sum = *mr.summary
		}
		ev := StreamEvent{Event: "done", Data: sum}
		return nil, &ev, func() {}, nil
	}

	ch := make(chan StreamEvent, 64)
	mr.subs[ch] = struct{}{}

	var once sync.Once
	unsub := func() {
		once.Do(func() {
			m.mu.Lock()
			defer m.mu.Unlock()
			if !mr.closed {
				if _, exists := mr.subs[ch]; exists {
					delete(mr.subs, ch)
					close(ch)
				}
			}
		})
	}
	return ch, nil, unsub, nil
}

// Shutdown cancels any active run and waits for all background goroutines to finish.
func (m *Manager) Shutdown(ctx context.Context) error {
	m.cancel()
	done := make(chan struct{})
	go func() {
		m.wg.Wait()
		close(done)
	}()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return fmt.Errorf("shutdown timed out: %w", ctx.Err())
	}
}

func newRunID() string {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fmt.Sprintf("run-%d", time.Now().UnixNano())
	}
	return hex.EncodeToString(b[:])
}
