package desktop

import (
	"testing"
	"unsafe"
)

func TestDictationInputBatch(t *testing.T) {
	events := dictationInputs("a\nè", 3)
	if len(events) != 10 { t.Fatalf("got %d events", len(events)) }
	keys := make([]keyboardInput, len(events))
	for i := range events {
		if events[i].kind != inputKeyboard { t.Fatal("non-keyboard event") }
		keys[i] = *(*keyboardInput)(unsafe.Pointer(&events[i].data))
	}
	if keys[0].virtualKey != keyLeftCtrl || keys[0].flags != keyEventKeyUp ||
		keys[1].virtualKey != keyRightCtrl || keys[1].flags != keyEventExtended|keyEventKeyUp {
		t.Fatalf("release events: %+v", keys[:2])
	}
	if keys[2].scanCode != 'a' || keys[2].flags != keyEventUnicode ||
		keys[3].flags != keyEventUnicode|keyEventKeyUp ||
		keys[4].virtualKey != keyReturn || keys[4].flags != 0 ||
		keys[5].virtualKey != keyReturn || keys[5].flags != keyEventKeyUp ||
		keys[6].scanCode != 'è' || keys[7].flags != keyEventUnicode|keyEventKeyUp {
		t.Fatalf("text events: %+v", keys[2:8])
	}
	if keys[8].virtualKey != keyLeftCtrl || keys[8].flags != 0 || keys[8].extraInfo != ctrlRestoreTag ||
		keys[9].virtualKey != keyRightCtrl || keys[9].flags != keyEventExtended || keys[9].extraInfo != ctrlRestoreTag {
		t.Fatalf("restore events: %+v", keys[8:])
	}
	for _, event := range dictationInputs("x", 0) {
		k := (*keyboardInput)(unsafe.Pointer(&event.data))
		if k.virtualKey != 0 || k.extraInfo != 0 { t.Fatalf("ordinary input injected modifiers: %+v", k) }
	}
}
