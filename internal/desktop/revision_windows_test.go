package desktop

import (
	"testing"
	"unsafe"
)

func TestRevisionInputBatch(t *testing.T) {
	events := revisionInputs(textRevision{erase:2,append:"è\n"},3)
	if len(events) != 12 { t.Fatalf("input event count: %d",len(events)) }
	keys := make([]keyboardInput,len(events))
	for i := range events {
		if events[i].kind != inputKeyboard { t.Fatal("not a keyboard event") }
		keys[i] = *(*keyboardInput)(unsafe.Pointer(&events[i].data))
	}
	if keys[0].virtualKey != keyLeftCtrl || keys[0].flags != keyEventKeyUp ||
		keys[1].virtualKey != keyRightCtrl || keys[1].flags != revisionExtended|keyEventKeyUp {
		t.Fatalf("Ctrl release: %+v",keys[:2])
	}
	for i := 2; i < 6; i++ {
		if keys[i].virtualKey != revisionBackspace || keys[i].flags != uint32(i%2)*keyEventKeyUp {
			t.Fatalf("backspace %d: %+v",i,keys[i])
		}
	}
	if keys[6].scanCode != 'è' || keys[6].flags != keyEventUnicode ||
		keys[7].flags != keyEventUnicode|keyEventKeyUp ||
		keys[8].virtualKey != keyReturn || keys[8].flags != 0 ||
		keys[9].virtualKey != keyReturn || keys[9].flags != keyEventKeyUp {
		t.Fatalf("replacement: %+v",keys[6:10])
	}
	if keys[10].virtualKey != keyLeftCtrl || keys[10].extraInfo != revisionRestoreTag ||
		keys[11].virtualKey != keyRightCtrl || keys[11].flags != revisionExtended ||
		keys[11].extraInfo != revisionRestoreTag {
		t.Fatalf("Ctrl restore: %+v",keys[10:])
	}
	if len(revisionInputs(textRevision{},3)) != 0 { t.Fatal("unchanged snapshot injected events") }
	for _, e := range revisionInputs(textRevision{append:"a"},0) {
		k := (*keyboardInput)(unsafe.Pointer(&e.data))
		if k.virtualKey != 0 || k.extraInfo != 0 { t.Fatal("F8 path injected a modifier") }
	}
}
