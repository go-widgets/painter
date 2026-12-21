// Copyright (c) 2026 the go-widgets/painter authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package painter

import (
	"math"
	"testing"
)

// farBox is a box whose left edge is MinInt, the widest the caller can reach.
func farBox() *Path {
	x0 := float64(math.MinInt)
	x1 := x0 + 4096 // float64 cannot place a smaller step this far out
	pth := NewPath()
	pth.MoveTo(x0, 0)
	pth.LineTo(x1, 0)
	pth.LineTo(x1, 4)
	pth.LineTo(x0, 4)
	pth.Close()
	return pth
}

// Paths follow the same exact rule as rects: two pushes of MaxInt put the
// origin beyond any surface, and the box lands off it, never on the saturated
// offset.
func TestPathsApplyTheTranslationResidue(t *testing.T) {
	ink := RGBA{R: 255, G: 255, B: 255, A: 255}
	for _, tc := range []struct {
		name string
		draw func(p *PixelPainter)
	}{
		{"fill", func(p *PixelPainter) { p.FillPath(farBox(), ink, NonZero) }},
		{"stroke", func(p *PixelPainter) { p.StrokePath(farBox(), ink, 3) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			buf := make([]byte, 8*4*4)
			p := NewPixelPainter(buf, 8, 4)
			p.PushTranslate(math.MaxInt, 0)
			p.PushTranslate(math.MaxInt, 0)
			tc.draw(p)
			if n := painted(buf); n != 0 {
				t.Fatalf("painted %d pixels through a double saturated translation, want 0", n)
			}
			// Control: one push leaves the box at x = -1, over the surface.
			p.PopTranslate()
			tc.draw(p)
			if n := painted(buf); n == 0 {
				t.Fatalf("after one pop nothing was painted: the test cannot tell")
			}
		})
	}
	r := make([]byte, 8*4*4)
	q := NewPixelPainter(r, 8, 4)
	q.PushTranslate(math.MaxInt, 0)
	q.PushTranslate(math.MaxInt, 0)
	q.FillRect(Rect{X: math.MinInt, W: 4096, H: 4}, RGBA{A: 255, R: 1})
	if n := painted(r); n != 0 {
		t.Fatalf("FillRect of the same box painted %d pixels, want 0", n)
	}
}
