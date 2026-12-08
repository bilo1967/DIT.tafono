//go:build !inputtest

package desktop

import (
	"fmt"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"unsafe"
)

const (
	wmOverlayUpdate = 0x8001
	wmOverlayClose  = 0x8002
	swpNoActivate   = 0x0010
	swpShowWindow   = 0x0040
)

var (
	setWindowPos     = user32.NewProc("SetWindowPos")
	showWindow       = user32.NewProc("ShowWindow")
	isIconic         = user32.NewProc("IsIconic")
	monitorFromWindow = user32.NewProc("MonitorFromWindow")
	getMonitorInfo   = user32.NewProc("GetMonitorInfoW")
	getDPIForMonitor = syscall.NewLazyDLL("shcore.dll").NewProc("GetDpiForMonitor")
	registerClassEx  = user32.NewProc("RegisterClassExW")
	createWindowEx   = user32.NewProc("CreateWindowExW")
	defWindowProc    = user32.NewProc("DefWindowProcW")
	postMessage      = user32.NewProc("PostMessageW")
	postQuitMessage  = user32.NewProc("PostQuitMessage")
	destroyWindow    = user32.NewProc("DestroyWindow")
	invalidateRect   = user32.NewProc("InvalidateRect")
)

type CaptureOverlayState struct {
	Phase    string     `json:"phase"`
	Compact  bool       `json:"compact"`
	Language string     `json:"language"`
	Text     string     `json:"text"`
	Footer   string     `json:"footer"`
	Palette  string     `json:"palette"`
	Levels   [5]float64 `json:"levels"`
}

type overlayWindow struct {
	once  sync.Once
	ready chan struct{}
	done  chan struct{}
	err   error
	hwnd  uintptr

	mu     sync.Mutex
	state  CaptureOverlayState
	panelOpen bool // protected by mu
	target uintptr
	main   uintptr

	// These fields are owned by the overlay's Windows message thread.
	visible bool
	bounds  rect
	dpi     uint32
}

type overlayClass struct {
	size, style                 uint32
	proc                        uintptr
	classExtra, windowExtra     int32
	instance, icon, cursor      uintptr
	background, menu, className uintptr
	smallIcon                   uintptr
}

type monitorInfo struct {
	size          uint32
	monitor, work rect
	flags         uint32
}

func (s *WindowService) UpdateCaptureOverlay(state CaptureOverlayState) error {
	main := uintptr(s.window.NativeWindow())
	s.focusMu.Lock()
	target := s.destination.window
	s.focusMu.Unlock()
	if state.Phase == "history" {target=0}
	if target == 0 {
		target, _, _ = getForegroundWindow.Call()
	}
	if target == 0 {
		target = main
	}
	return s.overlay.update(state, main, target)
}

func (o *overlayWindow) update(state CaptureOverlayState, main, target uintptr) error {
	o.once.Do(func() {
		o.ready = make(chan struct{})
		o.done = make(chan struct{})
		go o.run()
	})
	if o.ready == nil {
		return nil
	}
	<-o.ready
	if o.err != nil {
		return o.err
	}
	o.mu.Lock()
	o.state, o.main, o.target = state, main, target
	o.mu.Unlock()
	postMessage.Call(o.hwnd, wmOverlayUpdate, 0, 0)
	return nil
}

// Modal panels temporarily take precedence over capture overlays and main
// window promotion. Refresh after closing even if no more audio arrives.
func (o *overlayWindow) setPanelOpen(open bool) {
	o.mu.Lock()
	o.panelOpen = open
	hwnd := o.hwnd
	o.mu.Unlock()
	if hwnd != 0 {
		postMessage.Call(hwnd, wmOverlayUpdate, 0, 0)
	}
}

func (o *overlayWindow) capturing() bool {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.state.Phase != ""
}

func (o *overlayWindow) close() {
	o.once.Do(func() {})
	if o.ready == nil {
		return
	}
	<-o.ready
	if o.hwnd != 0 {
		postMessage.Call(o.hwnd, wmOverlayClose, 0, 0)
	}
	<-o.done
}

func (o *overlayWindow) run() {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	defer close(o.done)

	instance, _, _ := getModuleHandle.Call(0)
	name, _ := syscall.UTF16PtrFromString("DIT.tafono.CaptureOverlay")
	class := overlayClass{
		proc: syscall.NewCallback(o.windowProc), instance: instance,
		className: uintptr(unsafe.Pointer(name)),
	}
	class.size = uint32(unsafe.Sizeof(class))
	if ok, _, err := registerClassEx.Call(uintptr(unsafe.Pointer(&class))); ok == 0 {
		o.err = fmt.Errorf("register capture overlay: %w", err)
		close(o.ready)
		return
	}

	const wsPopup = 0x80000000
	const wsExToolWindow = 0x80
	const wsExTopmost = 0x08
	const wsExNoActivate = 0x08000000
	hwnd, _, err := createWindowEx.Call(
		wsExToolWindow|wsExNoActivate|wsExTopmost, uintptr(unsafe.Pointer(name)), uintptr(unsafe.Pointer(name)),
		wsPopup, 0, 0, 1, 1, 0, 0, instance, 0,
	)
	runtime.KeepAlive(name)
	if hwnd == 0 {
		o.err = fmt.Errorf("create capture overlay: %w", err)
		close(o.ready)
		return
	}
	o.mu.Lock()
	o.hwnd = hwnd
	o.mu.Unlock()
	close(o.ready)

	var msg message
	for {
		ok, _, _ := getMessage.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		if int32(ok) <= 0 {
			return
		}
		translateMessage.Call(uintptr(unsafe.Pointer(&msg)))
		dispatchMessage.Call(uintptr(unsafe.Pointer(&msg)))
	}
}

func (o *overlayWindow) windowProc(hwnd uintptr, msg uint32, wParam, lParam uintptr) uintptr {
	switch msg {
	case wmOverlayUpdate:
		o.refresh(hwnd)
		return 0
	case wmOverlayClose:
		destroyWindow.Call(hwnd)
		return 0
	case 0x0002: // WM_DESTROY
		postQuitMessage.Call(0)
		return 0
	case 0x000F: // WM_PAINT
		o.paint(hwnd)
		return 0
	case 0x0014: // WM_ERASEBKGND: painting is double-buffered.
		return 1
	case 0x0021: // WM_MOUSEACTIVATE
		return 4 // MA_NOACTIVATEANDEAT
	}
	result, _, _ := defWindowProc.Call(hwnd, uintptr(msg), wParam, lParam)
	return result
}

// The expanded window can rise temporarily without becoming the foreground
// window. In compact mode, or when minimized by Windows, show the overlay.
func (o *overlayWindow) refresh(hwnd uintptr) {
	o.mu.Lock()
	state, target, panelOpen := o.state, o.target, o.panelOpen
	o.mu.Unlock()
	if panelOpen {
		// Do not change the main window's topmost group while it owns a
		// modal: Windows can propagate that change to the editor.
		if o.visible {
			showWindow.Call(hwnd, 0)
			o.visible = false
		}
		return
	}

	// Only the separate non-activating overlay can be shown during
	// shortcut dictation or a history-only notice. Never raise the main UI.
	showOverlay := state.Phase != ""

	if !showOverlay {
		if o.visible {
			showWindow.Call(hwnd, 0) // SW_HIDE
			o.visible = false
		}
		return
	}

	bounds, dpi, ok := captureBounds(target)
	if !ok {
		return
	}
	if state.Phase == "history" {
		monitor,_,_:=monitorFromWindow.Call(target,2)
		var info monitorInfo
		info.size=uint32(unsafe.Sizeof(info))
		if ok,_,_:=getMonitorInfo.Call(monitor,uintptr(unsafe.Pointer(&info)));ok!=0 {
			height := scaleOverlay(68, dpi)
			width := min(info.work.right-info.work.left-scaleOverlay(24, dpi), scaleOverlay(480, dpi))
			if width > 0 {
				bounds.left = info.work.left+(info.work.right-info.work.left-width)/2
				bounds.right = bounds.left+width
			}
			bounds.top = info.work.top+(info.work.bottom-info.work.top-height)/2
			bounds.bottom = bounds.top+height
		}
	}
	if !o.visible || bounds != o.bounds || dpi != o.dpi {
		o.bounds, o.dpi = bounds, dpi
		diameter := uintptr(scaleOverlay(22, dpi))
		if state.Phase == "history" { diameter = uintptr(bounds.bottom-bounds.top) }
		region, _, _ := createRoundRectRgn.Call(0, 0, uintptr(bounds.right-bounds.left+1), uintptr(bounds.bottom-bounds.top+1), diameter, diameter)
		if region != 0 {
			if result, _, _ := setWindowRgn.Call(hwnd, region, 0); result == 0 {
				deleteObject.Call(region)
			}
		}
		shown, _, _ := setWindowPos.Call(hwnd, ^uintptr(0), uintptr(bounds.left), uintptr(bounds.top),
			uintptr(bounds.right-bounds.left), uintptr(bounds.bottom-bounds.top), swpNoActivate|swpShowWindow)
		o.visible = shown != 0
	} else {
		// Other floating windows can move ahead of the overlay while it is
		// open. Restore its position in the topmost group without activation.
		const swpNoSize = 1
		const swpNoMove = 2
		setWindowPos.Call(hwnd, ^uintptr(0), 0, 0, 0, 0, swpNoActivate|swpNoSize|swpNoMove)
	}
	invalidateRect.Call(hwnd, 0, 0)
}

func scaleOverlay(value int32, dpi uint32) int32 {
	return value * int32(dpi) / 96
}

func captureBounds(target uintptr) (rect, uint32, bool) {
	monitor, _, _ := monitorFromWindow.Call(target, 2) // MONITOR_DEFAULTTONEAREST
	if monitor == 0 {
		monitor, _, _ = monitorFromWindow.Call(0, 1) // MONITOR_DEFAULTTOPRIMARY
	}
	var info monitorInfo
	info.size = uint32(unsafe.Sizeof(info))
	ok, _, _ := getMonitorInfo.Call(monitor, uintptr(unsafe.Pointer(&info)))
	if ok == 0 {
		return rect{}, 0, false
	}

	dpiX, dpiY := uint32(96), uint32(96)
	if err := getDPIForMonitor.Find(); err == nil {
		getDPIForMonitor.Call(monitor, 0, uintptr(unsafe.Pointer(&dpiX)), uintptr(unsafe.Pointer(&dpiY)))
	}
	dpiX = max(96, dpiX)
	work := info.work
	available := work.right - work.left
	width := min(available-scaleOverlay(24, dpiX), max(available/3, scaleOverlay(268, dpiX)))
	height := scaleOverlay(98, dpiX)
	if width <= 0 {
		return rect{}, 0, false
	}
	x := work.left + (available-width)/2
	y := work.bottom - height - scaleOverlay(16, dpiX)
	return rect{x, y, x + width, y + height}, dpiX, true
}

func overlayBody(state CaptureOverlayState) string {
	text := strings.TrimSpace(state.Text)
	if text == "" {
		if state.Phase == "transcribing" { return "Finishing dictation..." }
		return "Listening..."
	}
	// The panel displays only the trailing lines of the current dictation.
	runes := []rune(text)
	return string(runes[max(0, len(runes)-420):])
}
