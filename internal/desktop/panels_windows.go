//go:build !inputtest

package desktop

import (
	"fmt"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

// OpenPanel opens a modal owned by the main window and passes its initial UI state.
func (s *WindowService) OpenPanel(name, state string) error {
	var title string
	var height int
	switch name {
	case "settings":
		title, height = "Settings", 645
	case "commands":
		title, height = "Voice Commands and Hot Words", 505
	case "history":
		title, height = "Clipboard", 480
	default:
		return fmt.Errorf("unknown panel: %s", name)
	}

	s.panelMu.Lock()
	defer s.panelMu.Unlock()
	if s.panel != nil {
		return fmt.Errorf("a modal window is already open")
	}
	const width = 460
	x, y := s.window.Position()
	ownerWidth, ownerHeight := s.window.Size()
	screen, _ := s.window.GetScreen()
	if screen != nil {
		height = min(height, screen.WorkArea.Height)
	}
	x += (ownerWidth - width) / 2
	y += (ownerHeight - height) / 2
	if screen != nil {
		work := screen.WorkArea
		x = max(work.X, min(x, work.X+work.Width-width))
		y = max(work.Y, min(y, work.Y+work.Height-height))
	}
	s.panelState = state
	s.panelRevision++
	url := fmt.Sprintf("http://wails.localhost/?panel=%s&open=%d", name, s.panelRevision)
	modal := s.panelViews[name]
	if modal == nil {
		modal = s.app.Window.NewWithOptions(application.WebviewWindowOptions{
			Name: name,
			Title: title + " – " + productName,
			URL: url,
			Width: width,
			Height: height,
			X: x,
			Y: y,
			InitialPosition: application.WindowXY,
			Frameless: true,
			Hidden: true,
			DisableResize: true,
		})
		s.panelViews[name] = modal
		modal.RegisterHook(events.Common.WindowClosing, func(event *application.WindowEvent) {
			if s.app.Context().Err() == nil {
				event.Cancel()
				s.dismissPanel(modal)
			}
		})
	} else {
		modal.SetSize(width, height)
		modal.SetPosition(x, y)
		modal.SetURL(url)
	}
	s.panel = modal
	s.panelOpen.Store(true)
	s.overlay.setPanelOpen(true)
	modal.Show()
	s.window.AttachModal(modal)
	// The capture overlay may have temporarily promoted the expanded
	// owner to TOPMOST. Always put its modal in the same group, after
	// attaching the owner, so the editor cannot end up behind it.
	modal.SetAlwaysOnTop(true)
	modal.Focus()
	return nil
}

func (s *WindowService) PanelState() string {
	s.panelMu.Lock()
	defer s.panelMu.Unlock()
	return s.panelState
}

func (s *WindowService) ClosePanel() {
	s.panelMu.Lock()
	modal := s.panel
	s.panelMu.Unlock()
	s.dismissPanel(modal)
}

func (s *WindowService) dismissPanel(modal *application.WebviewWindow) {
	s.panelMu.Lock()
	defer s.panelMu.Unlock()
	if modal == nil || s.panel != modal {
		return
	}
	s.panel = nil
	s.panelState = ""
	s.window.SetEnabled(true)
	passive := s.compact.Load() || s.overlay.capturing()
	if passive {
		// Restore the external target before hiding the foreground modal.
		s.restorePreviousForeground(uintptr(s.window.NativeWindow()), uintptr(modal.NativeWindow()))
	}
	modal.Hide()
	s.overlay.setPanelOpen(false)
	s.panelOpen.Store(false)
	if passive {
		s.restorePreviousForeground(uintptr(s.window.NativeWindow()), uintptr(modal.NativeWindow()))
	} else {
		s.window.Show()
		s.window.Focus()
	}
	s.app.Event.Emit("taf:panel-closed", modal.Name())
}

func (s *WindowService) PanelChange(change string) {
	s.app.Event.Emit("taf:panel-change", change)
}

func (s *WindowService) PanelHistory(history string) {
	s.app.Event.Emit("taf:panel-history", history)
}
