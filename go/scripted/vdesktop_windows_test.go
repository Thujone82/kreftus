//go:build windows

package main

import (
	"testing"
)

func TestVirtualDesktopDetectionAndFiltering(t *testing.T) {
	cur := getCurrentVirtualDesktopID()
	desktops := listVirtualDesktops()
	t.Logf("CurrentVirtualDesktop=%q TotalDesktops=%d", cur, len(desktops))

	st, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	ctrl := NewAppController(st)
	h := &winHost{
		ctrl:         ctrl,
		curDesktopID: "{11111111-1111-1111-1111-111111111111}",
	}

	wDesk1 := WidgetConfig{Visible: true, DesktopID: "{11111111-1111-1111-1111-111111111111}", AllDesktops: false}
	wDesk2 := WidgetConfig{Visible: true, DesktopID: "{22222222-2222-2222-2222-222222222222}", AllDesktops: false}
	wPinned := WidgetConfig{Visible: true, DesktopID: "{22222222-2222-2222-2222-222222222222}", AllDesktops: true}

	if !h.shouldShowWidgetOnCurrentDesktop(wDesk1) {
		t.Fatal("expected Desktop 1 widget to show on Desktop 1")
	}
	if h.shouldShowWidgetOnCurrentDesktop(wDesk2) {
		t.Fatal("expected Desktop 2 widget to be hidden on Desktop 1")
	}
	if !h.shouldShowWidgetOnCurrentDesktop(wPinned) {
		t.Fatal("expected AllDesktops widget to show on Desktop 1")
	}

	// Switch to Desktop 2
	h.curDesktopID = "{22222222-2222-2222-2222-222222222222}"
	if h.shouldShowWidgetOnCurrentDesktop(wDesk1) {
		t.Fatal("expected Desktop 1 widget to be hidden on Desktop 2")
	}
	if !h.shouldShowWidgetOnCurrentDesktop(wDesk2) {
		t.Fatal("expected Desktop 2 widget to show on Desktop 2")
	}
	if !h.shouldShowWidgetOnCurrentDesktop(wPinned) {
		t.Fatal("expected AllDesktops widget to show on Desktop 2")
	}
}
