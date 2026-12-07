package desktop

import "errors"

// revisionWriter records only snapshots actually accepted by the input
// injector. It is reset for each destination lease, and has one owner.
type revisionWriter struct {
	text string
	failed bool
}

func (w *revisionWriter) apply(next string, send func(textRevision) (bool,error)) (bool,error) {
	if w.failed { return false, errors.New("insertion stopped for this dictation") }
	edit := planRevision(w.text,next)
	if edit.erase == 0 && edit.append == "" { return true,nil }
	accepted,err := send(edit)
	if err != nil {
		w.failed = true
		return false,err
	}
	if accepted { w.text = next }
	return accepted,nil
}
