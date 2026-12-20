# Sudoku Solver & OCR v1.1

**Version:** 1.1 · **Author:** Kreft & Cursor · **Date:** 2026-12-19 · **Project Page:** [kreft.us/sudokusolve](https://kreft.us/sudokusolve/)

## Description

`Sudoku Solver & OCR` is a cross-platform desktop Sudoku app written in Go with Ebitengine. Fill the 9×9 grid so every row, column, and 3×3 box contains the digits 1–9, paste a screenshot or text grid from the clipboard, drag and drop an image or text puzzle onto the window, step through human-readable hints, or solve the whole puzzle instantly with uniqueness verification.

A pasted or dropped image is accepted only when it contains a full Sudoku grid. A cropped fragment is left off the board, and the status line says so.

## Features

- **Board & Live Highlighting** — Click a cell or move with the arrow keys. Gold digits are givens or OCR readings; green digits are placed by Hint or Solve. Selecting a cell shades its row/column/box crosshair and highlights matching digits. Duplicate conflicts highlight live in crimson red
- **Hint (Next Step)** — Places the easiest logical move one step at a time, attributing **Naked Singles**, **Hidden Singles** (Box/Row/Col), **Pointing Lines**, **Claiming Lines**, **Naked Pairs**, **Hidden Pairs**, and **X-Wings**. Supporting cells are outlined in amber so you can see why the deduction works
- **Solve Puzzle** — Fast bitmask + MRV backtracking solver that completes any legal board and checks whether the solution is unique
- **Two-Stage Clear / Reset & Undo** — If green solved/hinted digits or notes are present, the first click (**Reset Puzzle**) reverts back to the initial gold givens; clicking **Clear Grid** again empties the board. `Ctrl+Z` (or **Undo**) steps backward through up to 128 edits
- **Candidate Pencil Marks** — Toggle live auto-candidates with **Notes** or `N`. Add or remove manual notes on empty cells with `Shift+1–9` or right-clicking the on-screen keypad
- **Copy & Printable Export** — **Copy** (`Ctrl+C`) copies the current board as an 81-character puzzle string. **Save** (`Ctrl+S`) exports a clean high-contrast 990×990 white-background PNG (`sudoku-YYYYMMDD-HHMMSS.png`) ready for printing
- **Native Win32 Paste & Drag-and-Drop** — Instant clipboard image (`PNG` / `CF_DIB` / `CF_DIBV5`) and text paste without spawning a helper process on Windows, plus drag-and-drop support for `.png`, `.jpg`, or text puzzle files
- **Flexible Text Paste** — Supports 81-character puzzle strings (use `0`, `.`, `_`, `-`, `*`, or `x` for blanks), 9×9 multi-line grids (spaced, unspaced, or ASCII box-art tables), CSV/TSV, and 1D/2D arrays when at least five digits are present
- **Keypad Completion Indicators** — Aligned 3×3 keypad dims completed digits (`done`) and shows remaining counts for active digits
- **Difficulty Die** — Sits in the header, green by default. Left-click loads a random puzzle of the current difficulty (unfocused for clean screenshots). Right-click cycles difficulty and die color: green Easy, yellow Medium, red Hard, purple Diabolical. Each difficulty bundles 250 puzzles sampled from the public-domain [Sudoku Exchange Puzzle Bank](https://github.com/grantm/sudoku-exchange-puzzle-bank)

## Controls

| Context | Input | Action |
| ------- | ----- | ------ |
| Board | Click | Select a cell (clears hint outlines) |
| Board | Arrow keys | Move selection (wraps around edges) |
| Board | `Escape` | Unfocus selected cell & clear hint outlines |
| Board | `1–9` or numpad `1–9` | Enter a digit in the selected cell |
| Board | `Shift+1–9` | Toggle manual pencil-mark note in empty cell |
| Board | `0`, Backspace, or Delete | Clear the selected cell |
| Anywhere | `N` / **Notes** | Toggle automatic candidate pencil marks |
| Anywhere | `Ctrl+V` / **Paste** | Paste a screenshot or text grid from clipboard |
| Anywhere | `Ctrl+C` / **Copy** | Copy board as an 81-character string |
| Anywhere | `Ctrl+S` / **Save** | Save a printable 990×990 white-background PNG |
| Anywhere | `Ctrl+Z` / **Undo** | Undo the last board or note change |
| Anywhere | Drag & Drop | Load a `.png`/`.jpg` screenshot or text grid file |
| Buttons | **Hint (Next Step)** | Place the easiest next move and highlight supporting cells |
| Buttons | **Solve Puzzle** | Solve board and verify solution uniqueness |
| Buttons | **Reset Puzzle** / **Clear Grid** | Revert to givens first, then empty the board |
| Keypad | Left-click `1–9` | Enter that digit |
| Keypad | Right-click `1–9` | Toggle manual pencil-mark note for that digit |
| Keypad | **Erase Selected Cell** | Clear the selected cell |
| Die | Left-click | Load a random puzzle of the current difficulty |
| Die | Right-click | Next difficulty (Easy, Medium, Hard, Diabolical) and color |

## Paste and OCR

1. Copy a puzzle image (`Win+Shift+S`, then copy the region), or drag a `.png`/`.jpg` file onto the window.
2. Focus this window and press `Ctrl+V`, or click **Paste**.
3. The status line and progress card show OCR progress. Recognized givens are placed in gold with no cell focused.

The image needs a full 9×9 with visible grid lines. A fragment, blank image, or non-puzzle picture leaves the board as it was and reports **No Sudoku grid found in that image.**

Pasted text can be in any common format:

**Continuous 81-character string:**
```text
600050004050704020000690000090802450802000901034907060000028000060309080200070009
```

**9×9 multi-line grid (or with spaces):**
```text
82.6...91
..1..8263
3.621.8..
6..7.19.4
..4.5.1.6
1.9..6...
.13.62..9
4981..6..
.6.....1.
```

**ASCII box-drawing / table borders, CSV, or 1D/2D arrays:**
```text
+-------+-------+-------+
| 8 2 . | 6 . . | . 9 1 |
| . . 1 | . . 8 | 2 6 3 |
| 3 . 6 | 2 1 . | 8 . . |
+-------+-------+-------+
...
```

## Build

From the `go/sudokusolve` folder:

**All platforms (recommended)**

```powershell
pwsh -NoLogo -NoProfile -File ./build.ps1
```

Pass `-upx` to compress the binaries with [UPX](https://upx.github.io/).

**Quick local build**

```powershell
go build -ldflags "-H windowsgui" -o sudokusolve.exe .
```

Windows builds use `-H windowsgui` so a console window does not open with the app. If `sudoku.ico`, `sudoku.rc`, and `windres` are present, `build.ps1` embeds the icon.

**Tests & Vet**

```powershell
go vet ./...
go test -count=1 -timeout 90s .
```

### Binary output

| Platform | Path |
| -------- | ---- |
| Windows x86 | `bin/win/x86/sudokusolve.exe` |
| Windows x64 | `bin/win/x64/sudokusolve.exe` |
| Linux x86 | `bin/linux/x86/sudokusolve` |
| Linux amd64 | `bin/linux/amd64/sudokusolve` |

## Files

| File | Role |
| ---- | ---- |
| `main.go` | Window, vector UI, input, shortcuts, drag-and-drop, clipboard orchestration |
| `solver.go` | Bitmask + MRV backtracking solver, uniqueness counter, live conflict map |
| `hint.go` | Step-by-step human-technique hint engine with supporting-cell highlights |
| `export.go` | High-contrast 990×990 printable PNG renderer |
| `dib.go` | Architecture-safe 24/32-bit Windows DIB image decoder |
| `clipboard_windows.go` | Native Win32 `user32`/`kernel32` clipboard image reader |
| `ocr.go` | Grid detection and digit glyph recognition |
| `textgrid.go` | Flexible clipboard text parsing |
| `puzzles.go` / `puzzles.txt` | Difficulty die & 1,000 bundled puzzles (250 per tier) |
| `build.ps1` | Windows and Linux build script |
| `sudoku.ico` | Window icon |
| `README.md` / `README.html` | Documentation and in-browser viewer |
