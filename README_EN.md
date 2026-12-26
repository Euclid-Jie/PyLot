<div align="center">

# PyLot

**Windows Desktop Scheduler for Python Scripts, DAG Workflows, and Local Services**

[![Release](https://img.shields.io/github/v/release/Euclid-Jie/PyLot?color=blue)](https://github.com/Euclid-Jie/PyLot/releases)
[![License: MIT](https://img.shields.io/badge/License-MIT-green.svg)](LICENSE)
[![Platform](https://img.shields.io/badge/Platform-Windows%2010%2F11-0078D6?logo=windows)](https://github.com/Euclid-Jie/PyLot/releases)
[![Wails v2](https://img.shields.io/badge/Built%20with-Wails%20v2%20%2B%20Go%20%2B%20Vue%203-42b883)](https://wails.io)

[简体中文](README.md) | **English**

</div>

---

**PyLot** is a portable Windows desktop application for organizing, scheduling, and monitoring Python scripts and long-running local services. It brings scattered `.py` scripts, virtual environments, CLI arguments, `.env` files, cron schedules, visual DAG workflows, persistent services, and execution logs into a single local app—plus an opt-in loopback HTTP API & `pylot-cli` so AI agents and local automation tools can manage jobs safely.

## Features

| Module | Capabilities |
|--------|--------------|
| **Scripts** | Register Python scripts (`script`, `python -m`, or custom command), auto-detect `.venv` interpreters, manage arguments/env vars, run manually, and inspect live & historical logs |
| **Workflows (DAG)** | Visual canvas to chain scripts into a Directed Acyclic Graph; topologically layered concurrent execution with fail-fast propagation |
| **Schedules** | Cron-based scheduling for any script or workflow in one unified schedule view |
| **Services** | Supervise long-running local processes (APIs, proxies, watchers) with auto-start, port checks, live stdout/stderr streaming, and clean restarts |
| **System Tray** | Runs silently in the background when the window is closed; left-click opens the window, icon reflects live execution status |
| **Notifications** | Optional Feishu/Lark notifications via `lark-cli` on script or workflow completion |
| **Local CLI (AI-Ready)** | Opt-in `127.0.0.1` HTTP API + `pylot-cli` with Bearer token auth, secret redaction, delete-permission gate, and audit logging |

---

## Screenshots

**Script Management**

![Script Management](docs/screenshots/scripts.png)

**DAG Workflow Editor**

![Workflow Editor](docs/screenshots/workflow.png)

**Cron Schedules**

![Cron Schedules](docs/screenshots/schedule.png)

**Local Services**

![Service Management](docs/screenshots/services.png)

---

## Download & Installation

1. Download the latest **`PyLot.exe`** from [Releases](https://github.com/Euclid-Jie/PyLot/releases) and double-click to run—no installer or runtime setup required.
2. *(Optional)* Download **`pylot-cli.exe`** and place it on your `PATH`, then enable the local API in **Settings → AI Integration (CLI)**. See [docs/pylot-cli.md](docs/pylot-cli.md) for full CLI and AI Skill (`skills/pylot/SKILL.md`) details.

> **Tip:** PyLot creates `script-manager.db` next to `PyLot.exe`. Place the executable in a dedicated folder rather than Desktop or Downloads.

---

## Quick Start

1. Open **Settings** to configure theme, font, and an optional global `.env` file.
2. Click **+** in the sidebar to create a script group.
3. Add a script and pick its `.py` file—PyLot automatically searches parent directories for `.venv` to prefill the interpreter and working directory.
4. Click **Run** to watch real-time output in the bottom log pane.
5. Add a cron expression via the clock icon, compose dependencies in **Workflows**, or register persistent background daemons in **Services**.

Closing the window minimizes PyLot to the system tray while keeping all schedules and services alive. Use the tray context menu **Exit** to terminate cleanly.

---

## Local CLI & AI Agent Integration

When enabled in Settings, PyLot exposes a loopback-only (`127.0.0.1`) HTTP API paired with `pylot-cli`:

- Create/update scripts, DAG workflows, and cron schedules; run/stop jobs; follow logs (`--follow`); control long-running services.
- **Security by default**: Bearer token stored in `%LOCALAPPDATA%\PyLot\api_token`, loopback Host check, no CORS headers, separate toggle for destructive delete permissions, automatic `<redacted>` masking of environment secrets, and a 7-day SQLite audit trail (`pylot-cli audit`).

```powershell
pylot-cli version
pylot-cli health
pylot-cli scripts create --name DailyReport --script W:\jobs\daily.py --interpreter W:\jobs\.venv\Scripts\python.exe --workdir W:\jobs --cron "0 9 * * 1-5"
pylot-cli scripts run 3 --wait --follow
pylot-cli schedules ls
```

---

## Build from Source

**Prerequisites**
- Windows 10 / 11
- Go 1.21+
- Node.js 18+
- [Wails CLI v2](https://wails.io/docs/gettingstarted/installation): `go install github.com/wailsapp/wails/v2/cmd/wails@latest`

```bash
# Build desktop app
wails build

# Build CLI client (optional)
go build -o build/bin/pylot-cli.exe ./cmd/pylot-cli

# Development mode (hot reload)
wails dev
```

---

## Tech Stack

- **Desktop**: [Wails v2](https://wails.io) (Go + WebView2)
- **Backend & Storage**: Go, pure-Go SQLite ([modernc.org/sqlite](https://pkg.go.dev/modernc.org/sqlite)), [robfig/cron v3](https://github.com/robfig/cron), [fyne.io/systray](https://github.com/fyne-io/systray)
- **Frontend**: Vue 3 + Vite + Pinia

## Platform Notes

- **Windows only**: Process tree termination (`taskkill /F /T`), port inspection (`GetExtendedTcpTable`), and process snapshots (`CreateToolhelp32Snapshot`) rely on Windows APIs.
- Enforces single-instance execution; exiting gracefully stops all managed scripts and services (up to 5s timeout) without flashing console windows.

## License

[MIT](LICENSE) © 2026 WeiJie Ou
