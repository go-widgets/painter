// Copyright (c) 2026 the go-widgets/painter authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package painter

import (
	"bytes"
	"math"
	"testing"
)

// wrongSizes are sizes no 64-byte buffer holds: products that wrap a 32-bit
// int, negative sizes, and sizes at the top of the int range.
var wrongSizes = [][2]int{
	{32768, 32768}, {-8, -4}, {-8, 4}, {8, -4},
	{math.MaxInt, math.MaxInt}, {math.MaxInt / 2, 3}, {math.MaxInt, 1},
}

// pixelPrimitives is every way into a PixelPainter's buffer.
var pixelPrimitives = []struct {
	name string
	draw func(p *PixelPainter)
}{
	{"FillRect", func(p *PixelPainter) { p.FillRect(Rect{W: 8, H: 4}, RGBA{R: 1, A: 255}) }},
	{"FillRectTranslucent", func(p *PixelPainter) { p.FillRect(Rect{W: 8, H: 4}, RGBA{R: 1, A: 90}) }},
	{"StrokeRect", func(p *PixelPainter) { p.StrokeRect(Rect{W: 8, H: 4}, RGBA{R: 1, A: 255}, 1) }},
	{"FillRoundRect", func(p *PixelPainter) { p.FillRoundRect(Rect{W: 8, H: 4}, 2, RGBA{R: 1, A: 255}) }},
	{"StrokeRoundRect", func(p *PixelPainter) { p.StrokeRoundRect(Rect{W: 8, H: 4}, 2, RGBA{R: 1, A: 200}, 1) }},
	{"StrokeRoundRectSquare", func(p *PixelPainter) { p.StrokeRoundRect(Rect{W: 8, H: 4}, 0, RGBA{R: 1, A: 255}, 1) }},
	{"PutPixel", func(p *PixelPainter) { p.PutPixel(1, 1, RGBA{R: 1, A: 255}) }},
	{"DrawImage", func(p *PixelPainter) {
		p.DrawImage(Rect{W: 8, H: 4}, bytes.Repeat([]byte{1, 2, 3, 255}, 4), 2, 2)
	}},
	{"DrawImageScaledDown", func(p *PixelPainter) {
		p.DrawImage(Rect{W: 2, H: 2}, bytes.Repeat([]byte{1, 2, 3, 255}, 64), 8, 8)
	}},
	{"DrawMask", func(p *PixelPainter) {
		p.DrawMask(Rect{W: 8, H: 4}, bytes.Repeat([]byte{255}, 32), 8, RGBA{R: 1, A: 255})
	}},
	{"FillPath", func(p *PixelPainter) {
		p.FillPath(NewPath().MoveTo(0, 0).LineTo(8, 0).LineTo(8, 4).LineTo(0, 4).Close(), RGBA{R: 1, A: 255}, NonZero)
	}},
	{"StrokePath", func(p *PixelPainter) {
		p.StrokePath(NewPath().MoveTo(0, 2).LineTo(8, 2), RGBA{R: 1, A: 255}, 2)
	}},
	{"Text", func(p *PixelPainter) { p.Text(0, 0, "I", RGBA{R: 1, A: 255}) }},
}

// calm runs f and reports a crash as a failed assertion (not a crashed suite),
// so a guard that is missing fails by name: an inconsistent painter must be
// refused, not indexed.
func calm(t *testing.T, what string, f func()) {
	t.Helper()
	crashed := true
	defer func() {
		if r := recover(); crashed {
			t.Errorf("FAIL %s: the call was not refused and indexed out of bounds: %v", what, r)
		}
	}()
	f()
	crashed = false
}

// areaFits holds exactly when 0 <= w, 0 <= h and w*h <= n, however large the
// operands (the product is never formed in an int).
func TestAreaFits(t *testing.T) {
	for _, tc := range []struct {
		n, w, h int
		want    bool
	}{
		{0, 0, 0, true}, {0, 0, 5, true}, {0, 5, 0, true},
		{6, 2, 3, true}, {5, 2, 3, false}, {7, 2, 3, true},
		{100, -1, 0, false}, {100, 0, -1, false}, {100, -1, -1, false},
		{100, -2, -3, false}, {math.MaxInt, math.MaxInt, 1, true},
		{math.MaxInt - 1, math.MaxInt, 1, false},
		{math.MaxInt, math.MaxInt, 2, false}, {math.MaxInt, math.MaxInt, math.MaxInt, false},
		{4, 1 << 16, 1 << 16, false}, {4, 65536 * 2, 65536 * 2, false},
	} {
		if got := areaFits(tc.n, tc.w, tc.h); got != tc.want {
			t.Errorf("areaFits(%d, %d, %d) = %v, want %v", tc.n, tc.w, tc.h, got, tc.want)
		}
	}
}

// visible is empty for an inconsistent painter and not for a consistent one.
func TestVisibleOfAnInconsistentPainterIsEmpty(t *testing.T) {
	r := Rect{W: 8, H: 4}
	if v := NewPixelPainter(make([]byte, 8*4*4), 8, 4).visible(r); v != r {
		t.Errorf("pixel visible = %v, want %v", v, r)
	}
	if v := (&PixelPainter{Buf: make([]byte, 4), Width: 8, Height: 4}).visible(r); v != (Rect{}) {
		t.Errorf("pixel visible on a short buffer = %v, want empty", v)
	}
	if v := NewCellPainter(8, 4).visible(r); v != r {
		t.Errorf("cell visible = %v, want %v", v, r)
	}
	if v := (&CellPainter{W: 8, H: 4, Cells: make([]Cell, 3)}).visible(r); v != (Rect{}) {
		t.Errorf("cell visible on a short grid = %v, want empty", v)
	}
}

// A painter whose Width, Height and Buf disagree draws nothing and does not
// panic, whatever the primitive: the check is made once per call, before any
// product of the two sizes is formed.
func TestInconsistentPixelPainterDrawsNothing(t *testing.T) {
	for _, pr := range pixelPrimitives {
		t.Run(pr.name, func(t *testing.T) {
			// Control: the same call on a consistent painter paints.
			ok := make([]byte, 8*4*4)
			calm(t, "consistent control", func() { pr.draw(NewPixelPainter(ok, 8, 4)) })
			if painted(ok) == 0 {
				t.Fatalf("a consistent painter painted nothing: the test cannot tell")
			}
			// One pixel short: not even the rows that would fit are written.
			short := make([]byte, 8*4*4-4)
			calm(t, "one pixel short", func() { pr.draw(NewPixelPainter(short, 8, 4)) })
			if n := painted(short); n != 0 {
				t.Errorf("buffer one pixel short: painted %d pixels, want 0", n)
			}
			// Sizes whose product wraps a 32-bit int, and negative ones.
			for _, sz := range wrongSizes {
				buf := make([]byte, 64)
				calm(t, "wrong size", func() { pr.draw(&PixelPainter{Buf: buf, Width: sz[0], Height: sz[1]}) })
				if n := painted(buf); n != 0 {
					t.Errorf("%v: painted %d pixels, want 0", sz, n)
				}
			}
			// A larger buffer than the sizes need is fine.
			big := make([]byte, 8*4*4+40)
			calm(t, "oversized buffer", func() { pr.draw(NewPixelPainter(big, 8, 4)) })
			if painted(big) == 0 {
				t.Errorf("an oversized buffer painted nothing")
			}
		})
	}
	// An empty surface is consistent and draws nothing.
	for _, sz := range [][2]int{{0, 0}, {0, 5}, {5, 0}} {
		pixelPrimitives[0].draw(&PixelPainter{Width: sz[0], Height: sz[1]})
	}
}

func TestInconsistentCellPainterDrawsNothing(t *testing.T) {
	ink := RGBA{R: 1, A: 255}
	draws := []struct {
		name string
		draw func(p *CellPainter)
	}{
		{"FillRect", func(p *CellPainter) { p.FillRect(Rect{W: 8, H: 4}, ink) }},
		{"StrokeRect", func(p *CellPainter) { p.StrokeRect(Rect{W: 8, H: 4}, ink, 1) }},
		{"PutPixel", func(p *CellPainter) { p.PutPixel(1, 1, ink) }},
		{"Text", func(p *CellPainter) { p.Text(0, 0, "ab", ink) }},
		{"DrawImage", func(p *CellPainter) { p.DrawImage(Rect{W: 8, H: 4}, bytes.Repeat([]byte{1, 2, 3, 255}, 4), 2, 2) }},
		{"DrawMask", func(p *CellPainter) { p.DrawMask(Rect{W: 8, H: 4}, bytes.Repeat([]byte{255}, 32), 8, ink) }},
	}
	touched := func(cells []Cell) int {
		n := 0
		for _, c := range cells {
			if c != (Cell{}) && c != (Cell{Rune: ' '}) {
				n++
			}
		}
		return n
	}
	for _, d := range draws {
		t.Run(d.name, func(t *testing.T) {
			good := NewCellPainter(8, 4)
			d.draw(good)
			if touched(good.Cells) == 0 {
				t.Fatalf("a consistent grid was not written: the test cannot tell")
			}
			short := NewCellPainter(8, 4)
			short.Cells = short.Cells[:8*4-1]
			calm(t, "one cell short", func() { d.draw(short) })
			if n := touched(short.Cells); n != 0 {
				t.Errorf("grid one cell short: wrote %d cells, want 0", n)
			}
			for _, sz := range wrongSizes {
				cells := make([]Cell, 4)
				calm(t, "wrong size", func() { d.draw(&CellPainter{W: sz[0], H: sz[1], Cells: cells}) })
				if n := touched(cells); n != 0 {
					t.Errorf("%v: wrote %d cells, want 0", sz, n)
				}
			}
		})
	}
	// WriteANSI reports the inconsistency instead of indexing past the cells.
	var out bytes.Buffer
	bad := &CellPainter{W: 32768, H: 32768, Cells: make([]Cell, 4)}
	var n int
	var err error
	calm(t, "WriteANSI", func() { n, err = bad.WriteANSI(&out) })
	if err == nil || n != 0 || out.Len() != 0 {
		t.Errorf("WriteANSI on an inconsistent grid = (%d, %v), %d bytes; want an error and no output", n, err, out.Len())
	}
	good := NewCellPainter(2, 1)
	if _, err := good.WriteANSI(&out); err != nil || out.Len() == 0 {
		t.Errorf("WriteANSI on a consistent grid = %v, %d bytes", err, out.Len())
	}
}
