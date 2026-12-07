package desktop

import (
	"fmt"
	"strings"
	"runtime"
	"syscall"
	"sync/atomic"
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
	keyEventExtended = 0x0001
	keyEventKeyUp   = 0x0002
	keyEventUnicode = 0x0004
	ctrlRestoreTag = 0x5441464f // marked synthetic Ctrl-down events (TAFO)
)

var capturedCtrlMask atomic.Uint32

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
	capturedCtrlMask.Store(0)
	defer capturedCtrlMask.Store(0)
	callback := syscall.NewCallback(func(code int32, kind uintptr, key *keyboardEvent) uintptr {
		if code == 0 && key.flags&llInjected != 0 && key.extraInfo == ctrlRestoreTag &&
			(kind == wmKeyDown || kind == wmSysKeyDown) && !chord.physicalCtrl(key.key) {
			// A physical key-up may have reached the hook just before the
			// input batch. Never restore a Ctrl key the user has let go.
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
				capturedCtrlMask.Store(uint32(chord.heldCtrl()))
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

// pressedCtrlMask reads the delivered keyboard state, not the physical chord
// tracked by the hook. The two must agree before temporarily neutralizing Ctrl.
func pressedCtrlMask() uint8 {
	var mask uint8
	if keyPressed(keyLeftCtrl) { mask |= 1 }
	if keyPressed(keyRightCtrl) { mask |= 2 }
	return mask
}

func otherModifierPressed() bool {
	return keyPressed(keyLeftWin) || keyPressed(keyRightWin) ||
		keyPressed(keyAlt) || keyPressed(keyShift)
}

// ctrlInputs creates key-up events before the text, and marked restores after
// it. Right Ctrl uses an extended key; Win is never synthesized.
func ctrlInputs(mask uint8, down bool) []input {
	var inputs []input
	for bit := uint32(0); bit < 2; bit++ {
		if mask&(1<<bit) == 0 { continue }
		var event input
		event.kind = inputKeyboard
		k := (*keyboardInput)(unsafe.Pointer(&event.data))
		k.virtualKey = uint16(keyLeftCtrl + bit)
		if bit == 1 { k.flags = keyEventExtended }
		if down { k.extraInfo = ctrlRestoreTag } else { k.flags |= keyEventKeyUp }
		inputs = append(inputs, event)
	}
	return inputs
}

// dictationInputs keeps the modifier release, Unicode text and restore in a
// single SendInput batch, whose events Windows dispatches in order.
func dictationInputs(text string, ctrl uint8) []input {
	text = strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
	units := utf16.Encode([]rune(text))
	inputs := ctrlInputs(ctrl, false)
	for _, unit := range units {
		for _, flags := range [2]uint32{keyEventUnicode, keyEventUnicode | keyEventKeyUp} {
			var event input
			event.kind = inputKeyboard
			k := (*keyboardInput)(unsafe.Pointer(&event.data))
			if unit == '\n' {
				*k = keyboardInput{virtualKey: keyReturn, flags: flags & keyEventKeyUp}
			} else {
				*k = keyboardInput{scanCode: unit, flags: flags}
			}
			inputs = append(inputs, event)
		}
	}
	return append(inputs, ctrlInputs(ctrl, true)...)
}

// tryInsertAtFocus returns false without an error if modifiers temporarily
// prevent safe insertion. The caller can buffer that suffix until a later
// final or until the shortcut is released.
func tryInsertAtFocus(target focusTarget, text string, allowChord bool) (bool, error) {
	if text == "" { return true, nil }
	if target.window == 0 {
		return false, fmt.Errorf("no text destination had focus when dictation started")
	}
	if currentFocus() != target {
		return false, fmt.Errorf("the original destination no longer has focus")
	}
	ctrl := pressedCtrlMask()
	if otherModifierPressed() || (ctrl != 0 && (!allowChord || capturedCtrlMask.Load() != uint32(ctrl))) {
		return false, nil
	}
	inputs := dictationInputs(text, ctrl)
	if currentFocus() != target {
		return false, fmt.Errorf("the original destination no longer has focus")
	}
	// Recheck after constructing a potentially large Unicode input batch.
	if otherModifierPressed() || pressedCtrlMask() != ctrl ||
		(ctrl != 0 && capturedCtrlMask.Load() != uint32(ctrl)) {
		return false, nil
	}
	sent, _, err := sendInput.Call(uintptr(len(inputs)), uintptr(unsafe.Pointer(&inputs[0])), unsafe.Sizeof(inputs[0]))
	if int(sent) != len(inputs) {
		// If Windows accepted only part of the batch, attempt to restore
		// physically held modifiers. The hook rejects stale restore events.
		if sent != 0 && ctrl != 0 {
			restore := ctrlInputs(ctrl, true)
			sendInput.Call(uintptr(len(restore)), uintptr(unsafe.Pointer(&restore[0])), unsafe.Sizeof(restore[0]))
		}
		if err == syscall.Errno(0) {
			return false, fmt.Errorf("SendInput accepted %d of %d events", sent, len(inputs))
		}
		return false, fmt.Errorf("SendInput accepted %d of %d events: %w", sent, len(inputs), err)
	}
	return true, nil
}

// insertAtFocus is the conservative final flush. It never synthesizes
// modifiers and tolerates the short lag between the hook and async key state.
func insertAtFocus(target focusTarget, text string) error {
	deadline := time.Now().Add(2 * time.Second)
	for {
		inserted, err := tryInsertAtFocus(target, text, false)
		if inserted || err != nil { return err }
		if time.Now().After(deadline) {
			return fmt.Errorf("modifier keys are still pressed")
		}
		time.Sleep(10 * time.Millisecond)
	}
}
