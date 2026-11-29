# MaxOut Engine API Contract

Base URL: `http://127.0.0.1:<port>`
Auth: every request must send `Authorization: Bearer <token>`. Missing/invalid -> `401`.
Content type: `application/json` (SSE uses `text/event-stream`).

## Engine startup handshake
Launch: `maxout-server --port 0 --token <random>` (`--port 0` = pick a free port).
After the listener is bound, the engine prints **one JSON line to stdout** and flushes:
```json
{"event":"ready","port":53122}
```
Rust reads this line, then exposes `{port, token}` to the frontend via a Tauri command.
All logs go to **stderr** (never stdout, so the handshake line stays parseable).
Dev mode: `maxout-server --port 8787 --token dev`.

## Endpoints
| Method | Path | Description |
|---|---|---|
| GET | `/health` | Liveness check -> `{"status":"ok","version":"x.y.z"}` |
| POST | `/runs` | Create and start a run. Returns `201 {"id": "..."}` |
| GET | `/runs` | List past + active runs (summary fields only) |
| GET | `/runs/{id}` | Run details: config, status, summary (if finished) |
| GET | `/runs/{id}/stream` | SSE stream of live snapshots |
| DELETE | `/runs/{id}` | Stop a running run, or delete a finished one |
| GET | `/runs/{id}/report?format=json` | Download report (`json`; `html` later) |

Errors: `{"error":{"code":"invalid_config","message":"..."}}` with proper HTTP status (400, 401, 404, 409, 500).

## RunConfig (POST /runs body)
```json
{
  "name": "Checkout API test",
  "target": {
    "url": "http://localhost:8080/api/items",
    "method": "GET",
    "headers": {"Authorization": "Bearer xyz"},
    "body": "",
    "timeout_ms": 5000
  },
  "pattern": {
    "type": "constant",
    "params": {}
  },
  "duration_s": 60,
  "max_concurrency": 500,
  "thresholds": {
    "p95_ms": 500,
    "error_rate_pct": 1.0
  }
}
```

### Pattern params by type
```json
// constant
{"type":"constant","params":{"rps":200}}
// ramp
{"type":"ramp","params":{"start_rps":10,"end_rps":1000}}
// step
{"type":"step","params":{"start_rps":50,"step_rps":50,"step_duration_s":10}}
// spike
{"type":"spike","params":{"base_rps":50,"spike_rps":1000,"spike_at_s":20,"spike_duration_s":5}}
// breakpoint (duration_s is a max cap; run ends early on breach)
{"type":"breakpoint","params":{"start_rps":50,"step_rps":50,"step_duration_s":10,"max_rps":10000}}
```

## Run status values
`pending` | `running` | `completed` | `stopped` | `failed`

## Snapshot (SSE `snapshot` event data, every ~500ms)
```json
{
  "t_ms": 12500,
  "target_rps": 200,
  "actual_rps": 197.4,
  "active_workers": 41,
  "dropped": 0,
  "total": 2468,
  "errors": 12,
  "error_rate_pct": 0.49,
  "latency_ms": {"min": 3, "mean": 24.1, "p50": 18, "p90": 40, "p95": 55, "p99": 120, "max": 310},
  "status_codes": {"200": 2456, "500": 12},
  "error_kinds": {"timeout": 0, "connection": 0, "dns": 0, "other": 0}
}
```

## SSE events
```
event: snapshot
data: {...Snapshot...}

event: step            (breakpoint/step patterns: a new load level began)
data: {"step":3,"target_rps":150}

event: done
data: {...Summary...}

event: error
data: {"code":"...","message":"..."}
```
- Send `: keepalive` comment every 15s.
- Stream ends after `done`.
- Client disconnect must stop only the stream, not the run.

## Summary (final)
```json
{
  "run_id": "...",
  "status": "completed",
  "started_at": "2026-01-01T10:00:00Z",
  "finished_at": "2026-01-01T10:01:00Z",
  "total": 12000,
  "errors": 40,
  "avg_rps": 198.2,
  "latency_ms": {"min": 3, "mean": 24, "p50": 18, "p90": 40, "p95": 55, "p99": 120, "max": 410},
  "status_codes": {"200": 11960, "500": 40},
  "max_sustainable_rps": 850,
  "breach": {"reason": "p95_ms", "at_rps": 900, "value": 612},
  "series": [ /* snapshots, possibly downsampled */ ]
}
```
`max_sustainable_rps` and `breach` are only set for `breakpoint` runs.

## Validation rules (reject with 400)
- URL must be http/https with a host.
- Method in GET, POST, PUT, PATCH, DELETE, HEAD.
- `rps`/`step_rps` > 0, `duration_s` > 0, `max_concurrency` between 1 and 100000.
- Only one active run at a time in v1 (`409 conflict` if another is running).

