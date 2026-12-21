package painter

import (
	"math"
	"testing"
)

// PutPixel draws exactly when the surface is consistent (W*H pixels fit in
// Buf) and the point is inside it; any other geometry paints nothing and
// must not crash.
func TestPutPixelOverExtremeSurfaces(t *testing.T) {
	ints := []int{math.MinInt, math.MinInt + 1, math.MinInt / 2, -2, -1, 0, 1, 2, 3, math.MaxInt / 2, math.MaxInt - 1, math.MaxInt}
	for _, w := range ints {
		for _, h := range ints {
			for _, n := range []int{0, 4, 4 * 6} {
				for _, x := range ints {
					for _, y := range ints {
						p := &PixelPainter{Buf: make([]byte, n), Width: w, Height: h}
						p.PutPixel(x, y, RGBA{R: 1, G: 2, B: 3, A: 255})
						inside := w > 0 && h > 0 && x >= 0 && y >= 0 && x < w && y < h
						fits := w >= 0 && h >= 0 && (w == 0 || h <= math.MaxInt/w) && w*h <= n/4
						want := inside && fits
						got := false
						for _, b := range p.Buf {
							if b != 0 {
								got = true
							}
						}
						if got != want {
							t.Fatalf("W=%d H=%d len=%d (%d,%d): painted=%v, want %v", w, h, n, x, y, got, want)
						}
					}
				}
			}
		}
	}
}

// With no translation shiftRect must not take the wide arithmetic; with one it
// must.
func TestShiftRectWideOnlyUnderTranslation(t *testing.T) {
	wide := 0
	shiftRectWide = func() { wide++ }
	defer func() { shiftRectWide = nil }()

	r := Rect{X: 3, Y: 4, W: 5, H: 6}
	if got := shiftRect(nil, r); got != r {
		t.Fatalf("shiftRect(nil) = %+v, want %+v", got, r)
	}
	if wide != 0 {
		t.Fatalf("an empty offset stack took the wide arithmetic %d times", wide)
	}
	p := newPix(10, 10)
	p.PushTranslate(2, 3)
	if got := shiftRect(p.off, r); got != (Rect{X: 5, Y: 7, W: 5, H: 6}) {
		t.Fatalf("shiftRect = %+v", got)
	}
	if wide != 1 {
		t.Fatalf("a translation took the wide arithmetic %d times, want 1", wide)
	}
}
