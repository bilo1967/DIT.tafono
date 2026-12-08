package desktop

import (
	"fmt"
	"strings"
	"syscall"
	"unicode/utf16"
	"unsafe"
)

const (
	revisionBackspace = 0x08
	revisionExtended = 0x0001
	revisionRestoreTag = 0x5441464f
)

// keyInput constructs a single Win32 INPUT event.
func keyInput(key, scan uint16, flags uint32, tag uintptr) input {
	var event input
	event.kind = inputKeyboard
	*(*keyboardInput)(unsafe.Pointer(&event.data)) = keyboardInput{
		virtualKey: key, scanCode: scan, flags: flags, extraInfo: tag,
	}
	return event
}

// revisionCtrlEvents temporarily neutralizes only the physical Ctrl keys
// belonging to the captured shortcut. Win is suppressed by the test hook.
func revisionCtrlEvents(mask uint8, down bool) []input {
	var events []input
	for bit := uint32(0); bit < 2; bit++ {
		if mask&(1<<bit) == 0 { continue }
		flags, tag := uint32(0), uintptr(0)
		if bit == 1 { flags = revisionExtended }
		if down { tag = revisionRestoreTag } else { flags |= keyEventKeyUp }
		events = append(events, keyInput(uint16(keyLeftCtrl+bit), 0, flags, tag))
	}
	return events
}

// revisionInputs keeps backspaces and the replacement in one input batch.
// It does not use Ctrl+V or alter the clipboard.
func revisionInputs(edit textRevision, ctrl uint8) []input {
	if edit.erase == 0 && edit.append == "" { return nil }
	events := revisionCtrlEvents(ctrl, false)
	for i := 0; i < edit.erase; i++ {
		events = append(events, keyInput(revisionBackspace, 0, 0, 0),
			keyInput(revisionBackspace, 0, keyEventKeyUp, 0))
	}
	text := strings.ReplaceAll(strings.ReplaceAll(edit.append, "\r\n", "\n"), "\r", "\n")
	for _, unit := range utf16.Encode([]rune(text)) {
		if unit == '\n' {
			events = append(events, keyInput(keyReturn, 0, 0, 0),
				keyInput(keyReturn, 0, keyEventKeyUp, 0))
		} else {
			events = append(events, keyInput(0, unit, keyEventUnicode, 0),
				keyInput(0, unit, keyEventUnicode|keyEventKeyUp, 0))
		}
	}
	return append(events, revisionCtrlEvents(ctrl, true)...)
}

func revisionPressedCtrl() uint8 {
	var mask uint8
	if keyPressed(keyLeftCtrl) { mask |= 1 }
	if keyPressed(keyRightCtrl) { mask |= 2 }
	return mask
}

func revisionOtherModifier() bool {
	return keyPressed(keyLeftWin) || keyPressed(keyRightWin) ||
		keyPressed(keyShift) || keyPressed(keyAlt)
}

// sendRevision checks focus and modifier state immediately before injecting.
// The guard verifies that the user's test session has not been interrupted.
// An uncertain partial write is an error, never a reason to resend the text.
func sendRevision(target focusTarget, edit textRevision, ctrl uint8, guard func() bool) (int, int, error) {
	if target.window == 0 || !windowHasFocus(target.window) {
		return 0, 0, fmt.Errorf("original target no longer has focus")
	}
	if !guard() { return 0, 0, fmt.Errorf("test session interrupted") }
	if revisionOtherModifier() || revisionPressedCtrl() != ctrl {
		return 0, 0, fmt.Errorf("modifier mismatch: expected Ctrl=%d, actual Ctrl=%d, other modifier=%t",
			ctrl, revisionPressedCtrl(), revisionOtherModifier())
	}
	events := revisionInputs(edit, ctrl)
	if len(events) == 0 { return 0, 0, nil }
	if !windowHasFocus(target.window) || !guard() || revisionPressedCtrl() != ctrl || revisionOtherModifier() {
		return 0, len(events), fmt.Errorf("focus or modifier state changed before SendInput")
	}
	sent, _, err := sendInput.Call(uintptr(len(events)), uintptr(unsafe.Pointer(&events[0])), unsafe.Sizeof(events[0]))
	if int(sent) != len(events) {
		// Best effort only: the hook suppresses restores for keys that were
		// physically released while the input was being dispatched.
		if sent != 0 && ctrl != 0 {
			restore := revisionCtrlEvents(ctrl, true)
			sendInput.Call(uintptr(len(restore)), uintptr(unsafe.Pointer(&restore[0])), unsafe.Sizeof(restore[0]))
		}
		if err == syscall.Errno(0) { err = fmt.Errorf("no Win32 error supplied") }
		return int(sent), len(events), fmt.Errorf("partial SendInput: %w", err)
	}
	return int(sent), len(events), nil
}
