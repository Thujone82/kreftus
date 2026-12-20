//go:build windows

package main

import (
	"bytes"
	"fmt"
	"image"
	"image/png"
	"syscall"
	"time"
	"unsafe"
)

const (
	cfDIB   = 8
	cfDIBV5 = 17
)

var (
	user32                         = syscall.NewLazyDLL("user32.dll")
	kernel32                       = syscall.NewLazyDLL("kernel32.dll")
	procIsClipboardFormatAvailable = user32.NewProc("IsClipboardFormatAvailable")
	procOpenClipboard              = user32.NewProc("OpenClipboard")
	procCloseClipboard             = user32.NewProc("CloseClipboard")
	procGetClipboardData           = user32.NewProc("GetClipboardData")
	procRegisterClipboardFormatW   = user32.NewProc("RegisterClipboardFormatW")
	procGlobalLock                 = kernel32.NewProc("GlobalLock")
	procGlobalUnlock               = kernel32.NewProc("GlobalUnlock")
	procGlobalSize                 = kernel32.NewProc("GlobalSize")
	procRtlMoveMemory              = kernel32.NewProc("RtlMoveMemory")

	cfPNG uintptr
)

func init() {
	if ptr, err := syscall.UTF16PtrFromString("PNG"); err == nil {
		r, _, _ := procRegisterClipboardFormatW.Call(uintptr(unsafe.Pointer(ptr)))
		cfPNG = r
	}
}

func isClipboardFormatAvailable(format uintptr) bool {
	if format == 0 {
		return false
	}
	r, _, _ := procIsClipboardFormatAvailable.Call(format)
	return r != 0
}

func readClipboardBytes(format uintptr) ([]byte, bool) {
	if format == 0 {
		return nil, false
	}
	hData, _, _ := procGetClipboardData.Call(format)
	if hData == 0 {
		return nil, false
	}
	size, _, _ := procGlobalSize.Call(hData)
	if size == 0 || size > 128*1024*1024 {
		return nil, false
	}
	lockPtr, _, _ := procGlobalLock.Call(hData)
	if lockPtr == 0 {
		return nil, false
	}
	defer procGlobalUnlock.Call(hData)

	buf := make([]byte, size)
	procRtlMoveMemory.Call(uintptr(unsafe.Pointer(&buf[0])), lockPtr, size)
	return buf, true
}

func getImageFromWindowsClipboard() (image.Image, error) {
	// Fast-path: return immediately in microseconds when clipboard holds no image.
	hasPNG := isClipboardFormatAvailable(cfPNG)
	hasDIBV5 := isClipboardFormatAvailable(cfDIBV5)
	hasDIB := isClipboardFormatAvailable(cfDIB)
	if !hasPNG && !hasDIBV5 && !hasDIB {
		return nil, fmt.Errorf("no image on clipboard")
	}

	opened := false
	for i := 0; i < 5; i++ {
		r, _, _ := procOpenClipboard.Call(0)
		if r != 0 {
			opened = true
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if !opened {
		return nil, fmt.Errorf("clipboard is busy")
	}
	defer procCloseClipboard.Call()

	if hasPNG {
		if buf, ok := readClipboardBytes(cfPNG); ok {
			if img, err := png.Decode(bytes.NewReader(buf)); err == nil {
				return img, nil
			}
		}
	}
	if hasDIB {
		if buf, ok := readClipboardBytes(cfDIB); ok {
			if img, err := decodeDIB(buf); err == nil {
				return img, nil
			}
		}
	}
	if hasDIBV5 {
		if buf, ok := readClipboardBytes(cfDIBV5); ok {
			if img, err := decodeDIB(buf); err == nil {
				return img, nil
			}
		}
	}
	return nil, fmt.Errorf("no image on clipboard")
}
