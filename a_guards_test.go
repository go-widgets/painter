package painter

import (
	"math"
	"testing"
)

func TestOrdinaryTruthTable(t *testing.T) {
	lim := ordinaryLimit
	for _, c := range []struct {
		name string
		r    Rect
		want bool
	}{
		{"zero", Rect{}, true},
		{"typical", Rect{X: -5, Y: 7, W: 800, H: 600}, true},
		{"lowest origin", Rect{X: -lim, Y: -lim, W: 1, H: 1}, true},
		{"origin below", Rect{X: -lim - 1, W: 1, H: 1}, false},
		{"y below", Rect{Y: -lim - 1, W: 1, H: 1}, false},
		{"highest origin", Rect{X: lim - 1, Y: lim - 1}, true},
		{"origin at limit", Rect{X: lim}, false},
		{"y at limit", Rect{Y: lim}, false},
		{"widest", Rect{W: 2*lim - 1, H: 2*lim - 1}, true},
		{"too wide", Rect{W: 2 * lim}, false},
		{"too tall", Rect{H: 2 * lim}, false},
		{"negative width", Rect{W: -1}, false},
		{"negative height", Rect{H: -1}, false},
		{"max", Rect{X: math.MaxInt, W: math.MaxInt}, false},
	} {
		if got := ordinary(c.r); got != c.want {
			t.Errorf("%s: ordinary(%+v) = %v, want %v", c.name, c.r, got, c.want)
		}
	}
}

func TestIntersectTakesTheSaturatingPathOnlyWhenNeeded(t *testing.T) {
	slow := 0
	intersectSaturated = func() { slow++ }
	defer func() { intersectSaturated = nil }()

	if got := intersect(Rect{X: 1, Y: 2, W: 10, H: 10}, Rect{X: 5, Y: 5, W: 20, H: 20}); got != (Rect{X: 5, Y: 5, W: 6, H: 7}) {
		t.Fatalf("intersect = %+v", got)
	}
	if slow != 0 {
		t.Fatalf("an ordinary pair took the saturating path %d times", slow)
	}
	huge := Rect{X: math.MinInt, Y: math.MinInt, W: math.MaxInt, H: math.MaxInt}
	intersect(huge, Rect{W: 4, H: 4})
	if slow != 1 {
		t.Fatalf("an extreme rectangle took the saturating path %d times, want 1", slow)
	}
	intersect(Rect{W: 4, H: 4}, huge)
	if slow != 2 {
		t.Fatalf("an extreme second operand took the saturating path %d times in all, want 2", slow)
	}
}

// A mask too short for even the first row, by less than one stride, must
// paint nothing: the row count alone would round the shortfall to zero.
func TestDrawMaskShorterThanItsFirstRowPaintsNothing(t *testing.T) {
	buf := make([]byte, 10*3*4)
	p := NewPixelPainter(buf, 10, 3)
	// A read past the mask is reported as a failed assertion, not left to crash.
	defer func() {
		if r := recover(); r != nil {
			t.Errorf("DrawMask read past a mask too short for its first row: %v", r)
		}
	}()
	mask := make([]byte, 9)
	for i := range mask {
		mask[i] = 255
	}
	p.DrawMask(Rect{X: -4, Y: 0, W: 10, H: 2}, mask, 10, RGBA{R: 255, A: 255})
	for i, b := range buf {
		if b != 0 {
			t.Fatalf("byte %d painted (%d) from a mask too short to read", i, b)
		}
	}
}

// A reduced source whose coverage rounds to nothing draws nothing and does not
// divide by it. The panic is turned into a failure so that the assertion, not
// the crash, is what the test is.
func TestBoxEmitsNothingForCoverageThatRoundsToZero(t *testing.T) {
	const sw, dw = 4000, 97
	for _, alpha := range []byte{0, 1} {
		func() {
			defer func() {
				if r := recover(); r != nil {
					t.Errorf("alpha %d: the reduction panicked: %v", alpha, r)
				}
			}()
			src := make([]byte, sw*4)
			for i := 0; i < sw; i++ {
				src[i*4], src[i*4+1], src[i*4+2], src[i*4+3] = 200, 100, 50, alpha
			}
			p := newPix(dw, 1)
			for i := range p.Buf {
				p.Buf[i] = 0x7F
			}
			p.DrawImage(Rect{W: dw, H: 1}, src, sw, 1)
			for x := 0; x < dw; x++ {
				if got := pixAt(p, x, 0); got != (RGBA{R: 0x7F, G: 0x7F, B: 0x7F, A: 0x7F}) {
					t.Fatalf("alpha %d x %d: %v, want the background untouched", alpha, x, got)
				}
			}
		}()
	}
}
