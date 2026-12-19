package main

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestNextMacroNameLowestFreeAndRollover(t *testing.T) {
	now := time.Date(2026, 10, 29, 10, 0, 0, 0, time.Local)
	if got := NextMacroName(nil, now); got != "Macro 102926 01" {
		t.Fatalf("empty got %q", got)
	}
	existing := []Macro{
		{Name: "Macro 102926 01"},
		{Name: "Macro 102926 03"},
		{Name: "Macro 102826 02"}, // different day
	}
	if got := NextMacroName(existing, now); got != "Macro 102926 02" {
		t.Fatalf("lowest free got %q, want Macro 102926 02", got)
	}

	// Test rollover past 99 -> 100
	var many []Macro
	for i := 1; i <= 99; i++ {
		many = append(many, Macro{Name: NextMacroName(many, now)})
	}
	if got := NextMacroName(many, now); got != "Macro 102926 100" {
		t.Fatalf("after 99 got %q, want Macro 102926 100", got)
	}
}

func TestBuildStepsFourClicksAndDrag(t *testing.T) {
	raw := []RawEvent{
		{Tick: 100, Kind: LeftDown, X: 200, Y: 300},
		{Tick: 150, Kind: LeftUp, X: 201, Y: 300},
		{Tick: 700, Kind: LeftDown, X: 201, Y: 301},
		{Tick: 740, Kind: LeftUp, X: 201, Y: 301},
		{Tick: 1300, Kind: LeftDown, X: 202, Y: 301},
		{Tick: 1340, Kind: LeftUp, X: 202, Y: 301},
		{Tick: 1900, Kind: LeftDown, X: 202, Y: 301},
		{Tick: 1940, Kind: LeftUp, X: 202, Y: 301},
		// Drag from (400,400) to (550,480)
		{Tick: 2500, Kind: RightDown, X: 400, Y: 400},
		{Tick: 2800, Kind: RightUp, X: 550, Y: 480},
	}
	steps := BuildSteps(raw, DefaultBuildOptions(true))
	if len(steps) != 5 {
		t.Fatalf("len=%d, want 5: %+v", len(steps), steps)
	}
	for i := 0; i < 4; i++ {
		if steps[i].Type != StepClick || steps[i].Button != ButtonLeft {
			t.Fatalf("step %d: %+v", i, steps[i])
		}
	}
	// First step retains its recorded DelayMs (100ms) for reordering, but EffectiveDelayMs(0) is 0
	if steps[0].DelayMs != 100 || steps[0].EffectiveDelayMs(0) != 0 || steps[0].EffectiveDelayMs(1) != 100 {
		t.Fatalf("first step delay handling: DelayMs=%d eff0=%d eff1=%d",
			steps[0].DelayMs, steps[0].EffectiveDelayMs(0), steps[0].EffectiveDelayMs(1))
	}
	// Once user overrides DelayEdited = true, EffectiveDelayMs(0) honors the delay
	steps[0].DelayEdited = true
	if steps[0].EffectiveDelayMs(0) != 100 {
		t.Fatalf("expected user-edited first step delay to be honored, got %d", steps[0].EffectiveDelayMs(0))
	}
	if steps[4].Type != StepDrag || steps[4].Button != ButtonRight || steps[4].X != 400 || steps[4].X2 != 550 || steps[4].HoldMs != 300 {
		t.Fatalf("step 4: %+v", steps[4])
	}
}

func TestBuildStepsKeyChordsAndTextMerge(t *testing.T) {
	raw := []RawEvent{
		// Ctrl+S chord
		{Tick: 50, Kind: KeyDown, VK: vkLControl},
		{Tick: 80, Kind: KeyDown, VK: 'S'},
		{Tick: 120, Kind: KeyUp, VK: 'S'},
		{Tick: 140, Kind: KeyUp, VK: vkLControl},
		// Typing "Hi" with Shift on H
		{Tick: 300, Kind: KeyDown, VK: vkLShift},
		{Tick: 320, Kind: KeyDown, VK: 'H'},
		{Tick: 350, Kind: KeyUp, VK: 'H'},
		{Tick: 360, Kind: KeyUp, VK: vkLShift},
		{Tick: 420, Kind: KeyDown, VK: 'I'},
		{Tick: 460, Kind: KeyUp, VK: 'I'},
		// Enter key
		{Tick: 700, Kind: KeyDown, VK: vkReturn},
		{Tick: 740, Kind: KeyUp, VK: vkReturn},
	}

	steps := BuildSteps(raw, DefaultBuildOptions(true))
	if len(steps) != 3 {
		t.Fatalf("expected 3 steps (chord, text, enter), got %d: %+v", len(steps), steps)
	}
	if steps[0].Type != StepKey || steps[0].Mods != ModCtrl || steps[0].Key != 'S' || steps[0].KeyName != "Ctrl+S" {
		t.Fatalf("chord step: %+v", steps[0])
	}
	if steps[1].Type != StepText || steps[1].Text != "Hi" {
		t.Fatalf("text step: %+v", steps[1])
	}
	if steps[2].Type != StepKey || steps[2].Key != vkReturn || steps[2].KeyName != "Enter" {
		t.Fatalf("enter step: %+v", steps[2])
	}
}

func TestComputeNextRunAndPreview(t *testing.T) {
	base := time.Date(2026, 10, 29, 9, 0, 0, 0, time.Local)
	s := Schedule{
		ID:         "s1",
		MacroID:    "m1",
		Enabled:    true,
		Start:      base.Add(10 * time.Minute),
		Repeat:     RepeatEveryInterval,
		IntervalMs: int64(15 * time.Minute / time.Millisecond),
		End:        EndAfterRuns,
		EndRuns:    3,
	}

	runs := PreviewNextRuns(s, base, 5)
	if len(runs) != 3 {
		t.Fatalf("expected 3 runs capped by EndAfterRuns, got %d: %v", len(runs), runs)
	}
	if !runs[0].Equal(base.Add(10*time.Minute)) || !runs[1].Equal(base.Add(25*time.Minute)) || !runs[2].Equal(base.Add(40*time.Minute)) {
		t.Fatalf("unexpected run sequence: %v", runs)
	}

	// Active window constraint: 10:00 to 17:00
	s.WindowStart = &TimeOfDay{Hour: 10, Minute: 0}
	s.WindowEnd = &TimeOfDay{Hour: 17, Minute: 0}
	next := ComputeNextRun(s, base)
	if next == nil || next.Hour() != 10 || next.Minute() != 0 {
		t.Fatalf("window start adjustment failed: got %v", next)
	}
}

func TestNextScheduleNameCollisionAvoidance(t *testing.T) {
	var scheds []Schedule
	n1 := NextScheduleName(scheds, "Macro 103026 04", "")
	if n1 != "Macro 103026 04" {
		t.Fatalf("first schedule got %q", n1)
	}
	scheds = append(scheds, Schedule{ID: "s1", Name: n1})

	n2 := NextScheduleName(scheds, "Macro 103026 04", "")
	if n2 != "Macro 103026 04 - 02" {
		t.Fatalf("second schedule got %q, want Macro 103026 04 - 02", n2)
	}
	scheds = append(scheds, Schedule{ID: "s2", Name: n2})

	n3 := NextScheduleName(scheds, "Macro 103026 04", "")
	if n3 != "Macro 103026 04 - 03" {
		t.Fatalf("third schedule got %q, want Macro 103026 04 - 03", n3)
	}

	// Updating s1 with its own name should not increment
	if same := NextScheduleName(scheds, "Macro 103026 04", "s1"); same != "Macro 103026 04" {
		t.Fatalf("updating existing schedule should keep name, got %q", same)
	}
}

func TestBuildStepsDoubleClickCoalescing(t *testing.T) {
	raw := []RawEvent{
		// Two rapid left clicks within DoubleClickMs & DragThresholdPx -> coalesced to StepDoubleClick
		{Tick: 100, Kind: LeftDown, X: 300, Y: 400},
		{Tick: 140, Kind: LeftUp, X: 300, Y: 400},
		{Tick: 260, Kind: LeftDown, X: 302, Y: 401},
		{Tick: 300, Kind: LeftUp, X: 302, Y: 401},
		// Third rapid click should NOT merge into the double-click
		{Tick: 420, Kind: LeftDown, X: 302, Y: 401},
		{Tick: 460, Kind: LeftUp, X: 302, Y: 401},
		// Click far away within DoubleClickMs should NOT merge
		{Tick: 560, Kind: LeftDown, X: 400, Y: 401},
		{Tick: 600, Kind: LeftUp, X: 400, Y: 401},
	}
	steps := BuildSteps(raw, DefaultBuildOptions(true))
	if len(steps) != 3 {
		t.Fatalf("expected 3 steps, got %d: %+v", len(steps), steps)
	}
	if steps[0].Type != StepDoubleClick || steps[0].Button != ButtonLeft {
		t.Fatalf("step 0 want double_click, got %+v", steps[0])
	}
	if steps[1].Type != StepClick || steps[2].Type != StepClick {
		t.Fatalf("steps 1 & 2 want clicks, got %+v / %+v", steps[1], steps[2])
	}
}

func TestBuildStepsRawRuneTextMerge(t *testing.T) {
	raw := []RawEvent{
		{Tick: 10, Kind: KeyDown, VK: 'E', Rune: 'é'},
		{Tick: 40, Kind: KeyUp, VK: 'E'},
		{Tick: 80, Kind: KeyDown, VK: 'A', Rune: 'A'}, // e.g. CapsLock on
		{Tick: 110, Kind: KeyUp, VK: 'A'},
	}
	steps := BuildSteps(raw, DefaultBuildOptions(true))
	if len(steps) != 1 || steps[0].Type != StepText || steps[0].Text != "éA" {
		t.Fatalf("expected text %q, got %+v", "éA", steps)
	}
}

func TestTrimTrailingHotkeyPrecision(t *testing.T) {
	hk := HotkeyBinding{Mods: 0x0001 | 0x0004, VK: vkOEMMinusVK, Text: "Alt+Shift+_"} // Alt+Shift+_
	raw := []RawEvent{
		{Tick: 100, Kind: KeyDown, VK: '0'},
		{Tick: 140, Kind: KeyUp, VK: '0'},
		{Tick: 200, Kind: KeyDown, VK: '9'},
		{Tick: 240, Kind: KeyUp, VK: '9'},
		{Tick: 300, Kind: KeyDown, VK: vkOEMMinusVK},
		{Tick: 340, Kind: KeyUp, VK: vkOEMMinusVK},
		// Trailing stop hotkey chord > 600ms later
		{Tick: 1200, Kind: KeyDown, VK: vkLMenu},
		{Tick: 1210, Kind: KeyDown, VK: vkLShift},
		{Tick: 1230, Kind: KeyDown, VK: vkOEMMinusVK},
		{Tick: 1270, Kind: KeyUp, VK: vkOEMMinusVK},
		{Tick: 1290, Kind: KeyUp, VK: vkLShift},
		{Tick: 1300, Kind: KeyUp, VK: vkLMenu},
	}
	trimmed := TrimTrailingHotkey(raw, hk)
	if len(trimmed) != 6 {
		t.Fatalf("expected 6 remaining events, got %d: %+v", len(trimmed), trimmed)
	}
	// If stopped with a different custom hotkey (Ctrl+F10), unrelated trailing '0' must remain.
	raw2 := []RawEvent{
		{Tick: 100, Kind: KeyDown, VK: '0'},
		{Tick: 140, Kind: KeyUp, VK: '0'},
	}
	if got := TrimTrailingHotkey(raw2, HotkeyBinding{Mods: 0x0002, VK: 0x79}); len(got) != 2 {
		t.Fatalf("unrelated key was stripped: %+v", got)
	}
}

func TestNameToVKChordFallback(t *testing.T) {
	if vk, ok := NameToVK("Ctrl+Shift+S"); !ok || vk != 'S' {
		t.Fatalf("Ctrl+Shift+S got vk=%d ok=%v, want 'S'", vk, ok)
	}
	if vk, ok := NameToVK("Escape"); !ok || vk != vkEscape {
		t.Fatalf("Escape got vk=%d ok=%v, want %d", vk, ok, vkEscape)
	}
	if vk, ok := NameToVK("ArrowUp"); !ok || vk != vkUp {
		t.Fatalf("ArrowUp got vk=%d ok=%v, want %d", vk, ok, vkUp)
	}
}

func TestMacroDurationIncludesWaitHold(t *testing.T) {
	m := Macro{
		Speed: 1.0,
		Steps: []Step{
			{Type: StepWait, DelayMs: 500, HoldMs: 250},
		},
	}
	if got := m.DurationMs(); got != 750 {
		t.Fatalf("DurationMs = %d, want 750", got)
	}
}

func TestStoreRoundTripAndCorruptBackup(t *testing.T) {
	dir := t.TempDir()
	st, err := NewStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	m, err := st.UpsertMacro(Macro{
		Steps: []Step{{Type: StepClick, Button: ButtonLeft, X: 10, Y: 20, Glide: true}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if m.Name == "" || m.ID == "" || m.Steps[0].ID == "" {
		t.Fatalf("expected defaults populated: %+v", m)
	}

	// Reload from disk
	st2, err := NewStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	macros, _, _, _ := st2.Snapshot()
	if len(macros) != 1 || macros[0].Name != m.Name {
		t.Fatalf("reloaded macros mismatch: %+v", macros)
	}

	// Write corrupt JSON and verify .bak is created on load
	corruptPath := filepath.Join(dir, "macros.json")
	if err := os.WriteFile(corruptPath, []byte("{not-valid-json"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, err = NewStore(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(corruptPath + ".bak"); err != nil {
		t.Fatalf("expected .bak file for corrupt JSON: %v", err)
	}
}
