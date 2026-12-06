package main

import (
	"fmt"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

const maxLogEntries = 250

// AppController coordinates persistent state, widget lifecycle, logging,
// refresh scheduling, click actions, and platform windowing.
type AppController struct {
	store     *Store
	keychain  *KeychainStore
	scheduler *RefreshScheduler
	sysmon    *SystemMonitor
	host      PlatformHost

	mu       sync.Mutex
	statuses map[string]WidgetRuntimeStatus
	logs     []LogEntry

	sseMu    sync.Mutex
	sseSubs  map[chan SSEEvent]struct{}
}

// SSEEvent is broadcast to connected Manager & Widget views for real-time updates.
type SSEEvent struct {
	Type     string `json:"type"`
	WidgetID string `json:"widgetId,omitempty"`
}

func NewAppController(store *Store) *AppController {
	c := &AppController{
		store:    store,
		keychain: NewKeychainStore(store.KeychainPath()),
		sysmon:   NewSystemMonitor(),
		statuses: make(map[string]WidgetRuntimeStatus),
		sseSubs:  make(map[chan SSEEvent]struct{}),
	}
	c.scheduler = NewRefreshScheduler(func(widgetID string) {
		c.TriggerRefresh(widgetID)
	})
	return c
}

func (c *AppController) SetHost(host PlatformHost) {
	c.host = host
}

func (c *AppController) Start() {
	c.sysmon.Start()
	c.scheduler.Start()
}

func (c *AppController) Stop() {
	c.scheduler.Stop()
	c.sysmon.Stop()
}

// SubscribeSSE registers a listener for server-sent events.
func (c *AppController) SubscribeSSE() (chan SSEEvent, func()) {
	ch := make(chan SSEEvent, 16)
	c.sseMu.Lock()
	c.sseSubs[ch] = struct{}{}
	c.sseMu.Unlock()
	return ch, func() {
		c.sseMu.Lock()
		delete(c.sseSubs, ch)
		c.sseMu.Unlock()
	}
}

func (c *AppController) broadcast(ev SSEEvent) {
	c.sseMu.Lock()
	for ch := range c.sseSubs {
		select {
		case ch <- ev:
		default:
		}
	}
	c.sseMu.Unlock()
	if ev.Type == "state" && c.host != nil {
		c.host.PushManagerState()
	}
}

// Snapshot builds the full Manager UI state payload.
func (c *AppController) Snapshot() AppSnapshot {
	widgets := c.store.Widgets()
	settings := c.store.GetSettings()
	scripts, _ := c.store.ListScripts()
	if scripts == nil {
		scripts = []ScriptInfo{}
	}

	c.mu.Lock()
	statuses := make(map[string]WidgetRuntimeStatus, len(widgets))
	for _, w := range widgets {
		if st, ok := c.statuses[w.ID]; ok {
			statuses[w.ID] = st
		} else {
			statuses[w.ID] = WidgetRuntimeStatus{WidgetID: w.ID, State: "idle"}
		}
	}
	logs := make([]LogEntry, len(c.logs))
	copy(logs, c.logs)
	c.mu.Unlock()

	sysDark := true
	var vDesktops []VirtualDesktopInfo
	if c.host != nil {
		sysDark = c.host.IsSystemDark()
		vDesktops = c.host.VirtualDesktops()
	}

	return AppSnapshot{
		Widgets:         widgets,
		Statuses:        statuses,
		Scripts:         scripts,
		Settings:        settings,
		Logs:            logs,
		SizeFormats:     SizeFormats,
		VirtualDesktops: vDesktops,
		StorageDir:      c.store.Dir(),
		ScriptsDir:      c.store.ScriptsDir(),
		SystemDark:      sysDark,
		AppVersion:      appVersion,
		BuildCommit:     buildCommit,
		BuildTime:       buildTime,
		BuildArch:       runtime.GOARCH,
	}
}

// AppendLog adds a log entry and notifies listeners.
func (c *AppController) AppendLog(widgetID, source, level, message string) {
	if level == "" {
		level = "info"
	}
	if source == "" {
		if widgetID != "" {
			if w, ok := c.store.GetWidget(widgetID); ok {
				source = w.Name
			}
		}
		if source == "" {
			source = "system"
		}
	}
	entry := LogEntry{
		ID:       newID(),
		Time:     time.Now(),
		WidgetID: widgetID,
		Source:   source,
		Level:    level,
		Message:  message,
	}
	c.mu.Lock()
	c.logs = append([]LogEntry{entry}, c.logs...)
	if len(c.logs) > maxLogEntries {
		c.logs = c.logs[:maxLogEntries]
	}
	c.mu.Unlock()
	c.broadcast(SSEEvent{Type: "logs", WidgetID: widgetID})
}

func (c *AppController) ClearLogs() {
	c.mu.Lock()
	c.logs = nil
	c.mu.Unlock()
	c.broadcast(SSEEvent{Type: "logs"})
}

// UpsertWidget saves a widget, syncs its native window, and refreshes it.
func (c *AppController) UpsertWidget(w WidgetConfig) (WidgetConfig, error) {
	isNew := w.ID == ""
	var prev WidgetConfig
	var hadPrev bool
	if !isNew {
		prev, hadPrev = c.store.GetWidget(w.ID)
	}

	// If switching SizeFormat on an existing widget, adjust window size to match the new format's aspect/canonical size.
	if hadPrev && prev.SizeFormat != w.SizeFormat && w.SizeFormat != "" {
		newSpec := LookupSizeFormat(w.SizeFormat)
		oldSpec := LookupSizeFormat(prev.SizeFormat)
		scale := 1.0
		if oldSpec.Width > 0 && prev.Width > 0 {
			scale = float64(prev.Width) / float64(oldSpec.Width)
		}
		if scale < 0.4 || scale > 4.0 {
			scale = 1.0
		}
		w.Width = int(float64(newSpec.Width)*scale + 0.5)
		w.Height = int(float64(newSpec.Height)*scale + 0.5)
	}

	// Assign new (or unpinned/unassigned) widgets to the currently active Virtual Desktop.
	if !w.AllDesktops && w.DesktopID == "" && c.host != nil {
		if deskID := c.host.CurrentDesktopID(); deskID != "" {
			w.DesktopID = deskID
		}
	}
	// If switching from AllDesktops back to single-desktop mode, bind to the current active desktop.
	if hadPrev && prev.AllDesktops && !w.AllDesktops && c.host != nil {
		if deskID := c.host.CurrentDesktopID(); deskID != "" {
			w.DesktopID = deskID
		}
	}

	// Place new widgets nicely offset on the active monitor's work area.
	if isNew && !w.HasPosition {
		existing := c.store.Widgets()
		areaX, areaY, areaW, areaH := 0, 0, 1920, 1080
		if c.host != nil {
			ax, ay, aw, ah := c.host.ActiveWorkArea()
			if aw > 0 && ah > 0 {
				areaX, areaY, areaW, areaH = ax, ay, aw, ah
			}
		}
		spec := LookupSizeFormat(w.SizeFormat)
		ww := w.Width
		if ww <= 0 {
			ww = spec.Width
		}
		wh := w.Height
		if wh <= 0 {
			wh = spec.Height
		}
		offset := len(existing) * 32
		w.X = areaX + areaW - ww - 48 - (offset % 240)
		if w.X < areaX+24 {
			w.X = areaX + 48
		}
		maxYOff := areaH - wh - 96
		if maxYOff < 120 {
			maxYOff = 120
		}
		w.Y = areaY + 48 + (offset % maxYOff)
		w.HasPosition = true
	}

	saved, err := c.store.UpsertWidget(w)
	if err != nil {
		return WidgetConfig{}, err
	}

	if c.host != nil {
		c.host.SyncWidget(saved)
	}

	// Schedule refresh and re-run if newly created or script/format/param changed.
	needsRefresh := isNew ||
		!hadPrev ||
		prev.ScriptName != saved.ScriptName ||
		prev.SizeFormat != saved.SizeFormat ||
		prev.WidgetParameter != saved.WidgetParameter ||
		(!prev.Visible && saved.Visible)

	settings := c.store.GetSettings()
	if !saved.Visible || settings.AllWidgetsHidden {
		c.scheduler.Remove(saved.ID)
	} else if needsRefresh {
		c.TriggerRefresh(saved.ID)
	} else {
		c.rescheduleWidget(saved, nil)
	}

	c.broadcast(SSEEvent{Type: "state", WidgetID: saved.ID})
	return saved, nil
}

// DeleteWidget destroys the native window and removes the widget from storage.
func (c *AppController) DeleteWidget(id string) error {
	c.scheduler.Remove(id)
	if c.host != nil {
		c.host.RemoveWidget(id)
	}
	c.mu.Lock()
	delete(c.statuses, id)
	c.mu.Unlock()
	if err := c.store.DeleteWidget(id); err != nil {
		return err
	}
	c.broadcast(SSEEvent{Type: "state", WidgetID: id})
	return nil
}

// DuplicateWidget clones an existing widget with a small offset.
func (c *AppController) DuplicateWidget(id string) (WidgetConfig, error) {
	orig, ok := c.store.GetWidget(id)
	if !ok {
		return WidgetConfig{}, fmt.Errorf("widget %q not found", id)
	}
	dup := orig
	dup.ID = ""
	dup.DesktopID = ""
	dup.Name = orig.Name + " (Copy)"
	dup.X = orig.X + 28
	dup.Y = orig.Y + 28
	dup.HasPosition = true
	dup.Visible = true
	return c.UpsertWidget(dup)
}

// ResetWidgetSize restores a widget's dimensions to 100% of its canonical SizeFormat.
func (c *AppController) ResetWidgetSize(id string) (WidgetConfig, error) {
	w, ok := c.store.GetWidget(id)
	if !ok {
		return WidgetConfig{}, fmt.Errorf("widget %q not found", id)
	}
	spec := LookupSizeFormat(w.SizeFormat)
	w.Width = spec.Width
	w.Height = spec.Height
	saved, err := c.store.UpsertWidget(w)
	if err != nil {
		return WidgetConfig{}, err
	}
	if c.host != nil {
		c.host.SyncWidget(saved)
	}
	c.broadcast(SSEEvent{Type: "state", WidgetID: id})
	return saved, nil
}

// CenterWidget recovers a widget onto the active virtual desktop and centers it on the active monitor.
func (c *AppController) CenterWidget(id string) (WidgetConfig, error) {
	w, ok := c.store.GetWidget(id)
	if !ok {
		return WidgetConfig{}, fmt.Errorf("widget %q not found", id)
	}
	areaX, areaY, areaW, areaH := 0, 0, 1920, 1080
	if c.host != nil {
		ax, ay, aw, ah := c.host.ActiveWorkArea()
		if aw > 0 && ah > 0 {
			areaX, areaY, areaW, areaH = ax, ay, aw, ah
		}
	}
	w.X = areaX + (areaW-w.Width)/2
	w.Y = areaY + (areaH-w.Height)/2
	if w.X < areaX {
		w.X = areaX + 16
	}
	if w.Y < areaY {
		w.Y = areaY + 16
	}
	w.HasPosition = true
	w.Visible = true
	if !w.AllDesktops && c.host != nil {
		if deskID := c.host.CurrentDesktopID(); deskID != "" {
			w.DesktopID = deskID
		}
	}

	// If global hide-all was enabled, keep widget visible by unhiding global flag too so recovery always shows it.
	cfg := c.store.GetSettings()
	if cfg.AllWidgetsHidden {
		cfg.AllWidgetsHidden = false
		_ = c.store.SaveSettings(cfg)
	}

	saved, err := c.store.UpsertWidget(w)
	if err != nil {
		return WidgetConfig{}, err
	}
	if c.host != nil {
		c.host.SyncWidget(saved)
		c.host.CenterWidget(saved.ID, saved.X, saved.Y)
	}
	c.broadcast(SSEEvent{Type: "state", WidgetID: id})
	return saved, nil
}

// OnWidgetGeometryChanged persists updated window position/dimensions after a drag or resize.
func (c *AppController) OnWidgetGeometryChanged(id string, x, y, width, height int) {
	saved, err := c.store.UpdateWidgetGeometry(id, x, y, width, height)
	if err != nil {
		return
	}
	c.broadcast(SSEEvent{Type: "state", WidgetID: saved.ID})
}

// TriggerRefresh asks a widget to re-execute its script immediately.
func (c *AppController) TriggerRefresh(id string) {
	w, ok := c.store.GetWidget(id)
	if !ok {
		return
	}
	if !w.Visible || c.store.GetSettings().AllWidgetsHidden {
		return
	}
	c.mu.Lock()
	st := c.statuses[id]
	st.WidgetID = id
	st.State = "loading"
	c.statuses[id] = st
	c.mu.Unlock()

	if c.host != nil {
		c.host.RefreshWidget(id)
	}
	c.broadcast(SSEEvent{Type: "refresh", WidgetID: id})
}

// RefreshAll triggers an immediate refresh on all visible widgets.
func (c *AppController) RefreshAll() {
	for _, w := range c.store.Widgets() {
		if w.Visible {
			c.TriggerRefresh(w.ID)
		}
	}
}

// ReportWidgetResult records the outcome of a script execution reported by the widget WebView.
func (c *AppController) ReportWidgetResult(id string, okRun bool, durationMs int64, errMsg string, refreshAfterISO string, scriptURL string) {
	now := time.Now()
	var refreshAfter *time.Time
	if refreshAfterISO != "" {
		if t, err := time.Parse(time.RFC3339, refreshAfterISO); err == nil {
			refreshAfter = &t
		}
	}

	w, exists := c.store.GetWidget(id)
	var nextRefresh *time.Time
	if exists {
		cfg := c.store.GetSettings()
		if !cfg.AllWidgetsHidden {
			nextRefresh = ComputeNextRefresh(w, now, refreshAfter, cfg.DefaultRefreshSeconds)
			c.scheduler.Schedule(id, nextRefresh)
		}
	}

	state := "ok"
	if !okRun {
		state = "error"
	}

	c.mu.Lock()
	c.statuses[id] = WidgetRuntimeStatus{
		WidgetID:       id,
		State:          state,
		LastRun:        &now,
		NextRefresh:    nextRefresh,
		RefreshAfter:   refreshAfter,
		LastError:      errMsg,
		LastDurationMs: durationMs,
		ScriptURL:      scriptURL,
	}
	c.mu.Unlock()

	if !okRun && errMsg != "" {
		c.AppendLog(id, "", "error", errMsg)
	}
	c.broadcast(SSEEvent{Type: "state", WidgetID: id})
}

func (c *AppController) rescheduleWidget(w WidgetConfig, refreshAfter *time.Time) {
	cfg := c.store.GetSettings()
	if !w.Visible || cfg.AllWidgetsHidden {
		c.scheduler.Remove(w.ID)
		return
	}
	next := ComputeNextRefresh(w, time.Now(), refreshAfter, cfg.DefaultRefreshSeconds)
	c.scheduler.Schedule(w.ID, next)
	c.mu.Lock()
	st := c.statuses[w.ID]
	st.WidgetID = w.ID
	st.NextRefresh = next
	c.statuses[w.ID] = st
	c.mu.Unlock()
}

// HandleWidgetClick executes the configured click action for a desktop widget.
func (c *AppController) HandleWidgetClick(id string, tappedElementURL string) {
	w, ok := c.store.GetWidget(id)
	if !ok {
		return
	}
	act := w.ClickAction
	switch act.Type {
	case "none":
		return
	case "refresh":
		c.TriggerRefresh(id)
	case "manager":
		if c.host != nil {
			c.host.ShowManager(id, false)
		}
	case "url":
		target := ""
		if act.PreferScriptURL {
			if tappedElementURL != "" {
				target = tappedElementURL
			} else {
				c.mu.Lock()
				target = c.statuses[id].ScriptURL
				c.mu.Unlock()
			}
		}
		if target == "" {
			target = strings.TrimSpace(act.URL)
		}
		if target == "" && tappedElementURL != "" {
			target = tappedElementURL
		}
		if target != "" && c.host != nil {
			if err := c.host.OpenURL(target); err != nil {
				c.AppendLog(id, w.Name, "error", fmt.Sprintf("open URL %s: %v", target, err))
			}
		}
	case "command":
		cmd := strings.TrimSpace(act.Command)
		if cmd != "" && c.host != nil {
			if err := c.host.RunCommand(cmd, act.Args); err != nil {
				c.AppendLog(id, w.Name, "error", fmt.Sprintf("run command %s: %v", cmd, err))
			}
		}
	}
}

// ToggleAllWidgetsHidden hides or restores all desktop widgets globally.
func (c *AppController) ToggleAllWidgetsHidden() Settings {
	cfg := c.store.GetSettings()
	cfg.AllWidgetsHidden = !cfg.AllWidgetsHidden
	_ = c.store.SaveSettings(cfg)
	c.syncAllWidgets()
	c.broadcast(SSEEvent{Type: "state"})
	return cfg
}

// ToggleAllWidgetsLocked locks or unlocks drag/resize for all desktop widgets globally.
func (c *AppController) ToggleAllWidgetsLocked() Settings {
	cfg := c.store.GetSettings()
	cfg.AllWidgetsLocked = !cfg.AllWidgetsLocked
	_ = c.store.SaveSettings(cfg)
	c.syncAllWidgets()
	c.broadcast(SSEEvent{Type: "state"})
	return cfg
}

// SaveSettings updates global settings and applies side effects (theme, auto-start, widgets).
func (c *AppController) SaveSettings(cfg Settings) (Settings, error) {
	prev := c.store.GetSettings()
	if err := c.store.SaveSettings(cfg); err != nil {
		return Settings{}, err
	}
	if c.host != nil {
		if prev.StartWithWindows != cfg.StartWithWindows {
			if err := c.host.SetAutoStart(cfg.StartWithWindows); err != nil {
				c.AppendLog("", "system", "error", fmt.Sprintf("auto-start update failed: %v", err))
			}
		}
		c.host.ApplyTheme(cfg.Theme)
	}
	if prev.AllWidgetsHidden != cfg.AllWidgetsHidden || prev.AllWidgetsLocked != cfg.AllWidgetsLocked {
		c.syncAllWidgets()
	}
	c.broadcast(SSEEvent{Type: "state"})
	return c.store.GetSettings(), nil
}

func (c *AppController) syncAllWidgets() {
	if c.host == nil {
		return
	}
	cfg := c.store.GetSettings()
	for _, w := range c.store.Widgets() {
		c.host.SyncWidget(w)
		if w.Visible && !cfg.AllWidgetsHidden {
			c.rescheduleWidget(w, nil)
		} else {
			c.scheduler.Remove(w.ID)
		}
	}
}

// SaveScriptAndNotify saves a script and refreshes any widgets currently using it.
func (c *AppController) SaveScriptAndNotify(name, content string) (string, error) {
	savedName, err := c.store.SaveScript(name, content)
	if err != nil {
		return "", err
	}
	for _, w := range c.store.Widgets() {
		if strings.EqualFold(filepath.Base(w.ScriptName), savedName) {
			c.TriggerRefresh(w.ID)
		}
	}
	c.broadcast(SSEEvent{Type: "state"})
	return savedName, nil
}

// ImportScriptsViaDialog opens the OS file picker and imports chosen .js scripts.
func (c *AppController) ImportScriptsViaDialog() ([]string, error) {
	if c.host == nil {
		return nil, nil
	}
	paths, ok := c.host.OpenScriptFileDialog()
	if !ok || len(paths) == 0 {
		return nil, nil
	}
	var imported []string
	for _, p := range paths {
		name, err := c.store.ImportScriptFile(p)
		if err != nil {
			c.AppendLog("", "system", "error", fmt.Sprintf("import %s failed: %v", filepath.Base(p), err))
			continue
		}
		imported = append(imported, name)
	}
	if len(imported) > 0 {
		c.broadcast(SSEEvent{Type: "state"})
	}
	return imported, nil
}
