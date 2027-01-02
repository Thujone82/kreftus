//go:build windows

package main

import (
	"fmt"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"unsafe"
)

var (
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	user32   = syscall.NewLazyDLL("user32.dll")
	shell32  = syscall.NewLazyDLL("shell32.dll")
	gdi32    = syscall.NewLazyDLL("gdi32.dll")
	dwmapi   = syscall.NewLazyDLL("dwmapi.dll")
	comdlg32 = syscall.NewLazyDLL("comdlg32.dll")
	advapi32 = syscall.NewLazyDLL("advapi32.dll")
	crypt32  = syscall.NewLazyDLL("crypt32.dll")
	ole32    = syscall.NewLazyDLL("ole32.dll")

	procCoInitializeEx   = ole32.NewProc("CoInitializeEx")
	procCoUninitialize   = ole32.NewProc("CoUninitialize")
	procCoCreateInstance = ole32.NewProc("CoCreateInstance")

	procMonitorFromWindow = user32.NewProc("MonitorFromWindow")
	procMonitorFromPoint  = user32.NewProc("MonitorFromPoint")
	procGetMonitorInfoW   = user32.NewProc("GetMonitorInfoW")
	procEnumDisplayMonitors = user32.NewProc("EnumDisplayMonitors")
	procOpenClipboard     = user32.NewProc("OpenClipboard")
	procCloseClipboard    = user32.NewProc("CloseClipboard")
	procEmptyClipboard    = user32.NewProc("EmptyClipboard")
	procGetClipboardData  = user32.NewProc("GetClipboardData")
	procSetClipboardData  = user32.NewProc("SetClipboardData")
	procGetWindowLongPtrW = user32.NewProc("GetWindowLongPtrW")
	procSetWindowLongPtrW = user32.NewProc("SetWindowLongPtrW")
	procGetWindowLongW    = user32.NewProc("GetWindowLongW")
	procSetWindowLongW    = user32.NewProc("SetWindowLongW")

	procGetModuleHandleW              = kernel32.NewProc("GetModuleHandleW")
	procGetCurrentThreadID            = kernel32.NewProc("GetCurrentThreadId")
	procGetCurrentProcessID           = kernel32.NewProc("GetCurrentProcessId")
	procGetCurrentProcess             = kernel32.NewProc("GetCurrentProcess")
	procK32EmptyWorkingSet            = kernel32.NewProc("K32EmptyWorkingSet")
	procProcessIdToSessionId          = kernel32.NewProc("ProcessIdToSessionId")
	procCreateMutexW                  = kernel32.NewProc("CreateMutexW")
	procCreateEventW                  = kernel32.NewProc("CreateEventW")
	procSetEvent                      = kernel32.NewProc("SetEvent")
	procWaitForMultipleObjects        = kernel32.NewProc("WaitForMultipleObjects")
	procCloseHandle                   = kernel32.NewProc("CloseHandle")
	procLocalFree                     = kernel32.NewProc("LocalFree")
	procGlobalAlloc                   = kernel32.NewProc("GlobalAlloc")
	procGlobalLock                    = kernel32.NewProc("GlobalLock")
	procGlobalUnlock                  = kernel32.NewProc("GlobalUnlock")
	procGlobalFree                    = kernel32.NewProc("GlobalFree")
	procFindFirstChangeNotificationW  = kernel32.NewProc("FindFirstChangeNotificationW")
	procFindNextChangeNotification    = kernel32.NewProc("FindNextChangeNotification")
	procFindCloseChangeNotification   = kernel32.NewProc("FindCloseChangeNotification")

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
	procPostMessageW                  = user32.NewProc("PostMessageW")
	procSendMessageW                  = user32.NewProc("SendMessageW")
	procFindWindowW                   = user32.NewProc("FindWindowW")
	procShowWindow                    = user32.NewProc("ShowWindow")
	procUpdateWindow                  = user32.NewProc("UpdateWindow")
	procSetFocus                      = user32.NewProc("SetFocus")
	procSetForegroundWindow           = user32.NewProc("SetForegroundWindow")
	procIsIconic                      = user32.NewProc("IsIconic")
	procGetWindowRect                 = user32.NewProc("GetWindowRect")
	procGetClientRect                 = user32.NewProc("GetClientRect")
	procSetWindowPos                  = user32.NewProc("SetWindowPos")
	procSetLayeredWindowAttributes    = user32.NewProc("SetLayeredWindowAttributes")
	procSetWindowRgn                  = user32.NewProc("SetWindowRgn")
	procReleaseCapture                = user32.NewProc("ReleaseCapture")
	procGetAsyncKeyState              = user32.NewProc("GetAsyncKeyState")
	procGetCursorPos                  = user32.NewProc("GetCursorPos")
	procGetSystemMetrics              = user32.NewProc("GetSystemMetrics")
	procGetDpiForSystem               = user32.NewProc("GetDpiForSystem")
	procGetDpiForWindow               = user32.NewProc("GetDpiForWindow")
	procLoadImageW                    = user32.NewProc("LoadImageW")
	procLoadIconW                     = user32.NewProc("LoadIconW")
	procLoadCursorW                   = user32.NewProc("LoadCursorW")
	procSetWindowTextW                = user32.NewProc("SetWindowTextW")
	procMessageBoxW                   = user32.NewProc("MessageBoxW")
	procCreatePopupMenu               = user32.NewProc("CreatePopupMenu")
	procDestroyMenu                   = user32.NewProc("DestroyMenu")
	procAppendMenuW                   = user32.NewProc("AppendMenuW")
	procTrackPopupMenu                = user32.NewProc("TrackPopupMenu")
	procChangeWindowMessageFilterEx   = user32.NewProc("ChangeWindowMessageFilterEx")
	procRegisterWindowMessageW        = user32.NewProc("RegisterWindowMessageW")
	procRegisterHotKey                = user32.NewProc("RegisterHotKey")
	procUnregisterHotKey              = user32.NewProc("UnregisterHotKey")

	procShellNotifyIconW = shell32.NewProc("Shell_NotifyIconW")
	procShellExecuteW    = shell32.NewProc("ShellExecuteW")
	procDragAcceptFiles  = shell32.NewProc("DragAcceptFiles")
	procDragQueryFileW   = shell32.NewProc("DragQueryFileW")
	procDragFinish       = shell32.NewProc("DragFinish")

	procCreateRoundRectRgn = gdi32.NewProc("CreateRoundRectRgn")
	procCreateSolidBrush   = gdi32.NewProc("CreateSolidBrush")
	procDeleteObject       = gdi32.NewProc("DeleteObject")

	procDwmSetWindowAttribute = dwmapi.NewProc("DwmSetWindowAttribute")
	procGetOpenFileNameW      = comdlg32.NewProc("GetOpenFileNameW")
	procGetSaveFileNameW      = comdlg32.NewProc("GetSaveFileNameW")

	procRegOpenKeyExW          = advapi32.NewProc("RegOpenKeyExW")
	procRegSetValueExW         = advapi32.NewProc("RegSetValueExW")
	procRegDeleteValueW        = advapi32.NewProc("RegDeleteValueW")
	procRegQueryValueExW       = advapi32.NewProc("RegQueryValueExW")
	procRegNotifyChangeKeyValue = advapi32.NewProc("RegNotifyChangeKeyValue")
	procRegCloseKey            = advapi32.NewProc("RegCloseKey")

	procCryptProtectData   = crypt32.NewProc("CryptProtectData")
	procCryptUnprotectData = crypt32.NewProc("CryptUnprotectData")
)

const (
	wsOverlappedWindow = 0x00CF0000
	wsPopup            = 0x80000000
	wsClipChildren     = 0x02000000
	wsVisible          = 0x10000000

	wsExTopmost     = 0x00000008
	wsExTransparent = 0x00000020
	wsExToolWindow  = 0x00000080
	wsExLayered     = 0x00080000
	wsExNoActivate  = 0x08000000

	wmDestroy           = 0x0002
	wmMove              = 0x0003
	wmSize              = 0x0005
	wmActivate          = 0x0006
	wmClose             = 0x0010
	wmQuit              = 0x0012
	wmSettingChange     = 0x001A
	wmGetMinMaxInfo     = 0x0024
	wmWindowPosChanging = 0x0046
	wmCopyGlobalData    = 0x0049
	wmDisplayChange     = 0x007E
	wmSetIcon           = 0x0080
	wmNCLButtonDown     = 0x00A1
	wmSizing            = 0x0214
	wmMoving            = 0x0216
	wmPowerBroadcast    = 0x0218
	wmEnterSizeMove     = 0x0231
	wmExitSizeMove      = 0x0232
	wmDropFiles         = 0x0233
	wmDpiChanged        = 0x02E0
	wmHotKey            = 0x0312
	wmUser              = 0x0400
	wmApp               = 0x8000

	wmTrayCallback   = wmUser + 50
	wmAppShowManager = wmUser + 51

	hotkeyIDPeek    = 1
	hotkeyIDPeekEsc = 2

	modAlt      = 0x0001
	modControl  = 0x0002
	modShift    = 0x0004
	modWin      = 0x0008
	modNoRepeat = 0x4000

	pbtApmResumeSuspend   = 0x0007
	pbtApmResumeAutomatic = 0x0012

	waInactive = 0

	htCaption     = 2
	htLeft        = 10
	htRight       = 11
	htTop         = 12
	htTopLeft     = 13
	htTopRight    = 14
	htBottom      = 15
	htBottomLeft  = 16
	htBottomRight = 17

	wmszLeft        = 1
	wmszRight       = 2
	wmszTop         = 3
	wmszTopLeft     = 4
	wmszTopRight    = 5
	wmszBottom      = 6
	wmszBottomLeft  = 7
	wmszBottomRight = 8

	vkShift  = 0x10
	vkEscape = 0x1B

	swHide           = 0
	swShow           = 5
	swShowNoActivate = 4
	swRestore        = 9

	hwndTop       = uintptr(0)
	hwndBottom    = uintptr(1)
	hwndTopmost   = ^uintptr(0) // -1
	hwndNoTopmost = ^uintptr(1) // -2

	swpNoSize       = 0x0001
	swpNoMove       = 0x0002
	swpNoZOrder     = 0x0004
	swpNoActivate   = 0x0010
	swpFrameChanged = 0x0020
	swpShowWindow   = 0x0040

	cfUnicodeText = 13
	gmemMoveable  = 0x0002

	lwaAlpha = 0x00000002

	smCxScreen = 0
	smCyScreen = 1
	smCxIcon   = 11
	smCyIcon   = 12
	smCxSmIcon = 49
	smCySmIcon = 50
	imageIcon  = 1
	lrShared   = 0x8000
	iconSmall  = 0
	iconBig    = 1
	idcArrow   = 32512
	idiApp     = 32512

	mbIconError = 0x00000010
	msgfltAllow = 1

	dwmDarkMode           = 20
	dwmCornerPreference   = 33
	dwmBorderColor        = 34
	dwmwcpDoNotRound      = 1
	dwmwcpRound           = 2
	dwmColorNone          = 0xFFFFFFFE

	mfString    = 0x00000000
	mfChecked   = 0x00000008
	mfPopup     = 0x00000010
	mfSeparator = 0x00000800
	tpmReturnCmd = 0x0100
	tpmRightBtn  = 0x0002

	errorAlreadyExists = 183

	monitorDefaultToNearest = 2
	gwlExStyleIdx           = ^uintptr(19) // -20 (GWL_EXSTYLE)
)

type monitorInfo struct {
	CbSize    uint32
	RcMonitor winRect
	RcWork    winRect
	DwFlags   uint32
}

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

type windowPos struct {
	Hwnd            uintptr
	HwndInsertAfter uintptr
	X               int32
	Y               int32
	CX              int32
	CY              int32
	Flags           uint32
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

func copyUTF16(dst []uint16, s string) {
	u, err := syscall.UTF16FromString(s)
	if err != nil {
		return
	}
	if len(u) >= len(dst) {
		copy(dst, u[:len(dst)-1])
		dst[len(dst)-1] = 0
		return
	}
	copy(dst, u)
}

func registerWindowMessage(name string) uintptr {
	p := utf16Ptr(name)
	r, _, _ := procRegisterWindowMessageW.Call(uintptr(unsafe.Pointer(p)))
	runtime.KeepAlive(p)
	return r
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
	// Attribute 20 (Windows 11 / Win10 20H1+) with fallback to 19 (older Win10 builds).
	r, _, _ := procDwmSetWindowAttribute.Call(hwnd, dwmDarkMode, uintptr(unsafe.Pointer(&val)), unsafe.Sizeof(val))
	if r != 0 {
		_, _, _ = procDwmSetWindowAttribute.Call(hwnd, 19, uintptr(unsafe.Pointer(&val)), unsafe.Sizeof(val))
	}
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

func showFatalError(title, msg string) {
	t := utf16Ptr(title)
	m := utf16Ptr(msg)
	_, _, _ = procMessageBoxW.Call(0, uintptr(unsafe.Pointer(m)), uintptr(unsafe.Pointer(t)), mbIconError)
	runtime.KeepAlive(t)
	runtime.KeepAlive(m)
}

func isShiftPressed() bool {
	r, _, _ := procGetAsyncKeyState.Call(vkShift)
	return (uint16(r) & 0x8000) != 0
}

func getWindowExStyle(hwnd uintptr) uintptr {
	if procGetWindowLongPtrW.Find() == nil {
		v, _, _ := procGetWindowLongPtrW.Call(hwnd, gwlExStyleIdx)
		return v
	}
	v, _, _ := procGetWindowLongW.Call(hwnd, gwlExStyleIdx)
	return v
}

func setWindowExStyle(hwnd, style uintptr) {
	if procSetWindowLongPtrW.Find() == nil {
		_, _, _ = procSetWindowLongPtrW.Call(hwnd, gwlExStyleIdx, style)
		return
	}
	_, _, _ = procSetWindowLongW.Call(hwnd, gwlExStyleIdx, style)
}

func getActiveMonitorWorkArea(refHwnd uintptr) (left, top, width, height int) {
	var hMon uintptr
	if refHwnd != 0 {
		hMon, _, _ = procMonitorFromWindow.Call(refHwnd, monitorDefaultToNearest)
	}
	if hMon == 0 {
		var pt winPoint
		_, _, _ = procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
		// Pack POINT (two int32s) into 64-bit arg on amd64 or two args on 386
		if unsafe.Sizeof(uintptr(0)) == 8 {
			packed := uintptr(uint32(pt.X)) | (uintptr(uint32(pt.Y)) << 32)
			hMon, _, _ = procMonitorFromPoint.Call(packed, monitorDefaultToNearest)
		} else {
			hMon, _, _ = procMonitorFromPoint.Call(uintptr(uint32(pt.X)), uintptr(uint32(pt.Y)), monitorDefaultToNearest)
		}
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

var (
	enumMonitorsMu     sync.Mutex
	enumMonitorsCb     uintptr
	enumMonitorsResult []RectI
)

func enumMonitorsProc(hMon, hdcMon, lprcMon, dwData uintptr) uintptr {
	mi := monitorInfo{CbSize: uint32(unsafe.Sizeof(monitorInfo{}))}
	ok, _, _ := procGetMonitorInfoW.Call(hMon, uintptr(unsafe.Pointer(&mi)))
	if ok != 0 {
		w := int(mi.RcWork.Right - mi.RcWork.Left)
		h := int(mi.RcWork.Bottom - mi.RcWork.Top)
		if w > 0 && h > 0 {
			enumMonitorsResult = append(enumMonitorsResult, RectI{
				X: int(mi.RcWork.Left),
				Y: int(mi.RcWork.Top),
				W: w,
				H: h,
			})
		}
	}
	return 1
}

// enumMonitorWorkAreas returns the work area rectangles for all connected displays.
func enumMonitorWorkAreas() []RectI {
	enumMonitorsMu.Lock()
	defer enumMonitorsMu.Unlock()
	if enumMonitorsCb == 0 {
		enumMonitorsCb = syscall.NewCallback(enumMonitorsProc)
	}
	enumMonitorsResult = nil
	_, _, _ = procEnumDisplayMonitors.Call(0, 0, enumMonitorsCb, 0)
	if len(enumMonitorsResult) == 0 {
		sw, _, _ := procGetSystemMetrics.Call(smCxScreen)
		sh, _, _ := procGetSystemMetrics.Call(smCyScreen)
		if sw > 0 && sh > 0 {
			return []RectI{{X: 0, Y: 0, W: int(sw), H: int(sh)}}
		}
		return nil
	}
	out := make([]RectI, len(enumMonitorsResult))
	copy(out, enumMonitorsResult)
	return out
}

func getWindowDPIScale(hwnd uintptr) float64 {
	if hwnd != 0 && procGetDpiForWindow.Find() == nil {
		dpi, _, _ := procGetDpiForWindow.Call(hwnd)
		if dpi > 0 {
			return float64(dpi) / 96.0
		}
	}
	if procGetDpiForSystem.Find() == nil {
		dpi, _, _ := procGetDpiForSystem.Call()
		if dpi > 0 {
			return float64(dpi) / 96.0
		}
	}
	return 1.0
}

type comGUID struct {
	Data1 uint32
	Data2 uint16
	Data3 uint16
	Data4 [8]byte
}

var (
	// CLSID_VirtualDesktopManager = {AA509086-5CA9-4C25-8F95-589D3C07B48A}
	clsidVirtualDesktopManager = comGUID{0xAA509086, 0x5CA9, 0x4C25, [8]byte{0x8F, 0x95, 0x58, 0x9D, 0x3C, 0x07, 0xB4, 0x8A}}
	// IID_IVirtualDesktopManager = {A5CD92FF-29BE-454C-8D04-D82879FB3F1B}
	iidVirtualDesktopManager = comGUID{0xA5CD92FF, 0x29BE, 0x454C, [8]byte{0x8D, 0x04, 0xD8, 0x28, 0x79, 0xFB, 0x3F, 0x1B}}
	// CLSID_TaskbarList = {56FDF344-FD6D-11d0-958A-006097C9A090}
	clsidTaskbarList = comGUID{0x56FDF344, 0xFD6D, 0x11D0, [8]byte{0x95, 0x8A, 0x00, 0x60, 0x97, 0xC9, 0xA0, 0x90}}
	// IID_ITaskbarList = {56FDF342-FD6D-11d0-958A-006097C9A090}
	iidTaskbarList = comGUID{0x56FDF342, 0xFD6D, 0x11D0, [8]byte{0x95, 0x8A, 0x00, 0x60, 0x97, 0xC9, 0xA0, 0x90}}
)

func (g comGUID) isZero() bool {
	return g.Data1 == 0 && g.Data2 == 0 && g.Data3 == 0 && g.Data4 == [8]byte{}
}

func (g comGUID) String() string {
	return fmt.Sprintf("{%08X-%04X-%04X-%02X%02X-%02X%02X%02X%02X%02X%02X}",
		g.Data1, g.Data2, g.Data3,
		g.Data4[0], g.Data4[1],
		g.Data4[2], g.Data4[3], g.Data4[4], g.Data4[5], g.Data4[6], g.Data4[7])
}

func parseComGUID(s string) (comGUID, bool) {
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(s, "{")
	s = strings.TrimSuffix(s, "}")
	var g comGUID
	var d4 [8]uint32
	n, err := fmt.Sscanf(s, "%08X-%04X-%04X-%02X%02X-%02X%02X%02X%02X%02X%02X",
		&g.Data1, &g.Data2, &g.Data3,
		&d4[0], &d4[1], &d4[2], &d4[3], &d4[4], &d4[5], &d4[6], &d4[7])
	if err != nil || n != 11 {
		return comGUID{}, false
	}
	for i := 0; i < 8; i++ {
		g.Data4[i] = byte(d4[i])
	}
	return g, !g.isZero()
}

// removeWindowFromTaskbar uses ITaskbarList::DeleteTab to hide a per-desktop widget from
// the Windows Taskbar WITHOUT setting WS_EX_TOOLWINDOW (which would pin it to all desktops).
func removeWindowFromTaskbar(hwnd uintptr) {
	if hwnd == 0 {
		return
	}
	var tbl uintptr
	hr, _, _ := procCoCreateInstance.Call(
		uintptr(unsafe.Pointer(&clsidTaskbarList)),
		0,
		1, // CLSCTX_INPROC_SERVER
		uintptr(unsafe.Pointer(&iidTaskbarList)),
		uintptr(unsafe.Pointer(&tbl)),
	)
	if hr != 0 || tbl == 0 {
		return
	}
	vtbl := (*[8]uintptr)(unsafe.Pointer(*(*uintptr)(unsafe.Pointer(tbl))))
	defer syscall.SyscallN(vtbl[2], tbl) // Release
	hrInit, _, _ := syscall.SyscallN(vtbl[3], tbl)
	if hrInit != 0 {
		return
	}
	_, _, _ = syscall.SyscallN(vtbl[5], tbl, hwnd) // DeleteTab
}

func openVirtualDesktopManager() (uintptr, *[6]uintptr) {
	var vdm uintptr
	hr, _, _ := procCoCreateInstance.Call(
		uintptr(unsafe.Pointer(&clsidVirtualDesktopManager)),
		0,
		1, // CLSCTX_INPROC_SERVER
		uintptr(unsafe.Pointer(&iidVirtualDesktopManager)),
		uintptr(unsafe.Pointer(&vdm)),
	)
	if hr != 0 || vdm == 0 {
		return 0, nil
	}
	vtbl := (*[6]uintptr)(unsafe.Pointer(*(*uintptr)(unsafe.Pointer(vdm))))
	return vdm, vtbl
}

// getWindowDesktopID returns the Virtual Desktop GUID string for hwnd, or "" if unavailable.
func getWindowDesktopID(hwnd uintptr) string {
	if hwnd == 0 {
		return ""
	}
	vdm, vtbl := openVirtualDesktopManager()
	if vdm == 0 {
		return ""
	}
	defer syscall.SyscallN(vtbl[2], vdm)
	var guid comGUID
	hr, _, _ := syscall.SyscallN(vtbl[4], vdm, hwnd, uintptr(unsafe.Pointer(&guid)))
	if hr != 0 || guid.isZero() {
		return ""
	}
	return guid.String()
}

// moveWindowToDesktopGUID moves targetHwnd onto a specific saved Virtual Desktop GUID.
func moveWindowToDesktopGUID(targetHwnd uintptr, guidStr string) bool {
	if targetHwnd == 0 || guidStr == "" {
		return false
	}
	guid, ok := parseComGUID(guidStr)
	if !ok {
		return false
	}
	vdm, vtbl := openVirtualDesktopManager()
	if vdm == 0 {
		return false
	}
	defer syscall.SyscallN(vtbl[2], vdm)
	hr, _, _ := syscall.SyscallN(vtbl[5], vdm, targetHwnd, uintptr(unsafe.Pointer(&guid)))
	return hr == 0
}

func bytesToGUIDString(b []byte) string {
	if len(b) < 16 {
		return ""
	}
	d1 := uint32(b[0]) | uint32(b[1])<<8 | uint32(b[2])<<16 | uint32(b[3])<<24
	d2 := uint16(b[4]) | uint16(b[5])<<8
	d3 := uint16(b[6]) | uint16(b[7])<<8
	g := comGUID{
		Data1: d1,
		Data2: d2,
		Data3: d3,
		Data4: [8]byte{b[8], b[9], b[10], b[11], b[12], b[13], b[14], b[15]},
	}
	if g.isZero() {
		return ""
	}
	return g.String()
}

func currentSessionID() uint32 {
	pid, _, _ := procGetCurrentProcessID.Call()
	var sid uint32
	_, _, _ = procProcessIdToSessionId.Call(pid, uintptr(unsafe.Pointer(&sid)))
	return sid
}

func readRegBinary(subKeyPath, valueName string) []byte {
	subKey := utf16Ptr(subKeyPath)
	valName := utf16Ptr(valueName)
	var hKey uintptr
	r, _, _ := procRegOpenKeyExW.Call(hkeyCurrentUser, uintptr(unsafe.Pointer(subKey)), 0, keyQueryValue, uintptr(unsafe.Pointer(&hKey)))
	runtime.KeepAlive(subKey)
	if r != 0 {
		return nil
	}
	defer procRegCloseKey.Call(hKey)

	var typ uint32
	var size uint32
	r, _, _ = procRegQueryValueExW.Call(hKey, uintptr(unsafe.Pointer(valName)), 0, uintptr(unsafe.Pointer(&typ)), 0, uintptr(unsafe.Pointer(&size)))
	if r != 0 || size == 0 || size > 65536 {
		runtime.KeepAlive(valName)
		return nil
	}
	buf := make([]byte, size)
	r, _, _ = procRegQueryValueExW.Call(hKey, uintptr(unsafe.Pointer(valName)), 0, uintptr(unsafe.Pointer(&typ)), uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(&size)))
	runtime.KeepAlive(valName)
	if r != 0 {
		return nil
	}
	return buf[:size]
}

// getCurrentVirtualDesktopID reads the active Windows Virtual Desktop GUID directly from
// Explorer's live registry state (works reliably on both Windows 10 and Windows 11).
func getCurrentVirtualDesktopID() string {
	// Windows 10: HKCU\Software\Microsoft\Windows\CurrentVersion\Explorer\SessionInfo\<SID>\VirtualDesktops\CurrentVirtualDesktop
	sid := currentSessionID()
	win10Path := fmt.Sprintf(`Software\Microsoft\Windows\CurrentVersion\Explorer\SessionInfo\%d\VirtualDesktops`, sid)
	if b := readRegBinary(win10Path, "CurrentVirtualDesktop"); len(b) >= 16 {
		if id := bytesToGUIDString(b); id != "" {
			return id
		}
	}
	// Windows 11: HKCU\Software\Microsoft\Windows\CurrentVersion\Explorer\VirtualDesktops\CurrentVirtualDesktop
	if b := readRegBinary(`Software\Microsoft\Windows\CurrentVersion\Explorer\VirtualDesktops`, "CurrentVirtualDesktop"); len(b) >= 16 {
		if id := bytesToGUIDString(b); id != "" {
			return id
		}
	}
	return ""
}

// listVirtualDesktops returns all currently existing Windows Virtual Desktops in order.
func listVirtualDesktops() []VirtualDesktopInfo {
	cur := getCurrentVirtualDesktopID()
	b := readRegBinary(`Software\Microsoft\Windows\CurrentVersion\Explorer\VirtualDesktops`, "VirtualDesktopIDs")
	if len(b) < 16 {
		if cur != "" {
			return []VirtualDesktopInfo{{ID: cur, Name: "Desktop 1", Active: true}}
		}
		return nil
	}
	count := len(b) / 16
	out := make([]VirtualDesktopInfo, 0, count)
	for i := 0; i < count; i++ {
		id := bytesToGUIDString(b[i*16 : (i+1)*16])
		if id == "" {
			continue
		}
		out = append(out, VirtualDesktopInfo{
			ID:     id,
			Name:   fmt.Sprintf("Desktop %d", len(out)+1),
			Active: strings.EqualFold(id, cur),
		})
	}
	return out
}

func desktopIDExists(id string, desktops []VirtualDesktopInfo) bool {
	if id == "" || len(desktops) == 0 {
		return false
	}
	for _, d := range desktops {
		if strings.EqualFold(d.ID, id) {
			return true
		}
	}
	return false
}

// startVirtualDesktopWatcher monitors Explorer's VirtualDesktops registry key via
// RegNotifyChangeKeyValue (event-driven, ~0% CPU) and calls onChange whenever the active desktop changes.
func startVirtualDesktopWatcher(onChange func(newDesktopID string)) func() {
	stopEvent, _, _ := procCreateEventW.Call(0, 1, 0, 0)
	if stopEvent == 0 {
		return func() {}
	}

	go func() {
		defer procCloseHandle.Call(stopEvent)
		notifyEvent, _, _ := procCreateEventW.Call(0, 0, 0, 0)
		if notifyEvent == 0 {
			return
		}
		defer procCloseHandle.Call(notifyEvent)

		sid := currentSessionID()
		win10Path := fmt.Sprintf(`Software\Microsoft\Windows\CurrentVersion\Explorer\SessionInfo\%d\VirtualDesktops`, sid)
		win11Path := `Software\Microsoft\Windows\CurrentVersion\Explorer\VirtualDesktops`

		const keyNotify = 0x0010
		const regNotifyChangeLastSet = 0x00000004
		const waitObject0 = 0
		const waitObject1 = 1

		var hKey uintptr
		openWatchKey := func() uintptr {
			for _, p := range []string{win10Path, win11Path} {
				ptr := utf16Ptr(p)
				var hk uintptr
				r, _, _ := procRegOpenKeyExW.Call(hkeyCurrentUser, uintptr(unsafe.Pointer(ptr)), 0, keyNotify|keyQueryValue, uintptr(unsafe.Pointer(&hk)))
				runtime.KeepAlive(ptr)
				if r == 0 && hk != 0 {
					return hk
				}
			}
			return 0
		}

		hKey = openWatchKey()
		defer func() {
			if hKey != 0 {
				_, _, _ = procRegCloseKey.Call(hKey)
			}
		}()

		lastID := getCurrentVirtualDesktopID()
		handles := [2]uintptr{stopEvent, notifyEvent}
		armed := false

		for {
			if hKey != 0 && !armed {
				r, _, _ := procRegNotifyChangeKeyValue.Call(hKey, 0, regNotifyChangeLastSet, notifyEvent, 1)
				if r == 0 {
					armed = true
				} else {
					_, _, _ = procRegCloseKey.Call(hKey)
					hKey = openWatchKey()
					armed = false
				}
			}

			// Wait for instant registry notification, stop signal, or 2000ms safety check.
			waitRes, _, _ := procWaitForMultipleObjects.Call(2, uintptr(unsafe.Pointer(&handles[0])), 0, 2000)
			if waitRes == waitObject0 {
				return
			}
			if waitRes == waitObject1 {
				armed = false
			}
			if waitRes == waitObject1 || hKey == 0 || waitRes != waitObject0 {
				curID := getCurrentVirtualDesktopID()
				if curID != "" && !strings.EqualFold(curID, lastID) {
					lastID = curID
					if onChange != nil {
						onChange(curID)
					}
				}
			}
		}
	}()

	return func() {
		_, _, _ = procSetEvent.Call(stopEvent)
	}
}

// moveWindowToActiveDesktop moves targetHwnd onto the active Windows Virtual Desktop
// (matching refHwnd's desktop when available) and returns the resulting desktop GUID if known.
func moveWindowToActiveDesktop(targetHwnd, refHwnd uintptr) string {
	if targetHwnd == 0 {
		return ""
	}
	vdm, vtbl := openVirtualDesktopManager()
	if vdm == 0 {
		return ""
	}
	defer syscall.SyscallN(vtbl[2], vdm) // IUnknown::Release

	var targetDesktop comGUID
	hasTargetDesktop := false
	if refHwnd != 0 {
		hrGet, _, _ := syscall.SyscallN(vtbl[4], vdm, refHwnd, uintptr(unsafe.Pointer(&targetDesktop)))
		if hrGet == 0 && !targetDesktop.isZero() {
			hasTargetDesktop = true
		}
	}

	// Check if target is already on the desired desktop
	if hasTargetDesktop {
		var curDesktop comGUID
		hrCur, _, _ := syscall.SyscallN(vtbl[4], vdm, targetHwnd, uintptr(unsafe.Pointer(&curDesktop)))
		if hrCur == 0 && curDesktop == targetDesktop {
			return curDesktop.String()
		}
		hrMove, _, _ := syscall.SyscallN(vtbl[5], vdm, targetHwnd, uintptr(unsafe.Pointer(&targetDesktop)))
		if hrMove == 0 {
			return targetDesktop.String()
		}
	} else {
		var onCur int32
		hrOn, _, _ := syscall.SyscallN(vtbl[3], vdm, targetHwnd, uintptr(unsafe.Pointer(&onCur)))
		if hrOn == 0 && onCur != 0 {
			var cur comGUID
			if hrG, _, _ := syscall.SyscallN(vtbl[4], vdm, targetHwnd, uintptr(unsafe.Pointer(&cur))); hrG == 0 && !cur.isZero() {
				return cur.String()
			}
			return ""
		}
	}

	// Fallback: hide & re-show on the active desktop so Explorer binds it to the active Virtual Desktop.
	_, _, _ = procShowWindow.Call(targetHwnd, swHide)
	_, _, _ = procShowWindow.Call(targetHwnd, swShowNoActivate)
	if hasTargetDesktop {
		_, _, _ = syscall.SyscallN(vtbl[5], vdm, targetHwnd, uintptr(unsafe.Pointer(&targetDesktop)))
		return targetDesktop.String()
	}
	var cur comGUID
	if hrG, _, _ := syscall.SyscallN(vtbl[4], vdm, targetHwnd, uintptr(unsafe.Pointer(&cur))); hrG == 0 && !cur.isZero() {
		return cur.String()
	}
	return ""
}
