package main

// PlatformHost abstracts OS-specific windowing and native frame theming.
// Phase 1 implements Windows via Win32 + Edge WebView2 (host_windows.go).
// Phase 2 can add Linux (purego GTK3 + WebKit2GTK) without changing core logic or UI.
type PlatformHost interface {
	Run() error
	Quit()
	SetWindowTitle(title string)
	ApplyTheme(theme string)
	IsSystemDark() bool
}
