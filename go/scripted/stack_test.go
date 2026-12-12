package main

import (
	"testing"
	"time"
)

func TestStackNormalizationAndEffectiveItems(t *testing.T) {
	single := NormalizeWidget(WidgetConfig{
		Name:       "Clock",
		ScriptName: "hello-scripted.js",
		SizeFormat: "medium",
	})
	if single.IsStack() {
		t.Fatal("plain widget should not report IsStack()")
	}
	items := single.EffectiveItems()
	if len(items) != 1 || items[0].ScriptName != "hello-scripted.js" || !items[0].Enabled {
		t.Fatalf("unexpected EffectiveItems for plain widget: %+v", items)
	}

	stackW := NormalizeWidget(WidgetConfig{
		Name:       "Multi",
		SizeFormat: "medium",
		Stack: &StackConfig{
			Direction:               "invalid",
			RotationMode:            "unknown",
			RotateSeconds:           2,
			PauseAfterManualSeconds: -5,
			ActiveIndex:             99,
			Items: []StackItem{
				{Label: "A", ScriptName: "a.js", Enabled: true},
				{Label: "B", ScriptName: "b.js", Enabled: true},
			},
		},
	})
	if !stackW.IsStack() {
		t.Fatal("expected IsStack() true")
	}
	if stackW.Stack.Direction != "vertical" {
		t.Fatalf("expected default vertical direction, got %q", stackW.Stack.Direction)
	}
	if stackW.Stack.RotationMode != "manual" {
		t.Fatalf("expected default manual rotation, got %q", stackW.Stack.RotationMode)
	}
	if stackW.Stack.RotateSeconds != 5 {
		t.Fatalf("expected min clamped rotateSeconds=5, got %d", stackW.Stack.RotateSeconds)
	}
	if stackW.Stack.PauseAfterManualSeconds != 60 {
		t.Fatalf("expected default cooldown=60 for negative input, got %d", stackW.Stack.PauseAfterManualSeconds)
	}
	if stackW.Stack.ActiveIndex != 1 {
		t.Fatalf("expected ActiveIndex clamped to 1, got %d", stackW.Stack.ActiveIndex)
	}
	if stackW.ScriptName != "a.js" {
		t.Fatalf("expected top-level ScriptName synced to a.js, got %q", stackW.ScriptName)
	}
}

func TestIsWithinScheduleWindow(t *testing.T) {
	morning := time.Date(2026, 12, 12, 8, 30, 0, 0, time.Local)
	night := time.Date(2026, 12, 12, 23, 30, 0, 0, time.Local)
	early := time.Date(2026, 12, 12, 4, 0, 0, 0, time.Local)

	if !isWithinScheduleWindow("", "", morning) {
		t.Fatal("empty window should always match")
	}
	if !isWithinScheduleWindow("07:00", "11:00", morning) {
		t.Fatal("08:30 should be inside 07:00-11:00")
	}
	if isWithinScheduleWindow("07:00", "11:00", night) {
		t.Fatal("23:30 should not be inside 07:00-11:00")
	}
	// Overnight wrap window
	if !isWithinScheduleWindow("22:00", "06:00", night) {
		t.Fatal("23:30 should be inside overnight 22:00-06:00")
	}
	if !isWithinScheduleWindow("22:00", "06:00", early) {
		t.Fatal("04:00 should be inside overnight 22:00-06:00")
	}
	if isWithinScheduleWindow("22:00", "06:00", morning) {
		t.Fatal("08:30 should not be inside overnight 22:00-06:00")
	}
}

func TestSelectSmartCardIndex(t *testing.T) {
	items := []StackItem{
		{ID: "a", ScheduleStart: "06:00", ScheduleEnd: "10:00", Enabled: true},
		{ID: "b", ScheduleStart: "10:00", ScheduleEnd: "18:00", Enabled: true},
		{ID: "c", Enabled: true},
	}
	noon := time.Date(2026, 12, 12, 12, 0, 0, 0, time.Local)

	// Without relevance: skips "a" (morning only), advances to "b" or "c"
	got := selectSmartCardIndex(items, nil, 0, noon)
	if got != 1 {
		t.Fatalf("expected card 1 (noon window), got %d", got)
	}
	got2 := selectSmartCardIndex(items, nil, 1, noon)
	if got2 != 2 {
		t.Fatalf("expected card 2 (always-on), got %d", got2)
	}

	// With positive relevance: surfaces highest score regardless of window
	rel := map[string]float64{"a": 92, "b": 15}
	gotRel := selectSmartCardIndex(items, rel, 1, noon)
	if gotRel != 0 {
		t.Fatalf("expected high-relevance card 0 to surface, got %d", gotRel)
	}
}

func TestParseWidgetActionURL(t *testing.T) {
	p1, ok := parseWidgetActionURL("scriptable:///run/MyWidget?action=tab&v=7d")
	if !ok || p1.Scheme != "scriptable" || p1.ActionPath != "run" || p1.TargetScript != "MyWidget" || p1.Query.Get("v") != "7d" {
		t.Fatalf("unexpected scriptable:///run/Name parse: ok=%v parsed=%+v", ok, p1)
	}

	p2, ok := parseWidgetActionURL("scriptable:///run?scriptName=WeatherWidget&x=1")
	if !ok || p2.Scheme != "scriptable" || p2.ActionPath != "run" || p2.TargetScript != "WeatherWidget" || p2.Query.Get("x") != "1" {
		t.Fatalf("unexpected scriptable:///run?scriptName parse: ok=%v parsed=%+v", ok, p2)
	}

	p3, ok := parseWidgetActionURL("scriptable:///open/My%20Script")
	if !ok || p3.Scheme != "scriptable" || p3.ActionPath != "open" || p3.TargetScript != "My Script" {
		t.Fatalf("unexpected scriptable:///open parse: ok=%v parsed=%+v", ok, p3)
	}

	p4, ok := parseWidgetActionURL("scripted://stack/next")
	if !ok || p4.Scheme != "scripted" || p4.ActionPath != "stack/next" {
		t.Fatalf("unexpected scripted://stack/next parse: ok=%v parsed=%+v", ok, p4)
	}

	p5, ok := parseWidgetActionURL("scripted://run?action=foo")
	if !ok || p5.Scheme != "scripted" || p5.ActionPath != "run" || p5.Query.Get("action") != "foo" {
		t.Fatalf("unexpected scripted://run parse: ok=%v parsed=%+v", ok, p5)
	}

	if _, ok := parseWidgetActionURL("https://kreft.us"); ok {
		t.Fatal("https URL should not parse as widget action URL")
	}
}
