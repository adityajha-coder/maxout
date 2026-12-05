// Package storage persists run configs and summaries in a pure-Go SQLite database.
package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite"

	"github.com/maxout/engine/pkg/api"
)

const migrationV1 = `
CREATE TABLE IF NOT EXISTS runs (
	id           TEXT PRIMARY KEY,
	name         TEXT NOT NULL,
	status       TEXT NOT NULL,
	target_url   TEXT NOT NULL,
	pattern      TEXT NOT NULL,
	config_json  TEXT NOT NULL,
	started_at   TEXT NOT NULL,
	finished_at  TEXT,
	avg_rps      REAL NOT NULL DEFAULT 0,
	p95_ms       REAL NOT NULL DEFAULT 0,
	summary_json TEXT,
	error_msg    TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS idx_runs_started_at ON runs(started_at DESC);
`

// SQLiteStore persists run history in SQLite.
type SQLiteStore struct {
	db *sql.DB
}

// DefaultDBPath returns the OS app-data SQLite path for MaxOut.
func DefaultDBPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", fmt.Errorf("resolve user config dir: %w", err)
	}
	return filepath.Join(dir, "MaxOut", "maxout.db"), nil
}

// Open opens (or creates) the SQLite database at dbPath and applies pending migrations.
func Open(dbPath string) (*SQLiteStore, error) {
	if dbPath == "" {
		return nil, fmt.Errorf("dbPath must not be empty")
	}
	if dbPath != ":memory:" {
		if err := os.MkdirAll(filepath.Dir(dbPath), 0o755); err != nil {
			return nil, fmt.Errorf("create db dir: %w", err)
		}
	}

	db, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}
	// Single connection avoids SQLITE_BUSY under concurrent writes.
	db.SetMaxOpenConns(1)

	if err := configurePragmas(db, dbPath != ":memory:"); err != nil {
		_ = db.Close()
		return nil, err
	}

	store := &SQLiteStore{db: db}
	if err := store.migrate(); err != nil {
		_ = db.Close()
		return nil, err
	}
	return store, nil
}

func configurePragmas(db *sql.DB, enableWAL bool) error {
	if _, err := db.Exec(`PRAGMA busy_timeout = 5000;`); err != nil {
		return fmt.Errorf("set busy_timeout: %w", err)
	}
	if enableWAL {
		if _, err := db.Exec(`PRAGMA journal_mode = WAL;`); err != nil {
			return fmt.Errorf("set journal_mode: %w", err)
		}
	}
	return nil
}

func (s *SQLiteStore) migrate() error {
	if _, err := s.db.Exec(`CREATE TABLE IF NOT EXISTS schema_migrations (version INTEGER PRIMARY KEY);`); err != nil {
		return fmt.Errorf("create schema_migrations: %w", err)
	}

	var applied int
	err := s.db.QueryRow(`SELECT COUNT(*) FROM schema_migrations WHERE version = 1;`).Scan(&applied)
	if err != nil {
		return fmt.Errorf("check migration v1: %w", err)
	}
	if applied > 0 {
		return nil
	}

	tx, err := s.db.Begin()
	if err != nil {
		return fmt.Errorf("begin migration tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.Exec(migrationV1); err != nil {
		return fmt.Errorf("apply migration v1: %w", err)
	}
	if _, err := tx.Exec(`INSERT INTO schema_migrations (version) VALUES (1);`); err != nil {
		return fmt.Errorf("record migration v1: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit migration v1: %w", err)
	}
	return nil
}

// Close closes the underlying database handle.
func (s *SQLiteStore) Close() error {
	return s.db.Close()
}

// MarkInterruptedFailed marks any leftover active runs from a previous crash as failed.
func (s *SQLiteStore) MarkInterruptedFailed(ctx context.Context) error {
	_, err := s.db.ExecContext(ctx,
		`UPDATE runs SET status = ?, error_msg = ? WHERE status IN (?, ?);`,
		string(api.StatusFailed),
		"interrupted by engine shutdown",
		string(api.StatusPending),
		string(api.StatusRunning),
	)
	if err != nil {
		return fmt.Errorf("mark interrupted runs failed: %w", err)
	}
	return nil
}

// SaveRun inserts or updates a run's metadata, config (with sensitive headers masked), and optional summary.
func (s *SQLiteStore) SaveRun(ctx context.Context, run api.RunDetails) error {
	persistedCfg := redactConfigSecrets(run.Config)
	cfgJSON, err := json.Marshal(persistedCfg)
	if err != nil {
		return fmt.Errorf("marshal run config: %w", err)
	}

	var (
		finishedAt sql.NullString
		summaryStr sql.NullString
		avgRPS     float64
		p95MS      float64
	)
	if run.Summary != nil {
		b, err := json.Marshal(run.Summary)
		if err != nil {
			return fmt.Errorf("marshal run summary: %w", err)
		}
		summaryStr = sql.NullString{String: string(b), Valid: true}
		finishedAt = sql.NullString{String: run.Summary.FinishedAt.UTC().Format(time.RFC3339Nano), Valid: true}
		avgRPS = run.Summary.AvgRPS
		p95MS = run.Summary.LatencyMS.P95
	}

	_, err = s.db.ExecContext(ctx, `
		INSERT INTO runs (
			id, name, status, target_url, pattern, config_json,
			started_at, finished_at, avg_rps, p95_ms, summary_json, error_msg
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			name         = excluded.name,
			status       = excluded.status,
			target_url   = excluded.target_url,
			pattern      = excluded.pattern,
			config_json  = excluded.config_json,
			started_at   = excluded.started_at,
			finished_at  = excluded.finished_at,
			avg_rps      = excluded.avg_rps,
			p95_ms       = excluded.p95_ms,
			summary_json = excluded.summary_json,
			error_msg    = excluded.error_msg;`,
		run.ID,
		run.Name,
		string(run.Status),
		run.Config.Target.URL,
		run.Config.Pattern.Type,
		string(cfgJSON),
		run.StartedAt.UTC().Format(time.RFC3339Nano),
		finishedAt,
		avgRPS,
		p95MS,
		summaryStr,
		run.Error,
	)
	if err != nil {
		return fmt.Errorf("save run %q: %w", run.ID, err)
	}
	return nil
}

// GetRun retrieves full details for a persisted run by ID.
func (s *SQLiteStore) GetRun(ctx context.Context, id string) (api.RunDetails, bool, error) {
	var (
		details    api.RunDetails
		status     string
		cfgJSON    string
		startedStr string
		summaryStr sql.NullString
	)
	err := s.db.QueryRowContext(ctx, `
		SELECT id, name, status, config_json, started_at, summary_json, error_msg
		FROM runs
		WHERE id = ?;`, id,
	).Scan(&details.ID, &details.Name, &status, &cfgJSON, &startedStr, &summaryStr, &details.Error)
	if errors.Is(err, sql.ErrNoRows) {
		return api.RunDetails{}, false, nil
	}
	if err != nil {
		return api.RunDetails{}, false, fmt.Errorf("query run %q: %w", id, err)
	}

	details.Status = api.RunStatus(status)
	if t, err := time.Parse(time.RFC3339Nano, startedStr); err == nil {
		details.StartedAt = t
	}
	if err := json.Unmarshal([]byte(cfgJSON), &details.Config); err != nil {
		return api.RunDetails{}, false, fmt.Errorf("unmarshal run config %q: %w", id, err)
	}
	if summaryStr.Valid && summaryStr.String != "" {
		var sum api.Summary
		if err := json.Unmarshal([]byte(summaryStr.String), &sum); err != nil {
			return api.RunDetails{}, false, fmt.Errorf("unmarshal run summary %q: %w", id, err)
		}
		if sum.Series == nil {
			sum.Series = []api.Snapshot{}
		}
		details.Summary = &sum
	}
	return details, true, nil
}

// ListRuns returns summary metadata for all persisted runs ordered newest first.
func (s *SQLiteStore) ListRuns(ctx context.Context) ([]api.RunListItem, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, name, status, target_url, pattern, started_at, finished_at, avg_rps, p95_ms
		FROM runs
		ORDER BY started_at DESC;`)
	if err != nil {
		return nil, fmt.Errorf("list runs: %w", err)
	}
	defer func() { _ = rows.Close() }()

	items := make([]api.RunListItem, 0)
	for rows.Next() {
		var (
			item        api.RunListItem
			status      string
			startedStr  string
			finishedStr sql.NullString
		)
		if err := rows.Scan(
			&item.ID,
			&item.Name,
			&status,
			&item.TargetURL,
			&item.Pattern,
			&startedStr,
			&finishedStr,
			&item.AvgRPS,
			&item.P95MS,
		); err != nil {
			return nil, fmt.Errorf("scan run list item: %w", err)
		}
		item.Status = api.RunStatus(status)
		if t, err := time.Parse(time.RFC3339Nano, startedStr); err == nil {
			item.StartedAt = t
		}
		if finishedStr.Valid && finishedStr.String != "" {
			if t, err := time.Parse(time.RFC3339Nano, finishedStr.String); err == nil {
				item.FinishedAt = &t
			}
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate runs: %w", err)
	}
	return items, nil
}

// DeleteRun removes a run by ID and reports whether a row was deleted.
func (s *SQLiteStore) DeleteRun(ctx context.Context, id string) (bool, error) {
	res, err := s.db.ExecContext(ctx, `DELETE FROM runs WHERE id = ?;`, id)
	if err != nil {
		return false, fmt.Errorf("delete run %q: %w", id, err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("rows affected for delete %q: %w", id, err)
	}
	return n > 0, nil
}

// RenameRun updates a persisted run's name in both metadata and stored config JSON.
func (s *SQLiteStore) RenameRun(ctx context.Context, id, name string) (bool, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, fmt.Errorf("begin rename tx %q: %w", id, err)
	}
	defer func() { _ = tx.Rollback() }()

	var cfgJSON string
	err = tx.QueryRowContext(ctx, `SELECT config_json FROM runs WHERE id = ?;`, id).Scan(&cfgJSON)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("query config for rename %q: %w", id, err)
	}

	var cfg api.RunConfig
	if err := json.Unmarshal([]byte(cfgJSON), &cfg); err != nil {
		return false, fmt.Errorf("unmarshal config for rename %q: %w", id, err)
	}
	cfg.Name = name
	updatedCfg, err := json.Marshal(cfg)
	if err != nil {
		return false, fmt.Errorf("marshal config for rename %q: %w", id, err)
	}

	res, err := tx.ExecContext(ctx,
		`UPDATE runs SET name = ?, config_json = ? WHERE id = ?;`,
		name,
		string(updatedCfg),
		id,
	)
	if err != nil {
		return false, fmt.Errorf("rename run %q: %w", id, err)
	}
	if err := tx.Commit(); err != nil {
		return false, fmt.Errorf("commit rename %q: %w", id, err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return false, fmt.Errorf("rows affected for rename %q: %w", id, err)
	}
	return n > 0, nil
}

const redactedMask = "••••••••"

func redactConfigSecrets(cfg api.RunConfig) api.RunConfig {
	out := cfg
	if len(cfg.Target.Headers) > 0 {
		masked := make(map[string]string, len(cfg.Target.Headers))
		for k, v := range cfg.Target.Headers {
			if isSensitiveHeader(k) && v != "" {
				masked[k] = redactedMask
			} else {
				masked[k] = v
			}
		}
		out.Target.Headers = masked
	}
	return out
}

func isSensitiveHeader(name string) bool {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "authorization", "proxy-authorization", "cookie", "set-cookie", "x-api-key", "api-key", "x-auth-token":
		return true
	default:
		return false
	}
}
