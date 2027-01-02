//go:build windows

package main

import (
	"runtime"
	"unsafe"
)

const (
	nimAdd    = 0x00000000
	nimModify = 0x00000001
	nimDelete = 0x00000002

	nifMessage = 0x00000001
	nifIcon    = 0x00000002
	nifTip     = 0x00000004
	nifInfo    = 0x00000010

	niifUser             = 0x00000004
	niifRespectQuietTime = 0x00000080

	ninBalloonUserClick = 0x0405

	wmLButtonUp     = 0x0202
	wmLButtonDblClk = 0x0203
	wmRButtonUp     = 0x0205

	trayCmdOpen        = 1001
	trayCmdAddWidget   = 1002
	trayCmdRefreshAll  = 1003
	trayCmdToggleHide  = 1004
	trayCmdToggleLock  = 1005
	trayCmdExit        = 1006
	trayCmdPeek        = 1007
	trayCmdUpdate      = 1008
	trayCmdProfileBase = 1100
)

type notifyIconDataW struct {
	cbSize           uint32
	hWnd             uintptr
	uID              uint32
	uFlags           uint32
	uCallbackMessage uint32
	hIcon            uintptr
	szTip            [128]uint16
	dwState          uint32
	dwStateMask      uint32
	szInfo           [256]uint16
	uVersion         uint32
	szInfoTitle      [64]uint16
	dwInfoFlags      uint32
	guidItem         [16]byte
	hBalloonIcon     uintptr
}

type trayIcon struct {
	hwnd  uintptr
	icon  uintptr
	tip   string
	added bool
}

func (t *trayIcon) notifyData() notifyIconDataW {
	var nid notifyIconDataW
	nid.cbSize = uint32(unsafe.Sizeof(nid))
	nid.hWnd = t.hwnd
	nid.uID = 1
	nid.uFlags = nifMessage | nifIcon | nifTip
	nid.uCallbackMessage = wmTrayCallback
	nid.hIcon = t.icon
	copyUTF16(nid.szTip[:], t.tip)
	return nid
}

func (t *trayIcon) init(hwnd, icon uintptr, tip string) bool {
	t.hwnd = hwnd
	t.icon = icon
	t.tip = tip
	return t.add()
}

func (t *trayIcon) add() bool {
	if t.hwnd == 0 {
		return false
	}
	nid := t.notifyData()
	r, _, _ := procShellNotifyIconW.Call(nimAdd, uintptr(unsafe.Pointer(&nid)))
	runtime.KeepAlive(&nid)
	t.added = r != 0
	return t.added
}

func (t *trayIcon) restore() bool {
	if t.hwnd == 0 {
		return false
	}
	if t.add() {
		return true
	}
	nid := t.notifyData()
	r, _, _ := procShellNotifyIconW.Call(nimModify, uintptr(unsafe.Pointer(&nid)))
	runtime.KeepAlive(&nid)
	t.added = r != 0
	return t.added
}

func (t *trayIcon) showNotification(title, body string) bool {
	if !t.added || t.hwnd == 0 {
		return false
	}
	nid := t.notifyData()
	nid.uFlags |= nifInfo
	copyUTF16(nid.szInfoTitle[:], title)
	copyUTF16(nid.szInfo[:], body)
	nid.dwInfoFlags = niifUser | niifRespectQuietTime
	nid.hBalloonIcon = t.icon
	r, _, _ := procShellNotifyIconW.Call(nimModify, uintptr(unsafe.Pointer(&nid)))
	runtime.KeepAlive(&nid)
	return r != 0
}

func (t *trayIcon) remove() {
	if !t.added || t.hwnd == 0 {
		return
	}
	var nid notifyIconDataW
	nid.cbSize = uint32(unsafe.Sizeof(nid))
	nid.hWnd = t.hwnd
	nid.uID = 1
	_, _, _ = procShellNotifyIconW.Call(nimDelete, uintptr(unsafe.Pointer(&nid)))
	runtime.KeepAlive(&nid)
	t.added = false
}

func showTrayMenu(hwnd uintptr, allHidden, allLocked, peekActive bool, peekHotkey string, profiles []LayoutProfile, activeProfile string, updateVersion string) uint32 {
	menu, _, _ := procCreatePopupMenu.Call()
	if menu == 0 {
		return 0
	}
	defer procDestroyMenu.Call(menu)

	if updateVersion != "" {
		appendMenuItem(menu, mfString, trayCmdUpdate, "Update Available (v"+updateVersion+")...")
		_, _, _ = procAppendMenuW.Call(menu, mfSeparator, 0, 0)
	}
	appendMenuItem(menu, mfString, trayCmdOpen, "Open Scripted Manager")
	appendMenuItem(menu, mfString, trayCmdAddWidget, "Add Widget...")
	peekLabel := "Peek Widgets"
	if peekActive {
		peekLabel = "Exit Widget Peek"
	} else if peekHotkey != "" {
		peekLabel = "Peek Widgets (" + peekHotkey + ")"
	}
	peekFlags := uintptr(mfString)
	if peekActive {
		peekFlags |= mfChecked
	}
	appendMenuItem(menu, peekFlags, trayCmdPeek, peekLabel)
	_, _, _ = procAppendMenuW.Call(menu, mfSeparator, 0, 0)
	appendMenuItem(menu, mfString, trayCmdRefreshAll, "Refresh All Widgets")
	hideLabel := "Hide All Widgets"
	if allHidden {
		hideLabel = "Show All Widgets"
	}
	appendMenuItem(menu, mfString, trayCmdToggleHide, hideLabel)
	lockFlags := uintptr(mfString)
	if allLocked {
		lockFlags |= mfChecked
	}
	appendMenuItem(menu, lockFlags, trayCmdToggleLock, "Lock All Widgets")
	if len(profiles) > 0 {
		profMenu, _, _ := procCreatePopupMenu.Call()
		if profMenu != 0 {
			for i, p := range profiles {
				fl := uintptr(mfString)
				if p.ID == activeProfile {
					fl |= mfChecked
				}
				appendMenuItem(profMenu, fl, uintptr(trayCmdProfileBase+i), p.Name)
			}
			appendMenuItem(menu, mfPopup, profMenu, "Profiles")
		}
	}
	_, _, _ = procAppendMenuW.Call(menu, mfSeparator, 0, 0)
	appendMenuItem(menu, mfString, trayCmdExit, "Exit Scripted")

	var pt winPoint
	_, _, _ = procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	_, _, _ = procSetForegroundWindow.Call(hwnd)
	cmd, _, _ := procTrackPopupMenu.Call(
		menu,
		tpmReturnCmd|tpmRightBtn,
		uintptr(pt.X),
		uintptr(pt.Y),
		0,
		hwnd,
		0,
	)
	return uint32(cmd)
}

func appendMenuItem(menu, flags, id uintptr, label string) {
	p := utf16Ptr(label)
	_, _, _ = procAppendMenuW.Call(menu, flags, id, uintptr(unsafe.Pointer(p)))
	runtime.KeepAlive(p)
}
