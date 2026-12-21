// Copyright (c) 2026 the go-widgets/painter authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package painter

import (
	"fmt"
	"math"
	"testing"
)

// Extreme coordinates. The contract under test: what a painter stores, what it
// draws and what ClipBounds reports are ONE rectangle, and the reported one
// never overflows (X+W, Y+H), whatever the pushes were. The oracle is the
// per-pixel one: every surface pixel is written exactly when the reported clip
// holds it. The fuzz seeds are the probes of the security review of
// feat/clip-bounds (wrap on X+W; a reported size no caller can add to its X).

const xtW, xtH = 13, 9

// xtIn is exact containment, without the overflow of x+w: c in [x, x+w).
func xtIn(c, x, w int) bool {
	return w > 0 && c >= x && uint(c-x) < uint(w)
}

type xtSurface struct {
	name  string
	p     clipSurface
	off   func() offset
	reset func()
	put   func(x, y int)
	fill  func(r Rect)
	wrote func(sx, sy int) bool
}

func xtSurfaces() []xtSurface {
	buf := make([]byte, xtW*xtH*4)
	pp := NewPixelPainter(buf, xtW, xtH)
	cp := NewCellPainter(xtW, xtH)
	ink := RGBA{R: 9, G: 9, B: 9, A: 0xFF}
	return []xtSurface{
		{"pixel", pp, func() offset { return currentOffset(pp.off) },
			func() { clear(buf) },
			func(x, y int) { pp.PutPixel(x, y, ink) },
			func(r Rect) { pp.FillRect(r, ink) },
			func(sx, sy int) bool { return buf[(sy*xtW+sx)*4] != 0 }},
		{"cell", cp, func() offset { return currentOffset(cp.off) },
			func() {
				for i := range cp.Cells {
					cp.Cells[i] = Cell{Rune: ' '}
				}
			},
			func(x, y int) { cp.PutPixel(x, y, ink) },
			func(r Rect) { cp.FillRect(r, ink) },
			func(sx, sy int) bool { return cp.Cells[sy*xtW+sx].Bg != (RGBA{}) || cp.Cells[sy*xtW+sx].Rune != ' ' }},
	}
}

// xtOracle checks every surface pixel, by PutPixel and (useFill) by one fill of
// the whole surface, against the reported clip.
func xtOracle(s xtSurface, useFill bool) error {
	r, ok := s.p.ClipBounds()
	if ok && (r.W < 0 || r.H < 0 || r.X+r.W < r.X || r.Y+r.H < r.Y) {
		return fmt.Errorf("%s: reported clip %+v overflows or is negative", s.name, r)
	}
	o := s.off()
	// A shift beyond the int range is only required to be safe: the checks below
	// need an exact shift, and a caller coordinate that exists, so they are
	// skipped when it is not (the clip report above is checked either way).
	if o.ex != (wide{}) || o.ey != (wide{}) {
		return nil
	}
	for pass := 0; pass < 2; pass++ {
		if pass == 1 && !useFill {
			break
		}
		if _, _, ok := xtCaller(0, 0, o); pass == 1 && !ok {
			break // the fill rectangle cannot be written down
		}
		if _, _, ok := xtCaller(xtW-1, xtH-1, o); pass == 1 && !ok {
			break
		}
		s.reset()
		if pass == 0 {
			for sy := 0; sy < xtH; sy++ {
				for sx := 0; sx < xtW; sx++ {
					if _, _, ok := xtCaller(sx, sy, o); ok {
						s.put(sx-o.dx, sy-o.dy)
					}
				}
			}
		} else {
			s.fill(Rect{X: -o.dx, Y: -o.dy, W: xtW, H: xtH})
		}
		for sy := 0; sy < xtH; sy++ {
			for sx := 0; sx < xtW; sx++ {
				cx, cy, exists := xtCaller(sx, sy, o)
				// The unit at math.MaxInt cannot be inside a rectangle whose X+W
				// must not overflow, so the report cannot name it.
				if !exists || cx == math.MaxInt || cy == math.MaxInt {
					continue
				}
				want := !ok || (xtIn(cx, r.X, r.W) && xtIn(cy, r.Y, r.H))
				if got := s.wrote(sx, sy); got != want {
					return fmt.Errorf("%s pass %d: surface (%d,%d) caller (%d,%d): written=%v, reported clip %+v ok=%v says %v",
						s.name, pass, sx, sy, cx, cy, got, r, ok, want)
				}
			}
		}
	}
	return nil
}

// xtCaller is the caller coordinate that lands on surface unit (sx, sy) under o,
// and whether there is one: sx-dx wraps when no int caller coordinate reaches
// the unit.
func xtCaller(sx, sy int, o offset) (cx, cy int, ok bool) {
	cx, cy = sx-o.dx, sy-o.dy
	wrapped := (o.dx > 0 && cx > sx) || (o.dx < 0 && cx < sx) || (o.dy > 0 && cy > sy) || (o.dy < 0 && cy < sy)
	return cx, cy, !wrapped
}

var xtExtremes = []int{math.MaxInt, math.MinInt, math.MaxInt32, math.MinInt32, math.MaxInt / 2, math.MinInt / 2, math.MaxInt - xtW, math.MinInt + xtW}

func xtVal(b byte, extreme bool) int {
	if !extreme || b < 160 {
		return int(b%48) - 16
	}
	return xtExtremes[int(b)%len(xtExtremes)] + int(b>>4&7) - 3
}

func xtRun(data []byte, extreme bool) error {
	for _, s := range xtSurfaces() {
		d := data
		next := func() byte {
			if len(d) == 0 {
				return 0
			}
			b := d[0]
			d = d[1:]
			return b
		}
		for step := 0; len(d) > 0 && step < 64; step++ {
			switch next() % 6 {
			case 0, 1:
				s.p.PushClip(Rect{X: xtVal(next(), extreme), Y: xtVal(next(), extreme), W: xtVal(next(), extreme), H: xtVal(next(), extreme)})
			case 2:
				s.p.PopClip()
			case 3, 4:
				s.p.PushTranslate(xtVal(next(), extreme), xtVal(next(), extreme))
			case 5:
				s.p.PopTranslate()
			}
			if err := xtOracle(s, !extreme); err != nil {
				return fmt.Errorf("step %d: %w", step, err)
			}
		}
	}
	return nil
}

func FuzzClipBounds(f *testing.F) {
	f.Add([]byte{0, 1, 2, 30, 30, 3, 5, 5, 0, 20, 20, 9, 9, 2, 5})
	f.Fuzz(func(t *testing.T, data []byte) {
		if err := xtRun(data, false); err != nil {
			t.Fatal(err)
		}
	})
}

func FuzzClipBoundsExtreme(f *testing.F) {
	f.Add([]byte{0, 161, 16, 15, 20})
	f.Fuzz(func(t *testing.T, data []byte) {
		if err := xtRun(data, true); err != nil {
			t.Fatal(err)
		}
	})
}

func xtMust(t *testing.T, s xtSurface) {
	t.Helper()
	if err := xtOracle(s, true); err != nil {
		t.Fatal(err)
	}
}

// A negative size at an extreme origin wrapped open: reported empty, everything
// drew.
func TestClipOfNegativeSizeAtAnExtremeOriginDrawsNothing(t *testing.T) {
	for _, s := range xtSurfaces() {
		s.p.PushClip(Rect{X: math.MinInt, Y: 0, W: -1, H: xtH})
		wantBounds(t, s.p, Rect{}, true)
		xtMust(t, s)
	}
}

// A "no limit" width: the reported rectangle's X+W used to overflow while
// nothing drew.
func TestClipOfHugeWidthIsReportedAndDrawnAlike(t *testing.T) {
	for _, s := range xtSurfaces() {
		s.p.PushClip(Rect{X: 1, Y: 0, W: math.MaxInt, H: xtH})
		r, ok := s.p.ClipBounds()
		if !ok || !r.Contains(1, 0) || r.Contains(0, 0) || !r.Contains(xtW-1, xtH-1) {
			t.Fatalf("%s: ClipBounds = %+v, %v", s.name, r, ok)
		}
		xtMust(t, s)
	}
}

// A clip that reaches both ends of the range, then a translation: the point
// (25,25) is drawn, so the reported rectangle must hold it.
func TestClipOfFullRangeThenATranslationStillHoldsWhatIsDrawn(t *testing.T) {
	for _, s := range xtSurfaces() {
		s.p.PushClip(Rect{X: -10, Y: -10, W: math.MaxInt, H: math.MaxInt})
		s.p.PushTranslate(-20, -20)
		r, _ := s.p.ClipBounds()
		if !r.Contains(25, 25) {
			t.Fatalf("%s: ClipBounds = %+v does not hold (25,25)", s.name, r)
		}
		xtMust(t, s)
	}
}

// With no clip pushed there is no clip to report: ok is false, and the stack is
// never indexed.
func TestClipBoundsOfNoClipIsNotPresent(t *testing.T) {
	var (
		r        Rect
		ok       bool
		panicked any
	)
	func() {
		defer func() { panicked = recover() }()
		r, ok = clipBounds(nil, nil)
	}()
	if panicked != nil || ok || r != (Rect{}) {
		t.Fatalf("clipBounds(nil) = %v, %v (panic %v); want zero, false, none", r, ok, panicked)
	}
	if r, ok := clipBounds([]Rect{{X: 1, Y: 2, W: 3, H: 4}}, nil); !ok || r != (Rect{X: 1, Y: 2, W: 3, H: 4}) {
		t.Fatalf("clipBounds(one) = %v, %v", r, ok)
	}
}

// A degenerate clip as the OUTERMOST one, each half of the size test on its own:
// a zero or negative width, a zero or negative height.
func TestOutermostDegenerateClipIsEmptyButPresent(t *testing.T) {
	for _, c := range []Rect{
		{X: 0, Y: 0, W: 0, H: 7},
		{X: 0, Y: 0, W: -3, H: 7},
		{X: 0, Y: 0, W: 7, H: 0},
		{X: 0, Y: 0, W: 7, H: -3},
		{X: 0, Y: 0, W: 0, H: 0},
		{X: math.MaxInt, Y: 0, W: 5, H: 5},
		{X: 0, Y: math.MaxInt, W: 5, H: 5},
		{X: math.MinInt, Y: 0, W: 5, H: 5},
		{X: 0, Y: math.MinInt, W: 5, H: 5},
	} {
		for _, s := range xtSurfaces() {
			s.p.PushClip(c)
			wantBounds(t, s.p, Rect{}, true)
			xtMust(t, s)
			s.p.PopClip()
			wantBounds(t, s.p, Rect{}, false)
		}
	}
}

// Both edges of the right and bottom sides saturate, in each axis separately.
func TestClipEdgesSaturateOnEachAxis(t *testing.T) {
	for _, s := range xtSurfaces() {
		s.p.PushClip(Rect{X: 2, Y: 3, W: math.MaxInt, H: 4})
		r, _ := s.p.ClipBounds()
		if r.X != 2 || r.Y != 3 || r.H != 4 || r.W <= xtW || r.X+r.W < r.X {
			t.Fatalf("%s: wide clip reported %+v", s.name, r)
		}
		s.p.PopClip()
		s.p.PushClip(Rect{X: 2, Y: 3, W: 4, H: math.MaxInt})
		r, _ = s.p.ClipBounds()
		if r.X != 2 || r.Y != 3 || r.W != 4 || r.H <= xtH || r.Y+r.H < r.Y {
			t.Fatalf("%s: tall clip reported %+v", s.name, r)
		}
	}
}

// Translations saturate instead of wrapping: two huge shifts do not cancel into
// a small one, and a huge negative one does not become a huge positive one.
func TestTranslationsSaturateInsteadOfWrapping(t *testing.T) {
	for _, s := range xtSurfaces() {
		s.p.PushTranslate(math.MaxInt, math.MaxInt)
		s.p.PushTranslate(math.MaxInt, math.MaxInt)
		if o := s.off(); o.dx != math.MaxInt || o.dy != math.MaxInt {
			t.Fatalf("%s: offset %+v", s.name, o)
		}
		s.p.PushTranslate(math.MinInt, math.MinInt)
		s.p.PushTranslate(math.MinInt, math.MinInt)
		// 2*MaxInt + 2*MinInt is exactly -2: the excess saturation cut off
		// is remembered, not lost.
		if o := s.off(); o.dx != -2 || o.dy != -2 {
			t.Fatalf("%s: offset %+v", s.name, o)
		}
		s.p.PushClip(Rect{X: 0, Y: 0, W: 5, H: 5})
		xtMust(t, s)
	}
}

// A fill and an image placed at extreme coordinates do not wrap into the
// surface.
func TestFillAtExtremeCoordinatesDoesNotWrap(t *testing.T) {
	for _, s := range xtSurfaces() {
		for _, r := range []Rect{
			{X: math.MaxInt - 2, Y: 0, W: 10, H: xtH},
			{X: math.MinInt, Y: 0, W: 10, H: xtH},
			{X: 0, Y: math.MaxInt - 2, W: xtW, H: 10},
			{X: math.MaxInt, Y: math.MaxInt, W: math.MaxInt, H: math.MaxInt},
		} {
			s.reset()
			s.fill(r)
			for sy := 0; sy < xtH; sy++ {
				for sx := 0; sx < xtW; sx++ {
					if s.wrote(sx, sy) {
						t.Fatalf("%s: fill %+v wrote (%d,%d)", s.name, r, sx, sy)
					}
				}
			}
		}
		s.reset()
		s.fill(Rect{X: -5, Y: -5, W: math.MaxInt, H: math.MaxInt})
		for sy := 0; sy < xtH; sy++ {
			for sx := 0; sx < xtW; sx++ {
				if !s.wrote(sx, sy) {
					t.Fatalf("%s: a fill of the whole range missed (%d,%d)", s.name, sx, sy)
				}
			}
		}
	}
}

func TestSaturatingArithmetic(t *testing.T) {
	const mx, mn = math.MaxInt, math.MinInt
	for _, c := range []struct{ a, b, want int }{
		{1, 2, 3},
		{mx, 1, mx},
		{mx, 0, mx},
		{mx - 1, 1, mx},
		{mn, -1, mn},
		{mn + 1, -1, mn},
		{mx, -1, mx - 1},
		{mn, 1, mn + 1},
		{-1, mn, mn},
		{-3, 3, 0},
	} {
		if got := satAdd(c.a, c.b); got != c.want {
			t.Errorf("satAdd(%d,%d) = %d, want %d", c.a, c.b, got, c.want)
		}
	}
	for _, c := range []struct{ a, b, want int }{
		{1, 2, -1},
		{mn, 1, mn},
		{mn + 1, 1, mn},
		{mx, -1, mx},
		{mx - 1, -1, mx},
		{0, mn, mx},
		{-1, mn, mx - 0},
		{mn, -1, mn + 1},
		{mx, 1, mx - 1},
		{mx, mx, 0},
	} {
		if got := satSub(c.a, c.b); got != c.want {
			t.Errorf("satSub(%d,%d) = %d, want %d", c.a, c.b, got, c.want)
		}
	}
	if clampLimit(mx) != clipLimit || clampLimit(mn) != -clipLimit || clampLimit(7) != 7 {
		t.Error("clampLimit")
	}
}

func TestIntersectDoesNotWrap(t *testing.T) {
	huge := Rect{X: 1, Y: 1, W: math.MaxInt, H: math.MaxInt}
	if got, want := intersect(huge, Rect{X: 0, Y: 0, W: 10, H: 10}), (Rect{X: 1, Y: 1, W: 9, H: 9}); got != want {
		t.Errorf("intersect = %+v, want %+v", got, want)
	}
	if got := intersect(Rect{X: math.MinInt, Y: 0, W: -1, H: 5}, Rect{W: 10, H: 5}); got != (Rect{}) {
		t.Errorf("negative width at MinInt intersected to %+v", got)
	}
	wide := Rect{X: math.MinInt, Y: math.MinInt, W: math.MaxInt, H: math.MaxInt}
	if got := intersect(wide, wide); got.W <= 0 || got.H <= 0 {
		t.Errorf("a wide rectangle with itself = %+v", got)
	}
}

func TestClipBoundsAliasingAndUnbalancedPops(t *testing.T) {
	for _, s := range xtSurfaces() {
		s.p.PopClip()
		s.p.PopTranslate()
		wantBounds(t, s.p, Rect{}, false)
		s.p.PushClip(Rect{X: 2, Y: 2, W: 5, H: 4})
		r, _ := s.p.ClipBounds()
		r.X, r.W = -100, 1000
		wantBounds(t, s.p, Rect{X: 2, Y: 2, W: 5, H: 4}, true)
		s.p.PushTranslate(3, 1)
		s.p.PushClip(Rect{X: 0, Y: 0, W: 3, H: 3})
		s.p.PopTranslate() // the translation popped before its clip
		xtMust(t, s)
		s.p.PopClip()
		s.p.PopClip()
		s.p.PopClip()
		xtMust(t, s)
	}
}
