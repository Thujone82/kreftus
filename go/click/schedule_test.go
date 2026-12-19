package main

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"
)

func TestScheduleTimezoneLocalDisplayAndEvaluation(t *testing.T) {
	// Construct a schedule via JSON as if received from the frontend with UTC ISO format
	// 2026-11-04T10:00:00Z corresponds to 02:00:00 in PST (-0800).
	const rawJSON = `{
		"id": "sched_tz_1",
		"macroId": "m1",
		"name": "Macro 110326 01",
		"enabled": true,
		"start": "2026-11-04T10:00:00Z",
		"repeat": "none",
		"playsPerRun": 1,
		"missed": "skip",
		"overlap": "skip",
		"end": "never"
	}`

	var sc Schedule
	if err := json.Unmarshal([]byte(rawJSON), &sc); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}

	// sc.Start was unmarshaled with UTC location
	if sc.Start.Location() != time.UTC {
		t.Fatalf("expected UTC unmarshal, got %v", sc.Start.Location())
	}

	// Verify DescribeSchedule formats in time.Local
	expectedLocalStart := sc.Start.Local()
	expectedDesc := "Once at " + expectedLocalStart.Format("Jan 2, 3:04 PM")
	desc := DescribeSchedule(sc)
	if desc != expectedDesc {
		t.Fatalf("DescribeSchedule got %q, want %q", desc, expectedDesc)
	}

	// Verify ComputeNextRun returns a timestamp in time.Local
	now := expectedLocalStart.Add(-1 * time.Hour)
	next := ComputeNextRun(sc, now)
	if next == nil {
		t.Fatalf("ComputeNextRun returned nil")
	}
	if next.Location() != time.Local {
		t.Fatalf("ComputeNextRun expected time.Local location, got %v", next.Location())
	}
	if next.Hour() != expectedLocalStart.Hour() || next.Minute() != expectedLocalStart.Minute() {
		t.Fatalf("ComputeNextRun time mismatch: got %v, want %v", next, expectedLocalStart)
	}

	// Verify PreviewNextRuns returns local timestamps
	preview := PreviewNextRuns(sc, now, 5)
	if len(preview) != 1 {
		t.Fatalf("expected 1 run, got %d", len(preview))
	}
	if preview[0].Location() != time.Local {
		t.Fatalf("preview location: got %v, want time.Local", preview[0].Location())
	}
	if preview[0].Hour() != expectedLocalStart.Hour() {
		t.Fatalf("preview hour: got %d, want %d", preview[0].Hour(), expectedLocalStart.Hour())
	}
}

func TestScheduleDailyLocalEvaluation(t *testing.T) {
	// Schedule set to run daily at 02:00:00 local time
	localTime := time.Date(2026, 11, 4, 2, 0, 0, 0, time.Local)
	// Even if passed as UTC
	utcTime := localTime.UTC()

	sc := Schedule{
		ID:          "daily_sc",
		MacroID:     "m1",
		Enabled:     true,
		Start:       utcTime,
		Repeat:      RepeatDaily,
		PlaysPerRun: 1,
	}

	desc := DescribeSchedule(sc)
	if !strings.Contains(desc, "Daily at "+localTime.Format("3:04 PM")) {
		t.Fatalf("daily describe got %q, expected local time %s", desc, localTime.Format("3:04 PM"))
	}

	// Preview next 3 days
	prev := PreviewNextRuns(sc, localTime.Add(-1*time.Hour), 3)
	if len(prev) != 3 {
		t.Fatalf("expected 3 runs, got %d", len(prev))
	}
	for i, p := range prev {
		if p.Hour() != 2 || p.Minute() != 0 {
			t.Fatalf("run %d got %02d:%02d, want 02:00", i, p.Hour(), p.Minute())
		}
		if p.Location() != time.Local {
			t.Fatalf("run %d location: %v", i, p.Location())
		}
	}
}

func TestStoreNormalizesScheduleToLocal(t *testing.T) {
	dir := t.TempDir()
	store, err := NewStore(dir)
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}

	utcTime := time.Date(2026, 11, 4, 10, 0, 0, 0, time.UTC)
	sc, err := store.UpsertSchedule(Schedule{
		MacroID: "m1",
		Name:    "Test TZ",
		Enabled: true,
		Start:   utcTime,
		Repeat:  RepeatNone,
	}, utcTime.Add(-time.Hour))
	if err != nil {
		t.Fatalf("UpsertSchedule: %v", err)
	}

	if sc.Start.Location() != time.Local {
		t.Fatalf("sc.Start not localized: %v", sc.Start.Location())
	}
	if sc.NextRun != nil && sc.NextRun.Location() != time.Local {
		t.Fatalf("sc.NextRun not localized: %v", sc.NextRun.Location())
	}

	// Reload store from disk
	store2, err := NewStore(dir)
	if err != nil {
		t.Fatalf("NewStore reload: %v", err)
	}
	_, scheds, _, _ := store2.Snapshot()
	if len(scheds) != 1 {
		t.Fatalf("expected 1 schedule on disk, got %d", len(scheds))
	}
	if scheds[0].Start.Location() != time.Local {
		t.Fatalf("reloaded schedule start not localized: %v", scheds[0].Start.Location())
	}
}

func TestScheduleOvernightWindow(t *testing.T) {
	// Overnight window: 22:00 to 06:00
	ws := &TimeOfDay{Hour: 22, Minute: 0}
	we := &TimeOfDay{Hour: 6, Minute: 0}

	baseDay := time.Date(2026, 11, 4, 10, 0, 0, 0, time.Local) // inside excluded gap
	sc := Schedule{
		ID:          "overnight",
		MacroID:     "m1",
		Enabled:     true,
		Start:       baseDay,
		Repeat:      RepeatEveryInterval,
		IntervalMs:  int64(30 * time.Minute / time.Millisecond),
		WindowStart: ws,
		WindowEnd:   we,
	}
	next := ComputeNextRun(sc, baseDay.Add(-time.Minute))
	if next == nil || next.Hour() != 22 || next.Minute() != 0 {
		t.Fatalf("10:00 should advance to 22:00, got %v", next)
	}

	// 23:30 should be allowed as-is
	late := time.Date(2026, 11, 4, 23, 30, 0, 0, time.Local)
	sc.Start = late
	if got := ComputeNextRun(sc, late.Add(-time.Minute)); got == nil || got.Hour() != 23 || got.Minute() != 30 {
		t.Fatalf("23:30 should be allowed, got %v", got)
	}

	// 02:00 should be allowed as-is
	early := time.Date(2026, 11, 5, 2, 0, 0, 0, time.Local)
	sc.Start = early
	if got := ComputeNextRun(sc, early.Add(-time.Minute)); got == nil || got.Hour() != 2 || got.Minute() != 0 {
		t.Fatalf("02:00 should be allowed, got %v", got)
	}
}

func TestStoreUpsertSchedulePreservesProgress(t *testing.T) {
	dir := t.TempDir()
	st, err := NewStore(dir)
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	now := time.Now().Local()
	last := now.Add(-15 * time.Minute)
	sc, err := st.UpsertSchedule(Schedule{
		MacroID:    "m1",
		Name:       "Run Limit",
		Enabled:    true,
		Start:      now.Add(-time.Hour),
		Repeat:     RepeatEveryInterval,
		IntervalMs: 900000,
		End:        EndAfterRuns,
		EndRuns:    5,
		RunCount:   3,
		LastRun:    &last,
		LastResult: "done",
	}, now)
	if err != nil {
		t.Fatalf("UpsertSchedule create: %v", err)
	}

	// Simulate editing from UI form (which omits RunCount, LastRun, LastResult)
	edited, err := st.UpsertSchedule(Schedule{
		ID:         sc.ID,
		MacroID:    sc.MacroID,
		Name:       "Run Limit Renamed",
		Enabled:    true,
		Start:      sc.Start,
		Repeat:     sc.Repeat,
		IntervalMs: sc.IntervalMs,
		End:        sc.End,
		EndRuns:    sc.EndRuns,
	}, now)
	if err != nil {
		t.Fatalf("UpsertSchedule edit: %v", err)
	}
	if edited.RunCount != 3 || edited.LastRun == nil || !edited.LastRun.Equal(last) || edited.LastResult != "done" {
		t.Fatalf("expected runtime progress preserved, got RunCount=%d LastRun=%v LastResult=%q",
			edited.RunCount, edited.LastRun, edited.LastResult)
	}

	// Changing Start on a completed RepeatNone schedule resets RunCount & LastRun
	oneShotStart := now.Add(-time.Hour)
	osSc, err := st.UpsertSchedule(Schedule{
		MacroID:  "m1",
		Name:     "OneShot",
		Enabled:  false,
		Start:    oneShotStart,
		Repeat:   RepeatNone,
		RunCount: 1,
		LastRun:  &last,
	}, now)
	if err != nil {
		t.Fatalf("UpsertSchedule one-shot: %v", err)
	}
	newStart := now.Add(time.Hour)
	resched, err := st.UpsertSchedule(Schedule{
		ID:      osSc.ID,
		MacroID: "m1",
		Name:    "OneShot",
		Enabled: true,
		Start:   newStart,
		Repeat:  RepeatNone,
	}, now)
	if err != nil {
		t.Fatalf("UpsertSchedule reschedule: %v", err)
	}
	if resched.RunCount != 0 || resched.LastRun != nil || resched.NextRun == nil {
		t.Fatalf("expected rescheduled one-shot reset, got RunCount=%d LastRun=%v NextRun=%v",
			resched.RunCount, resched.LastRun, resched.NextRun)
	}
}

func TestRepeatNoneMissedASAPNoDoubleFire(t *testing.T) {
	now := time.Now().Local()
	sc := Schedule{
		ID:      "missed_once",
		MacroID: "m1",
		Enabled: true,
		Start:   now.Add(-10 * time.Minute),
		Repeat:  RepeatNone,
		Missed:  MissedRunOnceASAP,
	}
	// Tentative advancement as done in onSchedulerCheckDue
	sim := sc
	tRun := now
	sim.LastRun = &tRun
	sim.RunCount++
	if next := ComputeNextRun(sim, now.Add(time.Second)); next != nil {
		t.Fatalf("expected nil next run after tentative advancement, got %v", next)
	}
}

func TestStoreUpdateSchedulesSkipsUnchangedWrite(t *testing.T) {
	dir := t.TempDir()
	st, err := NewStore(dir)
	if err != nil {
		t.Fatalf("NewStore: %v", err)
	}
	now := time.Now().Local()
	if _, err := st.UpsertSchedule(Schedule{
		MacroID: "m1",
		Name:    "Unchanged",
		Enabled: true,
		Start:   now.Add(time.Hour),
		Repeat:  RepeatNone,
	}, now); err != nil {
		t.Fatalf("UpsertSchedule: %v", err)
	}
	path := st.schedulesPath()
	// Set an older mtime so we can detect if a write occurs
	oldTime := now.Add(-10 * time.Minute).Truncate(time.Second)
	if err := os.Chtimes(path, oldTime, oldTime); err != nil {
		t.Fatalf("Chtimes: %v", err)
	}

	if err := st.UpdateSchedules(func(schedules []Schedule) ([]Schedule, bool) {
		return schedules, false
	}); err != nil {
		t.Fatalf("UpdateSchedules no-op: %v", err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("Stat: %v", err)
	}
	if !info.ModTime().Equal(oldTime) {
		t.Fatalf("schedules.json was rewritten even though changed=false (got %v, want %v)", info.ModTime(), oldTime)
	}
}
