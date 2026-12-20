package main

import (
	"bytes"
	"flag"
	"fmt"
	"image"
	"image/color"
	_ "image/jpeg"
	"image/png"
	"io/fs"
	"log"
	"math/rand/v2"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/atotto/clipboard"
	"github.com/hajimehoshi/ebiten/v2"
	"github.com/hajimehoshi/ebiten/v2/inpututil"
	"github.com/hajimehoshi/ebiten/v2/text"
	"github.com/hajimehoshi/ebiten/v2/vector"
	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gobold"
	"golang.org/x/image/font/gofont/goregular"
	"golang.org/x/image/font/opentype"
)

const (
	appVersion = "1.1"

	winW = 800
	winH = 561

	headerH = 34
	statusY = 516
	statusH = 45

	gridLeft = 40
	gridTop  = 54
	cellSize = 50
	gridSize = 9 * cellSize

	panelX = 520
	panelW = 240

	mainBtnH  = 38
	hintBtnY  = 54
	solveBtnY = 100
	splitRowY = 146
	splitBtnW = 115
	splitGap  = 10

	utilRowY  = 192
	utilBtnH  = 30
	undoBtnX  = 520
	undoBtnW  = 55
	notesBtnX = 581
	notesBtnW = 56
	copyBtnX  = 643
	copyBtnW  = 56
	saveBtnX  = 705
	saveBtnW  = 55

	kpLeft = 520
	kpTop  = 248
	kpW    = 74
	kpH    = 64
	kpGapX = 9
	kpGapY = 8

	eraseBtnY = 466
	eraseBtnH = 38

	maxUndoHistory = 128
)

var (
	digitFace      font.Face
	buttonFace     font.Face
	smallBtnFace   font.Face
	headerFace     font.Face
	uiFace         font.Face
	noteFace       font.Face
	printDigitFace font.Face
)

func init() {
	reg, err := opentype.Parse(goregular.TTF)
	if err != nil {
		log.Fatal(err)
	}
	bold, err := opentype.Parse(gobold.TTF)
	if err != nil {
		log.Fatal(err)
	}
	digitFace = mustFace(reg, 30)
	buttonFace = mustFace(reg, 16)
	smallBtnFace = mustFace(reg, 13)
	headerFace = mustFace(bold, 15)
	uiFace = mustFace(reg, 13)
	noteFace = mustFace(reg, 11)
	printDigitFace = mustFace(bold, 52)
}

func mustFace(f *opentype.Font, size float64) font.Face {
	face, err := opentype.NewFace(f, &opentype.FaceOptions{
		Size:    size,
		DPI:     72,
		Hinting: font.HintingFull,
	})
	if err != nil {
		log.Fatal(err)
	}
	return face
}

// Board state
type Board [9][9]int

type boardSnapshot struct {
	grid    Board
	initial [9][9]bool
	notes   [9][9]uint16
}

type App struct {
	grid          Board
	initial       [9][9]bool
	notes         [9][9]uint16
	showAutoNotes bool
	undoStack     []boardSnapshot

	selectedRow    int
	selectedCol    int
	hintTarget     *cellCoord
	hintPeers      []cellCoord
	statusMsg      string
	statusColor    color.RGBA
	screenshotPath string
	frameCount     int

	pasteMu      sync.Mutex
	pasteGen     int
	pasteBusy    bool
	pasteDone    bool
	pasteFrac    float64
	pasteStage   string
	pasteLabel   string
	pasteApply   pasteOutcome
	uiPasteBusy  bool
	uiPasteFrac  float64
	uiPasteStage string
	uiPasteLabel string

	die        dieLevel
	lastPuzzle [dieLevelCount]int
	hoverDie   bool
	hoverX     int
	hoverY     int
}

type pasteOutcome struct {
	msg   string
	color color.RGBA
	board Board
	fill  bool
}

func NewApp(screenshotPath string) *App {
	a := &App{
		selectedRow:    -1,
		selectedCol:    -1,
		statusMsg:      "Welcome! Click cells or drag & drop a puzzle image/file. Paste with Ctrl+V.",
		statusColor:    color.RGBA{180, 200, 230, 255},
		screenshotPath: screenshotPath,
	}
	for i := range a.lastPuzzle {
		a.lastPuzzle[i] = -1
	}
	return a
}

func (a *App) clearHintHighlight() {
	a.hintTarget = nil
	a.hintPeers = nil
}

func (a *App) pushUndo() {
	snap := boardSnapshot{
		grid:    a.grid,
		initial: a.initial,
		notes:   a.notes,
	}
	if n := len(a.undoStack); n > 0 && a.undoStack[n-1] == snap {
		return
	}
	if len(a.undoStack) >= maxUndoHistory {
		copy(a.undoStack, a.undoStack[1:])
		a.undoStack[len(a.undoStack)-1] = snap
		return
	}
	a.undoStack = append(a.undoStack, snap)
}

func (a *App) undo() {
	if len(a.undoStack) == 0 {
		a.statusMsg = "Nothing to undo."
		a.statusColor = color.RGBA{180, 200, 230, 255}
		return
	}
	snap := a.undoStack[len(a.undoStack)-1]
	a.undoStack = a.undoStack[:len(a.undoStack)-1]
	a.grid = snap.grid
	a.initial = snap.initial
	a.notes = snap.notes
	a.clearHintHighlight()
	a.statusMsg = "Undid last action."
	a.statusColor = color.RGBA{190, 215, 245, 255}
}

func (a *App) hasResettableProgress() bool {
	hasInitial := false
	hasProgress := false
	for r := 0; r < 9; r++ {
		for c := 0; c < 9; c++ {
			if a.initial[r][c] {
				hasInitial = true
			} else if a.grid[r][c] != 0 {
				hasProgress = true
			}
			if a.notes[r][c] != 0 {
				hasProgress = true
			}
		}
	}
	return hasInitial && hasProgress
}

func (a *App) hasAnyContent() bool {
	for r := 0; r < 9; r++ {
		for c := 0; c < 9; c++ {
			if a.grid[r][c] != 0 || a.initial[r][c] || a.notes[r][c] != 0 {
				return true
			}
		}
	}
	return false
}

func (a *App) clearPeerNotes(row, col, val int) {
	bit := uint16(1 << uint(val))
	for i := 0; i < 9; i++ {
		a.notes[row][i] &^= bit
		a.notes[i][col] &^= bit
	}
	br, bc := (row/3)*3, (col/3)*3
	for dr := 0; dr < 3; dr++ {
		for dc := 0; dc < 3; dc++ {
			a.notes[br+dr][bc+dc] &^= bit
		}
	}
}

func (a *App) placeUserDigit(row, col, val int) {
	if row < 0 || col < 0 || val < 1 || val > 9 {
		return
	}
	if a.grid[row][col] == val && a.initial[row][col] {
		return
	}
	a.pushUndo()
	a.grid[row][col] = val
	a.initial[row][col] = true
	a.notes[row][col] = 0
	a.clearPeerNotes(row, col, val)
	a.clearHintHighlight()
	a.statusMsg = fmt.Sprintf("Entered %d at (%d, %d)", val, row+1, col+1)
	a.statusColor = color.RGBA{200, 220, 240, 255}
}

func (a *App) toggleManualNote(row, col, val int) {
	if row < 0 || col < 0 || val < 1 || val > 9 {
		return
	}
	if a.grid[row][col] != 0 {
		a.statusMsg = "Clear the cell first to add pencil-mark notes."
		a.statusColor = color.RGBA{235, 200, 120, 255}
		return
	}
	a.pushUndo()
	bit := uint16(1 << uint(val))
	a.notes[row][col] ^= bit
	a.clearHintHighlight()
	if (a.notes[row][col] & bit) != 0 {
		a.statusMsg = fmt.Sprintf("Added note %d at (%d, %d)", val, row+1, col+1)
	} else {
		a.statusMsg = fmt.Sprintf("Removed note %d at (%d, %d)", val, row+1, col+1)
	}
	a.statusColor = color.RGBA{165, 200, 240, 255}
}

func (a *App) clearCell(row, col int) {
	if row < 0 || col < 0 {
		return
	}
	if a.grid[row][col] == 0 && !a.initial[row][col] && a.notes[row][col] == 0 {
		return
	}
	a.pushUndo()
	a.grid[row][col] = 0
	a.initial[row][col] = false
	a.notes[row][col] = 0
	a.clearHintHighlight()
	a.statusMsg = fmt.Sprintf("Cleared cell (%d, %d)", row+1, col+1)
	a.statusColor = color.RGBA{200, 220, 240, 255}
}

func (a *App) toggleAutoNotes() {
	a.showAutoNotes = !a.showAutoNotes
	if a.showAutoNotes {
		a.statusMsg = "Candidate auto-notes ON. (Press N or Notes to toggle)"
		a.statusColor = color.RGBA{120, 210, 255, 255}
	} else {
		a.statusMsg = "Candidate auto-notes OFF. (Shift+1-9 or right-click keypad for manual notes)"
		a.statusColor = color.RGBA{180, 200, 230, 255}
	}
}

func (a *App) copyGrid() {
	hasDigit := false
	var sb strings.Builder
	sb.Grow(81)
	for r := 0; r < 9; r++ {
		for c := 0; c < 9; c++ {
			v := a.grid[r][c]
			if v != 0 {
				hasDigit = true
			}
			sb.WriteByte(byte('0' + v))
		}
	}
	if !hasDigit {
		a.statusMsg = "Board is empty — nothing to copy."
		a.statusColor = color.RGBA{255, 195, 110, 255}
		return
	}
	if err := clipboard.WriteAll(sb.String()); err != nil {
		a.statusMsg = fmt.Sprintf("Failed to copy to clipboard: %v", err)
		a.statusColor = color.RGBA{255, 120, 120, 255}
		return
	}
	a.statusMsg = "Copied 81-character puzzle string to clipboard!"
	a.statusColor = color.RGBA{100, 255, 140, 255}
}

func (a *App) exportPNG() {
	filename := fmt.Sprintf("sudoku-%s.png", time.Now().Format("20060102-150405"))
	if err := savePrintablePNG(&a.grid, &a.initial, filename); err != nil {
		a.statusMsg = fmt.Sprintf("Failed to save PNG: %v", err)
		a.statusColor = color.RGBA{255, 120, 120, 255}
		return
	}
	a.statusMsg = "Saved printable PNG: " + filename
	a.statusColor = color.RGBA{100, 255, 140, 255}
}

func inRect(mx, my, x, y, w, h int) bool {
	return mx >= x && mx < x+w && my >= y && my < y+h
}

// Ebiten update
func (a *App) Update() error {
	a.frameCount++
	a.pollPaste()
	if a.uiPasteBusy {
		return nil
	}

	// Drag-and-drop image or text puzzle files
	if dfs := ebiten.DroppedFiles(); dfs != nil {
		a.handleDroppedFiles(dfs)
	}

	mx, my := ebiten.CursorPosition()
	a.hoverX = mx
	a.hoverY = my
	a.hoverDie = inDie(mx, my)

	// Escape clears cell focus and hint highlights
	if inpututil.IsKeyJustPressed(ebiten.KeyEscape) {
		a.selectedRow = -1
		a.selectedCol = -1
		a.clearHintHighlight()
	}

	// Handle keyboard navigation
	if inpututil.IsKeyJustPressed(ebiten.KeyArrowUp) {
		a.clearHintHighlight()
		if a.selectedRow < 0 || a.selectedCol < 0 {
			a.selectedRow, a.selectedCol = 0, 0
		} else {
			a.selectedRow = (a.selectedRow + 8) % 9
		}
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyArrowDown) {
		a.clearHintHighlight()
		if a.selectedRow < 0 || a.selectedCol < 0 {
			a.selectedRow, a.selectedCol = 0, 0
		} else {
			a.selectedRow = (a.selectedRow + 1) % 9
		}
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyArrowLeft) {
		a.clearHintHighlight()
		if a.selectedRow < 0 || a.selectedCol < 0 {
			a.selectedRow, a.selectedCol = 0, 0
		} else {
			a.selectedCol = (a.selectedCol + 8) % 9
		}
	}
	if inpututil.IsKeyJustPressed(ebiten.KeyArrowRight) {
		a.clearHintHighlight()
		if a.selectedRow < 0 || a.selectedCol < 0 {
			a.selectedRow, a.selectedCol = 0, 0
		} else {
			a.selectedCol = (a.selectedCol + 1) % 9
		}
	}

	ctrlPressed := ebiten.IsKeyPressed(ebiten.KeyControl) || ebiten.IsKeyPressed(ebiten.KeyControlLeft) || ebiten.IsKeyPressed(ebiten.KeyControlRight)
	shiftPressed := ebiten.IsKeyPressed(ebiten.KeyShift) || ebiten.IsKeyPressed(ebiten.KeyShiftLeft) || ebiten.IsKeyPressed(ebiten.KeyShiftRight)

	// Handle digit inputs (Shift+1..9 toggles manual pencil-mark note)
	if !ctrlPressed {
		numKeys := []ebiten.Key{
			ebiten.Key1, ebiten.Key2, ebiten.Key3, ebiten.Key4, ebiten.Key5,
			ebiten.Key6, ebiten.Key7, ebiten.Key8, ebiten.Key9,
			ebiten.KeyNumpad1, ebiten.KeyNumpad2, ebiten.KeyNumpad3, ebiten.KeyNumpad4, ebiten.KeyNumpad5,
			ebiten.KeyNumpad6, ebiten.KeyNumpad7, ebiten.KeyNumpad8, ebiten.KeyNumpad9,
		}
		for i, k := range numKeys {
			if inpututil.IsKeyJustPressed(k) {
				if a.selectedRow >= 0 && a.selectedCol >= 0 {
					val := (i % 9) + 1
					if shiftPressed {
						a.toggleManualNote(a.selectedRow, a.selectedCol, val)
					} else {
						a.placeUserDigit(a.selectedRow, a.selectedCol, val)
					}
				}
			}
		}
		if inpututil.IsKeyJustPressed(ebiten.KeyBackspace) || inpututil.IsKeyJustPressed(ebiten.KeyDelete) || inpututil.IsKeyJustPressed(ebiten.Key0) || inpututil.IsKeyJustPressed(ebiten.KeyNumpad0) {
			if a.selectedRow >= 0 && a.selectedCol >= 0 {
				a.clearCell(a.selectedRow, a.selectedCol)
			}
		}
		if inpututil.IsKeyJustPressed(ebiten.KeyN) {
			a.toggleAutoNotes()
		}
	}

	// Ctrl shortcuts
	if ctrlPressed {
		if inpututil.IsKeyJustPressed(ebiten.KeyV) {
			a.startPaste()
		}
		if inpututil.IsKeyJustPressed(ebiten.KeyZ) {
			a.undo()
		}
		if inpututil.IsKeyJustPressed(ebiten.KeyC) {
			a.copyGrid()
		}
		if inpututil.IsKeyJustPressed(ebiten.KeyS) {
			a.exportPNG()
		}
	}

	if a.hoverDie {
		if inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonRight) {
			a.nextDieLevel()
		}
		if inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) {
			a.loadRandomPuzzle()
		}
	} else {
		if inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonLeft) {
			a.handleClick(mx, my)
		}
		if inpututil.IsMouseButtonJustPressed(ebiten.MouseButtonRight) {
			a.handleRightClick(mx, my)
		}
	}

	return nil
}

func (a *App) handleDroppedFiles(dfs fs.FS) {
	entries, err := fs.ReadDir(dfs, ".")
	if err != nil {
		return
	}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		data, err := fs.ReadFile(dfs, name)
		if err != nil {
			a.statusMsg = fmt.Sprintf("Could not read dropped file: %v", err)
			a.statusColor = color.RGBA{255, 130, 130, 255}
			return
		}
		a.startDrop(name, data)
		return
	}
}

func (a *App) handleClick(mx, my int) {
	// Grid bounds
	if inRect(mx, my, gridLeft, gridTop, gridSize, gridSize) {
		a.selectedCol = (mx - gridLeft) / cellSize
		a.selectedRow = (my - gridTop) / cellSize
		a.clearHintHighlight()
		return
	}

	// Hint button
	if inRect(mx, my, panelX, hintBtnY, panelW, mainBtnH) {
		a.hint()
		return
	}

	// Solve button
	if inRect(mx, my, panelX, solveBtnY, panelW, mainBtnH) {
		a.solve()
		return
	}

	// Clear / Reset button (left half)
	if inRect(mx, my, panelX, splitRowY, splitBtnW, mainBtnH) {
		a.clear()
		return
	}

	// Paste button (right half)
	if inRect(mx, my, panelX+splitBtnW+splitGap, splitRowY, splitBtnW, mainBtnH) {
		a.startPaste()
		return
	}

	// Utility row: Undo | Notes | Copy | Save
	if inRect(mx, my, undoBtnX, utilRowY, undoBtnW, utilBtnH) {
		a.undo()
		return
	}
	if inRect(mx, my, notesBtnX, utilRowY, notesBtnW, utilBtnH) {
		a.toggleAutoNotes()
		return
	}
	if inRect(mx, my, copyBtnX, utilRowY, copyBtnW, utilBtnH) {
		a.copyGrid()
		return
	}
	if inRect(mx, my, saveBtnX, utilRowY, saveBtnW, utilBtnH) {
		a.exportPNG()
		return
	}

	// 3x3 Keypad buttons (1-9)
	for r := 0; r < 3; r++ {
		for c := 0; c < 3; c++ {
			kx := kpLeft + c*(kpW+kpGapX)
			ky := kpTop + r*(kpH+kpGapY)
			if inRect(mx, my, kx, ky, kpW, kpH) {
				if a.selectedRow >= 0 && a.selectedCol >= 0 {
					a.placeUserDigit(a.selectedRow, a.selectedCol, r*3+c+1)
				}
				return
			}
		}
	}

	// Erase Selected Cell button
	if inRect(mx, my, panelX, eraseBtnY, panelW, eraseBtnH) {
		if a.selectedRow >= 0 && a.selectedCol >= 0 {
			a.clearCell(a.selectedRow, a.selectedCol)
		}
		return
	}
}

func (a *App) handleRightClick(mx, my int) {
	// Right-click on 3x3 keypad toggles manual pencil-mark note
	for r := 0; r < 3; r++ {
		for c := 0; c < 3; c++ {
			kx := kpLeft + c*(kpW+kpGapX)
			ky := kpTop + r*(kpH+kpGapY)
			if inRect(mx, my, kx, ky, kpW, kpH) {
				if a.selectedRow >= 0 && a.selectedCol >= 0 {
					a.toggleManualNote(a.selectedRow, a.selectedCol, r*3+c+1)
				}
				return
			}
		}
	}
}

func (a *App) hint() {
	if !validateInitialBoard(&a.grid) {
		a.statusMsg = "Invalid board! Conflicting cells are highlighted in red."
		a.statusColor = color.RGBA{255, 100, 100, 255}
		return
	}

	h, ok := findHint(&a.grid)
	if !ok {
		full := true
		for r := 0; r < 9; r++ {
			for c := 0; c < 9; c++ {
				if a.grid[r][c] == 0 {
					full = false
					break
				}
			}
			if !full {
				break
			}
		}
		if full {
			a.statusMsg = "Puzzle is already completed!"
			a.statusColor = color.RGBA{100, 255, 140, 255}
		} else {
			a.statusMsg = "No valid solution exists for this puzzle."
			a.statusColor = color.RGBA{255, 120, 100, 255}
		}
		return
	}

	a.pushUndo()
	a.grid[h.row][h.col] = h.val
	a.notes[h.row][h.col] = 0
	a.clearPeerNotes(h.row, h.col, h.val)
	a.selectedRow = h.row
	a.selectedCol = h.col
	target := cellCoord{r: h.row, c: h.col}
	a.hintTarget = &target
	a.hintPeers = h.highlights
	a.statusMsg = fmt.Sprintf("Hint: Placed %d at (%d, %d) [%s]", h.val, h.row+1, h.col+1, h.reason)
	a.statusColor = color.RGBA{100, 220, 255, 255}
}

func (a *App) solve() {
	if !validateInitialBoard(&a.grid) {
		a.statusMsg = "Invalid board! Conflicting cells are highlighted in red."
		a.statusColor = color.RGBA{255, 100, 100, 255}
		return
	}
	solCount := countSolutions(&a.grid, 2)
	if solCount == 0 {
		a.statusMsg = "No valid solution exists for this puzzle."
		a.statusColor = color.RGBA{255, 120, 100, 255}
		return
	}
	copyGrid := a.grid
	if solveSudoku(&copyGrid) {
		a.pushUndo()
		a.grid = copyGrid
		a.notes = [9][9]uint16{}
		a.selectedRow = -1
		a.selectedCol = -1
		a.clearHintHighlight()
		if solCount == 1 {
			a.statusMsg = "Puzzle solved! (Unique solution verified)"
			a.statusColor = color.RGBA{100, 255, 140, 255}
		} else {
			a.statusMsg = "Solved one of multiple valid solutions (puzzle is not unique)."
			a.statusColor = color.RGBA{255, 214, 102, 255}
		}
	} else {
		a.statusMsg = "No valid solution exists for this puzzle."
		a.statusColor = color.RGBA{255, 120, 100, 255}
	}
}

func (a *App) clear() {
	a.selectedRow = -1
	a.selectedCol = -1
	a.clearHintHighlight()

	if a.hasResettableProgress() {
		a.pushUndo()
		for r := 0; r < 9; r++ {
			for c := 0; c < 9; c++ {
				if !a.initial[r][c] {
					a.grid[r][c] = 0
				}
			}
		}
		a.notes = [9][9]uint16{}
		a.statusMsg = "Reset to puzzle givens. Click Clear Grid again to empty board."
		a.statusColor = color.RGBA{200, 220, 240, 255}
		return
	}

	if a.hasAnyContent() {
		a.pushUndo()
	}
	a.grid = Board{}
	a.initial = [9][9]bool{}
	a.notes = [9][9]uint16{}
	a.statusMsg = "Board reset. Enter numbers or paste screenshot."
	a.statusColor = color.RGBA{200, 220, 240, 255}
}

func (a *App) nextDieLevel() {
	a.die = a.die.next()
	a.statusMsg = fmt.Sprintf("%s. Left-click the die for a random puzzle.", a.die.name())
	a.statusColor = a.die.color()
}

func (a *App) loadRandomPuzzle() {
	bank := puzzleBank[a.die]
	if len(bank) == 0 {
		a.statusMsg = "No puzzles are bundled for this difficulty."
		a.statusColor = color.RGBA{255, 170, 100, 255}
		return
	}
	idx := rand.IntN(len(bank))
	if len(bank) > 1 && idx == a.lastPuzzle[a.die] {
		idx = (idx + 1) % len(bank)
	}
	a.lastPuzzle[a.die] = idx
	board, initial, ok := boardFromGivens(bank[idx])
	if !ok {
		a.statusMsg = "That puzzle could not be read."
		a.statusColor = color.RGBA{255, 130, 130, 255}
		return
	}
	a.pushUndo()
	a.grid = board
	a.initial = initial
	a.notes = [9][9]uint16{}
	a.selectedRow = -1
	a.selectedCol = -1
	a.clearHintHighlight()
	a.statusMsg = fmt.Sprintf("%s puzzle loaded.", a.die.name())
	a.statusColor = a.die.color()
}

func (a *App) loadSample() {
	sample := [9][9]int{
		{5, 3, 0, 0, 7, 0, 0, 0, 0},
		{6, 0, 0, 1, 9, 5, 0, 0, 0},
		{0, 9, 8, 0, 0, 0, 0, 6, 0},
		{8, 0, 0, 0, 6, 0, 0, 0, 3},
		{4, 0, 0, 8, 0, 3, 0, 0, 1},
		{7, 0, 0, 0, 2, 0, 0, 0, 6},
		{0, 6, 0, 0, 0, 0, 2, 8, 0},
		{0, 0, 0, 4, 1, 9, 0, 0, 5},
		{0, 0, 0, 0, 8, 0, 0, 7, 9},
	}
	a.grid = sample
	a.notes = [9][9]uint16{}
	a.selectedRow = -1
	a.selectedCol = -1
	a.clearHintHighlight()
	for r := 0; r < 9; r++ {
		for c := 0; c < 9; c++ {
			a.initial[r][c] = (sample[r][c] != 0)
		}
	}
	a.statusMsg = "Sample puzzle loaded! Click 'Hint' for a step or 'Solve Puzzle'."
	a.statusColor = color.RGBA{120, 200, 255, 255}
}

// OCR, Paste & Drag-and-Drop run off the game thread so the UI keeps drawing.
func (a *App) startAsyncImport(label, stage string, run func(gen int)) {
	a.pasteMu.Lock()
	if a.pasteBusy {
		a.pasteMu.Unlock()
		a.statusMsg = "Still reading the previous image..."
		a.statusColor = color.RGBA{255, 214, 120, 255}
		return
	}
	a.pasteGen++
	gen := a.pasteGen
	a.pasteBusy = true
	a.pasteDone = false
	a.pasteFrac = 0.04
	a.pasteStage = stage
	a.pasteLabel = label
	a.pasteMu.Unlock()

	a.uiPasteBusy = true
	a.uiPasteFrac = 0.04
	a.uiPasteStage = stage
	a.uiPasteLabel = label
	a.statusMsg = stage + " — 4%"
	a.statusColor = color.RGBA{255, 214, 120, 255}
	go run(gen)
}

func (a *App) startPaste() {
	a.startAsyncImport("Clipboard pasted", "Reading clipboard", a.runPaste)
}

func (a *App) startDrop(name string, data []byte) {
	base := filepath.Base(name)
	a.startAsyncImport("File dropped: "+base, "Reading file", func(gen int) {
		a.runDrop(gen, base, data)
	})
}

func (a *App) runDrop(gen int, base string, data []byte) {
	a.reportPaste(gen, 0.12, "Inspecting "+base)
	if img, _, err := image.Decode(bytes.NewReader(data)); err == nil {
		detected, count, gridOK := ocrWithProgress(img, func(frac float64, stage string) {
			a.reportPaste(gen, 0.14+frac*0.84, stage)
		})
		if !gridOK {
			a.completePaste(gen, pasteOutcome{
				msg:   "No Sudoku grid found in dropped image.",
				color: color.RGBA{255, 170, 100, 255},
			})
			return
		}
		if count > 0 {
			a.completePaste(gen, pasteOutcome{
				msg:   fmt.Sprintf("OCR complete! Loaded %d numbers from %s.", count, base),
				color: color.RGBA{100, 255, 140, 255},
				board: detected,
				fill:  true,
			})
			return
		}
		a.completePaste(gen, pasteOutcome{
			msg:   "Could not detect distinct digits in dropped image.",
			color: color.RGBA{255, 170, 100, 255},
		})
		return
	}

	if parsed, ok := decodeTextGrid(string(data)); ok {
		a.completePaste(gen, pasteOutcome{
			msg:   "Successfully loaded Sudoku grid from " + base + "!",
			color: color.RGBA{100, 255, 140, 255},
			board: parsed,
			fill:  true,
		})
		return
	}
	a.completePaste(gen, pasteOutcome{
		msg:   "Dropped file is not a recognized Sudoku image or text grid.",
		color: color.RGBA{255, 130, 130, 255},
	})
}

func (a *App) runPaste(gen int) {
	a.reportPaste(gen, 0.08, "Reading clipboard")
	img, err := getImageFromWindowsClipboard()
	if err != nil {
		textClip, textErr := clipboard.ReadAll()
		if textErr == nil && len(strings.TrimSpace(textClip)) >= 9 {
			if parsed, ok := decodeTextGrid(textClip); ok {
				a.completePaste(gen, pasteOutcome{
					msg:   "Successfully loaded Sudoku grid from clipboard text!",
					color: color.RGBA{100, 255, 140, 255},
					board: parsed,
					fill:  true,
				})
				return
			}
		}
		a.completePaste(gen, pasteOutcome{
			msg:   fmt.Sprintf("Clipboard error: %v. (Tip: Take screenshot with Win+Shift+S then paste)", err),
			color: color.RGBA{255, 130, 130, 255},
		})
		return
	}

	a.reportPaste(gen, 0.14, "Preparing image")
	detected, count, gridOK := ocrWithProgress(img, func(frac float64, stage string) {
		a.reportPaste(gen, 0.14+frac*0.84, stage)
	})
	if !gridOK {
		a.completePaste(gen, pasteOutcome{
			msg:   "No Sudoku grid found in that image.",
			color: color.RGBA{255, 170, 100, 255},
		})
		return
	}
	if count > 0 {
		a.completePaste(gen, pasteOutcome{
			msg:   fmt.Sprintf("OCR complete! Recognized %d numbers from screenshot.", count),
			color: color.RGBA{100, 255, 140, 255},
			board: detected,
			fill:  true,
		})
		return
	}
	a.completePaste(gen, pasteOutcome{
		msg:   "Could not detect distinct digits in image. Please check contrast/resolution.",
		color: color.RGBA{255, 170, 100, 255},
	})
}

func (a *App) reportPaste(gen int, frac float64, stage string) {
	if frac < 0 {
		frac = 0
	}
	if frac > 1 {
		frac = 1
	}
	a.pasteMu.Lock()
	defer a.pasteMu.Unlock()
	if gen != a.pasteGen || a.pasteDone {
		return
	}
	if frac < a.pasteFrac {
		frac = a.pasteFrac
	}
	a.pasteFrac = frac
	a.pasteStage = stage
}

func (a *App) completePaste(gen int, out pasteOutcome) {
	a.pasteMu.Lock()
	defer a.pasteMu.Unlock()
	if gen != a.pasteGen {
		return
	}
	a.pasteApply = out
	a.pasteFrac = 1
	a.pasteStage = "Finishing"
	a.pasteDone = true
}

func (a *App) pollPaste() {
	a.pasteMu.Lock()
	busy := a.pasteBusy
	done := a.pasteDone
	target := a.pasteFrac
	stage := a.pasteStage
	label := a.pasteLabel
	out := a.pasteApply
	gen := a.pasteGen
	a.pasteMu.Unlock()
	if !busy {
		a.uiPasteBusy = false
		return
	}

	if a.uiPasteFrac < target {
		step := (target - a.uiPasteFrac) * 0.35
		if step < 0.01 {
			step = 0.01
		}
		a.uiPasteFrac += step
		if a.uiPasteFrac > target {
			a.uiPasteFrac = target
		}
	} else if !done && a.uiPasteFrac < 0.93 {
		a.uiPasteFrac += 0.004
		if a.uiPasteFrac > target+0.12 {
			a.uiPasteFrac = target + 0.12
		}
	}
	a.uiPasteStage = stage
	a.uiPasteLabel = label
	a.uiPasteBusy = true

	if done {
		a.uiPasteFrac = 1
		if out.fill {
			a.pushUndo()
			a.grid = out.board
			a.notes = [9][9]uint16{}
			for r := 0; r < 9; r++ {
				for c := 0; c < 9; c++ {
					a.initial[r][c] = out.board[r][c] != 0
				}
			}
			a.selectedRow = -1
			a.selectedCol = -1
			a.clearHintHighlight()
		}
		a.statusMsg = out.msg
		a.statusColor = out.color
		a.uiPasteBusy = false
		a.pasteMu.Lock()
		if a.pasteGen == gen {
			a.pasteBusy = false
			a.pasteDone = false
		}
		a.pasteMu.Unlock()
		return
	}

	pct := int(a.uiPasteFrac * 100)
	if pct < 1 {
		pct = 1
	}
	if pct > 99 {
		pct = 99
	}
	a.statusMsg = fmt.Sprintf("%s — %d%%", stage, pct)
	a.statusColor = color.RGBA{255, 214, 120, 255}
}

func (a *App) buttonBG(base color.RGBA, x, y, w, h int) color.RGBA {
	if !a.uiPasteBusy && inRect(a.hoverX, a.hoverY, x, y, w, h) {
		return brighten(base, 22)
	}
	return base
}

func brighten(c color.RGBA, delta int) color.RGBA {
	clamp := func(v int) uint8 {
		if v > 255 {
			return 255
		}
		if v < 0 {
			return 0
		}
		return uint8(v)
	}
	return color.RGBA{
		R: clamp(int(c.R) + delta),
		G: clamp(int(c.G) + delta),
		B: clamp(int(c.B) + delta),
		A: c.A,
	}
}

func isHintPeer(peers []cellCoord, r, c int) bool {
	for _, p := range peers {
		if p.r == r && p.c == c {
			return true
		}
	}
	return false
}

// Drawing logic — zero per-frame GPU image allocations.
func (a *App) Draw(screen *ebiten.Image) {
	// Background: sleek dark slate
	screen.Fill(color.RGBA{18, 22, 34, 255})

	// Header banner
	vector.FillRect(screen, 0, 0, winW, headerH, color.RGBA{28, 34, 52, 255}, false)
	vector.StrokeLine(screen, 0, headerH, winW, headerH, 1, color.RGBA{46, 56, 82, 255}, false)

	drawVertCenteredText(screen, "SUDOKU MASTER & OCR SOLVER", headerFace, 35, 0, headerH, color.RGBA{100, 210, 255, 255})
	drawDie(screen, dieX, dieY, a.die.color(), a.hoverDie)
	if a.hoverDie {
		line1, line2 := a.die.helpLines()
		b1, _ := font.BoundString(uiFace, line1)
		b2, _ := font.BoundString(uiFace, line2)
		w1 := (b1.Max.X - b1.Min.X).Round()
		w2 := (b2.Max.X - b2.Min.X).Round()
		text.Draw(screen, line1, uiFace, dieX-12-w1, 14, color.RGBA{210, 228, 248, 255})
		text.Draw(screen, line2, uiFace, dieX-12-w2, 28, color.RGBA{170, 195, 225, 255})
	}

	// Grid background
	vector.FillRect(screen, gridLeft, gridTop, gridSize, gridSize, color.RGBA{24, 28, 44, 255}, false)

	conflicts := findConflicts(&a.grid)
	var digitCounts [10]int
	var digitHasConflict [10]bool
	for r := 0; r < 9; r++ {
		for c := 0; c < 9; c++ {
			v := a.grid[r][c]
			if v >= 1 && v <= 9 {
				digitCounts[v]++
				if conflicts[r][c] {
					digitHasConflict[v] = true
				}
			}
		}
	}

	hasSel := a.selectedRow >= 0 && a.selectedCol >= 0
	selectedVal := 0
	if hasSel {
		selectedVal = a.grid[a.selectedRow][a.selectedCol]
	}

	// Cell shading: crosshair, same-digit, hint peers, conflicts, selected cell
	for r := 0; r < 9; r++ {
		for c := 0; c < 9; c++ {
			x := float32(gridLeft + c*cellSize)
			y := float32(gridTop + r*cellSize)

			if hasSel {
				sameBox := (r/3 == a.selectedRow/3) && (c/3 == a.selectedCol/3)
				if r == a.selectedRow || c == a.selectedCol || sameBox {
					vector.FillRect(screen, x, y, cellSize, cellSize, color.RGBA{33, 41, 64, 255}, false)
				}
				if selectedVal != 0 && a.grid[r][c] == selectedVal {
					vector.FillRect(screen, x, y, cellSize, cellSize, color.RGBA{42, 76, 118, 255}, false)
				}
			}

			if isHintPeer(a.hintPeers, r, c) {
				vector.FillRect(screen, x, y, cellSize, cellSize, color.RGBA{82, 64, 28, 190}, false)
			}

			if conflicts[r][c] {
				vector.FillRect(screen, x, y, cellSize, cellSize, color.RGBA{135, 34, 48, 220}, false)
			}

			if hasSel && r == a.selectedRow && c == a.selectedCol {
				vector.FillRect(screen, x, y, cellSize, cellSize, color.RGBA{55, 92, 150, 235}, false)
			}
		}
	}

	// Digits and candidate pencil-mark notes
	for r := 0; r < 9; r++ {
		for c := 0; c < 9; c++ {
			x := gridLeft + c*cellSize
			y := gridTop + r*cellSize
			val := a.grid[r][c]
			if val != 0 {
				var col color.RGBA
				switch {
				case conflicts[r][c]:
					col = color.RGBA{255, 190, 195, 255}
				case a.initial[r][c]:
					col = color.RGBA{255, 215, 0, 255}
				default:
					col = color.RGBA{80, 250, 180, 255}
				}
				drawCenteredText(screen, strconv.Itoa(val), digitFace, x, y, cellSize, cellSize, col)
				continue
			}

			var mask uint16
			if a.showAutoNotes {
				mask = getCandidates(&a.grid, r, c)
			} else {
				mask = a.notes[r][c]
			}
			if mask != 0 {
				for d := 1; d <= 9; d++ {
					if (mask & (1 << uint(d))) == 0 {
						continue
					}
					nr := (d - 1) / 3
					nc := (d - 1) % 3
					nCol := color.RGBA{140, 165, 200, 240}
					if selectedVal == d {
						nCol = color.RGBA{105, 225, 255, 255}
					}
					drawCenteredText(screen, strconv.Itoa(d), noteFace, x+3+nc*15, y+3+nr*15, 14, 14, nCol)
				}
			}
		}
	}

	// Minor lines first so thicker box borders stay unbroken on top.
	drawGridLines(screen, gridLeft, gridTop, cellSize, gridSize, false)
	drawGridLines(screen, gridLeft, gridTop, cellSize, gridSize, true)

	// Accent cell outlines drawn cleanly over grid lines
	for _, p := range a.hintPeers {
		px := float32(gridLeft + p.c*cellSize)
		py := float32(gridTop + p.r*cellSize)
		vector.StrokeRect(screen, px+2, py+2, cellSize-4, cellSize-4, 2, color.RGBA{255, 196, 75, 240}, false)
	}
	if hasSel {
		sx := float32(gridLeft + a.selectedCol*cellSize)
		sy := float32(gridTop + a.selectedRow*cellSize)
		vector.StrokeRect(screen, sx+1.5, sy+1.5, cellSize-3, cellSize-3, 2, color.RGBA{110, 185, 255, 255}, false)
	}
	if a.hintTarget != nil {
		tx := float32(gridLeft + a.hintTarget.c*cellSize)
		ty := float32(gridTop + a.hintTarget.r*cellSize)
		vector.StrokeRect(screen, tx+2, ty+2, cellSize-4, cellSize-4, 2.5, color.RGBA{80, 250, 200, 255}, false)
	}

	// Right Panel: aligned flush to x=520..760, y=54..504
	white := color.RGBA{255, 255, 255, 255}

	drawButton(screen, panelX, hintBtnY, panelW, mainBtnH, "Hint (Next Step)", buttonFace,
		a.buttonBG(color.RGBA{45, 120, 205, 255}, panelX, hintBtnY, panelW, mainBtnH), white)

	drawButton(screen, panelX, solveBtnY, panelW, mainBtnH, "Solve Puzzle", buttonFace,
		a.buttonBG(color.RGBA{38, 140, 85, 255}, panelX, solveBtnY, panelW, mainBtnH), white)

	clearLabel := "Clear Grid"
	clearBase := color.RGBA{160, 50, 65, 255}
	if a.hasResettableProgress() {
		clearLabel = "Reset Puzzle"
		clearBase = color.RGBA{185, 95, 45, 255}
	}
	drawButton(screen, panelX, splitRowY, splitBtnW, mainBtnH, clearLabel, smallBtnFace,
		a.buttonBG(clearBase, panelX, splitRowY, splitBtnW, mainBtnH), white)

	pasteX := panelX + splitBtnW + splitGap
	drawButton(screen, pasteX, splitRowY, splitBtnW, mainBtnH, "Paste", buttonFace,
		a.buttonBG(color.RGBA{115, 65, 180, 255}, pasteX, splitRowY, splitBtnW, mainBtnH), white)

	// Utility row: Undo | Notes | Copy | Save
	undoFG := color.RGBA{220, 228, 242, 255}
	undoBase := color.RGBA{44, 52, 76, 255}
	if len(a.undoStack) == 0 {
		undoFG = color.RGBA{115, 125, 148, 255}
		undoBase = color.RGBA{31, 37, 54, 255}
	}
	drawButton(screen, undoBtnX, utilRowY, undoBtnW, utilBtnH, "Undo", smallBtnFace,
		a.buttonBG(undoBase, undoBtnX, utilRowY, undoBtnW, utilBtnH), undoFG)

	notesBase := color.RGBA{44, 52, 76, 255}
	notesFG := color.RGBA{220, 228, 242, 255}
	if a.showAutoNotes {
		notesBase = color.RGBA{42, 130, 155, 255}
		notesFG = white
	}
	drawButton(screen, notesBtnX, utilRowY, notesBtnW, utilBtnH, "Notes", smallBtnFace,
		a.buttonBG(notesBase, notesBtnX, utilRowY, notesBtnW, utilBtnH), notesFG)

	drawButton(screen, copyBtnX, utilRowY, copyBtnW, utilBtnH, "Copy", smallBtnFace,
		a.buttonBG(color.RGBA{44, 52, 76, 255}, copyBtnX, utilRowY, copyBtnW, utilBtnH), color.RGBA{220, 228, 242, 255})

	drawButton(screen, saveBtnX, utilRowY, saveBtnW, utilBtnH, "Save", smallBtnFace,
		a.buttonBG(color.RGBA{44, 52, 76, 255}, saveBtnX, utilRowY, saveBtnW, utilBtnH), color.RGBA{220, 228, 242, 255})

	// Keypad label
	text.Draw(screen, "Keypad (1-9, right-click for notes)", uiFace, panelX+10, 240, color.RGBA{165, 182, 210, 255})

	// 3x3 Keypad with completion dimming and remaining counts
	for r := 0; r < 3; r++ {
		for c := 0; c < 3; c++ {
			num := r*3 + c + 1
			kx := kpLeft + c*(kpW+kpGapX)
			ky := kpTop + r*(kpH+kpGapY)
			remaining := 9 - digitCounts[num]
			completed := remaining == 0 && !digitHasConflict[num]

			bg := color.RGBA{35, 45, 70, 255}
			fg := white
			if completed {
				bg = color.RGBA{24, 30, 46, 255}
				fg = color.RGBA{95, 110, 138, 255}
			} else if selectedVal == num {
				bg = color.RGBA{52, 78, 122, 255}
			}
			bg = a.buttonBG(bg, kx, ky, kpW, kpH)
			drawRoundedRect(screen, float32(kx), float32(ky), float32(kpW), float32(kpH), 6, bg)
			if !completed && a.hoverX >= kx && a.hoverX < kx+kpW && a.hoverY >= ky && a.hoverY < ky+kpH && !a.uiPasteBusy {
				vector.StrokeRect(screen, float32(kx)+1, float32(ky)+1, float32(kpW)-2, float32(kpH)-2, 1.5, color.RGBA{100, 155, 225, 180}, false)
			}
			drawCenteredText(screen, strconv.Itoa(num), digitFace, kx, ky-2, kpW, kpH, fg)

			if completed {
				drawCenteredText(screen, "done", noteFace, kx+kpW-33, ky+kpH-17, 30, 14, color.RGBA{85, 185, 125, 210})
			} else if remaining > 0 && remaining < 9 {
				remCol := color.RGBA{145, 165, 198, 220}
				drawCenteredText(screen, strconv.Itoa(remaining), noteFace, kx+kpW-18, ky+kpH-17, 14, 14, remCol)
			}
		}
	}

	// Erase Selected Cell button (flush with grid bottom at y=504)
	drawButton(screen, panelX, eraseBtnY, panelW, eraseBtnH, "Erase Selected Cell", buttonFace,
		a.buttonBG(color.RGBA{50, 58, 82, 255}, panelX, eraseBtnY, panelW, eraseBtnH), color.RGBA{215, 222, 238, 255})

	// Status bar at bottom
	vector.FillRect(screen, 0, statusY, winW, statusH, color.RGBA{24, 28, 44, 255}, false)
	vector.StrokeLine(screen, 0, statusY, winW, statusY, 1, color.RGBA{46, 56, 82, 255}, false)

	statusLine := fitTextWidth("Status: "+a.statusMsg, uiFace, winW-50)
	drawVertCenteredText(screen, statusLine, uiFace, 25, statusY, statusH, a.statusColor)
	if a.uiPasteBusy {
		a.drawPasteProgress(screen)
	}

	// Screenshot requirement for automated check
	if a.screenshotPath != "" && a.frameCount >= 120 {
		saveScreenPNG(screen, a.screenshotPath)
		os.Exit(0)
	}
}

func (a *App) drawPasteProgress(screen *ebiten.Image) {
	frac := a.uiPasteFrac
	if frac < 0.02 {
		frac = 0.02
	}
	if frac > 1 {
		frac = 1
	}

	vector.FillRect(screen, gridLeft, gridTop, gridSize, gridSize, color.RGBA{8, 10, 18, 155}, false)
	drawRoundedRect(screen, 70, 198, 390, 128, 8, color.RGBA{28, 36, 58, 248})
	vector.StrokeRect(screen, 70, 198, 390, 128, 1.5, color.RGBA{75, 110, 165, 200}, false)

	title := a.uiPasteLabel
	if title == "" {
		title = "Screenshot pasted"
	}
	text.Draw(screen, fitTextWidth(title, headerFace, 354), headerFace, 88, 226, color.RGBA{120, 220, 255, 255})
	stage := a.uiPasteStage
	if stage == "" {
		stage = "Working"
	}
	text.Draw(screen, fitTextWidth(stage, uiFace, 354), uiFace, 88, 250, color.RGBA{230, 236, 245, 255})

	const (
		barX = 88
		barY = 270
		barW = 354
		barH = 20
	)
	drawRoundedRect(screen, barX, barY, barW, barH, 4, color.RGBA{16, 20, 32, 255})

	fillW := float32(barW) * float32(frac)
	if fillW < 6 {
		fillW = 6
	}
	drawRoundedRect(screen, barX, barY, fillW, barH, 4, color.RGBA{72, 186, 120, 255})

	pct := fmt.Sprintf("%d%%", int(frac*100))
	drawCenteredText(screen, pct, uiFace, barX, barY, barW, barH, color.RGBA{255, 255, 255, 255})

	stripW := float32(winW) * float32(frac)
	if stripW < 1 {
		stripW = 1
	}
	vector.FillRect(screen, 0, statusY, stripW, 4, color.RGBA{72, 186, 120, 255}, false)
}

func drawDie(screen *ebiten.Image, x, y int, face color.RGBA, hover bool) {
	if hover {
		face = brighten(face, 26)
	}
	drawRoundedRect(screen, float32(x), float32(y), dieSize, dieSize, 4, color.RGBA{12, 16, 28, 255})
	drawRoundedRect(screen, float32(x+1), float32(y+1), dieSize-2, dieSize-2, 3, face)

	pipCol := color.RGBA{16, 18, 28, 255}
	for _, spot := range [][2]int{{5, 5}, {16, 5}, {11, 11}, {5, 16}, {16, 16}} {
		vector.FillCircle(screen, float32(x+spot[0])+0.5, float32(y+spot[1])+0.5, 1.8, pipCol, true)
	}
}

func drawGridLines(screen *ebiten.Image, left, top, cell, size int, major bool) {
	var thick float32 = 1
	col := color.RGBA{50, 60, 85, 255}
	if major {
		thick = 3
		col = color.RGBA{100, 140, 220, 255}
	}
	half := thick / 2
	for i := 0; i <= 9; i++ {
		if (i%3 == 0) != major {
			continue
		}
		vx := float32(left+i*cell) - half
		hy := float32(top+i*cell) - half
		vector.FillRect(screen, vx, float32(top), thick, float32(size), col, false)
		vector.FillRect(screen, float32(left), hy, float32(size), thick, col, false)
	}
}

func drawRoundedRect(dst *ebiten.Image, x, y, w, h, r float32, clr color.Color) {
	if r <= 0 || w < 2*r || h < 2*r {
		vector.FillRect(dst, x, y, w, h, clr, false)
		return
	}
	vector.FillRect(dst, x+r, y, w-2*r, h, clr, false)
	vector.FillRect(dst, x, y+r, r, h-2*r, clr, false)
	vector.FillRect(dst, x+w-r, y+r, r, h-2*r, clr, false)
	vector.FillCircle(dst, x+r, y+r, r, clr, true)
	vector.FillCircle(dst, x+w-r, y+r, r, clr, true)
	vector.FillCircle(dst, x+r, y+h-r, r, clr, true)
	vector.FillCircle(dst, x+w-r, y+h-r, r, clr, true)
}

func drawButton(screen *ebiten.Image, x, y, w, h int, label string, face font.Face, bg color.RGBA, fg color.RGBA) {
	drawRoundedRect(screen, float32(x), float32(y), float32(w), float32(h), 6, bg)
	drawCenteredText(screen, label, face, x, y, w, h, fg)
}

func drawCenteredText(dst *ebiten.Image, label string, face font.Face, x, y, w, h int, clr color.Color) {
	b, _ := font.BoundString(face, label)
	inkW := (b.Max.X - b.Min.X).Round()
	inkH := (b.Max.Y - b.Min.Y).Round()
	penX := x + (w-inkW)/2 - b.Min.X.Round()
	penY := y + (h-inkH)/2 - b.Min.Y.Round()
	text.Draw(dst, label, face, penX, penY, clr)
}

func drawVertCenteredText(dst *ebiten.Image, label string, face font.Face, x, y, h int, clr color.Color) {
	b, _ := font.BoundString(face, label)
	inkH := (b.Max.Y - b.Min.Y).Round()
	penY := y + (h-inkH)/2 - b.Min.Y.Round()
	text.Draw(dst, label, face, x, penY, clr)
}

func fitTextWidth(s string, face font.Face, maxPx int) string {
	b, _ := font.BoundString(face, s)
	if (b.Max.X - b.Min.X).Round() <= maxPx {
		return s
	}
	runes := []rune(s)
	for len(runes) > 3 {
		runes = runes[:len(runes)-1]
		cand := string(runes) + "..."
		cb, _ := font.BoundString(face, cand)
		if (cb.Max.X - cb.Min.X).Round() <= maxPx {
			return cand
		}
	}
	return "..."
}

func saveScreenPNG(screen *ebiten.Image, path string) {
	bounds := screen.Bounds()
	rgba := image.NewRGBA(bounds)
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			rgba.Set(x, y, screen.At(x, y))
		}
	}
	f, err := os.Create(path)
	if err != nil {
		log.Printf("Failed to create screenshot file: %v\n", err)
		return
	}
	defer f.Close()
	if err := png.Encode(f, rgba); err != nil {
		log.Printf("Failed to encode screenshot PNG: %v\n", err)
	}
	log.Printf("Saved screenshot to %s successfully\n", path)
}

func (a *App) Layout(outsideWidth, outsideHeight int) (int, int) {
	return winW, winH
}

func main() {
	screenshotFlag := flag.String("screenshot", "", "Save screenshot to path after 120 frames and exit")
	flag.Parse()

	app := NewApp(*screenshotFlag)

	// If screenshot flag given, preload sample to show a visually rich interface
	if *screenshotFlag != "" {
		app.loadSample()
		app.statusMsg = "Ready — Click Hint for step-by-step deductions, Solve, or Paste screenshot."
	}

	ebiten.SetWindowSize(winW, winH)
	ebiten.SetWindowTitle("Sudoku Solver & OCR v" + appVersion)
	ebiten.SetWindowResizingMode(ebiten.WindowResizingModeEnabled)

	if err := ebiten.RunGame(app); err != nil {
		log.Fatal(err)
	}
	// Small sleep to ensure clean shutdown
	time.Sleep(100 * time.Millisecond)
}
