package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestStoreWidgetAndScriptCRUD(t *testing.T) {
	dir := t.TempDir()
	st, err := NewStore(dir)
	if err != nil {
		t.Fatalf("NewStore failed: %v", err)
	}

	// Starter script should exist
	scripts, err := st.ListScripts()
	if err != nil || len(scripts) == 0 {
		t.Fatalf("expected starter script, got err=%v len=%d", err, len(scripts))
	}

	// Save custom script
	savedName, err := st.SaveScript("my-monitor", "// Demo widget\nconst w = new ListWidget();")
	if err != nil {
		t.Fatalf("SaveScript failed: %v", err)
	}
	if savedName != "my-monitor.js" {
		t.Fatalf("expected .js suffix, got %q", savedName)
	}

	// Reject traversal in script name
	if _, err := st.SaveScript("../evil.js", "bad"); err == nil {
		t.Fatal("expected path traversal rejection in SaveScript")
	}

	// Upsert widget
	w, err := st.UpsertWidget(WidgetConfig{
		Name:       "VPS Monitor",
		ScriptName: savedName,
		SizeFormat: "large",
		ClickAction: ClickAction{
			Type: "url",
			URL:  "https://vps.kreft.us",
		},
	})
	if err != nil {
		t.Fatalf("UpsertWidget failed: %v", err)
	}
	if w.ID == "" || w.Width != 360 || w.Height != 379 {
		t.Fatalf("unexpected normalized widget: %+v", w)
	}

	// Update geometry
	updated, err := st.UpdateWidgetGeometry(w.ID, 120, 240, 540, 568)
	if err != nil {
		t.Fatalf("UpdateWidgetGeometry failed: %v", err)
	}
	if updated.X != 120 || updated.Y != 240 || updated.Width != 540 || updated.Height != 568 {
		t.Fatalf("geometry mismatch: %+v", updated)
	}

	// Reload from disk and verify persistence
	st2, err := NewStore(dir)
	if err != nil {
		t.Fatalf("reload NewStore failed: %v", err)
	}
	got, ok := st2.GetWidget(w.ID)
	if !ok || got.Width != 540 || got.Name != "VPS Monitor" {
		t.Fatalf("persisted widget mismatch: ok=%v got=%+v", ok, got)
	}

	// Import external file
	extFile := filepath.Join(t.TempDir(), "imported.js")
	if err := os.WriteFile(extFile, []byte("// Imported\nScript.complete();"), 0o644); err != nil {
		t.Fatal(err)
	}
	impName, err := st2.ImportScriptFile(extFile)
	if err != nil || impName != "imported.js" {
		t.Fatalf("ImportScriptFile failed: name=%q err=%v", impName, err)
	}

	// Delete widget
	if err := st2.DeleteWidget(w.ID); err != nil {
		t.Fatalf("DeleteWidget failed: %v", err)
	}
	if _, ok := st2.GetWidget(w.ID); ok {
		t.Fatal("widget should be deleted")
	}
}

func TestWidgetCornerRadiusAndIsPad(t *testing.T) {
	xlH := NormalizeWidget(WidgetConfig{SizeFormat: "extraLarge"})
	if !xlH.EffectiveIsPad() {
		t.Fatal("XL Horizontal (extraLarge) should set Device.isPad() to true")
	}
	xlV := NormalizeWidget(WidgetConfig{SizeFormat: "extraLargePortrait"})
	if xlV.EffectiveIsPad() {
		t.Fatal("XL Vertical (extraLargePortrait) should set Device.isPad() to false")
	}
	med := NormalizeWidget(WidgetConfig{SizeFormat: "medium"})
	if med.EffectiveIsPad() {
		t.Fatal("medium should set Device.isPad() to false")
	}
	sq := NormalizeWidget(WidgetConfig{SizeFormat: "medium", CornerStyle: "square"})
	if sq.EffectiveCornerRadius() != 0 {
		t.Fatalf("square corner radius should be 0, got %d", sq.EffectiveCornerRadius())
	}
}
