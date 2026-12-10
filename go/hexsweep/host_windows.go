//go:build windows

package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"syscall"
	"unsafe"

	"github.com/jchv/go-webview2/pkg/edge"
)

type winHost struct {
	hInst      uintptr
	mainThread uint32
	hwnd       uintptr
	chromium   *edge.Chromium
	ctrl       *AppController
	srv        *LocalServer

	dispMu    sync.Mutex
	dispatchQ []func()
	quitting  bool
}

var (
	activeWinHost *winHost
	mainWndProcCb uintptr
)

func runPlatform(customDataDir string) error {
	runtime.LockOSThread()
	// WebView2 requires STA COM on the Win32 UI thread (COINIT_APARTMENTTHREADED = 0x2).
	_, _, _ = procCoInitializeEx.Call(0, 0x2)
	defer procCoUninitialize.Call()
	enablePerMonitorDPI()

	store, err := NewStore(customDataDir)
	if err != nil {
		return err
	}

	hInst, _, _ := procGetModuleHandleW.Call(0)
	tid, _, _ := procGetCurrentThreadID.Call()

	host := &winHost{
		hInst:      hInst,
		mainThread: uint32(tid),
	}
	ctrl := NewAppController(store, host)
	srv, err := StartLocalServer(ctrl)
	if err != nil {
		return fmt.Errorf("start local server: %w", err)
	}
	defer srv.Close()

	host.ctrl = ctrl
	host.srv = srv
	activeWinHost = host

	return host.Run()
}

func (h *winHost) Run() error {
	cfg := h.ctrl.store.GetSettings()
	dark := h.isThemeDark(cfg.Theme)
	title := "Hexsweep - " + DifficultyLabel(cfg.Difficulty)

	if err := h.createWindow(title, 1180, 780, dark); err != nil {
		return err
	}

	wvDataDir := filepath.Join(os.Getenv("APPDATA"), "Hexsweep", "webview2")
	_ = os.MkdirAll(wvDataDir, 0o755)

	chromium := edge.NewChromium()
	chromium.DataPath = wvDataDir
	h.chromium = chromium

	if !chromium.Embed(h.hwnd) {
		return errors.New("failed to initialize Microsoft Edge WebView2 Runtime.\n\nInstall it via PowerShell:\nwinget install Microsoft.EdgeWebView2Runtime")
	}
	if wvSettings, err := chromium.GetSettings(); err == nil && wvSettings != nil {
		_ = wvSettings.PutAreDefaultContextMenusEnabled(false)
		_ = wvSettings.PutAreDevToolsEnabled(false)
		releaseCOM(unsafe.Pointer(wvSettings))
	}

	h.applyThemeUI(cfg.Theme)
	_ = chromium.Show()
	chromium.Resize()
	chromium.Navigate(h.srv.IndexURL())
	chromium.Focus()

	h.messageLoop()
	h.cleanup()
	return nil
}

func (h *winHost) isThemeDark(theme string) bool {
	if theme == "light" {
		return false
	}
	if theme == "system" {
		return isWindowsDarkMode()
	}
	return true
}

func (h *winHost) createWindow(title string, width, height int, dark bool) error {
	iconBigPtr := loadAppIcon(h.hInst, iconBig)
	iconSmallPtr := loadAppIcon(h.hInst, iconSmall)
	cursor, _, _ := procLoadCursorW.Call(0, idcArrow)

	bgColorRef := uintptr(0x00221913) // #131922 in BGR
	if !dark {
		bgColorRef = uintptr(0x00F6F2EE) // #eef2f6 in BGR
	}
	bgBrush, _, _ := procCreateSolidBrush.Call(bgColorRef)

	if mainWndProcCb == 0 {
		mainWndProcCb = syscall.NewCallback(mainWndProc)
	}

	className := utf16Ptr("HexsweepMainWindow")
	wc := wndClassExW{
		CbSize:        uint32(unsafe.Sizeof(wndClassExW{})),
		LpfnWndProc:   mainWndProcCb,
		HInstance:     h.hInst,
		HIcon:         iconBigPtr,
		HIconSm:       iconSmallPtr,
		HCursor:       cursor,
		HbrBackground: bgBrush,
		LpszClassName: className,
	}
	_, _, _ = procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))
	runtime.KeepAlive(&wc)

	waLeft, waTop, waW, waH := getActiveMonitorWorkArea()
	if width > waW-40 && waW > 760 {
		width = waW - 40
	}
	if height > waH-40 && waH > 540 {
		height = waH - 40
	}
	posX := waLeft + (waW-width)/2
	posY := waTop + (waH-height)/2

	titlePtr := utf16Ptr(title)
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
		return fmt.Errorf("CreateWindowExW failed: %w", err)
	}
	h.hwnd = hwnd

	if iconBigPtr != 0 {
		_, _, _ = procSendMessageW.Call(hwnd, wmSetIcon, iconBig, iconBigPtr)
	}
	if iconSmallPtr != 0 {
		_, _, _ = procSendMessageW.Call(hwnd, wmSetIcon, iconSmall, iconSmallPtr)
	}

	setWindowDarkMode(hwnd, dark)
	_, _, _ = procShowWindow.Call(hwnd, swShow)
	_, _, _ = procUpdateWindow.Call(hwnd)
	_, _, _ = procSetForegroundWindow.Call(hwnd)
	return nil
}

func mainWndProc(hwnd, msg, wp, lp uintptr) uintptr {
	h := activeWinHost
	if h != nil && hwnd == h.hwnd {
		switch msg {
		case wmMove, wmMoving:
			if h.chromium != nil {
				_ = h.chromium.NotifyParentWindowPositionChanged()
			}
			return 0
		case wmNCLButtonDown:
			_, _, _ = procSetFocus.Call(h.hwnd)
			r, _, _ := procDefWindowProcW.Call(hwnd, msg, wp, lp)
			return r
		case wmSize:
			if h.chromium != nil {
				h.chromium.Resize()
			}
			return 0
		case wmActivate:
			if wp != waInactive && h.chromium != nil {
				h.chromium.Focus()
			}
			return 0
		case wmGetMinMaxInfo:
			mmi := (*minMaxInfo)(unsafe.Pointer(lp))
			mmi.PtMinTrackSize = winPoint{X: 760, Y: 540}
			return 0
		case wmClose:
			_, _, _ = procDestroyWindow.Call(hwnd)
			return 0
		case wmDestroy:
			_, _, _ = procPostQuitMessage.Call(0)
			return 0
		}
	}
	r, _, _ := procDefWindowProcW.Call(hwnd, msg, wp, lp)
	return r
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

func (h *winHost) cleanup() {
	if h.chromium != nil {
		_ = h.chromium.Hide()
		closeChromium(h.chromium)
		h.chromium = nil
	}
	h.hwnd = 0
}

func (h *winHost) Quit() {
	h.dispatchUI(func() {
		if h.quitting {
			return
		}
		h.quitting = true
		if h.hwnd != 0 {
			_, _, _ = procDestroyWindow.Call(h.hwnd)
		} else {
			_, _, _ = procPostQuitMessage.Call(0)
		}
	})
}

func (h *winHost) SetWindowTitle(title string) {
	h.dispatchUI(func() {
		if h.hwnd == 0 {
			return
		}
		t := utf16Ptr(title)
		_, _, _ = procSetWindowTextW.Call(h.hwnd, uintptr(unsafe.Pointer(t)))
		runtime.KeepAlive(t)
	})
}

func (h *winHost) ApplyTheme(theme string) {
	h.dispatchUI(func() {
		h.applyThemeUI(theme)
	})
}

func (h *winHost) applyThemeUI(theme string) {
	dark := h.isThemeDark(theme)
	setWindowDarkMode(h.hwnd, dark)
	if h.chromium == nil {
		return
	}
	if ctrl := h.chromium.GetController(); ctrl != nil {
		if ctrl2 := ctrl.GetICoreWebView2Controller2(); ctrl2 != nil {
			col := edge.COREWEBVIEW2_COLOR{A: 255, R: 19, G: 25, B: 34}
			if !dark {
				col = edge.COREWEBVIEW2_COLOR{A: 255, R: 238, G: 242, B: 246}
			}
			_ = ctrl2.PutDefaultBackgroundColor(col)
			releaseCOM(unsafe.Pointer(ctrl2))
		}
	}
}

func (h *winHost) IsSystemDark() bool {
	return isWindowsDarkMode()
}
