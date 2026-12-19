//go:build windows

package main

import (
	"fmt"
	"runtime"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"
)

// Recording polls the cursor, mouse buttons, and keyboard from a normal goroutine,
// and captures scroll wheel events on a separate dedicated raw-input message-only thread.
// A low-level hook, or raw input handled on the WebView2 UI thread, both stall the
// main message loop and mark the window "Not Responding".

const (
	vkLButton  = 0x01
	vkRButton  = 0x02
	vkMButton  = 0x04
	vkXButton1 = 0x05
	vkXButton2 = 0x06

	wmInput        = 0x00FF
	gaRoot         = 2
	ridInput       = 0x10000003
	rimTypeMouse   = 0
	riMouseWheel   = 0x0400
	ridevRemove    = 0x00000001
	ridevInputSink = 0x00000100
	hwndMessage    = ^uintptr(2) // HWND_MESSAGE = (HWND)-3
)

type rawInputDevice struct {
	usUsagePage uint16
	usUsage     uint16
	dwFlags     uint32
	hwndTarget  uintptr
}

type rawInputHeader struct {
	dwType  uint32
	dwSize  uint32
	hDevice uintptr
	wParam  uintptr
}

type rawMouse struct {
	usFlags            uint16
	pad                uint16
	usButtonFlags      uint16
	usButtonData       uint16
	ulRawButtons       uint32
	lLastX             int32
	lLastY             int32
	ulExtraInformation uint32
}

type rawInputMouse struct {
	header rawInputHeader
	mouse  rawMouse
}

type recorder struct {
	started     time.Time
	stopCh      chan struct{}
	doneCh      chan struct{}
	wheelHwnd   atomic.Uintptr
	wheelDoneCh chan struct{}
}

var (
	wheelClassOnce sync.Once
	wheelClassCB   uintptr
	wheelClassName = utf16Ptr("ClickRawWheelSink")
	wheelActiveRec *recorder
	wheelRecMu     sync.Mutex
)

var (
	recMu      sync.Mutex
	rawSlots   [maxRecordEvents]RawEvent
	rawN       int
	recOn      bool
	recMouse   = true
	recKeys    = true
	recHwnd    uintptr
	recStart   time.Time
	haveCursor bool
	curX, curY int32
	winL       int32
	winT       int32
	winR       int32
	winB       int32
)

func (r *recorder) start(hwnd uintptr) error {
	return r.startWithOptions(hwnd, true, true)
}

func (r *recorder) startWithOptions(hwnd uintptr, captureMouse, captureKeys bool) error {
	recMu.Lock()
	if recOn {
		recMu.Unlock()
		return fmt.Errorf("recording is already active")
	}
	rawN = 0
	haveCursor = false
	recStart = time.Now()
	r.started = recStart
	recOn = true
	recMouse = captureMouse
	recKeys = captureKeys
	recHwnd = hwnd
	recMu.Unlock()
	updateRecordedWindow(hwnd)

	r.stopCh = make(chan struct{})
	r.doneCh = make(chan struct{})
	go pollInput(r.stopCh, r.doneCh)

	if captureMouse {
		r.wheelDoneCh = make(chan struct{})
		r.wheelHwnd.Store(0)
		go r.pollWheel(r.wheelDoneCh)
	}
	return nil
}

func updateRecordedWindow(hwnd uintptr) {
	var rc rect
	if hwnd != 0 {
		vis, _, _ := procIsWindowVisible.Call(hwnd)
		if vis != 0 {
			procGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&rc)))
		}
	}
	recMu.Lock()
	winL, winT, winR, winB = rc.left, rc.top, rc.right, rc.bottom
	recMu.Unlock()
}

func (r *recorder) stop() []RawEvent {
	if r.stopCh != nil {
		select {
		case <-r.stopCh:
		default:
			close(r.stopCh)
		}
		select {
		case <-r.doneCh:
		case <-time.After(300 * time.Millisecond):
		}
		r.stopCh = nil
		r.doneCh = nil
	}
	if r.wheelDoneCh != nil {
		if h := r.wheelHwnd.Swap(0); h != 0 {
			postMessage(h, wmClose, 0, 0)
		}
		select {
		case <-r.wheelDoneCh:
		case <-time.After(300 * time.Millisecond):
		}
		r.wheelDoneCh = nil
	}
	recMu.Lock()
	defer recMu.Unlock()
	recOn = false
	n := rawN
	if n > maxRecordEvents {
		n = maxRecordEvents
	}
	if n < 0 {
		n = 0
	}
	out := make([]RawEvent, n)
	copy(out, rawSlots[:n])
	rawN = 0
	haveCursor = false
	recStart = time.Time{}
	r.started = time.Time{}
	return out
}

func (r *recorder) snapshot() (n int, length, elapsed time.Duration, on bool) {
	recMu.Lock()
	defer recMu.Unlock()
	on = recOn
	n = rawN
	if n > maxRecordEvents {
		n = maxRecordEvents
	}
	if !recStart.IsZero() {
		elapsed = time.Since(recStart)
	}
	if n <= 0 {
		return 0, 0, elapsed, on
	}
	length = time.Duration(rawSlots[n-1].Tick-rawSlots[0].Tick) * time.Millisecond
	return n, length, elapsed, on
}

// isPolledVK reports whether vk should be polled as a keyboard key.
// Generic Shift/Ctrl/Alt (0x10..0x12) are skipped in favor of their L/R variants (0xA0..0xA5)
// so each modifier press produces a single KeyDown/KeyUp pair.
func isPolledVK(vk uint16) bool {
	if vk < 0x08 || vk > 0xFE {
		return false
	}
	switch vk {
	case vkShift, vkControl, vkMenu:
		return false
	case 0x0A, 0x0B, 0x0E, 0x0F, 0x16, 0x1A, 0x3A, 0x3B, 0x3C, 0x3D, 0x3E, 0x3F, 0x40:
		return false
	case 0x5E, 0x88, 0x89, 0x8A, 0x8B, 0x8C, 0x8D, 0x8E, 0x8F:
		return false
	case 0x97, 0x98, 0x99, 0x9A, 0x9B, 0x9C, 0x9D, 0x9E, 0x9F:
		return false
	case 0xB8, 0xB9, 0xE0, 0xE1, 0xE3, 0xE4, 0xE6, 0xE8:
		return false
	default:
		return true
	}
}

func pollInput(stop <-chan struct{}, done chan<- struct{}) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer close(done)
	procTimeBeginPeriod.Call(1)
	defer procTimeEndPeriod.Call(1)
	// Drop the "pressed since last call" bit from before recording started,
	// and initialize current key states so held start-hotkey keys aren't recorded.
	readKey(vkLButton)
	readKey(vkRButton)
	readKey(vkMButton)
	var keyWas [256]bool
	for vk := uint16(0x08); vk <= 0xFE; vk++ {
		if isPolledVK(vk) {
			ks := readKey(uintptr(vk))
			keyWas[vk] = ks.down
		}
	}
	var left, right, middle bool
	ticker := time.NewTicker(4 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-stop:
			// Perform one final sample before exiting so an action completed right
			// before stopping is never missed.
			sampleInput(left, right, middle, &keyWas)
			return
		case <-ticker.C:
			left, right, middle = sampleInput(left, right, middle, &keyWas)
		}
	}
}

func sampleInput(left, right, middle bool, keyWas *[256]bool) (bool, bool, bool) {
	var pt point
	ret, _, _ := procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	if ret == 0 {
		return left, right, middle
	}
	l := readKey(vkLButton)
	r := readKey(vkRButton)
	m := readKey(vkMButton)

	fg, _, _ := procGetForegroundWindow.Call()

	recMu.Lock()
	if !recOn {
		recMu.Unlock()
		return left, right, middle
	}
	doMouse := recMouse
	doKeys := recKeys
	selfHwnd := recHwnd
	tick := uint32(time.Since(recStart) / time.Millisecond)
	curX, curY = pt.x, pt.y
	haveCursor = true
	if doMouse {
		left = applyKey(left, l, LeftDown, LeftUp, pt.x, pt.y, tick)
		right = applyKey(right, r, RightDown, RightUp, pt.x, pt.y, tick)
		middle = applyKey(middle, m, MiddleDown, MiddleUp, pt.x, pt.y, tick)
	}
	recMu.Unlock()

	if !doKeys {
		return left, right, middle
	}
	// Ignore keystrokes typed while the Click window (or any child WebView2 window) is in the foreground.
	if selfHwnd != 0 && fg != 0 {
		fgRoot, _, _ := procGetAncestor.Call(fg, gaRoot)
		if fg == selfHwnd || fgRoot == selfHwnd {
			for vk := uint16(0x08); vk <= 0xFE; vk++ {
				if isPolledVK(vk) {
					ks := readKey(uintptr(vk))
					keyWas[vk] = ks.down
				}
			}
			return left, right, middle
		}
	}

	var kSamples [256]keySample
	for vk := uint16(0x08); vk <= 0xFE; vk++ {
		if isPolledVK(vk) {
			kSamples[vk] = readKey(uintptr(vk))
		}
	}

	shiftDown := kSamples[vkLShift].down || kSamples[vkRShift].down
	ctrlAltWinDown := kSamples[vkLControl].down || kSamples[vkRControl].down ||
		kSamples[vkLMenu].down || kSamples[vkRMenu].down ||
		kSamples[vkLWin].down || kSamples[vkRWin].down

	recMu.Lock()
	defer recMu.Unlock()
	if !recOn {
		return left, right, middle
	}
	// Process modifiers first so chord state is up to date before non-modifier keys on the same tick.
	for vk := uint16(0x08); vk <= 0xFE; vk++ {
		if isPolledVK(vk) && isModifierVK(vk) {
			keyWas[vk] = applyVK(keyWas[vk], kSamples[vk], vk, 0, tick)
		}
	}
	for vk := uint16(0x08); vk <= 0xFE; vk++ {
		if isPolledVK(vk) && !isModifierVK(vk) {
			var ch rune
			if (kSamples[vk].down && !keyWas[vk]) || (!kSamples[vk].down && !keyWas[vk] && kSamples[vk].pressed) {
				ch = resolveTypedRune(vk, fg, shiftDown, ctrlAltWinDown)
			}
			keyWas[vk] = applyVK(keyWas[vk], kSamples[vk], vk, ch, tick)
		}
	}
	return left, right, middle
}

type keySample struct {
	down    bool
	pressed bool
}

func readKey(vk uintptr) keySample {
	r, _, _ := procGetAsyncKeyState.Call(vk)
	v := uint16(r)
	return keySample{down: v&0x8000 != 0, pressed: v&0x0001 != 0}
}

func applyKey(was bool, k keySample, downKind, upKind Kind, x, y int32, tick uint32) bool {
	switch {
	case k.down && !was:
		if !appendSample(downKind, x, y, 0, tick) {
			return false
		}
	case !k.down && was:
		appendSample(upKind, x, y, 0, tick)
	case !k.down && !was && k.pressed:
		if appendSample(downKind, x, y, 0, tick) {
			appendSample(upKind, x, y, 0, tick)
		}
	}
	return k.down
}

func applyVK(was bool, k keySample, vk uint16, ch rune, tick uint32) bool {
	switch {
	case k.down && !was:
		appendKeySample(KeyDown, vk, ch, tick)
	case !k.down && was:
		appendKeySample(KeyUp, vk, 0, tick)
	case !k.down && !was && k.pressed:
		appendKeySample(KeyDown, vk, ch, tick)
		appendKeySample(KeyUp, vk, 0, tick)
	}
	return k.down
}

// resolveTypedRune translates vk using the foreground window's keyboard layout
// and current Shift/CapsLock state without mutating dead-key state.
func resolveTypedRune(vk uint16, fgHwnd uintptr, shiftDown, ctrlAltWinDown bool) rune {
	if ctrlAltWinDown || isModifierVK(vk) {
		return 0
	}
	var keyState [256]byte
	if shiftDown {
		keyState[vkShift] = 0x80
	}
	if caps, _, _ := procGetKeyState.Call(uintptr(vkCapital)); caps&0x0001 != 0 {
		keyState[vkCapital] = 0x01
	}
	scan, _, _ := procMapVirtualKeyW.Call(uintptr(vk), 0)
	var tid uintptr
	if fgHwnd != 0 {
		tid, _, _ = procGetWindowThreadProcessId.Call(fgHwnd, 0)
	}
	hkl, _, _ := procGetKeyboardLayout.Call(tid)
	var outBuf [4]uint16
	// Flag 0x0004 (Win10 1607+) avoids disturbing dead-key state.
	ret, _, _ := procToUnicodeEx.Call(
		uintptr(vk),
		scan,
		uintptr(unsafe.Pointer(&keyState[0])),
		uintptr(unsafe.Pointer(&outBuf[0])),
		uintptr(len(outBuf)),
		0x0004,
		hkl,
	)
	runtime.KeepAlive(&keyState)
	runtime.KeepAlive(&outBuf)
	if int32(ret) == 1 && outBuf[0] >= 0x20 {
		return rune(outBuf[0])
	}
	return 0
}

// notePointer is the test entry for pointer samples. flags uses the same
// RI_MOUSE_* bits as a raw packet: down/up edges and wheel.
func notePointer(x, y int32, flags uint16, wheel int16) {
	if !recOn {
		return
	}
	curX, curY = x, y
	haveCursor = true
	tick := uint32(time.Since(recStart) / time.Millisecond)
	if flags&0x0001 != 0 {
		appendSample(LeftDown, x, y, 0, tick)
	}
	if flags&0x0002 != 0 {
		appendSample(LeftUp, x, y, 0, tick)
	}
	if flags&0x0004 != 0 {
		appendSample(RightDown, x, y, 0, tick)
	}
	if flags&0x0008 != 0 {
		appendSample(RightUp, x, y, 0, tick)
	}
	if flags&0x0010 != 0 {
		appendSample(MiddleDown, x, y, 0, tick)
	}
	if flags&0x0020 != 0 {
		appendSample(MiddleUp, x, y, 0, tick)
	}
	if flags&0x0400 != 0 {
		appendSample(Wheel, x, y, int32(wheel), tick)
	}
}

func appendSample(kind Kind, x, y, wheel int32, tick uint32) bool {
	if !recOn {
		return false
	}
	// Never discard a button-up event if its button-down started outside the Click window;
	// otherwise moving the cursor onto the Click window to press Stop would eat the final action.
	if kind != Move && kind != LeftUp && kind != RightUp && kind != MiddleUp && pointInRecordedWindow(x, y) {
		return false
	}
	if rawN >= maxRecordEvents || time.Since(recStart) >= maxRecordDuration {
		recOn = false
		return false
	}
	rawSlots[rawN] = RawEvent{Tick: tick, Kind: kind, X: x, Y: y, Wheel: wheel}
	rawN++
	return true
}

func appendKeySample(kind Kind, vk uint16, ch rune, tick uint32) {
	if !recOn {
		return
	}
	if rawN >= maxRecordEvents || time.Since(recStart) >= maxRecordDuration {
		recOn = false
		return
	}
	rawSlots[rawN] = RawEvent{Tick: tick, Kind: kind, VK: vk, Rune: ch}
	rawN++
}

func (r *recorder) pollWheel(done chan<- struct{}) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer close(done)

	inst, _, _ := procGetModuleHandleW.Call(0)
	wheelClassOnce.Do(func() {
		wheelClassCB = syscall.NewCallback(wheelSinkWndProc)
		wc := wndClassEx{
			cbSize:        uint32(unsafe.Sizeof(wndClassEx{})),
			lpfnWndProc:   wheelClassCB,
			hInstance:     inst,
			lpszClassName: wheelClassName,
		}
		procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))
		runtime.KeepAlive(&wc)
	})

	wheelRecMu.Lock()
	wheelActiveRec = r
	wheelRecMu.Unlock()
	defer func() {
		wheelRecMu.Lock()
		if wheelActiveRec == r {
			wheelActiveRec = nil
		}
		wheelRecMu.Unlock()
	}()

	title := utf16Ptr("ClickRawWheelSink")
	hwnd, _, _ := procCreateWindowExW.Call(
		0,
		uintptr(unsafe.Pointer(wheelClassName)),
		uintptr(unsafe.Pointer(title)),
		0,
		0, 0, 0, 0,
		hwndMessage, 0, inst, 0,
	)
	runtime.KeepAlive(title)
	if hwnd == 0 {
		return
	}
	r.wheelHwnd.Store(hwnd)

	rid := rawInputDevice{
		usUsagePage: 1, // HID_USAGE_PAGE_GENERIC
		usUsage:     2, // HID_USAGE_GENERIC_MOUSE
		dwFlags:     ridevInputSink,
		hwndTarget:  hwnd,
	}
	regOK, _, _ := procRegisterRawInputDevices.Call(
		uintptr(unsafe.Pointer(&rid)),
		1,
		unsafe.Sizeof(rid),
	)
	runtime.KeepAlive(&rid)
	if regOK == 0 {
		procDestroyWindow.Call(hwnd)
		r.wheelHwnd.Store(0)
		return
	}

	var m winMsg
	for {
		ret, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(ret) <= 0 {
			break
		}
		procTranslateMessage.Call(uintptr(unsafe.Pointer(&m)))
		procDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}
}

func wheelSinkWndProc(hwnd, msg, wParam, lParam uintptr) uintptr {
	switch msg {
	case wmInput:
		var raw rawInputMouse
		size := uint32(unsafe.Sizeof(raw))
		ret, _, _ := procGetRawInputData.Call(
			lParam,
			ridInput,
			uintptr(unsafe.Pointer(&raw)),
			uintptr(unsafe.Pointer(&size)),
			unsafe.Sizeof(rawInputHeader{}),
		)
		runtime.KeepAlive(&raw)
		if int32(ret) > 0 && raw.header.dwType == rimTypeMouse && (raw.mouse.usButtonFlags&riMouseWheel) != 0 {
			delta := int16(raw.mouse.usButtonData)
			if delta != 0 {
				x, y, ok := cursorPos()
				if ok {
					recMu.Lock()
					if recOn && recMouse {
						tick := uint32(time.Since(recStart) / time.Millisecond)
						appendSample(Wheel, x, y, int32(delta), tick)
					}
					recMu.Unlock()
				}
			}
		}
		return 0
	case wmClose:
		rid := rawInputDevice{
			usUsagePage: 1,
			usUsage:     2,
			dwFlags:     ridevRemove,
			hwndTarget:  0,
		}
		procRegisterRawInputDevices.Call(
			uintptr(unsafe.Pointer(&rid)),
			1,
			unsafe.Sizeof(rid),
		)
		runtime.KeepAlive(&rid)
		procDestroyWindow.Call(hwnd)
		procPostQuitMessage.Call(0)
		return 0
	}
	ret, _, _ := procDefWindowProcW.Call(hwnd, msg, wParam, lParam)
	return ret
}

func pointInRecordedWindow(x, y int32) bool {
	return x >= winL && x < winR && y >= winT && y < winB
}

// PickNextClick waits until the user presses the left mouse button anywhere on screen
// (or abort is closed / timeout expires) and returns the clicked physical screen pixel.
func PickNextClick(abort <-chan struct{}, timeout time.Duration) (int32, int32, bool) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	readKey(vkLButton)
	readKey(vkEscape)
	deadline := time.Now().Add(timeout)
	wasDown := readKey(vkLButton).down
	ticker := time.NewTicker(8 * time.Millisecond)
	defer ticker.Stop()
	for time.Now().Before(deadline) {
		select {
		case <-abort:
			return 0, 0, false
		case <-ticker.C:
			if readKey(vkEscape).down {
				return 0, 0, false
			}
			ks := readKey(vkLButton)
			if (ks.down && !wasDown) || (!ks.down && !wasDown && ks.pressed) {
				x, y, ok := cursorPos()
				return x, y, ok
			}
			wasDown = ks.down
		}
	}
	return 0, 0, false
}
