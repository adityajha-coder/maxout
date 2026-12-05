<p align="center">
  <img src="desktop/public/M-logo.png" alt="MaxOut logo" width="72" />
</p>

<h1 align="center">MaxOut</h1>

<p align="center">
  Local-first desktop HTTP load testing and breaking-point discovery tool built with <strong>Go</strong>, <strong>Rust (Tauri v2)</strong>, and <strong>React</strong>.
</p>

<p align="center">
  <a href="https://github.com/adityajha-coder/maxout/actions/workflows/ci.yml">
    <img src="https://github.com/adityajha-coder/maxout/actions/workflows/ci.yml/badge.svg" alt="CI" />
  </a>
  <a href="https://github.com/adityajha-coder/maxout/releases">
    <img src="https://img.shields.io/badge/Platforms-Windows%20%7C%20macOS%20%7C%20Linux-blue" alt="Platforms" />
  </a>
</p>

<!-- <p align="center">
  <img src="https://img.shields.io/badge/JS-F7DF1E?logo=javascript&logoColor=black" alt="JS" />
  <img src="https://img.shields.io/badge/Go-00ADD8?logo=go&logoColor=white" alt="Go" />
  <img src="https://img.shields.io/badge/Rust-CE422B?logo=rust&logoColor=white" alt="Rust" />
</p> -->

MaxOut lets you stress-test APIs both **locally during development** and **after deployment**, watch real-time throughput and latency telemetry over SSE, and automatically discover the exact request rate where a server slows down or crashes.

---

## Table of Contents

- [Screenshots](#screenshots)
- [Features & Capabilities](#features--capabilities)
- [User Guide](user-guide.md)
- [System Architecture](#system-architecture)
- [Load Testing Workflow](#load-testing-workflow)
- [Installation](#installation)
- [Local Development](#local-development)
- [Project Structure](#project-structure)

---

## Screenshots

<table>
  <tr>
    <td width="440">
      <img src="assets/ss1.png" alt="MaxOut Workbench and Breakpoint Configuration" width="420" />
    </td>
    <td valign="top">
      <strong>1. Workbench &amp; Load Profile</strong><br /><br />
      Multi-tab request workbench with HTTP method/URL bar, <strong>Probe</strong>, <strong>Start test</strong>, <strong>Save</strong>, pattern selector, <strong>Healthy SLA / Until crash</strong> toggle.
    </td>
  </tr>
  <tr>
    <td width="440">
      <img src="assets/ss2.png" alt="Summary and Step Capacity Breakdown" width="420" />
    </td>
    <td valign="top">
      <strong>2. Summary &amp; Step Breakdown</strong><br /><br />
      Post-run latency percentiles (<code>min</code> to <code>max</code>), network error/dropped breakdown, and per-step pass/breach table showing exactly where capacity degraded.
    </td>
  </tr>
  <tr>
    <td width="440">
      <img src="assets/ss3.png" alt="Throughput and Latency Charts" width="420" />
    </td>
    <td valign="top">
      <strong>3. Throughput &amp; Latency Charts</strong><br /><br />
      Live <code>uPlot</code> charts streaming interval throughput (<code>Target</code> vs <code>Actual</code>) and latency (<code>p50</code>, <code>p95</code>, <code>p99</code>), highlighting <code>Max sustainable load</code> and <code>Peak achieved</code> RPS.
    </td>
  </tr>
  <tr>
    <td width="440">
      <img src="assets/ss4.png" alt="Error Rate Chart" width="420" />
    </td>
    <td valign="top">
      <strong>4. Error Rate Spike Detection</strong><br /><br />
      Interval error-rate timeline pinpointing the exact load step where failures surged.
    </td>
  </tr>
  <tr>
    <td width="440">
      <img src="assets/ss5.png" alt="HTTP Status Codes Breakdown" width="420" />
    </td>
    <td valign="top">
      <strong>5. HTTP Status Code Distribution</strong><br /><br />
      Proportional status-code breakdown separating healthy <code>200</code> responses from <code>503</code> overload errors.
    </td>
  </tr>
</table>

---

## Features & Capabilities

- **5 Load Curves**: `Constant`, `Ramp`, `Step`, `Spike`, and `Breakpoint`.
- **Capacity & Crash Discovery (`Breakpoint`)**:
  - **Healthy SLA**: Stops after two consecutive windows exceed `Max p95 latency` or `Max error rate`.
  - **Until crash**: Sets latency limit to `0` and pushes load upward until errors saturate (`>= 25%`) or connections refuse (`target_unreachable`).
  - Automatically fits duration to reach `Max RPS` and produces a **Step capacity breakdown** table.
- **Dev & Deployed Server Controls** (`Limits` tab):
  - **Warm-up (`warmup_s`)**: Streams live telemetry during warm-up while excluding cold-start JIT/TLS/pool spikes from the final summary.
  - **Safety abort (`abort_on_error_rate_pct`)**: Aborts non-breakpoint runs automatically if sustained errors spike on a deployed server.
  - **Transport switches**: `HTTP/2`, `Follow redirects`, `Allow self-signed TLS`, and `Disable keep-alive`.
  - **Cache-busting templates**: Use `{{uuid}}`, `{{seq}}`, `{{timestamp}}`, or `{{rand:MIN:MAX}}` inside URLs, headers, or JSON bodies.

> See the [User Guide](user-guide.md) for a complete walkthrough of tabs, load curves, limits, charts, and shortcuts.

---

## System Architecture

MaxOut keeps all test execution and history local on your machine.

![MaxOut System Architecture](assets/architecture.svg)

### Core Components

- **Desktop UI (`desktop/src/`)**: Unified multi-tab workbench, pre-flight `Probe`, real-time `uPlot` charts, persisted `Settings` (theme, reduced motion, confirmation prompts, default duration/concurrency), and `History` backed by SQLite.
- **Tauri Shell (`desktop/src-tauri/`)**: Generates a cryptographically random bearer token on launch, starts the Go sidecar on `127.0.0.1:0`, parses its JSON `ready` handshake, exposes `{port, token}` to the UI, and terminates the child cleanly when the window exits.
- **Go Engine (`engine/`)**: Open-loop request scheduler enforcing `max_concurrency` without coordinated omission, per-interval HdrHistogram snapshots over SSE every 500ms, breakpoint discovery (`Healthy SLA` & `Until crash`), safety circuit breaking, and WAL-mode SQLite persistence with sensitive headers masked at rest.

---

## Load Testing Workflow

![MaxOut Load Testing Workflow](assets/workflow.svg)

---

## Installation

Download and install the latest desktop release:

### Windows (PowerShell)

```powershell
irm https://raw.githubusercontent.com/adityajha-coder/maxout/main/scripts/install.ps1 | iex
```

### macOS & Linux (Bash)

```bash
curl -fsSL https://raw.githubusercontent.com/adityajha-coder/maxout/main/scripts/install.sh | bash
```

<!-- > Both scripts fetch the latest platform installer (`.exe`/`.msi`, `.dmg`, `.deb`/`.AppImage`) from [GitHub Releases](https://github.com/adityajha-coder/maxout/releases). Once you push a version tag (for example `v0.1.0`), `.github/workflows/release.yml` automatically builds and publishes installers for all platforms. -->

---

## Local Development

### Prerequisites

- **Go** `1.26+`
- **Node.js** `22+` and **pnpm** `11+`
- **Rust / Cargo** (for `pnpm tauri dev` / `pnpm tauri build`)
- **Linux only**: `libwebkit2gtk-4.1-dev`, `libappindicator3-dev`, `librsvg2-dev`, `patchelf`, `build-essential`, `libssl-dev`

### Run the Desktop App from Source

```bash
git clone https://github.com/adityajha-coder/maxout.git
cd maxout

# 1. Build the Go engine binary (macOS / Linux / Git Bash)
./scripts/build-engine.sh
# Or on Windows PowerShell:
# cd engine; $env:CGO_ENABLED='0'; go build -ldflags="-s -w" -o "../desktop/src-tauri/binaries/engine-x86_64-pc-windows-msvc.exe" ./cmd/maxout-server; cd ..

# 2. Install frontend deps and launch Tauri
cd desktop
pnpm install
pnpm tauri dev
```

### Standalone CLI Runner

```bash
cd engine
go run ./cmd/maxout-dev -url http://127.0.0.1:8080/api/items -pattern breakpoint -start-rps 100 -step-rps 100 -step-duration 5s -max-rps 2000 -duration 60s
```

---

## Project Structure

| Path | What it contains |
|---|---|
| `desktop/` | React + Vite workbench UI (`src/`) and Tauri v2 Rust desktop shell (`src-tauri/`) |
| `engine/` | Go load engine (`maxout-server`), open-loop scheduler, metrics, and SQLite storage |
| `demo-server/` | Included Go target API server for local load and crash testing |
| `scripts/` | Engine sidecar build script (`build-engine.sh`) and remote installers (`install.ps1`, `install.sh`) |
| `docs/` | Engine HTTP and SSE API specification (`api.md`) |
| `user-guide.md` | Full app walkthrough, controls, load patterns, metrics, and shortcuts |
| `assets/` | Screenshots, icons, and architecture/workflow diagrams |
| `.github/workflows/` | CI checks (`ci.yml`) and multi-OS installer releases (`release.yml`) |
| `Makefile` | Go test, lint, and build shortcuts |

---

<p align="center">
  Developed by <strong>Aditya Jha</strong> &nbsp;
  <a href="https://github.com/adityajha-coder">
    <img src="assets/github.svg" alt="GitHub" width="22" height="22" align="absmiddle" />
  </a>
</p>
