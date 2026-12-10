# Gemini Project File

## Project: Hexsweep (Go Edition)

**Author:** Kreft&Gemini
**Current Version:** 0.1.0

---

### Versioning Rule

- **Format:** `major.minor.revision` (currently `0.1.0`).
- **Automatic Revision Bump:** Always advance the `revision` (patch) number on every update to Hexsweep without asking (e.g., `0.1.0` -> `0.1.1` -> `0.1.2`).
- **Minor / Major Bumps:** Only advance `minor` or `major` when explicitly directed by the user.
- **Files to Keep in Sync:**
  - `types.go` (`appVersion`)
  - `web/index.html` (`#about-version` fallback text)
  - `GEMINI.md` (`Current Version`)

---

### Description

**Hexsweep** is a modern hexagonal Minesweeper desktop application written in Go (`CGO_ENABLED=0`, `-H=windowsgui`, zero console window, Edge WebView2). Gameplay takes place on a pointy-top even-r hexagonal honeycomb grid where each interior tile has 6 neighbors.

### Architecture & Key Functionality

- **Hex Engine (`game.go`, `types.go`):** Pointy-top even-r 6-neighbor adjacency, guaranteed first-click safe island, BFS flood-fill cascades, flagging & optional `?` marks, chording, same-board restart, and pause timer exclusion.
- **Persistence (`store.go`):** Atomic JSON storage in `%APPDATA%\Hexsweep\settings.json` (or `-data-dir`) for theme, sound, zoom, custom board dimensions, and per-difficulty win streaks & top 5 best times.
- **Local Server (`server.go`):** Serves embedded `web/` assets and token-authenticated `/api/*` endpoints over `127.0.0.1:0`.
- **Platform Host (`platform.go`, `host_windows.go`, `procs_windows.go`, `host_other.go`):** Phase 1 Windows Win32 + Edge WebView2 host with Per-Monitor V2 DPI, `MAINICON`, and DWM dark/light titlebar synchronization; structured for Phase 2 Linux (`purego` GTK3 + WebKit2GTK) support.
- **Frontend & Audio (`web/index.html`, `web/app.css`, `web/app.js`, `web/audio.js`):** HiDPI `<canvas>` hex renderer with wave reveal animations, Dark/Light/Follow-Windows themes, and zero-dependency Web Audio API procedural sound effects.

### Build & Test

- **Test:** `go test -v ./...`
- **Build:** `pwsh -NoProfile -ExecutionPolicy Bypass -File ./build.ps1`
  - Produces `./bin/win/x86/hexsweep.exe` and `./bin/win/x64/hexsweep.exe` with `-X main.buildCommit` and `-X main.buildTime` injected via `-ldflags`.
  - Auto-generates `version.json` with `appVersion`, `buildTime`, and `commit`.
