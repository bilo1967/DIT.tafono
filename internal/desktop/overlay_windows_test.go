//go:build !inputtest

package desktop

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
	// A later update must restore the overlay to the topmost group.
	getWindowLong := user32.NewProc("GetWindowLongW")
	isTopmost := func() bool {
		style, _, _ := getWindowLong.Call(overlay.hwnd, ^uintptr(19)) // GWL_EXSTYLE (-20)
		return style&0x08 != 0
	}
	if !isTopmost() {
		t.Fatal("capture overlay did not open topmost")
	}
	const noMoveOrSize = 3
	if ok, _, err := setWindowPos.Call(overlay.hwnd, ^uintptr(1), 0, 0, 0, 0, swpNoActivate|noMoveOrSize); ok == 0 {
		t.Fatalf("demote capture overlay: %v", err)
	}
	if err := overlay.update(state, 0, foreground); err != nil {
		t.Fatal(err)
	}
	for deadline := time.Now().Add(2 * time.Second); !isTopmost() && time.Now().Before(deadline); {
		time.Sleep(10 * time.Millisecond)
	}
	if !isTopmost() {
		t.Fatal("capture overlay did not return to topmost")
	}
	active, _, _ = getForegroundWindow.Call()
	if active == overlay.hwnd || (foreground != 0 && active != foreground) {
		t.Fatalf("raising the overlay changed the foreground from %#x to %#x", foreground, active)
	}
	state.Phase = ""
	if err := overlay.update(state, 0, foreground); err != nil {
		t.Fatal(err)
	}
	waitForVisibility(false)
}
