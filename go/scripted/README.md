# Scripted

Lightweight desktop widget host that brings iOS [Scriptable](https://docs.scriptable.app/) JavaScript widgets to the Windows desktop (with clean platform abstractions for Linux and macOS in Phase 2).

## Requirements

- Windows 10 or Windows 11 (uses the built-in Microsoft Edge WebView2 runtime)
- Go 1.24+ to build

## Features

1. **System Tray Resident, Zero Console Window**
   - Launches cleanly with `-H=windowsgui` (no console window) and lives in the Windows system tray.
   - Single-instance guard: launching `scripted.exe` again opens the existing Manager window.
   - Closing the Manager hides it to the tray while all desktop widgets continue running and refreshing.

2. **Borderless Desktop Widgets**
   - Chromeless, borderless rounded windows (`WS_POPUP | WS_EX_TOOLWINDOW`) that stay out of your Taskbar and Alt+Tab switcher.
   - **Drag to Move**: grab anywhere on an unlocked widget to position it (with optional 8px / 16px grid snapping).
   - **Dynamic-Stretch Resize**: drag any edge or corner to scale the widget smoothly while retaining its chosen Scriptable size format (`config.widgetFamily` stays fixed). Aspect ratio is locked by default; hold `Shift` while resizing (or toggle *Lock Aspect Ratio*) for free X/Y stretching.
   - **Configurable Click Actions**: Refresh Widget, Open URL (optionally preferring `widget.url` / element `.url`), Run Command / App (e.g. `wt ssh racknerd`), Open Manager, or None.
   - **Window Layering**: Desktop (behind normal windows), Normal, or Always on Top, plus per-widget opacity and right-click context menu.

3. **High-Fidelity Scriptable Runtime**
   - Full modern JS (V8 with top-level `await`), `ListWidget`, `WidgetStack`, `WidgetText` (with `minimumScaleFactor` fitting), `WidgetImage`, `WidgetDate` (live ticking), `WidgetSpacer`, `Color`, `LinearGradient`, `Font`, `Point`, `Size`, `Rect`, `DrawContext` & `Path` (HiDPI Canvas), built-in vector `SFSymbol` library, `DateFormatter`, `RelativeDateTimeFormatter`, `Device`, `config`, `args.widgetParameter`, `Script`, `importModule`, and console logging.
   - **CORS-free `Request`** proxied through Go's `net/http`.
   - **Sandboxed Synchronous `FileManager`** (`local()` / `iCloud()`) persisted to disk.
   - **DPAPI-encrypted `Keychain`** on Windows.
   - **Native Local Windows Telemetry (`System.metrics()`)**: live CPU %, physical RAM, system drive usage, 64-bit network RX/TX bandwidth & link speed, uptime, battery status, and rolling activity history — showcased out of the box in the bundled `hello-scripted.js` monitor widget.
   - Supports all size formats: `small`, `medium`, `large`, `extraLarge`, `extraLargePortrait`, `accessoryRectangular`, `accessoryCircular`, and `accessoryInline`.

4. **Portable Storage**
   - Stores `widgets.json`, `settings.json`, `keychain.json`, `scripts/`, and `fs/` next to `scripted.exe` (falling back to `%APPDATA%\Scripted\` if the executable folder is read-only).
   - Supports `--minimized` and `--data-dir <path>` flags.

## Build

From `go/scripted`:

```powershell
./build.ps1
```

Builds:
- `./bin/win/x86/scripted.exe`
- `./bin/win/x64/scripted.exe`

Pass `-upx` to compress with UPX when available on `PATH`.
