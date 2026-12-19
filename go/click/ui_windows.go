//go:build windows

package main

import (
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"github.com/jchv/go-webview2"
)

//go:embed web/index.html web/app.css web/app.js
var webAssets embed.FS

const (
	wsCaption      = 0x00C00000
	wsSysMenu      = 0x00080000
	wsMinimizeBox  = 0x00020000
	wsClipChildren = 0x02000000

	wmClose          = 0x0010
	wmTimeChange     = 0x001E
	wmSetIcon        = 0x0080
	wmTimer          = 0x0113
	wmPowerBroadcast = 0x0218
	wmHotkey         = 0x0312
	wmUser           = 0x0400

	wmAppPlaybackDone = wmUser + 1
	wmAppScheduleFire = wmUser + 2
	wmAppShowWindow   = wmUser + 3

	hotRecord = 1
	hotStart  = 2
	hotAbort  = 3

	timerRecord    = 1
	timerCountdown = 2

	modAlt      = 0x0001
	modCtrl     = 0x0002
	modShift    = 0x0004
	modWin      = 0x0008
	modNoRepeat = 0x4000

	idiApplication = 32512
	imageIcon      = 1
	lrShared       = 0x8000
	iconSmall      = 0
	iconBig        = 1
	smCxIcon       = 11
	smCyIcon       = 12
	smCxSmIcon     = 49
	smCySmIcon     = 50
	swHide         = 0
	swShow         = 5
	swRestore      = 9

	errAlreadyExists = syscall.Errno(183)
)

type appState int

const (
	stateIdle appState = iota
	stateRecording
	stateCountdown
	statePlaying
)

type queuedRun struct {
	sched Schedule
}

type application struct {
	hwnd          uintptr // main WebView2 host window
	msgHwnd       uintptr // hidden Win32 helper window for hotkeys, timers, tray, power broadcasts
	instanceMutex uintptr // single-instance Win32 mutex handle
	wv            webview2.WebView
	store         *Store
	tray          trayIcon

	mu                sync.Mutex
	state             appState
	note              string
	activeMacroID     string
	appendToMacroID   string
	playFromStep      int
	playingStepIdx    atomic.Int32
	activeSchedule    *Schedule
	countdownDeadline time.Time
	hotkeyIDs         []uintptr
	hotkeyWarnings    []string

	rec       recorder
	playMu    sync.Mutex
	playAbort chan struct{}

	pickMu    sync.Mutex
	pickAbort chan struct{}

	schedWake chan struct{}
	schedStop chan struct{}
	runQueue  []queuedRun
}

var (
	clickApp            *application
	msgWndCallback      uintptr
	msgClassName        = utf16Ptr("ClickMsgHostWindow")
	msgWindowTitle      = utf16Ptr("ClickMsgHost")
	appIconBig          uintptr
	appIconSmall        uintptr
	gwlpWndProcIdx      = ^uintptr(3) // -4 (GWLP_WNDPROC)
	origWebViewProc     uintptr
	user32SetWndLongPtr = user32.NewProc("SetWindowLongPtrW")
	user32SetWndLong    = user32.NewProc("SetWindowLongW")
	user32CallWndProc   = user32.NewProc("CallWindowProcW")
	wvSubCallback       uintptr
)

type wndClassEx struct {
	cbSize        uint32
	style         uint32
	lpfnWndProc   uintptr
	cbClsExtra    int32
	cbWndExtra    int32
	hInstance     uintptr
	hIcon         uintptr
	hCursor       uintptr
	hbrBackground uintptr
	lpszMenuName  *uint16
	lpszClassName *uint16
	hIconSm       uintptr
}

func runApp() error {
	runtime.LockOSThread()
	enableDPI()

	// Enforce a single running instance so hotkeys, JSON files, and schedules never conflict.
	mutexName := utf16Ptr("Local\\KreftusClickMacroSingleInstance")
	hMutex, _, mutexErr := procCreateMutexW.Call(0, 0, uintptr(unsafe.Pointer(mutexName)))
	runtime.KeepAlive(mutexName)
	if hMutex != 0 && mutexErr == errAlreadyExists {
		if existing, _, _ := procFindWindowW.Call(uintptr(unsafe.Pointer(msgClassName)), uintptr(unsafe.Pointer(msgWindowTitle))); existing != 0 {
			postMessage(existing, wmAppShowWindow, 0, 0)
		}
		procCloseHandle.Call(hMutex)
		return nil
	}

	store, err := NewStore("")
	if err != nil {
		if hMutex != 0 {
			procCloseHandle.Call(hMutex)
		}
		return err
	}

	app := &application{
		store:         store,
		instanceMutex: hMutex,
		schedWake:     make(chan struct{}, 1),
		schedStop:     make(chan struct{}),
	}
	app.playingStepIdx.Store(-1)
	macros, _, _, _ := store.Snapshot()
	if len(macros) > 0 {
		app.activeMacroID = macros[0].ID
	}
	clickApp = app

	// Keep WebView2 user-data cache inside %APPDATA%\Click\webview2 so the exe directory stays clean.
	wvDataDir := filepath.Join(os.Getenv("APPDATA"), "Click", "webview2")
	_ = os.MkdirAll(wvDataDir, 0o755)

	w := webview2.NewWithOptions(webview2.WebViewOptions{
		Debug:     false,
		AutoFocus: true,
		DataPath:  wvDataDir,
		WindowOptions: webview2.WindowOptions{
			Title:  "Click",
			Width:  1180,
			Height: 760,
			Center: true,
		},
	})
	if w == nil {
		if hMutex != 0 {
			procCloseHandle.Call(hMutex)
		}
		return errors.New("failed to initialize WebView2 runtime; please ensure Microsoft Edge WebView2 Runtime is installed")
	}
	app.wv = w
	app.hwnd = uintptr(w.Window())
	w.SetSize(960, 620, webview2.HintMin)

	inst, _, _ := procGetModuleHandleW.Call(0)
	appIconBig = loadAppIcon(inst, metric(smCxIcon), metric(smCyIcon))
	appIconSmall = loadAppIcon(inst, metric(smCxSmIcon), metric(smCySmIcon))
	if appIconBig != 0 {
		procSendMessageW.Call(app.hwnd, wmSetIcon, iconBig, appIconBig)
	}
	if appIconSmall != 0 {
		procSendMessageW.Call(app.hwnd, wmSetIcon, iconSmall, appIconSmall)
	}

	// Subclass the WebView2 host window so WM_CLOSE can minimize to the tray when schedules are enabled.
	subclassWebViewWindow(app.hwnd)

	if err := app.createMessageWindow(inst); err != nil {
		return err
	}
	app.tray.init(app.msgHwnd, appIconSmall, "Click — Macro Manager & Scheduler")
	app.hotkeyWarnings = app.rebindHotkeys()
	app.applyKeepAwake()

	if err := app.registerBridge(); err != nil {
		return err
	}

	pageHTML, err := buildEmbeddedHTML()
	if err != nil {
		return err
	}
	w.SetHtml(pageHTML)

	go app.schedulerLoop()
	w.Run()
	app.shutdown()
	return nil
}

func buildEmbeddedHTML() (string, error) {
	htmlBytes, err := webAssets.ReadFile("web/index.html")
	if err != nil {
		return "", err
	}
	cssBytes, err := webAssets.ReadFile("web/app.css")
	if err != nil {
		return "", err
	}
	jsBytes, err := webAssets.ReadFile("web/app.js")
	if err != nil {
		return "", err
	}
	page := string(htmlBytes)
	page = replaceOnce(page, "/*__INLINE_CSS__*/", string(cssBytes))
	page = replaceOnce(page, "//__INLINE_JS__", string(jsBytes))
	return page, nil
}

func replaceOnce(s, old, repl string) string {
	for i := 0; i+len(old) <= len(s); i++ {
		if s[i:i+len(old)] == old {
			return s[:i] + repl + s[i+len(old):]
		}
	}
	return s
}

func subclassWebViewWindow(hwnd uintptr) {
	if wvSubCallback == 0 {
		wvSubCallback = syscall.NewCallback(webViewSubclassProc)
	}
	if unsafe.Sizeof(uintptr(0)) == 8 && user32SetWndLongPtr.Find() == nil {
		origWebViewProc, _, _ = user32SetWndLongPtr.Call(hwnd, gwlpWndProcIdx, wvSubCallback)
	} else {
		origWebViewProc, _, _ = user32SetWndLong.Call(hwnd, gwlpWndProcIdx, wvSubCallback)
	}
}

func webViewSubclassProc(hwnd, msg, wParam, lParam uintptr) uintptr {
	a := clickApp
	if a != nil && msg == wmClose {
		if a.store.HasActiveSchedules() {
			procShowWindow.Call(hwnd, swHide)
			a.tray.showBalloon("Click is still running", "Active schedules will continue running in the background. Right-click the tray icon to exit.")
			return 0
		}
	}
	ret, _, _ := user32CallWndProc.Call(origWebViewProc, hwnd, msg, wParam, lParam)
	return ret
}

func (a *application) createMessageWindow(inst uintptr) error {
	if msgWndCallback == 0 {
		msgWndCallback = syscall.NewCallback(msgWndProc)
	}
	wc := wndClassEx{
		cbSize:        uint32(unsafe.Sizeof(wndClassEx{})),
		lpfnWndProc:   msgWndCallback,
		hInstance:     inst,
		lpszClassName: msgClassName,
	}
	procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))
	runtime.KeepAlive(&wc)

	hwnd, _, err := procCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(msgClassName)),
		uintptr(unsafe.Pointer(msgWindowTitle)),
		0,
		0, 0, 0, 0,
		0, 0, inst, 0,
	)
	if hwnd == 0 {
		return fmt.Errorf("create message window: %w", err)
	}
	a.msgHwnd = hwnd
	return nil
}

func msgWndProc(hwnd, msg, wParam, lParam uintptr) uintptr {
	a := clickApp
	if a == nil {
		ret, _, _ := procDefWindowProcW.Call(hwnd, msg, wParam, lParam)
		return ret
	}
	switch msg {
	case wmTimer:
		a.onTimer(wParam)
		return 0
	case wmHotkey:
		a.onHotkey(wParam)
		return 0
	case wmAppPlaybackDone:
		a.onPlaybackDone((wParam&1) != 0, (wParam&2) != 0, lParam != 0)
		return 0
	case wmAppScheduleFire:
		a.onSchedulerCheckDue()
		return 0
	case wmAppShowWindow:
		a.showMainWindow()
		return 0
	case wmPowerBroadcast, wmTimeChange:
		a.wakeScheduler()
		return 0
	case wmTrayCallback:
		ev := uint32(lParam)
		switch ev {
		case wmLButtonUp, wmLButtonDblClk:
			a.showMainWindow()
		case wmRButtonUp:
			a.mu.Lock()
			isRec := a.state == stateRecording
			a.mu.Unlock()
			cmd := showTrayPopupMenu(hwnd, isRec)
			switch cmd {
			case trayMenuShow:
				a.showMainWindow()
			case trayMenuRecord:
				a.mu.Lock()
				a.appendToMacroID = ""
				a.mu.Unlock()
				a.toggleRecord(false)
			case trayMenuAbort:
				a.abort()
			case trayMenuExit:
				a.wv.Terminate()
			}
		}
		return 0
	}
	ret, _, _ := procDefWindowProcW.Call(hwnd, msg, wParam, lParam)
	return ret
}

func enableDPI() {
	if procSetProcessDpiAwarenessContext.Find() == nil {
		r, _, _ := procSetProcessDpiAwarenessContext.Call(^uintptr(3))
		if r != 0 {
			return
		}
	}
	procSetProcessDPIAware.Call()
}

func loadAppIcon(inst uintptr, cx, cy int32) uintptr {
	name := utf16Ptr("MAINICON")
	h, _, _ := procLoadImageW.Call(inst, uintptr(unsafe.Pointer(name)), imageIcon, uintptr(cx), uintptr(cy), lrShared)
	runtime.KeepAlive(name)
	if h != 0 {
		return h
	}
	h, _, _ = procLoadIconW.Call(0, idiApplication)
	return h
}

func (a *application) rebindHotkeys() []string {
	if a.msgHwnd == 0 {
		return nil
	}
	for _, id := range a.hotkeyIDs {
		procUnregisterHotKey.Call(a.msgHwnd, id)
	}
	a.hotkeyIDs = nil

	cfg := a.store.GetSettings()
	var failed []string
	if !a.tryHotkey(hotRecord, uintptr(cfg.HotkeyRecord.Mods)|modNoRepeat, uintptr(cfg.HotkeyRecord.VK)) {
		failed = append(failed, fmt.Sprintf("Record (%s)", cfg.HotkeyRecord.Text))
	}
	if !a.tryHotkey(hotStart, uintptr(cfg.HotkeyPlay.Mods)|modNoRepeat, uintptr(cfg.HotkeyPlay.VK)) {
		failed = append(failed, fmt.Sprintf("Play (%s)", cfg.HotkeyPlay.Text))
	}
	if !a.tryHotkey(hotAbort, uintptr(cfg.HotkeyAbort.Mods)|modNoRepeat, uintptr(cfg.HotkeyAbort.VK)) {
		failed = append(failed, fmt.Sprintf("Abort (%s)", cfg.HotkeyAbort.Text))
	}
	return failed
}

func (a *application) tryHotkey(id, mods, vk uintptr) bool {
	if vk == 0 {
		return true
	}
	r, _, _ := procRegisterHotKey.Call(a.msgHwnd, id, mods, vk)
	if r != 0 {
		a.hotkeyIDs = append(a.hotkeyIDs, id)
		return true
	}
	return false
}

func (a *application) applyKeepAwake() {
	cfg := a.store.GetSettings()
	setKeepAwake(cfg.KeepAwake && a.store.HasActiveSchedules())
}

func (a *application) dispatchUI(fn func()) {
	if a.wv != nil {
		a.wv.Dispatch(fn)
	}
}

func (a *application) pushState() {
	if a.wv == nil {
		return
	}
	snap := a.buildSnapshot()
	data, err := json.Marshal(snap)
	if err != nil {
		return
	}
	js := "window.__onClickState && window.__onClickState(" + string(data) + ");"
	a.wv.Dispatch(func() {
		a.wv.Eval(js)
	})
}

func (a *application) pushStatus() {
	if a.wv == nil {
		return
	}
	snap := a.buildStatusSnapshot()
	data, err := json.Marshal(snap)
	if err != nil {
		return
	}
	js := "window.__onClickStatus && window.__onClickStatus(" + string(data) + ");"
	a.wv.Dispatch(func() {
		a.wv.Eval(js)
	})
}

func (a *application) pushToast(kind, message string) {
	if a.wv == nil {
		return
	}
	bKind, _ := json.Marshal(kind)
	bMsg, _ := json.Marshal(message)
	js := fmt.Sprintf("window.__onClickToast && window.__onClickToast(%s, %s);", string(bKind), string(bMsg))
	a.wv.Dispatch(func() {
		a.wv.Eval(js)
	})
}

func (a *application) pushHotkeyWarnings(failed []string) {
	if len(failed) == 0 {
		return
	}
	a.pushToast("warn", "Could not register hotkey(s): "+strings.Join(failed, ", ")+" (already in use)")
}

func (a *application) onHotkey(id uintptr) {
	switch id {
	case hotRecord:
		a.mu.Lock()
		a.appendToMacroID = ""
		a.mu.Unlock()
		a.toggleRecord(true)
	case hotStart:
		cfg := a.store.GetSettings()
		a.mu.Lock()
		macroID := a.activeMacroID
		a.mu.Unlock()
		a.startCountdownWith(macroID, cfg.DefaultCountdown, 0)
	case hotAbort:
		a.abort()
	}
}

func (a *application) onTimer(id uintptr) {
	switch id {
	case timerRecord:
		a.mu.Lock()
		isRec := a.state == stateRecording
		a.mu.Unlock()
		if !isRec {
			return
		}
		updateRecordedWindow(a.hwnd)
		n, _, elapsed, on := a.rec.snapshot()
		if !on || overRecordLimit(elapsed, n) {
			a.stopRecord(true, false)
			return
		}
		a.pushStatus()
	case timerCountdown:
		a.onCountdownTick()
	}
}

func (a *application) showMainWindow() {
	if a.hwnd == 0 {
		return
	}
	procShowWindow.Call(a.hwnd, swRestore)
	procShowWindow.Call(a.hwnd, swShow)
	procSetForegroundWindow.Call(a.hwnd)
}

func (a *application) cancelActivePick() {
	a.pickMu.Lock()
	ch := a.pickAbort
	a.pickAbort = nil
	a.pickMu.Unlock()
	if ch != nil {
		select {
		case <-ch:
		default:
			close(ch)
		}
	}
}

func (a *application) shutdown() {
	close(a.schedStop)
	setKeepAwake(false)
	a.tray.remove()
	if a.msgHwnd != 0 {
		procKillTimer.Call(a.msgHwnd, timerRecord)
		procKillTimer.Call(a.msgHwnd, timerCountdown)
		for _, id := range a.hotkeyIDs {
			procUnregisterHotKey.Call(a.msgHwnd, id)
		}
		procDestroyWindow.Call(a.msgHwnd)
		a.msgHwnd = 0
	}
	a.cancelActivePick()
	a.requestAbort()
	a.rec.stop()
	if a.instanceMutex != 0 {
		procCloseHandle.Call(a.instanceMutex)
		a.instanceMutex = 0
	}
}
