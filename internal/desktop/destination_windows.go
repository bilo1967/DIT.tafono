//go:build !inputtest

package desktop

import (
	"fmt"
	"os"
	"time"
	"unsafe"
)

func (s *WindowService) rememberForeground(window uintptr) {
	var process uint32
	thread, _, _ := getWindowThreadProcessID.Call(window, uintptr(unsafe.Pointer(&process)))
	if thread == 0 || process == uint32(os.Getpid()) {
		return
	}
	target := focusForWindow(window)
	s.focusMu.Lock()
	if target.window != 0 || window != s.previousWindow {
		s.previousTarget = target
	}
	s.previousWindow = window
	s.focusMu.Unlock()
}

// CaptureDestination records the target of this dictation before it is decoded.
func (s *WindowService) CaptureDestination(pushToTalk bool) uint64 {
	s.insertionMu.Lock()
	defer s.insertionMu.Unlock()
	s.focusMu.Lock()

	target := s.pushTarget
	if !pushToTalk {
		target = currentFocus()
		if target.process == uint32(os.Getpid()) || target.window == 0 {
			target = focusForWindow(s.previousWindow)
			if target.window == 0 { target = s.previousTarget }
		}
	}
	if target.process == uint32(os.Getpid()) {
		target = focusTarget{}
	}
	s.destinationID++
	s.destination = target
	s.restoreDestination = !pushToTalk
	id := s.destinationID
	s.focusMu.Unlock()

	// WebView2 may still explicitly activate its host on some versions.
	// If the microphone was clicked on the compact bar, return immediately
	// to the captured external target, not only when the text is inserted.
	if !pushToTalk && s.compact.Load() && target.window != 0 {
		foreground, _, _ := getForegroundWindow.Call()
		if foreground == uintptr(s.window.NativeWindow()) && focusForWindow(target.window) == target {
			setForegroundWindow.Call(target.window)
		}
	}
	return id
}

// AppendDictation flushes remaining text after stopping the microphone.
func (s *WindowService) AppendDictation(id uint64, text string) error {
	_, err := s.appendDictation(id, text, false)
	return err
}

// TryAppendDictation appends without waiting for modifiers. False means that
// the caller should keep the suffix buffered, rather than losing it.
func (s *WindowService) TryAppendDictation(id uint64, text string) (bool, error) {
	return s.appendDictation(id, text, true)
}

func (s *WindowService) appendDictation(id uint64, text string, progressive bool) (bool, error) {
	s.insertionMu.Lock()
	defer s.insertionMu.Unlock()
	s.focusMu.Lock()
	if id != s.destinationID {
		s.focusMu.Unlock()
		return false, fmt.Errorf("a new dictation has started")
	}
	target, restore := s.destination, s.restoreDestination
	previous := s.previousWindow
	s.focusMu.Unlock()

	if text == "" {
		return true, nil
	}
	if target.window == 0 {
		return false, fmt.Errorf("no text destination had focus when dictation started")
	}
	if restore && currentFocus() != target {
		// A mouse click can move focus to DIT.tafono. Only return focus if
		// the user is still on our window, and the original control is intact.
		foreground, _, _ := getForegroundWindow.Call()
		var process uint32
		thread, _, _ := getWindowThreadProcessID.Call(target.window, uintptr(unsafe.Pointer(&process)))
		background := focusForWindow(target.window)
		if foreground != uintptr(s.window.NativeWindow()) || previous != target.window || uint32(thread) != target.thread ||
			process != target.process || (background.window != 0 && background != target) {
			return false, fmt.Errorf("the original destination no longer has focus")
		}
		setForegroundWindow.Call(target.window)
		deadline := time.Now().Add(300 * time.Millisecond)
		for currentFocus() != target {
			foreground, _, _ = getForegroundWindow.Call()
			if (foreground != uintptr(s.window.NativeWindow()) && foreground != target.window) || time.Now().After(deadline) {
				return false, fmt.Errorf("could not restore the original destination")
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
	if progressive {
		// Mouse sessions must not synthesize modifier keys. A captured
		// push-to-talk session may neutralize its own physical Ctrl chord.
		return tryInsertAtFocus(target, text, !restore)
	}
	err := insertAtFocus(target, text)
	return err == nil, err
}

// ReleaseDestination closes only this dictation's destination lease.
func (s *WindowService) ReleaseDestination(id uint64) {
	s.insertionMu.Lock()
	defer s.insertionMu.Unlock()
	s.focusMu.Lock()
	defer s.focusMu.Unlock()
	if id == s.destinationID {
		s.destination = focusTarget{}
		s.restoreDestination = false
	}
}

// InsertDictation retains the one-shot entry point for older frontends.
func (s *WindowService) InsertDictation(id uint64, text string) error {
	defer s.ReleaseDestination(id)
	return s.AppendDictation(id, text)
}
