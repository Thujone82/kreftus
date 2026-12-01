package main

import (
	"testing"
	"time"
)

func TestComputeNextRefresh(t *testing.T) {
	now := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)

	// Manual mode returns nil
	wManual := WidgetConfig{Visible: true, RefreshMode: "manual", RefreshSeconds: 60}
	if got := ComputeNextRefresh(wManual, now, nil, 600); got != nil {
		t.Fatalf("expected nil for manual mode, got %v", got)
	}

	// Hidden widget returns nil
	wHidden := WidgetConfig{Visible: false, RefreshMode: "interval", RefreshSeconds: 60}
	if got := ComputeNextRefresh(wHidden, now, nil, 600); got != nil {
		t.Fatalf("expected nil for hidden widget, got %v", got)
	}

	// Auto mode honors script refreshAfterDate (clamped >= 15s)
	wAuto := WidgetConfig{Visible: true, RefreshMode: "auto", RefreshSeconds: 600}
	soon := now.Add(5 * time.Second)
	gotSoon := ComputeNextRefresh(wAuto, now, &soon, 600)
	if gotSoon == nil || gotSoon.Sub(now) != minAutoRefreshDelay {
		t.Fatalf("expected clamp to %v, got %v", minAutoRefreshDelay, gotSoon)
	}

	tenMin := now.Add(10 * time.Minute)
	gotTen := ComputeNextRefresh(wAuto, now, &tenMin, 600)
	if gotTen == nil || !gotTen.Equal(tenMin) {
		t.Fatalf("expected %v, got %v", tenMin, gotTen)
	}

	// Interval mode ignores refreshAfterDate and uses configured interval
	wInt := WidgetConfig{Visible: true, RefreshMode: "interval", RefreshSeconds: 45}
	gotInt := ComputeNextRefresh(wInt, now, &tenMin, 600)
	if gotInt == nil || gotInt.Sub(now) != 45*time.Second {
		t.Fatalf("expected 45s interval, got %v", gotInt)
	}
}
