# MaxOut Engine API

Base URL: `http://127.0.0.1:<port>`  
Auth: every request must send `Authorization: Bearer <token>`. Missing or invalid tokens return `401 Unauthorized`.  
Content type: `application/json` (SSE stream uses `text/event-stream`).  
CORS: `Access-Control-Allow-Origin: *`, allowing `GET, POST, PATCH, DELETE, OPTIONS` and `Authorization, Content-Type, Accept` headers.

---

## Engine Startup Handshake

Launch:
```bash
maxout-server --port 0 --token <random> [--db <sqlite-path>]
```

- `--port 0` binds an ephemeral port on `127.0.0.1`.
- `--token` is required; requests without a matching bearer token are rejected.
- `--db` is optional and defaults to the OS app-data directory.

After the listener is bound, the engine writes **one JSON line to stdout** and flushes:
```json
{"event":"ready","port":53122}
```
Rust parses this line and exposes `{port, token}` to the frontend via Tauri. All logs go to **stderr** (never stdout).

Dev mode example:
```bash
maxout-server --port 8787 --token dev
```

---

## Endpoints

| Method | Path | Description |
|---|---|---|
| `GET` | `/health` | Liveness check -> `200 {"status":"ok","version":"0.1.0"}` |
| `POST` | `/probe` | Sends 1 single request using `TargetConfig` -> `200 ProbeResult` |
| `POST` | `/runs` | Validates `RunConfig`, starts a run -> `201 {"id":"..."}` |
| `GET` | `/runs` | Lists past and active runs (`RunListItem[]`) |
| `GET` | `/runs/{id}` | Full run details (`RunDetails`: config, status, optional summary/error) |
| `PATCH` | `/runs/{id}` | Updates a run's saved name (`{"name":"..."}`) -> `200 RunDetails` |
| `GET` | `/runs/{id}/stream` | SSE stream of live `snapshot`, `step`, `done`, and `error` events |
| `DELETE` | `/runs/{id}` | Stops an active run (`200 {"id":"...","status":"stopped"}`) or deletes a finished run (`204 No Content`) |

### Error Envelope
Non-2xx responses return JSON with an appropriate HTTP status (`400`, `401`, `404`, `409`, `500`):
```json
{"error":{"code":"invalid_config","message":"..."}}
```
Error codes: `unauthorized`, `invalid_json`, `invalid_target`, `invalid_config`, `conflict`, `not_found`, `internal_error`.

---

## `POST /probe`

Accepts a `TargetConfig` JSON body and runs a single pre-flight HTTP request.

Response (`200 ProbeResult`):
```json
{
  "ok": true,
  "status": 200,
  "latency_ms": 12.4,
  "protocol": "HTTP/2.0"
}
```
On transport failure, `ok` is `false` with `err_kind` (`"timeout" | "connection" | "dns" | "canceled" | "other"`) and `error`. Canceled requests aborted by stopping a load run are excluded from `Snapshot` and `Summary` metrics.

---

## `RunConfig` (`POST /runs` Body)

```json
{
  "name": "Checkout API test",
  "target": {
    "url": "http://localhost:8080/api/items?req={{seq}}",
    "method": "GET",
    "headers": {"Authorization": "Bearer xyz"},
    "body": "",
    "timeout_ms": 5000,
    "follow_redirects": true,
    "insecure_tls": false,
    "http2": true,
    "disable_keepalives": false
  },
  "pattern": {
    "type": "constant",
    "params": {"rps": 200}
  },
  "duration_s": 60,
  "warmup_s": 5,
  "max_concurrency": 500,
  "thresholds": {
    "p95_ms": 500,
    "error_rate_pct": 1.0
  },
  "abort_on_error_rate_pct": 25
}
```

### `target` Optional Flags & Templates
- `timeout_ms`: defaults to `5000` when `0` / omitted.
- `follow_redirects`: defaults to `true` when omitted.
- `insecure_tls`: defaults to `false`; enables skipping TLS certificate verification for local/staging HTTPS.
- `http2`: defaults to `true` when omitted.
- `disable_keepalives`: defaults to `false`; opens a fresh TCP/TLS connection per request when `true`.
- Dynamic placeholders supported in `target.url`, `target.headers`, and `target.body`: `{{uuid}}`, `{{seq}}`, `{{timestamp}}`, and `{{rand:MIN:MAX}}`.

### Run-Level Optional Controls
- `warmup_s`: initial duration (in seconds, `< duration_s`) streamed live in telemetry but excluded from final summary statistics.
- `thresholds`: optional `{p95_ms, error_rate_pct}`. For `breakpoint` runs, omitted thresholds default to `{"p95_ms": 500, "error_rate_pct": 1.0}`. Setting `p95_ms: 0` disables latency threshold checks (used for crash discovery).
- `abort_on_error_rate_pct`: stops non-breakpoint runs early when sustained interval errors exceed this percentage (`0` disables).

### `pattern.params` by Type

| `type` | `params` JSON |
|---|---|
| `constant` | `{"rps": 200}` |
| `ramp` | `{"start_rps": 10, "end_rps": 1000}` |
| `step` | `{"start_rps": 50, "step_rps": 50, "step_duration_s": 10}` |
| `spike` | `{"base_rps": 50, "spike_rps": 1000, "spike_at_s": 20, "spike_duration_s": 5}` |
| `breakpoint` | `{"start_rps": 50, "step_rps": 50, "step_duration_s": 10, "max_rps": 10000}` |

> In `breakpoint` mode, `duration_s` acts as a maximum cap; runs stop early once two consecutive evaluation windows breach limits or the target becomes unreachable.

---

## Run Status & History Schemas

### Run Status Values
`pending` | `running` | `completed` | `stopped` | `failed`

### `RunListItem` (`GET /runs`)
```json
[
  {
    "id": "...",
    "name": "Checkout API test",
    "status": "completed",
    "target_url": "http://localhost:8080/api/items",
    "pattern": "constant",
    "started_at": "2026-01-01T10:00:00Z",
    "finished_at": "2026-01-01T10:01:00Z",
    "avg_rps": 198.2,
    "p95_ms": 55
  }
]
```

### `RunDetails` (`GET /runs/{id}`)
```json
{
  "id": "...",
  "name": "Checkout API test",
  "status": "completed",
  "config": { "...": "RunConfig (sensitive headers masked at rest)" },
  "started_at": "2026-01-01T10:00:00Z",
  "summary": { "...": "Summary (present when finished)" },
  "error": "..."
}
```

---

## SSE Stream (`GET /runs/{id}/stream`)

Events emitted during a run:
```text
event: snapshot
data: {...Snapshot...}

event: step
data: {"step":3,"target_rps":150}

event: done
data: {...Summary...}

event: error
data: {"code":"...","message":"..."}
```
- `: keepalive` comment is sent every 15s (configurable server-side).
- `snapshot` events are emitted roughly every 500ms.
- `step` events are emitted on `step` and `breakpoint` runs when advancing to a new load level.
- If the run has already finished, subscribing replays the terminal event (`done` or `error`) and closes.
- Client disconnect closes only the SSE subscription, not the active load run.

### `Snapshot`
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

### `Summary` (Final & `done` Payload)
```json
{
  "run_id": "...",
  "status": "completed",
  "started_at": "2026-01-01T10:00:00Z",
  "finished_at": "2026-01-01T10:01:00Z",
  "total": 12000,
  "errors": 40,
  "dropped": 0,
  "avg_rps": 198.2,
  "peak_rps": 212.5,
  "latency_ms": {"min": 3, "mean": 24, "p50": 18, "p90": 40, "p95": 55, "p99": 120, "max": 410},
  "status_codes": {"200": 11960, "500": 40},
  "error_kinds": {"timeout": 0, "connection": 0, "dns": 0, "other": 0},
  "thresholds_passed": true,
  "max_sustainable_rps": 850,
  "breach": {"reason": "p95_ms", "at_rps": 900, "value": 612},
  "steps": [
    {
      "step": 1,
      "target_rps": 50,
      "actual_rps": 49.8,
      "total": 500,
      "errors": 0,
      "dropped": 0,
      "p95_ms": 18.4,
      "error_rate_pct": 0,
      "status": "passed"
    }
  ],
  "series": []
}
```

- `thresholds_passed`: boolean set when `thresholds` are evaluated or in `breakpoint` runs.
- `max_sustainable_rps`: highest load step completed without breach (set for `breakpoint` runs).
- `breach`: populated on threshold violations or safety aborts (`reason` values: `p95_ms`, `error_rate_pct`, `dropped_pct`, `target_unreachable`, `safety_abort_error_rate`).
- `steps`: per-step capacity breakdown (`status`: `passed`, `breached`, `stopped`) for `step` and `breakpoint` runs.
- `series`: recorded interval `Snapshot[]` (downsampled when large).

---

## Validation Rules (Rejected with `400 invalid_config` / `invalid_target`)

- `target.url` must parse as `http` or `https` with a non-empty host.
- `target.method` must be one of `GET`, `POST`, `PUT`, `PATCH`, `DELETE`, `HEAD` (case-insensitive, trimmed).
- `target.timeout_ms` must be `>= 0` (`0` defaults to `5000`).
- `duration_s` must be `> 0`.
- `warmup_s` must satisfy `0 <= warmup_s < duration_s`.
- `abort_on_error_rate_pct` must be between `0` and `100`.
- `max_concurrency` must be between `1` and `100000`.
- `thresholds.p95_ms` must be `>= 0`; `thresholds.error_rate_pct` must be between `0` and `100`.
- `pattern.params` uses strict JSON decoding (unknown fields fail):
  - `constant`: `rps > 0`
  - `ramp`: `start_rps > 0`, `end_rps > 0`
  - `step`: `start_rps > 0`, `step_rps > 0`, `step_duration_s > 0`
  - `spike`: `base_rps > 0`, `spike_rps > 0`, `spike_at_s >= 0`, `spike_duration_s > 0`
  - `breakpoint`: `start_rps > 0`, `step_rps > 0`, `step_duration_s > 0`, `max_rps >= start_rps`
- Only one active run at a time (`409 conflict` if another run is currently running).
