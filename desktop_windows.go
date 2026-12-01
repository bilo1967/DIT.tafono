//go:build !inputtest

package main

import (
	"embed"
	"fmt"
	"io/fs"
	"log"
	"path/filepath"
	"sync"
	"sync/atomic"
	"syscall"
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

const (
	compactWidth  = 428
	compactHeight = 66
	fullWidth     = 550
	fullHeight    = 600
)

//go:embed frontend/*
var frontend embed.FS

var (
	getWindowRect      = user32.NewProc("GetWindowRect")
	getDPIForWindow    = user32.NewProc("GetDpiForWindow")
	setWindowRgn       = user32.NewProc("SetWindowRgn")
	gdi32              = syscall.NewLazyDLL("gdi32.dll")
	createRoundRectRgn = gdi32.NewProc("CreateRoundRectRgn")
	deleteObject       = gdi32.NewProc("DeleteObject")
)

type WindowService struct {
	app        *application.App
	window     *application.WebviewWindow
	hotkeyOnce sync.Once
	lastShape  atomic.Uint64
	overlay overlayWindow
	panelMu    sync.Mutex
	panel      *application.WebviewWindow
	panelState string
	panelViews map[string]*application.WebviewWindow
	panelRevision uint64

	focusMu sync.Mutex
	previousWindow uintptr
	previousTarget focusTarget
	pushTarget focusTarget
	destination focusTarget
	restoreDestination bool
	destinationID uint64
}

func main() {
 if err := ensurePortableConfig(); err != nil {
  log.Fatal("Portable configuration: ", err)
 }

	assets, err := fs.Sub(frontend, "frontend")
	if err != nil {
		log.Fatal(err)
	}
	prefs, err := configPath("preferences.json")
	if err != nil {
		log.Fatal(err)
	}
	app := application.New(application.Options{
		Name: "DIT.tafono",
		Windows: application.WindowsOptions{
			WebviewUserDataPath: filepath.Join(filepath.Dir(prefs), "webview2"),
			AdditionalBrowserArgs: []string{"--autoplay-policy=no-user-gesture-required"},
		},
		Services: []application.Service{
			application.NewService(&ConfigService{}),
			application.NewService(&VoiceCommandsService{}),
		},
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(assets),
		},
	})
	models := newModelService(app, filepath.Dir(filepath.Dir(prefs)))
	app.RegisterService(application.NewService(models))
	app.HandleStream("kroko-audio", models.audio)
	app.OnShutdown(models.close)
	service := &WindowService{app: app, panelViews: make(map[string]*application.WebviewWindow)}
	app.RegisterService(application.NewService(service))
	app.OnShutdown(service.overlay.close)
	service.window = app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:             "dictation",
		Title:            "DIT.tafono",
		URL:              "http://wails.localhost/",
		Width:            compactWidth,
		Height:           compactHeight,
		Frameless:        true,
		DisableResize:    true,
		AlwaysOnTop:      true,
		BackgroundType:   application.BackgroundTypeTransparent,
		BackgroundColour: application.NewRGBA(0, 0, 0, 0),
		Windows: application.WindowsWindow{
			DisableFramelessWindowDecorations: true,
		},
	})
	service.window.OnWindowEvent(events.Common.WindowDidResize, func(_ *application.WindowEvent) {
		service.shapeWindow()
	})
	if err := app.Run(); err != nil {
		log.Fatal(err)
	}
}

// SetCompact preserves window position where possible and fits the new size on screen.
func (s *WindowService) SetCompact(compact bool) {
	width, height := fullWidth, fullHeight
	if compact {
		width, height = compactWidth, compactHeight
	}
	s.window.SetSize(width, height)
	s.window.SetAlwaysOnTop(compact)
	if screen, err := s.window.GetScreen(); err == nil && screen != nil {
		work := screen.WorkArea
		x, y := s.window.Position()
		nextX := max(work.X, min(x, work.X+work.Width-width))
		nextY := max(work.Y, min(y, work.Y+work.Height-height))
		if nextX != x || nextY != y {
			s.window.SetPosition(nextX, nextY)
		}
	}
	s.shapeWindow()
	s.hotkeyOnce.Do(s.startHotkey)
}

// shapeWindow clips the transparent corners so they pass mouse input through.
func (s *WindowService) shapeWindow() {
	handle := uintptr(s.window.NativeWindow())
	if handle == 0 {
		return
	}
	var bounds rect
	ok, _, _ := getWindowRect.Call(handle, uintptr(unsafe.Pointer(&bounds)))
	if ok == 0 {
		return
	}
	width, height := bounds.right-bounds.left, bounds.bottom-bounds.top
	size := uint64(uint32(width))<<32 | uint64(uint32(height))
	if s.lastShape.Swap(size) == size {
		return
	}
	diameter := uintptr(height)
	if height >= width {
		dpi, _, _ := getDPIForWindow.Call(handle)
		diameter = 30 * max(dpi, 96) / 96
	}
	region, _, _ := createRoundRectRgn.Call(0, 0, uintptr(width+1), uintptr(height+1), diameter, diameter)
	if region == 0 {
		return
	}
	// Once SetWindowRgn succeeds, Windows owns the region handle.
	if ok, _, _ := setWindowRgn.Call(handle, region, 1); ok == 0 {
		deleteObject.Call(region)
	}
}

func (s *WindowService) startHotkey() {
	changes := make(chan bool, 1)
	go func() {
		for pressed := range changes {
			s.app.Event.Emit("taf:hotkey", pressed)
		}
	}()
	go func() {
		defer close(changes)
		err := runHotkey(func(event hotkeyEvent) {
			if !event.started && !event.released {
				return
			}
			if event.started {
				target := currentFocus()
				s.focusMu.Lock()
				s.pushTarget = target
				s.focusMu.Unlock()
			}
			// Publish only the latest state if the frontend is slow.
			select {
			case <-changes:
			default:
			}
			changes <- event.started
		}, s.rememberForeground)
		if err != nil {
			s.app.Event.Emit("taf:hotkey-error")
		}
	}()
}

func (s *WindowService) Copy(text string) error {
	if !s.app.Clipboard.SetText(text) {
		return fmt.Errorf("clipboard unavailable")
	}
	return nil
}

func (s *WindowService) Quit() {
	s.app.Quit()
}
