// Command maxout-server runs the localhost HTTP/SSE engine server for MaxOut.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/maxout/engine/internal/runner"
	"github.com/maxout/engine/internal/server"
	"github.com/maxout/engine/internal/storage"
)

const version = "0.1.5"

func main() {
	var (
		port   = flag.Int("port", 0, "TCP port to bind on 127.0.0.1 (0 picks a free port)")
		token  = flag.String("token", "", "bearer token required on all requests")
		dbPath = flag.String("db", "", "SQLite database path (defaults to OS app-data dir)")
	)
	flag.Parse()

	logger := slog.New(slog.NewTextHandler(os.Stderr, nil))
	if *token == "" {
		logger.Error("--token is required")
		os.Exit(1)
	}

	resolvedDB := *dbPath
	if resolvedDB == "" {
		var err error
		resolvedDB, err = storage.DefaultDBPath()
		if err != nil {
			logger.Error("resolve default db path failed", "error", err)
			os.Exit(1)
		}
	}

	store, err := storage.Open(resolvedDB)
	if err != nil {
		logger.Error("open storage failed", "path", resolvedDB, "error", err)
		os.Exit(1)
	}
	defer func() {
		if err := store.Close(); err != nil {
			logger.Error("close storage failed", "error", err)
		}
	}()

	if err := store.MarkInterruptedFailed(context.Background()); err != nil {
		logger.Error("cleanup interrupted runs failed", "error", err)
		os.Exit(1)
	}

	ln, err := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", *port))
	if err != nil {
		logger.Error("listen failed", "error", err)
		os.Exit(1)
	}
	boundPort := ln.Addr().(*net.TCPAddr).Port

	mgr := runner.NewManager(runner.ManagerOptions{
		Store:  store,
		Logger: logger,
	})
	srv := server.New(mgr, server.Options{
		Token:   *token,
		Version: version,
		Logger:  logger,
	})

	httpSrv := &http.Server{
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 5 * time.Second,
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	go func() {
		if err := httpSrv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("server error", "error", err)
			stop()
		}
	}()

	// Emit the single-line ready handshake to stdout; all logs stay on stderr.
	readyLine, err := json.Marshal(struct {
		Event string `json:"event"`
		Port  int    `json:"port"`
	}{
		Event: "ready",
		Port:  boundPort,
	})
	if err != nil {
		logger.Error("marshal handshake failed", "error", err)
		os.Exit(1)
	}
	fmt.Println(string(readyLine))
	_ = os.Stdout.Sync()

	<-ctx.Done()
	logger.Info("shutting down")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := mgr.Shutdown(shutdownCtx); err != nil {
		logger.Error("run manager shutdown failed", "error", err)
	}
	if err := httpSrv.Shutdown(shutdownCtx); err != nil {
		logger.Error("http server shutdown failed", "error", err)
	}
}
