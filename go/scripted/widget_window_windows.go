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
	wMenuLockAsp     = 2004
	wMenuLockPos   = 2005
	wMenuLayerDesk = 2006
	wMenuLayerNorm = 2007
	wMenuLayerTop  = 2008
	wMenuOpenMgr   = 2009
	wMenuRemove    = 2010
	wMenuSizeBase  = 2100 // 2100..2100+len(SizeFormats)-1
)

type widgetWindow struct {
	id         string
	host       *winHost
	hwnd       uintptr
	chromium   *edge.Chromium
	cfg        WidgetConfig
	ready      bool
	surfaced   bool
	surfaceGen uint64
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
	settings := h.ctrl.store.GetSettings()
	shouldShow := w.Visible && !settings.AllWidgetsHidden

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
		if ww.chromium != nil {
			_ = ww.chromium.Hide()
		}
		_, _, _ = procShowWindow.Call(ww.hwnd, swHide)
		return
	}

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

	if prevCfg.AllDesktops != w.AllDesktops {
		origEx := getWindowExStyle(ww.hwnd)
		var nextEx uintptr
		if w.AllDesktops {
			nextEx = origEx | uintptr(wsExToolWindow)
		} else {
			nextEx = origEx &^ uintptr(wsExToolWindow)
		}
		_, _, _ = procShowWindow.Call(ww.hwnd, swHide)
		setWindowExStyle(ww.hwnd, nextEx)
		_, _, _ = procShowWindow.Call(ww.hwnd, swShowNoActivate)
		if !w.AllDesktops {
			removeWindowFromTaskbar(ww.hwnd)
			ref := uintptr(0)
			if h.mgrHwnd != 0 && h.mgrVisible {
				ref = h.mgrHwnd
			}
			if deskID := moveWindowToActiveDesktop(ww.hwnd, ref); deskID != "" {
				ww.cfg.DesktopID = deskID
				go func(id, d string) { _ = h.ctrl.store.UpdateWidgetDesktopID(id, d) }(w.ID, deskID)
			}
		}
	}

	ww.applyVisualStyle()
	_, _, _ = procShowWindow.Call(ww.hwnd, swShowNoActivate)
	if !w.AllDesktops {
		removeWindowFromTaskbar(ww.hwnd)
	}
	if ww.chromium != nil {
		_ = ww.chromium.Show()
		ww.chromium.Resize()
		if prevCfg.Locked != w.Locked || prevCfg.CornerStyle != w.CornerStyle || prevCfg.LockAspectRatio != w.LockAspectRatio {
			ww.notifyConfigUpdated()
		}
	}
}

func (h *winHost) spawnWidgetWindow(w WidgetConfig) (*widgetWindow, error) {
	ensureWidgetClass(h.hInst)

	// Omit WS_EX_TOOLWINDOW by default so Windows 10/11 keeps the widget strictly on
	// its single configured Virtual Desktop (ITaskbarList::DeleteTab hides it from Taskbar).
	// Set WS_EX_TOOLWINDOW only when AllDesktops is explicitly enabled.
	exStyle := uintptr(wsExLayered)
	if w.AllDesktops {
		exStyle |= wsExToolWindow
	}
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

	widgetWndMu.Lock()
	widgetWndMap[hwnd] = ww
	widgetWndMu.Unlock()

	_, _, _ = procShowWindow.Call(hwnd, swShowNoActivate)
	_, _, _ = procUpdateWindow.Call(hwnd)
	if !w.AllDesktops {
		removeWindowFromTaskbar(hwnd)
		ref := uintptr(0)
		if h.mgrHwnd != 0 && h.mgrVisible {
			ref = h.mgrHwnd
		}
		if w.DesktopID != "" {
			moveWindowToDesktopGUID(hwnd, w.DesktopID)
		} else if deskID := moveWindowToActiveDesktop(hwnd, ref); deskID != "" {
			ww.cfg.DesktopID = deskID
			go func(id, d string) { _ = h.ctrl.store.UpdateWidgetDesktopID(id, d) }(w.ID, deskID)
		}
		// Ensure Explorer removes the taskbar tab and persists the assigned DesktopID once shell registration settles.
		go func(id string, targetHwnd uintptr, savedDesk string) {
			time.Sleep(180 * time.Millisecond)
			h.dispatchUI(func() {
				cur, ok := h.widgets[id]
				if !ok || cur.hwnd != targetHwnd || cur.cfg.AllDesktops {
					return
				}
				removeWindowFromTaskbar(targetHwnd)
				if savedDesk != "" {
					moveWindowToDesktopGUID(targetHwnd, savedDesk)
				} else if cur.cfg.DesktopID == "" {
					if d := getWindowDesktopID(targetHwnd); d != "" {
						cur.cfg.DesktopID = d
						go func(wid, did string) { _ = h.ctrl.store.UpdateWidgetDesktopID(wid, did) }(id, d)
					}
				}
			})
		}(w.ID, hwnd, w.DesktopID)
	}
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
	}
	if ctrl := chromium.GetController(); ctrl != nil {
		if ctrl2 := ctrl.GetICoreWebView2Controller2(); ctrl2 != nil {
			_ = ctrl2.PutDefaultBackgroundColor(edge.COREWEBVIEW2_COLOR{A: 255, R: 11, G: 17, B: 32})
		}
	}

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

	// Z-Order (skip restoring bottom/normal while temporarily surfaced via Locate)
	if !ww.surfaced {
		switch ww.cfg.ZOrder {
		case "topmost":
			_, _, _ = procSetWindowPos.Call(ww.hwnd, hwndTopmost, 0, 0, 0, 0, swpNoMove|swpNoSize|swpNoActivate)
		case "desktop":
			_, _, _ = procSetWindowPos.Call(ww.hwnd, hwndNoTopmost, 0, 0, 0, 0, swpNoMove|swpNoSize|swpNoActivate)
			_, _, _ = procSetWindowPos.Call(ww.hwnd, hwndBottom, 0, 0, 0, 0, swpNoMove|swpNoSize|swpNoActivate)
		default:
			_, _, _ = procSetWindowPos.Call(ww.hwnd, hwndNoTopmost, 0, 0, 0, 0, swpNoMove|swpNoSize|swpNoActivate)
		}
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
		ww.chromium = nil
	}
	_, _, _ = procDestroyWindow.Call(ww.hwnd)
	ww.hwnd = 0
}

func (ww *widgetWindow) notifyConfigUpdated() {
	if ww.chromium != nil {
		ww.chromium.Eval("window.__scriptedSyncConfig && window.__scriptedSyncConfig();")
	}
}

func (ww *widgetWindow) triggerRefresh() {
	if ww.chromium != nil {
		ww.chromium.Eval("window.__scriptedRefresh && window.__scriptedRefresh();")
	}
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
		ww.chromium.Eval(fmt.Sprintf("window.__scriptedHighlight && window.__scriptedHighlight(%d);", dur.Milliseconds()))
	}
}

type widgetBridgeMsg struct {
	Type       string `json:"type"`
	Edge       string `json:"edge,omitempty"`
	ElementURL string `json:"elementUrl,omitempty"`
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
		go ww.host.ctrl.HandleWidgetClick(ww.id, msg.ElementURL)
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

	appendMenuItem(menu, mfString, wMenuRefresh, "Refresh Now")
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

func widgetWndProc(hwnd, msg, wp, lp uintptr) uintptr {
	widgetWndMu.RLock()
	ww := widgetWndMap[hwnd]
	widgetWndMu.RUnlock()

	if ww != nil {
		switch msg {
		case wmWindowPosChanging:
			if ww.cfg.ZOrder == "desktop" && !ww.surfaced {
				pos := (*windowPos)(unsafe.Pointer(lp))
				pos.HwndInsertAfter = hwndBottom
			}
			return 0

		case wmMoving:
			// Let Windows track the mouse 1:1 with zero drift during drag;
			// optional grid snapping is applied symmetrically on WM_EXITSIZEMOVE.
			if ww.chromium != nil {
				_ = ww.chromium.NotifyParentWindowPositionChanged()
			}
			return 0

		case wmMove:
			if ww.chromium != nil {
				_ = ww.chromium.NotifyParentWindowPositionChanged()
			}
			return 0

		case wmSizing:
			rc := (*winRect)(unsafe.Pointer(lp))
			constrainWidgetSizing(rc, wp, ww.cfg)
			return 1

		case wmSize:
			ww.applyCornerRegion()
			if ww.chromium != nil {
				ww.chromium.Resize()
			}
			return 0

		case wmExitSizeMove:
			var rc winRect
			_, _, _ = procGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&rc)))
			x, y := int(rc.Left), int(rc.Top)
			w, h := int(rc.Right-rc.Left), int(rc.Bottom-rc.Top)
			grid := ww.host.ctrl.store.GetSettings().SnapGrid
			if grid > 0 && !isShiftPressed() && (x != ww.cfg.X || y != ww.cfg.Y) && w == ww.cfg.Width && h == ww.cfg.Height {
				snappedX := int(math.Round(float64(x)/float64(grid))) * grid
				snappedY := int(math.Round(float64(y)/float64(grid))) * grid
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
