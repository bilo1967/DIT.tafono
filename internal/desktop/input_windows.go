package desktop

import (
	"fmt"
	"strings"
	"runtime"
	"os"
	"sync/atomic"
	"syscall"
	"time"
	"unicode/utf16"
	"unsafe"
)

const (
	whKeyboardLL = 13
	wmKeyDown    = 0x0100
	wmKeyUp      = 0x0101
	wmSysKeyDown = 0x0104
	wmSysKeyUp   = 0x0105
	llInjected   = 0x10
	keyShift     = 0x10
	keyAlt       = 0x12

	inputKeyboard   = 1
	keyReturn       = 0x0d
	keyEventKeyUp   = 0x0002
	keyEventUnicode = 0x0004
)

// The keyboard hook owns the physical chord; injected events never change it.
// The epoch invalidates revisions after real editing input.
var revisionHeldCtrl atomic.Uint32
var revisionEpoch atomic.Uint64
var revisionHooksReady atomic.Bool

var (
	user32                   = syscall.NewLazyDLL("user32.dll")
	kernel32                 = syscall.NewLazyDLL("kernel32.dll")
	getModuleHandle          = kernel32.NewProc("GetModuleHandleW")
	setWindowsHookEx         = user32.NewProc("SetWindowsHookExW")
	unhookWindowsHookEx      = user32.NewProc("UnhookWindowsHookEx")
	callNextHookEx           = user32.NewProc("CallNextHookEx")
	getMessage               = user32.NewProc("GetMessageW")
	translateMessage         = user32.NewProc("TranslateMessage")
	dispatchMessage          = user32.NewProc("DispatchMessageW")
	getForegroundWindow      = user32.NewProc("GetForegroundWindow")
	getWindowThreadProcessID = user32.NewProc("GetWindowThreadProcessId")
	getGUIThreadInfo         = user32.NewProc("GetGUIThreadInfo")
	getAsyncKeyState         = user32.NewProc("GetAsyncKeyState")
	sendInput                = user32.NewProc("SendInput")
	setWinEventHook          = user32.NewProc("SetWinEventHook")
	unhookWinEvent           = user32.NewProc("UnhookWinEvent")
	setForegroundWindow     = user32.NewProc("SetForegroundWindow")
)

type keyboardEvent struct {
	key       uint32
	scanCode  uint32
	flags     uint32
	time      uint32
	extraInfo uintptr
}

type point struct {
	x, y int32
}

type rect struct {
	left, top, right, bottom int32
}

type message struct {
	window  uintptr
	id      uint32
	wParam  uintptr
	lParam  uintptr
	time    uint32
	point   point
	private uint32
}

type guiThreadInfo struct {
	size      uint32
	flags     uint32
	active    uintptr
	focus     uintptr
	capture   uintptr
	menuOwner uintptr
	moveSize  uintptr
	caret     uintptr
	caretRect rect
}

type focusTarget struct {
	window, control uintptr
	thread, process uint32
}

type keyboardInput struct {
	virtualKey uint16
	scanCode   uint16
	flags      uint32
	time       uint32
	extraInfo  uintptr
}

type mouseInput struct {
	x, y      int32
	data      uint32
	flags     uint32
	time      uint32
	extraInfo uintptr
}

type input struct {
	kind uint32
	// MOUSEINPUT sizes and aligns the native INPUT union on both 32 and 64 bits.
	data mouseInput
}

// runHotkey keeps the Windows hook on a thread with its own message queue.
func runHotkey(onEvent func(hotkeyEvent), onForeground func(uintptr)) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	if onForeground != nil {
		const eventSystemForeground = 0x0003
		const wineventSkipOwnProcess = 0x0002
		callback := syscall.NewCallback(func(_ uintptr, _ uint32, window uintptr, _, _ int32, _, _ uint32) uintptr {
			if window != 0 { onForeground(window) }
			return 0
		})
		hook, _, _ := setWinEventHook.Call(eventSystemForeground, eventSystemForeground, 0, callback, 0, 0, wineventSkipOwnProcess)
		if hook != 0 { defer unhookWinEvent.Call(hook) }
		window, _, _ := getForegroundWindow.Call()
		onForeground(window)
	}

	var chord hotkey
	revisionHeldCtrl.Store(0)
	defer revisionHeldCtrl.Store(0)
	callback := syscall.NewCallback(func(code int32, kind uintptr, key *keyboardEvent) uintptr {
		if code == 0 && key.flags&llInjected != 0 && key.extraInfo == revisionRestoreTag &&
			(kind == wmKeyDown || kind == wmSysKeyDown) &&
			key.key >= keyLeftCtrl && key.key <= keyRightCtrl &&
			chord.ctrl&(1<<(key.key-keyLeftCtrl)) == 0 {
			return 1
		}
		if code == 0 && key.flags&llInjected == 0 {
			switch kind {
			case wmKeyDown, wmSysKeyDown, wmKeyUp, wmSysKeyUp:
				down := kind == wmKeyDown || kind == wmSysKeyDown
				allowStart := true
				if down && (key.key == keyLeftWin || key.key == keyRightWin) {
					allowStart = !keyPressed(keyAlt) && !keyPressed(keyShift)
				}
				event := chord.update(key.key, down, allowStart)
				mask := uint32(0)
				if chord.captured&chord.win != 0 && !chord.cancelled {
					mask = uint32(chord.ctrl)
				}
				revisionHeldCtrl.Store(mask)
				if down && !event.swallow && key.key != keyLeftCtrl && key.key != keyRightCtrl {
					revisionEpoch.Add(1)
				}
				if event.started || event.released || event.finished {
					onEvent(event)
				}
				if event.swallow {
					return 1
				}
			}
		}
		result, _, _ := callNextHookEx.Call(0, uintptr(code), kind, uintptr(unsafe.Pointer(key)))
		return result
	})

	module, _, err := getModuleHandle.Call(0)
	if module == 0 {
		return fmt.Errorf("GetModuleHandleW: %w", err)
	}
	hook, _, err := setWindowsHookEx.Call(whKeyboardLL, callback, module, 0)
	if hook == 0 {
		return fmt.Errorf("SetWindowsHookExW: %w", err)
	}
	defer unhookWindowsHookEx.Call(hook)

	// Mouse clicks in an external editor can move its caret without changing
	// the focused HWND. Invalidate the revision rather than deleting text at
	// the new position. Clicks in our own compact bar are not editing input.
	mouseHook, err := installRevisionMouseHook(module, uint32(os.Getpid()))
	if err != nil { return err }
	defer unhookWindowsHookEx.Call(mouseHook)
	revisionHooksReady.Store(true)
	defer revisionHooksReady.Store(false)

	var msg message
	for {
		result, _, err := getMessage.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		switch int32(result) {
		case -1:
			return fmt.Errorf("GetMessageW: %w", err)
		case 0:
			return nil
		}
		translateMessage.Call(uintptr(unsafe.Pointer(&msg)))
		dispatchMessage.Call(uintptr(unsafe.Pointer(&msg)))
	}
}

func currentFocus() focusTarget {
	window, _, _ := getForegroundWindow.Call()
	return focusForWindow(window)
}

func focusForWindow(window uintptr) focusTarget {
	if window == 0 {
		return focusTarget{}
	}
	var process uint32
	thread, _, _ := getWindowThreadProcessID.Call(window, uintptr(unsafe.Pointer(&process)))
	if thread == 0 {
		return focusTarget{}
	}
	var gui guiThreadInfo
	gui.size = uint32(unsafe.Sizeof(gui))
	ok, _, _ := getGUIThreadInfo.Call(thread, uintptr(unsafe.Pointer(&gui)))
	if ok == 0 || gui.active != window || gui.focus == 0 {
		return focusTarget{}
	}
	return focusTarget{window: window, control: gui.focus, thread: uint32(thread), process: process}
}

func keyPressed(key uintptr) bool {
	state, _, _ := getAsyncKeyState.Call(key)
	return state&0x8000 != 0
}

func insertAtFocus(target focusTarget, text string) error {
	if text == "" { return nil }
	if target.window == 0 {
		return fmt.Errorf("no text destination had focus when dictation started")
	}
	// The hook sees key-up before Windows updates the asynchronous key state.
	deadline := time.Now().Add(2 * time.Second)
	for {
		if currentFocus() != target {
			return fmt.Errorf("the original destination no longer has focus")
		}
		if !keyPressed(keyLeftCtrl) && !keyPressed(keyRightCtrl) &&
			!keyPressed(keyLeftWin) && !keyPressed(keyRightWin) &&
			!keyPressed(keyAlt) && !keyPressed(keyShift) {
			break
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("modifier keys are still pressed")
		}
		time.Sleep(10 * time.Millisecond)
	}

	text = strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
	units := utf16.Encode([]rune(text))
	inputs := make([]input, 2*len(units))
	for i, unit := range units {
		for j, flags := range [2]uint32{keyEventUnicode, keyEventUnicode | keyEventKeyUp} {
			event := &inputs[2*i+j]
			event.kind = inputKeyboard
			keyboard := (*keyboardInput)(unsafe.Pointer(&event.data))
			if unit == '\n' {
				*keyboard = keyboardInput{virtualKey: keyReturn, flags: flags & keyEventKeyUp}
			} else {
				*keyboard = keyboardInput{scanCode: unit, flags: flags}
			}
		}
	}
	if currentFocus() != target {
		return fmt.Errorf("the original destination no longer has focus")
	}
	sent, _, err := sendInput.Call(uintptr(len(inputs)), uintptr(unsafe.Pointer(&inputs[0])), unsafe.Sizeof(inputs[0]))
	if int(sent) != len(inputs) {
		if err == syscall.Errno(0) {
			return fmt.Errorf("SendInput accepted %d of %d events", sent, len(inputs))
		}
		return fmt.Errorf("SendInput accepted %d of %d events: %w", sent, len(inputs), err)
	}
	return nil
}
