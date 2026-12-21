package painter

import (
	"math"
	"testing"
	"time"
)

func TestClampFHoldsAFloatToItsBounds(t *testing.T) {
	for _, c := range []struct {
		f      float64
		lo, hi int
		want   int
	}{
		{-5, 0, 10, 0}, {0, 0, 10, 0}, {3.7, 0, 10, 3}, {10, 0, 10, 10},
		{50, 0, 10, 10}, {-1e30, 0, 10, 0}, {1e30, 0, 10, 10},
		{math.Inf(-1), 2, 10, 2}, {math.Inf(1), 2, 10, 10}, {-0.5, -3, 10, -0},
	} {
		if got := clampF(c.f, c.lo, c.hi); got != c.want {
			t.Errorf("clampF(%v, %d, %d) = %d, want %d", c.f, c.lo, c.hi, got, c.want)
		}
	}
}

// A corner box that does not meet the visible part has no ring to draw.
func TestArcRingsOfACornerBoxOutOfView(t *testing.T) {
	r := Rect{X: 0, Y: 0, W: 100, H: 100}
	v := Rect{X: 60, Y: 60, W: 10, H: 10} // the middle of r: no corner box reaches it
	for k := range 4 {
		if lo, hi := arcRings(r, 20, k, v); lo <= hi {
			t.Errorf("corner %d: rings %d..%d for a corner box out of view", k, lo, hi)
		}
	}
}

// What is stored for a clip that shows nothing is the zero Rect, whatever the
// way it is empty.
func TestNormClipOfEmptyRectsIsTheZeroRect(t *testing.T) {
	for _, r := range []Rect{
		{X: 5, Y: 5, W: 0, H: 3}, {X: 5, Y: 5, W: 3, H: 0}, {X: 5, Y: 5, W: -4, H: 3},
		{X: 5, Y: 5, W: 3, H: -4}, {X: 9, Y: 9, W: 0, H: 0},
	} {
		if got := normClip(r); got != (Rect{}) {
			t.Errorf("normClip(%v) = %v", r, got)
		}
	}
}

// A rounded stroke of a rectangle nothing of which shows draws no ring, however
// many rings are asked for.
func TestStrokeRoundRectOutOfViewIsBounded(t *testing.T) {
	p := NewPixelPainter(make([]byte, 16*16*4), 16, 16)
	p.PushClip(Rect{})
	done := make(chan struct{})
	go func() {
		p.StrokeRoundRect(Rect{X: -1 << 29, Y: -1 << 29, W: 1 << 30, H: 1 << 30}, 10, RGBA{A: 0xFF}, math.MaxInt)
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("StrokeRoundRect of a rectangle out of view did not return in 3 s")
	}
}
