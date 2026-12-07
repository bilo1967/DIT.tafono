//go:build inputtest

package desktop

import (
	"fmt"
	"io"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"
)

const revisionTestF8 = 0x77

type revisionTestEvent struct {
	kind string
	target focusTarget
	epoch uint64
}

type revisionTestState struct {
	epoch atomic.Uint64
	heldCtrl atomic.Uint32
	events chan revisionTestEvent
}

// publish is called by the low-level hook. It does not wait on the writer;
// incrementing the epoch invalidates any stale pending injection immediately.
func (s *revisionTestState) publish(kind string, target focusTarget) {
	epoch := s.epoch.Add(1)
	select {
	case s.events <- revisionTestEvent{kind:kind, target:target, epoch:epoch}:
	default:
		// An overflowing queue invalidates the current test rather than
		// blocking the keyboard hook.
	}
}

// runRevisionTestHook uses the same native keyboard structures and chord
// state machine as Build 37, with F8 as an independent no-modifier control.
func runRevisionTestHook(s *revisionTestState) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	var chord hotkey
	var f8 bool
	callback := syscall.NewCallback(func(code int32, kind uintptr, key *keyboardEvent) uintptr {
		if code == 0 && (kind == wmKeyDown || kind == wmKeyUp || kind == wmSysKeyDown || kind == wmSysKeyUp) {
			down := kind == wmKeyDown || kind == wmSysKeyDown
			if key.flags&llInjected != 0 {
				if down && key.extraInfo == revisionRestoreTag &&
					key.key >= keyLeftCtrl && key.key <= keyRightCtrl &&
					chord.ctrl&(1<<(key.key-keyLeftCtrl)) == 0 {
					return 1
				}
			} else {
				if key.key == revisionTestF8 && chord.captured == 0 && chord.ctrl == 0 && chord.win == 0 {
					if down && !f8 {
						f8 = true
						s.publish("F8", currentFocus())
					} else if !down {
						f8 = false
					}
					return 1
				}
				// Retain the captured F8 release even if a modifier was
				// pressed after its key-down.
				if key.key == revisionTestF8 && f8 {
					if !down { f8 = false }
					return 1
				}
				allowStart := !keyPressed(keyAlt) && !keyPressed(keyShift)
				event := chord.update(key.key, down, allowStart)
				mask := uint32(0)
				if chord.captured&chord.win != 0 && !chord.cancelled {
					mask = uint32(chord.ctrl)
				}
				s.heldCtrl.Store(mask)
				switch {
				case event.started:
					s.publish("Ctrl+Win start", currentFocus())
				case event.released:
					s.publish("Ctrl+Win release", focusTarget{})
				case down && !event.swallow && key.key != keyLeftCtrl && key.key != keyRightCtrl:
					// Typing or using other shortcuts during a revision
					// invalidates the assumed position of the caret.
					s.publish("physical key", focusTarget{})
				}
				if event.swallow { return 1 }
			}
		}
		result, _, _ := callNextHookEx.Call(0, uintptr(code), kind, uintptr(unsafe.Pointer(key)))
		return result
	})
	module, _, err := getModuleHandle.Call(0)
	if module == 0 { return fmt.Errorf("GetModuleHandleW: %w", err) }
	hook, _, err := setWindowsHookEx.Call(whKeyboardLL, callback, module, 0)
	if hook == 0 { return fmt.Errorf("SetWindowsHookExW: %w", err) }
	defer unhookWindowsHookEx.Call(hook)
	var msg message
	for {
		result, _, err := getMessage.Call(uintptr(unsafe.Pointer(&msg)), 0, 0, 0)
		switch int32(result) {
		case -1: return fmt.Errorf("GetMessageW: %w", err)
		case 0: return nil
		}
		translateMessage.Call(uintptr(unsafe.Pointer(&msg)))
		dispatchMessage.Call(uintptr(unsafe.Pointer(&msg)))
	}
}

// runRevisionScenario owns all edits and all session transitions on one
// goroutine. Each new trigger starts with an empty acknowledged snapshot.
func runRevisionScenario(s *revisionTestState) {
	ticker := time.NewTicker(500*time.Millisecond)
	defer ticker.Stop()
	var target focusTarget
	var mode, previous string
	var epoch uint64
	var step, session int
	active := false

	stop := func(reason string) {
		if active { log.Printf("[%d] STOP %s; acknowledged=%q", session, reason, previous) }
		active = false
	}
	start := func(event revisionTestEvent, nextMode string) {
		stop("new session")
		if event.target.window == 0 || event.target.process == uint32(os.Getpid()) {
			log.Print("START refused: select the external text editor first.")
			return
		}
		session++
		target, mode, epoch = event.target, nextMode, event.epoch
		previous, step, active = "", 0, true
		ticker.Reset(500*time.Millisecond)
		log.Printf("[%d] START %s hwnd=%#x control=%#x pid=%d", session, mode, target.window, target.control, target.process)
	}
	for {
		select {
		case event := <-s.events:
			switch event.kind {
			case "F8":
				if active { stop("F8") } else { start(event, "F8") }
			case "Ctrl+Win start":
				start(event, "Ctrl+Win")
			case "Ctrl+Win release":
				if mode == "Ctrl+Win" { stop("shortcut released") }
			default:
				stop(event.kind)
			}
		case <-ticker.C:
			if !active { continue }
			if s.epoch.Load() != epoch || currentFocus() != target {
				stop("focus or physical input changed")
				continue
			}
			ctrl := uint8(0)
			if mode == "Ctrl+Win" {
				ctrl = uint8(s.heldCtrl.Load())
				if ctrl == 0 { stop("shortcut no longer held"); continue }
			}
			next := revisionScenario[step]
			edit := planRevision(previous, next.text)
			guard := func() bool {
				return s.epoch.Load() == epoch &&
					(mode != "Ctrl+Win" || uint8(s.heldCtrl.Load()) == ctrl)
			}
			log.Printf("[%d] %02d %s expected=%q erase=%d append=%q physicalCtrl=%d deliveredCtrl=%d",
				session, step+1, next.kind, next.text, edit.erase, edit.append, s.heldCtrl.Load(), revisionPressedCtrl())
			sent, total, err := sendRevision(target, edit, ctrl, guard)
			log.Printf("[%d] SendInput %d/%d err=%v", session, sent, total, err)
			if err != nil { stop(err.Error()); continue }
			previous = next.text
			step++
			if step == len(revisionScenario) {
				log.Printf("[%d] COMPLETE expected=%q", session, previous)
				active = false
			}
		}
	}
}

// RunInputTest is deliberately independent of Wails, WebView2, ASR and audio.
func RunInputTest() error {
	log.SetFlags(log.LstdFlags|log.Lmicroseconds)
	if exe, err := os.Executable(); err == nil {
		path := filepath.Join(filepath.Dir(exe), "DIT.tafono-inputtest.log")
		if file, err := os.Create(path); err == nil {
			defer file.Close()
			log.SetOutput(io.MultiWriter(os.Stdout, file))
			log.Printf("Log: %s", path)
		} else {
			log.Printf("Cannot create log: %v", err)
		}
	}
	fmt.Println("DIT.tafono - revision input test (Build 37 baseline)")
	fmt.Println("Close DIT.tafono first. Focus an EMPTY document in Notepad or Word.")
	fmt.Println("F8: start/stop a simulated dictation (no modifiers).")
	fmt.Println("Ctrl+Win: hold for the simulated dictation; release to stop.")
	fmt.Println("Each run lasts 6 seconds. Do not type or move the caret during a run.")
	fmt.Println("Wait for COMPLETE, then repeat. Ctrl+C in this console exits.")
	state := &revisionTestState{events:make(chan revisionTestEvent,128)}
	go runRevisionScenario(state)
	return runRevisionTestHook(state)
}
