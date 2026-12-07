package kroko

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"time"

	"github.com/bilo1967/DIT.tafono/internal/config"
	shared "github.com/bilo1967/dit-asrlib/kroko"
	"github.com/wailsapp/wails/v3/pkg/application"
)

// ModelState is shared by the toolbar and the separate Settings webview.
type ModelState struct {
	Revision uint64 `json:"revision"`
	Selected string `json:"selected"`
	Active string `json:"active"`
	Pending string `json:"pending"`
	Phase string `json:"phase"`
	Bytes int64 `json:"bytes"`
	Total int64 `json:"total"`
	Error string `json:"error"`
	Installed []string `json:"installed"`
	HotWords shared.HotWordsStatus `json:"hotWords"`
}

type ModelService struct {
	app *application.App
	base string
	mu sync.Mutex
	state ModelState
	current *residentProcess
	cancel context.CancelFunc
	changed chan struct{}
	gate chan struct{}
	prepareDone chan struct{}
	started bool
	closing bool
	reloadHotWords bool
}

// Register serves the local recognizer and its model controls.
func Register(app *application.App, base string) {
	models := newModelService(app, base)
	app.RegisterService(application.NewService(models))
	app.HandleStream("kroko-audio", models.audio)
	app.OnShutdown(models.close)
}

func newModelService(app *application.App, base string) *ModelService {
	service := &ModelService{app: app, base: base, changed: make(chan struct{}), gate: make(chan struct{}, 1)}
	service.state.Selected = defaultKrokoModel
	service.state.Installed = []string{}
	for _, model := range shared.Models() {
		if model.Cached(base) { service.state.Installed = append(service.state.Installed, model.ID) }
	}
	if cfg, err := loadKrokoConfig(); err == nil {
		service.state.Selected = cfg.Model
	}
	return service
}

func (s *ModelService) Catalog() []shared.Model { return shared.Models() }

func (s *ModelService) State() ModelState {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.snapshot()
}

func (s *ModelService) snapshot() ModelState {
	state := s.state
	state.Installed = append([]string{}, state.Installed...)
	if s.current != nil {
		state.HotWords = s.current.HotWordsStatus()
	}
	return state
}

func (s *ModelService) publish() {
	s.state.Revision++
	close(s.changed)
	s.changed = make(chan struct{})
	s.app.Event.Emit("taf:models", s.snapshot())
}

func (s *ModelService) Startup() ModelState {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.started && !s.closing {
		s.started = true
		model, _ := shared.ModelForID(s.state.Selected)
		s.start(model)
	}
	return s.snapshot()
}

func (s *ModelService) Select(id string) error {
	model, err := shared.ModelForID(id)
	if err != nil { return err }
	s.mu.Lock()
	defer s.mu.Unlock()
	switch {
	case s.closing:
		return errors.New("the application is closing")
	case s.state.Pending != "":
		return errors.New("another model is being prepared")
	case s.state.Active == model.ID:
		return nil
	default:
		s.start(model)
		return nil
	}
}

func (s *ModelService) ReloadHotWords() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closing {
		return nil
	}
	if s.state.Pending != "" {
		s.reloadHotWords = true
		return nil
	}
	if s.state.Active == "" {
		return nil
	}
	model, err := shared.ModelForID(s.state.Active)
	if err != nil {
		return err
	}
	s.start(model)
	return nil
}

// A download or preparation never replaces the selected model until it can
// accept sessions. A failed or cancelled switch leaves the current model warm.
func (s *ModelService) start(model shared.Model) {
	ctx, cancel := context.WithCancel(context.Background())
	s.cancel = cancel
	s.state.Pending, s.state.Phase, s.state.Error = model.ID, "loading", ""
	s.state.Bytes, s.state.Total = 0, 0
	if !model.Cached(s.base) { s.state.Phase = "downloading" }
	s.publish()
	done := make(chan struct{})
	s.prepareDone = done
	go func() {
		defer close(done)
		s.prepare(ctx, model)
	}()
}

func (s *ModelService) Cancel(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.state.Pending == id && s.cancel != nil {
		s.state.Phase = "cancelling"
		s.cancel()
		s.publish()
	}
}

func (s *ModelService) prepare(ctx context.Context, model shared.Model) {
	process, err := s.load(ctx, model)
	defer func() {
		if process != nil { process.close() }
	}()
	if err == nil {
		// Let an ongoing dictation finish on the previous model before switching.
		select {
		case s.gate <- struct{}{}:
			defer func() { <-s.gate }()
		case <-ctx.Done():
			err = ctx.Err()
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closing { return }
	if ctx.Err() != nil { err = ctx.Err() }
	if err == nil {
		cfg, configErr := loadKrokoConfig()
		if configErr == nil {
			cfg.Model = model.ID
			configErr = saveKrokoConfig(cfg)
		}
		err = configErr
	}
	if err == nil {
		old := s.current
		s.current, s.state.Active, s.state.Selected = process, model.ID, model.ID
		process = nil
		if old != nil { old.close() }
	}
	s.cancel()
	s.cancel = nil
	s.state.Pending, s.state.Phase = "", ""
	if err != nil && !errors.Is(err, context.Canceled) { s.state.Error = err.Error() }
	queued := s.reloadHotWords
	s.reloadHotWords = false
	s.publish()
	if queued && s.state.Active != "" {
		active, _ := shared.ModelForID(s.state.Active)
		s.start(active)
	}
}

func (s *ModelService) load(ctx context.Context, model shared.Model) (*residentProcess, error) {
	if !model.Cached(s.base) {
		client := &http.Client{Timeout: 20*time.Minute}
		err := shared.DownloadModel(ctx, client, model.URL(), model.Path(s.base), model, func(bytes, total int64) {
			s.mu.Lock()
			defer s.mu.Unlock()
			if ctx.Err() != nil || s.closing { return }
			s.state.Bytes, s.state.Total = bytes, total
			s.publish()
		})
		if err != nil { return nil, fmt.Errorf("%s %s: %w", model.Language, model.Label, err) }
	}
	s.mu.Lock()
	if !s.closing {
		found := false
		for _, id := range s.state.Installed { found = found || id == model.ID }
		if !found { s.state.Installed = append(s.state.Installed, model.ID) }
		if ctx.Err() == nil { s.state.Phase = "loading" }
		s.publish()
	}
	s.mu.Unlock()
	cfg, err := loadKrokoConfig()
	if err != nil { return nil, err }
	cfg.Model = model.ID
	var key string
	if model.Pro {
		key, err = config.ReadKrokoProKey()
		if err != nil {
			return nil, err
		}
	}
	words, err := config.LoadPortableHotWords(s.base)
	if err != nil {
		return nil, err
	}
	return openResident(ctx, s.base, model, cfg, key, shared.HotWords{Text: words.Text, Boost: words.Boost})
}

func (s *ModelService) close() {
	s.mu.Lock()
	s.closing = true
	if s.cancel != nil { s.cancel() }
	current, pending := s.current, s.prepareDone
	s.mu.Unlock()
	if current != nil { current.close() }
	if pending != nil { <-pending }
}

func (s *ModelService) audio(conn *application.StreamConn) {
	defer conn.Close()
	if err := s.streamAudio(conn); err != nil {
		_ = conn.SendJSON(map[string]string{"type":"error", "message":err.Error()})
	}
}

func (s *ModelService) streamAudio(conn *application.StreamConn) error {
	ctx := conn.Context()
	for {
		s.mu.Lock()
		hasCurrent := s.current != nil
		pending, message, changed := s.state.Pending, s.state.Error, s.changed
		s.mu.Unlock()
		if hasCurrent {
			select {
			case s.gate <- struct{}{}:
				s.mu.Lock()
				process, id := s.current, s.state.Active
				s.mu.Unlock()
				if process != nil {
					defer func() { <-s.gate }()
					model, _ := shared.ModelForID(id)
					// RunAudio owns the stream and reports any transport error itself.
					if err := shared.RunAudio(conn, process.Process, model, 0, shared.Diagnostics{}); err != nil {
						s.mu.Lock()
						if !s.closing && s.current == process {
							s.current, s.state.Active = nil, ""
							s.state.Error = "The local recognizer stopped: " + err.Error()
							s.publish()
						}
						s.mu.Unlock()
						process.close()
					}
					return nil
				}
				<-s.gate
				continue
			case <-ctx.Done():
				return nil
			}
		}
		if pending == "" {
			if message == "" { message = "Select a model in Settings." }
			return errors.New(message)
		}
		select {
		case <-changed:
		case <-ctx.Done():
			return nil
		}
	}
}
