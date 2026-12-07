//go:build !inputtest

package desktop

import (
	"fmt"
	"syscall"
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/application"
)

const (
	gwlExStyle = -20
	wsExNoActivate = 0x08000000
	wmMouseActivate = 0x0021
	wmNCDestroy = 0x0082
	wmWindowPosChanged = 0x0047
	wmShowWindow = 0x0018
	maNoActivate = 3 // Deliver the click without activating the window.
	compactSubclassID = 1
)

var (
	getWindowLongPtr = user32.NewProc("GetWindowLongPtrW")
	setWindowLongPtr = user32.NewProc("SetWindowLongPtrW")
	comctl32 = syscall.NewLazyDLL("comctl32.dll")
	setWindowSubclass = comctl32.NewProc("SetWindowSubclass")
	removeWindowSubclass = comctl32.NewProc("RemoveWindowSubclass")
	defSubclassProc = comctl32.NewProc("DefSubclassProc")
)

// configureCompactWindow changes the host window on its owning UI thread.
// Wails' SetAlwaysOnTop does not pass SWP_NOACTIVATE, so use SetWindowPos
// directly rather than allowing a size/layout change to steal keyboard focus.
func (s *WindowService) configureCompactWindow(compact bool) error {
	return application.InvokeSyncWithError(func() error {
		hwnd := uintptr(s.window.NativeWindow())
		if hwnd == 0 {
			return fmt.Errorf("dictation window is not ready")
		}
		if s.compactSubclass == 0 {
			s.compactSubclass = syscall.NewCallback(s.compactWindowProc)
		}
		ok, _, err := setWindowSubclass.Call(hwnd, s.compactSubclass, compactSubclassID, 0)
		if ok == 0 {
			return fmt.Errorf("SetWindowSubclass: %w", err)
		}
		index := int32(gwlExStyle)
		style, _, _ := getWindowLongPtr.Call(hwnd, uintptr(index))
		next := style &^ wsExNoActivate
		order := ^uintptr(1) // HWND_NOTOPMOST
		if compact {
			next |= wsExNoActivate
			order = ^uintptr(0) // HWND_TOPMOST
		}
		if style != next {
			setWindowLongPtr.Call(hwnd, uintptr(index), next)
			actual, _, _ := getWindowLongPtr.Call(hwnd, uintptr(index))
			if actual&wsExNoActivate != next&wsExNoActivate {
				return fmt.Errorf("could not change the compact window activation style")
			}
		}
		const swpNoSize = 1
		const swpNoMove = 2
		const swpFrameChanged = 0x0020
		ok, _, err = setWindowPos.Call(hwnd, order, 0, 0, 0, 0, swpNoActivate|swpNoSize|swpNoMove|swpFrameChanged)
		if ok == 0 {
			return fmt.Errorf("SetWindowPos: %w", err)
		}
		updateRevisionBarBounds(hwnd)
		return nil
	})
}

// compactWindowProc complements WS_EX_NOACTIVATE, including mouse activation
// messages forwarded by child windows. The normal Wails proc still handles
// clicks, painting and resizing; modal windows are never subclassed.
func (s *WindowService) compactWindowProc(hwnd uintptr, msg uint32, wParam, lParam, id, data uintptr) uintptr {
	if msg == wmMouseActivate && s.compact.Load() {
		return maNoActivate
	}
	if msg == wmNCDestroy {
		revisionBarBounds.Store(nil)
		removeWindowSubclass.Call(hwnd, s.compactSubclass, id)
	}
	result, _, _ := defSubclassProc.Call(hwnd, uintptr(msg), wParam, lParam)
	if msg == wmWindowPosChanged || msg == wmShowWindow {
		updateRevisionBarBounds(hwnd)
	}
	return result
}

// This runs on the main window's owning thread, never the hook thread.
func updateRevisionBarBounds(hwnd uintptr) {
	visible, _, _ := user32.NewProc("IsWindowVisible").Call(hwnd)
	minimized, _, _ := isIconic.Call(hwnd)
	if visible == 0 || minimized != 0 {
		revisionBarBounds.Store(nil)
		return
	}
	bounds := new(rect)
	ok, _, _ := getWindowRect.Call(hwnd, uintptr(unsafe.Pointer(bounds)))
	if ok == 0 {
		revisionBarBounds.Store(nil)
		return
	}
	revisionBarBounds.Store(bounds)
}

// restorePreviousForeground is a best-effort fallback, only when one of our
// own windows still owns the foreground. It never interrupts another app.
func (s *WindowService) restorePreviousForeground(own ...uintptr) {
	foreground, _, _ := getForegroundWindow.Call()
	for _, hwnd := range own {
		if hwnd == 0 || foreground != hwnd {
			continue
		}
		previous := s.rememberedWindow()
		if previous != 0 && focusForWindow(previous).window != 0 {
			setForegroundWindow.Call(previous)
		}
		return
	}
}
