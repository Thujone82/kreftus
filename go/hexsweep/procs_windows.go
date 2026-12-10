//go:build windows

package main

import (
	"runtime"
	"syscall"
	"unsafe"

	"github.com/jchv/go-webview2/pkg/edge"
)

var (
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	user32   = syscall.NewLazyDLL("user32.dll")
	gdi32    = syscall.NewLazyDLL("gdi32.dll")
	dwmapi   = syscall.NewLazyDLL("dwmapi.dll")
	advapi32 = syscall.NewLazyDLL("advapi32.dll")
	ole32    = syscall.NewLazyDLL("ole32.dll")

	procCoInitializeEx   = ole32.NewProc("CoInitializeEx")
	procCoUninitialize   = ole32.NewProc("CoUninitialize")
	procGetModuleHandleW = kernel32.NewProc("GetModuleHandleW")
	procGetCurrentThreadID = kernel32.NewProc("GetCurrentThreadId")

	procSetProcessDpiAwarenessContext = user32.NewProc("SetProcessDpiAwarenessContext")
	procSetProcessDPIAware            = user32.NewProc("SetProcessDPIAware")
	procRegisterClassExW              = user32.NewProc("RegisterClassExW")
	procCreateWindowExW               = user32.NewProc("CreateWindowExW")
	procDefWindowProcW                = user32.NewProc("DefWindowProcW")
	procDestroyWindow                 = user32.NewProc("DestroyWindow")
	procGetMessageW                   = user32.NewProc("GetMessageW")
	procTranslateMessage              = user32.NewProc("TranslateMessage")
	procDispatchMessageW              = user32.NewProc("DispatchMessageW")
	procPostQuitMessage               = user32.NewProc("PostQuitMessage")
	procPostThreadMessageW            = user32.NewProc("PostThreadMessageW")
	procShowWindow                    = user32.NewProc("ShowWindow")
	procUpdateWindow                  = user32.NewProc("UpdateWindow")
	procSetFocus                      = user32.NewProc("SetFocus")
	procSetForegroundWindow           = user32.NewProc("SetForegroundWindow")
	procGetSystemMetrics              = user32.NewProc("GetSystemMetrics")
	procMonitorFromPoint              = user32.NewProc("MonitorFromPoint")
	procGetMonitorInfoW               = user32.NewProc("GetMonitorInfoW")
	procGetCursorPos                  = user32.NewProc("GetCursorPos")
	procLoadImageW                    = user32.NewProc("LoadImageW")
	procLoadIconW                     = user32.NewProc("LoadIconW")
	procLoadCursorW                   = user32.NewProc("LoadCursorW")
	procSendMessageW                  = user32.NewProc("SendMessageW")
	procSetWindowTextW                = user32.NewProc("SetWindowTextW")
	procMessageBoxW                   = user32.NewProc("MessageBoxW")

	procCreateSolidBrush = gdi32.NewProc("CreateSolidBrush")

	procDwmSetWindowAttribute = dwmapi.NewProc("DwmSetWindowAttribute")

	procRegOpenKeyExW    = advapi32.NewProc("RegOpenKeyExW")
	procRegQueryValueExW = advapi32.NewProc("RegQueryValueExW")
	procRegCloseKey      = advapi32.NewProc("RegCloseKey")
)

const (
	wsOverlappedWindow = 0x00CF0000

	wmDestroy       = 0x0002
	wmMove          = 0x0003
	wmSize          = 0x0005
	wmActivate      = 0x0006
	wmClose         = 0x0010
	wmQuit          = 0x0012
	wmGetMinMaxInfo = 0x0024
	wmSetIcon       = 0x0080
	wmNCLButtonDown = 0x00A1
	wmMoving        = 0x0216
	wmApp           = 0x8000

	waInactive = 0

	swShow = 5

	smCxScreen   = 0
	smCyScreen   = 1
	smCxIcon     = 11
	smCyIcon     = 12
	smCxSmIcon   = 49
	smCySmIcon   = 50
	imageIcon    = 1
	lrShared     = 0x8000
	iconSmall    = 0
	iconBig      = 1
	idcArrow     = 32512
	idiApp       = 32512
	mbIconError  = 0x00000010
	dwmDarkMode  = 20

	monitorDefaultToNearest = 2
	hkeyCurrentUser         = uintptr(0x80000001)
	keyQueryValue           = 0x0001
	regDword                = 4
)

type winPoint struct {
	X, Y int32
}

type winRect struct {
	Left, Top, Right, Bottom int32
}

type winMsg struct {
	Hwnd    uintptr
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      winPoint
}

type minMaxInfo struct {
	PtReserved     winPoint
	PtMaxSize      winPoint
	PtMaxPosition  winPoint
	PtMinTrackSize winPoint
	PtMaxTrackSize winPoint
}

type monitorInfo struct {
	CbSize    uint32
	RcMonitor winRect
	RcWork    winRect
	DwFlags   uint32
}

type wndClassExW struct {
	CbSize        uint32
	Style         uint32
	LpfnWndProc   uintptr
	CbClsExtra    int32
	CbWndExtra    int32
	HInstance     uintptr
	HIcon         uintptr
	HCursor       uintptr
	HbrBackground uintptr
	LpszMenuName  *uint16
	LpszClassName *uint16
	HIconSm       uintptr
}

func utf16Ptr(s string) *uint16 {
	p, err := syscall.UTF16PtrFromString(s)
	if err != nil {
		panic(err)
	}
	return p
}

func enablePerMonitorDPI() {
	if procSetProcessDpiAwarenessContext.Find() == nil {
		r, _, _ := procSetProcessDpiAwarenessContext.Call(^uintptr(3)) // PER_MONITOR_AWARE_V2
		if r != 0 {
			return
		}
	}
	_, _, _ = procSetProcessDPIAware.Call()
}

func setWindowDarkMode(hwnd uintptr, dark bool) {
	if hwnd == 0 || procDwmSetWindowAttribute.Find() != nil {
		return
	}
	var val int32
	if dark {
		val = 1
	}
	r, _, _ := procDwmSetWindowAttribute.Call(hwnd, dwmDarkMode, uintptr(unsafe.Pointer(&val)), unsafe.Sizeof(val))
	if r != 0 {
		_, _, _ = procDwmSetWindowAttribute.Call(hwnd, 19, uintptr(unsafe.Pointer(&val)), unsafe.Sizeof(val))
	}
}

func isWindowsDarkMode() bool {
	subKey := utf16Ptr(`Software\Microsoft\Windows\CurrentVersion\Themes\Personalize`)
	valName := utf16Ptr("AppsUseLightTheme")
	var hKey uintptr
	r, _, _ := procRegOpenKeyExW.Call(hkeyCurrentUser, uintptr(unsafe.Pointer(subKey)), 0, keyQueryValue, uintptr(unsafe.Pointer(&hKey)))
	runtime.KeepAlive(subKey)
	if r != 0 {
		return true
	}
	defer procRegCloseKey.Call(hKey)

	var val uint32 = 1
	var typ uint32
	size := uint32(unsafe.Sizeof(val))
	r, _, _ = procRegQueryValueExW.Call(hKey, uintptr(unsafe.Pointer(valName)), 0, uintptr(unsafe.Pointer(&typ)), uintptr(unsafe.Pointer(&val)), uintptr(unsafe.Pointer(&size)))
	runtime.KeepAlive(valName)
	if r != 0 || typ != regDword {
		return true
	}
	return val == 0
}

func loadAppIcon(hInst uintptr, kind uintptr) uintptr {
	cxMetric := uintptr(smCxIcon)
	cyMetric := uintptr(smCyIcon)
	if kind == iconSmall {
		cxMetric = smCxSmIcon
		cyMetric = smCySmIcon
	}
	cx, _, _ := procGetSystemMetrics.Call(cxMetric)
	cy, _, _ := procGetSystemMetrics.Call(cyMetric)
	name := utf16Ptr("MAINICON")
	h, _, _ := procLoadImageW.Call(hInst, uintptr(unsafe.Pointer(name)), imageIcon, cx, cy, lrShared)
	runtime.KeepAlive(name)
	if h != 0 {
		return h
	}
	h, _, _ = procLoadIconW.Call(0, idiApp)
	return h
}

func getActiveMonitorWorkArea() (left, top, width, height int) {
	var pt winPoint
	_, _, _ = procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	var hMon uintptr
	if unsafe.Sizeof(uintptr(0)) == 8 {
		packed := uintptr(uint32(pt.X)) | (uintptr(uint32(pt.Y)) << 32)
		hMon, _, _ = procMonitorFromPoint.Call(packed, monitorDefaultToNearest)
	} else {
		hMon, _, _ = procMonitorFromPoint.Call(uintptr(uint32(pt.X)), uintptr(uint32(pt.Y)), monitorDefaultToNearest)
	}
	if hMon != 0 {
		mi := monitorInfo{CbSize: uint32(unsafe.Sizeof(monitorInfo{}))}
		ok, _, _ := procGetMonitorInfoW.Call(hMon, uintptr(unsafe.Pointer(&mi)))
		if ok != 0 {
			w := int(mi.RcWork.Right - mi.RcWork.Left)
			h := int(mi.RcWork.Bottom - mi.RcWork.Top)
			if w > 0 && h > 0 {
				return int(mi.RcWork.Left), int(mi.RcWork.Top), w, h
			}
		}
	}
	sw, _, _ := procGetSystemMetrics.Call(smCxScreen)
	sh, _, _ := procGetSystemMetrics.Call(smCyScreen)
	return 0, 0, int(sw), int(sh)
}

func showFatalError(title, msg string) {
	t := utf16Ptr(title)
	m := utf16Ptr(msg)
	_, _, _ = procMessageBoxW.Call(0, uintptr(unsafe.Pointer(m)), uintptr(unsafe.Pointer(t)), mbIconError)
	runtime.KeepAlive(t)
	runtime.KeepAlive(m)
}

func releaseCOM(ptr unsafe.Pointer) {
	if ptr == nil {
		return
	}
	vtbl := (*[3]uintptr)(unsafe.Pointer(*(*uintptr)(ptr)))
	_, _, _ = syscall.SyscallN(vtbl[2], uintptr(ptr))
}

func closeChromium(c *edge.Chromium) {
	if c == nil {
		return
	}
	if ctrl := c.GetController(); ctrl != nil {
		ctrlPtr := unsafe.Pointer(ctrl)
		vtbl := (*[26]uintptr)(unsafe.Pointer(*(*uintptr)(ctrlPtr)))
		_, _, _ = syscall.SyscallN(vtbl[24], uintptr(ctrlPtr)) // ICoreWebView2Controller::Close
		_, _, _ = syscall.SyscallN(vtbl[2], uintptr(ctrlPtr))  // IUnknown::Release
	}
}
