package main

import (
	"math"
	"syscall"
	"unsafe"

	"github.com/lxn/walk"
	"github.com/lxn/win"
)

// GDI+ даёт сглаживание (AntiAlias), которого нет у обычного GDI-пера walk.
var (
	gdiplusDLL   = syscall.NewLazyDLL("gdiplus.dll")
	pStartup     = gdiplusDLL.NewProc("GdiplusStartup")
	pShutdown    = gdiplusDLL.NewProc("GdiplusShutdown")
	pFromHDC     = gdiplusDLL.NewProc("GdipCreateFromHDC")
	pDelGraphics = gdiplusDLL.NewProc("GdipDeleteGraphics")
	pSmoothing   = gdiplusDLL.NewProc("GdipSetSmoothingMode")
	pCreatePen   = gdiplusDLL.NewProc("GdipCreatePen1")
	pDelPen      = gdiplusDLL.NewProc("GdipDeletePen")
	pDrawArc     = gdiplusDLL.NewProc("GdipDrawArc")
	pPenStartCap = gdiplusDLL.NewProc("GdipSetPenStartCap")
	pPenEndCap   = gdiplusDLL.NewProc("GdipSetPenEndCap")

	gdiToken uintptr
)

type gdiplusStartupInput struct {
	Version        uint32
	Callback       uintptr
	SuppressBG     int32
	SuppressCodecs int32
}

func gdiplusInit() {
	var in gdiplusStartupInput
	in.Version = 1
	pStartup.Call(uintptr(unsafe.Pointer(&gdiToken)), uintptr(unsafe.Pointer(&in)), 0)
}

func gdiplusShutdown() {
	if gdiToken != 0 {
		pShutdown.Call(gdiToken)
		gdiToken = 0
	}
}

func argb(r, g, b byte) uint32 {
	return 0xFF000000 | uint32(r)<<16 | uint32(g)<<8 | uint32(b)
}

func f32(v float64) uintptr {
	return uintptr(math.Float32bits(float32(v)))
}

// drawRing рисует сглаженное кольцо: серый трек + синюю дугу оставшегося времени.
func drawRing(hdc win.HDC, rect walk.Rectangle, frac float64, penWidth float64) {
	win.GdiFlush()
	var g uintptr
	if r, _, _ := pFromHDC.Call(uintptr(hdc), uintptr(unsafe.Pointer(&g))); r != 0 || g == 0 {
		return
	}
	defer pDelGraphics.Call(g)
	pSmoothing.Call(g, 4) // SmoothingModeAntiAlias

	x, y := f32(float64(rect.X)), f32(float64(rect.Y))
	w, h := f32(float64(rect.Width)), f32(float64(rect.Height))
	pw := f32(penWidth)

	var track uintptr
	pCreatePen.Call(uintptr(argb(228, 228, 228)), pw, 2, uintptr(unsafe.Pointer(&track)))
	pDrawArc.Call(g, track, x, y, w, h, f32(0), f32(360))
	pDelPen.Call(track)

	if frac > 0 {
		var fg uintptr
		pCreatePen.Call(uintptr(argb(0, 120, 215)), pw, 2, uintptr(unsafe.Pointer(&fg)))
		pPenStartCap.Call(fg, 2) // LineCapRound
		pPenEndCap.Call(fg, 2)
		pDrawArc.Call(g, fg, x, y, w, h, f32(-90), f32(360*frac))
		pDelPen.Call(fg)
	}
}
