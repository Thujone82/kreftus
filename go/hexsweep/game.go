package main

import (
	"crypto/rand"
	"encoding/binary"
	mathrand "math/rand"
	"sync"
	"time"
)

type cell struct {
	mine     bool
	adj      int
	state    int
	exploded bool
}

// Game manages a thread-safe hexagonal Minesweeper board using pointy-top even-r coordinates.
type Game struct {
	mu                 sync.Mutex
	difficulty         string
	cols               int
	rows               int
	totalMines         int
	cells              []cell
	status             string
	minesPlaced        bool
	restarted          bool
	newBestTime        bool
	seed               int64
	revealedSafe       int
	flagsPlaced        int
	startedAt          time.Time
	endedAt            time.Time
	elapsedBeforePause time.Duration
	lastRevealed       []RevealWave
	lastSound          string
	now                func() time.Time
}

var evenRowOffsets = [6][2]int{
	{-1, 0}, {+1, 0}, {0, -1}, {+1, -1}, {0, +1}, {+1, +1},
}

var oddRowOffsets = [6][2]int{
	{-1, 0}, {+1, 0}, {-1, -1}, {0, -1}, {-1, +1}, {0, +1},
}

// ClampCustom constrains custom board dimensions and mine count to safe playable ranges.
func ClampCustom(cols, rows, mines int) (int, int, int) {
	if cols < MinCols {
		cols = MinCols
	} else if cols > MaxCols {
		cols = MaxCols
	}
	if rows < MinRows {
		rows = MinRows
	} else if rows > MaxRows {
		rows = MaxRows
	}
	maxMines := cols*rows - 8
	if maxMines < 1 {
		maxMines = 1
	}
	if mines < 1 {
		mines = 1
	} else if mines > maxMines {
		mines = maxMines
	}
	return cols, rows, mines
}

// Neighbors returns all valid in-bounds neighboring coordinates for a pointy-top even-r hex cell.
func Neighbors(col, row, cols, rows int) []Coord {
	if col < 0 || col >= cols || row < 0 || row >= rows {
		return nil
	}
	offsets := oddRowOffsets
	if row%2 == 0 {
		offsets = evenRowOffsets
	}
	out := make([]Coord, 0, 6)
	for _, off := range offsets {
		nc := col + off[0]
		nr := row + off[1]
		if nc >= 0 && nc < cols && nr >= 0 && nr < rows {
			out = append(out, Coord{Col: nc, Row: nr})
		}
	}
	return out
}

func randomSeed() int64 {
	var b [8]byte
	if _, err := rand.Read(b[:]); err == nil {
		s := int64(binary.LittleEndian.Uint64(b[:]))
		if s != 0 {
			return s
		}
	}
	return time.Now().UnixNano()
}

// NewGameEngine creates a new Game initialized to the given difficulty (or custom dimensions).
func NewGameEngine(diff string, cols, rows, mines int) *Game {
	g := &Game{
		now: time.Now,
	}
	g.NewGame(diff, cols, rows, mines, 0)
	return g
}

func (g *Game) idx(col, row int) int {
	return row*g.cols + col
}

func (g *Game) inBounds(col, row int) bool {
	return col >= 0 && col < g.cols && row >= 0 && row < g.rows
}

// NewGame resets the board to a fresh ready state. If seed == 0, a cryptographic seed is chosen.
func (g *Game) NewGame(diff string, cols, rows, mines int, seed int64) {
	g.mu.Lock()
	defer g.mu.Unlock()

	switch diff {
	case DiffBeginner, DiffIntermediate, DiffExpert:
		cols, rows, mines = PresetConfig(diff)
	case DiffCustom:
		cols, rows, mines = ClampCustom(cols, rows, mines)
	default:
		diff = DiffExpert
		cols, rows, mines = PresetConfig(DiffExpert)
	}

	if seed == 0 {
		seed = randomSeed()
	}

	g.difficulty = diff
	g.cols = cols
	g.rows = rows
	g.totalMines = mines
	g.cells = make([]cell, cols*rows)
	g.status = StatusReady
	g.minesPlaced = false
	g.restarted = false
	g.newBestTime = false
	g.seed = seed
	g.revealedSafe = 0
	g.flagsPlaced = 0
	g.startedAt = time.Time{}
	g.endedAt = time.Time{}
	g.elapsedBeforePause = 0
	g.lastRevealed = nil
	g.lastSound = ""
}

// RestartSameBoard resets player progress on the current mine layout (if placed), or starts fresh.
func (g *Game) RestartSameBoard() {
	g.mu.Lock()
	defer g.mu.Unlock()

	if !g.minesPlaced {
		for i := range g.cells {
			g.cells[i].state = CellHidden
			g.cells[i].exploded = false
		}
		g.restarted = false
	} else {
		for i := range g.cells {
			g.cells[i].state = CellHidden
			g.cells[i].exploded = false
		}
		g.restarted = true
	}

	g.status = StatusReady
	g.newBestTime = false
	g.revealedSafe = 0
	g.flagsPlaced = 0
	g.startedAt = time.Time{}
	g.endedAt = time.Time{}
	g.elapsedBeforePause = 0
	g.lastRevealed = nil
	g.lastSound = ""
}

func (g *Game) placeMines(safeCol, safeRow int) {
	total := g.cols * g.rows
	excluded := make([]bool, total)
	excluded[g.idx(safeCol, safeRow)] = true
	excludedCount := 1

	nbrs := Neighbors(safeCol, safeRow, g.cols, g.rows)
	if total-(1+len(nbrs)) >= g.totalMines {
		for _, n := range nbrs {
			ni := g.idx(n.Col, n.Row)
			if !excluded[ni] {
				excluded[ni] = true
				excludedCount++
			}
		}
	}

	candidates := make([]int, 0, total-excludedCount)
	for i := 0; i < total; i++ {
		if !excluded[i] {
			candidates = append(candidates, i)
		}
	}

	rng := mathrand.New(mathrand.NewSource(g.seed))
	rng.Shuffle(len(candidates), func(i, j int) {
		candidates[i], candidates[j] = candidates[j], candidates[i]
	})

	for i := 0; i < g.totalMines && i < len(candidates); i++ {
		g.cells[candidates[i]].mine = true
	}

	for r := 0; r < g.rows; r++ {
		for c := 0; c < g.cols; c++ {
			id := g.idx(c, r)
			if g.cells[id].mine {
				continue
			}
			count := 0
			for _, n := range Neighbors(c, r, g.cols, g.rows) {
				if g.cells[g.idx(n.Col, n.Row)].mine {
					count++
				}
			}
			g.cells[id].adj = count
		}
	}
	g.minesPlaced = true
}

// Reveal opens (col, row) and performs BFS flood-fill if adj == 0.
func (g *Game) Reveal(col, row int) (waves []RevealWave, soundEvent string, changed bool) {
	g.mu.Lock()
	defer g.mu.Unlock()

	if (g.status != StatusReady && g.status != StatusPlaying) || !g.inBounds(col, row) {
		return nil, "", false
	}

	id := g.idx(col, row)
	if g.cells[id].state == CellRevealed || g.cells[id].state == CellFlagged {
		return nil, "", false
	}

	if g.status == StatusReady {
		if !g.minesPlaced {
			g.placeMines(col, row)
		}
		g.status = StatusPlaying
		g.startedAt = g.now()
		g.elapsedBeforePause = 0
	}

	if g.cells[id].mine {
		g.cells[id].state = CellRevealed
		g.cells[id].exploded = true
		g.status = StatusLost
		g.endedAt = g.now()
		g.lastRevealed = nil
		g.lastSound = "lose"
		return nil, "lose", true
	}

	waves = g.floodReveal([]Coord{{Col: col, Row: row}})
	g.lastRevealed = waves

	if g.checkWinLocked() {
		g.lastSound = "win"
		return waves, "win", true
	}

	if len(waves) > 1 {
		soundEvent = "cascade"
	} else {
		soundEvent = "reveal"
	}
	g.lastSound = soundEvent
	return waves, soundEvent, true
}

func (g *Game) floodReveal(seeds []Coord) []RevealWave {
	type queueItem struct {
		col  int
		row  int
		dist int
	}

	q := make([]queueItem, 0, len(seeds)*4)
	waves := make([]RevealWave, 0, len(seeds)*4)

	for _, s := range seeds {
		id := g.idx(s.Col, s.Row)
		if g.cells[id].state == CellRevealed || g.cells[id].state == CellFlagged || g.cells[id].mine {
			continue
		}
		g.cells[id].state = CellRevealed
		g.revealedSafe++
		waves = append(waves, RevealWave{Col: s.Col, Row: s.Row, Dist: 0})
		if g.cells[id].adj == 0 {
			q = append(q, queueItem{col: s.Col, row: s.Row, dist: 0})
		}
	}

	for head := 0; head < len(q); head++ {
		cur := q[head]
		for _, n := range Neighbors(cur.col, cur.row, g.cols, g.rows) {
			nid := g.idx(n.Col, n.Row)
			if g.cells[nid].state == CellRevealed || g.cells[nid].state == CellFlagged || g.cells[nid].mine {
				continue
			}
			g.cells[nid].state = CellRevealed
			g.revealedSafe++
			dist := cur.dist + 1
			waves = append(waves, RevealWave{Col: n.Col, Row: n.Row, Dist: dist})
			if g.cells[nid].adj == 0 {
				q = append(q, queueItem{col: n.Col, row: n.Row, dist: dist})
			}
		}
	}
	return waves
}

func (g *Game) checkWinLocked() bool {
	safeTotal := g.cols*g.rows - g.totalMines
	if g.revealedSafe < safeTotal {
		return false
	}
	g.status = StatusWon
	g.endedAt = g.now()
	for i := range g.cells {
		if g.cells[i].mine && g.cells[i].state != CellFlagged {
			g.cells[i].state = CellFlagged
			g.flagsPlaced++
		}
	}
	return true
}

// ToggleFlag cycles hidden -> flagged -> (optional question) -> hidden.
func (g *Game) ToggleFlag(col, row int, allowQuestion bool) (soundEvent string, changed bool) {
	g.mu.Lock()
	defer g.mu.Unlock()

	if (g.status != StatusReady && g.status != StatusPlaying) || !g.inBounds(col, row) {
		return "", false
	}

	id := g.idx(col, row)
	switch g.cells[id].state {
	case CellHidden:
		g.cells[id].state = CellFlagged
		g.flagsPlaced++
		soundEvent = "flag"
	case CellFlagged:
		g.flagsPlaced--
		if allowQuestion {
			g.cells[id].state = CellQuestion
			soundEvent = "question"
		} else {
			g.cells[id].state = CellHidden
			soundEvent = "unflag"
		}
	case CellQuestion:
		g.cells[id].state = CellHidden
		soundEvent = "unflag"
	default:
		return "", false
	}

	g.lastRevealed = nil
	g.lastSound = soundEvent
	return soundEvent, true
}

// Chord reveals unflagged neighbors around a revealed cell when adjacent flag count matches cell.adj.
func (g *Game) Chord(col, row int) (waves []RevealWave, soundEvent string, changed bool) {
	g.mu.Lock()
	defer g.mu.Unlock()

	if g.status != StatusPlaying || !g.inBounds(col, row) {
		return nil, "", false
	}
	id := g.idx(col, row)
	if g.cells[id].state != CellRevealed || g.cells[id].adj <= 0 {
		return nil, "", false
	}

	nbrs := Neighbors(col, row, g.cols, g.rows)
	flagged := 0
	var targets []Coord
	for _, n := range nbrs {
		st := g.cells[g.idx(n.Col, n.Row)].state
		if st == CellFlagged {
			flagged++
		} else if st == CellHidden || st == CellQuestion {
			targets = append(targets, n)
		}
	}
	if flagged != g.cells[id].adj || len(targets) == 0 {
		return nil, "", false
	}

	hitMine := false
	for _, t := range targets {
		tid := g.idx(t.Col, t.Row)
		if g.cells[tid].mine {
			g.cells[tid].state = CellRevealed
			g.cells[tid].exploded = true
			hitMine = true
		}
	}
	if hitMine {
		g.status = StatusLost
		g.endedAt = g.now()
		g.lastRevealed = nil
		g.lastSound = "lose"
		return nil, "lose", true
	}

	waves = g.floodReveal(targets)
	g.lastRevealed = waves

	if g.checkWinLocked() {
		g.lastSound = "win"
		return waves, "win", true
	}

	if len(waves) > len(targets) {
		soundEvent = "cascade"
	} else {
		soundEvent = "chord"
	}
	g.lastSound = soundEvent
	return waves, soundEvent, true
}

// SetPaused pauses an active game or resumes a paused game without counting paused duration.
func (g *Game) SetPaused(paused bool) bool {
	g.mu.Lock()
	defer g.mu.Unlock()

	if paused {
		if g.status != StatusPlaying {
			return false
		}
		g.elapsedBeforePause += g.now().Sub(g.startedAt)
		g.status = StatusPaused
		g.lastRevealed = nil
		g.lastSound = "ui"
		return true
	}
	if g.status != StatusPaused {
		return false
	}
	g.startedAt = g.now()
	g.status = StatusPlaying
	g.lastRevealed = nil
	g.lastSound = "ui"
	return true
}

func (g *Game) elapsedMsLocked() int64 {
	switch g.status {
	case StatusReady:
		return 0
	case StatusPlaying:
		d := g.elapsedBeforePause + g.now().Sub(g.startedAt)
		if d < 0 {
			return 0
		}
		return d.Milliseconds()
	case StatusPaused:
		if g.elapsedBeforePause < 0 {
			return 0
		}
		return g.elapsedBeforePause.Milliseconds()
	case StatusWon, StatusLost:
		d := g.elapsedBeforePause + g.endedAt.Sub(g.startedAt)
		if d < 0 {
			return 0
		}
		return d.Milliseconds()
	default:
		return 0
	}
}

// MarkNewBest records whether the just-won game set a new personal best.
func (g *Game) MarkNewBest(newBest bool) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.newBestTime = newBest
}

// Snapshot builds a JSON-safe view of the current board without leaking unrevealed mines.
func (g *Game) Snapshot(includeWaves bool) GameSnapshot {
	g.mu.Lock()
	defer g.mu.Unlock()

	terminal := g.status == StatusWon || g.status == StatusLost
	views := make([]CellView, len(g.cells))
	for i, c := range g.cells {
		cv := CellView{
			State: c.state,
			Adj:   -1,
		}
		if c.state == CellRevealed && !c.mine {
			cv.Adj = c.adj
		}
		if terminal {
			cv.Mine = c.mine
			cv.Exploded = c.exploded
			if g.status == StatusLost && c.state == CellFlagged && !c.mine {
				cv.WrongFlag = true
			}
		}
		views[i] = cv
	}

	var waves []RevealWave
	if includeWaves && len(g.lastRevealed) > 0 {
		waves = append([]RevealWave(nil), g.lastRevealed...)
	}

	return GameSnapshot{
		Version:        appVersion,
		BuildCommit:    buildCommit,
		BuildTime:      buildTime,
		Status:         g.status,
		Difficulty:     g.difficulty,
		Cols:           g.cols,
		Rows:           g.rows,
		TotalMines:     g.totalMines,
		FlagsPlaced:    g.flagsPlaced,
		MinesRemaining: g.totalMines - g.flagsPlaced,
		RevealedCount:  g.revealedSafe,
		SafeTotal:      g.cols*g.rows - g.totalMines,
		ElapsedMs:      g.elapsedMsLocked(),
		Restarted:      g.restarted,
		NewBestTime:    g.newBestTime,
		CanRestart:     g.minesPlaced,
		Cells:          views,
		LastRevealed:   waves,
		SoundEvent:     g.lastSound,
	}
}
