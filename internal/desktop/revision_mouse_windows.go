package desktop

import (
	"fmt"
	"syscall"
	"unsafe"
)

var (
	revisionWindowFromPoint = user32.NewProc("WindowFromPoint")
	revisionGetAncestor = user32.NewProc("GetAncestor")
)

type revisionMouseEvent struct {
	pt point
	mouseData uint32
	flags uint32
	time uint32
	extraInfo uintptr
}

// installRevisionMouseHook runs on the existing keyboard hook thread. On
// Windows x64 POINT is passed by value as a single 64-bit argument.
func installRevisionMouseHook(module uintptr, ownPID uint32) (uintptr, error) {
	const whMouseLL = 14
	const gaRoot = 2
	callback := syscall.NewCallback(func(code int32, kind uintptr, event *revisionMouseEvent) uintptr {
		if code == 0 && event.flags&1 == 0 {
			switch kind {
			case 0x0201, 0x0204, 0x0207, 0x020B: // physical mouse button down
				packed := uint64(uint32(event.pt.x)) | uint64(uint32(event.pt.y))<<32
				window, _, _ := revisionWindowFromPoint.Call(uintptr(packed))
				root, _, _ := revisionGetAncestor.Call(window, gaRoot)
				if root != 0 { window = root }
				var pid uint32
				getWindowThreadProcessID.Call(window, uintptr(unsafe.Pointer(&pid)))
				if pid != ownPID { revisionEpoch.Add(1) }
			}
		}
		result, _, _ := callNextHookEx.Call(0, uintptr(code), kind, uintptr(unsafe.Pointer(event)))
		return result
	})
	hook, _, err := setWindowsHookEx.Call(whMouseLL, callback, module, 0)
	if hook == 0 { return 0, fmt.Errorf("install revision mouse hook: %w", err) }
	return hook, nil
}
