package main

import (
	"encoding/binary"
	"image/color"
	"testing"
)

func TestSolver_MRVAndUniqueness(t *testing.T) {
	// Bundled puzzles should solve uniquely.
	for d := dieLevel(0); d < dieLevelCount; d++ {
		b, _, ok := boardFromGivens(puzzleBank[d][0])
		if !ok {
			t.Fatalf("failed to parse sample puzzle for %s", d.name())
		}
		if got := countSolutions(&b, 2); got != 1 {
			t.Fatalf("%s sample expected 1 unique solution, got %d", d.name(), got)
		}
	}

	// Sparse board has multiple valid solutions.
	var sparse Board
	sparse[0][0] = 5
	sparse[4][4] = 9
	if got := countSolutions(&sparse, 2); got != 2 {
		t.Fatalf("sparse board expected limit=2 solutions, got %d", got)
	}

	// Conflicting board has 0 solutions.
	var invalid Board
	invalid[0][0] = 7
	invalid[0][5] = 7
	if got := countSolutions(&invalid, 2); got != 0 {
		t.Fatalf("invalid board expected 0 solutions, got %d", got)
	}
	if solveSudoku(&invalid) {
		t.Fatal("solveSudoku should return false on invalid board")
	}
}

func TestFindConflicts(t *testing.T) {
	var b Board
	// Row conflict
	b[0][0] = 4
	b[0][7] = 4
	// Column conflict
	b[1][2] = 6
	b[8][2] = 6
	// Box conflict
	b[4][4] = 9
	b[5][5] = 9
	// Valid isolated digit
	b[2][8] = 3

	c := findConflicts(&b)
	mustFlag := [][2]int{{0, 0}, {0, 7}, {1, 2}, {8, 2}, {4, 4}, {5, 5}}
	for _, rc := range mustFlag {
		if !c[rc[0]][rc[1]] {
			t.Errorf("expected conflict at (%d, %d)", rc[0], rc[1])
		}
	}
	if c[2][8] {
		t.Errorf("did not expect conflict at (2, 8)")
	}
	if c[0][1] {
		t.Errorf("did not expect conflict on empty cell (0, 1)")
	}
}

func makeTestDIB(width, height, bpp int, topDown bool, compression uint32, pixels []byte) []byte {
	header := make([]byte, 40)
	binary.LittleEndian.PutUint32(header[0:4], 40)
	binary.LittleEndian.PutUint32(header[4:8], uint32(int32(width)))
	h := height
	if topDown {
		h = -height
	}
	binary.LittleEndian.PutUint32(header[8:12], uint32(int32(h)))
	binary.LittleEndian.PutUint16(header[12:14], 1)
	binary.LittleEndian.PutUint16(header[14:16], uint16(bpp))
	binary.LittleEndian.PutUint32(header[16:20], compression)
	out := header
	if compression == 3 {
		out = append(out, make([]byte, 12)...)
	}
	out = append(out, pixels...)
	return out
}

func TestDecodeDIB_24And32Bit(t *testing.T) {
	// 2x2 24-bit bottom-up (stride = 8 bytes with 2 bytes row padding)
	px24 := []byte{
		// Bottom row (y=1): Blue, Green + 2 pad
		255, 0, 0, 0, 255, 0, 0, 0,
		// Top row (y=0): Red, White + 2 pad
		0, 0, 255, 255, 255, 255, 0, 0,
	}
	img24, err := decodeDIB(makeTestDIB(2, 2, 24, false, 0, px24))
	if err != nil {
		t.Fatalf("decodeDIB 24-bit failed: %v", err)
	}
	if got := color.RGBAModel.Convert(img24.At(0, 0)).(color.RGBA); got != (color.RGBA{255, 0, 0, 255}) {
		t.Errorf("24-bit (0,0) = %+v, want red", got)
	}
	if got := color.RGBAModel.Convert(img24.At(1, 0)).(color.RGBA); got != (color.RGBA{255, 255, 255, 255}) {
		t.Errorf("24-bit (1,0) = %+v, want white", got)
	}
	if got := color.RGBAModel.Convert(img24.At(0, 1)).(color.RGBA); got != (color.RGBA{0, 0, 255, 255}) {
		t.Errorf("24-bit (0,1) = %+v, want blue", got)
	}
	if got := color.RGBAModel.Convert(img24.At(1, 1)).(color.RGBA); got != (color.RGBA{0, 255, 0, 255}) {
		t.Errorf("24-bit (1,1) = %+v, want green", got)
	}

	// 2x1 32-bit top-down BI_BITFIELDS with alpha=0 (should decode as opaque A=255)
	px32 := []byte{
		// (0,0): B=10, G=20, R=30, A=0
		10, 20, 30, 0,
		// (1,0): B=200, G=150, R=100, A=0
		200, 150, 100, 0,
	}
	img32, err := decodeDIB(makeTestDIB(2, 1, 32, true, 3, px32))
	if err != nil {
		t.Fatalf("decodeDIB 32-bit failed: %v", err)
	}
	if got := color.RGBAModel.Convert(img32.At(0, 0)).(color.RGBA); got != (color.RGBA{30, 20, 10, 255}) {
		t.Errorf("32-bit (0,0) = %+v, want {30 20 10 255}", got)
	}
	if got := color.RGBAModel.Convert(img32.At(1, 0)).(color.RGBA); got != (color.RGBA{100, 150, 200, 255}) {
		t.Errorf("32-bit (1,0) = %+v, want {100 150 200 255}", got)
	}
}

func TestTwoStageClearAndUndo(t *testing.T) {
	app := NewApp("")
	app.loadSample()
	original := app.grid

	app.hint()
	if app.grid == original {
		t.Fatal("expected hint to modify board")
	}
	if !app.hasResettableProgress() {
		t.Fatal("expected resettable progress after hint")
	}

	// First clear resets to initial givens
	app.clear()
	if app.grid != original {
		t.Fatal("first clear should reset to initial givens")
	}
	if app.selectedRow != -1 || app.selectedCol != -1 {
		t.Fatalf("first clear should unfocus grid, got (%d, %d)", app.selectedRow, app.selectedCol)
	}
	if app.hasResettableProgress() {
		t.Fatal("should have no resettable progress after resetting to givens")
	}

	// Undo brings back the hinted digit
	app.undo()
	if app.grid == original {
		t.Fatal("undo after first clear should restore hinted state")
	}

	// Clear twice empties the entire board
	app.clear()
	app.clear()
	if app.hasAnyContent() {
		t.Fatal("second clear should empty entire board")
	}

	// Undo restores the givens board
	app.undo()
	if app.grid != original {
		t.Fatal("undo after second clear should restore givens")
	}
}

func TestHintHighlightsAndExportPNG(t *testing.T) {
	// Ensure intermediate techniques populate Hint.highlights when triggered.
	var empty Board
	b, _, ok := boardFromGivens(puzzleBank[dieHard][0])
	if !ok {
		t.Fatal("failed to parse hard puzzle")
	}
	cand, _ := computeCandidates(&b)
	if h, ok := applyNakedPairs(&b, &cand); ok && len(h.highlights) == 0 {
		t.Errorf("expected naked pair hint to include highlights")
	}
	if h, ok := applyXWings(&b, &cand); ok && len(h.highlights) == 0 {
		t.Errorf("expected X-Wing hint to include highlights")
	}

	// Also construct a direct board verifying findUnlockedSingle attaches peers.
	var prev, next [9][9]uint16
	prev[0][0] = (1 << 2) | (1 << 5)
	next[0][0] = (1 << 5)
	peers := []cellCoord{{0, 3}, {0, 4}}
	h, ok := findUnlockedSingle(&empty, &prev, &next, "Naked Pair [2,7] in Row 1", peers)
	if !ok {
		t.Fatal("expected findUnlockedSingle to detect unlocked naked single")
	}
	if len(h.highlights) != 2 || h.highlights[0] != peers[0] || h.highlights[1] != peers[1] {
		t.Fatalf("unexpected highlights: %+v", h.highlights)
	}

	// Printable PNG renders a 990x990 white-background image with non-white pixels (lines + digits).
	app := NewApp("")
	app.loadSample()
	img := renderPrintablePNG(&app.grid, &app.initial)
	if img.Bounds().Dx() != 990 || img.Bounds().Dy() != 990 {
		t.Fatalf("expected 990x990 printable PNG, got %dx%d", img.Bounds().Dx(), img.Bounds().Dy())
	}
	if bg := img.RGBAAt(10, 10); bg != (color.RGBA{255, 255, 255, 255}) {
		t.Fatalf("expected white background corner, got %+v", bg)
	}
	nonWhite := 0
	for y := 0; y < 990; y += 5 {
		for x := 0; x < 990; x += 5 {
			if img.RGBAAt(x, y) != (color.RGBA{255, 255, 255, 255}) {
				nonWhite++
			}
		}
	}
	if nonWhite == 0 {
		t.Fatal("printable PNG appears completely blank")
	}
}
