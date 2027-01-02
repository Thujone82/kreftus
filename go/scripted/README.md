# Scripted

Lightweight desktop widget host that brings iOS [Scriptable](https://docs.scriptable.app/) JavaScript widgets to the Windows desktop (with clean platform abstractions for Linux and macOS in Phase 2).

## Requirements

- Windows 10 or Windows 11 (uses the built-in Microsoft Edge WebView2 runtime)
- Go 1.24+ to build

---

## Core Features

1. **System Tray Resident, Zero Console Window**
   - Launches cleanly with `-H=windowsgui` (zero console window) and lives in the Windows system tray.
   - Single-instance guard: launching `scripted.exe` again opens the existing Manager window.
   - Closing the Manager hides it to the tray while all desktop widgets continue running and refreshing.

2. **Borderless Desktop Widgets & Magnetic Alignment**
   - Chromeless, borderless rounded windows (`WS_POPUP | WS_EX_TOOLWINDOW`) hidden from the Taskbar and Alt+Tab switcher, isolated per Windows Virtual Desktop by default (with an option to pin across all desktops).
   - **Drag to Move & Magnetic Snapping**: Grab anywhere on an unlocked widget to position it. When **Magnetic Alignment Snap** is enabled (default), dragged widgets snap **live during drag** (`WM_MOVING`, cursor-anchored with zero drift and a cyan rim indicator) within `18 px` to sibling widget edges, consistent `12 px` gutters, centers, and monitor work-area margins (`16 px`), falling back to `0 / 8 / 16 px` grid snapping. Hold `Shift` while dragging to bypass snapping.
   - **Dynamic-Stretch Resize**: Drag any edge or corner to scale smoothly while preserving the widget's `config.widgetFamily`. Aspect ratio is locked by default; hold `Shift` while resizing (or toggle *Lock Aspect Ratio*) for free X/Y stretching.
   - **Click-Through (Ghost Mode)**: Enable *Click-through (Ghost mode)* in the Widget Editor or right-click menu so desktop widgets let mouse clicks pass cleanly through to windows/desktop icons underneath. Ghost widgets automatically become clickable again while **Widget Peek** is active!
   - **Display, DPI & Theme Awareness**: Automatically recovers widgets stranded off-screen when monitors are unplugged (`WM_DISPLAYCHANGE`), updates corner regions and scale on per-monitor DPI changes (`WM_DPICHANGED`), and re-renders `Color.dynamic(...)` widgets live when Windows switches Dark/Light mode.
   - **Window Layering**: Desktop (behind normal windows), Normal, or Always on Top, plus per-widget opacity and right-click context menu.

3. **Smart Stacks (iOS-Style Multi-Script Widgets)**
   - Combine multiple scripts—or multiple instances of the same script with different `args.widgetParameter` values—inside a **single** desktop widget window backed by one WebView2 instance and a pre-rendered card pool for instant, zero-flicker transitions.
   - Click **+ Stack** in the Widget Editor to promote any existing widget into a Smart Stack while preserving its geometry, placement, and styling.
   - **Manual Interaction Controls (Option 2 Model)**:
     - **Unlocked widgets:** Left-dragging moves the window cleanly on the desktop; mouse wheel / trackpad scroll and clicking the stack page dots switch cards anytime.
     - **Locked widgets:** Check **Lock position & size** (or toggle *Lock All Widgets*) and left-dragging along your chosen axis (**Vertical: Up/Down** or **Horizontal: Left/Right**) scrubs cards 1:1 with inertia snap!
     - Right-click context menu also provides **Next Card**, **Previous Card**, **Refresh Active Card**, **Refresh All Cards**, and **Pause Stack Rotation**.
   - **Rotation Modes**:
     - **Manual Only:** Cards stay where you put them until you swipe, scroll, click a dot, or use a `scripted://stack/...` button.
     - **Auto Interval:** Cycles automatically on a configurable cadence (`10s`–`5m`), pausing automatically while hovering and for a configurable cooldown after manual swipes.
     - **Smart Rotation (Time Windows & Script Relevance):**
       - Set optional local **Smart Window Start / End (`HH:MM`)** per card (supports overnight spans such as `22:00` to `06:00`), so morning, work, and evening widgets surface at the right time of day.
       - Return a numeric relevance score (`0`–`100`) from any script via `widget.relevance = 90` or `Script.setRelevance(90)` to immediately promote urgent alerts (severe weather, high CPU, offline server, live match) to the front of the stack until the condition clears!

```javascript
// Smart Stack Relevance Example (0..100)
const m = System.metrics();
const w = new ListWidget();
w.addText(`CPU: ${Math.round(m.cpuPct)}%`);

if (m.cpuPct >= 85) {
  // Automatically surfaces this card when Smart Rotation is enabled
  w.relevance = 95; // or Script.setRelevance(95)
} else {
  w.relevance = 0;
}
Script.setWidget(w);
Script.complete();
```

4. **Interactive In-Widget Actions (`scriptable://` & `scripted://` Protocols)**
   - Set `.url` on any `ListWidget`, `WidgetStack`, `WidgetText`, or `WidgetImage` to a **`scriptable://`** URL (for full iOS + Windows cross-compatibility) or a **`scripted://`** URL (for Windows desktop host & Smart Stack controls):

| Action URL | Scope | Behavior |
| --- | --- | --- |
| `scriptable:///run/<Name>?action=foo&k=v` (or `?scriptName=<Name>`) | Cross-platform (iOS + Windows) | Re-runs the card silently in-place on Scripted with `args.queryParameters` & `args.actionParameter = "foo"` (and runs `<Name>` on iOS Scriptable) |
| `scriptable:///open/<Name>` | Cross-platform | Opens the Scripted Manager Scripts tab to edit `<Name>` |
| `scripted://run?action=foo&k=v` | Windows Scripted | Re-runs the current card immediately with `args.actionParameter` and `args.actionQuery` |
| `scripted://refresh` | Windows Scripted | Re-runs the active card immediately |
| `scripted://refresh-all` | Windows Scripted | Refreshes all visible desktop widgets |
| `scripted://stack/next` / `scripted://stack/prev` | Windows Scripted | Advances or steps back in a Smart Stack |
| `scripted://stack/goto?index=2` | Windows Scripted | Jumps directly to card `index` (or `?card=Label`) |
| `scripted://stack/toggle-pause` | Windows Scripted | Pauses or resumes Smart Stack auto-rotation |
| `scripted://manager` | Windows Scripted | Opens the Scripted Manager focused on this widget |
| `scripted://peek/dismiss` | Windows Scripted | Exits Widget Peek overlay if currently active |

   - Use `Script.actionURL(action, params)` to build cross-compatible `scriptable:///run/<ScriptName>?action=...` URLs automatically (while built-in desktop commands like `"refresh"` or `"stack/next"` emit `scripted://...`):

```javascript
// Cross-platform Interactive Mode Toggle (works on iOS Scriptable & Windows Scripted)
const fm = FileManager.local();
const statePath = fm.joinPath(fm.documentsDirectory(), "mode.txt");
let mode = fm.fileExists(statePath) ? fm.readString(statePath) : "cpu";

const q = (args && (args.actionQuery || args.queryParameters)) || {};
const act = (args && args.actionParameter) || q.action || null;
if (act === "set-mode" && q.tab) {
  mode = q.tab;
  fm.writeString(statePath, mode);
}

const mkAction = (tab) =>
  typeof Script.actionURL === "function"
    ? Script.actionURL("set-mode", { tab }) // -> scriptable:///run/<script>?action=set-mode&tab=...
    : `scriptable:///run/${encodeURIComponent(Script.name().replace(/\.js$/i, ""))}?action=set-mode&tab=${encodeURIComponent(tab)}`;

const w = new ListWidget();
const bar = w.addStack();
bar.layoutHorizontally();
bar.spacing = 8;

const btnCpu = bar.addText("CPU");
btnCpu.url = mkAction("cpu");

const btnNet = bar.addText("NET");
btnNet.url = mkAction("net");

w.addSpacer(8);
w.addText(`Active view: ${mode.toUpperCase()}`);
Script.setWidget(w);
Script.complete();
```

5. **Global "Widget Peek" Overlay**
   - Because desktop widgets sit neatly behind open applications (`Desktop` layer), press **`Ctrl+Alt+W`** (configurable in Settings or clickable from the System Tray and Manager top bar) to float all widgets on your active Virtual Desktop above open windows.
   - Swipe Smart Stacks, click `scripted://` buttons, and check telemetry—then press the hotkey again or hit **`Esc`** to drop them cleanly back behind your apps.

6. **High-Fidelity Scriptable Runtime & Resilience**
   - Full modern JS (V8 with top-level `await`), `ListWidget`, `WidgetStack`, `WidgetText` (with `minimumScaleFactor` fitting), `WidgetImage`, `WidgetDate` (live ticking), `WidgetSpacer`, `Color`, `LinearGradient`, `Font`, `Point`, `Size`, `Rect`, `DrawContext` & `Path` (HiDPI Canvas supporting network, file, and `SFSymbol` images), built-in vector `SFSymbol` library, `DateFormatter`, `RelativeDateTimeFormatter`, `Device`, `config`, `args.widgetParameter`, `args.actionParameter`, `args.actionQuery`, `Script`, `importModule`, and console logging.
   - **Stale-While-Error & Execution Timeout**: Transient errors keep displaying the last good widget render with a subtle corner `!` retry badge and capped backoff (`15s → 45s → 2m`). Hung scripts are cleanly aborted by a configurable timeout (`45s` default).
   - **Native Windows `Notification` & `Pasteboard` APIs**: Schedule immediate or delayed Windows tray/toast notifications (`title`, `subtitle`, `body`, `openURL`, `setTriggerDate()`, `schedule()`), and read/write the real Windows clipboard via `Pasteboard`.
   - **CORS-free `Request` (with Multipart & Redirect Hooks)** proxied through Go's `net/http`.
   - **Automatic Live Reload (`scripts/` Watcher)**: Editing `.js` files externally (or updating shared `importModule` helpers) automatically refreshes affected widgets and Smart Stack cards.
   - **Sandboxed Synchronous `FileManager`** (`local()` / `iCloud()`) persisted to disk.
   - **DPAPI-encrypted `Keychain`** on Windows (with a Keychain Secrets manager in Settings).
   - **Native Local Windows Telemetry (`System.metrics()`)**: live CPU %, physical RAM, system drive usage, 64-bit network RX/TX bandwidth & link speed, uptime, battery status, and rolling activity history — showcased out of the box in `hello-scripted.js`.
   - Supports all size formats: `small`, `medium`, `large`, `extraLarge`, `extraLargePortrait`, `accessoryRectangular`, `accessoryCircular`, and `accessoryInline`.

7. **One-Click Self-Updater, Memory Efficiency, Layout Profiles & Portable Backups**
   - **Passive Update Checks & SHA-256 Verified Self-Updater**: Opt-in daily background check shows a Settings badge, tray **Update Available** item, and release notes in Settings. Self-updater verifies `SHA-256`, preserves CLI flags (`--data-dir`, `--minimized`), caps wait retries, and rolls back automatically if swapping `scripted.exe` fails.
   - **Explorer-Restart Recovery & Ultra-Low Memory Architecture**: Automatically re-registers the system tray icon on `TaskbarCreated` broadcasts, consolidates all widgets into a single shared WebView2 renderer with in-process GPU/network services and `MemoryUsageTargetLevel = Low`, tears down the Manager WebView2 completely when closed to the tray, hibernates hidden/off-desktop widgets, mounts `DrawContext` canvases directly without base64 PNG round-trips, and trims idle Go/OS working sets (~94% lower RAM usage).
   - **Manager Power Tools**: Script editor line numbers, `Tab`/`Shift+Tab` indent, `Ctrl+F` find, `Ctrl+/` comment toggle, clickable preview error line jumping, preview `widgetParameter` input, safe script delete confirmation showing referencing widgets, Console source filter/search/copy, and Keychain management.
   - **Desktop Layout Profiles**: Save named desktop widget/stack arrangements (e.g., *Work*, *Gaming*, *Minimal*) and switch between them from Settings or directly from the **System Tray → Profiles** menu.
   - **Portable `.zip` Backup & Restore**: Export/import all scripts, widgets, Smart Stacks, profiles, settings, and `FileManager` data in one zip archive (Keychain excluded by default; warns before importing backups containing `command` click actions).
   - Stores data next to `scripted.exe` (falling back to `%APPDATA%\Scripted\` if the folder is read-only), with `--minimized` and `--data-dir <path>` CLI flags.

---

## Build

From `go/scripted`:

```powershell
./build.ps1
```

Builds and hashes:
- `./bin/win/x86/scripted.exe`
- `./bin/win/x64/scripted.exe`
- `./version.json` (version, commit SHA, build timestamp, and SHA-256 checksums for `386` and `amd64`)

Pass `-upx` to compress with UPX when available on `PATH`.
