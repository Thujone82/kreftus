package main

const appVersion = "0.1.0"

var (
	buildCommit = "dev"
	buildTime   = ""
)

const (
	DiffBeginner     = "beginner"
	DiffIntermediate = "intermediate"
	DiffExpert       = "expert"
	DiffCustom       = "custom"
)

const (
	StatusReady   = "ready"
	StatusPlaying = "playing"
	StatusPaused  = "paused"
	StatusWon     = "won"
	StatusLost    = "lost"
)

const (
	CellHidden   = 0
	CellRevealed = 1
	CellFlagged  = 2
	CellQuestion = 3
)

const (
	MinCols = 6
	MaxCols = 40
	MinRows = 6
	MaxRows = 30
)

// PresetConfig returns the board dimensions and mine count for a standard difficulty.
func PresetConfig(diff string) (cols, rows, mines int) {
	switch diff {
	case DiffBeginner:
		return 10, 9, 12
	case DiffIntermediate:
		return 16, 14, 32
	case DiffExpert:
		return 24, 20, 56
	default:
		return 24, 20, 56
	}
}

// DifficultyLabel returns a display name for the window title and status bar.
func DifficultyLabel(diff string) string {
	switch diff {
	case DiffBeginner:
		return "Beginner"
	case DiffIntermediate:
		return "Intermediate"
	case DiffExpert:
		return "Expert"
	case DiffCustom:
		return "Custom"
	default:
		return "Expert"
	}
}

type Coord struct {
	Col int `json:"col"`
	Row int `json:"row"`
}

type RevealWave struct {
	Col  int `json:"col"`
	Row  int `json:"row"`
	Dist int `json:"dist"`
}

type CellView struct {
	State     int  `json:"state"`
	Adj       int  `json:"adj"`
	Mine      bool `json:"mine,omitempty"`
	Exploded  bool `json:"exploded,omitempty"`
	WrongFlag bool `json:"wrongFlag,omitempty"`
}

type Settings struct {
	Theme              string  `json:"theme"`
	SoundEnabled       bool    `json:"soundEnabled"`
	SoundVolume        float64 `json:"soundVolume"`
	Difficulty         string  `json:"difficulty"`
	CustomCols         int     `json:"customCols"`
	CustomRows         int     `json:"customRows"`
	CustomMines        int     `json:"customMines"`
	ShowQuestionMarks  bool    `json:"showQuestionMarks"`
	HighlightNeighbors bool    `json:"highlightNeighbors"`
	ZoomMode           string  `json:"zoomMode"`
	ZoomPct            int     `json:"zoomPct"`
}

type SettingsPatch struct {
	Theme              *string  `json:"theme,omitempty"`
	SoundEnabled       *bool    `json:"soundEnabled,omitempty"`
	SoundVolume        *float64 `json:"soundVolume,omitempty"`
	Difficulty         *string  `json:"difficulty,omitempty"`
	CustomCols         *int     `json:"customCols,omitempty"`
	CustomRows         *int     `json:"customRows,omitempty"`
	CustomMines        *int     `json:"customMines,omitempty"`
	ShowQuestionMarks  *bool    `json:"showQuestionMarks,omitempty"`
	HighlightNeighbors *bool    `json:"highlightNeighbors,omitempty"`
	ZoomMode           *string  `json:"zoomMode,omitempty"`
	ZoomPct            *int     `json:"zoomPct,omitempty"`
}

type TimeRecord struct {
	TimeMs int64  `json:"timeMs"`
	Date   string `json:"date"`
}

type DifficultyStats struct {
	GamesPlayed   int          `json:"gamesPlayed"`
	GamesWon      int          `json:"gamesWon"`
	CurrentStreak int          `json:"currentStreak"`
	BestStreak    int          `json:"bestStreak"`
	BestTimeMs    int64        `json:"bestTimeMs"`
	BestTimeDate  string       `json:"bestTimeDate,omitempty"`
	TopTimes      []TimeRecord `json:"topTimes,omitempty"`
}

type AllStats struct {
	Beginner     DifficultyStats `json:"beginner"`
	Intermediate DifficultyStats `json:"intermediate"`
	Expert       DifficultyStats `json:"expert"`
	Custom       DifficultyStats `json:"custom"`
}

type GameSnapshot struct {
	Version        string       `json:"version"`
	BuildCommit    string       `json:"buildCommit"`
	BuildTime      string       `json:"buildTime"`
	SystemDark     bool         `json:"systemDark"`
	Settings       Settings     `json:"settings"`
	Stats          AllStats     `json:"stats"`
	Status         string       `json:"status"`
	Difficulty     string       `json:"difficulty"`
	Cols           int          `json:"cols"`
	Rows           int          `json:"rows"`
	TotalMines     int          `json:"totalMines"`
	FlagsPlaced    int          `json:"flagsPlaced"`
	MinesRemaining int          `json:"minesRemaining"`
	RevealedCount  int          `json:"revealedCount"`
	SafeTotal      int          `json:"safeTotal"`
	ElapsedMs      int64        `json:"elapsedMs"`
	Restarted      bool         `json:"restarted"`
	NewBestTime    bool         `json:"newBestTime"`
	CanRestart     bool         `json:"canRestart"`
	Cells          []CellView   `json:"cells"`
	LastRevealed   []RevealWave `json:"lastRevealed,omitempty"`
	SoundEvent     string       `json:"soundEvent,omitempty"`
}
