//go:build !inputtest

package desktop

import (
	"math"
	"runtime"
	"syscall"
	"unsafe"
)

var (
	beginPaint    = user32.NewProc("BeginPaint")
	endPaint      = user32.NewProc("EndPaint")
	fillRect      = user32.NewProc("FillRect")
	drawTextW     = user32.NewProc("DrawTextW")
	createBrush   = gdi32.NewProc("CreateSolidBrush")
	createFont    = gdi32.NewProc("CreateFontW")
	setBkMode     = gdi32.NewProc("SetBkMode")
	setTextColor  = gdi32.NewProc("SetTextColor")
	selectObject  = gdi32.NewProc("SelectObject")
	createPaintDC = gdi32.NewProc("CreateCompatibleDC")
	createBitmap  = gdi32.NewProc("CreateCompatibleBitmap")
	deleteDC      = gdi32.NewProc("DeleteDC")
	bitBlt        = gdi32.NewProc("BitBlt")
	saveDC        = gdi32.NewProc("SaveDC")
	restoreDC     = gdi32.NewProc("RestoreDC")
	clipPaint     = gdi32.NewProc("IntersectClipRect")
)

type paintState struct {
	dc                  uintptr
	erase               int32
	area                rect
	restore, update     int32
	reserved            [32]byte
}

type overlayColors struct {
	paper, band, ink, muted, meterBase uint32
}

func captureColors(palette string) overlayColors {
	switch palette {
	case "verde":
		return overlayColors{0xF5FAF4, 0x34604E, 0x182F25, 0xD5EAE1, 0x729789}
	case "blu":
		return overlayColors{0xF4F8FF, 0x345D81, 0x19314A, 0xD7E8FC, 0x7394B0}
	default:
		return overlayColors{0xFFF9EE, 0x6E4C24, 0x352819, 0xF7E5CB, 0xB99A79}
	}
}

// COLORREF stores red in its lowest byte.
func windowsColor(rgb uint32) uintptr {
	return uintptr((rgb&0xff)<<16 | rgb&0xff00 | rgb>>16)
}

func fillOverlay(dc uintptr, area rect, color uint32) {
	brush, _, _ := createBrush.Call(windowsColor(color))
	if brush == 0 {
		return
	}
	fillRect.Call(dc, uintptr(unsafe.Pointer(&area)), brush)
	deleteObject.Call(brush)
}

func useOverlayFont(dc uintptr, size int32, weight uintptr, dpi uint32) func() {
	name, _ := syscall.UTF16PtrFromString("Segoe UI")
	font, _, _ := createFont.Call(uintptr(-scaleOverlay(size, dpi)), 0, 0, 0, weight,
		0, 0, 0, 1, 0, 0, 5, 0, uintptr(unsafe.Pointer(name)))
	runtime.KeepAlive(name)
	if font == 0 {
		return func() {}
	}
	previous, _, _ := selectObject.Call(dc, font)
	return func() {
		selectObject.Call(dc, previous)
		deleteObject.Call(font)
	}
}

func drawOverlayText(dc uintptr, text string, area *rect, flags uintptr) int32 {
	units, err := syscall.UTF16FromString(text)
	if err != nil {
		return 0
	}
	height, _, _ := drawTextW.Call(dc, uintptr(unsafe.Pointer(&units[0])), uintptr(len(units)-1),
		uintptr(unsafe.Pointer(area)), flags)
	runtime.KeepAlive(units)
	return int32(height)
}

func (o *overlayWindow) paint(hwnd uintptr) {
	var paint paintState
	screen, _, _ := beginPaint.Call(hwnd, uintptr(unsafe.Pointer(&paint)))
	defer func() { endPaint.Call(hwnd, uintptr(unsafe.Pointer(&paint))) }()
	width, height := o.bounds.right-o.bounds.left, o.bounds.bottom-o.bounds.top
	if screen == 0 || width <= 0 || height <= 0 {
		return
	}

	dc, _, _ := createPaintDC.Call(screen)
	bitmap, _, _ := createBitmap.Call(screen, uintptr(width), uintptr(height))
	if dc == 0 || bitmap == 0 {
		if dc != 0 { deleteDC.Call(dc) }
		if bitmap != 0 { deleteObject.Call(bitmap) }
		o.draw(screen, width, height)
		return
	}
	previous, _, _ := selectObject.Call(dc, bitmap)
	o.draw(dc, width, height)
	bitBlt.Call(screen, 0, 0, uintptr(width), uintptr(height), dc, 0, 0, 0x00CC0020) // SRCCOPY
	selectObject.Call(dc, previous)
	deleteObject.Call(bitmap)
	deleteDC.Call(dc)
}

func (o *overlayWindow) draw(dc uintptr, width, height int32) {
	o.mu.Lock()
	state := o.state
	o.mu.Unlock()
	colors := captureColors(state.Palette)
	scale := func(px int32) int32 { return scaleOverlay(px, o.dpi) }
	// A history-only notification is a dark pill, not a transcription panel.
	if state.Phase == "history" {
		fillOverlay(dc, rect{0, 0, width, height}, colors.band)
		setBkMode.Call(dc, 1)
		setTextColor.Call(dc, windowsColor(colors.paper))
		reset := useOverlayFont(dc, 15, 400, o.dpi)
		defer reset()
		const centerWrap = 0x0001 | 0x0010 | 0x0800 // CENTER | WORDBREAK | NOPREFIX
		const calculate = 0x0400
		pad := scale(30)
		area := rect{pad, 0, width-pad, height}
		measured := area
		text := overlayBody(state)
		textHeight := drawOverlayText(dc, text, &measured, centerWrap|calculate)
		area.top = max(0, (height-textHeight)/2)
		drawOverlayText(dc, text, &area, centerWrap)
		return
	}
	pad, header, footer := scale(12), scale(24), scale(23)
	body := rect{pad, header, width-pad, height-footer}
	fillOverlay(dc, rect{0, 0, width, height}, colors.band)
	fillOverlay(dc, rect{0, body.top, width, body.bottom}, colors.paper)
	setBkMode.Call(dc, 1) // TRANSPARENT

	const singleLine = 0x0004 | 0x0020 | 0x0800 | 0x8000 // VCENTER | SINGLELINE | NOPREFIX | END_ELLIPSIS
	setTextColor.Call(dc, windowsColor(colors.muted))
	reset := useOverlayFont(dc, 12, 600, o.dpi)
	drawOverlayText(dc, state.Language, &rect{pad, 0, width-scale(46), header}, singleLine)
	reset()

	for i, value := range state.Levels {
		height := int32(3)
		color := colors.meterBase
		if value > .03 {
			height = 7 + int32(math.Round(12*min(1.0, value)))
			color = 0xFFFFFF
		}
		barHeight := scale(height)
		x := width - pad - scale(int32(5-i)*6)
		y := (header - barHeight) / 2
		fillOverlay(dc, rect{x, y, x + scale(3), y + barHeight}, color)
	}

	setTextColor.Call(dc, windowsColor(colors.ink))
	reset = useOverlayFont(dc, 15, 400, o.dpi)
	const wrap = 0x0010 | 0x0800 | 0x2000 // WORDBREAK | NOPREFIX | EDITCONTROL
	const calculate = 0x0400
	text := overlayBody(state)
	lines, measured := body, body
	twoLines := drawOverlayText(dc, "M\nM", &lines, wrap|calculate)
	textHeight := drawOverlayText(dc, text, &measured, wrap|calculate)
	content := body
	content.top += max(0, (body.bottom-body.top-twoLines)/2)
	clip := content
	clip.bottom = min(body.bottom, content.top+twoLines)
	content.top -= max(0, textHeight-twoLines)
	saved, _, _ := saveDC.Call(dc)
	if saved != 0 {
		clipPaint.Call(dc, uintptr(clip.left), uintptr(clip.top), uintptr(clip.right), uintptr(clip.bottom))
		drawOverlayText(dc, text, &content, wrap)
		restoreDC.Call(dc, saved)
	}
	reset()

	setTextColor.Call(dc, windowsColor(colors.muted))
	reset = useOverlayFont(dc, 11, 400, o.dpi)
	drawOverlayText(dc, state.Footer, &rect{pad, body.bottom, width-pad, height}, singleLine)
	reset()
}
