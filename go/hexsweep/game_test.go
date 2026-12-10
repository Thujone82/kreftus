package main

import (
	"testing"
	"time"
)

func TestNeighborsSymmetryAndCounts(t *testing.T) {
	sizes := [][2]int{
		{6, 6},
		{10, 9},
		{16, 14},
		{24, 20},
	}

	for _, sz := range sizes {
		cols, rows := sz[0], sz[1]
		for r := 0; r < rows; r++ {
			for c := 0; c < cols; c++ {
				nbrs := Neighbors(c, r, cols, rows)
				if c > 0 && c < cols-1 && r > 0 && r < rows-1 {
					if len(nbrs) != 6 {
						t.Fatalf("interior cell (%d,%d) on %dx%d has %d neighbors, want 6", c, r, cols, rows, len(nbrs))
					}
				}
				seen := make(map[Coord]bool)
				for _, n := range nbrs {
					if seen[n] {
						t.Fatalf("duplicate neighbor %v for (%d,%d)", n, c, r)
					}
					seen[n] = true

					back := Neighbors(n.Col, n.Row, cols, rows)
					found := false
					for _, b := range back {
						if b.Col == c && b.Row == r {
							found = true
							break
						}
					}
					if !found {
						t.Fatalf("asymmetric neighbor: (%d,%d) -> (%d,%d) not reciprocated", c, r, n.Col, n.Row)
					}
				}
			}
		}
	}

	// Verify corner neighbor counts on even-r grid:
	// (0,0) is even row (shifted right by +0.5): neighbors are (1,0), (0,1), (1,1) -> 3
	if got := len(Neighbors(0, 0, 10, 9)); got != 3 {
		t.Fatalf("(0,0) neighbors = %d, want 3", got)
	}
	// (0,1) is odd row (flush left): neighbors are (1,1), (0,0), (0,2) -> 3
	if got := len(Neighbors(0, 1, 10, 9)); got != 3 {
		t.Fatalf("(0,1) neighbors = %d, want 3", got)
	}
}

func TestFirstClickSafetyAndFloodFill(t *testing.T) {
	g := NewGameEngine(DiffExpert, 0, 0, 0)
	g.NewGame(DiffExpert, 0, 0, 0, 12345)

	waves, sound, changed := g.Reveal(12, 10)
	if !changed {
		t.Fatal("first reveal should change board")
	}
	if len(waves) < 7 {
		t.Fatalf("expected zero-neighborhood flood fill of >=7 cells, got %d", len(waves))
	}
	if sound != "cascade" {
		t.Fatalf("expected cascade sound on first open, got %q", sound)
	}

	// Verify clicked cell and all neighbors are safe and have no mines.
	id := g.idx(12, 10)
	if g.cells[id].mine || g.cells[id].adj != 0 {
		t.Fatalf("first clicked cell has mine=%v adj=%d, want safe & adj=0", g.cells[id].mine, g.cells[id].adj)
	}
	for _, n := range Neighbors(12, 10, g.cols, g.rows) {
		if g.cells[g.idx(n.Col, n.Row)].mine {
			t.Fatalf("neighbor %v of first click has a mine", n)
		}
	}

	// Verify snapshot hides unrevealed mines during play.
	snap := g.Snapshot(false)
	for _, cv := range snap.Cells {
		if cv.Mine {
			t.Fatal("Snapshot leaked mine location during active game")
		}
	}
}

func TestToggleFlagAndQuestionCycle(t *testing.T) {
	g := NewGameEngine(DiffBeginner, 0, 0, 0)
	g.NewGame(DiffBeginner, 0, 0, 0, 99)

	// Without question marks: hidden -> flagged -> hidden
	s, ok := g.ToggleFlag(0, 0, false)
	if !ok || s != "flag" || g.flagsPlaced != 1 {
		t.Fatalf("flag failed: ok=%v sound=%q flags=%d", ok, s, g.flagsPlaced)
	}
	s, ok = g.ToggleFlag(0, 0, false)
	if !ok || s != "unflag" || g.flagsPlaced != 0 {
		t.Fatalf("unflag failed: ok=%v sound=%q flags=%d", ok, s, g.flagsPlaced)
	}

	// With question marks: hidden -> flagged -> question -> hidden
	if s, ok := g.ToggleFlag(1, 1, true); !ok || s != "flag" {
		t.Fatalf("expected flag, got %v %q", ok, s)
	}
	if s, ok := g.ToggleFlag(1, 1, true); !ok || s != "question" || g.flagsPlaced != 0 {
		t.Fatalf("expected question with 0 flags, got %v %q flags=%d", ok, s, g.flagsPlaced)
	}
	if s, ok := g.ToggleFlag(1, 1, true); !ok || s != "unflag" {
		t.Fatalf("expected unflag, got %v %q", ok, s)
	}

	// Over-flagging allows negative MinesRemaining just like classic Minesweeper.
	for c := 0; c < g.cols; c++ {
		g.ToggleFlag(c, 0, false)
	}
	for c := 0; c < 4; c++ {
		g.ToggleFlag(c, 1, false)
	}
	snap := g.Snapshot(false)
	if snap.MinesRemaining >= 0 {
		t.Fatalf("expected negative MinesRemaining when over-flagged, got %d", snap.MinesRemaining)
	}
}

func TestChordSuccessAndWrongFlagExplosion(t *testing.T) {
	// Deterministic tiny 6x6 board with 1 mine at (0,0)
	g := NewGameEngine(DiffCustom, 6, 6, 1)
	g.mu.Lock()
	g.cells[g.idx(0, 0)].mine = true
	for r := 0; r < g.rows; r++ {
		for c := 0; c < g.cols; c++ {
			if g.cells[g.idx(c, r)].mine {
				continue
			}
			cnt := 0
			for _, n := range Neighbors(c, r, g.cols, g.rows) {
				if g.cells[g.idx(n.Col, n.Row)].mine {
					cnt++
				}
			}
			g.cells[g.idx(c, r)].adj = cnt
		}
	}
	g.minesPlaced = true
	g.mu.Unlock()

	// Reveal (1,0) which has adj=1 (adjacent to (0,0)).
	_, _, changed := g.Reveal(1, 0)
	if !changed {
		t.Fatal("expected reveal of (1,0) to succeed")
	}
	// Chord before flagging should do nothing.
	if _, _, ok := g.Chord(1, 0); ok {
		t.Fatal("chord should not fire before flags match adj")
	}

	// Flag (0,0) correctly and chord (1,0): reveals remaining neighbors and wins!
	g.ToggleFlag(0, 0, false)
	_, sound, ok := g.Chord(1, 0)
	if !ok || sound != "win" {
		t.Fatalf("expected chord to win board, got ok=%v sound=%q status=%s", ok, sound, g.status)
	}

	// Restart same board, place a WRONG flag at (2,0), and chord (1,0) -> detonates (0,0)!
	g.RestartSameBoard()
	if !g.restarted || !g.minesPlaced {
		t.Fatal("RestartSameBoard should preserve minesPlaced and set restarted=true")
	}
	g.Reveal(1, 0)
	g.ToggleFlag(2, 0, false) // wrong flag!
	_, sound, ok = g.Chord(1, 0)
	if !ok || sound != "lose" || g.status != StatusLost {
		t.Fatalf("expected chord with wrong flag to lose, got ok=%v sound=%q status=%s", ok, sound, g.status)
	}
	snap := g.Snapshot(false)
	if !snap.Cells[g.idx(2, 0)].WrongFlag {
		t.Fatal("expected wrong flag at (2,0) to be marked WrongFlag on loss")
	}
	if !snap.Cells[g.idx(0, 0)].Exploded || !snap.Cells[g.idx(0, 0)].Mine {
		t.Fatal("expected mine at (0,0) to be exposed and exploded")
	}
}

func TestPauseExcludesPausedDuration(t *testing.T) {
	now := time.Unix(1000, 0)
	g := NewGameEngine(DiffBeginner, 0, 0, 0)
	g.now = func() time.Time { return now }
	g.NewGame(DiffBeginner, 0, 0, 0, 7)

	g.Reveal(4, 4) // starts at t=1000
	now = now.Add(5 * time.Second)
	if !g.SetPaused(true) {
		t.Fatal("SetPaused(true) should succeed while playing")
	}
	now = now.Add(30 * time.Second) // paused for 30s
	if !g.SetPaused(false) {
		t.Fatal("SetPaused(false) should succeed while paused")
	}
	now = now.Add(3 * time.Second)

	snap := g.Snapshot(false)
	if snap.ElapsedMs != 8000 {
		t.Fatalf("expected 8000ms excluding 30s pause, got %dms", snap.ElapsedMs)
	}
}
