// Copyright (c) 2026 the go-widgets/painter authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package painter

import (
	"math"
	"math/bits"
	"testing"
)

// workOf runs StrokeRoundRect and returns what its arcs cost: the rows walked
// plus the pixels walked.
func workOf(p *PixelPainter, r Rect, rad int, lineW int) int {
	work := 0
	arcPixels = func(n int) { work += n + 1 }
	defer func() { arcPixels = nil }()
	p.StrokeRoundRect(r, rad, RGBA{A: 0xFF}, lineW)
	return work
}

// hugeWorkBound is what a visible pixel may cost: rings that cross a surface
// are at most about its two sides, and each walks the rows of the surface.
func hugeWorkBound(w, h int) int { return 64*w*h + 1<<14 }

// The work of a corner is bounded by what is visible, whatever the radius. The
// surface lies ON the arc (45 degrees from the centre): a surface that sees no
// arc proves nothing.
func TestStrokeRoundRectWorkIsBoundedForHugeRadii(t *testing.T) {
	for _, dim := range [][2]int{{48, 32}, {192, 108}, {1920, 1080}} {
		w, h := dim[0], dim[1]
		for sh := 20; sh < bits.UintSize-1; sh += 3 {
			rad := 1 << sh
			// The surface origin is placed on the circle at 45 degrees.
			x0 := -int(float64(rad) * (1 - math.Sqrt2/2))
			r := Rect{X: x0, Y: x0, W: 2 * rad, H: 2 * rad}
			p := NewPixelPainter(make([]byte, w*h*4), w, h)
			if got := workOf(p, r, rad, 2000); got > hugeWorkBound(w, h) {
				t.Errorf("%dx%d surface, radius 2^%d: arc work %d beyond %d", w, h, sh, got, hugeWorkBound(w, h))
			}
		}
		// And the radius the int range ends at.
		rad := math.MaxInt / 2
		x0 := -int(float64(rad) * (1 - math.Sqrt2/2))
		p := NewPixelPainter(make([]byte, w*h*4), w, h)
		if got := workOf(p, Rect{X: x0, Y: x0, W: 2 * rad, H: 2 * rad}, rad, 2000); got > hugeWorkBound(w, h) {
			t.Errorf("%dx%d surface, radius MaxInt/2: arc work %d beyond %d", w, h, got, hugeWorkBound(w, h))
		}
	}
}

// The same on the flat part of the arc, where the band of a row is widest.
func TestStrokeRoundRectWorkIsBoundedAtThePole(t *testing.T) {
	for sh := 20; sh < bits.UintSize-1; sh += 4 {
		rad := 1 << sh
		// The top of the circle runs along the top of the rectangle: the surface
		// straddles that edge, half a surface left of the circle's centre.
		r := Rect{X: -rad - 100, Y: -20, W: 2 * rad, H: 2 * rad}
		p := NewPixelPainter(make([]byte, 192*108*4), 192, 108)
		if got := workOf(p, r, rad, 2000); got > hugeWorkBound(192, 108) {
			t.Errorf("radius 2^%d: arc work %d beyond %d", sh, got, hugeWorkBound(192, 108))
		}
	}
}

// A rectangle and a radius at the ends of the int range, on a small surface:
// the rings the surface can see are few, whatever the line width.
func TestStrokeRoundRectWorkIsBoundedAtTheEndsOfTheIntRange(t *testing.T) {
	p := NewPixelPainter(make([]byte, 16*12*4), 16, 12)
	r := Rect{X: math.MinInt / 2, Y: math.MinInt / 4, W: math.MaxInt - 1, H: math.MaxInt - 1}
	if got := workOf(p, r, math.MaxInt/2, math.MaxInt); got > hugeWorkBound(16, 12) {
		t.Errorf("arc work %d beyond %d", got, hugeWorkBound(16, 12))
	}
}
