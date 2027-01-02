package main

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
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
	notifs    *NotificationManager
	host      PlatformHost

	stopWatcher       func()
	stopUpdateLoop    chan struct{}
	updateLoopStopped bool

	mu                sync.Mutex
	statuses          map[string]WidgetRuntimeStatus
	logs              []LogEntry
	latestUpdate      *UpdateCheckResult
	notifiedUpdateVer string
	recentSaves       map[string]time.Time

	pendingImportMu sync.Mutex
	pendingImports  map[string][]byte

	sseMu   sync.Mutex
	sseSubs map[chan SSEEvent]struct{}
}

// SSEEvent is broadcast to connected Manager & Widget views for real-time updates.
type SSEEvent struct {
	Type     string `json:"type"`
	WidgetID string `json:"widgetId,omitempty"`
}

func NewAppController(store *Store) *AppController {
	c := &AppController{
		store:          store,
		keychain:       NewKeychainStore(store.KeychainPath()),
		sysmon:         NewSystemMonitor(),
		statuses:       make(map[string]WidgetRuntimeStatus),
		recentSaves:    make(map[string]time.Time),
		pendingImports: make(map[string][]byte),
		sseSubs:        make(map[chan SSEEvent]struct{}),
	}
	c.notifs = NewNotificationManager(func(n ScriptNotification) {
		title := strings.TrimSpace(n.Title)
		if title == "" {
			title = "Scripted"
		}
		if strings.TrimSpace(n.Subtitle) != "" {
			title += " — " + strings.TrimSpace(n.Subtitle)
		}
		if c.host != nil {
			c.host.ShowNotification(title, n.Body, n.OpenURL, n.WidgetID)
		}
		c.AppendLog(n.WidgetID, "", "info", fmt.Sprintf("Notification: %s — %s", title, n.Body))
	})
	c.scheduler = NewRefreshScheduler(func(key string) {
		if wid, itemID, ok := strings.Cut(key, ":"); ok {
			c.TriggerCardRefresh(wid, itemID)
			return
		}
		c.TriggerRefresh(key)
	})
	return c
}

func (c *AppController) SetHost(host PlatformHost) {
	c.host = host
}

func (c *AppController) Start() {
	c.sysmon.Start()
	c.scheduler.Start()
	c.stopWatcher = startScriptsWatcher(c.store.ScriptsDir(), c.OnExternalScriptsChanged)
	c.mu.Lock()
	if c.stopUpdateLoop == nil {
		c.stopUpdateLoop = make(chan struct{})
		ch := c.stopUpdateLoop
		c.updateLoopStopped = false
		c.mu.Unlock()
		go c.passiveUpdateLoop(ch)
	} else {
		c.mu.Unlock()
	}
}

func (c *AppController) Stop() {
	if c.stopWatcher != nil {
		c.stopWatcher()
		c.stopWatcher = nil
	}
	if c.notifs != nil {
		c.notifs.Stop()
	}
	c.mu.Lock()
	if c.stopUpdateLoop != nil && !c.updateLoopStopped {
		c.updateLoopStopped = true
		close(c.stopUpdateLoop)
	}
	c.mu.Unlock()
	c.scheduler.Stop()
	c.sysmon.Stop()
}

func (c *AppController) passiveUpdateLoop(stopCh chan struct{}) {
	initTimer := time.NewTimer(45 * time.Second)
	defer initTimer.Stop()
	select {
	case <-stopCh:
		return
	case <-initTimer.C:
		if c.store.GetSettings().AutoCheckUpdates {
			c.runPassiveUpdateCheck()
		}
	}

	ticker := time.NewTicker(24 * time.Hour)
	defer ticker.Stop()
	for {
		select {
		case <-stopCh:
			return
		case <-ticker.C:
			if c.store.GetSettings().AutoCheckUpdates {
				c.runPassiveUpdateCheck()
			}
		}
	}
}

func (c *AppController) runPassiveUpdateCheck() {
	res := c.RunUpdateCheck()
	if res.Status != "update_available" || strings.TrimSpace(res.LatestVer) == "" {
		return
	}
	c.mu.Lock()
	alreadyNotified := c.notifiedUpdateVer == res.LatestVer
	if !alreadyNotified {
		c.notifiedUpdateVer = res.LatestVer
	}
	c.mu.Unlock()
	if !alreadyNotified && c.notifs != nil {
		c.notifs.Schedule(ScriptNotification{
			Title:   "Scripted Update Available",
			Body:    fmt.Sprintf("Version v%s is ready to install in Settings.", strings.TrimPrefix(res.LatestVer, "v")),
			OpenURL: "scripted://settings",
		})
	}
}

// RunUpdateCheck executes an update check, caches the latest result, and notifies the Manager UI.
func (c *AppController) RunUpdateCheck() UpdateCheckResult {
	res := checkForUpdates("")
	c.mu.Lock()
	cp := res
	c.latestUpdate = &cp
	c.mu.Unlock()
	c.broadcast(SSEEvent{Type: "state"})
	return res
}

// LatestUpdateVersion returns the newer published version string if an update was detected, else "".
func (c *AppController) LatestUpdateVersion() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.latestUpdate != nil && c.latestUpdate.Status == "update_available" {
		return strings.TrimPrefix(strings.TrimSpace(c.latestUpdate.LatestVer), "v")
	}
	return ""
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
	var updCopy *UpdateCheckResult
	if c.latestUpdate != nil {
		u := *c.latestUpdate
		updCopy = &u
	}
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
		Profiles:        c.store.Profiles(),
		PeekActive:      c.host != nil && c.host.IsPeekActive(),
		StorageDir:      c.store.Dir(),
		ScriptsDir:      c.store.ScriptsDir(),
		SystemDark:      sysDark,
		AppVersion:      appVersion,
		BuildCommit:     buildCommit,
		BuildTime:       buildTime,
		BuildArch:       runtime.GOARCH,
		UpdateInfo:      updCopy,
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

	// Schedule refresh and re-run if newly created or script/format/param/cards changed.
	needsRefresh := isNew ||
		!hadPrev ||
		prev.ScriptName != saved.ScriptName ||
		prev.SizeFormat != saved.SizeFormat ||
		prev.WidgetParameter != saved.WidgetParameter ||
		(!prev.Visible && saved.Visible) ||
		stackItemsChanged(prev.Stack, saved.Stack)

	settings := c.store.GetSettings()
	c.scheduler.RemovePrefix(saved.ID)
	if !saved.Visible || settings.AllWidgetsHidden {
		// already removed above
	} else if needsRefresh {
		c.TriggerRefresh(saved.ID)
	} else {
		c.rescheduleWidget(saved, nil)
	}

	c.broadcast(SSEEvent{Type: "state", WidgetID: saved.ID})
	return saved, nil
}

func stackItemsChanged(a, b *StackConfig) bool {
	if (a == nil) != (b == nil) {
		return true
	}
	if a == nil {
		return false
	}
	if len(a.Items) != len(b.Items) {
		return true
	}
	for i := range a.Items {
		if a.Items[i].ID != b.Items[i].ID ||
			a.Items[i].ScriptName != b.Items[i].ScriptName ||
			a.Items[i].WidgetParameter != b.Items[i].WidgetParameter ||
			a.Items[i].Enabled != b.Items[i].Enabled {
			return true
		}
	}
	return false
}

// DeleteWidget destroys the native window and removes the widget from storage.
func (c *AppController) DeleteWidget(id string) error {
	c.scheduler.RemovePrefix(id)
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

// TriggerCardRefresh asks a single card inside a Smart Stack to re-execute immediately.
func (c *AppController) TriggerCardRefresh(widgetID, itemID string) {
	w, ok := c.store.GetWidget(widgetID)
	if !ok {
		return
	}
	if !w.Visible || c.store.GetSettings().AllWidgetsHidden {
		return
	}
	if itemID == "" || !w.IsStack() {
		c.TriggerRefresh(widgetID)
		return
	}
	if c.host != nil {
		c.host.SendWidgetMessage(widgetID, "host:refreshCard:"+itemID)
	}
}

// SetWidgetStackIndex persists the active card index reported by a Smart Stack window.
func (c *AppController) SetWidgetStackIndex(widgetID string, idx int) {
	if err := c.store.UpdateWidgetStackIndex(widgetID, idx); err == nil {
		c.broadcast(SSEEvent{Type: "state", WidgetID: widgetID})
	}
}

// ToggleWidgetStackPaused toggles automatic rotation pause for a Smart Stack widget.
func (c *AppController) ToggleWidgetStackPaused(widgetID string) (WidgetConfig, error) {
	w, ok := c.store.GetWidget(widgetID)
	if !ok {
		return WidgetConfig{}, fmt.Errorf("widget %q not found", widgetID)
	}
	if !w.IsStack() {
		return w, nil
	}
	saved, err := c.store.UpdateWidgetStackPaused(widgetID, !w.Stack.Paused)
	if err != nil {
		return WidgetConfig{}, err
	}
	if c.host != nil {
		c.host.SyncWidget(saved)
	}
	c.broadcast(SSEEvent{Type: "state", WidgetID: widgetID})
	return saved, nil
}

// ReportWidgetResult records the outcome of a script execution reported by the widget WebView.
func (c *AppController) ReportWidgetResult(id, itemID string, okRun bool, durationMs int64, errMsg string, refreshAfterISO string, scriptURL string, relevance *float64) {
	now := time.Now()
	var refreshAfter *time.Time
	if refreshAfterISO != "" {
		if t, err := time.Parse(time.RFC3339, refreshAfterISO); err == nil {
			refreshAfter = &t
		}
	}

	w, exists := c.store.GetWidget(id)
	var nextRefresh *time.Time
	cfg := c.store.GetSettings()

	if exists && !cfg.AllWidgetsHidden {
		if w.IsStack() && itemID != "" {
			for _, it := range w.Stack.Items {
				if it.ID == itemID {
					nextRefresh = ComputeNextCardRefresh(w, it, now, refreshAfter, cfg.DefaultRefreshSeconds)
					if !okRun && nextRefresh != nil && nextRefresh.Sub(now) > 2*time.Minute {
						capT := now.Add(2 * time.Minute)
						nextRefresh = &capT
					}
					c.scheduler.Schedule(id+":"+itemID, nextRefresh)
					break
				}
			}
		} else {
			nextRefresh = ComputeNextRefresh(w, now, refreshAfter, cfg.DefaultRefreshSeconds)
			if !okRun && nextRefresh != nil && nextRefresh.Sub(now) > 2*time.Minute {
				capT := now.Add(2 * time.Minute)
				nextRefresh = &capT
			}
			c.scheduler.Schedule(id, nextRefresh)
		}
	}

	state := "ok"
	if !okRun {
		state = "error"
	}

	c.mu.Lock()
	st := c.statuses[id]
	st.WidgetID = id
	st.LastRun = &now
	st.LastDurationMs = durationMs
	if !w.IsStack() || itemID == "" {
		st.State = state
		st.NextRefresh = nextRefresh
		st.RefreshAfter = refreshAfter
		st.LastError = errMsg
		st.ScriptURL = scriptURL
	} else {
		if st.CardStatuses == nil {
			st.CardStatuses = make(map[string]CardRuntimeStatus)
		}
		cs := st.CardStatuses[itemID]
		cs.ItemID = itemID
		cs.State = state
		cs.LastRun = &now
		cs.NextRefresh = nextRefresh
		cs.LastError = errMsg
		cs.LastDurationMs = durationMs
		cs.ScriptURL = scriptURL
		if relevance != nil {
			cs.Relevance = *relevance
		}
		st.CardStatuses[itemID] = cs

		// Aggregate widget status across cards
		anyErr := ""
		for _, cStat := range st.CardStatuses {
			if cStat.State == "error" && cStat.LastError != "" {
				anyErr = cStat.LastError
				break
			}
		}
		if anyErr != "" {
			st.State = "error"
			st.LastError = anyErr
		} else {
			st.State = "ok"
			st.LastError = ""
		}
		st.ScriptURL = scriptURL
		st.NextRefresh = nextRefresh
	}
	c.statuses[id] = st
	c.mu.Unlock()

	if !okRun && errMsg != "" {
		c.AppendLog(id, "", "error", errMsg)
	}
	c.broadcast(SSEEvent{Type: "state", WidgetID: id})
}

func (c *AppController) rescheduleWidget(w WidgetConfig, refreshAfter *time.Time) {
	cfg := c.store.GetSettings()
	c.scheduler.RemovePrefix(w.ID)
	if !w.Visible || cfg.AllWidgetsHidden {
		return
	}
	if w.IsStack() {
		var earliest *time.Time
		now := time.Now()
		for _, it := range w.Stack.EnabledItems() {
			next := ComputeNextCardRefresh(w, it, now, refreshAfter, cfg.DefaultRefreshSeconds)
			if next != nil {
				c.scheduler.Schedule(w.ID+":"+it.ID, next)
				if earliest == nil || next.Before(*earliest) {
					t := *next
					earliest = &t
				}
			}
		}
		c.mu.Lock()
		st := c.statuses[w.ID]
		st.WidgetID = w.ID
		st.NextRefresh = earliest
		c.statuses[w.ID] = st
		c.mu.Unlock()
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

// ParsedWidgetAction describes a parsed scripted:// or scriptable:// URL action.
type ParsedWidgetAction struct {
	Scheme       string
	ActionPath   string
	TargetScript string
	Query        url.Values
	Raw          string
}

func isWidgetActionURL(raw string) bool {
	low := strings.ToLower(strings.TrimSpace(raw))
	return strings.HasPrefix(low, "scripted://") || strings.HasPrefix(low, "scriptable://")
}

// parseWidgetActionURL parses both desktop-native scripted:// and iOS-compatible scriptable:// URLs.
func parseWidgetActionURL(raw string) (ParsedWidgetAction, bool) {
	trimmed := strings.TrimSpace(raw)
	if !isWidgetActionURL(trimmed) {
		return ParsedWidgetAction{}, false
	}
	u, err := url.Parse(trimmed)
	if err != nil {
		return ParsedWidgetAction{}, false
	}
	scheme := strings.ToLower(u.Scheme)
	combined := strings.Trim(u.Host+u.Path, "/")
	out := ParsedWidgetAction{
		Scheme:     scheme,
		ActionPath: strings.ToLower(combined),
		Query:      u.Query(),
		Raw:        trimmed,
	}
	if scheme == "scriptable" {
		segs := strings.Split(combined, "/")
		if len(segs) > 0 && segs[0] != "" {
			out.ActionPath = strings.ToLower(segs[0])
		}
		if len(segs) > 1 {
			out.TargetScript = strings.Join(segs[1:], "/")
		}
		if out.TargetScript == "" {
			out.TargetScript = strings.TrimSpace(out.Query.Get("scriptName"))
		}
	}
	return out, true
}

// HandleScriptedAction executes a scripted:// or scriptable:// URL command from inside a widget.
func (c *AppController) HandleScriptedAction(widgetID, itemID, rawURL string) {
	parsed, ok := parseWidgetActionURL(rawURL)
	if !ok {
		return
	}
	if parsed.Scheme == "scriptable" {
		switch parsed.ActionPath {
		case "run":
			if c.host != nil {
				c.host.SendWidgetMessage(widgetID, "host:action:"+parsed.Raw)
			}
			return
		case "open", "add":
			if c.host != nil {
				c.host.ShowManager("script:"+parsed.TargetScript, false)
			}
			return
		}
	}

	switch parsed.ActionPath {
	case "refresh":
		if itemID != "" {
			c.TriggerCardRefresh(widgetID, itemID)
		} else {
			c.TriggerRefresh(widgetID)
		}
	case "refresh-all":
		c.RefreshAll()
	case "stack/next":
		if c.host != nil {
			c.host.SendWidgetMessage(widgetID, "host:stack:next")
		}
	case "stack/prev":
		if c.host != nil {
			c.host.SendWidgetMessage(widgetID, "host:stack:prev")
		}
	case "stack/goto":
		idxStr := strings.TrimSpace(parsed.Query.Get("index"))
		if idx, err := strconv.Atoi(idxStr); err == nil && c.host != nil {
			c.host.SendWidgetMessage(widgetID, fmt.Sprintf("host:stack:goto:%d", idx))
		}
	case "stack/toggle-pause":
		_, _ = c.ToggleWidgetStackPaused(widgetID)
	case "run":
		if c.host != nil {
			c.host.SendWidgetMessage(widgetID, "host:action:"+parsed.Raw)
		}
	case "manager":
		if c.host != nil {
			c.host.ShowManager(widgetID, false)
		}
	case "settings":
		if c.host != nil {
			c.host.ShowManager("tab:settings", false)
		}
	case "peek/dismiss":
		if c.host != nil && c.host.IsPeekActive() {
			c.host.TogglePeek()
		}
	default:
		if c.host != nil {
			c.host.SendWidgetMessage(widgetID, "host:action:"+parsed.Raw)
		}
	}
}

// HandleWidgetClick executes the configured click action for a desktop widget or stack card.
func (c *AppController) HandleWidgetClick(id, itemID, tappedElementURL string) {
	if isWidgetActionURL(tappedElementURL) {
		c.HandleScriptedAction(id, itemID, tappedElementURL)
		return
	}

	w, ok := c.store.GetWidget(id)
	if !ok {
		return
	}

	act := w.ClickAction
	scriptURL := ""
	if w.IsStack() {
		item := w.ActiveItem()
		if itemID != "" {
			for _, it := range w.Stack.Items {
				if it.ID == itemID {
					item = it
					break
				}
			}
		}
		act = item.ClickAction
		c.mu.Lock()
		if st, exists := c.statuses[id]; exists && st.CardStatuses != nil {
			scriptURL = st.CardStatuses[item.ID].ScriptURL
		}
		c.mu.Unlock()
	} else {
		c.mu.Lock()
		scriptURL = c.statuses[id].ScriptURL
		c.mu.Unlock()
	}

	switch act.Type {
	case "none":
		return
	case "refresh":
		if w.IsStack() && itemID != "" {
			c.TriggerCardRefresh(id, itemID)
		} else {
			c.TriggerRefresh(id)
		}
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
				target = scriptURL
			}
		}
		if target == "" {
			target = strings.TrimSpace(act.URL)
		}
		if target == "" && tappedElementURL != "" {
			target = tappedElementURL
		}
		if isWidgetActionURL(target) {
			c.HandleScriptedAction(id, itemID, target)
			return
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
		saved := c.store.GetSettings()
		if prev.PeekHotkey != saved.PeekHotkey {
			if err := c.host.UpdatePeekHotkey(saved.PeekHotkey); err != nil {
				c.AppendLog("", "system", "error", err.Error())
				c.broadcast(SSEEvent{Type: "state"})
				return saved, err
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

// TogglePeek toggles the global Widget Peek overlay via the host.
func (c *AppController) TogglePeek() bool {
	if c.host == nil {
		return false
	}
	c.host.TogglePeek()
	return !c.host.IsPeekActive()
}

// SaveCurrentAsProfile saves the current widget layout as a named profile and activates it.
func (c *AppController) SaveCurrentAsProfile(name string) (LayoutProfile, error) {
	p, err := c.store.SaveProfile(name, c.store.Widgets())
	if err != nil {
		return LayoutProfile{}, err
	}
	cfg := c.store.GetSettings()
	cfg.ActiveProfile = p.ID
	_ = c.store.SaveSettings(cfg)
	c.broadcast(SSEEvent{Type: "state"})
	return p, nil
}

// SwitchProfile switches the active desktop widget layout to the specified profile.
func (c *AppController) SwitchProfile(id string) error {
	target, ok := c.store.GetProfile(id)
	if !ok {
		return fmt.Errorf("profile %q not found", id)
	}

	curSettings := c.store.GetSettings()
	oldWidgets := c.store.Widgets()
	if curSettings.ActiveProfile != "" && curSettings.ActiveProfile != target.ID {
		if curProf, okCur := c.store.GetProfile(curSettings.ActiveProfile); okCur {
			_, _ = c.store.SaveProfile(curProf.Name, oldWidgets)
		}
	}

	newWidgets, err := c.store.ReplaceAllWidgets(target.Widgets)
	if err != nil {
		return err
	}

	curSettings.ActiveProfile = target.ID
	_ = c.store.SaveSettings(curSettings)

	c.reconcileWidgetsAfterBulkChange(oldWidgets, newWidgets)
	c.AppendLog("", "system", "info", fmt.Sprintf("Switched desktop profile to %q (%d widget(s))", target.Name, len(newWidgets)))
	c.broadcast(SSEEvent{Type: "state"})
	return nil
}

// DeleteProfile deletes a saved layout profile.
func (c *AppController) DeleteProfile(id string) error {
	if err := c.store.DeleteProfile(id); err != nil {
		return err
	}
	c.broadcast(SSEEvent{Type: "state"})
	return nil
}

// ExportBackupToDialog prompts for a .zip path and writes a portable backup archive.
func (c *AppController) ExportBackupToDialog(includeKeychain bool) (string, bool, error) {
	if c.host == nil {
		return "", false, fmt.Errorf("host unavailable")
	}
	defName := fmt.Sprintf("scripted-backup-%s.zip", time.Now().Format("2006-01-02"))
	path, ok := c.host.SaveBackupFileDialog(defName)
	if !ok || path == "" {
		return "", true, nil
	}
	if err := ExportBackupZip(c.store, path, includeKeychain); err != nil {
		return "", false, err
	}
	c.AppendLog("", "system", "info", fmt.Sprintf("Exported backup archive to %s", filepath.Base(path)))
	return path, false, nil
}

// InspectAndImportBackupFromDialog opens a backup .zip, checks for command click actions,
// and either restores immediately or returns a confirmation token for user approval.
func (c *AppController) InspectAndImportBackupFromDialog() (inspect BackupInspectResult, summary BackupImportSummary, confirmToken string, cancelled bool, needsConfirm bool, err error) {
	if c.host == nil {
		return inspect, summary, "", false, false, fmt.Errorf("host unavailable")
	}
	path, ok := c.host.OpenBackupFileDialog()
	if !ok || path == "" {
		return inspect, summary, "", true, false, nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return inspect, summary, "", false, false, err
	}
	inspect, err = InspectBackupZip(data)
	if err != nil {
		return inspect, summary, "", false, false, err
	}
	if len(inspect.CommandActions) > 0 {
		token := newID()
		c.pendingImportMu.Lock()
		if len(c.pendingImports) >= 4 {
			c.pendingImports = make(map[string][]byte)
		}
		c.pendingImports[token] = data
		c.pendingImportMu.Unlock()
		return inspect, summary, token, false, true, nil
	}
	summary, err = c.ImportBackupBytes(data)
	return inspect, summary, "", false, false, err
}

// ConfirmPendingBackupImport completes a previously inspected backup restore after user confirmation.
func (c *AppController) ConfirmPendingBackupImport(confirmToken string) (BackupImportSummary, error) {
	c.pendingImportMu.Lock()
	data, ok := c.pendingImports[confirmToken]
	delete(c.pendingImports, confirmToken)
	c.pendingImportMu.Unlock()
	if !ok {
		return BackupImportSummary{}, fmt.Errorf("pending backup import expired or not found")
	}
	return c.ImportBackupBytes(data)
}

// ImportBackupBytes validates and restores a .zip backup archive, then reconciles live state.
func (c *AppController) ImportBackupBytes(zipBytes []byte) (BackupImportSummary, error) {
	oldWidgets := c.store.Widgets()
	summary, err := ImportBackupZip(c.store, zipBytes)
	if err != nil {
		return summary, err
	}
	c.keychain.Reload()
	newWidgets := c.store.Widgets()
	c.reconcileWidgetsAfterBulkChange(oldWidgets, newWidgets)

	cfg := c.store.GetSettings()
	if c.host != nil {
		c.host.ApplyTheme(cfg.Theme)
		if hkErr := c.host.UpdatePeekHotkey(cfg.PeekHotkey); hkErr != nil {
			c.AppendLog("", "system", "warn", hkErr.Error())
		}
	}
	c.AppendLog("", "system", "info", fmt.Sprintf("Restored backup (%d scripts, %d widgets, %d profiles)", summary.Scripts, summary.Widgets, summary.Profiles))
	c.broadcast(SSEEvent{Type: "state"})
	return summary, nil
}

func (c *AppController) reconcileWidgetsAfterBulkChange(oldWidgets, newWidgets []WidgetConfig) {
	newSet := make(map[string]struct{}, len(newWidgets))
	for _, nw := range newWidgets {
		newSet[nw.ID] = struct{}{}
	}
	for _, ow := range oldWidgets {
		c.scheduler.RemovePrefix(ow.ID)
		if _, keep := newSet[ow.ID]; !keep {
			if c.host != nil {
				c.host.RemoveWidget(ow.ID)
			}
			c.mu.Lock()
			delete(c.statuses, ow.ID)
			c.mu.Unlock()
		}
	}
	cfg := c.store.GetSettings()
	for _, nw := range newWidgets {
		if c.host != nil {
			c.host.SyncWidget(nw)
		}
		if nw.Visible && !cfg.AllWidgetsHidden {
			c.TriggerRefresh(nw.ID)
		} else {
			c.scheduler.RemovePrefix(nw.ID)
		}
	}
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
			c.scheduler.RemovePrefix(w.ID)
		}
	}
}

// SaveScriptAndNotify saves a script and refreshes any widgets or stack cards currently using it.
func (c *AppController) SaveScriptAndNotify(name, content string) (string, error) {
	savedName, err := c.store.SaveScript(name, content)
	if err != nil {
		return "", err
	}
	c.mu.Lock()
	c.recentSaves[strings.ToLower(savedName)] = time.Now()
	c.mu.Unlock()
	c.refreshWidgetsForScripts([]string{savedName})
	c.broadcast(SSEEvent{Type: "state"})
	return savedName, nil
}

// OnExternalScriptsChanged reacts to edits made to scripts/ outside Scripted Manager.
func (c *AppController) OnExternalScriptsChanged(changedNames []string) {
	now := time.Now()
	var external []string
	c.mu.Lock()
	for _, n := range changedNames {
		key := strings.ToLower(filepath.Base(n))
		if t, ok := c.recentSaves[key]; ok && now.Sub(t) < 1500*time.Millisecond {
			continue
		}
		external = append(external, n)
	}
	c.mu.Unlock()
	if len(external) == 0 {
		return
	}
	c.refreshWidgetsForScripts(external)
	c.AppendLog("", "system", "info", fmt.Sprintf("Reloaded script(s) changed on disk: %s", strings.Join(external, ", ")))
	c.broadcast(SSEEvent{Type: "state"})
}

func (c *AppController) refreshWidgetsForScripts(names []string) {
	changedSet := make(map[string]struct{}, len(names))
	modBases := make([]string, 0, len(names))
	for _, n := range names {
		base := strings.ToLower(filepath.Base(n))
		changedSet[base] = struct{}{}
		modBases = append(modBases, strings.TrimSuffix(base, ".js"))
	}

	scriptCache := make(map[string]string)
	importsChanged := func(scriptName string) bool {
		low := strings.ToLower(filepath.Base(scriptName))
		if _, direct := changedSet[low]; direct {
			return true
		}
		src, ok := scriptCache[low]
		if !ok {
			src, _ = c.store.ReadScript(scriptName)
			scriptCache[low] = src
		}
		if src == "" || !strings.Contains(src, "importModule") {
			return false
		}
		lowSrc := strings.ToLower(src)
		for _, mod := range modBases {
			if mod != "" && strings.Contains(lowSrc, mod) {
				return true
			}
		}
		return false
	}

	for _, w := range c.store.Widgets() {
		if w.IsStack() {
			for _, it := range w.Stack.EnabledItems() {
				if importsChanged(it.ScriptName) {
					c.TriggerCardRefresh(w.ID, it.ID)
				}
			}
		} else if importsChanged(w.ScriptName) {
			c.TriggerRefresh(w.ID)
		}
	}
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
