package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

type persistedState struct {
	Settings Settings `json:"settings"`
	Stats    AllStats `json:"stats"`
}

// Store persists user preferences and per-difficulty game statistics as atomic JSON.
type Store struct {
	mu       sync.Mutex
	dir      string
	filePath string
	state    persistedState
}

func DefaultSettings() Settings {
	return Settings{
		Theme:              "dark",
		SoundEnabled:       true,
		SoundVolume:        0.7,
		Difficulty:         DiffExpert,
		CustomCols:         20,
		CustomRows:         16,
		CustomMines:        48,
		ShowQuestionMarks:  false,
		HighlightNeighbors: false,
		ZoomMode:           "fit",
		ZoomPct:            100,
	}
}

func resolveDataDir(customDir string) string {
	if d := strings.TrimSpace(customDir); d != "" {
		return d
	}
	if appData := os.Getenv("APPDATA"); appData != "" {
		return filepath.Join(appData, "Hexsweep")
	}
	if home, err := os.UserHomeDir(); err == nil {
		return filepath.Join(home, ".hexsweep")
	}
	return "."
}

// NewStore initializes the store directory and loads persisted settings and stats.
func NewStore(customDir string) (*Store, error) {
	dir := resolveDataDir(customDir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("create storage directory: %w", err)
	}
	st := &Store{
		dir:      dir,
		filePath: filepath.Join(dir, "settings.json"),
		state: persistedState{
			Settings: DefaultSettings(),
		},
	}
	st.load()
	return st, nil
}

func (s *Store) Dir() string {
	return s.dir
}

func (s *Store) load() {
	raw, err := os.ReadFile(s.filePath)
	if err != nil {
		return
	}
	var loaded persistedState
	if err := json.Unmarshal(raw, &loaded); err != nil {
		return
	}
	s.state.Settings = normalizeSettings(loaded.Settings)
	s.state.Stats = loaded.Stats
}

func normalizeSettings(cfg Settings) Settings {
	def := DefaultSettings()
	switch cfg.Theme {
	case "dark", "light", "system":
	default:
		cfg.Theme = def.Theme
	}
	if cfg.SoundVolume < 0 {
		cfg.SoundVolume = 0
	} else if cfg.SoundVolume > 1 {
		cfg.SoundVolume = 1
	}
	switch cfg.Difficulty {
	case DiffBeginner, DiffIntermediate, DiffExpert, DiffCustom:
	default:
		cfg.Difficulty = def.Difficulty
	}
	if cfg.CustomCols == 0 && cfg.CustomRows == 0 && cfg.CustomMines == 0 {
		cfg.CustomCols = def.CustomCols
		cfg.CustomRows = def.CustomRows
		cfg.CustomMines = def.CustomMines
	} else {
		cfg.CustomCols, cfg.CustomRows, cfg.CustomMines = ClampCustom(cfg.CustomCols, cfg.CustomRows, cfg.CustomMines)
	}
	if cfg.ZoomMode != "fit" && cfg.ZoomMode != "custom" {
		cfg.ZoomMode = def.ZoomMode
	}
	if cfg.ZoomPct < 50 || cfg.ZoomPct > 200 {
		cfg.ZoomPct = def.ZoomPct
	}
	return cfg
}

func (s *Store) saveLocked() error {
	raw, err := json.MarshalIndent(s.state, "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\r', '\n')
	tmp := s.filePath + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, s.filePath)
}

func (s *Store) GetSettings() Settings {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.state.Settings
}

func (s *Store) UpdateSettings(patch SettingsPatch) Settings {
	s.mu.Lock()
	defer s.mu.Unlock()

	cfg := s.state.Settings
	if patch.Theme != nil {
		cfg.Theme = *patch.Theme
	}
	if patch.SoundEnabled != nil {
		cfg.SoundEnabled = *patch.SoundEnabled
	}
	if patch.SoundVolume != nil {
		cfg.SoundVolume = *patch.SoundVolume
	}
	if patch.Difficulty != nil {
		cfg.Difficulty = *patch.Difficulty
	}
	if patch.CustomCols != nil {
		cfg.CustomCols = *patch.CustomCols
	}
	if patch.CustomRows != nil {
		cfg.CustomRows = *patch.CustomRows
	}
	if patch.CustomMines != nil {
		cfg.CustomMines = *patch.CustomMines
	}
	if patch.ShowQuestionMarks != nil {
		cfg.ShowQuestionMarks = *patch.ShowQuestionMarks
	}
	if patch.HighlightNeighbors != nil {
		cfg.HighlightNeighbors = *patch.HighlightNeighbors
	}
	if patch.ZoomMode != nil {
		cfg.ZoomMode = *patch.ZoomMode
	}
	if patch.ZoomPct != nil {
		cfg.ZoomPct = *patch.ZoomPct
	}

	s.state.Settings = normalizeSettings(cfg)
	_ = s.saveLocked()
	return s.state.Settings
}

func cloneStats(in AllStats) AllStats {
	cloneOne := func(d DifficultyStats) DifficultyStats {
		if len(d.TopTimes) > 0 {
			d.TopTimes = append([]TimeRecord(nil), d.TopTimes...)
		}
		return d
	}
	return AllStats{
		Beginner:     cloneOne(in.Beginner),
		Intermediate: cloneOne(in.Intermediate),
		Expert:       cloneOne(in.Expert),
		Custom:       cloneOne(in.Custom),
	}
}

func (s *Store) GetStats() AllStats {
	s.mu.Lock()
	defer s.mu.Unlock()
	return cloneStats(s.state.Stats)
}

func (s *Store) statsPtrLocked(diff string) *DifficultyStats {
	switch diff {
	case DiffBeginner:
		return &s.state.Stats.Beginner
	case DiffIntermediate:
		return &s.state.Stats.Intermediate
	case DiffExpert:
		return &s.state.Stats.Expert
	default:
		return &s.state.Stats.Custom
	}
}

// RecordResult updates win/loss stats and returns true if this win set a new personal best.
// Replayed same-board wins do not overwrite official best-time records.
func (s *Store) RecordResult(diff string, won bool, elapsedMs int64, restarted bool) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	ds := s.statsPtrLocked(diff)
	ds.GamesPlayed++
	newBest := false
	if won {
		ds.GamesWon++
		ds.CurrentStreak++
		if ds.CurrentStreak > ds.BestStreak {
			ds.BestStreak = ds.CurrentStreak
		}
		if !restarted && diff != DiffCustom && elapsedMs > 0 {
			nowStr := time.Now().Format("2006-01-02")
			if ds.BestTimeMs == 0 || elapsedMs < ds.BestTimeMs {
				ds.BestTimeMs = elapsedMs
				ds.BestTimeDate = nowStr
				newBest = true
			}
			ds.TopTimes = append(ds.TopTimes, TimeRecord{
				TimeMs: elapsedMs,
				Date:   nowStr,
			})
			sort.Slice(ds.TopTimes, func(i, j int) bool {
				return ds.TopTimes[i].TimeMs < ds.TopTimes[j].TimeMs
			})
			if len(ds.TopTimes) > 5 {
				ds.TopTimes = ds.TopTimes[:5]
			}
		}
	} else {
		ds.CurrentStreak = 0
	}
	_ = s.saveLocked()
	return newBest
}

// ResetStats clears statistics for a single difficulty or all difficulties when diff == "".
func (s *Store) ResetStats(diff string) AllStats {
	s.mu.Lock()
	defer s.mu.Unlock()

	switch diff {
	case DiffBeginner:
		s.state.Stats.Beginner = DifficultyStats{}
	case DiffIntermediate:
		s.state.Stats.Intermediate = DifficultyStats{}
	case DiffExpert:
		s.state.Stats.Expert = DifficultyStats{}
	case DiffCustom:
		s.state.Stats.Custom = DifficultyStats{}
	default:
		s.state.Stats = AllStats{}
	}
	_ = s.saveLocked()
	return cloneStats(s.state.Stats)
}
