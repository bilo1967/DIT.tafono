//go:build !inputtest

package desktop

import (
	"fmt"
	"os"
	"sync/atomic"
	"time"
	"unsafe"
)

// Watch only foreground-window changes, not mouse clicks, keyboard editing
// or caret movement. The WinEvent callback performs atomic operations only.
type destinationWatch struct {
	window uintptr
	lost atomic.Bool
}

func (s *WindowService) rememberedWindow() uintptr {return s.previousWindow.Load()}

func (s *WindowService) rememberForeground(window uintptr) {
	if window==0{return}
	s.previousWindow.Store(window)
	if watch:=s.focusWatch.Load();watch!=nil && window!=watch.window {
		watch.lost.Store(true)
	}
}

func externalTarget(target focusTarget) bool {
	return target.window!=0 && target.process!=0 && target.process!=uint32(os.Getpid())
}

// startDestination is called with insertionMu held. Every dictation owns
// a new lease and an empty native revision writer.
func (s *WindowService) startDestination(target focusTarget) (uint64,error) {
	if !externalTarget(target){return 0,fmt.Errorf("no external text destination has focus")}
	watch:=&destinationWatch{window:target.window}
	s.focusMu.Lock()
	s.destinationID++
	id:=s.destinationID
	s.destination=target
	s.insertion=revisionWriter{}
	s.focusWatch.Store(watch)
	s.focusMu.Unlock()
	if currentFocus()!=target {
		watch.lost.Store(true)
		return id,nil
	}
	return id,nil
}

// CaptureDestination is used only for the clicked microphone. The compact
// bar normally remains passive. If WebView2 activated it, restore the last
// external window once, at the beginning, never during later revisions.
func (s *WindowService) CaptureDestination() (uint64,error) {
	s.insertionMu.Lock()
	defer s.insertionMu.Unlock()
	target:=currentFocus()
	if !externalTarget(target) {
		foreground,_,_:=getForegroundWindow.Call()
		previous:=s.rememberedWindow()
		var pid uint32
		getWindowThreadProcessID.Call(previous,uintptr(unsafe.Pointer(&pid)))
		if foreground!=uintptr(s.window.NativeWindow()) || previous==0 ||
			pid==0 || pid==uint32(os.Getpid()) || s.panelOpen.Load() {
			return 0,fmt.Errorf("no external text destination has focus")
		}
		setForegroundWindow.Call(previous)
		deadline:=time.Now().Add(300*time.Millisecond)
		for {
			target=currentFocus()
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
	target:=currentFocus()
	if window==0 || target.window!=uintptr(window) {
		return 0,fmt.Errorf("the selected window changed after shortcut release")
	}
	return s.startDestination(target)
}

func (s *WindowService) checkedDestination(id uint64) (focusTarget,error) {
	s.focusMu.Lock()
	target:=s.destination
	watch:=s.focusWatch.Load()
	valid:=id==s.destinationID && target.window!=0 && watch!=nil
	s.focusMu.Unlock()
	if !valid{return focusTarget{},fmt.Errorf("the dictation destination is no longer available")}
	if watch.lost.Load() || s.panelOpen.Load() || currentFocus()!=target {
		watch.lost.Store(true)
		return focusTarget{},fmt.Errorf("the original destination lost focus")
	}
	return target,nil
}

// CheckDestination is also called periodically while click dictation is
// active, so the history-only notice does not depend on a new ASR packet.
func (s *WindowService) CheckDestination(id uint64) error {
	_,err:=s.checkedDestination(id)
	return err
}

// ReviseDictation is the clicked microphone path: only cumulative text
// revisions, no synthesized Ctrl or Win key events.
func (s *WindowService) ReviseDictation(id uint64,text string,final bool) (bool,error) {
	s.insertionMu.Lock()
	defer s.insertionMu.Unlock()
	target,err:=s.checkedDestination(id)
	if err!=nil{return false,err}
	return s.insertion.apply(text,func(edit textRevision)(bool,error){
		guard:=func()bool{
			watch:=s.focusWatch.Load()
			return watch!=nil && !watch.lost.Load() && !s.panelOpen.Load()
		}
		wait:=100*time.Millisecond
		if final{wait=2*time.Second}
		deadline:=time.Now().Add(wait)
		for {
			if !guard() || currentFocus()!=target{return false,fmt.Errorf("the original destination lost focus")}
			if !revisionOtherModifier() && revisionPressedCtrl()==0 {
				sent,_,err:=sendRevision(target,edit,0,guard)
				if err==nil{return true,nil}
				if sent!=0 || !guard() || currentFocus()!=target ||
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
		s.focusWatch.Store(nil)
		s.insertion=revisionWriter{}
	}
}
