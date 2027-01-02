package main

import (
	"archive/zip"
	"bytes"
	"testing"
)

func TestBackupExportImportAndProfiles(t *testing.T) {
	dir1 := t.TempDir()
	st1, err := NewStore(dir1)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := st1.SaveScript("custom-card.js", "// test\nconst w = new ListWidget(); Script.setWidget(w);"); err != nil {
		t.Fatal(err)
	}
	w, err := st1.UpsertWidget(WidgetConfig{
		Name:       "My Stack",
		SizeFormat: "medium",
		Stack: &StackConfig{
			Direction:    "horizontal",
			RotationMode: "smart",
			Items: []StackItem{
				{ID: "i1", Label: "Main", ScriptName: "hello-scripted.js", Enabled: true},
				{ID: "i2", Label: "Custom", ScriptName: "custom-card.js", Enabled: true},
			},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if w.ID == "" || !w.IsStack() {
		t.Fatalf("expected stack widget saved, got %+v", w)
	}

	prof, err := st1.SaveProfile("Work", st1.Widgets())
	if err != nil {
		t.Fatal(err)
	}
	if len(st1.Profiles()) != 1 || prof.Name != "Work" {
		t.Fatalf("unexpected profiles: %+v", st1.Profiles())
	}

	// Write a keychain entry and verify excluded when includeKeychain=false
	ks1 := NewKeychainStore(st1.KeychainPath())
	ks1.Set("api_token", "secret123")

	zipSafe, err := ExportBackupBytes(st1, false)
	if err != nil {
		t.Fatal(err)
	}
	dir2 := t.TempDir()
	st2, err := NewStore(dir2)
	if err != nil {
		t.Fatal(err)
	}
	sum1, err := ImportBackupZip(st2, zipSafe)
	if err != nil {
		t.Fatal(err)
	}
	if sum1.RestoredKeychain || sum1.Widgets != 1 || sum1.Profiles != 1 || sum1.Scripts < 2 {
		t.Fatalf("unexpected import summary (no keychain): %+v", sum1)
	}
	restoredW, ok := st2.GetWidget(w.ID)
	if !ok || !restoredW.IsStack() || restoredW.Stack.Direction != "horizontal" {
		t.Fatalf("restored stack mismatch: ok=%v w=%+v", ok, restoredW)
	}

	// Verify includeKeychain=true restores keychain.json
	zipWithKC, err := ExportBackupBytes(st1, true)
	if err != nil {
		t.Fatal(err)
	}
	dir3 := t.TempDir()
	st3, err := NewStore(dir3)
	if err != nil {
		t.Fatal(err)
	}
	sum2, err := ImportBackupZip(st3, zipWithKC)
	if err != nil || !sum2.RestoredKeychain {
		t.Fatalf("expected keychain restored, summary=%+v err=%v", sum2, err)
	}
}

func TestImportBackupRejectsTraversal(t *testing.T) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, err := zw.Create("../evil.txt")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = w.Write([]byte("pwned"))
	_ = zw.Close()

	st, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ImportBackupZip(st, buf.Bytes()); err == nil {
		t.Fatal("expected zip-slip traversal entry to be rejected")
	}
}

func TestInspectBackupDetectsCommandActions(t *testing.T) {
	st, err := NewStore(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	_, err = st.UpsertWidget(WidgetConfig{
		Name:       "SSH Launcher",
		ScriptName: "hello-scripted.js",
		SizeFormat: "small",
		ClickAction: ClickAction{
			Type:    "command",
			Command: "wt.exe",
			Args:    "ssh user@host",
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	zipBytes, err := ExportBackupBytes(st, false)
	if err != nil {
		t.Fatal(err)
	}
	inspect, err := InspectBackupZip(zipBytes)
	if err != nil {
		t.Fatalf("InspectBackupZip failed: %v", err)
	}
	if inspect.Widgets != 1 || len(inspect.CommandActions) != 1 {
		t.Fatalf("expected 1 command action warning, got %+v", inspect)
	}
	if inspect.CommandActions[0].Command != "wt.exe" {
		t.Fatalf("unexpected command action: %+v", inspect.CommandActions[0])
	}
}
