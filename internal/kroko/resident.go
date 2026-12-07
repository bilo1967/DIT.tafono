package kroko

import (
	"context"

	shared "github.com/bilo1967/dit-asrlib/kroko"
)

// residentProcess owns the lifetime of a loaded model independently of the
// preparation request and the individual microphone sessions.
type residentProcess struct {
	*shared.Process
	cancel context.CancelFunc
}

func (p *residentProcess) close() {
	p.cancel()
	p.Process.Close()
}

// Cancellation is linked only during startup, as in LS.DIT. A successful
// preparation must survive cancellation of the download/preparation context.
func openResident(ctx context.Context, base string, model shared.Model, cfg shared.Config, key string, words shared.HotWords) (*residentProcess, error) {
	lifetime, cancel := context.WithCancel(context.Background())
	detach := context.AfterFunc(ctx, cancel)
	process, err := shared.StartProcess(lifetime, base, model, cfg, key, words)
	detached := detach()
	if err != nil {
		cancel()
		return nil, err
	}
	if !detached || ctx.Err() != nil {
		cancel()
		process.Close()
		return nil, context.Canceled
	}
	return &residentProcess{Process: process, cancel: cancel}, nil
}
