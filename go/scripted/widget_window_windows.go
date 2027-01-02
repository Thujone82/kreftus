//go:build windows

package main

import (
	"encoding/json"
	"fmt"
	"math"
	"runtime"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"github.com/jchv/go-webview2/pkg/edge"
)

const (
	wMenuRefresh     = 2001
	wMenuEdit        = 2002
	wMenuResetSize   = 2003
	wMenuCenter      = 2011
	wMenuAllDesktops = 2012
	wMenuStackNext   = 2013
	wMenuStackPrev   = 2014
	wMenuStackPause  = 2015
	wMenuRefreshCard  = 2016
	wMenuClickThrough = 2017
	wMenuLockAsp      = 2004
	wMenuLockPos   = 2005
	wMenuLayerDesk = 2006
	wMenuLayerNorm = 2007
	wMenuLayerTop  = 2008
	wMenuOpenMgr   = 2009
	wMenuRemove    = 2010
	wMenuSizeBase  = 2100 // 2100..2100+len(SizeFormats)-1
)

type widgetWindow struct {
	id                string
	host              *winHost
	hwnd              uintptr
	chromium          *edge.Chromium
	cfg               WidgetConfig
	ready             bool
	suspended         bool
	surfaced          bool
	peeked            bool
	lastEffectiveLock bool
	pendingRefresh    bool
	surfaceGen        uint64
	hibernateGen      uint64

	dragActive       bool
	dragOriginCursor winPoint
	dragOriginRect   winRect
	dragSiblings     []RectI
	dragSnapped      bool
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
		var wvPtr uintptr
		hr, _, _ := syscall.SyscallN(vtbl[25], uintptr(ctrlPtr), uintptr(unsafe.Pointer(&wvPtr))) // GetCoreWebView2 (+1 temp ref)
		_, _, _ = syscall.SyscallN(vtbl[24], uintptr(ctrlPtr))                                    // ICoreWebView2Controller::Close
		if int32(hr) >= 0 && wvPtr != 0 {
			// Release temp GetCoreWebView2 ref plus the 2 refs retained by go-webview2's CreateCoreWebView2ControllerCompleted.
			releaseCOM(unsafe.Pointer(wvPtr))
			releaseCOM(unsafe.Pointer(wvPtr))
			releaseCOM(unsafe.Pointer(wvPtr))
		}
		_, _, _ = syscall.SyscallN(vtbl[2], uintptr(ctrlPtr)) // IUnknown::Release (controller ref retained by go-webview2)
	}
	if env := c.Environment(); env != nil {
		releaseCOM(unsafe.Pointer(env)) // IUnknown::Release (environment ref retained by go-webview2)
	}
}

func postWebMessage(c *edge.Chromium, msg string) bool {
	if c == nil {
		return false
	}
	ctrl := c.GetController()
	if ctrl == nil {
		return false
	}
	ctrlPtr := unsafe.Pointer(ctrl)
	ctrlVtbl := (*[26]uintptr)(unsafe.Pointer(*(*uintptr)(ctrlPtr)))
	var wvPtr uintptr
	hr, _, _ := syscall.SyscallN(ctrlVtbl[25], uintptr(ctrlPtr), uintptr(unsafe.Pointer(&wvPtr))) // GetCoreWebView2
	if int32(hr) < 0 || wvPtr == 0 {
		return false
	}
	defer releaseCOM(unsafe.Pointer(wvPtr))

	wvVtbl := (*[36]uintptr)(unsafe.Pointer(*(*uintptr)(unsafe.Pointer(wvPtr))))
	msgPtr := utf16Ptr(msg)
	hrPost, _, _ := syscall.SyscallN(wvVtbl[33], wvPtr, uintptr(unsafe.Pointer(msgPtr))) // PostWebMessageAsString
	runtime.KeepAlive(msgPtr)
	return int32(hrPost) >= 0
}

// iidICoreWebView2_3 = {A0D6DF20-3B92-416D-AA0C-437A9C727857}
var iidICoreWebView2_3 = comGUID{0xA0D6DF20, 0x3B92, 0x416D, [8]byte{0xAA, 0x0C, 0x43, 0x7A, 0x9C, 0x72, 0x78, 0x57}}

// iidICoreWebView2_19 = {6921F954-79B0-437F-A997-C85811897C68}
var iidICoreWebView2_19 = comGUID{0x6921F954, 0x79B0, 0x437F, [8]byte{0xA9, 0x97, 0xC8, 0x58, 0x11, 0x89, 0x7C, 0x68}}

const (
	webViewMemoryTargetNormal = 0
	webViewMemoryTargetLow    = 1
)

func queryWebViewInterface(c *edge.Chromium, iid *comGUID) uintptr {
	if c == nil || iid == nil {
		return 0
	}
	ctrl := c.GetController()
	if ctrl == nil {
		return 0
	}
	ctrlPtr := unsafe.Pointer(ctrl)
	ctrlVtbl := (*[26]uintptr)(unsafe.Pointer(*(*uintptr)(ctrlPtr)))
	var wvPtr uintptr
	hr, _, _ := syscall.SyscallN(ctrlVtbl[25], uintptr(ctrlPtr), uintptr(unsafe.Pointer(&wvPtr))) // GetCoreWebView2
	if int32(hr) < 0 || wvPtr == 0 {
		return 0
	}
	defer releaseCOM(unsafe.Pointer(wvPtr))

	wvVtbl := (*[3]uintptr)(unsafe.Pointer(*(*uintptr)(unsafe.Pointer(wvPtr))))
	var out uintptr
	hrQ, _, _ := syscall.SyscallN(wvVtbl[0], wvPtr, uintptr(unsafe.Pointer(iid)), uintptr(unsafe.Pointer(&out)))
	if int32(hrQ) < 0 || out == 0 {
		return 0
	}
	return out
}

func queryWebView2_3(c *edge.Chromium) uintptr {
	return queryWebViewInterface(c, &iidICoreWebView2_3)
}

// setWebViewMemoryTarget sets ICoreWebView2_19::MemoryUsageTargetLevel (vtable slot 120).
// Low (1) keeps JS timers, network requests, and live widget rendering active while trimming Blink/V8 caches.
func setWebViewMemoryTarget(c *edge.Chromium, low bool) {
	wv19 := queryWebViewInterface(c, &iidICoreWebView2_19)
	if wv19 == 0 {
		return
	}
	defer releaseCOM(unsafe.Pointer(wv19))
	level := uintptr(webViewMemoryTargetNormal)
	if low {
		level = uintptr(webViewMemoryTargetLow)
	}
	vtbl := (*[121]uintptr)(unsafe.Pointer(*(*uintptr)(unsafe.Pointer(wv19))))
	_, _, _ = syscall.SyscallN(vtbl[120], wv19, level) // ICoreWebView2_19::put_MemoryUsageTargetLevel
}

func suspendWebView(c *edge.Chromium) {
	wv3 := queryWebView2_3(c)
	if wv3 == 0 {
		return
	}
	defer releaseCOM(unsafe.Pointer(wv3))
	vtbl := (*[72]uintptr)(unsafe.Pointer(*(*uintptr)(unsafe.Pointer(wv3))))
	_, _, _ = syscall.SyscallN(vtbl[68], wv3, 0) // ICoreWebView2_3::TrySuspend(NULL)
}

func resumeWebView(c *edge.Chromium) {
	wv3 := queryWebView2_3(c)
	if wv3 == 0 {
		return
	}
	defer releaseCOM(unsafe.Pointer(wv3))
	vtbl := (*[72]uintptr)(unsafe.Pointer(*(*uintptr)(unsafe.Pointer(wv3))))
	_, _, _ = syscall.SyscallN(vtbl[69], wv3) // ICoreWebView2_3::Resume()
}

var (
	widgetWndMap   = map[uintptr]*widgetWindow{}
	widgetWndMu    sync.RWMutex
	widgetWndCb    uintptr
	widgetClassReg bool
)

func ensureWidgetClass(hInst uintptr) {
	if widgetClassReg {
		return
	}
	widgetWndCb = syscall.NewCallback(widgetWndProc)
	cursor, _, _ := procLoadCursorW.Call(0, idcArrow)
	darkBrush, _, _ := procCreateSolidBrush.Call(0x0020110B) // #0b1120 in BGR
	className := utf16Ptr("ScriptedWidgetWindow")
	wc := wndClassExW{
		CbSize:        uint32(unsafe.Sizeof(wndClassExW{})),
		LpfnWndProc:   widgetWndCb,
		HInstance:     hInst,
		HCursor:       cursor,
		HbrBackground: darkBrush,
		LpszClassName: className,
	}
	_, _, _ = procRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc)))
	runtime.KeepAlive(&wc)
	runtime.KeepAlive(className)
	widgetClassReg = true
}

func (h *winHost) createOrUpdateWidgetUI(w WidgetConfig) {
	shouldShow := h.shouldShowWidgetOnCurrentDesktop(w)

	ww, exists := h.widgets[w.ID]
	if !exists {
		if !shouldShow {
			return
		}
		var err error
		ww, err = h.spawnWidgetWindow(w)
		if err != nil {
			h.ctrl.AppendLog(w.ID, w.Name, "error", fmt.Sprintf("create widget window: %v", err))
			return
		}
		h.widgets[w.ID] = ww
		return
	}

	prevCfg := ww.cfg
	ww.cfg = w

	if !shouldShow {
		// If explicitly hidden (widget disabled or global "Hide All Widgets"), tear down immediately
		// so WebView2 processes can release 100% of DOM/canvas memory (and exit completely when all are hidden).
		if !w.Visible || h.ctrl.store.GetSettings().AllWidgetsHidden {
			ww.destroy()
			delete(h.widgets, w.ID)
			h.scheduleMemoryTrim(1500 * time.Millisecond)
			return
		}
		// Widget belongs to another Virtual Desktop: hide immediately for instant back-and-forth desktop
		// switching, then hibernate (destroy WebView2) if that desktop remains inactive for 20s.
		if ww.chromium != nil {
			_ = ww.chromium.Hide()
			if !ww.suspended {
				suspendWebView(ww.chromium)
				ww.suspended = true
			}
		}
		_, _, _ = procShowWindow.Call(ww.hwnd, swHide)
		ww.hibernateGen++
		gen := ww.hibernateGen
		wid := w.ID
		time.AfterFunc(20*time.Second, func() {
			h.dispatchUI(func() {
				cur, ok := h.widgets[wid]
				if !ok || cur != ww || cur.hwnd == 0 || cur.hibernateGen != gen {
					return
				}
				if !h.shouldShowWidgetOnCurrentDesktop(cur.cfg) {
					cur.destroy()
					delete(h.widgets, wid)
					h.scheduleMemoryTrim(1500 * time.Millisecond)
				}
			})
		})
		return
	}
	ww.hibernateGen++

	// Update geometry if size or position changed from Manager/Reset
	var curRect winRect
	_, _, _ = procGetWindowRect.Call(ww.hwnd, uintptr(unsafe.Pointer(&curRect)))
	curW := int(curRect.Right - curRect.Left)
	curH := int(curRect.Bottom - curRect.Top)
	if curW != w.Width || curH != w.Height || int(curRect.Left) != w.X || int(curRect.Top) != w.Y {
		_, _, _ = procSetWindowPos.Call(
			ww.hwnd,
			0,
			uintptr(w.X), uintptr(w.Y),
			uintptr(w.Width), uintptr(w.Height),
			swpNoZOrder|swpNoActivate,
		)
	}

	ww.applyVisualStyle()
	_, _, _ = procShowWindow.Call(ww.hwnd, swShowNoActivate)
	if ww.chromium != nil {
		if ww.suspended {
			resumeWebView(ww.chromium)
			ww.suspended = false
		}
		_ = ww.chromium.Show()
		ww.chromium.Resize()
		effLocked := ww.isLocked()
		lockChanged := effLocked != ww.lastEffectiveLock
		if lockChanged {
			ww.lastEffectiveLock = effLocked
			if effLocked {
				ww.sendWebMessage("host:locked:1")
			} else {
				ww.sendWebMessage("host:locked:0")
			}
		}
		if lockChanged || prevCfg.Locked != w.Locked || prevCfg.ClickThrough != w.ClickThrough || prevCfg.CornerStyle != w.CornerStyle || prevCfg.LockAspectRatio != w.LockAspectRatio || stackConfigChanged(prevCfg.Stack, w.Stack) {
			ww.notifyConfigUpdated()
		}
		if ww.pendingRefresh {
			ww.pendingRefresh = false
			ww.triggerRefresh()
		}
	}
}

func stackConfigChanged(a, b *StackConfig) bool {
	if (a == nil) != (b == nil) {
		return true
	}
	if a == nil {
		return false
	}
	if a.Direction != b.Direction ||
		a.RotationMode != b.RotationMode ||
		a.RotateSeconds != b.RotateSeconds ||
		a.PauseOnHover != b.PauseOnHover ||
		a.PauseAfterManualSeconds != b.PauseAfterManualSeconds ||
		a.WrapAround != b.WrapAround ||
		a.IndicatorStyle != b.IndicatorStyle ||
		a.WheelScroll != b.WheelScroll ||
		a.Paused != b.Paused ||
		len(a.Items) != len(b.Items) {
		return true
	}
	for i := range a.Items {
		if a.Items[i] != b.Items[i] {
			return true
		}
	}
	return false
}

func (h *winHost) spawnWidgetWindow(w WidgetConfig) (*widgetWindow, error) {
	ensureWidgetClass(h.hInst)

	// Use WS_EX_TOOLWINDOW so widgets never clutter the Taskbar or Alt+Tab.
	// Per-Virtual-Desktop isolation is enforced deterministically via our event-driven
	// Explorer VirtualDesktops registry watcher (onVirtualDesktopChanged).
	exStyle := uintptr(wsExToolWindow | wsExLayered)
	if w.ZOrder == "topmost" {
		exStyle |= wsExTopmost
	}
	className := utf16Ptr("ScriptedWidgetWindow")
	titlePtr := utf16Ptr("Scripted - " + w.Name)
	hwnd, _, err := procCreateWindowExW.Call(
		exStyle,
		uintptr(unsafe.Pointer(className)),
		uintptr(unsafe.Pointer(titlePtr)),
		wsPopup|wsClipChildren,
		uintptr(w.X),
		uintptr(w.Y),
		uintptr(w.Width),
		uintptr(w.Height),
		0, 0, h.hInst, 0,
	)
	runtime.KeepAlive(className)
	runtime.KeepAlive(titlePtr)
	if hwnd == 0 {
		return nil, fmt.Errorf("CreateWindowExW failed: %w", err)
	}

	ww := &widgetWindow{
		id:   w.ID,
		host: h,
		hwnd: hwnd,
		cfg:  w,
	}
	ww.lastEffectiveLock = ww.isLocked()

	widgetWndMu.Lock()
	widgetWndMap[hwnd] = ww
	widgetWndMu.Unlock()

	_, _, _ = procShowWindow.Call(hwnd, swShowNoActivate)
	_, _, _ = procUpdateWindow.Call(hwnd)
	ww.applyVisualStyle()

	chromium := edge.NewChromium()
	chromium.DataPath = h.wvDataDir
	chromium.MessageCallback = func(msg string) {
		ww.handleWebMessage(msg)
	}
	ww.chromium = chromium

	if !chromium.Embed(hwnd) {
		widgetWndMu.Lock()
		delete(widgetWndMap, hwnd)
		widgetWndMu.Unlock()
		_, _, _ = procDestroyWindow.Call(hwnd)
		return nil, fmt.Errorf("WebView2 embed failed")
	}

	if wvSettings, err := chromium.GetSettings(); err == nil && wvSettings != nil {
		_ = wvSettings.PutAreDefaultContextMenusEnabled(false)
		_ = wvSettings.PutAreDevToolsEnabled(false)
		releaseCOM(unsafe.Pointer(wvSettings))
	}
	if ctrl := chromium.GetController(); ctrl != nil {
		if ctrl2 := ctrl.GetICoreWebView2Controller2(); ctrl2 != nil {
			_ = ctrl2.PutDefaultBackgroundColor(edge.COREWEBVIEW2_COLOR{A: 255, R: 11, G: 17, B: 32})
			releaseCOM(unsafe.Pointer(ctrl2))
		}
	}
	setWebViewMemoryTarget(chromium, true)

	_ = chromium.Show()
	chromium.Resize()
	chromium.Navigate(h.server.WidgetURL(w.ID))
	ww.ready = true
	return ww, nil
}

func (ww *widgetWindow) applyVisualStyle() {
	if ww.hwnd == 0 {
		return
	}
	// Opacity
	alpha := byte(math.Round(ww.cfg.Opacity * 255))
	if alpha < 76 {
		alpha = 76
	}
	_, _, _ = procSetLayeredWindowAttributes.Call(ww.hwnd, 0, uintptr(alpha), lwaAlpha)

	// Click-through (Ghost mode): disable temporarily during Widget Peek or Locate surfacing.
	curEx := getWindowExStyle(ww.hwnd)
	wantTransparent := ww.cfg.ClickThrough && !ww.peeked && !ww.surfaced
	hasTransparent := (curEx & wsExTransparent) != 0
	if wantTransparent != hasTransparent {
		nextEx := curEx
		if wantTransparent {
			nextEx |= wsExTransparent
		} else {
			nextEx &^= wsExTransparent
		}
		setWindowExStyle(ww.hwnd, nextEx)
		_, _, _ = procSetWindowPos.Call(ww.hwnd, 0, 0, 0, 0, 0, swpNoMove|swpNoSize|swpNoZOrder|swpNoActivate|swpFrameChanged)
	}

	// Z-Order (skip restoring bottom/normal while surfaced via Locate or Widget Peek)
	if !ww.surfaced && !ww.peeked {
		switch ww.cfg.ZOrder {
		case "topmost":
			_, _, _ = procSetWindowPos.Call(ww.hwnd, hwndTopmost, 0, 0, 0, 0, swpNoMove|swpNoSize|swpNoActivate)
		case "desktop":
			_, _, _ = procSetWindowPos.Call(ww.hwnd, hwndNoTopmost, 0, 0, 0, 0, swpNoMove|swpNoSize|swpNoActivate)
			_, _, _ = procSetWindowPos.Call(ww.hwnd, hwndBottom, 0, 0, 0, 0, swpNoMove|swpNoSize|swpNoActivate)
		default:
			_, _, _ = procSetWindowPos.Call(ww.hwnd, hwndNoTopmost, 0, 0, 0, 0, swpNoMove|swpNoSize|swpNoActivate)
		}
	} else if ww.peeked {
		_, _, _ = procSetWindowPos.Call(ww.hwnd, hwndTopmost, 0, 0, 0, 0, swpNoMove|swpNoSize|swpNoActivate|swpShowWindow)
	}

	// Disable Windows 11 default 8px frame border/rounding so our exact iOS corner radius rules cleanly.
	if procDwmSetWindowAttribute.Find() == nil {
		var noRound int32 = dwmwcpDoNotRound
		_, _, _ = procDwmSetWindowAttribute.Call(ww.hwnd, dwmCornerPreference, uintptr(unsafe.Pointer(&noRound)), unsafe.Sizeof(noRound))
		var noBorder uint32 = dwmColorNone
		_, _, _ = procDwmSetWindowAttribute.Call(ww.hwnd, dwmBorderColor, uintptr(unsafe.Pointer(&noBorder)), unsafe.Sizeof(noBorder))
	}

	ww.applyCornerRegion()
}

func (ww *widgetWindow) applyCornerRegion() {
	if ww.hwnd == 0 {
		return
	}
	var rc winRect
	_, _, _ = procGetWindowRect.Call(ww.hwnd, uintptr(unsafe.Pointer(&rc)))
	w := int(rc.Right - rc.Left)
	h := int(rc.Bottom - rc.Top)
	if w <= 0 || h <= 0 {
		return
	}
	tmpCfg := ww.cfg
	tmpCfg.Width = w
	tmpCfg.Height = h
	r := tmpCfg.EffectiveCornerRadius()
	if r <= 0 {
		_, _, _ = procSetWindowRgn.Call(ww.hwnd, 0, 1)
		return
	}
	maxR := min(w, h) / 2
	if r > maxR {
		r = maxR
	}
	diam := r * 2
	rgn, _, _ := procCreateRoundRectRgn.Call(0, 0, uintptr(w+1), uintptr(h+1), uintptr(diam), uintptr(diam))
	if rgn != 0 {
		// Windows owns rgn after a successful SetWindowRgn call.
		ok, _, _ := procSetWindowRgn.Call(ww.hwnd, rgn, 1)
		if ok == 0 {
			_, _, _ = procDeleteObject.Call(rgn)
		}
	}
}

func (ww *widgetWindow) destroy() {
	if ww.hwnd == 0 {
		return
	}
	widgetWndMu.Lock()
	delete(widgetWndMap, ww.hwnd)
	widgetWndMu.Unlock()
	if ww.chromium != nil {
		_ = ww.chromium.Hide()
		closeChromium(ww.chromium)
		ww.chromium = nil
	}
	_, _, _ = procDestroyWindow.Call(ww.hwnd)
	ww.hwnd = 0
}

func (ww *widgetWindow) sendWebMessage(msg string) {
	if ww.chromium == nil || ww.suspended {
		return
	}
	if !postWebMessage(ww.chromium, msg) {
		ww.chromium.Eval(fmt.Sprintf("window.__scriptedHostMessage && window.__scriptedHostMessage(%q);", msg))
	}
}

func (ww *widgetWindow) notifyConfigUpdated() {
	ww.sendWebMessage("host:syncConfig")
}

func (ww *widgetWindow) triggerRefresh() {
	ww.sendWebMessage("host:refresh")
}

func (ww *widgetWindow) highlightPulse(dur time.Duration) {
	if ww.hwnd == 0 {
		return
	}
	if dur <= 0 {
		dur = 5 * time.Second
	}
	// Temporarily bring desktop/normal widgets to the surface so they can be seen above all windows.
	if ww.cfg.ZOrder != "topmost" {
		ww.surfaceGen++
		gen := ww.surfaceGen
		ww.surfaced = true
		_, _, _ = procSetWindowPos.Call(ww.hwnd, hwndTopmost, 0, 0, 0, 0, swpNoMove|swpNoSize|swpNoActivate|swpShowWindow)
		go func() {
			time.Sleep(dur)
			ww.host.dispatchUI(func() {
				if ww.hwnd == 0 || ww.surfaceGen != gen {
					return
				}
				ww.surfaced = false
				ww.applyVisualStyle()
			})
		}()
	}
	if ww.chromium != nil {
		if !postWebMessage(ww.chromium, fmt.Sprintf("host:highlight:%d", dur.Milliseconds())) {
			ww.chromium.Eval(fmt.Sprintf("window.__scriptedHighlight && window.__scriptedHighlight(%d);", dur.Milliseconds()))
		}
	}
}

type widgetBridgeMsg struct {
	Type       string `json:"type"`
	Edge       string `json:"edge,omitempty"`
	ElementURL string `json:"elementUrl,omitempty"`
	ItemID     string `json:"itemId,omitempty"`
	Index      int    `json:"index,omitempty"`
	ActionURL  string `json:"actionUrl,omitempty"`
}

func (ww *widgetWindow) handleWebMessage(raw string) {
	var msg widgetBridgeMsg
	if err := json.Unmarshal([]byte(raw), &msg); err != nil {
		return
	}
	switch msg.Type {
	case "drag":
		ww.startDrag()
	case "resize":
		ww.startResize(msg.Edge)
	case "contextmenu":
		ww.showContextMenu()
	case "click":
		go ww.host.ctrl.HandleWidgetClick(ww.id, msg.ItemID, msg.ElementURL)
	case "stackIndex":
		go ww.host.ctrl.SetWidgetStackIndex(ww.id, msg.Index)
	case "action":
		go ww.host.ctrl.HandleScriptedAction(ww.id, msg.ItemID, msg.ActionURL)
	}
}

func (ww *widgetWindow) isLocked() bool {
	if ww.cfg.Locked {
		return true
	}
	return ww.host.ctrl.store.GetSettings().AllWidgetsLocked
}

func (ww *widgetWindow) startDrag() {
	if ww.hwnd == 0 || ww.isLocked() {
		return
	}
	_, _, _ = procReleaseCapture.Call()
	_, _, _ = procSendMessageW.Call(ww.hwnd, wmNCLButtonDown, htCaption, 0)
}

func (ww *widgetWindow) startResize(edgeName string) {
	if ww.hwnd == 0 || ww.isLocked() {
		return
	}
	var ht uintptr
	switch edgeName {
	case "n":
		ht = htTop
	case "s":
		ht = htBottom
	case "w":
		ht = htLeft
	case "e":
		ht = htRight
	case "nw":
		ht = htTopLeft
	case "ne":
		ht = htTopRight
	case "sw":
		ht = htBottomLeft
	case "se":
		ht = htBottomRight
	default:
		return
	}
	_, _, _ = procReleaseCapture.Call()
	_, _, _ = procSendMessageW.Call(ww.hwnd, wmNCLButtonDown, ht, 0)
}

func (ww *widgetWindow) showContextMenu() {
	if ww.hwnd == 0 {
		return
	}
	cfg, ok := ww.host.ctrl.store.GetWidget(ww.id)
	if !ok {
		return
	}
	menu, _, _ := procCreatePopupMenu.Call()
	if menu == 0 {
		return
	}
	defer procDestroyMenu.Call(menu)

	if cfg.IsStack() {
		appendMenuItem(menu, mfString, wMenuRefreshCard, "Refresh Active Card")
		appendMenuItem(menu, mfString, wMenuRefresh, "Refresh All Cards")
		appendMenuItem(menu, mfString, wMenuStackNext, "Next Card")
		appendMenuItem(menu, mfString, wMenuStackPrev, "Previous Card")
		if cfg.Stack.RotationMode != "manual" {
			pauseFlags := uintptr(mfString)
			if cfg.Stack.Paused {
				pauseFlags |= mfChecked
			}
			appendMenuItem(menu, pauseFlags, wMenuStackPause, "Pause Stack Rotation")
		}
		_, _, _ = procAppendMenuW.Call(menu, mfSeparator, 0, 0)
	} else {
		appendMenuItem(menu, mfString, wMenuRefresh, "Refresh Now")
	}
	appendMenuItem(menu, mfString, wMenuEdit, "Edit Widget...")
	_, _, _ = procAppendMenuW.Call(menu, mfSeparator, 0, 0)

	// Size Format submenu
	sizeMenu, _, _ := procCreatePopupMenu.Call()
	if sizeMenu != 0 {
		for i, sf := range SizeFormats {
			fl := uintptr(mfString)
			if sf.ID == cfg.SizeFormat {
				fl |= mfChecked
			}
			appendMenuItem(sizeMenu, fl, uintptr(wMenuSizeBase+i), fmt.Sprintf("%s (%d×%d)", sf.Label, sf.Width, sf.Height))
		}
		appendMenuItem(menu, mfPopup, sizeMenu, "Size Format")
	}

	appendMenuItem(menu, mfString, wMenuResetSize, "Reset Size to 100%")
	appendMenuItem(menu, mfString, wMenuCenter, "Center on Active Screen")

	aspFl := uintptr(mfString)
	if cfg.LockAspectRatio {
		aspFl |= mfChecked
	}
	appendMenuItem(menu, aspFl, wMenuLockAsp, "Lock Aspect Ratio")

	lockFl := uintptr(mfString)
	if cfg.Locked {
		lockFl |= mfChecked
	}
	appendMenuItem(menu, lockFl, wMenuLockPos, "Lock Position && Size")

	ghostFl := uintptr(mfString)
	if cfg.ClickThrough {
		ghostFl |= mfChecked
	}
	appendMenuItem(menu, ghostFl, wMenuClickThrough, "Click-Through (Ghost Mode)")

	allDeskFl := uintptr(mfString)
	if cfg.AllDesktops {
		allDeskFl |= mfChecked
	}
	appendMenuItem(menu, allDeskFl, wMenuAllDesktops, "Show on All Virtual Desktops")

	// Layer submenu
	layerMenu, _, _ := procCreatePopupMenu.Call()
	if layerMenu != 0 {
		deskFl, normFl, topFl := uintptr(mfString), uintptr(mfString), uintptr(mfString)
		switch cfg.ZOrder {
		case "desktop":
			deskFl |= mfChecked
		case "topmost":
			topFl |= mfChecked
		default:
			normFl |= mfChecked
		}
		appendMenuItem(layerMenu, deskFl, wMenuLayerDesk, "Desktop (Behind Windows)")
		appendMenuItem(layerMenu, normFl, wMenuLayerNorm, "Normal Window")
		appendMenuItem(layerMenu, topFl, wMenuLayerTop, "Always on Top")
		appendMenuItem(menu, mfPopup, layerMenu, "Window Layer")
	}

	_, _, _ = procAppendMenuW.Call(menu, mfSeparator, 0, 0)
	appendMenuItem(menu, mfString, wMenuOpenMgr, "Open Scripted Manager")
	appendMenuItem(menu, mfString, wMenuRemove, "Remove Widget")

	var pt winPoint
	_, _, _ = procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	_, _, _ = procSetForegroundWindow.Call(ww.hwnd)
	cmd, _, _ := procTrackPopupMenu.Call(menu, tpmReturnCmd|tpmRightBtn, uintptr(pt.X), uintptr(pt.Y), 0, ww.hwnd, 0)

	go ww.handleContextCommand(uint32(cmd), cfg)
}

func (ww *widgetWindow) handleContextCommand(cmd uint32, cfg WidgetConfig) {
	switch {
	case cmd == wMenuRefresh:
		ww.host.ctrl.TriggerRefresh(cfg.ID)
	case cmd == wMenuRefreshCard:
		item := cfg.ActiveItem()
		ww.host.ctrl.TriggerCardRefresh(cfg.ID, item.ID)
	case cmd == wMenuStackNext:
		ww.host.SendWidgetMessage(cfg.ID, "host:stack:next")
	case cmd == wMenuStackPrev:
		ww.host.SendWidgetMessage(cfg.ID, "host:stack:prev")
	case cmd == wMenuStackPause:
		_, _ = ww.host.ctrl.ToggleWidgetStackPaused(cfg.ID)
	case cmd == wMenuEdit:
		ww.host.ShowManager(cfg.ID, false)
	case cmd == wMenuResetSize:
		_, _ = ww.host.ctrl.ResetWidgetSize(cfg.ID)
	case cmd == wMenuCenter:
		_, _ = ww.host.ctrl.CenterWidget(cfg.ID)
	case cmd == wMenuLockAsp:
		cfg.LockAspectRatio = !cfg.LockAspectRatio
		_, _ = ww.host.ctrl.UpsertWidget(cfg)
	case cmd == wMenuLockPos:
		cfg.Locked = !cfg.Locked
		_, _ = ww.host.ctrl.UpsertWidget(cfg)
	case cmd == wMenuClickThrough:
		cfg.ClickThrough = !cfg.ClickThrough
		_, _ = ww.host.ctrl.UpsertWidget(cfg)
	case cmd == wMenuAllDesktops:
		cfg.AllDesktops = !cfg.AllDesktops
		_, _ = ww.host.ctrl.UpsertWidget(cfg)
	case cmd == wMenuLayerDesk:
		cfg.ZOrder = "desktop"
		_, _ = ww.host.ctrl.UpsertWidget(cfg)
	case cmd == wMenuLayerNorm:
		cfg.ZOrder = "normal"
		_, _ = ww.host.ctrl.UpsertWidget(cfg)
	case cmd == wMenuLayerTop:
		cfg.ZOrder = "topmost"
		_, _ = ww.host.ctrl.UpsertWidget(cfg)
	case cmd == wMenuOpenMgr:
		ww.host.ShowManager("", false)
	case cmd == wMenuRemove:
		_ = ww.host.ctrl.DeleteWidget(cfg.ID)
	case cmd >= wMenuSizeBase && int(cmd-wMenuSizeBase) < len(SizeFormats):
		sf := SizeFormats[cmd-wMenuSizeBase]
		cfg.SizeFormat = sf.ID
		_, _ = ww.host.ctrl.UpsertWidget(cfg)
	}
}

func (ww *widgetWindow) collectVisibleSiblings() []RectI {
	var others []RectI
	for id, other := range ww.host.widgets {
		if id == ww.id || other.hwnd == 0 || !ww.host.shouldShowWidgetOnCurrentDesktop(other.cfg) {
			continue
		}
		var orc winRect
		_, _, _ = procGetWindowRect.Call(other.hwnd, uintptr(unsafe.Pointer(&orc)))
		ow := int(orc.Right - orc.Left)
		oh := int(orc.Bottom - orc.Top)
		if ow > 0 && oh > 0 {
			others = append(others, RectI{X: int(orc.Left), Y: int(orc.Top), W: ow, H: oh})
		}
	}
	return others
}

func (ww *widgetWindow) beginMoveSession() {
	var pt winPoint
	_, _, _ = procGetCursorPos.Call(uintptr(unsafe.Pointer(&pt)))
	var rc winRect
	_, _, _ = procGetWindowRect.Call(ww.hwnd, uintptr(unsafe.Pointer(&rc)))
	ww.dragActive = true
	ww.dragOriginCursor = pt
	ww.dragOriginRect = rc
	ww.dragSiblings = ww.collectVisibleSiblings()
	ww.dragSnapped = false
}

func widgetWndProc(hwnd, msg, wp, lp uintptr) uintptr {
	widgetWndMu.RLock()
	ww := widgetWndMap[hwnd]
	widgetWndMu.RUnlock()

	if ww != nil {
		switch msg {
		case wmWindowPosChanging:
			if ww.cfg.ZOrder == "desktop" && !ww.surfaced && !ww.peeked {
				pos := (*windowPos)(unsafe.Pointer(lp))
				pos.HwndInsertAfter = hwndBottom
			}
			return 0

		case wmEnterSizeMove:
			ww.beginMoveSession()
			return 0

		case wmMoving:
			// Cursor-anchored zero-drift live magnetic & grid snapping during drag.
			rc := (*winRect)(unsafe.Pointer(lp))
			if !ww.dragActive {
				ww.beginMoveSession()
			}
			w := int(rc.Right - rc.Left)
			h := int(rc.Bottom - rc.Top)
			var curPt winPoint
			_, _, _ = procGetCursorPos.Call(uintptr(unsafe.Pointer(&curPt)))
			rawX := int(ww.dragOriginRect.Left) + int(curPt.X-ww.dragOriginCursor.X)
			rawY := int(ww.dragOriginRect.Top) + int(curPt.Y-ww.dragOriginCursor.Y)

			finalX, finalY := rawX, rawY
			isMagSnap := false
			settings := ww.host.ctrl.store.GetSettings()
			if !isShiftPressed() && (settings.MagneticSnap || settings.SnapGrid > 0) {
				ax, ay, aw, ah := getActiveMonitorWorkArea(0)
				var magX, magY bool
				finalX, finalY, magX, magY = computeMagneticSnapDetailed(
					RectI{X: rawX, Y: rawY, W: w, H: h},
					ww.dragSiblings,
					RectI{X: ax, Y: ay, W: aw, H: ah},
					settings.SnapGrid,
					settings.MagneticSnap,
					18,
				)
				isMagSnap = magX || magY
			}
			rc.Left = int32(finalX)
			rc.Top = int32(finalY)
			rc.Right = int32(finalX + w)
			rc.Bottom = int32(finalY + h)

			if isMagSnap != ww.dragSnapped {
				ww.dragSnapped = isMagSnap
				if isMagSnap {
					ww.sendWebMessage("host:snap:1")
				} else {
					ww.sendWebMessage("host:snap:0")
				}
			}
			if ww.chromium != nil {
				_ = ww.chromium.NotifyParentWindowPositionChanged()
			}
			return 1

		case wmMove:
			if ww.chromium != nil {
				_ = ww.chromium.NotifyParentWindowPositionChanged()
			}
			return 0

		case wmSizing:
			ww.dragActive = false
			rc := (*winRect)(unsafe.Pointer(lp))
			constrainWidgetSizing(rc, wp, ww.cfg)
			return 1

		case wmSize:
			ww.applyCornerRegion()
			if ww.chromium != nil {
				ww.chromium.Resize()
			}
			return 0

		case wmDpiChanged:
			ww.applyCornerRegion()
			if ww.chromium != nil {
				ww.chromium.Resize()
			}
			ww.sendWebMessage(fmt.Sprintf("host:dpi:%.3f", getWindowDPIScale(hwnd)))
			return 0

		case wmExitSizeMove:
			wasMove := ww.dragActive
			wasSnapped := ww.dragSnapped
			siblings := ww.dragSiblings
			ww.dragActive = false
			ww.dragSiblings = nil
			ww.dragSnapped = false
			if wasSnapped {
				ww.sendWebMessage("host:snap:0")
			}

			var rc winRect
			_, _, _ = procGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&rc)))
			x, y := int(rc.Left), int(rc.Top)
			w, h := int(rc.Right-rc.Left), int(rc.Bottom-rc.Top)
			settings := ww.host.ctrl.store.GetSettings()
			if wasMove && !isShiftPressed() && w == ww.cfg.Width && h == ww.cfg.Height && (settings.MagneticSnap || settings.SnapGrid > 0) {
				if siblings == nil {
					siblings = ww.collectVisibleSiblings()
				}
				ax, ay, aw, ah := getActiveMonitorWorkArea(0)
				snappedX, snappedY := computeMagneticSnap(RectI{X: x, Y: y, W: w, H: h}, siblings, RectI{X: ax, Y: ay, W: aw, H: ah}, settings.SnapGrid, settings.MagneticSnap, 18)
				if snappedX != x || snappedY != y {
					x, y = snappedX, snappedY
					_, _, _ = procSetWindowPos.Call(hwnd, 0, uintptr(x), uintptr(y), 0, 0, swpNoSize|swpNoZOrder|swpNoActivate)
				}
			}
			ww.cfg.X, ww.cfg.Y, ww.cfg.Width, ww.cfg.Height = x, y, w, h
			ww.applyCornerRegion()
			go ww.host.ctrl.OnWidgetGeometryChanged(ww.id, x, y, w, h)
			return 0

		case wmClose:
			// Prevent Alt+F4 from accidentally destroying a desktop widget; hide or ignore.
			return 0
		}
	}

	r, _, _ := procDefWindowProcW.Call(hwnd, msg, wp, lp)
	return r
}

func constrainWidgetSizing(rc *winRect, edge uintptr, cfg WidgetConfig) {
	spec := LookupSizeFormat(cfg.SizeFormat)
	minW := int32(math.Max(60, math.Round(float64(spec.Width)*0.4)))
	minH := int32(math.Max(24, math.Round(float64(spec.Height)*0.4)))
	maxW := int32(math.Round(float64(spec.Width) * 4.0))
	maxH := int32(math.Round(float64(spec.Height) * 4.0))

	w := rc.Right - rc.Left
	h := rc.Bottom - rc.Top

	// Holding Shift temporarily flips aspect-lock vs free-stretch!
	lockAspect := cfg.LockAspectRatio != isShiftPressed()
	if lockAspect && spec.Width > 0 && spec.Height > 0 {
		aspect := float64(spec.Width) / float64(spec.Height)
		switch edge {
		case wmszLeft, wmszRight:
			w = clampInt32(w, minW, maxW)
			h = int32(math.Round(float64(w) / aspect))
			h = clampInt32(h, minH, maxH)
			w = int32(math.Round(float64(h) * aspect))
			if edge == wmszLeft {
				rc.Left = rc.Right - w
			} else {
				rc.Right = rc.Left + w
			}
			rc.Bottom = rc.Top + h
		case wmszTop, wmszBottom:
			h = clampInt32(h, minH, maxH)
			w = int32(math.Round(float64(h) * aspect))
			w = clampInt32(w, minW, maxW)
			h = int32(math.Round(float64(w) / aspect))
			if edge == wmszTop {
				rc.Top = rc.Bottom - h
			} else {
				rc.Bottom = rc.Top + h
			}
			rc.Right = rc.Left + w
		default:
			// Corner drag: derive from width and keep the anchor corner fixed
			w = clampInt32(w, minW, maxW)
			h = int32(math.Round(float64(w) / aspect))
			if h < minH {
				h = minH
				w = int32(math.Round(float64(h) * aspect))
			} else if h > maxH {
				h = maxH
				w = int32(math.Round(float64(h) * aspect))
			}
			if edge == wmszTopLeft || edge == wmszBottomLeft {
				rc.Left = rc.Right - w
			} else {
				rc.Right = rc.Left + w
			}
			if edge == wmszTopLeft || edge == wmszTopRight {
				rc.Top = rc.Bottom - h
			} else {
				rc.Bottom = rc.Top + h
			}
		}
		return
	}

	// Free stretch mode (retains same chosen SizeFormat!)
	if w < minW {
		if edge == wmszLeft || edge == wmszTopLeft || edge == wmszBottomLeft {
			rc.Left = rc.Right - minW
		} else {
			rc.Right = rc.Left + minW
		}
	} else if w > maxW {
		if edge == wmszLeft || edge == wmszTopLeft || edge == wmszBottomLeft {
			rc.Left = rc.Right - maxW
		} else {
			rc.Right = rc.Left + maxW
		}
	}
	if h < minH {
		if edge == wmszTop || edge == wmszTopLeft || edge == wmszTopRight {
			rc.Top = rc.Bottom - minH
		} else {
			rc.Bottom = rc.Top + minH
		}
	} else if h > maxH {
		if edge == wmszTop || edge == wmszTopLeft || edge == wmszTopRight {
			rc.Top = rc.Bottom - maxH
		} else {
			rc.Bottom = rc.Top + maxH
		}
	}
}

func clampInt32(v, lo, hi int32) int32 {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}
