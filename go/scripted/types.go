package main

import (
	"crypto/rand"
	"encoding/hex"
	"time"
)

// SizeFormatSpec describes a canonical Scriptable widget family size.
type SizeFormatSpec struct {
	ID           string `json:"id"`
	Label        string `json:"label"`
	ShortLabel   string `json:"shortLabel"`
	Width        int    `json:"width"`
	Height       int    `json:"height"`
	CornerRadius int    `json:"cornerRadius"`
	DefaultPad   bool   `json:"defaultPad"`
}

// SizeFormats lists all supported Scriptable widget size formats in UI order.
var SizeFormats = []SizeFormatSpec{
	{ID: "small", Label: "Small", ShortLabel: "S", Width: 169, Height: 169, CornerRadius: 22},
	{ID: "medium", Label: "Medium", ShortLabel: "M", Width: 360, Height: 169, CornerRadius: 22},
	{ID: "large", Label: "Large", ShortLabel: "L", Width: 360, Height: 379, CornerRadius: 22},
	{ID: "extraLarge", Label: "XL Horizontal", ShortLabel: "XL-H", Width: 716, Height: 346, CornerRadius: 22, DefaultPad: true},
	{ID: "extraLargePortrait", Label: "XL Vertical", ShortLabel: "XL-V", Width: 360, Height: 580, CornerRadius: 22},
	{ID: "accessoryRectangular", Label: "Lock Screen Rect", ShortLabel: "Lock R", Width: 172, Height: 76, CornerRadius: 14},
	{ID: "accessoryCircular", Label: "Lock Screen Circle", ShortLabel: "Lock C", Width: 76, Height: 76, CornerRadius: 38},
	{ID: "accessoryInline", Label: "Lock Screen Inline", ShortLabel: "Lock I", Width: 240, Height: 28, CornerRadius: 10},
}

// LookupSizeFormat returns the canonical SizeFormatSpec for id, falling back to medium.
func LookupSizeFormat(id string) SizeFormatSpec {
	for _, spec := range SizeFormats {
		if spec.ID == id {
			return spec
		}
	}
	return SizeFormats[1] // medium
}

// ClickAction configures what happens when a user clicks a desktop widget.
type ClickAction struct {
	Type            string `json:"type"`            // "none" | "refresh" | "url" | "command" | "manager"
	URL             string `json:"url"`             // URL to open when Type == "url"
	PreferScriptURL bool   `json:"preferScriptUrl"` // prefer widget.url or element.url if set
	Command         string `json:"command"`         // executable/command when Type == "command"
	Args            string `json:"args"`            // optional arguments when Type == "command"
}

// StackItem defines a single script card inside a Smart Stack widget.
type StackItem struct {
	ID              string      `json:"id"`
	Label           string      `json:"label"`
	ScriptName      string      `json:"scriptName"`
	WidgetParameter string      `json:"widgetParameter"`
	ClickAction     ClickAction `json:"clickAction"`
	RefreshMode     string      `json:"refreshMode"`    // "auto" | "interval" | "manual"
	RefreshSeconds  int         `json:"refreshSeconds"` // fallback or interval seconds
	Enabled         bool        `json:"enabled"`
	ScheduleStart   string      `json:"scheduleStart,omitempty"` // optional "HH:MM"
	ScheduleEnd     string      `json:"scheduleEnd,omitempty"`   // optional "HH:MM"
}

// StackConfig configures Smart Stack cards, rotation, and swipe behavior.
type StackConfig struct {
	Items                   []StackItem `json:"items"`
	ActiveIndex             int         `json:"activeIndex"`
	Direction               string      `json:"direction"`               // "vertical" | "horizontal"
	RotationMode            string      `json:"rotationMode"`            // "manual" | "interval" | "smart"
	RotateSeconds           int         `json:"rotateSeconds"`           // >= 5
	PauseOnHover            bool        `json:"pauseOnHover"`
	PauseAfterManualSeconds int         `json:"pauseAfterManualSeconds"` // >= 0
	WrapAround              bool        `json:"wrapAround"`
	IndicatorStyle          string      `json:"indicatorStyle"` // "auto" | "always" | "never"
	WheelScroll             bool        `json:"wheelScroll"`
	Paused                  bool        `json:"paused"`
}

// DefaultStackConfig returns sensible defaults for a newly promoted Smart Stack.
func DefaultStackConfig() StackConfig {
	return StackConfig{
		Direction:               "vertical",
		RotationMode:            "manual",
		RotateSeconds:           30,
		PauseOnHover:            true,
		PauseAfterManualSeconds: 60,
		WrapAround:              true,
		IndicatorStyle:          "auto",
		WheelScroll:             true,
	}
}

// WidgetConfig holds persistent configuration and window geometry for a desktop widget.
type WidgetConfig struct {
	ID              string       `json:"id"`
	Name            string       `json:"name"`
	ScriptName      string       `json:"scriptName"`
	SizeFormat      string       `json:"sizeFormat"`
	WidgetParameter string       `json:"widgetParameter"` // exposed as args.widgetParameter
	ClickAction     ClickAction  `json:"clickAction"`
	RefreshMode     string       `json:"refreshMode"`    // "auto" | "interval" | "manual"
	RefreshSeconds  int          `json:"refreshSeconds"` // fallback or interval seconds
	X               int          `json:"x"`
	Y               int          `json:"y"`
	HasPosition     bool         `json:"hasPosition"`
	Width           int          `json:"width"`
	Height          int          `json:"height"`
	LockAspectRatio bool         `json:"lockAspectRatio"`
	Locked          bool         `json:"locked"`
	Visible         bool         `json:"visible"`
	ZOrder          string       `json:"zOrder"`      // "desktop" | "normal" | "topmost"
	DesktopID       string       `json:"desktopId"`   // Windows Virtual Desktop GUID (empty = active)
	AllDesktops     bool         `json:"allDesktops"` // pin widget across all Virtual Desktops (default false)
	ClickThrough    bool         `json:"clickThrough"` // pass mouse clicks through to desktop/windows behind (Ghost mode)
	Opacity         float64      `json:"opacity"`     // 0.30..1.00
	CornerStyle     string       `json:"cornerStyle"` // "auto" | "compact" | "square"
	Stack           *StackConfig `json:"stack,omitempty"`
	Created         time.Time    `json:"created"`
	Modified        time.Time    `json:"modified"`
}

// IsStack reports whether the widget is configured as a multi-card Smart Stack.
func (w WidgetConfig) IsStack() bool {
	return w.Stack != nil && len(w.Stack.Items) > 0
}

// EffectiveItems returns the stack's cards, or a synthesized single card for normal widgets.
func (w WidgetConfig) EffectiveItems() []StackItem {
	if w.IsStack() {
		out := make([]StackItem, len(w.Stack.Items))
		copy(out, w.Stack.Items)
		return out
	}
	return []StackItem{{
		ID:              "primary",
		Label:           w.Name,
		ScriptName:      w.ScriptName,
		WidgetParameter: w.WidgetParameter,
		ClickAction:     w.ClickAction,
		RefreshMode:     w.RefreshMode,
		RefreshSeconds:  w.RefreshSeconds,
		Enabled:         true,
	}}
}

// EnabledItems returns only enabled StackItems inside s.
func (s *StackConfig) EnabledItems() []StackItem {
	if s == nil {
		return nil
	}
	out := make([]StackItem, 0, len(s.Items))
	for _, it := range s.Items {
		if it.Enabled {
			out = append(out, it)
		}
	}
	return out
}

// ActiveItem returns the currently active enabled StackItem (falling back cleanly to item 0 or primary).
func (w WidgetConfig) ActiveItem() StackItem {
	if !w.IsStack() {
		return w.EffectiveItems()[0]
	}
	enabled := w.Stack.EnabledItems()
	if len(enabled) > 0 {
		idx := w.Stack.ActiveIndex
		if idx < 0 || idx >= len(enabled) {
			idx = 0
		}
		return enabled[idx]
	}
	return w.Stack.Items[0]
}

// NormalizeWidget ensures a WidgetConfig has valid defaults and bounds.
func NormalizeWidget(w WidgetConfig) WidgetConfig {
	spec := LookupSizeFormat(w.SizeFormat)
	w.SizeFormat = spec.ID
	if w.Width <= 0 || w.Height <= 0 {
		w.Width = spec.Width
		w.Height = spec.Height
	}
	if w.ClickAction.Type == "" {
		w.ClickAction.Type = "refresh"
	}
	if w.RefreshMode != "auto" && w.RefreshMode != "interval" && w.RefreshMode != "manual" {
		w.RefreshMode = "auto"
	}
	if w.RefreshSeconds <= 0 {
		w.RefreshSeconds = 600
	}
	if w.ZOrder != "desktop" && w.ZOrder != "normal" && w.ZOrder != "topmost" {
		w.ZOrder = "desktop"
	}
	if w.Opacity <= 0 {
		w.Opacity = 1.0
	}
	if w.Opacity < 0.3 {
		w.Opacity = 0.3
	}
	if w.Opacity > 1.0 {
		w.Opacity = 1.0
	}
	if w.CornerStyle != "auto" && w.CornerStyle != "compact" && w.CornerStyle != "square" {
		w.CornerStyle = "auto"
	}
	if w.Stack != nil {
		if len(w.Stack.Items) == 0 {
			w.Stack = nil
		} else {
			sc := *w.Stack
			items := make([]StackItem, len(sc.Items))
			for i, it := range sc.Items {
				if it.ID == "" {
					it.ID = newID()
				}
				if it.ClickAction.Type == "" {
					it.ClickAction.Type = "refresh"
				}
				if it.RefreshMode != "auto" && it.RefreshMode != "interval" && it.RefreshMode != "manual" {
					it.RefreshMode = "auto"
				}
				if it.RefreshSeconds <= 0 {
					it.RefreshSeconds = 600
				}
				items[i] = it
			}
			sc.Items = items
			if sc.Direction != "vertical" && sc.Direction != "horizontal" {
				sc.Direction = "vertical"
			}
			if sc.RotationMode != "manual" && sc.RotationMode != "interval" && sc.RotationMode != "smart" {
				sc.RotationMode = "manual"
			}
			if sc.RotateSeconds < 5 {
				if sc.RotateSeconds <= 0 {
					sc.RotateSeconds = 30
				} else {
					sc.RotateSeconds = 5
				}
			}
			if sc.PauseAfterManualSeconds < 0 {
				sc.PauseAfterManualSeconds = 60
			}
			if sc.IndicatorStyle != "auto" && sc.IndicatorStyle != "always" && sc.IndicatorStyle != "never" {
				sc.IndicatorStyle = "auto"
			}
			enabledCount := len(sc.EnabledItems())
			if enabledCount == 0 {
				sc.ActiveIndex = 0
			} else if sc.ActiveIndex < 0 {
				sc.ActiveIndex = 0
			} else if sc.ActiveIndex >= enabledCount {
				sc.ActiveIndex = enabledCount - 1
			}
			w.Stack = &sc
			if w.ScriptName == "" {
				w.ScriptName = sc.Items[0].ScriptName
			}
		}
	}
	return w
}

// EffectiveCornerRadius returns the corner radius in logical pixels for the widget.
func (w WidgetConfig) EffectiveCornerRadius() int {
	spec := LookupSizeFormat(w.SizeFormat)
	switch w.CornerStyle {
	case "square":
		return 0
	case "compact":
		r := spec.CornerRadius / 2
		if r < 6 {
			r = 6
		}
		return r
	default:
		scale := float64(w.Width) / float64(spec.Width)
		if scale <= 0 {
			scale = 1
		}
		r := int(float64(spec.CornerRadius)*scale + 0.5)
		if r < 6 {
			r = 6
		}
		return r
	}
}

// EffectiveIsPad returns whether Device.isPad() should return true for this widget
// (true for XL Horizontal wide layout, false for XL Vertical and other iPhone layouts).
func (w WidgetConfig) EffectiveIsPad() bool {
	return LookupSizeFormat(w.SizeFormat).DefaultPad
}

// CardRuntimeStatus tracks live execution state for an individual card in a Smart Stack.
type CardRuntimeStatus struct {
	ItemID         string     `json:"itemId"`
	State          string     `json:"state"` // "idle" | "loading" | "ok" | "error"
	LastRun        *time.Time `json:"lastRun,omitempty"`
	NextRefresh    *time.Time `json:"nextRefresh,omitempty"`
	LastError      string     `json:"lastError,omitempty"`
	LastDurationMs int64      `json:"lastDurationMs"`
	ScriptURL      string     `json:"scriptUrl,omitempty"`
	Relevance      float64    `json:"relevance,omitempty"`
}

// WidgetRuntimeStatus tracks live execution state for a widget.
type WidgetRuntimeStatus struct {
	WidgetID       string                       `json:"widgetId"`
	State          string                       `json:"state"` // "idle" | "loading" | "ok" | "error"
	LastRun        *time.Time                   `json:"lastRun,omitempty"`
	NextRefresh    *time.Time                   `json:"nextRefresh,omitempty"`
	RefreshAfter   *time.Time                   `json:"refreshAfter,omitempty"`
	LastError      string                       `json:"lastError,omitempty"`
	LastDurationMs int64                        `json:"lastDurationMs"`
	ScriptURL      string                       `json:"scriptUrl,omitempty"`
	CardStatuses   map[string]CardRuntimeStatus `json:"cardStatuses,omitempty"`
}

// ScriptInfo summarizes a Scriptable JS script in the library.
type ScriptInfo struct {
	Name        string    `json:"name"`
	Size        int64     `json:"size"`
	Modified    time.Time `json:"modified"`
	Description string    `json:"description,omitempty"`
}

// LogEntry records a console log or error emitted by a widget or system event.
type LogEntry struct {
	ID       string    `json:"id"`
	Time     time.Time `json:"time"`
	WidgetID string    `json:"widgetId,omitempty"`
	Source   string    `json:"source"` // widget name or "system"
	Level    string    `json:"level"`  // "info" | "warn" | "error"
	Message  string    `json:"message"`
}

// LayoutProfile stores a named snapshot of desktop widgets and stacks.
type LayoutProfile struct {
	ID      string         `json:"id"`
	Name    string         `json:"name"`
	Widgets []WidgetConfig `json:"widgets"`
	Updated time.Time      `json:"updated"`
}

// Settings stores global user preferences in settings.json.
type Settings struct {
	Theme                 string `json:"theme"`                 // "dark" | "light" | "system"
	StartWithWindows      bool   `json:"startWithWindows"`      // HKCU Run entry
	StartMinimized        bool   `json:"startMinimized"`        // start directly in system tray
	SnapGrid              int    `json:"snapGrid"`              // 0, 8, or 16
	MagneticSnap          bool   `json:"magneticSnap"`          // snap edges to siblings & monitor margins
	PeekHotkey            string `json:"peekHotkey"`            // global hotkey (e.g. "Ctrl+Alt+W", "" = disabled)
	PeekHotkeySet         bool   `json:"peekHotkeySet,omitempty"`
	AutoCheckUpdates      bool   `json:"autoCheckUpdates"`      // daily passive update check in background
	AutoCheckUpdatesSet   bool   `json:"autoCheckUpdatesSet,omitempty"`
	ScriptTimeoutSeconds  int    `json:"scriptTimeoutSeconds,omitempty"` // per-run script execution timeout (default 45s)
	DefaultRefreshSeconds int    `json:"defaultRefreshSeconds"` // default 600
	AllWidgetsHidden      bool   `json:"allWidgetsHidden"`
	AllWidgetsLocked      bool   `json:"allWidgetsLocked"`
	ActiveProfile         string `json:"activeProfile,omitempty"`
}

// DefaultSettings returns out-of-the-box Settings.
func DefaultSettings() Settings {
	return Settings{
		Theme:                 "dark",
		MagneticSnap:          true,
		PeekHotkey:            "Ctrl+Alt+W",
		PeekHotkeySet:         true,
		AutoCheckUpdates:      true,
		AutoCheckUpdatesSet:   true,
		ScriptTimeoutSeconds:  45,
		StartWithWindows:      false,
		StartMinimized:        false,
		SnapGrid:              0,
		DefaultRefreshSeconds: 600,
	}
}

// VirtualDesktopInfo describes an active Windows Virtual Desktop.
type VirtualDesktopInfo struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Active bool   `json:"active"`
}

// AppSnapshot is the full state payload pushed to the Manager UI.
type AppSnapshot struct {
	Widgets         []WidgetConfig                 `json:"widgets"`
	Statuses        map[string]WidgetRuntimeStatus `json:"statuses"`
	Scripts         []ScriptInfo                   `json:"scripts"`
	Settings        Settings                       `json:"settings"`
	Logs            []LogEntry                     `json:"logs"`
	SizeFormats     []SizeFormatSpec               `json:"sizeFormats"`
	VirtualDesktops []VirtualDesktopInfo           `json:"virtualDesktops,omitempty"`
	Profiles        []LayoutProfile                `json:"profiles"`
	PeekActive      bool                           `json:"peekActive"`
	StorageDir      string                         `json:"storageDir"`
	ScriptsDir      string                         `json:"scriptsDir"`
	SystemDark      bool                           `json:"systemDark"`
	AppVersion      string                         `json:"appVersion"`
	BuildCommit     string                         `json:"buildCommit"`
	BuildTime       string                         `json:"buildTime"`
	BuildArch       string                         `json:"buildArch"`
	UpdateInfo      *UpdateCheckResult             `json:"updateInfo,omitempty"`
}

var (
	appVersion  = "1.3.0"
	buildCommit = "dev"
	buildTime   = ""
)

func newID() string {
	var b [8]byte
	_, _ = rand.Read(b[:])
	return hex.EncodeToString(b[:])
}
