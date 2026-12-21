// Copyright (c) 2026 the go-widgets/painter authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package painter

import (
	"math"
	"testing"
)

// A box whose caller coordinate reaches MaxInt is not cut: translated back onto
// the surface it is drawn whole, by StrokeRect as by FillRect.
func TestStrokeRectAtTheTopOfTheIntRange(t *testing.T) {
	ink := RGBA{R: 255, G: 255, B: 255, A: 255}
	box := Rect{X: math.MaxInt, Y: math.MaxInt - 3, W: 8, H: 8}

	fill := make([]byte, 16*16*4)
	f := NewPixelPainter(fill, 16, 16)
	f.PushTranslate(-math.MaxInt, -(math.MaxInt - 3))
	f.FillRect(box, ink)
	if n := painted(fill); n != 64 {
		t.Fatalf("FillRect painted %d pixels, want 64", n)
	}

	for _, tc := range []struct {
		lineW, want int
	}{{1, 28}, {2, 48}} {
		buf := make([]byte, 16*16*4)
		p := NewPixelPainter(buf, 16, 16)
		p.PushTranslate(-math.MaxInt, -(math.MaxInt - 3))
		p.StrokeRect(box, ink, tc.lineW)
		if n := painted(buf); n != tc.want {
			t.Errorf("StrokeRect lineW %d painted %d pixels, want %d", tc.lineW, n, tc.want)
		}
	}

	cells := NewCellPainter(16, 16)
	cells.PushTranslate(-math.MaxInt, -(math.MaxInt - 3))
	cells.StrokeRect(box, ink, 1)
	n := 0
	for _, c := range cells.Cells {
		if c.Rune != ' ' {
			n++
		}
	}
	if n != 28 {
		t.Errorf("CellPainter.StrokeRect wrote %d cells, want 28", n)
	}
}
