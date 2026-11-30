//go:build !inputtest

package main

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
		title, height = "Impostazioni", 390
	case "commands":
		title, height = "Comandi vocali", 460
	case "history":
		title, height = "Appunti", 480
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
	x += (ownerWidth - width) / 2
	y += (ownerHeight - height) / 2
	if screen, err := s.window.GetScreen(); err == nil && screen != nil {
		work := screen.WorkArea
		x = max(work.X, min(x, work.X+work.Width-width))
		y = max(work.Y, min(y, work.Y+work.Height-height))
	}
	s.panelState = state
	modal := s.app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name: name,
		Title: title + " – DIT.tafono",
		URL: "http://wails.localhost/?panel=" + name,
		Width: width,
		Height: height,
		X: x,
		Y: y,
		InitialPosition: application.WindowXY,
		Frameless:       true,
		Hidden: true,
		DisableResize: true,
	})
	s.panel = modal
	modal.OnWindowEvent(events.Common.WindowClosing, func(_ *application.WindowEvent) {
		s.panelMu.Lock()
		if s.panel == modal {
			s.panel = nil
			s.panelState = ""
		}
		s.panelMu.Unlock()
		s.app.Event.Emit("taf:panel-closed", name)
	})
	s.window.AttachModal(modal)
	modal.Show()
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
	if modal != nil {
		modal.Close()
	}
}

func (s *WindowService) PanelChange(change string) {
	s.app.Event.Emit("taf:panel-change", change)
}

func (s *WindowService) PanelHistory(history string) {
	s.app.Event.Emit("taf:panel-history", history)
}
