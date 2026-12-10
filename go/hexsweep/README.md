# Hexsweep

Modern hexagonal Minesweeper desktop application for Windows, written in Go (`CGO_ENABLED=0`, `-H=windowsgui`, zero console window) with Edge WebView2.

## Features

- **Hexagonal Grid (6 Neighbors per Cell)**: Pointy-top even-r honeycomb geometry with exact hex hit-testing and luminous hover outlines.
- **Classic & Custom Presets**:
  - **Beginner**: `10×9` (`12` mines)
  - **Intermediate**: `16×14` (`32` mines)
  - **Expert**: `24×20` (`56` mines)
  - **Custom**: `6×6` up to `40×30` with configurable mine count and live density preview.
- **Smart Minesweeper Mechanics**: First-click safe neighborhood guarantee, BFS flood-fill wave animations, optional `?` question marks, middle-click / left+right / satisfied-number chording, **Restart Same Board**, and **Pause**.
- **Light & Dark Mode**: Instant theme switching (`Dark`, `Light`, or `Follow Windows`) synchronized with the native Windows titlebar and WebView2 background.
- **Procedural Sound Effects**: Built-in Web Audio API synthesizer for tile clicks, cascades, flags, chording, victory fanfare, and mine explosions, with mute and volume controls.
- **Statistics & Top Times**: Persisted per-difficulty games played, win rate, win streaks, and Top 5 fastest clear times in `%APPDATA%\Hexsweep\settings.json`.
- **Zoom & Pan**: Scroll wheel or `+` / `-` / `0` to zoom (`50%`–`200%` or Fit to Window) and drag to pan when zoomed in.

## Controls

- **Left Click**: Reveal tile (or chord on a satisfied revealed number)
- **Right Click**: Place / remove flag (cycles `?` when enabled in `View`)
- **Middle Click / Left + Right**: Chord around a revealed number
- **`F2` / `N`**: New Game
- **`R`**: Restart Same Board
- **`P`**: Pause / Resume
- **`M`**: Mute / Unmute Sound
- **`+` / `-` / `0`**: Zoom In / Zoom Out / Fit to Window

## Building from Source

- **Go 1.24+** (`CGO_ENABLED=0`)
- **PowerShell 7 (`pwsh`)**
- Optional: **MinGW `windres`** (embeds `hexsweep.ico`) and **UPX** (`-upx`)

```powershell
go test -v ./...
pwsh -NoProfile -ExecutionPolicy Bypass -File .\build.ps1
```

Outputs `./bin/win/x86/hexsweep.exe` and `./bin/win/x64/hexsweep.exe`.
