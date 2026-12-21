// Copyright (c) 2026 the go-widgets/painter authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package painter

import (
	"math"
	"testing"
)

func painted(buf []byte) int {
	n := 0
	for i := 0; i < len(buf); i += 4 {
		if buf[i]|buf[i+1]|buf[i+2]|buf[i+3] != 0 {
			n++
		}
	}
	return n
}

// Two pushes of MaxInt move the origin 2*MaxInt: far beyond any surface. The
// saturated part alone put MinInt at -1, painting a pixel.
func TestTranslateResidueMovesRectOffSurface(t *testing.T) {
	ink := RGBA{R: 255, G: 255, B: 255, A: 255}
	buf := make([]byte, 8*2*4)
	p := NewPixelPainter(buf, 8, 2)
	p.PushTranslate(math.MaxInt, 0)
	p.PushTranslate(math.MaxInt, 0)
	p.FillRect(Rect{X: math.MinInt, W: math.MaxInt, H: 1}, ink)
	if n := painted(buf); n != 0 {
		t.Fatalf("FillRect painted %d pixels, want 0", n)
	}
	// The residue is what makes the origin reachable again: undoing one push
	// leaves MaxInt, where X=MinInt lands at -1 and the rect covers the surface.
	p.PopTranslate()
	p.FillRect(Rect{X: math.MinInt, W: math.MaxInt, H: 1}, ink)
	if n := painted(buf); n != 8 {
		t.Fatalf("after one pop FillRect painted %d pixels, want 8 (row 0)", n)
	}
}

func TestTranslateResidueMovesPointOffSurface(t *testing.T) {
	ink := RGBA{R: 255, G: 255, B: 255, A: 255}
	buf := make([]byte, 8*2*4)
	p := NewPixelPainter(buf, 8, 2)
	p.PushTranslate(math.MaxInt, 0)
	p.PushTranslate(math.MaxInt, 0)
	// True position: MinInt + 2*MaxInt = MaxInt-1. Saturated alone: -1+... on.
	p.PutPixel(math.MinInt, 0, ink)
	p.PutPixel(math.MinInt+1, 0, ink)
	if n := painted(buf); n != 0 {
		t.Fatalf("PutPixel painted %d pixels, want 0", n)
	}
	p.PopTranslate()
	// One push left: MinInt+MaxInt = -1 (off), MinInt+1+MaxInt = 0 (on).
	p.PutPixel(math.MinInt, 0, ink)
	p.PutPixel(math.MinInt+1, 0, ink)
	if n := painted(buf); n != 1 || buf[0] == 0 {
		t.Fatalf("after one pop %d pixels painted, want only (0,0)", n)
	}

	cells := NewCellPainter(8, 2)
	cells.PushTranslate(math.MaxInt, 0)
	cells.PushTranslate(math.MaxInt, 0)
	cells.Text(math.MinInt, 0, "x", ink)
	cells.Text(math.MinInt+1, 0, "x", ink)
	for _, c := range cells.Cells {
		if c.Rune != 0 && c.Rune != ' ' {
			t.Fatalf("a cell was written through a double saturated translation")
		}
	}
}

// The shifted position is exact in wide arithmetic wherever it lands.
func TestShiftRectIsExactWithResidue(t *testing.T) {
	var s []offset
	s = pushOffset(s, math.MaxInt, math.MinInt)
	s = pushOffset(s, math.MaxInt, math.MinInt)
	// dx = 2*MaxInt, dy = 2*MinInt: neither fits.
	r := shiftRect(s, Rect{X: math.MinInt, Y: math.MaxInt, W: 3, H: 3})
	if r.X != math.MaxInt-1 {
		t.Fatalf("X = %d, want MaxInt-1 (MinInt + 2*MaxInt)", r.X)
	}
	if r.Y != math.MinInt {
		t.Fatalf("Y = %d, want MinInt (MaxInt + 2*MinInt = MinInt-1, saturated)", r.Y)
	}
	r = shiftRect(s, Rect{X: 5, Y: 7, W: 3, H: 3})
	if r.X != math.MaxInt || r.Y != math.MinInt {
		t.Fatalf("saturated shift = %d,%d, want MaxInt,MinInt", r.X, r.Y)
	}
}

// An empty stack and a one-deep stack must not be confused: the shifts are
// the identity and the pushed value respectively.
func TestShiftPointEmptyAndTop(t *testing.T) {
	if x, y := shiftPoint(nil, 3, 4); x != 3 || y != 4 {
		t.Fatalf("empty stack moved a point to %d,%d", x, y)
	}
	s := pushOffset(nil, 10, -20)
	if x, y := shiftPoint(s, 3, 4); x != 13 || y != -16 {
		t.Fatalf("shifted to %d,%d, want 13,-16", x, y)
	}
	if x, y := shiftPointFar(nil, 3, 4); x != 3 || y != 4 {
		t.Fatalf("far, empty stack moved a point to %d,%d", x, y)
	}
	if x, y := shiftPointFar(s, 3, 4); x != 13 || y != -16 {
		t.Fatalf("far shifted to %d,%d, want 13,-16", x, y)
	}
	if hasResidue(nil) || hasResidue(s) {
		t.Fatal("a plain stack reports a residue")
	}
}
