package desktop

const (
	keyLeftCtrl  = 0xa2
	keyRightCtrl = 0xa3
	keyLeftWin   = 0x5b
	keyRightWin  = 0x5c
)

type hotkey struct {
	ctrl      uint8
	win       uint8
	captured  uint8
	cancelled bool
}

type hotkeyEvent struct {
	started  bool
	released bool
	finished bool
	swallow  bool
}

func (h *hotkey) update(key uint32, down, allowStart bool) hotkeyEvent {
	var event hotkeyEvent
	wasHeld := h.captured != 0 && h.ctrl != 0 && h.win != 0
	switch key {
	case keyLeftCtrl, keyRightCtrl:
		bit := uint8(1 << (key - keyLeftCtrl))
		if down {
			h.ctrl |= bit
		} else {
			h.ctrl &^= bit
		}
	case keyLeftWin, keyRightWin:
		bit := uint8(1 << (key - keyLeftWin))
		if down {
			if h.win&bit == 0 {
				if h.captured != 0 {
					h.captured |= bit
				} else if h.win == 0 && h.ctrl != 0 && allowStart {
					h.captured = bit
					h.cancelled = false
					event.started = true
				}
			}
			h.win |= bit
		} else {
			h.win &^= bit
		}
		event.swallow = h.captured&bit != 0
	default:
		// Inserting the test sentence is only appropriate for the bare chord.
		if down && h.captured != 0 {
			h.cancelled = true
		}
	}

	event.released = wasHeld && (h.ctrl == 0 || h.win == 0)
	// Keep swallowing captured Win keys until they have all been released,
	// including when the user releases Ctrl first.
	if h.captured != 0 && h.ctrl == 0 && h.win == 0 {
		event.finished = !h.cancelled
		h.captured = 0
	}
	return event
}

// heldCtrl reports the physical Ctrl keys belonging to a captured bare chord.
// The Win key is swallowed by the low-level hook, not injected during dictation.
func (h *hotkey) heldCtrl() uint8 {
	if h.captured&h.win == 0 || h.cancelled {
		return 0
	}
	return h.ctrl
}

// physicalCtrl is also used for marked synthetic restores. It remains valid
// when Win was released first but the user is still physically holding Ctrl.
func (h *hotkey) physicalCtrl(key uint32) bool {
	return key >= keyLeftCtrl && key <= keyRightCtrl && h.ctrl&(1<<(key-keyLeftCtrl)) != 0
}
