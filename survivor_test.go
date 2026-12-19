// Copyright (c) 2026 the go-widgets/painter authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package painter

import (
	"math"
	"testing"
	"time"
)

// The product of the row and the stride wraps 64 bits with a low word that
// fits: only the high word tells.
func TestRowFitsRefusesAProductThatWrapsToASmallOne(t *testing.T) {
	if rowFits(1<<33, 1<<33, 0, math.MaxInt) {
		t.Error("row*stride = 2^66 accepted: its low 64 bits are 0")
	}
	if rowFits(1<<32+1, 1<<32, 0, math.MaxInt) {
		t.Error("row*stride = 2^64 + 2^32 accepted")
	}
}

// Nothing visible is exactly the zero Rect, in the caller's coordinates too: a
// translation must not move it.
func TestVisibleRectIsTheZeroRectWhenNothingShowsUnderATranslation(t *testing.T) {
	off := []offset{{dx: 7, dy: 9}}
	if got := visibleRect(off, nil, 10, 8, Rect{X: 500, Y: 500, W: 3, H: 3}); got != (Rect{}) {
		t.Errorf("off the surface under a translation: %+v", got)
	}
	clip := []Rect{{X: 600, Y: 600, W: 1, H: 1}}
	if got := visibleRect(off, clip, 10, 8, Rect{X: -50, Y: -50, W: 1000, H: 1000}); got != (Rect{}) {
		t.Errorf("clipped away under a translation: %+v", got)
	}
}

// The cut of a corner circle this large must be taken in floating point: in
// integers 2^41 squared wraps to 0 and the corner would be at distance 0.
func TestCornerDistOfAHugeOffsetIsNotWrapped(t *testing.T) {
	for _, x := range []int{1 << 33, 1 << 40, 1 << 45} {
		got, want := cornerDist(x, 0, 0, 0), float64(x)
		if math.Abs(got-want) > want*1e-9 {
			t.Errorf("cornerDist(%d, 0, 0, 0) = %v, want about %v", x, got, want)
		}
		got = cornerDist(0, x, 0, 0)
		if math.Abs(got-want) > want*1e-9 {
			t.Errorf("cornerDist(0, %d, 0, 0) = %v, want about %v", x, got, want)
		}
	}
}

// A stroke of a rectangle nothing of which shows returns at once. Without the
// early return the ring loop runs once per ring asked for, and a caller may ask
// for any number; the call is raced against a deadline so that a regression
// fails here rather than hangs.
func TestStrokesOfAnInvisibleRectReturnWithoutWalkingTheRings(t *testing.T) {
	huge := Rect{X: math.MinInt / 4, Y: math.MinInt / 4, W: math.MaxInt / 2, H: math.MaxInt / 2}
	for name, draw := range map[string]func(p *PixelPainter){
		"StrokeRect":      func(p *PixelPainter) { p.StrokeRect(huge, RGBA{R: 255, A: 255}, math.MaxInt/2) },
		"StrokeRoundRect": func(p *PixelPainter) { p.StrokeRoundRect(huge, 5, RGBA{R: 255, A: 255}, math.MaxInt/2) },
	} {
		buf := make([]byte, 8*8*4)
		p := NewPixelPainter(buf, 8, 8)
		p.PushClip(Rect{X: 100, Y: 100, W: 1, H: 1}) // nothing of the surface is inside it
		done := make(chan struct{})
		go func() { draw(p); close(done) }()
		select {
		case <-done:
		case <-time.After(5 * time.Second):
			t.Fatalf("%s walked the rings of an invisible rectangle", name)
		}
		for i, b := range buf {
			if b != 0 {
				t.Fatalf("%s wrote byte %d outside the clip", name, i)
			}
		}
	}
}
