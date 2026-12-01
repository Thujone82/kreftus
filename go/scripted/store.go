package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// Store manages portable JSON persistence for widgets, settings, scripts, and sandboxed FileManager files.
type Store struct {
	mu       sync.Mutex
	dir      string
	widgets  []WidgetConfig
	settings Settings
}

// NewStore resolves the storage directory (portable next to executable, falling back
// to %APPDATA%\Scripted if not writable) and loads persisted state.
func NewStore(customDir string) (*Store, error) {
	dir := strings.TrimSpace(customDir)
	if dir == "" {
		dir = resolvePortableOrAppDataDir()
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("create storage directory: %w", err)
	}
	st := &Store{
		dir:      dir,
		settings: DefaultSettings(),
	}
	for _, sub := range []string{st.ScriptsDir(), st.FSRootDir(), st.FSDocsDir(), st.FSLibDir(), st.FSCacheDir(), st.FSTempDir()} {
		if err := os.MkdirAll(sub, 0o755); err != nil {
			return nil, fmt.Errorf("create storage subdirectory %s: %w", sub, err)
		}
	}
	st.loadAll()
	st.ensureStarterScript()
	return st, nil
}

func resolvePortableOrAppDataDir() string {
	exe, err := os.Executable()
	if err == nil {
		exeDir := filepath.Dir(exe)
		if isDirWritable(exeDir) {
			return exeDir
		}
	}
	if appData := os.Getenv("APPDATA"); appData != "" {
		return filepath.Join(appData, "Scripted")
	}
	if home, err := os.UserHomeDir(); err == nil {
		return filepath.Join(home, ".scripted")
	}
	return "."
}

func isDirWritable(dir string) bool {
	probe := filepath.Join(dir, fmt.Sprintf(".scripted-write-test-%d", time.Now().UnixNano()))
	f, err := os.OpenFile(probe, os.O_CREATE|os.O_WRONLY|os.O_EXCL, 0o600)
	if err != nil {
		return false
	}
	_ = f.Close()
	_ = os.Remove(probe)
	return true
}

func (s *Store) Dir() string           { return s.dir }
func (s *Store) ScriptsDir() string    { return filepath.Join(s.dir, "scripts") }
func (s *Store) FSRootDir() string     { return filepath.Join(s.dir, "fs") }
func (s *Store) FSDocsDir() string     { return filepath.Join(s.dir, "fs", "documents") }
func (s *Store) FSLibDir() string      { return filepath.Join(s.dir, "fs", "library") }
func (s *Store) FSCacheDir() string    { return filepath.Join(s.dir, "fs", "cache") }
func (s *Store) FSTempDir() string     { return filepath.Join(s.dir, "fs", "temp") }
func (s *Store) widgetsPath() string   { return filepath.Join(s.dir, "widgets.json") }
func (s *Store) settingsPath() string  { return filepath.Join(s.dir, "settings.json") }
func (s *Store) KeychainPath() string  { return filepath.Join(s.dir, "keychain.json") }

func (s *Store) loadAll() {
	s.mu.Lock()
	defer s.mu.Unlock()
	_ = readJSONWithBackup(s.widgetsPath(), &s.widgets)
	for i := range s.widgets {
		s.widgets[i] = NormalizeWidget(s.widgets[i])
	}
	_ = readJSONWithBackup(s.settingsPath(), &s.settings)
	if s.settings.Theme == "" {
		s.settings = DefaultSettings()
	}
	if s.settings.DefaultRefreshSeconds <= 0 {
		s.settings.DefaultRefreshSeconds = 600
	}
}

func (s *Store) ensureStarterScript() {
	entries, err := os.ReadDir(s.ScriptsDir())
	if err != nil {
		return
	}
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(strings.ToLower(e.Name()), ".js") {
			return
		}
	}
	sample := starterClockScript
	_ = os.WriteFile(filepath.Join(s.ScriptsDir(), "hello-scripted.js"), []byte(sample), 0o644)
}

const starterClockScript = `// Starter Scripted Widget: Digital Clock & System Info
// Edit this script or import any iOS Scriptable (.js) widget script!

const w = new ListWidget();
const grad = new LinearGradient();
grad.colors = [new Color("#0f172a"), new Color("#1e1b4b")];
grad.locations = [0, 1];
grad.startPoint = new Point(0, 0);
grad.endPoint = new Point(1, 1);
w.backgroundGradient = grad;
w.setPadding(14, 16, 14, 16);
w.refreshAfterDate = new Date(Date.now() + 60 * 1000);

const hdr = w.addStack();
hdr.layoutHorizontally();
hdr.centerAlignContent();
const sym = SFSymbol.named("sparkles");
if (sym) {
  sym.applyFont(Font.semiboldSystemFont(13));
  const icon = hdr.addImage(sym.image);
  icon.imageSize = new Size(14, 14);
  icon.tintColor = new Color("#38bdf8");
  hdr.addSpacer(6);
}
const title = hdr.addText("SCRIPTED");
title.font = Font.boldSystemFont(11);
title.textColor = new Color("#38bdf8");
hdr.addSpacer();
const fam = hdr.addText((config.widgetFamily || "medium").toUpperCase());
fam.font = Font.boldMonospacedSystemFont(9);
fam.textColor = new Color("#94a3b8");

w.addSpacer();

const now = new Date();
const timeEl = w.addDate(now);
timeEl.applyTimeStyle();
timeEl.font = Font.boldMonospacedSystemFont(config.widgetFamily === "small" ? 26 : 34);
timeEl.textColor = new Color("#f8fafc");
timeEl.lineLimit = 1;
timeEl.minimumScaleFactor = 0.7;

const dateEl = w.addDate(now);
dateEl.applyDateStyle();
dateEl.font = Font.mediumSystemFont(12);
dateEl.textColor = new Color("#94a3b8");

w.addSpacer();

const foot = w.addText(args.widgetParameter ? ("Param: " + args.widgetParameter) : "Right-click to edit, resize, or import scripts");
foot.font = Font.regularSystemFont(10);
foot.textColor = new Color("#64748b");
foot.lineLimit = 1;
foot.minimumScaleFactor = 0.8;

Script.setWidget(w);
Script.complete();
`

func readJSONWithBackup(path string, dst interface{}) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(data, dst); err != nil {
		_ = os.WriteFile(path+".bak", data, 0o644)
		return err
	}
	return nil
}

func writeJSONAtomic(path string, v interface{}) error {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	tmp := fmt.Sprintf("%s.%d.tmp", path, time.Now().UnixNano())
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(path)
		if err2 := os.Rename(tmp, path); err2 != nil {
			_ = os.Remove(tmp)
			return err2
		}
	}
	return nil
}

// Widgets returns a copy of all saved widgets.
func (s *Store) Widgets() []WidgetConfig {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]WidgetConfig, len(s.widgets))
	copy(out, s.widgets)
	return out
}

// GetWidget returns a widget by ID.
func (s *Store) GetWidget(id string) (WidgetConfig, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, w := range s.widgets {
		if w.ID == id {
			return w, true
		}
	}
	return WidgetConfig{}, false
}

// UpsertWidget creates or updates a widget and persists widgets.json.
func (s *Store) UpsertWidget(w WidgetConfig) (WidgetConfig, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	if w.ID == "" {
		w.ID = newID()
		w.Created = now
		w.Visible = true
		w.LockAspectRatio = true
	}
	if strings.TrimSpace(w.Name) == "" {
		base := strings.TrimSuffix(filepath.Base(w.ScriptName), filepath.Ext(w.ScriptName))
		if base == "" || base == "." {
			base = "Widget"
		}
		w.Name = base
	}
	w = NormalizeWidget(w)
	w.Modified = now

	replaced := false
	for i := range s.widgets {
		if s.widgets[i].ID == w.ID {
			if w.Created.IsZero() {
				w.Created = s.widgets[i].Created
			}
			s.widgets[i] = w
			replaced = true
			break
		}
	}
	if !replaced {
		s.widgets = append(s.widgets, w)
	}
	return w, writeJSONAtomic(s.widgetsPath(), s.widgets)
}

// UpdateWidgetGeometry updates a widget's position and/or dimensions without clobbering other fields.
func (s *Store) UpdateWidgetGeometry(id string, x, y, width, height int) (WidgetConfig, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.widgets {
		if s.widgets[i].ID == id {
			s.widgets[i].X = x
			s.widgets[i].Y = y
			s.widgets[i].HasPosition = true
			if width > 0 {
				s.widgets[i].Width = width
			}
			if height > 0 {
				s.widgets[i].Height = height
			}
			s.widgets[i].Modified = time.Now()
			w := s.widgets[i]
			return w, writeJSONAtomic(s.widgetsPath(), s.widgets)
		}
	}
	return WidgetConfig{}, fmt.Errorf("widget %q not found", id)
}

// UpdateWidgetDesktopID persists the Windows Virtual Desktop GUID assigned to a widget.
func (s *Store) UpdateWidgetDesktopID(id, desktopID string) error {
	if desktopID == "" {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.widgets {
		if s.widgets[i].ID == id {
			if s.widgets[i].DesktopID == desktopID {
				return nil
			}
			s.widgets[i].DesktopID = desktopID
			return writeJSONAtomic(s.widgetsPath(), s.widgets)
		}
	}
	return nil
}

// DeleteWidget removes a widget by ID.
func (s *Store) DeleteWidget(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := s.widgets[:0]
	for _, w := range s.widgets {
		if w.ID != id {
			out = append(out, w)
		}
	}
	s.widgets = out
	return writeJSONAtomic(s.widgetsPath(), s.widgets)
}

// GetSettings returns the current global Settings.
func (s *Store) GetSettings() Settings {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.settings
}

// SaveSettings persists Settings to settings.json.
func (s *Store) SaveSettings(cfg Settings) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if cfg.Theme == "" {
		cfg.Theme = "dark"
	}
	if cfg.DefaultRefreshSeconds <= 0 {
		cfg.DefaultRefreshSeconds = 600
	}
	s.settings = cfg
	return writeJSONAtomic(s.settingsPath(), s.settings)
}

// ListScripts returns metadata for all .js scripts in ScriptsDir().
func (s *Store) ListScripts() ([]ScriptInfo, error) {
	entries, err := os.ReadDir(s.ScriptsDir())
	if err != nil {
		return nil, err
	}
	var out []ScriptInfo
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(strings.ToLower(e.Name()), ".js") {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		desc := readScriptDescription(filepath.Join(s.ScriptsDir(), e.Name()))
		out = append(out, ScriptInfo{
			Name:        e.Name(),
			Size:        info.Size(),
			Modified:    info.ModTime(),
			Description: desc,
		})
	}
	sort.Slice(out, func(i, j int) bool {
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return out, nil
}

func readScriptDescription(path string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for i := 0; i < 4 && sc.Scan(); i++ {
		line := strings.TrimSpace(sc.Text())
		if strings.HasPrefix(line, "//") {
			comment := strings.TrimSpace(strings.TrimPrefix(line, "//"))
			if comment != "" && !strings.HasPrefix(comment, "Variables used by Scriptable") && !strings.HasPrefix(comment, "icon-color:") {
				return comment
			}
		} else if line != "" {
			break
		}
	}
	return ""
}

// SanitizeScriptName validates a library script filename and ensures a .js extension.
func SanitizeScriptName(name string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", errors.New("script name cannot be empty")
	}
	if strings.ContainsAny(name, `/\:*?"<>|`) || name == "." || name == ".." {
		return "", fmt.Errorf("invalid script name %q", name)
	}
	if !strings.HasSuffix(strings.ToLower(name), ".js") {
		name += ".js"
	}
	return name, nil
}

// ReadScript returns the source code of a library script (or an absolute path if provided).
func (s *Store) ReadScript(name string) (string, error) {
	if filepath.IsAbs(name) {
		b, err := os.ReadFile(name)
		if err != nil {
			return "", err
		}
		return string(b), nil
	}
	clean, err := SanitizeScriptName(name)
	if err != nil {
		return "", err
	}
	b, err := os.ReadFile(filepath.Join(s.ScriptsDir(), clean))
	if err != nil {
		return "", err
	}
	return string(b), nil
}

// SaveScript writes a script into ScriptsDir().
func (s *Store) SaveScript(name, content string) (string, error) {
	clean, err := SanitizeScriptName(name)
	if err != nil {
		return "", err
	}
	if err := os.WriteFile(filepath.Join(s.ScriptsDir(), clean), []byte(content), 0o644); err != nil {
		return "", err
	}
	return clean, nil
}

// ImportScriptFile copies an external .js file into ScriptsDir() and returns its stored name.
func (s *Store) ImportScriptFile(srcPath string) (string, error) {
	data, err := os.ReadFile(srcPath)
	if err != nil {
		return "", fmt.Errorf("read script %s: %w", srcPath, err)
	}
	base := filepath.Base(srcPath)
	return s.SaveScript(base, string(data))
}

// DeleteScript removes a script from ScriptsDir().
func (s *Store) DeleteScript(name string) error {
	clean, err := SanitizeScriptName(name)
	if err != nil {
		return err
	}
	return os.Remove(filepath.Join(s.ScriptsDir(), clean))
}
