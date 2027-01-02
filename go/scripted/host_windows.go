//go:build windows

package main

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"github.com/jchv/go-webview2/pkg/edge"
)

type winHost struct {
	hInst      uintptr
	mainThread uint32
	wvDataDir  string
	iconBig    uintptr
	iconSmall  uintptr

	msgHwnd          uintptr
	wmTaskbarCreated uintptr
	trayRestoreGen   uint64
	tray             trayIcon

	mgrHwnd           uintptr
	mgrChromium       *edge.Chromium
	mgrVisible        bool
	mgrSuspended      bool
	lastSystemDark    bool
	lastNotifURL      string
	lastNotifWidgetID string

	widgets      map[string]*widgetWindow
	curDesktopID string

	peekActive    atomic.Bool
	peekHotkeyReg bool
	peekEscReg    bool

	ctrl   *AppController
	server *LocalServer

	dispMu    sync.Mutex
	dispatchQ []func()
	quitting  bool

	trimMu    sync.Mutex
	trimTimer *time.Timer
}

var (
	activeWinHost *winHost
	msgWndProcCb  uintptr
	mgrWndProcCb  uintptr
)

func runPlatform(startMinimized bool, customDataDir string) error {
	runtime.LockOSThread()
	// WebView2 requires STA COM on the Win32 UI thread (COINIT_APARTMENTTHREADED = 0x2).
	_, _, _ = procCoInitializeEx.Call(0, 0x2)
	defer procCoUninitialize.Call()
	enablePerMonitorDPI()

	// Single-instance check: if Scripted is already running, surface its Manager and exit.
	mutexName := utf16Ptr("Local\\ScriptedDesktopWidgetsMutex")
	mutexHandle, _, lastErr := procCreateMutexW.Call(0, 0, uintptr(unsafe.Pointer(mutexName)))
	runtime.KeepAlive(mutexName)
	if mutexHandle != 0 {
		defer procCloseHandle.Call(mutexHandle)
		if errno, ok := lastErr.(syscall.Errno); ok && errno == errorAlreadyExists {
			cls := utf16Ptr("ScriptedMsgHost")
			existing, _, _ := procFindWindowW.Call(uintptr(unsafe.Pointer(cls)), 0)
			runtime.KeepAlive(cls)
			if existing != 0 {
				_, _, _ = procPostMessageW.Call(existing, wmAppShowManager, 0, 0)
			}
			return nil
		}
	}

	store, err := NewStore(customDataDir)
	if err != nil {
		return err
	}

	ctrl := NewAppController(store)
	srv, err := StartLocalServer(ctrl)
	if err != nil {
		return fmt.Errorf("start local server: %w", err)
	}
	defer srv.Close()

	wvDataDir := filepath.Join(os.Getenv("APPDATA"), "Scripted", "webview2")
	_ = os.MkdirAll(wvDataDir, 0o755)
	configureWebView2Environment()

	hInst, _, _ := procGetModuleHandleW.Call(0)
	tid, _, _ := procGetCurrentThreadID.Call()

	host := &winHost{
		hInst:      hInst,
		mainThread: uint32(tid),
		wvDataDir:  wvDataDir,
		iconBig:    loadAppIcon(hInst, iconBig),
		iconSmall:  loadAppIcon(hInst, iconSmall),
		widgets:    make(map[string]*widgetWindow),
		ctrl:       ctrl,
		server:     srv,
	}
	activeWinHost = host
	ctrl.SetHost(host)

	cfg := store.GetSettings()
	// Show the Manager window on launch only when no widgets are configured yet.
	// Once at least one widget is configured, future launches run silently in the tray
	// and spawn the enabled desktop widgets directly.
	if cfg.StartMinimized || len(store.Widgets()) > 0 {
		startMinimized = true
	}

	ctrl.Start()
	defer ctrl.Stop()

	return host.Run(startMinimized)
}

func configureWebView2Environment() {
	// Scripted only ever renders trusted first-party localhost UI/widgets (never untrusted third-party sites),
	// so we consolidate all widget & Manager views into a single shared renderer process, fold utility/GPU
	// services in-process, cap unnecessary disk caches (all UI assets are served from Go's in-memory embed.FS),
	// and disable unused browser background subsystems.
	flags := strings.Join([]string{
		"--renderer-process-limit=1",
		"--process-per-site",
		"--disable-site-isolation-trials",
		"--in-process-gpu",
		"--enable-features=NetworkServiceInProcess,NetworkServiceInProcess2",
		"--disable-features=StorageServiceOutOfProcess,AudioServiceOutOfProcess,SpareRendererForSitePerProcess,BackForwardCache,Translate,OptimizationHints,MediaRouter,DialMediaRouteProvider,CalculateNativeWinOcclusion,msSmartScreenProtection,msEdgeTower,msHubApps,RendererCodeIntegrity",
		"--disable-gpu-shader-disk-cache",
		"--gpu-program-cache-size-kb=512",
		"--disk-cache-size=1048576",
		"--media-cache-size=1048576",
		"--disable-background-networking",
		"--disable-component-update",
		"--disable-domain-reliability",
		"--disable-breakpad",
		"--disable-crash-reporter",
		"--disable-extensions",
		"--disable-speech-api",
		"--disable-sync",
		"--metrics-recording-only",
		"--no-default-browser-check",
		"--no-first-run",
		"--no-pings",
		"--js-flags=--optimize-for-size,--max-semi-space-size=2",
	}, " ")
	if existing := strings.TrimSpace(os.Getenv("WEBVIEW2_ADDITIONAL_BROWSER_ARGUMENTS")); existing != "" {
		if !strings.Contains(existing, "--renderer-process-limit") {
			_ = os.Setenv("WEBVIEW2_ADDITIONAL_BROWSER_ARGUMENTS", existing+" "+flags)
		}
		return
	}
	_ = os.Setenv("WEBVIEW2_ADDITIONAL_BROWSER_ARGUMENTS", flags)
}

func (h *winHost) Run(startMinimized bool) error {
	if err := h.createMessageWindow(); err != nil {
		return err
	}
	if !h.tray.init(h.msgHwnd, h.iconSmall, "Scripted — Desktop Scriptable Widgets") {
		h.ensureTrayIconUI("System tray icon registered after shell startup")
	}
	defer h.tray.remove()

	h.curDesktopID = getCurrentVirtualDesktopID()
	h.lastSystemDark = isWindowsDarkMode()
	stopVD := startVirtualDesktopWatcher(func(newDesktopID string) {
		h.dispatchUI(func() {
			h.onVirtualDesktopChanged(newDesktopID)
		})
	})
	defer stopVD()

	if !startMinimized {
		if err := h.ensureManagerWindow("", false); err != nil {
			return err
		}
	}

	if cfg0 := h.ctrl.store.GetSettings(); cfg0.PeekHotkey != "" {
		if err := h.applyPeekHotkeyUI(cfg0.PeekHotkey); err != nil {
			h.ctrl.AppendLog("", "system", "warn", err.Error())
		}
	}

	// Migrate any legacy/deleted-desktop widgets to the active Virtual Desktop, then sync all widgets.
	existingDesktops := listVirtualDesktops()
	cfg := h.ctrl.store.GetSettings()
	for _, w := range h.ctrl.store.Widgets() {
		if !w.AllDesktops && h.curDesktopID != "" {
			if w.DesktopID == "" || (len(existingDesktops) > 0 && !desktopIDExists(w.DesktopID, existingDesktops)) {
				w.DesktopID = h.curDesktopID
				_ = h.ctrl.store.UpdateWidgetDesktopID(w.ID, h.curDesktopID)
			}
		}
		if !cfg.AllWidgetsHidden && w.Visible {
			h.createOrUpdateWidgetUI(w)
		}
	}
	h.scheduleMemoryTrim(10 * time.Second)

	h.messageLoop()
	h.cleanupAll()
	return nil
}

func (h *winHost) createMessageWindow() error {
	if msgWndProcCb == 0 {
		msgWndProcCb = syscall.NewCallback(msgWndProc)
	}
	className := utf16Ptr("ScriptedMsgHost")
	wc := wndClassExW{
		CbSize:        uint32(unsafe.Sizeof(wndClassExW{})),
		LpfnWndProc:   msgWndProcCb,
		HInstance:     h.hInst,
		LpszClassName: className,
	}
	_, _, _ = procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))
	runtime.KeepAlive(&wc)

	hwnd, _, err := procCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(className)),
		0,
		0,
		0, 0, 0, 0,
		0, 0, h.hInst, 0,
	)
	runtime.KeepAlive(className)
	if hwnd == 0 {
		return fmt.Errorf("create message window: %w", err)
	}
	h.msgHwnd = hwnd
	h.wmTaskbarCreated = registerWindowMessage("TaskbarCreated")
	if h.wmTaskbarCreated != 0 && procChangeWindowMessageFilterEx.Find() == nil {
		_, _, _ = procChangeWindowMessageFilterEx.Call(hwnd, h.wmTaskbarCreated, msgfltAllow, 0)
	}
	return nil
}

func (h *winHost) ensureTrayIconUI(reason string) {
	h.trayRestoreGen++
	gen := h.trayRestoreGen
	if h.tray.restore() {
		if reason != "" {
			h.ctrl.AppendLog("", "system", "info", reason)
		}
		return
	}
	go func(gen uint64, reason string) {
		delays := []time.Duration{
			500 * time.Millisecond,
			1500 * time.Millisecond,
			3 * time.Second,
			5 * time.Second,
		}
		for _, d := range delays {
			time.Sleep(d)
			done := make(chan bool, 1)
			h.dispatchUI(func() {
				if h.quitting || h.trayRestoreGen != gen || h.tray.added {
					done <- true
					return
				}
				if h.tray.restore() {
					if reason != "" {
						h.ctrl.AppendLog("", "system", "info", reason)
					}
					done <- true
					return
				}
				done <- false
			})
			select {
			case stop := <-done:
				if stop {
					return
				}
			case <-time.After(10 * time.Second):
				return
			}
		}
	}(gen, reason)
}

func (h *winHost) ensureManagerWindow(focusWidgetID string, openAdd bool) error {
	if h.mgrHwnd != 0 {
		return nil
	}
	if mgrWndProcCb == 0 {
		mgrWndProcCb = syscall.NewCallback(mgrWndProc)
	}
	cursor, _, _ := procLoadCursorW.Call(0, idcArrow)
	darkBrush, _, _ := procCreateSolidBrush.Call(0x00221611) // #111622 in BGR
	className := utf16Ptr("ScriptedManagerWindow")
	wc := wndClassExW{
		CbSize:        uint32(unsafe.Sizeof(wndClassExW{})),
		LpfnWndProc:   mgrWndProcCb,
		HInstance:     h.hInst,
		HIcon:         h.iconBig,
		HIconSm:       h.iconSmall,
		HCursor:       cursor,
		HbrBackground: darkBrush,
		LpszClassName: className,
	}
	_, _, _ = procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))
	runtime.KeepAlive(&wc)

	width, height := uint(1120), uint(740)
	screenW, _, _ := procGetSystemMetrics.Call(smCxScreen)
	screenH, _, _ := procGetSystemMetrics.Call(smCyScreen)
	posX := uint(40)
	posY := uint(40)
	if uint(screenW) > width {
		posX = (uint(screenW) - width) / 2
	}
	if uint(screenH) > height {
		posY = (uint(screenH) - height) / 2
	}

	titlePtr := utf16Ptr("Scripted — Desktop Widgets")
	hwnd, _, err := procCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(className)),
		uintptr(unsafe.Pointer(titlePtr)),
		wsOverlappedWindow,
		uintptr(posX),
		uintptr(posY),
		uintptr(width),
		uintptr(height),
		0, 0, h.hInst, 0,
	)
	runtime.KeepAlive(className)
	runtime.KeepAlive(titlePtr)
	if hwnd == 0 {
		return fmt.Errorf("CreateWindowExW manager failed: %w", err)
	}
	h.mgrHwnd = hwnd

	if h.iconBig != 0 {
		_, _, _ = procSendMessageW.Call(hwnd, wmSetIcon, iconBig, h.iconBig)
	}
	if h.iconSmall != 0 {
		_, _, _ = procSendMessageW.Call(hwnd, wmSetIcon, iconSmall, h.iconSmall)
	}

	// Apply dark titlebar and SHOW window BEFORE embedding WebView2 so the controller
	// initializes with IsVisible=true and valid client bounds.
	theme := h.ctrl.store.GetSettings().Theme
	dark := theme == "dark" || (theme == "system" && isWindowsDarkMode())
	setWindowDarkMode(hwnd, dark)

	h.mgrVisible = true
	_, _, _ = procShowWindow.Call(hwnd, swShow)
	_, _, _ = procUpdateWindow.Call(hwnd)
	_, _, _ = procSetForegroundWindow.Call(hwnd)

	// Allow drag-and-drop of .js scripts onto the Manager window frame
	if procChangeWindowMessageFilterEx.Find() == nil {
		_, _, _ = procChangeWindowMessageFilterEx.Call(hwnd, wmDropFiles, msgfltAllow, 0)
		_, _, _ = procChangeWindowMessageFilterEx.Call(hwnd, wmCopyGlobalData, msgfltAllow, 0)
	}
	_, _, _ = procDragAcceptFiles.Call(hwnd, 1)

	chromium := edge.NewChromium()
	chromium.DataPath = h.wvDataDir
	h.mgrChromium = chromium

	if !chromium.Embed(hwnd) {
		return errors.New("failed to initialize Microsoft Edge WebView2 Runtime.\n\nInstall it via PowerShell:\nwinget install Microsoft.EdgeWebView2Runtime")
	}
	if wvSettings, err := chromium.GetSettings(); err == nil && wvSettings != nil {
		_ = wvSettings.PutAreDefaultContextMenusEnabled(false)
		_ = wvSettings.PutAreDevToolsEnabled(false)
		releaseCOM(unsafe.Pointer(wvSettings))
	}

	h.applyThemeUI(theme)
	_ = chromium.Show()
	chromium.Resize()

	navURL := h.server.ManagerURL()
	if openAdd {
		navURL += "&action=add"
	} else if strings.HasPrefix(focusWidgetID, "tab:") {
		navURL += "&tab=" + url.QueryEscape(strings.TrimPrefix(focusWidgetID, "tab:"))
	} else if strings.HasPrefix(focusWidgetID, "script:") {
		navURL += "&script=" + url.QueryEscape(strings.TrimPrefix(focusWidgetID, "script:"))
	} else if focusWidgetID != "" {
		navURL += "&widget=" + url.QueryEscape(focusWidgetID)
	}
	chromium.Navigate(navURL)
	chromium.Focus()
	return nil
}

func (h *winHost) messageLoop() {
	var msg winMsg
	for {
		ret, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		if int32(ret) <= 0 {
			return
		}
		if msg.Message == wmApp {
			h.dispMu.Lock()
			q := append([]func(){}, h.dispatchQ...)
			h.dispatchQ = nil
			h.dispMu.Unlock()
			for _, fn := range q {
				fn()
			}
			continue
		}
		if msg.Message == wmQuit {
			return
		}
		_, _, _ = procTranslateMessage.Call(uintptr(unsafe.Pointer(&msg)))
		_, _, _ = procDispatchMessageW.Call(uintptr(unsafe.Pointer(&msg)))
	}
}

func (h *winHost) dispatchUI(fn func()) {
	h.dispMu.Lock()
	h.dispatchQ = append(h.dispatchQ, fn)
	h.dispMu.Unlock()
	_, _, _ = procPostThreadMessageW.Call(uintptr(h.mainThread), wmApp, 0, 0)
}

func (h *winHost) cleanupAll() {
	h.trimMu.Lock()
	if h.trimTimer != nil {
		h.trimTimer.Stop()
		h.trimTimer = nil
	}
	h.trimMu.Unlock()

	h.unregisterPeekHotkeysUI()
	for id, ww := range h.widgets {
		ww.destroy()
		delete(h.widgets, id)
	}
	h.destroyManagerUI(false)
	if h.msgHwnd != 0 {
		_, _, _ = procDestroyWindow.Call(h.msgHwnd)
		h.msgHwnd = 0
	}
}

func (h *winHost) destroyManagerUI(scheduleTrim bool) {
	h.mgrVisible = false
	h.mgrSuspended = false
	if h.mgrChromium != nil {
		_ = h.mgrChromium.Hide()
		closeChromium(h.mgrChromium)
		h.mgrChromium = nil
	}
	if h.mgrHwnd != 0 {
		hwnd := h.mgrHwnd
		h.mgrHwnd = 0
		_, _, _ = procDestroyWindow.Call(hwnd)
	}
	if scheduleTrim {
		h.scheduleMemoryTrim(1500 * time.Millisecond)
	}
}

// scheduleMemoryTrim debounces a post-burst GC + idle-connection + cold-working-set trim.
func (h *winHost) scheduleMemoryTrim(delay time.Duration) {
	if delay <= 0 {
		delay = time.Second
	}
	h.trimMu.Lock()
	if h.trimTimer != nil {
		h.trimTimer.Stop()
	}
	h.trimTimer = time.AfterFunc(delay, func() {
		if h.quitting {
			return
		}
		closeIdleProxyConnections()
		runtime.GC()
		debug.FreeOSMemory()
		if procGetCurrentProcess.Find() == nil && procK32EmptyWorkingSet.Find() == nil {
			if self, _, _ := procGetCurrentProcess.Call(); self != 0 {
				_, _, _ = procK32EmptyWorkingSet.Call(self)
			}
		}
	})
	h.trimMu.Unlock()
}

func (h *winHost) Quit() {
	h.dispatchUI(func() {
		if h.quitting {
			return
		}
		h.quitting = true
		_, _, _ = procPostQuitMessage.Call(0)
	})
}

func (h *winHost) ShowManager(focusWidgetID string, openAdd bool) {
	h.dispatchUI(func() {
		if !h.tray.added {
			h.ensureTrayIconUI("Restored system tray icon")
		}
		if h.mgrHwnd == 0 {
			if err := h.ensureManagerWindow(focusWidgetID, openAdd); err != nil {
				showFatalError("Scripted", err.Error())
			}
			return
		}
		h.mgrVisible = true
		moveWindowToActiveDesktop(h.mgrHwnd, 0)
		iconic, _, _ := procIsIconic.Call(h.mgrHwnd)
		if iconic != 0 {
			_, _, _ = procShowWindow.Call(h.mgrHwnd, swRestore)
		} else {
			_, _, _ = procShowWindow.Call(h.mgrHwnd, swShow)
		}
		_, _, _ = procSetForegroundWindow.Call(h.mgrHwnd)
		if h.mgrChromium != nil {
			if h.mgrSuspended {
				resumeWebView(h.mgrChromium)
				h.mgrSuspended = false
			}
			_ = h.mgrChromium.Show()
			h.mgrChromium.Resize()
			h.mgrChromium.Focus()
			if openAdd {
				h.mgrChromium.Eval("window.__scriptedOpenAdd && window.__scriptedOpenAdd();")
			} else if strings.HasPrefix(focusWidgetID, "tab:") {
				tabTarget := strings.TrimPrefix(focusWidgetID, "tab:")
				h.mgrChromium.Eval(fmt.Sprintf("window.__scriptedSwitchTab && window.__scriptedSwitchTab(%q);", tabTarget))
			} else if strings.HasPrefix(focusWidgetID, "script:") {
				scriptTarget := strings.TrimPrefix(focusWidgetID, "script:")
				h.mgrChromium.Eval(fmt.Sprintf("window.__scriptedFocusScript && window.__scriptedFocusScript(%q);", scriptTarget))
			} else if focusWidgetID != "" {
				h.mgrChromium.Eval(fmt.Sprintf("window.__scriptedFocusWidget && window.__scriptedFocusWidget(%q);", focusWidgetID))
			}
		}
	})
}

func (h *winHost) HideManager() {
	h.dispatchUI(func() {
		if h.mgrHwnd == 0 && h.mgrChromium == nil {
			return
		}
		// Destroy the Manager WebView2 (and its embedded Preview iframe) when closed to the tray
		// so zero Manager DOM/JS/SSE memory stays resident during background operation.
		h.destroyManagerUI(true)
	})
}

func (h *winHost) PushManagerState() {
	// Manager receives live updates via SSE /api/events; no extra Eval needed.
}

func (h *winHost) SyncWidget(w WidgetConfig) {
	h.dispatchUI(func() {
		h.createOrUpdateWidgetUI(w)
	})
}

func (h *winHost) RemoveWidget(id string) {
	h.dispatchUI(func() {
		if ww, ok := h.widgets[id]; ok {
			ww.destroy()
			delete(h.widgets, id)
		}
	})
}

func (h *winHost) RefreshWidget(id string) {
	h.dispatchUI(func() {
		if ww, ok := h.widgets[id]; ok {
			if !h.shouldShowWidgetOnCurrentDesktop(ww.cfg) {
				ww.pendingRefresh = true
				return
			}
			ww.pendingRefresh = false
			ww.triggerRefresh()
		}
	})
}

func (h *winHost) SendWidgetMessage(id, msg string) {
	h.dispatchUI(func() {
		if ww, ok := h.widgets[id]; ok {
			if !h.shouldShowWidgetOnCurrentDesktop(ww.cfg) {
				return
			}
			ww.sendWebMessage(msg)
		}
	})
}

func (h *winHost) FocusWidget(id string) {
	h.dispatchUI(func() {
		if ww, ok := h.widgets[id]; ok {
			if !h.shouldShowWidgetOnCurrentDesktop(ww.cfg) {
				return
			}
			ww.highlightPulse(5 * time.Second)
		}
	})
}

func (h *winHost) onVirtualDesktopChanged(newDesktopID string) {
	if newDesktopID == "" {
		return
	}
	if h.peekActive.Load() {
		h.setPeekUI(false)
	}
	h.curDesktopID = newDesktopID
	for _, w := range h.ctrl.store.Widgets() {
		h.createOrUpdateWidgetUI(w)
	}
	h.ctrl.broadcast(SSEEvent{Type: "state"})
}

func (h *winHost) shouldShowWidgetOnCurrentDesktop(w WidgetConfig) bool {
	if !w.Visible || h.ctrl.store.GetSettings().AllWidgetsHidden {
		return false
	}
	if w.AllDesktops || h.curDesktopID == "" || w.DesktopID == "" {
		return true
	}
	return strings.EqualFold(w.DesktopID, h.curDesktopID)
}

func (h *winHost) CurrentDesktopID() string {
	if cur := getCurrentVirtualDesktopID(); cur != "" {
		return cur
	}
	return h.curDesktopID
}

func (h *winHost) VirtualDesktops() []VirtualDesktopInfo {
	return listVirtualDesktops()
}

func (h *winHost) CenterWidget(id string, x, y int) {
	h.dispatchUI(func() {
		curDesk := getCurrentVirtualDesktopID()
		if curDesk != "" {
			h.curDesktopID = curDesk
		}
		if ww, ok := h.widgets[id]; ok {
			ww.cfg.X = x
			ww.cfg.Y = y
			ww.cfg.HasPosition = true
			ww.cfg.Visible = true
			if !ww.cfg.AllDesktops && h.curDesktopID != "" {
				ww.cfg.DesktopID = h.curDesktopID
				go func(wid, did string) { _ = h.ctrl.store.UpdateWidgetDesktopID(wid, did) }(id, h.curDesktopID)
			}
			_, _, _ = procSetWindowPos.Call(
				ww.hwnd,
				hwndTop,
				uintptr(x), uintptr(y),
				uintptr(ww.cfg.Width), uintptr(ww.cfg.Height),
				swpNoActivate|swpShowWindow,
			)
			_, _, _ = procShowWindow.Call(ww.hwnd, swShowNoActivate)
			if ww.chromium != nil {
				_ = ww.chromium.Show()
				ww.chromium.Resize()
			}
			ww.applyVisualStyle()
			ww.highlightPulse(5 * time.Second)
		}
	})
}

func (h *winHost) StartWidgetDrag(id string) {
	h.dispatchUI(func() {
		if ww, ok := h.widgets[id]; ok {
			ww.startDrag()
		}
	})
}

func (h *winHost) StartWidgetResize(id string, edge string) {
	h.dispatchUI(func() {
		if ww, ok := h.widgets[id]; ok {
			ww.startResize(edge)
		}
	})
}

func (h *winHost) ShowWidgetContextMenu(id string) {
	h.dispatchUI(func() {
		if ww, ok := h.widgets[id]; ok {
			ww.showContextMenu()
		}
	})
}

func (h *winHost) OpenScriptFileDialog() ([]string, bool) {
	return openScriptFilesDialog(h.mgrHwnd, h.ctrl.store.ScriptsDir())
}

func (h *winHost) SaveBackupFileDialog(defaultName string) (string, bool) {
	return saveBackupFileDialog(h.mgrHwnd, defaultName)
}

func (h *winHost) ShowNotification(title, body, openURL, widgetID string) {
	h.dispatchUI(func() {
		h.lastNotifURL = strings.TrimSpace(openURL)
		h.lastNotifWidgetID = widgetID
		h.tray.showNotification(title, body)
	})
}

func (h *winHost) reconcileWidgetsToMonitorsUI() {
	monitors := enumMonitorWorkAreas()
	if len(monitors) == 0 {
		return
	}
	moved := 0
	for id, ww := range h.widgets {
		if ww.hwnd == 0 {
			continue
		}
		r := RectI{X: ww.cfg.X, Y: ww.cfg.Y, W: ww.cfg.Width, H: ww.cfg.Height}
		nx, ny, changed := clampRectToMonitors(r, monitors)
		if changed {
			ww.cfg.X = nx
			ww.cfg.Y = ny
			_, _, _ = procSetWindowPos.Call(ww.hwnd, 0, uintptr(nx), uintptr(ny), 0, 0, swpNoSize|swpNoZOrder|swpNoActivate)
			go func(wid string, x, y, w, ht int) {
				h.ctrl.OnWidgetGeometryChanged(wid, x, y, w, ht)
			}(id, nx, ny, ww.cfg.Width, ww.cfg.Height)
			moved++
		}
	}
	if moved > 0 {
		h.ctrl.AppendLog("", "system", "info", fmt.Sprintf("Display layout changed; moved %d off-screen widget(s) onto active monitor", moved))
	}
}

func (h *winHost) OpenBackupFileDialog() (string, bool) {
	return openBackupFileDialog(h.mgrHwnd)
}

func (h *winHost) TogglePeek() {
	h.dispatchUI(func() {
		h.setPeekUI(!h.peekActive.Load())
	})
}

func (h *winHost) IsPeekActive() bool {
	return h.peekActive.Load()
}

func (h *winHost) UpdatePeekHotkey(spec string) error {
	done := make(chan error, 1)
	h.dispatchUI(func() {
		done <- h.applyPeekHotkeyUI(spec)
	})
	select {
	case err := <-done:
		return err
	case <-time.After(3 * time.Second):
		return errors.New("timed out updating global hotkey")
	}
}

func (h *winHost) unregisterPeekHotkeysUI() {
	if h.msgHwnd == 0 {
		return
	}
	if h.peekHotkeyReg {
		_, _, _ = procUnregisterHotKey.Call(h.msgHwnd, hotkeyIDPeek)
		h.peekHotkeyReg = false
	}
	if h.peekEscReg {
		_, _, _ = procUnregisterHotKey.Call(h.msgHwnd, hotkeyIDPeekEsc)
		h.peekEscReg = false
	}
}

func (h *winHost) applyPeekHotkeyUI(spec string) error {
	if h.msgHwnd == 0 {
		return nil
	}
	if h.peekHotkeyReg {
		_, _, _ = procUnregisterHotKey.Call(h.msgHwnd, hotkeyIDPeek)
		h.peekHotkeyReg = false
	}
	if strings.TrimSpace(spec) == "" {
		return nil
	}
	mods, vk, norm, ok := parseHotkeySpec(spec)
	if !ok {
		return fmt.Errorf("invalid peek hotkey %q", spec)
	}
	r, _, err := procRegisterHotKey.Call(h.msgHwnd, hotkeyIDPeek, uintptr(mods|hkModNoRepeat), uintptr(vk))
	if r == 0 {
		return fmt.Errorf("unable to register global hotkey %s (may be in use by another app): %w", norm, err)
	}
	h.peekHotkeyReg = true
	return nil
}

func (h *winHost) setPeekUI(active bool) {
	if h.peekActive.Load() == active {
		return
	}
	h.peekActive.Store(active)

	if active {
		if h.msgHwnd != 0 && !h.peekEscReg {
			r, _, _ := procRegisterHotKey.Call(h.msgHwnd, hotkeyIDPeekEsc, uintptr(hkModNoRepeat), uintptr(vkEscape))
			h.peekEscReg = r != 0
		}
		for _, ww := range h.widgets {
			if ww.hwnd == 0 || !h.shouldShowWidgetOnCurrentDesktop(ww.cfg) {
				continue
			}
			ww.peeked = true
			ww.applyVisualStyle()
			_, _, _ = procSetWindowPos.Call(ww.hwnd, hwndTopmost, 0, 0, 0, 0, swpNoMove|swpNoSize|swpNoActivate|swpShowWindow)
			ww.sendWebMessage("host:peek:on")
		}
	} else {
		if h.msgHwnd != 0 && h.peekEscReg {
			_, _, _ = procUnregisterHotKey.Call(h.msgHwnd, hotkeyIDPeekEsc)
			h.peekEscReg = false
		}
		for _, ww := range h.widgets {
			if ww.hwnd == 0 {
				continue
			}
			ww.peeked = false
			ww.applyVisualStyle()
			ww.sendWebMessage("host:peek:off")
		}
	}

	h.ctrl.broadcast(SSEEvent{Type: "state"})
}

func (h *winHost) OpenURL(rawURL string) error {
	return openURLWindows(rawURL)
}

func (h *winHost) RunCommand(command string, args string) error {
	return runCommandWindows(command, args)
}

func (h *winHost) RevealInFileManager(path string) error {
	return revealInExplorer(path)
}

func (h *winHost) SetAutoStart(enabled bool) error {
	return setStartWithWindows(enabled)
}

func (h *winHost) ApplyTheme(theme string) {
	h.dispatchUI(func() {
		h.applyThemeUI(theme)
	})
}

func (h *winHost) applyThemeUI(theme string) {
	dark := theme == "dark" || (theme == "system" && isWindowsDarkMode())
	setWindowDarkMode(h.mgrHwnd, dark)
	if h.mgrChromium != nil {
		if ctrl := h.mgrChromium.GetController(); ctrl != nil {
			if ctrl2 := ctrl.GetICoreWebView2Controller2(); ctrl2 != nil {
				col := edge.COREWEBVIEW2_COLOR{A: 255, R: 18, G: 22, B: 31}
				if !dark {
					col = edge.COREWEBVIEW2_COLOR{A: 255, R: 241, G: 245, B: 249}
				}
				_ = ctrl2.PutDefaultBackgroundColor(col)
				releaseCOM(unsafe.Pointer(ctrl2))
			}
		}
	}
}

func (h *winHost) IsSystemDark() bool {
	return isWindowsDarkMode()
}

func (h *winHost) ScreenMetrics() (int, int, float64) {
	sw, _, _ := procGetSystemMetrics.Call(smCxScreen)
	sh, _, _ := procGetSystemMetrics.Call(smCyScreen)
	scale := 1.0
	if procGetDpiForSystem.Find() == nil {
		dpi, _, _ := procGetDpiForSystem.Call()
		if dpi > 0 {
			scale = float64(dpi) / 96.0
		}
	}
	return int(sw), int(sh), scale
}

func (h *winHost) ActiveWorkArea() (int, int, int, int) {
	ref := uintptr(0)
	if h.mgrHwnd != 0 && h.mgrVisible {
		ref = h.mgrHwnd
	}
	return getActiveMonitorWorkArea(ref)
}

func msgWndProc(hwnd, msg, wp, lp uintptr) uintptr {
	h := activeWinHost
	if h != nil {
		if h.wmTaskbarCreated != 0 && msg == h.wmTaskbarCreated {
			h.tray.added = false
			h.ensureTrayIconUI("Explorer taskbar restarted; restored system tray icon")
			if cur := getCurrentVirtualDesktopID(); cur != "" {
				h.curDesktopID = cur
			}
			for _, w := range h.ctrl.store.Widgets() {
				h.createOrUpdateWidgetUI(w)
			}
			return 0
		}
		switch msg {
		case wmAppShowManager:
			h.ShowManager("", false)
			return 0

		case wmHotKey:
			switch wp {
			case hotkeyIDPeek:
				h.setPeekUI(!h.peekActive.Load())
			case hotkeyIDPeekEsc:
				if h.peekActive.Load() {
					h.setPeekUI(false)
				}
			}
			return 0

		case wmTrayCallback:
			switch lp {
			case wmLButtonUp, wmLButtonDblClk:
				h.ShowManager("", false)
			case ninBalloonUserClick:
				target := strings.TrimSpace(h.lastNotifURL)
				wid := h.lastNotifWidgetID
				h.lastNotifURL = ""
				h.lastNotifWidgetID = ""
				if isWidgetActionURL(target) {
					go h.ctrl.HandleScriptedAction(wid, "", target)
				} else if target != "" {
					go func(u string) { _ = openURLWindows(u) }(target)
				} else if wid != "" {
					h.ShowManager(wid, false)
				} else {
					h.ShowManager("", false)
				}
			case wmRButtonUp:
				cfg := h.ctrl.store.GetSettings()
				profiles := h.ctrl.store.Profiles()
				updateVer := h.ctrl.LatestUpdateVersion()
				cmd := showTrayMenu(hwnd, cfg.AllWidgetsHidden, cfg.AllWidgetsLocked, h.peekActive.Load(), cfg.PeekHotkey, profiles, cfg.ActiveProfile, updateVer)
				switch {
				case cmd == trayCmdUpdate:
					h.ShowManager("tab:settings", false)
				case cmd == trayCmdOpen:
					h.ShowManager("", false)
				case cmd == trayCmdAddWidget:
					h.ShowManager("", true)
				case cmd == trayCmdPeek:
					h.setPeekUI(!h.peekActive.Load())
				case cmd == trayCmdRefreshAll:
					go h.ctrl.RefreshAll()
				case cmd == trayCmdToggleHide:
					go h.ctrl.ToggleAllWidgetsHidden()
				case cmd == trayCmdToggleLock:
					go h.ctrl.ToggleAllWidgetsLocked()
				case cmd == trayCmdExit:
					h.Quit()
				case cmd >= trayCmdProfileBase && int(cmd-trayCmdProfileBase) < len(profiles):
					pid := profiles[cmd-trayCmdProfileBase].ID
					go func() {
						if err := h.ctrl.SwitchProfile(pid); err != nil {
							h.ctrl.AppendLog("", "system", "error", fmt.Sprintf("switch profile failed: %v", err))
						}
					}()
				}
			}
			return 0

		case wmDisplayChange:
			go func() {
				time.Sleep(400 * time.Millisecond)
				h.dispatchUI(func() {
					h.reconcileWidgetsToMonitorsUI()
				})
			}()
			return 0

		case wmSettingChange:
			dark := isWindowsDarkMode()
			if dark != h.lastSystemDark {
				h.lastSystemDark = dark
				theme := h.ctrl.store.GetSettings().Theme
				h.applyThemeUI(theme)
				msgStr := "host:theme:light"
				if dark {
					msgStr = "host:theme:dark"
				}
				for _, ww := range h.widgets {
					if ww.hwnd != 0 && h.shouldShowWidgetOnCurrentDesktop(ww.cfg) {
						ww.sendWebMessage(msgStr)
					}
				}
				h.ctrl.broadcast(SSEEvent{Type: "state"})
			}
			return 0

		case wmPowerBroadcast:
			if wp == pbtApmResumeAutomatic || wp == pbtApmResumeSuspend {
				go func() {
					time.Sleep(3 * time.Second)
					h.dispatchUI(func() {
						h.ensureTrayIconUI("")
					})
					h.ctrl.RefreshAll()
				}()
			}
			return 1
		}
	}
	r, _, _ := procDefWindowProcW.Call(hwnd, msg, wp, lp)
	return r
}

func mgrWndProc(hwnd, msg, wp, lp uintptr) uintptr {
	h := activeWinHost
	if h != nil && hwnd == h.mgrHwnd {
		switch msg {
		case wmMove, wmMoving:
			if h.mgrChromium != nil {
				_ = h.mgrChromium.NotifyParentWindowPositionChanged()
			}
			return 0
		case wmSize:
			if h.mgrChromium != nil {
				if wp == 1 { // SIZE_MINIMIZED
					setWebViewMemoryTarget(h.mgrChromium, true)
				} else {
					setWebViewMemoryTarget(h.mgrChromium, false)
					h.mgrChromium.Resize()
				}
			}
			return 0
		case wmActivate:
			if wp != waInactive && h.mgrChromium != nil {
				h.mgrChromium.Focus()
			}
			return 0
		case wmGetMinMaxInfo:
			mmi := (*minMaxInfo)(unsafe.Pointer(lp))
			mmi.PtMinTrackSize = winPoint{X: 860, Y: 560}
			return 0
		case wmDropFiles:
			h.handleManagerFileDrop(wp)
			return 0
		case wmClose:
			// Close button hides Manager to the system tray; widgets stay running!
			h.HideManager()
			return 0
		}
	}
	r, _, _ := procDefWindowProcW.Call(hwnd, msg, wp, lp)
	return r
}

func (h *winHost) handleManagerFileDrop(hDrop uintptr) {
	defer procDragFinish.Call(hDrop)
	count, _, _ := procDragQueryFileW.Call(hDrop, 0xFFFFFFFF, 0, 0)
	if count == 0 {
		return
	}
	var paths []string
	for i := uintptr(0); i < count; i++ {
		nChars, _, _ := procDragQueryFileW.Call(hDrop, i, 0, 0)
		if nChars == 0 {
			continue
		}
		buf := make([]uint16, nChars+1)
		_, _, _ = procDragQueryFileW.Call(hDrop, i, uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)))
		p := syscall.UTF16ToString(buf)
		if strings.HasSuffix(strings.ToLower(p), ".js") {
			paths = append(paths, p)
		}
	}
	if len(paths) > 0 {
		go func() {
			imported := 0
			for _, p := range paths {
				if _, err := h.ctrl.store.ImportScriptFile(p); err == nil {
					imported++
				}
			}
			if imported > 0 {
				h.ctrl.AppendLog("", "system", "info", fmt.Sprintf("Imported %d script(s) via drag-and-drop", imported))
				h.ctrl.broadcast(SSEEvent{Type: "state"})
			}
		}()
	}
}
