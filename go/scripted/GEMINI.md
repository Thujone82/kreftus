# Gemini Project File

## Project: Scripted (Go Edition)

**Author:** Kreft&Gemini
**Current Version:** 1.1.2

---

### Versioning Rule

- **Format:** `major.minor.revision` (currently `1.1.2`).
- **Automatic Revision Bump:** Always advance the `revision` (patch) number on every update to Scripted without asking (e.g., `1.1.0` -> `1.1.1` -> `1.1.2`).
- **Minor / Major Bumps:** Only advance `minor` or `major` when explicitly directed by the user.
- **Files to Keep in Sync:**
  - `types.go` (`appVersion`)
  - `web/manager/index.html` (`#upd-current-ver` placeholder)
  - `web/manager/app.js` (`state.appVersion` fallback)
  - `C:\kreftus\scripted\index.html` (`<h2>Scripted v...</h2>`)
  - `C:\kreftus\index.html` (`<h2>Scripted v...</h2>`)
  - Note: `runtime_proxy.go` derives its `User-Agent` header dynamically from `appVersion`.

---

### Description

**Scripted** is a lightweight Windows desktop application written in Go (`-H=windowsgui`, zero console window, Edge WebView2, system tray resident) that brings iOS Scriptable (`docs.scriptable.app`) JavaScript widgets to the Windows desktop. Standalone `.js` scripts run inside chromeless, borderless desktop widget windows managed from the Scripted Manager UI.

### Architecture & Key Functionality

- **System Tray & Manager Window:** Auto-hides the Manager on launch once at least one widget is configured; accessible via the system tray icon or widget context menu.
- **Desktop Widgets (`widget_window_windows.go`, `host_windows.go`):** Chromeless, rounded Edge WebView2 windows hidden from the Taskbar and Alt+Tab, with smooth drag positioning, symmetrical grid snapping on drop, 8-edge dynamic scaling, 5-second temporary surfacing for **Locate** / **Center Widget**, and per-Virtual-Desktop isolation via a registry watcher (`RegNotifyChangeKeyValue`).
- **Scriptable Runtime (`web/widget/`, `runtime_proxy.go`):** Top-level `await`, `ListWidget` / `WidgetStack`, HiDPI Canvas `DrawContext`, built-in vector `SFSymbol` library, CORS-free Go HTTP `Request` proxy, persistent sandboxed `FileManager`, and DPAPI `Keychain`.
- **Update Check (`update.go`, `server.go`, `version.json`):** Fetches `https://kreft.us/go/scripted/version.json` via `POST /api/check-update` to compare semantic versions (`major.minor.revision`), with best-effort GitHub commit summary enrichment.
- **Cross-Platform Abstraction (`platform.go`, `host_other.go`, `sysinfo_other.go`):** Structured for Phase 2 Linux/macOS support.

### Build & Test

- **Test:** `go test -v ./...`
- **Build:** `pwsh -NoProfile -ExecutionPolicy Bypass -File ./build.ps1`
  - Produces `./bin/win/x86/scripted.exe` and `./bin/win/x64/scripted.exe` with `-X main.buildCommit` and `-X main.buildTime` injected via `-ldflags`.
  - Auto-generates `version.json` with the current `appVersion` from `types.go`, `buildTime`, and `commit` for update checks.

### Source Layout

- `main.go`, `controller.go`, `server.go`, `scheduler.go`, `store.go`, `types.go`: Core app lifecycle, HTTP API/UI server, widget refresh scheduler, persistent store, and shared types.
- `runtime_proxy.go`, `sysinfo.go`, `sysinfo_windows.go`, `sysinfo_other.go`, `update.go`: Runtime HTTP proxy, system metrics, and GitHub update checker.
- `host_windows.go`, `host_other.go`, `widget_window_windows.go`, `tray_windows.go`, `dialogs_windows.go`, `procs_windows.go`, `platform.go`: OS host, WebView2 widget windows, tray menu, native dialogs, and platform interfaces.
- `web/manager/`, `web/widget/`: Embedded Manager UI and Scriptable widget runtime frontend.
- `build.ps1`, `scripted.rc`, `scripted.ico`, `scripted.png`: Windows build script, resources, and icons.
- `README.md`, `README.html`, `GEMINI.md`: User documentation and internal project reference.
