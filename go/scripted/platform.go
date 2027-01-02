package main

// PlatformHost abstracts OS-specific windowing, system tray, file dialogs,
// shell launches, and auto-start integration.
//
// Phase 1 implements this on Windows via Win32 + WebView2 (host_windows.go).
// Phase 2 can add Linux (GTK/WebKitGTK) and macOS (Cocoa/WKWebView) backends
// without modifying core storage, scheduling, HTTP proxying, or web UI code.
type PlatformHost interface {
	// Run starts the OS event loop and blocks until Quit is called.
	Run(startMinimized bool) error
	// Quit cleanly tears down all windows, tray icon, and exits the event loop.
	Quit()

	// ShowManager opens and focuses the Manager window (optionally focusing a specific view/widget).
	ShowManager(focusWidgetID string, openAdd bool)
	// HideManager hides the Manager window to the system tray.
	HideManager()
	// PushManagerState notifies the Manager UI to refresh its state.
	PushManagerState()

	// SyncWidget creates, updates, shows, or hides the native borderless window for w.
	SyncWidget(w WidgetConfig)
	// RemoveWidget destroys the native window for the given widget ID.
	RemoveWidget(id string)
	// RefreshWidget triggers script re-execution in the widget's WebView.
	RefreshWidget(id string)
	// SendWidgetMessage delivers a host message string to the widget's WebView.
	SendWidgetMessage(id, msg string)
	// FocusWidget briefly highlights / brings attention to a widget window.
	FocusWidget(id string)
	// CenterWidget moves a widget onto the active virtual desktop and centers it on the active monitor.
	CenterWidget(id string, x, y int)
	// StartWidgetDrag initiates native OS window dragging for the widget.
	StartWidgetDrag(id string)
	// StartWidgetResize initiates native OS window resizing on the given edge ("n","s","e","w","ne","nw","se","sw").
	StartWidgetResize(id string, edge string)
	// ShowWidgetContextMenu displays the native right-click menu for a widget.
	ShowWidgetContextMenu(id string)

	// OpenScriptFileDialog prompts the user to select one or more .js files to import.
	OpenScriptFileDialog() ([]string, bool)
	// OpenURL launches a URL in the user's default web browser.
	OpenURL(rawURL string) error
	// RunCommand executes a user-configured program/command.
	RunCommand(command string, args string) error
	// RevealInFileManager opens the OS file manager to the given directory or file.
	RevealInFileManager(path string) error
	// SetAutoStart toggles OS login auto-start (HKCU Run on Windows).
	SetAutoStart(enabled bool) error
	// ApplyTheme updates native window frame theming (dark/light titlebar).
	ApplyTheme(theme string)
	// IsSystemDark reports whether the OS is currently in dark mode.
	IsSystemDark() bool
	// ScreenMetrics returns primary screen width, height, and DPI scale factor.
	ScreenMetrics() (width int, height int, scale float64)
	// ActiveWorkArea returns (left, top, width, height) of the active monitor's work area.
	ActiveWorkArea() (left, top, width, height int)
	// CurrentDesktopID returns the active OS Virtual Desktop GUID (empty if unsupported).
	CurrentDesktopID() string
	// VirtualDesktops returns all currently existing OS Virtual Desktops.
	VirtualDesktops() []VirtualDesktopInfo

	// TogglePeek toggles the global Widget Peek overlay on the current Virtual Desktop.
	TogglePeek()
	// IsPeekActive reports whether Widget Peek overlay is currently active.
	IsPeekActive() bool
	// UpdatePeekHotkey registers or clears the global OS hotkey for Widget Peek.
	UpdatePeekHotkey(spec string) error

	// SaveBackupFileDialog prompts the user for a .zip destination to save a backup archive.
	SaveBackupFileDialog(defaultName string) (string, bool)
	// OpenBackupFileDialog prompts the user to select a .zip backup archive to restore.
	OpenBackupFileDialog() (string, bool)
	// ShowNotification displays a native OS toast/balloon notification associated with a widget or system event.
	ShowNotification(title, body, openURL, widgetID string)
}
