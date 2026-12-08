//go:build !inputtest

package desktop

import (
	"fmt"
	"path/filepath"
	"sync"
	"sync/atomic"
	"syscall"
	"unsafe"

	"github.com/bilo1967/DIT.tafono/frontend"
	"github.com/bilo1967/DIT.tafono/internal/config"
	"github.com/bilo1967/DIT.tafono/internal/kroko"
	"github.com/wailsapp/wails/v3/pkg/application"
	"github.com/wailsapp/wails/v3/pkg/events"
)

const (
	productName = "DIT.tafono Portable"
	compactWidth  = 448
	compactHeight = 66
	fullWidth     = 550
	fullHeight    = 600
)

// buildNumber is stamped by the release build.
var buildNumber = "0"

var (
	getWindowLongPtrCompact = user32.NewProc("GetWindowLongPtrW")
	setWindowLongPtrCompact = user32.NewProc("SetWindowLongPtrW")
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
	compact    atomic.Bool
	overlay overlayWindow
	panelOpen atomic.Bool
	panelMu    sync.Mutex
	panel      *application.WebviewWindow
	panelState string
	panelViews map[string]*application.WebviewWindow
	panelRevision uint64

	insertionMu sync.Mutex
	focusMu sync.Mutex
	previousWindow atomic.Uintptr
	destination focusTarget
	destinationID uint64
	loggedRevisionID uint64 // protected by insertionMu
	insertion revisionWriter // protected by insertionMu
}

func Run() error {
	if err := config.Ensure(); err != nil {
		return fmt.Errorf("portable configuration: %w", err)
	}
	if err := kroko.EnsureConfig(); err != nil {
		return fmt.Errorf("Kroko configuration: %w", err)
	}
	prefs, err := config.Path("preferences.json")
	if err != nil {
		return err
	}
	app := application.New(application.Options{
		Name: productName,
		Windows: application.WindowsOptions{
			WebviewUserDataPath: filepath.Join(filepath.Dir(prefs), "webview2"),
			AdditionalBrowserArgs: []string{"--autoplay-policy=no-user-gesture-required"},
		},
		Services: []application.Service{
			application.NewService(&config.ConfigService{}),
			application.NewService(&config.VoiceCommandsService{}),
		},
		Assets: application.AssetOptions{
			Handler: application.AssetFileServerFS(frontend.Assets),
		},
	})
	kroko.Register(app, filepath.Dir(filepath.Dir(prefs)))
	service := &WindowService{app: app, panelViews: make(map[string]*application.WebviewWindow)}
	service.compact.Store(true)
	app.RegisterService(application.NewService(service))
	app.OnShutdown(service.overlay.close)
	service.window = app.Window.NewWithOptions(application.WebviewWindowOptions{
		Name:             "dictation",
		Title:            productName,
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
	return app.Run()
}

func (s *WindowService) BuildNumber() string { return buildNumber }

// SetCompact preserves window position where possible and fits the new size on screen.
func (s *WindowService) SetCompact(compact bool) {
	s.compact.Store(compact)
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
	s.setCompactActivation(compact)
	s.hotkeyOnce.Do(s.startHotkey)
}

// setCompactActivation changes only the native extended style.
// No subclass or mouse hook is installed.
func (s *WindowService) setCompactActivation(compact bool) {
	handle := uintptr(s.window.NativeWindow())
	if handle == 0 { return }
	index := ^uintptr(19) // GWL_EXSTYLE (-20)
	const noActivate = 0x08000000
	style, _, _ := getWindowLongPtrCompact.Call(handle, index)
	next := style &^ noActivate
	if compact { next |= noActivate }
	if style != next {
		setWindowLongPtrCompact.Call(handle, index, next)
		// SWP_NOSIZE | SWP_NOMOVE | SWP_NOZORDER | SWP_NOACTIVATE | SWP_FRAMECHANGED
		setWindowPos.Call(handle, 0, 0, 0, 0, 0, 0x37)
	}
	actual, _, _ := getWindowLongPtrCompact.Call(handle, index)
	focusLog("compact=%t hwnd=%#x style=%#x", compact, handle, actual)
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

// shortcutSignal records the foreground window at key release, before the
// ASR stream finishes. The low-level hook never waits for a Wails event.
type shortcutSignal struct {
	Pressed bool `json:"pressed"`
	Window uint64 `json:"window"`
}

func (s *WindowService) startHotkey() {
	changes := make(chan shortcutSignal, 32)
	go func() {
		for signal := range changes {
			s.app.Event.Emit("taf:hotkey", signal)
		}
	}()
	go func() {
		defer close(changes)
		err := runHotkey(func(event hotkeyEvent) {
			if !event.started && !event.released {return}
			if event.started && s.panelOpen.Load() {return}
			signal := shortcutSignal{Pressed:event.started}
			if event.released {
				window,_,_ := getForegroundWindow.Call()
				signal.Window=uint64(window)
			}
			select {
			case changes <- signal:
			default: // Never block the Windows keyboard hook.
			}
		},s.rememberForeground)
		if err!=nil {s.app.Event.Emit("taf:hotkey-error")}
	}()
}

func (s *WindowService) Copy(text string) error {
	if !s.app.Clipboard.SetText(text) {
		return fmt.Errorf("clipboard unavailable")
	}
	return nil
}

func (s *WindowService) Quit() {
	s.overlay.close()
	s.app.Quit()
}
