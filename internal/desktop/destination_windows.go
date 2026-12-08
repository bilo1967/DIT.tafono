//go:build !inputtest

package desktop

import (
	"fmt"
	"os"
	"path/filepath"
	"log"
	"time"
	"unsafe"
)

// Diagnostic log contains window handles and errors only, never dictated text.
func focusLog(format string, args ...any) {
	exe, err := os.Executable()
	if err != nil { return }
	f, err := os.OpenFile(filepath.Join(filepath.Dir(exe), "DIT.tafono-focus.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil { return }
	defer f.Close()
	log.New(f, "", log.LstdFlags|log.Lmicroseconds).Printf(format, args...)
}

func (s *WindowService) rememberedWindow() uintptr {return s.previousWindow.Load()}

func (s *WindowService) rememberForeground(window uintptr) {
	if window == 0 { return }
	var pid uint32
	getWindowThreadProcessID.Call(window, uintptr(unsafe.Pointer(&pid)))
	if pid != 0 && pid != uint32(os.Getpid()) {
		s.previousWindow.Store(window)
	}
}

func externalTarget(target focusTarget) bool {
	return target.window!=0 && target.process!=0 && target.process!=uint32(os.Getpid())
}

// startDestination is called with insertionMu held. Every dictation owns
// a new lease and an empty native revision writer.
func (s *WindowService) startDestination(target focusTarget) (uint64,error) {
	if !externalTarget(target){return 0,fmt.Errorf("no external text destination has focus")}
	s.focusMu.Lock()
	s.destinationID++
	id:=s.destinationID
	s.destination=target
	s.insertion=revisionWriter{}
	s.focusMu.Unlock()
	return id,nil
}

// CaptureDestination is used only for the clicked microphone. The compact
// bar normally remains passive. If WebView2 activated it, restore the last
// external window once, at the beginning, never during later revisions.
func (s *WindowService) CaptureDestination() (id uint64, err error) {
	s.insertionMu.Lock()
	defer s.insertionMu.Unlock()
	target:=foregroundTarget()
	focusLog("click start foreground=%#x pid=%d remembered=%#x main=%#x", target.window, target.process, s.rememberedWindow(), uintptr(s.window.NativeWindow()))
	defer func(){
		active := foregroundTarget()
		focusLog("click capture result id=%d foreground=%#x pid=%d error=%v", id, active.window, active.process, err)
	}()
	if !externalTarget(target) {
		foreground,_,_:=getForegroundWindow.Call()
		previous:=s.rememberedWindow()
		var pid uint32
		getWindowThreadProcessID.Call(previous,uintptr(unsafe.Pointer(&pid)))
		if foreground!=uintptr(s.window.NativeWindow()) || previous==0 ||
			pid==0 || pid==uint32(os.Getpid()) || s.panelOpen.Load() {
			return 0,fmt.Errorf("no external text destination has focus")
		}
		ok, _, _ := setForegroundWindow.Call(previous)
		focusLog("restore hwnd=%#x result=%d", previous, ok)
		deadline:=time.Now().Add(300*time.Millisecond)
		for {
			target=foregroundTarget()
			if externalTarget(target) && target.window==previous {break}
			foreground,_,_=getForegroundWindow.Call()
			if time.Now().After(deadline) || (foreground!=previous && foreground!=uintptr(s.window.NativeWindow())) {
				return 0,fmt.Errorf("could not restore the original destination")
			}
			time.Sleep(10*time.Millisecond)
		}
	}
	return s.startDestination(target)
}

// CaptureReleasedDestination is used only after Ctrl+Win is released. Never
// force focus or fall back to the window selected at the beginning.
func (s *WindowService) CaptureReleasedDestination(window uint64) (uint64,error) {
	s.insertionMu.Lock()
	defer s.insertionMu.Unlock()
	target:=foregroundTarget()
	if window==0 || target.window!=uintptr(window) {
		return 0,fmt.Errorf("the selected window changed after shortcut release")
	}
	return s.startDestination(target)
}

func (s *WindowService) checkedDestination(id uint64) (focusTarget,error) {
	s.focusMu.Lock()
	target:=s.destination
	valid:=id==s.destinationID && target.window!=0
	s.focusMu.Unlock()
	if !valid{return focusTarget{},fmt.Errorf("the dictation destination is no longer available")}
	if s.panelOpen.Load() || !windowHasFocus(target.window) {
		return focusTarget{},fmt.Errorf("the original destination lost focus")
	}
	return target,nil
}

// The main DIT.tafono window is the only allowed temporary interruption.
// Do not steal focus while the user is moving or interacting with the bar.
func (s *WindowService) ownDestinationPause(target focusTarget) bool {
	active, _, _ := getForegroundWindow.Call()
	return target.window != 0 && active == uintptr(s.window.NativeWindow()) &&
		s.rememberedWindow() == target.window && !s.panelOpen.Load()
}

// On explicit stop, return to the original destination only if our own
// window is active and there is still text to insert. Never redirect text
// to another application.
func (s *WindowService) restoreClickDestination(target focusTarget) error {
	if !s.ownDestinationPause(target) {
		return fmt.Errorf("the original destination lost focus")
	}
	ok, _, _ := setForegroundWindow.Call(target.window)
	focusLog("final restore hwnd=%#x result=%d", target.window, ok)
	deadline := time.Now().Add(300*time.Millisecond)
	for !windowHasFocus(target.window) {
		if !s.ownDestinationPause(target) || time.Now().After(deadline) {
			return fmt.Errorf("could not restore the original destination to insert the final text")
		}
		time.Sleep(10*time.Millisecond)
	}
	return nil
}

// ReviseDictation is the clicked microphone path: only cumulative text
// revisions, no synthesized Ctrl or Win key events.
func (s *WindowService) ReviseDictation(id uint64,text string,final bool) (accepted bool, err error) {
	s.insertionMu.Lock()
	defer s.insertionMu.Unlock()
	if s.loggedRevisionID != id {
		s.loggedRevisionID = id
		active := foregroundTarget()
		focusLog("first revision id=%d target=%#x foreground=%#x", id, s.destination.window, active.window)
	}
	defer func(){
		if err != nil {
			active := foregroundTarget()
			focusLog("revision failed id=%d target=%#x foreground=%#x error=%v", id, s.destination.window, active.window, err)
		}
	}()
	// Check the lease before considering the own-window exception.
	target := s.destination
	if id != s.destinationID || target.window == 0 {
		return false, fmt.Errorf("the dictation destination is no longer available")
	}
	if s.ownDestinationPause(target) {
		if s.insertion.failed {
			return false, fmt.Errorf("insertion stopped for this dictation")
		}
		if s.insertion.text == text {
			return true, nil // Nothing remains to send, including on stop.
		}
		if !final {
			return false, nil // Keep the latest snapshot pending.
		}
		if err := s.restoreClickDestination(target); err != nil {
			return false, err
		}
	}
	target,err = s.checkedDestination(id)
	if err!=nil{return false,err}
	return s.insertion.apply(text,func(edit textRevision)(bool,error){
		guard:=func()bool{
			return !s.panelOpen.Load() && windowHasFocus(target.window)
		}
		wait:=100*time.Millisecond
		if final{wait=2*time.Second}
		deadline:=time.Now().Add(wait)
		for {
			if !guard() || !windowHasFocus(target.window) {
				if !final && s.ownDestinationPause(target) { return false, nil }
				return false,fmt.Errorf("the original destination lost focus")
			}
			if !revisionOtherModifier() && revisionPressedCtrl()==0 {
				sent,_,err:=sendRevision(target,edit,0,guard)
				if err==nil{return true,nil}
				if sent == 0 && !final && s.ownDestinationPause(target) { return false, nil }
				if sent!=0 || !guard() || !windowHasFocus(target.window) ||
					(!revisionOtherModifier() && revisionPressedCtrl()==0) {
					return false,err
				}
			}
			if time.Now().After(deadline){
				if final{return false,fmt.Errorf("modifier keys are still pressed")}
				return false,nil
			}
			time.Sleep(10*time.Millisecond)
		}
	})
}

// InsertReleasedDictation uses the original one-shot Build 37 injector.
// There are no revisions or modifier manipulation in push-to-talk mode.
func (s *WindowService) InsertReleasedDictation(id uint64,text string) error {
	s.insertionMu.Lock()
	defer s.insertionMu.Unlock()
	target,err:=s.checkedDestination(id)
	if err!=nil{return err}
	return insertAtFocus(target,text)
}

func (s *WindowService) ReleaseDestination(id uint64) {
	s.insertionMu.Lock()
	defer s.insertionMu.Unlock()
	s.focusMu.Lock()
	defer s.focusMu.Unlock()
	if id==s.destinationID {
		s.destination=focusTarget{}
		s.insertion=revisionWriter{}
	}
}
