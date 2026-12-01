package desktop

import "testing"

func TestHotkey(t *testing.T) {
	type step struct {
		key        uint32
		down       bool
		allowStart bool
		want       hotkeyEvent
	}
	ctrlDown := step{keyLeftCtrl, true, true, hotkeyEvent{}}
	ctrlUp := step{keyLeftCtrl, false, true, hotkeyEvent{}}
	winDown := step{keyLeftWin, true, true, hotkeyEvent{started: true, swallow: true}}

	tests := []struct {
		name  string
		steps []step
	}{
		{
			name: "release Win first and ignore autorepeat",
			steps: []step{
				ctrlDown,
				winDown,
				{keyLeftWin, true, true, hotkeyEvent{swallow: true}},
				{keyLeftWin, false, true, hotkeyEvent{released: true, swallow: true}},
				{keyLeftCtrl, false, true, hotkeyEvent{finished: true}},
			},
		},
		{
			name: "release Ctrl first and finish once",
			steps: []step{
				ctrlDown,
				winDown,
				{keyLeftCtrl, false, true, hotkeyEvent{released: true}},
				{keyLeftWin, false, true, hotkeyEvent{finished: true, swallow: true}},
				{keyLeftWin, false, true, hotkeyEvent{}},
				ctrlDown,
				winDown,
			},
		},
		{
			name: "standalone Win and Win before Ctrl pass through",
			steps: []step{
				{keyLeftWin, true, true, hotkeyEvent{}},
				ctrlDown,
				{keyLeftWin, true, true, hotkeyEvent{}},
				{keyLeftWin, false, true, hotkeyEvent{}},
				ctrlUp,
			},
		},
		{
			name: "third key cancels insertion",
			steps: []step{
				ctrlDown,
				winDown,
				{0x41, true, true, hotkeyEvent{}},
				{keyLeftWin, false, true, hotkeyEvent{released: true, swallow: true}},
				ctrlUp,
			},
		},
		{
			name: "right modifiers and guarded start",
			steps: []step{
				{keyRightCtrl, true, true, hotkeyEvent{}},
				{keyRightWin, true, false, hotkeyEvent{}},
				{keyRightWin, false, true, hotkeyEvent{}},
				{keyRightWin, true, true, hotkeyEvent{started: true, swallow: true}},
				{keyRightCtrl, false, true, hotkeyEvent{released: true}},
				{keyRightWin, false, true, hotkeyEvent{finished: true, swallow: true}},
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var chord hotkey
			for i, step := range tt.steps {
				if got := chord.update(step.key, step.down, step.allowStart); got != step.want {
					t.Fatalf("step %d: got %+v, want %+v", i+1, got, step.want)
				}
			}
		})
	}
}
