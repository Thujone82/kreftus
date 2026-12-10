package main

import (
	"testing"
)

func TestStorePersistenceAndStats(t *testing.T) {
	dir := t.TempDir()
	st, err := NewStore(dir)
	if err != nil {
		t.Fatalf("NewStore failed: %v", err)
	}

	def := st.GetSettings()
	if def.Theme != "dark" || def.Difficulty != DiffExpert || !def.SoundEnabled {
		t.Fatalf("unexpected default settings: %+v", def)
	}

	light := "light"
	muted := false
	vol := 0.35
	updated := st.UpdateSettings(SettingsPatch{
		Theme:        &light,
		SoundEnabled: &muted,
		SoundVolume:  &vol,
	})
	if updated.Theme != "light" || updated.SoundEnabled || updated.SoundVolume != 0.35 {
		t.Fatalf("unexpected updated settings: %+v", updated)
	}

	// Reload from disk
	st2, err := NewStore(dir)
	if err != nil {
		t.Fatalf("reload NewStore failed: %v", err)
	}
	reloaded := st2.GetSettings()
	if reloaded.Theme != "light" || reloaded.SoundEnabled || reloaded.SoundVolume != 0.35 {
		t.Fatalf("persisted settings mismatch: %+v", reloaded)
	}

	// Record wins & best times
	if !st2.RecordResult(DiffBeginner, true, 15200, false) {
		t.Fatal("first win should set newBest=true")
	}
	if st2.RecordResult(DiffBeginner, true, 18000, false) {
		t.Fatal("slower win should not set newBest=true")
	}
	if !st2.RecordResult(DiffBeginner, true, 11400, false) {
		t.Fatal("faster win should set newBest=true")
	}
	// Restarted board win should NOT overwrite best time
	if st2.RecordResult(DiffBeginner, true, 500, true) {
		t.Fatal("restarted board win should not count as newBest")
	}
	st2.RecordResult(DiffBeginner, false, 4000, false)

	stats := st2.GetStats().Beginner
	if stats.GamesPlayed != 5 || stats.GamesWon != 4 || stats.BestStreak != 4 || stats.CurrentStreak != 0 {
		t.Fatalf("unexpected beginner stats: %+v", stats)
	}
	if stats.BestTimeMs != 11400 {
		t.Fatalf("expected BestTimeMs=11400, got %d", stats.BestTimeMs)
	}
	if len(stats.TopTimes) != 3 || stats.TopTimes[0].TimeMs != 11400 {
		t.Fatalf("unexpected TopTimes sorting: %+v", stats.TopTimes)
	}

	// Reset single difficulty
	st2.ResetStats(DiffBeginner)
	if st2.GetStats().Beginner.GamesPlayed != 0 {
		t.Fatal("expected beginner stats reset to 0")
	}
}
