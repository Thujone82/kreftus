//go:build windows

package main

import (
	"runtime"
	"syscall"
	"unsafe"
)

var (
	kernel32 = syscall.NewLazyDLL("kernel32.dll")
	user32   = syscall.NewLazyDLL("user32.dll")
	winmm    = syscall.NewLazyDLL("winmm.dll")
	shell32  = syscall.NewLazyDLL("shell32.dll")
	advapi32 = syscall.NewLazyDLL("advapi32.dll")

	procGetModuleHandleW              = kernel32.NewProc("GetModuleHandleW")
	procSetThreadExecutionState       = kernel32.NewProc("SetThreadExecutionState")
	procCreateMutexW                  = kernel32.NewProc("CreateMutexW")
	procCloseHandle                   = kernel32.NewProc("CloseHandle")
	procSetProcessDpiAwarenessContext = user32.NewProc("SetProcessDpiAwarenessContext")
	procSetProcessDPIAware            = user32.NewProc("SetProcessDPIAware")
	procRegisterClassExW              = user32.NewProc("RegisterClassExW")
	procCreateWindowExW               = user32.NewProc("CreateWindowExW")
	procFindWindowW                   = user32.NewProc("FindWindowW")
	procDestroyWindow                 = user32.NewProc("DestroyWindow")
	procDefWindowProcW                = user32.NewProc("DefWindowProcW")
	procGetMessageW                   = user32.NewProc("GetMessageW")
	procPeekMessageW                  = user32.NewProc("PeekMessageW")
	procTranslateMessage              = user32.NewProc("TranslateMessage")
	procDispatchMessageW              = user32.NewProc("DispatchMessageW")
	procPostQuitMessage               = user32.NewProc("PostQuitMessage")
	procPostMessageW                  = user32.NewProc("PostMessageW")
	procGetCursorPos                  = user32.NewProc("GetCursorPos")
	procGetAsyncKeyState              = user32.NewProc("GetAsyncKeyState")
	procGetKeyState                   = user32.NewProc("GetKeyState")
	procGetWindowThreadProcessId      = user32.NewProc("GetWindowThreadProcessId")
	procGetKeyboardLayout             = user32.NewProc("GetKeyboardLayout")
	procToUnicodeEx                   = user32.NewProc("ToUnicodeEx")
	procGetAncestor                   = user32.NewProc("GetAncestor")
	procRegisterRawInputDevices       = user32.NewProc("RegisterRawInputDevices")
	procGetRawInputData               = user32.NewProc("GetRawInputData")
	procSendMessageW                  = user32.NewProc("SendMessageW")
	procShowWindow                    = user32.NewProc("ShowWindow")
	procIsWindowVisible               = user32.NewProc("IsWindowVisible")
	procMessageBoxW                   = user32.NewProc("MessageBoxW")
	procLoadIconW                     = user32.NewProc("LoadIconW")
	procLoadImageW                    = user32.NewProc("LoadImageW")
	procGetSystemMetrics              = user32.NewProc("GetSystemMetrics")
	procSetTimer                      = user32.NewProc("SetTimer")
	procKillTimer                     = user32.NewProc("KillTimer")
	procGetWindowRect                 = user32.NewProc("GetWindowRect")
	procSetCursorPos                  = user32.NewProc("SetCursorPos")
	procSendInput                     = user32.NewProc("SendInput")
	procMapVirtualKeyW                = user32.NewProc("MapVirtualKeyW")
	procRegisterHotKey                = user32.NewProc("RegisterHotKey")
	procUnregisterHotKey              = user32.NewProc("UnregisterHotKey")
	procSetForegroundWindow           = user32.NewProc("SetForegroundWindow")
	procGetForegroundWindow           = user32.NewProc("GetForegroundWindow")
	procOpenInputDesktop              = user32.NewProc("OpenInputDesktop")
	procCloseDesktop                  = user32.NewProc("CloseDesktop")
	procCreatePopupMenu               = user32.NewProc("CreatePopupMenu")
	procAppendMenuW                   = user32.NewProc("AppendMenuW")
	procTrackPopupMenu                = user32.NewProc("TrackPopupMenu")
	procDestroyMenu                   = user32.NewProc("DestroyMenu")
	procTimeBeginPeriod               = winmm.NewProc("timeBeginPeriod")
	procTimeEndPeriod                 = winmm.NewProc("timeEndPeriod")
	procShellNotifyIconW              = shell32.NewProc("Shell_NotifyIconW")
	procRegOpenKeyExW                 = advapi32.NewProc("RegOpenKeyExW")
	procRegSetValueExW                = advapi32.NewProc("RegSetValueExW")
	procRegDeleteValueW               = advapi32.NewProc("RegDeleteValueW")
	procRegCloseKey                   = advapi32.NewProc("RegCloseKey")
)

type rect struct {
	left, top, right, bottom int32
}

type point struct {
	x, y int32
}

type winMsg struct {
	hwnd    uintptr
	message uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	pt      point
}

func utf16Ptr(s string) *uint16 {
	p, err := syscall.UTF16PtrFromString(s)
	if err != nil {
		// Constant UI strings are valid UTF-8. A failure here is a programming error.
		panic(err)
	}
	return p
}

func messageBox(owner uintptr, title, text string) {
	t := utf16Ptr(title)
	b := utf16Ptr(text)
	const mbIconWarning = 0x30
	procMessageBoxW.Call(owner, uintptr(unsafe.Pointer(b)), uintptr(unsafe.Pointer(t)), mbIconWarning)
	runtime.KeepAlive(t)
	runtime.KeepAlive(b)
}

func postMessage(hwnd uintptr, msg, wParam, lParam uintptr) {
	if hwnd == 0 {
		return
	}
	procPostMessageW.Call(hwnd, msg, wParam, lParam)
}

// isDesktopUnlocked checks whether the interactive input desktop is available
// (returns false when the workstation is locked or on the UAC secure desktop).
func isDesktopUnlocked() bool {
	if procOpenInputDesktop.Find() != nil {
		return true
	}
	h, _, _ := procOpenInputDesktop.Call(0, 0, 0x0100) // DESKTOP_SWITCHDESKTOP
	if h == 0 {
		return false
	}
	procCloseDesktop.Call(h)
	return true
}

// setKeepAwake toggles ES_SYSTEM_REQUIRED on the calling thread so Windows does
// not enter sleep while active schedules are waiting.
func setKeepAwake(on bool) {
	const (
		esContinuous     = 0x80000000
		esSystemRequired = 0x00000001
	)
	flags := uintptr(esContinuous)
	if on {
		flags |= esSystemRequired
	}
	procSetThreadExecutionState.Call(flags)
}

// setStartWithWindows adds or removes Click in HKCU\Software\Microsoft\Windows\CurrentVersion\Run.
func setStartWithWindows(enable bool, exePath string) error {
	const (
		hkeyCurrentUser = 0x80000001
		keySetValue     = 0x0002
		regSz           = 1
	)
	subKey := utf16Ptr(`Software\Microsoft\Windows\CurrentVersion\Run`)
	var hKey uintptr
	r, _, _ := procRegOpenKeyExW.Call(
		hkeyCurrentUser,
		uintptr(unsafe.Pointer(subKey)),
		0,
		keySetValue,
		uintptr(unsafe.Pointer(&hKey)),
	)
	runtime.KeepAlive(subKey)
	if r != 0 {
		return syscall.Errno(r)
	}
	defer procRegCloseKey.Call(hKey)

	valName := utf16Ptr("ClickMacroApp")
	defer runtime.KeepAlive(valName)
	if !enable {
		procRegDeleteValueW.Call(hKey, uintptr(unsafe.Pointer(valName)))
		return nil
	}
	quoted := `"` + exePath + `"`
	u16, err := syscall.UTF16FromString(quoted)
	if err != nil {
		return err
	}
	r2, _, _ := procRegSetValueExW.Call(
		hKey,
		uintptr(unsafe.Pointer(valName)),
		0,
		regSz,
		uintptr(unsafe.Pointer(&u16[0])),
		uintptr(len(u16)*2),
	)
	runtime.KeepAlive(u16)
	if r2 != 0 {
		return syscall.Errno(r2)
	}
	return nil
}
