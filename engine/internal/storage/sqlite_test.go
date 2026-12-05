package storage

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"
	"time"

	"github.com/maxout/engine/pkg/api"
)

func sampleRunDetails(id string, started time.Time, status api.RunStatus) api.RunDetails {
	var sum *api.Summary
	if status == api.StatusCompleted {
		sum = &api.Summary{
			RunID:      id,
			Status:     status,
			StartedAt:  started,
			FinishedAt: started.Add(10 * time.Second),
			Total:      1000,
			Errors:     5,
			AvgRPS:     100,
			LatencyMS:  api.LatencyStats{Min: 1, Mean: 12, P50: 10, P90: 20, P95: 25, P99: 40, Max: 80},
			StatusCodes: map[int]int64{
				200: 995,
				500: 5,
			},
			Series: []api.Snapshot{},
		}
	}

	return api.RunDetails{
		ID:     id,
		Name:   "run-" + id,
		Status: status,
		Config: api.RunConfig{
			Name: "run-" + id,
			Target: api.TargetConfig{
				URL:       "http://localhost:8080/items",
				Method:    "GET",
				TimeoutMS: 5000,
			},
			Pattern: api.PatternConfig{
				Type:   "constant",
				Params: json.RawMessage(`{"rps":100}`),
			},
			DurationS:      10,
			MaxConcurrency: 100,
		},
		StartedAt: started,
		Summary:   sum,
	}
}

func TestSQLiteStoreSaveGetListDelete(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "maxout-test.db")
	store, err := Open(dbPath)
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	defer func() { _ = store.Close() }()

	ctx := context.Background()
	t0 := time.Date(2026, 1, 1, 10, 0, 0, 0, time.UTC)

	r1 := sampleRunDetails("r1", t0, api.StatusCompleted)
	r2 := sampleRunDetails("r2", t0.Add(time.Minute), api.StatusRunning)

	if err := store.SaveRun(ctx, r1); err != nil {
		t.Fatalf("SaveRun(r1) error = %v", err)
	}
	if err := store.SaveRun(ctx, r2); err != nil {
		t.Fatalf("SaveRun(r2) error = %v", err)
	}

	got, found, err := store.GetRun(ctx, "r1")
	if err != nil || !found {
		t.Fatalf("GetRun(r1) found=%v err=%v", found, err)
	}
	if got.Summary == nil || got.Summary.AvgRPS != 100 || got.Summary.LatencyMS.P95 != 25 {
		t.Fatalf("unexpected summary: %+v", got.Summary)
	}

	list, err := store.ListRuns(ctx)
	if err != nil {
		t.Fatalf("ListRuns() error = %v", err)
	}
	if len(list) != 2 || list[0].ID != "r2" || list[1].ID != "r1" {
		t.Fatalf("unexpected ListRuns order/count: %+v", list)
	}

	if err := store.MarkInterruptedFailed(ctx); err != nil {
		t.Fatalf("MarkInterruptedFailed() error = %v", err)
	}
	got2, found, err := store.GetRun(ctx, "r2")
	if err != nil || !found || got2.Status != api.StatusFailed {
		t.Fatalf("expected r2 to be marked failed, got status=%q err=%v", got2.Status, err)
	}

	deleted, err := store.DeleteRun(ctx, "r1")
	if err != nil || !deleted {
		t.Fatalf("DeleteRun(r1) deleted=%v err=%v", deleted, err)
	}
	_, found, err = store.GetRun(ctx, "r1")
	if err != nil || found {
		t.Fatalf("expected r1 deleted, found=%v err=%v", found, err)
	}

	// Reopening the same DB file preserves remaining rows and runs idempotent migrations.
	_ = store.Close()
	store2, err := Open(dbPath)
	if err != nil {
		t.Fatalf("re-Open() error = %v", err)
	}
	defer func() { _ = store2.Close() }()

	list2, err := store2.ListRuns(ctx)
	if err != nil || len(list2) != 1 || list2[0].ID != "r2" {
		t.Fatalf("expected r2 persisted across reopen, got %+v err=%v", list2, err)
	}
}

func TestSQLiteStoreRedactsSensitiveHeaders(t *testing.T) {
	store, err := Open(":memory:")
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	defer func() { _ = store.Close() }()

	run := sampleRunDetails("secret-1", time.Now().UTC(), api.StatusCompleted)
	run.Config.Target.Headers = map[string]string{
		"Authorization": "Bearer super-secret-token",
		"X-Api-Key":     "key-12345",
		"Content-Type":  "application/json",
	}

	if err := store.SaveRun(context.Background(), run); err != nil {
		t.Fatalf("SaveRun() error = %v", err)
	}

	got, found, err := store.GetRun(context.Background(), "secret-1")
	if err != nil || !found {
		t.Fatalf("GetRun() found=%v err=%v", found, err)
	}
	if got.Config.Target.Headers["Authorization"] != redactedMask {
		t.Fatalf("Authorization = %q, want redacted", got.Config.Target.Headers["Authorization"])
	}
	if got.Config.Target.Headers["X-Api-Key"] != redactedMask {
		t.Fatalf("X-Api-Key = %q, want redacted", got.Config.Target.Headers["X-Api-Key"])
	}
	if got.Config.Target.Headers["Content-Type"] != "application/json" {
		t.Fatalf("Content-Type = %q, want application/json", got.Config.Target.Headers["Content-Type"])
	}
}

func TestSQLiteStoreRenameRun(t *testing.T) {
	store, err := Open(":memory:")
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	defer func() { _ = store.Close() }()

	ctx := context.Background()
	run := sampleRunDetails("rename-1", time.Now().UTC(), api.StatusCompleted)
	if err := store.SaveRun(ctx, run); err != nil {
		t.Fatalf("SaveRun() error = %v", err)
	}

	updated, err := store.RenameRun(ctx, "rename-1", "Renamed Test")
	if err != nil || !updated {
		t.Fatalf("RenameRun() updated=%v err=%v", updated, err)
	}

	got, found, err := store.GetRun(ctx, "rename-1")
	if err != nil || !found {
		t.Fatalf("GetRun() found=%v err=%v", found, err)
	}
	if got.Name != "Renamed Test" || got.Config.Name != "Renamed Test" {
		t.Fatalf("expected renamed run and config, got name=%q config.name=%q", got.Name, got.Config.Name)
	}

	list, err := store.ListRuns(ctx)
	if err != nil || len(list) != 1 || list[0].Name != "Renamed Test" {
		t.Fatalf("expected renamed item in list, got %+v err=%v", list, err)
	}

	missing, err := store.RenameRun(ctx, "does-not-exist", "Other")
	if err != nil || missing {
		t.Fatalf("RenameRun(missing) = %v, %v", missing, err)
	}
}
