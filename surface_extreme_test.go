// Copyright (c) 2026 the go-widgets/painter authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package painter

import (
	"bytes"
	"math"
	"testing"
)

// touchedCells counts the cells that differ from a fresh grid.
func touchedCells(p *CellPainter) int {
	n := 0
	for _, c := range p.Cells {
		if c != (Cell{Rune: ' '}) {
			n++
		}
	}
	return n
}

func touchedPixels(p *PixelPainter) int {
	n := 0
	for i := 0; i < len(p.Buf); i += 4 {
		if p.Buf[i]|p.Buf[i+1]|p.Buf[i+2]|p.Buf[i+3] != 0 {
			n++
		}
	}
	return n
}

// A box whose near edge sits at the top of the int range, moved back by the
// translation, is drawn in full by every primitive.
func TestCellDrawImageAtTheTopOfTheIntRange(t *testing.T) {
	img := bytes.Repeat([]byte{9, 8, 7, 255}, 4)
	ink := RGBA{R: 1, G: 2, B: 3, A: 255}
	r := Rect{X: 0, Y: math.MaxInt, W: 2, H: 2}
	fill, draw := NewCellPainter(4, 3), NewCellPainter(4, 3)
	fill.PushTranslate(0, -math.MaxInt)
	draw.PushTranslate(0, -math.MaxInt)
	fill.FillRect(r, ink)
	draw.DrawImage(r, img, 2, 2)
	if a, b := touchedCells(fill), touchedCells(draw); a != 4 || b != 4 {
		t.Errorf("FillRect touched %d cells, DrawImage %d; want 4 and 4", a, b)
	}
	mask := NewCellPainter(4, 3)
	mask.PushTranslate(0, -math.MaxInt)
	mask.DrawMask(r, bytes.Repeat([]byte{255}, 4), 2, ink)
	if n := touchedCells(mask); n != 4 {
		t.Errorf("DrawMask touched %d cells, want 4", n)
	}
	// the translation is back where it was
	if len(draw.off) == 0 {
		t.Errorf("DrawImage dropped the translation")
	}
}

func TestPixelStrokeRoundRectAtTheTopOfTheIntRange(t *testing.T) {
	ink := RGBA{R: 200, G: 1, B: 2, A: 255}
	r := Rect{X: math.MaxInt - 8, Y: 1, W: 9, H: 4}
	a := NewPixelPainter(make([]byte, 5*6*4), 5, 6)
	b := NewPixelPainter(make([]byte, 5*6*4), 5, 6)
	a.PushTranslate(-math.MaxInt, 0)
	b.PushTranslate(-math.MaxInt, 0)
	a.StrokeRect(r, ink, 1)
	b.StrokeRoundRect(r, 0, ink, 1)
	if na, nb := touchedPixels(a), touchedPixels(b); na != 4 || nb != 4 {
		t.Errorf("StrokeRect drew %d pixels, StrokeRoundRect %d; want 4 and 4", na, nb)
	}
	if !bytes.Equal(a.Buf, b.Buf) {
		t.Errorf("StrokeRoundRect radius 0 differs from StrokeRect")
	}
	if len(b.off) == 0 {
		t.Errorf("StrokeRoundRect dropped the translation")
	}
	// a rounded fill and a rounded stroke with a real radius reach the same edge
	f := NewPixelPainter(make([]byte, 5*6*4), 5, 6)
	f.PushTranslate(-math.MaxInt, 0)
	f.FillRoundRect(Rect{X: math.MaxInt - 8, Y: 1, W: 9, H: 4}, 1, ink)
	if touchedPixels(f) == 0 {
		t.Errorf("FillRoundRect at the top of the int range drew nothing")
	}
}

// A fully transparent colour is a no-op that touches neither the destination nor
// the heap.
func TestBlendIntoTransparentIsFree(t *testing.T) {
	p := NewPixelPainter([]byte{9, 8, 7, 6}, 1, 1)
	n := testing.AllocsPerRun(100, func() { p.blendInto(0, RGBA{R: 1, G: 2, B: 3, A: 0}) })
	if n != 0 {
		t.Errorf("blendInto of A=0 allocates %v times", n)
	}
	if !bytes.Equal(p.Buf, []byte{9, 8, 7, 6}) {
		t.Errorf("blendInto of A=0 changed the pixel: %v", p.Buf)
	}
	// It reads nothing at the offset either: past the buffer it still returns.
	// The recover turns an index panic into a plain assertion failure.
	func() {
		defer func() {
			if recover() != nil {
				t.Errorf("blendInto of A=0 indexed the buffer")
			}
		}()
		p.blendInto(1<<20, RGBA{A: 0})
	}()
}

func TestNewCellPainterOfNoGrid(t *testing.T) {
	for _, s := range [][2]int{{-1, 1}, {1, -1}, {math.MaxInt, 2}, {2, math.MaxInt}, {math.MinInt, math.MinInt}} {
		var p *CellPainter
		calm(t, "NewCellPainter", func() { p = NewCellPainter(s[0], s[1]) })
		if p == nil {
			t.Fatalf("NewCellPainter(%d, %d) = nil", s[0], s[1])
		}
		p.FillRect(Rect{W: 2, H: 2}, RGBA{A: 255})
		var out bytes.Buffer
		if _, err := p.WriteANSI(&out); err == nil || out.Len() != 0 {
			t.Errorf("NewCellPainter(%d, %d).WriteANSI = %v, %d bytes; want an error", s[0], s[1], err, out.Len())
		}
	}
	if p := NewCellPainter(0, 5); len(p.Cells) != 0 {
		t.Errorf("0x5 grid has %d cells", len(p.Cells))
	}
}

func TestWriteANSIOfAGridWithoutColumns(t *testing.T) {
	for _, p := range []*CellPainter{{W: 0, H: 1 << 20}, {W: 5, H: 0}, NewCellPainter(0, 1<<20)} {
		var out bytes.Buffer
		n, err := p.WriteANSI(&out)
		if n != 0 || err != nil || out.Len() != 0 {
			t.Errorf("%dx%d: WriteANSI = %d, %v, %d bytes; want nothing", p.W, p.H, n, err, out.Len())
		}
	}
}

// Extreme translation and rectangle: the images, strokes and masks land on the
// cells and pixels the fill of the same rectangle does.
func FuzzSurfaceCoordinates(f *testing.F) {
	f.Add(0, -math.MaxInt, 0, math.MaxInt, 2, 2, 1)
	f.Add(-math.MaxInt, 0, math.MaxInt-8, 1, 9, 4, 1)
	f.Add(math.MinInt, math.MaxInt, math.MaxInt, math.MinInt, math.MaxInt, math.MaxInt, 3)
	f.Add(3, -2, 1, 1, 2, 1, 2)
	f.Fuzz(func(t *testing.T, dx, dy, x, y, w, h, lw int) {
		r := Rect{X: x, Y: y, W: w, H: h}
		ink := RGBA{R: 5, G: 6, B: 7, A: 255}
		img := bytes.Repeat([]byte{1, 2, 3, 255}, 4)
		returns(t, "fuzz", func() {
			fill, draw := NewCellPainter(4, 3), NewCellPainter(4, 3)
			for _, p := range []*CellPainter{fill, draw} {
				p.PushTranslate(dx, dy)
			}
			fill.FillRect(r, ink)
			draw.DrawImage(r, img, 2, 2)
			if a, b := touchedCells(fill), touchedCells(draw); a != b {
				t.Fatalf("translate (%d,%d) rect %+v: FillRect %d cells, DrawImage %d", dx, dy, r, a, b)
			}
			sr := NewPixelPainter(make([]byte, 5*6*4), 5, 6)
			rr := NewPixelPainter(make([]byte, 5*6*4), 5, 6)
			sr.PushTranslate(dx, dy)
			rr.PushTranslate(dx, dy)
			sr.StrokeRect(r, ink, lw)
			rr.StrokeRoundRect(r, 0, ink, lw)
			if !bytes.Equal(sr.Buf, rr.Buf) {
				t.Fatalf("translate (%d,%d) rect %+v lineW %d: StrokeRoundRect radius 0 differs from StrokeRect", dx, dy, r, lw)
			}
		})
	})
}
