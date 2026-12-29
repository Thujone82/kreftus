# GoLPy — Conway's Game of Life

**Version 1.2**

Desktop Python port of the [web Game of Life](https://kreft.us/gol/) with pygame.

**Author:** Kreft&Cursor

## Requirements

- Python 3.11+
- Dependencies: `pip install -r requirements.txt` (`pygame-ce` for GUI, `textual` for `-tui`)

## Quick start

```bash
cd python/gol
pip install -r requirements.txt
python gol.py
```

## Command-line options

| Flag | Description |
|------|-------------|
| `--mode wrapped\|infinite` | Grid mode (default: `wrapped`) |
| `--pattern` *NAME* | Load a built-in pattern on startup (e.g. `glider`, `gosper`) |
| `--speed` *N* | Simulation speed 10–200 (default: 100) |
| `--density low\|high` | TUI cell density: low (1 char/cell) or high (2 logical rows per char via `▄`) |
| `-tui` | Terminal UI (Textual); no pygame window |
| `-debug` | Log population and scope every 100 generations to stderr |

Examples:

```bash
python gol.py --mode infinite --pattern gosper
python gol.py --pattern pulsar --speed 150
python gol.py -tui
python gol.py -tui --mode infinite --pattern glider
python gol.py -tui --density high --mode infinite --pattern gosper
```

## Controls

| Action | Input |
|--------|-------|
| Play / Pause | **Space** or toolbar button |
| Step | Toolbar **Step** or **N** |
| Reset | Toolbar **Reset** or **R** |
| Toggle cell | Left-click on the grid |
| Pan | Drag on the grid (infinite always; wrapped when paused) |
| Zoom | Mouse wheel, toolbar slider, or **+** / **-** (wrapped: when paused only) |
| Pattern | Toolbar **Pattern..** → categorized scrollable list |
| Mode | Toolbar **Wrapped** / **Infinite** toggle |
| Save / Restore | **M+** / **MR** (in-memory snapshot) |
| Speed | Toolbar speed slider |
| HUD (Pop / Step) | **H** toggle corner overlay (on by default) |

### Terminal UI (`-tui`)

Launches a Textual setup screen (mode, pattern, speed), then uses the full terminal as the cell grid.

| Action | Input |
|--------|-------|
| Setup: mode | **W** wrapped / **I** infinite |
| Setup: pattern | **↑** / **↓** |
| Setup: speed | **←** / **→** |
| Setup: density | **D** toggle Low (1 char/cell) / High (2 rows/char via `▄`) |
| Setup: start | **Enter** or **S** |
| Setup: controls help | **C** |
| Play / Pause | **Space** |
| Step | **N** |
| Reset | **R** |
| Quit simulation | **Q** (returns to setup) |
| Pan (infinite) | Arrows or **WASD** (paused, or while running if follow off) |
| Toggle follow (infinite) | **F** |
| Speed (simulation) | **+** / **-** |
| HUD (Pop / Step) | **H** toggle corner overlay (on by default) |
| Edit / selection mode | **E** toggle (pauses; **T** toggles cell under cursor) |
| Save / restore layout | **,** save (M+) / **.** restore (MR) in-memory snapshot |
| Edit: move | Infinite — arrows/**WASD** pans field under fixed center cursor; wrapped — moves cursor on torus |
| Edit: coordinates | Stats bar shows `@ x,y` (logical cell) in edit mode |
| Controls overview | **C** (setup or simulation) |

Wrapped mode uses the terminal size as the toroidal grid. **High** density doubles logical rows (`▄`: background = upper cell, foreground = lower). Infinite follow pans one cell per 0.5s while the centroid stays on-screen, and snaps back if it leaves; press **F** to toggle (off by default). In simulation, **=** also increases speed (unshifted **+**).

Run `python gol.py --help` for pygame and TUI key reference, or `python gol_tui.py --help` / `gol-tui.exe --help` for terminal-only help.

## Modes

- **Wrapped** — Toroidal grid sized to the window aspect ratio with square cells (50 on the shorter axis; e.g. a 2:1 window is 100×50). Resizing before play recomputes the grid; window resize and zoom are disabled while running.
- **Infinite** — Sparse unbounded grid; pan and zoom freely at any time.

## Patterns

82 built-in patterns shared with the web edition, organized into 6 categories (Oscillators, Spaceships, Guns & Reflectors, Puffers & Rakes, Infinite Growth, Methuselahs & Seeds) with natural alphabetical sorting. Select from the pattern picker or pass `--pattern`.

## Build (Windows)

From `python/gol/`:

```powershell
./build.ps1              # gol.pyz, gol.exe, then gol-tui.exe
./build.ps1 -pyz         # gol.pyz only
./build.ps1 -exe         # gol.exe only (pygame GUI)
./build.ps1 -tui         # gol-tui.exe only (terminal, no pygame)
./build.ps1 -exe -upx    # optional UPX compression of gol.exe
```

| Output | Usage |
|--------|--------|
| `gol.exe` | Standalone GUI executable (PyInstaller + pygame, windowed / no console window) |
| `gol-tui.exe` | Standalone terminal executable (Textual only; console window for TUI mode) |
| `gol.pyz` | `python gol.pyz` — requires pygame-ce and textual installed |

Icon sources: `build/icon-32.ico` (Windows `.exe` shell icon) and `build/32x32.png` (pygame window title-bar icon).

## Changelog

### 1.2.0

- Expanded pattern library from 57 to 82 patterns (+25 classics including Simkin Glider Gun, Copperhead, Canada Goose, Weekender, Noah's Ark, Space Rake, Backrake 1, Blom, Bunnies, Queen/Twin Bees Shuttles, and Snark reflector), synced with the web edition
- Organized patterns into 6 categories with natural alphabetical sorting across GUI picker, TUI setup screen, and web dropdown
- Windowed `gol.exe` (`--noconsole`) and owned-console suppression for `gol.py`/`gol.pyz` GUI launches so console windows only open in TUI mode
- Excluded unused packages in `build.ps1`, cutting `gol.exe` and `gol-tui.exe` sizes by ~65%
- Clipped GUI playfield rendering to the inner canvas and thickened the animated border frame to 4px
- TUI high-density half-block display (`--density high` / **D**), edit mode (**E**/**T**), and HUD toggle (**H**)

### 1.1.0

- Terminal UI (Textual): setup screen, full-terminal simulation, `gol-tui.exe` build
- Controls help modal (**C**); infinite-mode follow toggle (**F**) and improved pan rules
- Dynamic wrapped grid (square cells, 50 on shorter axis); click/grid alignment fixes

### 1.0.0

- Initial Python port with pygame UI
- Wrapped and infinite modes, 57 patterns
- Play/pause/step, speed and zoom, pan, cell aging colors
- M+/MR memory save and restore
- zipapp and PyInstaller builds

## See also

- Web edition: [gol/](https://kreft.us/gol/)
- Technical reference for AI assistants: [cursor.md](cursor.md)
