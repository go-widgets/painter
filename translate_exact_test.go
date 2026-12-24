package painter

import (
	"math"
	"testing"
)

func pixelA(p *PixelPainter, x, y int) byte { return p.Buf[(y*p.Width+x)*4+3] }

// Translations that cancel cancel exactly, however large the partial sums: the
// accumulated shift was clamped to a quarter of the int range at every push, so
// two shifts that exceeded it never came back.
func TestTranslationsThatCancelCancelExactly(t *testing.T) {
	ink := RGBA{R: 9, A: 0xFF}
	h := math.MaxInt/2 + 1
	for name, shifts := range map[string][]int{
		"max, -max":              {math.MaxInt, -math.MaxInt},
		"min, max, 1":            {math.MinInt, math.MaxInt, 1},
		"half twice, back twice": {h, h, -h, -h},
		"quarter+1 up, back":     {math.MaxInt/4 + 1, math.MaxInt/4 + 1, math.MaxInt/4 + 1, -(math.MaxInt/4 + 1), -(math.MaxInt/4 + 1), -(math.MaxInt/4 + 1)},
		"three max, three -max":  {math.MaxInt, math.MaxInt, math.MaxInt, -math.MaxInt, -math.MaxInt, -math.MaxInt},
	} {
		for _, axis := range []string{"x", "y"} {
			p := NewPixelPainter(make([]byte, 8*8*4), 8, 8)
			for _, d := range shifts {
				if axis == "x" {
					p.PushTranslate(d, 0)
				} else {
					p.PushTranslate(0, d)
				}
			}
			p.FillRect(Rect{W: 4, H: 4}, ink)
			if pixelA(p, 0, 0) != 0xFF || pixelA(p, 3, 3) != 0xFF || pixelA(p, 4, 4) != 0 {
				t.Errorf("%s (%s): translations that sum to 0 do not draw at the origin", name, axis)
			}
		}
	}
}

// A shift that is representable moves the paint by exactly that, even when the
// translation is far above the quarter of the int range that used to be the
// bound (on a 32-bit int, 2^29: a shift a real scroll view can ask for).
func TestRepresentableTranslationsAreExact(t *testing.T) {
	lim := clipLimit
	ink := RGBA{G: 7, A: 0xFF}
	p := NewPixelPainter(make([]byte, 8*8*4), 8, 8)
	p.PushTranslate(0, -(2*lim + 2))
	p.FillRect(Rect{Y: lim, W: 4, H: 4}, ink) // lands at -lim-2: not on the surface
	for y := range 8 {
		for x := range 8 {
			if pixelA(p, x, y) != 0 {
				t.Fatalf("a rectangle far above the surface painted (%d,%d)", x, y)
			}
		}
	}
	p.FillRect(Rect{Y: 2*lim + 2, W: 4, H: 4}, ink) // lands on row 0
	if pixelA(p, 0, 0) != 0xFF || pixelA(p, 3, 3) != 0xFF || pixelA(p, 0, 4) != 0 {
		t.Error("the rectangle at the exact shift did not land on row 0")
	}
	// the same, accumulated in steps that overshoot the old limit on the way
	q := NewPixelPainter(make([]byte, 8*8*4), 8, 8)
	for range 3 {
		q.PushTranslate(0, -(lim + 1))
	}
	q.PushTranslate(0, 3*(lim+1)-1) // net -1: row 1 of the caller is row 0
	q.FillRect(Rect{Y: 1, W: 2, H: 2}, ink)
	if pixelA(q, 0, 0) != 0xFF || pixelA(q, 1, 1) != 0xFF || pixelA(q, 0, 2) != 0 {
		t.Error("an accumulated shift of -1 moved the paint by something else")
	}
}

// Extreme stacks neither wrap nor hang, and unwind exactly.
func TestExtremeTranslationStackUnwinds(t *testing.T) {
	ink := RGBA{B: 3, A: 0xFF}
	for _, d := range []int{math.MaxInt, math.MinInt} {
		p := NewPixelPainter(make([]byte, 8*8*4), 8, 8)
		for range 3 {
			p.PushTranslate(d, d)
		}
		p.PushClip(Rect{W: 5, H: 5})
		r, ok := p.ClipBounds()
		if !ok || r.W < 0 || r.H < 0 || r.X+r.W < r.X || r.Y+r.H < r.Y {
			t.Errorf("shift %d: ClipBounds = %+v, %v", d, r, ok)
		}
		p.FillRect(Rect{W: 4, H: 4}, ink)
		p.PutPixel(d, d, ink)
		p.PutPixel(0, 0, ink)
		p.PopClip()
		for range 3 {
			p.PopTranslate()
		}
		for y := range 8 {
			for x := range 8 {
				if pixelA(p, x, y) != 0 {
					t.Fatalf("shift %d: something far away painted (%d,%d)", d, x, y)
				}
			}
		}
		p.FillRect(Rect{W: 4, H: 4}, ink)
		if pixelA(p, 0, 0) != 0xFF {
			t.Errorf("shift %d: after popping everything the origin is not back", d)
		}
	}
	// A point whose shifted position wraps (-2^64) onto the surface must not land
	// on it.
	p := NewPixelPainter(make([]byte, 8*8*4), 8, 8)
	p.PushTranslate(math.MinInt, math.MinInt)
	p.PutPixel(math.MinInt, math.MinInt, ink)
	if pixelA(p, 0, 0) != 0 {
		t.Error("a point shifted past the int range wrapped onto the surface")
	}
}

func TestWideArithmetic(t *testing.T) {
	for _, v := range []int{0, 1, -1, math.MaxInt, math.MinInt, 12345, -12345} {
		if got := wideOf(v).sat(); got != v {
			t.Errorf("wideOf(%d).sat() = %d", v, got)
		}
		if w := wideOf(v).add(wideOf(v)).sub(wideOf(v)); w != wideOf(v) {
			t.Errorf("(%d+%d)-%d = %+v", v, v, v, w)
		}
	}
	if got := wideOf(math.MaxInt).add(wideOf(1)).sat(); got != math.MaxInt {
		t.Errorf("max+1 saturates to %d", got)
	}
	if got := wideOf(math.MinInt).sub(wideOf(1)).sat(); got != math.MinInt {
		t.Errorf("min-1 saturates to %d", got)
	}
}
