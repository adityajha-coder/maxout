// Package server provides the authenticated HTTP and SSE API for the MaxOut engine.
package server

import (
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/maxout/engine/internal/runner"
	"github.com/maxout/engine/pkg/api"
)

const defaultKeepaliveInterval = 15 * time.Second

// Options configures the HTTP/SSE server.
type Options struct {
	Token             string
	Version           string
	KeepaliveInterval time.Duration
	Logger            *slog.Logger
}

// Server exposes the MaxOut engine HTTP and SSE endpoints via chi.
type Server struct {
	mgr               *runner.Manager
	opts              Options
	router            chi.Router
	keepaliveInterval time.Duration
}

// New constructs a Server wired to mgr with auth and CORS middleware.
func New(mgr *runner.Manager, opts Options) *Server {
	if opts.Version == "" {
		opts.Version = "0.1.0"
	}
	if opts.Logger == nil {
		opts.Logger = slog.New(slog.DiscardHandler)
	}
	keepalive := opts.KeepaliveInterval
	if keepalive <= 0 {
		keepalive = defaultKeepaliveInterval
	}

	s := &Server{
		mgr:               mgr,
		opts:              opts,
		keepaliveInterval: keepalive,
	}

	r := chi.NewRouter()
	r.Use(corsMiddleware)
	r.Use(authMiddleware(opts.Token))

	r.Get("/health", s.handleHealth)
	r.Post("/probe", s.handleProbe)
	r.Post("/runs", s.handleCreateRun)
	r.Get("/runs", s.handleListRuns)
	r.Get("/runs/{id}", s.handleGetRun)
	r.Patch("/runs/{id}", s.handleRenameRun)
	r.Delete("/runs/{id}", s.handleDeleteRun)
	r.Get("/runs/{id}/stream", s.handleStreamRun)

	s.router = r
	return s
}

// Handler returns the root http.Handler for serving or httptest usage.
func (s *Server) Handler() http.Handler {
	return s.router
}

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, api.HealthResponse{
		Status:  "ok",
		Version: s.opts.Version,
	})
}

func (s *Server) handleProbe(w http.ResponseWriter, r *http.Request) {
	var target api.TargetConfig
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&target); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", "invalid request body")
		return
	}
	result, err := s.mgr.Probe(r.Context(), target)
	if err != nil {
		writeError(w, http.StatusBadRequest, "invalid_target", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) handleCreateRun(w http.ResponseWriter, r *http.Request) {
	var cfg api.RunConfig
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&cfg); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", "invalid request body")
		return
	}

	id, err := s.mgr.Start(cfg)
	if err != nil {
		if errors.Is(err, runner.ErrRunConflict) {
			writeError(w, http.StatusConflict, "conflict", err.Error())
			return
		}
		writeError(w, http.StatusBadRequest, "invalid_config", err.Error())
		return
	}

	writeJSON(w, http.StatusCreated, api.CreateRunResponse{ID: id})
}

func (s *Server) handleListRuns(w http.ResponseWriter, _ *http.Request) {
	items, err := s.mgr.List()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "internal_error", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, items)
}

func (s *Server) handleGetRun(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	details, err := s.mgr.Get(id)
	if err != nil {
		if errors.Is(err, runner.ErrRunNotFound) {
			writeError(w, http.StatusNotFound, "not_found", "run not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "internal_error", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, details)
}

func (s *Server) handleRenameRun(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	var req api.RenameRunRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&req); err != nil {
		writeError(w, http.StatusBadRequest, "invalid_json", "invalid request body")
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		writeError(w, http.StatusBadRequest, "invalid_config", "name must not be empty")
		return
	}

	details, err := s.mgr.Rename(r.Context(), id, name)
	if err != nil {
		if errors.Is(err, runner.ErrRunNotFound) {
			writeError(w, http.StatusNotFound, "not_found", "run not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "internal_error", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, details)
}

func (s *Server) handleDeleteRun(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	stopped, err := s.mgr.StopOrDelete(r.Context(), id)
	if err != nil {
		if errors.Is(err, runner.ErrRunNotFound) {
			writeError(w, http.StatusNotFound, "not_found", "run not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "internal_error", err.Error())
		return
	}
	if stopped {
		writeJSON(w, http.StatusOK, map[string]string{"id": id, "status": string(api.StatusStopped)})
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleStreamRun(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	events, terminal, unsubscribe, err := s.mgr.Subscribe(id)
	if err != nil {
		if errors.Is(err, runner.ErrRunNotFound) {
			writeError(w, http.StatusNotFound, "not_found", "run not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "internal_error", err.Error())
		return
	}
	defer unsubscribe()

	flusher, ok := w.(http.Flusher)
	if !ok {
		writeError(w, http.StatusInternalServerError, "internal_error", "streaming unsupported")
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	flusher.Flush()

	if terminal != nil {
		_ = writeSSE(w, flusher, terminal.Event, terminal.Data)
		return
	}

	keepalive := time.NewTicker(s.keepaliveInterval)
	defer keepalive.Stop()

	for {
		select {
		case <-r.Context().Done():
			return
		case <-keepalive.C:
			if _, err := io.WriteString(w, ": keepalive\n\n"); err != nil {
				return
			}
			flusher.Flush()
		case ev, open := <-events:
			if !open {
				return
			}
			if err := writeSSE(w, flusher, ev.Event, ev.Data); err != nil {
				return
			}
			if ev.Event == "done" || ev.Event == "error" {
				return
			}
		}
	}
}

func writeSSE(w io.Writer, flusher http.Flusher, event string, data any) error {
	payload, err := json.Marshal(data)
	if err != nil {
		return err
	}
	if _, err := fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event, payload); err != nil {
		return err
	}
	flusher.Flush()
	return nil
}

func corsMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Access-Control-Allow-Origin", "*")
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PATCH, DELETE, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type, Accept")

		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func authMiddleware(token string) func(http.Handler) http.Handler {
	expected := []byte(token)
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if token == "" {
				writeError(w, http.StatusUnauthorized, "unauthorized", "missing server auth token")
				return
			}
			auth := r.Header.Get("Authorization")
			const prefix = "Bearer "
			if !strings.HasPrefix(auth, prefix) {
				writeError(w, http.StatusUnauthorized, "unauthorized", "missing bearer token")
				return
			}
			got := []byte(strings.TrimPrefix(auth, prefix))
			if subtle.ConstantTimeCompare(got, expected) != 1 {
				writeError(w, http.StatusUnauthorized, "unauthorized", "invalid bearer token")
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, status int, code, message string) {
	writeJSON(w, status, api.ErrorResponse{
		Error: api.ErrorDetail{
			Code:    code,
			Message: message,
		},
	})
}
