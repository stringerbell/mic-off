//go:build windows

package flash

// The on-screen badge as a layered window with per-pixel alpha, built
// directly on user32/gdi32 so the Windows binaries stay cgo-free. It is
// topmost, click-through and never takes focus. Go draws the badge
// (compose.go); GDI only supplies the caption's glyph coverage.

import (
	"runtime"
	"sync"
	"syscall"
	"unsafe"

	"micoff/internal/icon"
)

var (
	user32   = syscall.NewLazyDLL("user32.dll")
	gdi32    = syscall.NewLazyDLL("gdi32.dll")
	kernel32 = syscall.NewLazyDLL("kernel32.dll")

	pRegisterClassExW    = user32.NewProc("RegisterClassExW")
	pCreateWindowExW     = user32.NewProc("CreateWindowExW")
	pDefWindowProcW      = user32.NewProc("DefWindowProcW")
	pGetMessageW         = user32.NewProc("GetMessageW")
	pDispatchMessageW    = user32.NewProc("DispatchMessageW")
	pPostMessageW        = user32.NewProc("PostMessageW")
	pShowWindow          = user32.NewProc("ShowWindow")
	pSetTimer            = user32.NewProc("SetTimer")
	pKillTimer           = user32.NewProc("KillTimer")
	pGetCursorPos        = user32.NewProc("GetCursorPos")
	pMonitorFromPoint    = user32.NewProc("MonitorFromPoint")
	pGetMonitorInfoW     = user32.NewProc("GetMonitorInfoW")
	pUpdateLayeredWindow = user32.NewProc("UpdateLayeredWindow")
	pDrawTextW           = user32.NewProc("DrawTextW")
	pCreateCompatibleDC  = gdi32.NewProc("CreateCompatibleDC")
	pCreateDIBSection    = gdi32.NewProc("CreateDIBSection")
	pSelectObject        = gdi32.NewProc("SelectObject")
	pCreateFontW         = gdi32.NewProc("CreateFontW")
	pSetTextColor        = gdi32.NewProc("SetTextColor")
	pSetBkMode           = gdi32.NewProc("SetBkMode")
	pGdiFlush            = gdi32.NewProc("GdiFlush")
	pGetModuleHandleW    = kernel32.NewProc("GetModuleHandleW")
)

const (
	side = 200 // badge width and height in pixels

	wsPopup         = 0x80000000
	wsExTopmost     = 0x00000008
	wsExTransparent = 0x00000020 // mouse clicks fall through
	wsExToolWindow  = 0x00000080 // no taskbar button
	wsExLayered     = 0x00080000
	wsExNoActivate  = 0x08000000

	wmTimer = 0x0113
	wmFlash = 0x8000 + 1 // WM_APP+1; wParam is 1 for muted

	swHide           = 0
	swShowNoActivate = 4

	timerHold = 1
	timerFade = 2
	fadeTick  = 16 // ms per fade step

	ulwAlpha             = 2
	monitorDefaultToNear = 2
	dtCenter             = 0x1
	dtVCenter            = 0x4
	dtSingleLine         = 0x20
	bkTransparent        = 1
	antialiasedQuality   = 4 // greyscale: ClearType would colour the coverage mask
)

type wndClassExW struct {
	Size       uint32
	Style      uint32
	WndProc    uintptr
	ClsExtra   int32
	WndExtra   int32
	Instance   uintptr
	Icon       uintptr
	Cursor     uintptr
	Background uintptr
	MenuName   *uint16
	ClassName  *uint16
	IconSm     uintptr
}

type msgW struct {
	Hwnd    uintptr
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      point
}

type point struct{ X, Y int32 }

type rect struct{ Left, Top, Right, Bottom int32 }

type monitorInfo struct {
	Size    uint32
	Monitor rect
	Work    rect
	Flags   uint32
}

type bitmapInfoHeader struct {
	Size          uint32
	Width, Height int32
	Planes        uint16
	BitCount      uint16
	Compression   uint32
	SizeImage     uint32
	XPelsPerMeter int32
	YPelsPerMeter int32
	ClrUsed       uint32
	ClrImportant  uint32
}

// window is the badge window and its backing bitmap. Everything here is
// touched only by the thread that owns the window.
type window struct {
	hwnd  uintptr
	dc    uintptr        // memory DC with the bitmap selected
	bits  unsafe.Pointer // the bitmap's pixels: side*side BGRA, top-down
	alpha int            // whole-window opacity, 0-255
}

var (
	startOnce sync.Once
	win       window
	ready     = make(chan struct{})
)

// Show flashes the badge on the monitor the pointer is on. It returns at
// once; the window lives on its own thread.
func Show(muted bool) {
	startOnce.Do(func() { go run() })
	<-ready
	if win.hwnd == 0 {
		return // the window could not be created; the tray icon still tells
	}
	var m uintptr
	if muted {
		m = 1
	}
	pPostMessageW.Call(win.hwnd, wmFlash, m, 0)
}

func utf16(s string) *uint16 {
	p, _ := syscall.UTF16PtrFromString(s)
	return p
}

// run creates the window and pumps its messages for the life of the process.
func run() {
	// Win32 windows belong to the thread that creates them.
	runtime.LockOSThread()
	created := create()
	close(ready)
	if !created {
		return
	}
	var m msgW
	for {
		r, _, _ := pGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(r) <= 0 {
			return
		}
		pDispatchMessageW.Call(uintptr(unsafe.Pointer(&m)))
	}
}

func create() bool {
	hInst, _, _ := pGetModuleHandleW.Call(0)
	class := utf16("MicoffFlash")
	wc := wndClassExW{
		Size:      uint32(unsafe.Sizeof(wndClassExW{})),
		WndProc:   syscall.NewCallback(wndProc),
		Instance:  hInst,
		ClassName: class,
	}
	if r, _, _ := pRegisterClassExW.Call(uintptr(unsafe.Pointer(&wc))); r == 0 {
		return false
	}
	dc, _, _ := pCreateCompatibleDC.Call(0)
	if dc == 0 {
		return false
	}
	bi := bitmapInfoHeader{
		Size:     uint32(unsafe.Sizeof(bitmapInfoHeader{})),
		Width:    side,
		Height:   -side, // negative: rows run top-down
		Planes:   1,
		BitCount: 32,
	}
	fontHeight := int32(-26) // negative: character height in pixels
	var bits unsafe.Pointer
	bmp, _, _ := pCreateDIBSection.Call(dc, uintptr(unsafe.Pointer(&bi)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if bmp == 0 || bits == nil {
		return false
	}
	pSelectObject.Call(dc, bmp)
	font, _, _ := pCreateFontW.Call(uintptr(fontHeight), 0, 0, 0, 600,
		0, 0, 0, 1 /*DEFAULT_CHARSET*/, 0, 0, antialiasedQuality, 0,
		uintptr(unsafe.Pointer(utf16("Segoe UI"))))
	pSelectObject.Call(dc, font)
	pSetTextColor.Call(dc, 0x00FFFFFF)
	pSetBkMode.Call(dc, bkTransparent)

	hwnd, _, _ := pCreateWindowExW.Call(
		wsExLayered|wsExTopmost|wsExToolWindow|wsExNoActivate|wsExTransparent,
		uintptr(unsafe.Pointer(class)), uintptr(unsafe.Pointer(utf16("mic-off"))), wsPopup,
		0, 0, side, side, 0, 0, hInst, 0)
	if hwnd == 0 {
		return false
	}
	win = window{hwnd: hwnd, dc: dc, bits: bits}
	return true
}

func wndProc(hwnd, msg, wParam, lParam uintptr) uintptr {
	switch msg {
	case wmFlash:
		pKillTimer.Call(hwnd, timerHold)
		pKillTimer.Call(hwnd, timerFade)
		win.draw(wParam != 0)
		win.alpha = 255
		win.present(true)
		pShowWindow.Call(hwnd, swShowNoActivate)
		pSetTimer.Call(hwnd, timerHold, uintptr(Hold.Milliseconds()), 0)
		return 0
	case wmTimer:
		switch wParam {
		case timerHold:
			pKillTimer.Call(hwnd, timerHold)
			pSetTimer.Call(hwnd, timerFade, fadeTick, 0)
		case timerFade:
			win.alpha -= 255 * fadeTick / int(Fade.Milliseconds())
			if win.alpha <= 0 {
				pKillTimer.Call(hwnd, timerFade)
				pShowWindow.Call(hwnd, swHide)
			} else {
				win.present(false)
			}
		}
		return 0
	}
	r, _, _ := pDefWindowProcW.Call(hwnd, msg, wParam, lParam)
	return r
}

// draw renders the badge for the given state into the bitmap.
func (w *window) draw(muted bool) {
	pix := unsafe.Slice((*byte)(w.bits), 4*side*side)
	// Have GDI draw the caption in white on black, and read how much of
	// each pixel it covered. (GDI text cannot be drawn straight onto the
	// badge: it leaves the alpha channel wrong.)
	clear(pix)
	band := rect{0, int32(side * icon.BadgeLabelTop), side, side - side/12}
	pDrawTextW.Call(w.dc, uintptr(unsafe.Pointer(utf16(Label(muted)))), ^uintptr(0),
		uintptr(unsafe.Pointer(&band)), dtCenter|dtVCenter|dtSingleLine)
	pGdiFlush.Call()
	mask := make([]byte, side*side)
	for i := range mask {
		mask[i] = pix[4*i+1]
	}
	Compose(pix, side, muted, mask)
}

// present pushes the bitmap to the screen at the current opacity, and when
// move is true also centres the window on the monitor the pointer is on.
func (w *window) present(move bool) {
	var pos *point
	if move {
		var cursor point
		pGetCursorPos.Call(uintptr(unsafe.Pointer(&cursor)))
		// POINT is passed by value: both coordinates packed into one word.
		mon, _, _ := pMonitorFromPoint.Call(packPoint(cursor), monitorDefaultToNear)
		mi := monitorInfo{Size: uint32(unsafe.Sizeof(monitorInfo{}))}
		if r, _, _ := pGetMonitorInfoW.Call(mon, uintptr(unsafe.Pointer(&mi))); r != 0 {
			pos = &point{
				X: (mi.Work.Left + mi.Work.Right - side) / 2,
				Y: (mi.Work.Top + mi.Work.Bottom - side) / 2,
			}
		}
	}
	size := point{side, side}
	var src point
	// BLENDFUNCTION{AC_SRC_OVER, 0, SourceConstantAlpha, AC_SRC_ALPHA}
	blend := [4]byte{0, 0, byte(w.alpha), 1}
	pUpdateLayeredWindow.Call(w.hwnd, 0, uintptr(unsafe.Pointer(pos)),
		uintptr(unsafe.Pointer(&size)), w.dc, uintptr(unsafe.Pointer(&src)), 0,
		uintptr(unsafe.Pointer(&blend)), ulwAlpha)
}

// packPoint lays a POINT out the way the 64-bit Windows calling convention
// passes it by value: x in the low half, y in the high half.
func packPoint(p point) uintptr {
	return uintptr(uint32(p.X)) | uintptr(uint32(p.Y))<<32
}
