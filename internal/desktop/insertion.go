package desktop

import (
	"errors"
	"strings"
)

// insertionLedger tracks the exact prefix accepted by SendInput for a single
// destination lease. Replayed/stale cumulative requests are harmless; an
// uncertain partial write is never retried. The caller serializes access.
type insertionLedger struct {
	sent string
	failed bool
}

func (l *insertionLedger) write(prefix string, send func(string) (bool, error)) (bool, error) {
	if l.failed {
		return false, errors.New("insertion has stopped for this dictation")
	}
	if strings.HasPrefix(l.sent, prefix) {
		return true, nil
	}
	if !strings.HasPrefix(prefix, l.sent) {
		l.failed = true
		return false, errors.New("the text already inserted into the destination was revised")
	}
	ok, err := send(prefix[len(l.sent):])
	if err != nil {
		l.failed = true
		return false, err
	}
	if ok {
		l.sent = prefix
	}
	return ok, nil
}
