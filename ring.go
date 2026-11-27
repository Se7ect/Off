package main

import (
	"github.com/lxn/walk"
)

// ringView рисует убывающее кольцо прогресса и время внутри него.
type ringView struct {
	fraction float64 // оставшаяся доля времени, 0..1
	label    string

	bgBrush *walk.SolidColorBrush
	font    *walk.Font
	inited  bool
}

func (r *ringView) init() {
	if r.inited {
		return
	}
	r.bgBrush, _ = walk.NewSolidColorBrush(walk.RGB(255, 255, 255))
	r.font, _ = walk.NewFont("Segoe UI", 34, walk.FontBold)
	r.inited = true
}

func (r *ringView) dispose() {
	if r.bgBrush != nil {
		r.bgBrush.Dispose()
	}
	if r.font != nil {
		r.font.Dispose()
	}
}

func (r *ringView) paint(c *walk.Canvas, b walk.Rectangle) error {
	r.init()
	c.FillRectanglePixels(r.bgBrush, b)

	side := b.Width
	if b.Height < side {
		side = b.Height
	}
	cx, cy := b.Width/2, b.Height/2
	penWidth := float64(side) / 26
	if penWidth < 4 {
		penWidth = 4
	}
	radius := side/2 - int(penWidth) - 4
	if radius < 10 {
		radius = 10
	}
	rect := walk.Rectangle{X: cx - radius, Y: cy - radius, Width: 2 * radius, Height: 2 * radius}

	frac := r.fraction
	if frac < 0 {
		frac = 0
	}
	if frac > 1 {
		frac = 1
	}
	drawRing(c.HDC(), rect, frac, penWidth)

	c.DrawTextPixels(r.label, r.font, walk.RGB(32, 32, 32), rect,
		walk.TextSingleLine|walk.TextCenter|walk.TextVCenter)
	return nil
}
