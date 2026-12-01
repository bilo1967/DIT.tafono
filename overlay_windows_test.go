//go:build !inputtest

package main

import (
	"testing"
	"time"
)

func TestCaptureOverlayDoesNotActivate(t *testing.T) {
	var overlay overlayWindow
	defer overlay.close()
	foreground, _, _ := getForegroundWindow.Call()
	state := CaptureOverlayState{Phase: "listening", Compact: true, Language: "Italian"}
	if err := overlay.update(state, 0, foreground); err != nil {
		t.Fatal(err)
	}
	isWindowVisible := user32.NewProc("IsWindowVisible")
	waitForVisibility := func(want bool) {
		t.Helper()
		for deadline := time.Now().Add(2 * time.Second); time.Now().Before(deadline); {
			visible, _, _ := isWindowVisible.Call(overlay.hwnd)
			if (visible != 0) == want {
				return
			}
			time.Sleep(10 * time.Millisecond)
		}
		t.Fatalf("capture overlay did not reach visible=%t", want)
	}
	waitForVisibility(true)
	active, _, _ := getForegroundWindow.Call()
	if active == overlay.hwnd || (foreground != 0 && active != foreground) {
		t.Fatalf("capture overlay changed the foreground from %#x to %#x", foreground, active)
	}
	state.Phase = ""
	if err := overlay.update(state, 0, foreground); err != nil {
		t.Fatal(err)
	}
	waitForVisibility(false)
}
