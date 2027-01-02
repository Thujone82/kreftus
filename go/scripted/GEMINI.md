# Gemini Project File

## Project: Scripted (Go Edition)

**Author:** Kreft&Gemini
**Current Version:** 1.3.1

---

### Versioning Rule

- **Format:** `major.minor.revision` (currently `1.3.1`).
- **Automatic Revision Bump:** Always advance the `revision` (patch) number on every update to Scripted without asking (e.g., `1.2.0` -> `1.2.1` -> `1.2.2`).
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

**Scripted** is a lightweight Windows desktop application written in Go (`-H=windowsgui`, zero console window, Edge WebView2, system tray resident) that brings iOS Scriptable (`docs.scriptable.app`) JavaScript widgets and Smart Stacks to the Windows desktop. Standalone `.js` scripts run inside chromeless, borderless desktop widget windows managed from the Scripted Manager UI.

### Architecture & Key Functionality

- **System Tray & Manager Window:** Auto-hides the Manager on launch once at least one widget is configured; recovers automatically on `TaskbarCreated` (Explorer restarts) and wake; accessible via the system tray icon, tray **Profiles** / **Peek Widgets** / **Update Available** menu, or widget context menu.
- **Desktop Widgets & Magnetic Snap (`widget_window_windows.go`, `snap.go`, `host_windows.go`):** Chromeless, rounded Edge WebView2 windows hidden from the Taskbar and Alt+Tab, consolidated into a shared single-renderer + in-process GPU/Network WebView2 architecture with `ICoreWebView2_19` low-memory target mode, Manager WebView2 teardown on close, 20s off-desktop widget hibernation, cursor-anchored live `WM_MOVING` magnetic edge snapping (`18 px` threshold, cyan rim feedback, grid fallback, `Shift` bypass), **Click-Through (Ghost mode)** (`WS_EX_TRANSPARENT`, disabled during Peek), `WM_DISPLAYCHANGE` off-screen clamping, `WM_DPICHANGED` scaling, `WM_SETTINGCHANGE` live dark/light sync, 8-edge dynamic scaling, 5-second **Locate** surfacing, global **Widget Peek** hotkey (`hotkey.go`, default `Ctrl+Alt+W` + `Esc` dismiss), and per-Virtual-Desktop isolation (`RegNotifyChangeKeyValue`).
- **Smart Stacks (`stack.go`, `scheduler.go`, `web/widget/host.js`):** Single-WebView2 pre-rendered zero-flicker card pool supporting Option 2 gestures (unlocked drags move window, locked drags swipe vertical/horizontal cards; mouse wheel & page dots work anytime), Manual / Auto Interval / Smart rotation (time-of-day windows `scheduleStart`–`scheduleEnd` and script-driven `widget.relevance` / `Script.setRelevance`), and per-card scheduling (`widgetID:itemID`).
- **Interactive `scriptable://` & `scripted://` Actions & Scriptable Runtime (`web/widget/`, `runtime_proxy.go`, `notifications.go`, `watcher_windows.go`):** Top-level `await`, `ListWidget` / `WidgetStack`, HiDPI Canvas `DrawContext` (network/file/`SFSymbol` image support), built-in vector `SFSymbol` library, `Script.actionURL()`, `args.actionParameter`, `args.actionQuery`, `args.queryParameters`, stale-while-error rendering with retry backoff, configurable execution timeout (`AbortController`), automatic `scripts/` folder live reload (including `importModule` dependents), Windows Toast/Balloon `Notification` API, real `Pasteboard` clipboard bridge, CORS-free Go HTTP `Request` proxy (with multipart & redirect hooks), persistent sandboxed `FileManager`, and DPAPI `Keychain` (+ UI manager).
- **Update Check & Self-Updater (`update.go`, `selfupdate_windows.go`, `version.json`, `release_notes.json`):** Compares semantic versions against `https://kreft.us/go/scripted/version.json`, performs opt-in daily passive checks with tray badge and release notes, verifies `amd64` / `386` SHA-256 hashes, swaps `scripted.exe` with CLI arg preservation, capped retries, and automatic rollback.
- **Profiles & Portable Backups (`profiles.go`, `backup.go`):** Named widget/stack layout profiles (`profiles.json`) switchable live, plus `.zip` archive export/import with zip-slip validation, optional Keychain inclusion, and command-action safety confirmation.
- **Cross-Platform Abstraction (`platform.go`, `host_other.go`, `sysinfo_other.go`, `selfupdate_other.go`):** Structured for Phase 2 Linux/macOS support.

### Build & Test

- **Test:** `go test -v ./...`
- **Build:** `pwsh -NoProfile -ExecutionPolicy Bypass -File ./build.ps1`
  - Produces `./bin/win/x86/scripted.exe` and `./bin/win/x64/scripted.exe` with `-X main.buildCommit` and `-X main.buildTime` injected via `-ldflags`.
  - Auto-generates `version.json` with the current `appVersion` from `types.go`, `buildTime`, `commit`, and `sha256` (`amd64`, `386`) hashes.

### Source Layout

- `main.go`, `controller.go`, `server.go`, `scheduler.go`, `store.go`, `types.go`: Core app lifecycle, HTTP API/UI server, widget & card refresh scheduler, persistent store, and shared types.
- `stack.go`, `hotkey.go`, `snap.go`, `profiles.go`, `backup.go`: Smart Stack scheduling logic, hotkey parsing, magnetic alignment snapping, layout profiles, and portable zip backups.
- `runtime_proxy.go`, `sysinfo.go`, `sysinfo_windows.go`, `sysinfo_other.go`, `update.go`, `selfupdate_windows.go`, `selfupdate_other.go`: Runtime HTTP proxy, system metrics, GitHub/manifest update checker, and Windows self-updater.
- `host_windows.go`, `host_other.go`, `widget_window_windows.go`, `tray_windows.go`, `dialogs_windows.go`, `procs_windows.go`, `platform.go`: OS host, WebView2 widget windows, tray menu, native dialogs, global hotkeys, and platform interfaces.
- `web/manager/`, `web/widget/`: Embedded Manager UI and Scriptable + Smart Stack widget runtime frontend.
- `build.ps1`, `version.json`, `scripted.rc`, `scripted.ico`, `scripted.png`: Windows build script, release manifest, resources, and icons.
- `README.md`, `README.html`, `GEMINI.md`: User documentation and internal project reference.
