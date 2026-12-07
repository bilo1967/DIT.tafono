//go:build !inputtest

package desktop

import (
	"fmt"
	"os"
	"time"
	"unsafe"
)

type foregroundSnapshot struct {
	window uintptr
	target focusTarget
}
type shortcutSnapshot struct {
	target focusTarget
	epoch uint64
}

func (s *WindowService) rememberedWindow() uintptr {
	if previous:=s.previousFocus.Load();previous!=nil{return previous.window}
	return 0
}

func (s *WindowService) rememberForeground(window uintptr) {
	var process uint32
	thread, _, _ := getWindowThreadProcessID.Call(window, uintptr(unsafe.Pointer(&process)))
	if thread == 0 || process == uint32(os.Getpid()) {
		return
	}
	target := focusForWindow(window)
	// WinEvent runs on the hook message thread. Publish without waiting
	// for a mutex held by a Wails service or another window thread.
	if previous:=s.previousFocus.Load();target.window==0 && previous!=nil && previous.window==window {
		target=previous.target
	}
	s.previousFocus.Store(&foregroundSnapshot{window:window,target:target})
}

// CaptureDestination records an external target once, before the decoder
// begins. The input state is reset independently for every dictation.
func (s *WindowService) CaptureDestination(pushToTalk bool) (uint64,error) {
	s.insertionMu.Lock()
	defer s.insertionMu.Unlock()
	if !revisionHooksReady.Load() { return 0,fmt.Errorf("input hooks are not ready") }
	var target focusTarget
	epoch:=revisionEpoch.Load()
	if pushToTalk {
		if previous:=s.pushFocus.Load();previous!=nil {
			target,epoch=previous.target,previous.epoch
		}
	} else {
		target=currentFocus()
		if target.process==uint32(os.Getpid()) || target.window==0 {
			if previous:=s.previousFocus.Load();previous!=nil {
				target=focusForWindow(previous.window)
				if target.window==0 {target=previous.target}
			}
		}
	}
	if target.window==0 || target.process==uint32(os.Getpid()) {
		return 0,fmt.Errorf("no external text destination had focus")
	}
	s.focusMu.Lock()
	s.destinationID++
	id:=s.destinationID
	s.destination=target
	s.destinationEpoch=epoch
	s.restoreDestination=!pushToTalk
	s.insertion=revisionWriter{}
	s.focusMu.Unlock()
	// The passive bar should not activate, but WebView2 can explicitly focus
	// its host on some systems. Return immediately, before the first result.
	if !pushToTalk && currentFocus()!=target {
		if err:=s.restoreRevisionTarget(target);err!=nil {
			s.focusMu.Lock()
			s.destination=focusTarget{}
			s.focusMu.Unlock()
			return 0,err
		}
	}
	return id,nil
}

func (s *WindowService) restoreRevisionTarget(target focusTarget) error {
	if currentFocus()==target { return nil }
	foreground,_,_:=getForegroundWindow.Call()
	var process uint32
	thread,_,_:=getWindowThreadProcessID.Call(target.window,uintptr(unsafe.Pointer(&process)))
	background:=focusForWindow(target.window)
	previous:=s.rememberedWindow()
	if foreground!=uintptr(s.window.NativeWindow()) || previous!=target.window ||
		uint32(thread)!=target.thread || process!=target.process ||
		(background.window!=0 && background!=target) || s.panelOpen.Load() {
		return fmt.Errorf("the original destination no longer has focus")
	}
	setForegroundWindow.Call(target.window)
	deadline:=time.Now().Add(300*time.Millisecond)
	for currentFocus()!=target {
		foreground,_,_=getForegroundWindow.Call()
		if (foreground!=uintptr(s.window.NativeWindow()) && foreground!=target.window) || time.Now().After(deadline) {
			return fmt.Errorf("could not restore the original destination")
		}
		time.Sleep(10*time.Millisecond)
	}
	return nil
}

// ReviseDictation accepts exactly the cumulative snapshot shown by the UI.
// Only the tested suffix edit is sent, and only after checking focus,
// physical input and modifiers. An unsafe modifier state can be deferred.
func (s *WindowService) ReviseDictation(id uint64, text string, final bool) (bool,error) {
	s.insertionMu.Lock()
	defer s.insertionMu.Unlock()
	s.focusMu.Lock()
	target,restore,epoch:=s.destination,s.restoreDestination,s.destinationEpoch
	valid:=id==s.destinationID && target.window!=0
	s.focusMu.Unlock()
	if !valid { return false,fmt.Errorf("the dictation destination is no longer available") }
	return s.insertion.apply(text,func(edit textRevision)(bool,error){
		guard:=func()bool{return revisionHooksReady.Load() && revisionEpoch.Load()==epoch && !s.panelOpen.Load()}
		if !guard(){return false,fmt.Errorf("physical input changed the destination")}
		if restore && currentFocus()!=target {
			if err:=s.restoreRevisionTarget(target);err!=nil{return false,err}
		}
		// During normal release, wait for the real modifiers to clear.
		// During acquisition, use the same captured Ctrl mask as the console test.
		wait:=100*time.Millisecond
		if final {wait=2*time.Second}
		deadline:=time.Now().Add(wait)
		for {
			if !guard()||currentFocus()!=target{return false,fmt.Errorf("the original destination changed")}
			ctrl:=uint8(0)
			if !restore && !final {ctrl=uint8(revisionHeldCtrl.Load())}
			if !revisionOtherModifier() && revisionPressedCtrl()==ctrl {
				stillValid:=func()bool{
					return guard() && (restore || final || uint8(revisionHeldCtrl.Load())==ctrl)
				}
				sent,_,err:=sendRevision(target,edit,ctrl,stillValid)
				if err==nil{return true,nil}
				// No events were sent and the chord changed before the batch:
				// defer only this transient race, never a partial input error.
				if sent==0 && guard() && currentFocus()==target &&
					(revisionOtherModifier() || revisionPressedCtrl()!=ctrl || !stillValid()) {
					if !final{return false,nil}
				} else {return false,err}
			}
			if time.Now().After(deadline){
				if final{return false,fmt.Errorf("modifier keys are still pressed")}
				return false,nil
			}
			time.Sleep(10*time.Millisecond)
		}
	})
}

// ReleaseDestination invalidates the lease without affecting a new session.
func (s *WindowService) ReleaseDestination(id uint64) {
	s.insertionMu.Lock()
	defer s.insertionMu.Unlock()
	s.focusMu.Lock()
	defer s.focusMu.Unlock()
	if id==s.destinationID {
		s.destination=focusTarget{}
		s.restoreDestination=false
		s.insertion=revisionWriter{}
	}
}
