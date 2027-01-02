package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
)

const maxBackupEntryBytes = 32 << 20

// BackupManifest records metadata inside a portable Scripted backup archive.
type BackupManifest struct {
	App             string    `json:"app"`
	Version         string    `json:"version"`
	CreatedAt       time.Time `json:"createdAt"`
	IncludeKeychain bool      `json:"includeKeychain"`
}

// BackupImportSummary summarizes what was restored from a Scripted backup archive.
type BackupImportSummary struct {
	Scripts          int  `json:"scripts"`
	Widgets          int  `json:"widgets"`
	Profiles         int  `json:"profiles"`
	RestoredKeychain bool `json:"restoredKeychain"`
}

// BackupCommandWarning describes a widget or stack card click action that executes a local command.
type BackupCommandWarning struct {
	WidgetName string `json:"widgetName"`
	CardLabel  string `json:"cardLabel,omitempty"`
	Command    string `json:"command"`
	Args       string `json:"args,omitempty"`
}

// BackupInspectResult summarizes the contents and potential command actions of a backup archive before restoring.
type BackupInspectResult struct {
	Scripts        int                    `json:"scripts"`
	Widgets        int                    `json:"widgets"`
	Profiles       int                    `json:"profiles"`
	HasKeychain    bool                   `json:"hasKeychain"`
	CommandActions []BackupCommandWarning `json:"commandActions,omitempty"`
}

func collectCommandWarnings(widgets []WidgetConfig, scopePrefix string, out *[]BackupCommandWarning) {
	for _, w := range widgets {
		wName := w.Name
		if scopePrefix != "" {
			wName = scopePrefix + " / " + w.Name
		}
		if w.ClickAction.Type == "command" && strings.TrimSpace(w.ClickAction.Command) != "" {
			*out = append(*out, BackupCommandWarning{
				WidgetName: wName,
				Command:    strings.TrimSpace(w.ClickAction.Command),
				Args:       strings.TrimSpace(w.ClickAction.Args),
			})
		}
		if w.Stack != nil {
			for _, it := range w.Stack.Items {
				if it.ClickAction.Type == "command" && strings.TrimSpace(it.ClickAction.Command) != "" {
					*out = append(*out, BackupCommandWarning{
						WidgetName: wName,
						CardLabel:  it.Label,
						Command:    strings.TrimSpace(it.ClickAction.Command),
						Args:       strings.TrimSpace(it.ClickAction.Args),
					})
				}
			}
		}
	}
}

// InspectBackupZip validates a backup archive without modifying disk and reports any local command click actions.
func InspectBackupZip(zipBytes []byte) (BackupInspectResult, error) {
	var res BackupInspectResult
	zr, err := zip.NewReader(bytes.NewReader(zipBytes), int64(len(zipBytes)))
	if err != nil {
		return res, fmt.Errorf("invalid backup zip: %w", err)
	}
	foundRestorable := false
	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
		}
		rawName := strings.ReplaceAll(f.Name, "\\", "/")
		destRel, skip, ok := isAllowedBackupEntry(rawName)
		if !ok {
			return res, fmt.Errorf("unsafe or unsupported archive entry: %q", f.Name)
		}
		if skip {
			continue
		}
		foundRestorable = true
		if strings.HasPrefix(destRel, "scripts/") {
			res.Scripts++
			continue
		}
		if destRel == "keychain.json" {
			res.HasKeychain = true
			continue
		}
		if destRel == "widgets.json" || destRel == "profiles.json" {
			rc, err := f.Open()
			if err != nil {
				return res, fmt.Errorf("read %q: %w", f.Name, err)
			}
			data, err := io.ReadAll(io.LimitReader(rc, maxBackupEntryBytes+1))
			_ = rc.Close()
			if err != nil {
				return res, fmt.Errorf("read %q: %w", f.Name, err)
			}
			if len(data) > maxBackupEntryBytes {
				return res, fmt.Errorf("backup entry %q exceeds size limit", f.Name)
			}
			if destRel == "widgets.json" {
				var widgets []WidgetConfig
				if err := json.Unmarshal(data, &widgets); err == nil {
					res.Widgets = len(widgets)
					collectCommandWarnings(widgets, "", &res.CommandActions)
				}
			} else if destRel == "profiles.json" {
				var profiles []LayoutProfile
				if err := json.Unmarshal(data, &profiles); err == nil {
					res.Profiles = len(profiles)
					for _, p := range profiles {
						collectCommandWarnings(p.Widgets, "Profile: "+p.Name, &res.CommandActions)
					}
				}
			}
		}
	}
	if !foundRestorable {
		return res, fmt.Errorf("backup archive contains no restorable Scripted files")
	}
	return res, nil
}

// ExportBackupBytes packages widgets, settings, profiles, scripts, fs files, and optional keychain into an in-memory .zip archive.
func ExportBackupBytes(st *Store, includeKeychain bool) ([]byte, error) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)

	addBytes := func(relPath string, data []byte) error {
		hdr := &zip.FileHeader{
			Name:     filepath.ToSlash(relPath),
			Method:   zip.Deflate,
			Modified: time.Now(),
		}
		w, err := zw.CreateHeader(hdr)
		if err != nil {
			return err
		}
		_, err = w.Write(data)
		return err
	}

	addFileIfExists := func(diskPath, relPath string) error {
		data, err := os.ReadFile(diskPath)
		if err != nil {
			if os.IsNotExist(err) {
				return nil
			}
			return err
		}
		return addBytes(relPath, data)
	}

	manifest := BackupManifest{
		App:             "Scripted",
		Version:         appVersion,
		CreatedAt:       time.Now().UTC(),
		IncludeKeychain: includeKeychain,
	}
	manifestBytes, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return nil, err
	}
	if err := addBytes("manifest.json", manifestBytes); err != nil {
		return nil, err
	}

	for _, pair := range []struct {
		disk string
		rel  string
	}{
		{st.widgetsPath(), "widgets.json"},
		{st.settingsPath(), "settings.json"},
		{st.profilesPath(), "profiles.json"},
	} {
		if err := addFileIfExists(pair.disk, pair.rel); err != nil {
			return nil, err
		}
	}
	if includeKeychain {
		if err := addFileIfExists(st.KeychainPath(), "keychain.json"); err != nil {
			return nil, err
		}
	}

	if entries, err := os.ReadDir(st.ScriptsDir()); err == nil {
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(strings.ToLower(e.Name()), ".js") {
				continue
			}
			if err := addFileIfExists(filepath.Join(st.ScriptsDir(), e.Name()), path.Join("scripts", e.Name())); err != nil {
				return nil, err
			}
		}
	}

	fsRoot := st.FSRootDir()
	tempDir := filepath.Clean(st.FSTempDir())
	_ = filepath.WalkDir(fsRoot, func(p string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		cleanP := filepath.Clean(p)
		if d.IsDir() {
			if cleanP == tempDir {
				return filepath.SkipDir
			}
			return nil
		}
		rel, err := filepath.Rel(st.Dir(), cleanP)
		if err != nil {
			return nil
		}
		return addFileIfExists(cleanP, filepath.ToSlash(rel))
	})

	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// ExportBackupZip writes a portable Scripted backup archive to dstPath.
func ExportBackupZip(st *Store, dstPath string, includeKeychain bool) error {
	data, err := ExportBackupBytes(st, includeKeychain)
	if err != nil {
		return err
	}
	return os.WriteFile(dstPath, data, 0o644)
}

func isAllowedBackupEntry(normPath string) (destSubpath string, skip bool, ok bool) {
	if normPath == "" || normPath == "." || strings.HasPrefix(normPath, "/") || strings.Contains(normPath, ":") {
		return "", false, false
	}
	cleaned := path.Clean(normPath)
	if cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, "../") {
		return "", false, false
	}
	switch cleaned {
	case "manifest.json":
		return "", true, true
	case "widgets.json", "settings.json", "profiles.json":
		return cleaned, false, true
	case "keychain.json":
		return cleaned, false, true
	}
	if strings.HasPrefix(cleaned, "scripts/") {
		rest := strings.TrimPrefix(cleaned, "scripts/")
		if rest == "" || strings.Contains(rest, "/") {
			return "", false, false
		}
		safeName, err := SanitizeScriptName(rest)
		if err != nil {
			return "", false, false
		}
		return path.Join("scripts", safeName), false, true
	}
	if strings.HasPrefix(cleaned, "fs/documents/") || strings.HasPrefix(cleaned, "fs/library/") || strings.HasPrefix(cleaned, "fs/cache/") {
		return cleaned, false, true
	}
	return "", false, false
}

// ImportBackupZip validates and restores a Scripted backup archive into st.Dir().
func ImportBackupZip(st *Store, zipBytes []byte) (BackupImportSummary, error) {
	var summary BackupImportSummary
	zr, err := zip.NewReader(bytes.NewReader(zipBytes), int64(len(zipBytes)))
	if err != nil {
		return summary, fmt.Errorf("invalid backup zip: %w", err)
	}

	type pendingFile struct {
		rel  string
		data []byte
	}
	var files []pendingFile

	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
		}
		rawName := strings.ReplaceAll(f.Name, "\\", "/")
		destRel, skip, ok := isAllowedBackupEntry(rawName)
		if !ok {
			return summary, fmt.Errorf("unsafe or unsupported archive entry: %q", f.Name)
		}
		if skip {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return summary, fmt.Errorf("read %q: %w", f.Name, err)
		}
		limited := io.LimitReader(rc, maxBackupEntryBytes+1)
		data, err := io.ReadAll(limited)
		_ = rc.Close()
		if err != nil {
			return summary, fmt.Errorf("read %q: %w", f.Name, err)
		}
		if len(data) > maxBackupEntryBytes {
			return summary, fmt.Errorf("backup entry %q exceeds size limit", f.Name)
		}
		files = append(files, pendingFile{rel: destRel, data: data})
	}

	if len(files) == 0 {
		return summary, fmt.Errorf("backup archive contains no restorable Scripted files")
	}

	baseAbs, err := filepath.Abs(st.Dir())
	if err != nil {
		return summary, err
	}

	for _, pf := range files {
		target := filepath.Join(baseAbs, filepath.FromSlash(pf.rel))
		targetAbs, err := filepath.Abs(target)
		if err != nil {
			return summary, err
		}
		relCheck, err := filepath.Rel(baseAbs, targetAbs)
		if err != nil || strings.HasPrefix(relCheck, "..") {
			return summary, fmt.Errorf("refusing path outside storage dir: %q", pf.rel)
		}
		if err := os.MkdirAll(filepath.Dir(targetAbs), 0o755); err != nil {
			return summary, err
		}
		if err := os.WriteFile(targetAbs, pf.data, 0o644); err != nil {
			return summary, err
		}
		if strings.HasPrefix(pf.rel, "scripts/") {
			summary.Scripts++
		} else if pf.rel == "keychain.json" {
			summary.RestoredKeychain = true
		}
	}

	st.loadAll()
	summary.Widgets = len(st.Widgets())
	summary.Profiles = len(st.Profiles())
	return summary, nil
}
