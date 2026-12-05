# MaxOut User Guide

Welcome to **MaxOut** — a local-first desktop HTTP load testing and breaking-point discovery tool. This guide walks through every panel, button, load curve, and metric in the app so you can run your first test with confidence.

> Back to overview: [README.md](README.md) · Engine HTTP/SSE spec: [docs/api.md](docs/api.md)

---

## Table of Contents

[App Layout & Navigation](#app-layout--navigation) • [Request Bar & Controls](#request-bar--controls) • [Dynamic Templates](#dynamic-templates) • [Load Patterns](#load-patterns-pattern-tab) • [Headers, Body & Limits](#headers-body--limits) • [Reading Results](#reading-results-summary-charts-status-codes) • [History & Settings](#history--settings)

---

## App Layout & Navigation

MaxOut opens into a single-window workbench designed around three sidebar views:

| Section | Purpose |
|---|---|
| **New Test** | Multi-tab request workbench (`/`): configure targets, preview load curves, probe endpoints, and watch live telemetry. |
| **History** | Browse past and active runs stored locally in SQLite, inspect full charts/summaries, or delete old runs (`/history`). |
| **Settings** | Theme (`Light`, `Dark`, `System`), `Reduce motion`, stop/external-host confirmations, default duration/concurrency, engine health check, keyboard shortcuts, and version info (`/settings`). |

### Helpful Controls & Shortcuts
- **Sidebar**: Drag its right edge to resize (`←` / `→` when focused), or collapse/expand it anytime.
- **Theme toggle**: Switch between light, dark, and system themes from the bottom of the sidebar or in **Settings**.
- **Command Palette (`Ctrl / Cmd + K`)**: Quickly jump between **New Test**, **History**, and **Settings**, or toggle the theme/sidebar.

| Action | Shortcut |
|---|---|
| Open Command Palette | `Ctrl / Cmd + K` |
| Toggle Sidebar | `Ctrl / Cmd + B` |
| Resize Sidebar | `←` / `→` |
| Close Dialog or Palette | `Esc` |

---

## Request Bar & Controls

At the top of the **New Test** workbench:

| Control / Label | What it does |
|---|---|
| **Tabs (`+`, `×`)** | Open multiple draft or saved test configurations side by side, switch cleanly, or close tabs you no longer need. |
| **`Tests / <name>`** | Click the inline name to rename the current test (synced with its tab label); press `Enter` or click **Save** to persist renames on executed runs in **History**. |
| **`Local` / `Deployed`** | Automatically detects whether your target URL is a local/private host (`localhost`, `127.0.0.1`, LAN IP) or an external server. If `Warn on non-local hosts` is enabled, starting a test against an external target prompts a quick safety confirmation. |
| **`Method` & URL** | Pick `GET`, `POST`, `PUT`, `PATCH`, `DELETE`, or `HEAD` and enter the `http://` or `https://` target URL. |
| **`Probe`** | Sends **1 single HTTP request** before running load so you can confirm the server is reachable, check the negotiated protocol (`HTTP/1.1` / `HTTP/2.0`), see the HTTP status code, and inspect baseline single-request latency. |
| **`Start test` / `Stop`** | Starts open-loop load generation against your target, or stops a live run early while saving all telemetry captured up to that moment. |
| **`Save`** | Persists the active tab's configuration locally, and updates the run's name in **History** if the tab is linked to an executed run. |

> **Tip**: Always click **Probe** first when targeting a new server or port — it catches wrong paths, closed ports, TLS issues, or missing auth headers in 1 request.

---

## Dynamic Templates

You can embed lightweight dynamic placeholders inside the **URL**, **Headers**, or **Body** to prevent response caches from masking real database/backend bottlenecks or to generate unique payloads:

| Placeholder | Example output | Common use |
|---|---|---|
| `{{uuid}}` | `550e8400-e29b-41d4-a716-446655440000` | Cache-busting query params (`?cb={{uuid}}`) or unique `Idempotency-Key` headers |
| `{{seq}}` | `1`, `2`, `3`, ... | Monotonic per-request sequence counter |
| `{{timestamp}}` | `1764618820123` | Current Unix timestamp in milliseconds |
| `{{rand:MIN:MAX}}` | `42` | Random integer between `MIN` and `MAX` (e.g. testing random record IDs `{{rand:1:300}}`) |

---

## Load Patterns (`Pattern` Tab)

Choose one of five open-loop load curves on the left panel while watching the live **Load profile** SVG graph on the right (`Peak` RPS and `Est. requests` update in real time):

1. **`Constant`**
   - Sends a steady `Target RPS` for the full `Duration (s)`.
   - Best for baseline latency checks, soak tests, and comparing code optimizations.
2. **`Ramp`**
   - Linearly scales request rate from `Start RPS` to `End RPS` over `Duration (s)`.
   - Best for observing how latency trends gradually as traffic rises.
3. **`Step`**
   - Holds `Start RPS` and increases load by `Step increment (RPS)` every `Step duration (s)`.
   - Produces a **Step capacity breakdown** comparing each discrete traffic tier.
4. **`Spike`**
   - Runs at `Baseline RPS`, fires a sudden burst at `Spike RPS` starting at `Spike at (s)` for `Spike duration (s)`, then returns to baseline.
   - Best for testing autoscalers, thread/DB pool recovery, and rate-limiter burst behavior.
5. **`Breakpoint`**
   - Automatically steps up load from `Start RPS` by `Step increment (RPS)` every `Step duration (s)` toward `Max RPS` until the server reaches its limit.
   - **`Healthy SLA`**: Stops cleanly after two consecutive evaluation windows exceed `Max p95 latency (ms)` or `Max error rate (%)` (or drop >5% of scheduled requests), and reports `Max sustainable load`.
   - **`Until crash`**: Sets `Max p95 latency` to `0` (disabling latency limits) and continues increasing load until error rate saturates (`>= 25%`) or connections refuse (`target_unreachable`).

> **Note**: In `Breakpoint` mode, duration automatically adjusts to fit all configured steps from `Start RPS` up to `Max RPS`. Only one run can execute at a time.

---

## Headers, Body & Limits

### `Headers` & `Body` Tabs
- **`Headers`**: Add key/value HTTP headers such as `Authorization`, `Content-Type`, `X-API-Key`, or `Host`. Sensitive headers (`Authorization`, `Cookie`, `X-API-Key`, etc.) are masked before saving to local SQLite history.
- **`Body`**: Attach raw JSON, XML, or plain-text payloads for write methods (`POST`, `PUT`, `PATCH`). Dynamic placeholders like `{{uuid}}` and `{{rand:MIN:MAX}}` work inside the body as well.

### `Limits` Tab
- **`Max concurrency`**: Maximum simultaneous in-flight HTTP requests allowed. Because MaxOut uses an **open-loop** scheduler (requests stay on schedule instead of waiting for slow responses), any scheduled ticks that arrive while all workers are busy are recorded as **`Dropped`** instead of silently hiding server queuing.
- **`Timeout (ms)`**: Maximum wait time per request (`5000` default) before counting it as a `Timeout` error.
- **`Warm-up (s)`**: Initial seconds excluded from final summary statistics. Telemetry still streams live during warm-up, keeping cold-start JIT compilation, TLS handshakes, and connection-pool fill out of steady-state numbers.
- **`Safety abort error (%)`**: Automatically aborts non-breakpoint tests early if sustained interval error rates cross this percentage (`0` disables it). Ideal when testing staging or deployed servers.
- **Transport switches**:
  - **`HTTP/2`**: Negotiate HTTP/2 when supported (on by default). Disable to force HTTP/1.1.
  - **`Follow redirects`**: Follow `3xx` redirects automatically (on by default). Disable to measure redirect responses directly.
  - **`Allow self-signed TLS`**: Accept self-signed or dev HTTPS certificates without verification errors.
  - **`Disable keep-alive`**: Open a fresh TCP/TLS connection for every request instead of reusing pooled connections.

---

## Reading Results (`Summary`, `Charts`, `Status codes`)

Telemetry streams over SSE every ~500ms while a run is active, and saves to local history when finished:

### `Summary` Tab
- **Throughput (`RPS`)**: Shows target rate, actual achieved average RPS, and **Peak achieved** RPS (plus **Max sustainable load** on `Breakpoint` runs).
- **Latency (`ms`)**: Full percentile breakdown — `min`, `mean`, `p50` (median), `p90`, `p95`, `p99`, and `max`. For example, `p95 = 42 ms` means 95% of completed requests finished in `42 ms` or faster.
- **Errors & Dropped**:
  - **Transport/request errors**: Separated into `Timeout`, `Connection`, `DNS`, and `Other`.
  - **`Dropped`**: Client-side concurrency cap saturation (your `Max concurrency` workers were all occupied when new ticks arrived). If `Dropped` is high while CPU/network allow, raise `Max concurrency`.
- **Step capacity breakdown**: Shown for `Step` and `Breakpoint` tests — lists each load tier's `Target RPS`, `Actual RPS`, `Total`, `Errors`, `Dropped`, `p95`, `Error rate`, and status (`passed`, `breached`, or `stopped`).

### `Charts` Tab
- **Throughput**: Live `uPlot` time-series comparing `Target` vs `Actual` RPS, along with `Max sustainable load` / `Peak achieved` highlights.
- **Latency**: `p50`, `p95`, and `p99` latency curves across test duration.
- **Error rate**: Per-interval error percentage spike timeline.

### `Status codes` Tab
- Proportional breakdown of HTTP status codes returned by your server (e.g., `200`, `201`, `404`, `429`, `503`).

---

## History & Settings

### `History`
Every finished, stopped, or active run is persisted locally in SQLite. From **History**, you can:
- Review past runs by name, target URL, load pattern, status, average RPS, and `p95` latency.
- Click any run to reopen its full `Summary`, `Charts`, and `Status codes` snapshot series.
- Delete old entries (or stop an active run) from the row actions menu (`...`).

### `Settings`
- **Appearance**: Switch `Theme` (`Light` / `Dark` / `System`) or enable `Reduce motion`.
- **Tests**: Configure `Confirm before stopping a test`, `Warn on non-local hosts`, `Default duration (s)`, and `Default max concurrency` applied to new draft tabs.
- **Engine**: View live connection status (`Connected` / `Offline`), manually re-run `/health`, inspect local `Base URL`, and check the active engine version.