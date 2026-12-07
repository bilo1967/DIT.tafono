package desktop

import (
	"fmt"
	"syscall"
	"sync/atomic"
	"unsafe"
)

// The low-level mouse callback must never call window-management APIs.
// The main window updates its own screen bounds on the UI thread.
var revisionBarBounds atomic.Pointer[rect]

func isBarPoint(bounds *rect, p point) bool {
	return bounds != nil && p.x >= bounds.left && p.x < bounds.right &&
		p.y >= bounds.top && p.y < bounds.bottom
}

type revisionMouseEvent struct {
	pt point
	mouseData uint32
	flags uint32
	time uint32
	extraInfo uintptr
}

// installRevisionMouseHook runs on the keyboard hook thread.
// Only atomic operations and CallNextHookEx are allowed in the callback.
func installRevisionMouseHook(module uintptr) (uintptr, error) {
	const whMouseLL = 14
	callback := syscall.NewCallback(func(code int32, kind uintptr, event *revisionMouseEvent) uintptr {
		if code == 0 && event.flags&1 == 0 {
			switch kind {
			case 0x0201, 0x0204, 0x0207, 0x020B: // physical mouse button down
				if !isBarPoint(revisionBarBounds.Load(),event.pt) {
					revisionEpoch.Add(1)
				}
			}
		}
		result, _, _ := callNextHookEx.Call(0, uintptr(code), kind, uintptr(unsafe.Pointer(event)))
		return result
	})
	hook, _, err := setWindowsHookEx.Call(whMouseLL, callback, module, 0)
	if hook == 0 { return 0, fmt.Errorf("install revision mouse hook: %w", err) }
	return hook, nil
}
