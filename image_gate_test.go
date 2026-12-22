// Copyright (c) 2026 the go-widgets/painter authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package painter

import "testing"

// The range test of DrawImage and of scaleStart only chooses plain arithmetic over
// the hardened one, so it cannot change a pixel; a counter on the hardened side is
// what pins it, on both sides of every boundary.
func TestDrawImageRangeGate(t *testing.T) {
	const L = smallDim
	// a picture w x h of opaque pixels
	pic := func(w, h int) []byte {
		b := make([]byte, w*h*4)
		for i := range b {
			b[i] = 0xFF
		}
		return b
	}
	for _, c := range []struct {
		name       string
		pw, ph     int // painter size
		dst        Rect
		srcW, srcH int
		clip       Rect
		wide       bool
		clipped    bool
	}{
		{name: "ordinary", pw: 8, ph: 8, dst: Rect{W: 4, H: 4}, srcW: 4, srcH: 4},
		{name: "x highest", pw: 8, ph: 1, dst: Rect{X: L - 1, W: 1, H: 1}, srcW: 1, srcH: 1},
		{name: "x at limit", pw: 8, ph: 1, dst: Rect{X: L, W: 1, H: 1}, srcW: 1, srcH: 1, wide: true},
		{name: "x lowest", pw: 8, ph: 1, dst: Rect{X: -L, W: 1, H: 1}, srcW: 1, srcH: 1},
		{name: "x below lowest", pw: 8, ph: 1, dst: Rect{X: -L - 1, W: 1, H: 1}, srcW: 1, srcH: 1, wide: true},
		{name: "y highest", pw: 8, ph: 1, dst: Rect{Y: L - 1, W: 1, H: 1}, srcW: 1, srcH: 1},
		{name: "y at limit", pw: 8, ph: 1, dst: Rect{Y: L, W: 1, H: 1}, srcW: 1, srcH: 1, wide: true},
		{name: "y lowest", pw: 8, ph: 1, dst: Rect{Y: -L, W: 1, H: 1}, srcW: 1, srcH: 1},
		{name: "y below lowest", pw: 8, ph: 1, dst: Rect{Y: -L - 1, W: 1, H: 1}, srcW: 1, srcH: 1, wide: true},
		{name: "dst w widest", pw: 8, ph: 1, dst: Rect{W: L - 1, H: 1}, srcW: 1, srcH: 1},
		{name: "dst w at limit", pw: 8, ph: 1, dst: Rect{W: L, H: 1}, srcW: 1, srcH: 1, wide: true},
		{name: "dst h tallest", pw: 1, ph: 8, dst: Rect{W: 1, H: L - 1}, srcW: 1, srcH: 1},
		{name: "dst h at limit", pw: 1, ph: 8, dst: Rect{W: 1, H: L}, srcW: 1, srcH: 1, wide: true},
		{name: "src w widest", pw: L - 1, ph: 1, dst: Rect{W: L - 1, H: 1}, srcW: L - 1, srcH: 1},
		{name: "src w at limit", pw: L, ph: 1, dst: Rect{W: L, H: 1}, srcW: L, srcH: 1, wide: true},
		{name: "src h tallest", pw: 1, ph: L - 1, dst: Rect{W: 1, H: L - 1}, srcW: 1, srcH: L - 1},
		{name: "src h at limit", pw: 1, ph: L, dst: Rect{W: 1, H: L}, srcW: 1, srcH: L, wide: true},
		{name: "surface w widest", pw: L - 1, ph: 1, dst: Rect{W: 1, H: 1}, srcW: 1, srcH: 1},
		{name: "surface w at limit", pw: L, ph: 1, dst: Rect{W: 1, H: 1}, srcW: 1, srcH: 1, wide: true},
		{name: "surface h tallest", pw: 1, ph: L - 1, dst: Rect{W: 1, H: 1}, srcW: 1, srcH: 1},
		{name: "surface h at limit", pw: 1, ph: L, dst: Rect{W: 1, H: 1}, srcW: 1, srcH: 1, wide: true},
		{name: "clip x highest", pw: 8, ph: 8, dst: Rect{W: 2, H: 2}, srcW: 2, srcH: 2, clipped: true, clip: Rect{X: L - 1, W: 1, H: 1}},
		{name: "clip x at limit", pw: 8, ph: 8, dst: Rect{W: 2, H: 2}, srcW: 2, srcH: 2, clipped: true, clip: Rect{X: L, W: 1, H: 1}, wide: true},
		{name: "clip y highest", pw: 8, ph: 8, dst: Rect{W: 2, H: 2}, srcW: 2, srcH: 2, clipped: true, clip: Rect{Y: L - 1, W: 1, H: 1}},
		{name: "clip y at limit", pw: 8, ph: 8, dst: Rect{W: 2, H: 2}, srcW: 2, srcH: 2, clipped: true, clip: Rect{Y: L, W: 1, H: 1}, wide: true},
		{name: "clip x lowest", pw: 8, ph: 8, dst: Rect{W: 2, H: 2}, srcW: 2, srcH: 2, clipped: true, clip: Rect{X: -L, W: 1, H: 1}},
		{name: "clip x below lowest", pw: 8, ph: 8, dst: Rect{W: 2, H: 2}, srcW: 2, srcH: 2, clipped: true, clip: Rect{X: -L - 1, W: 1, H: 1}, wide: true},
		{name: "clip y lowest", pw: 8, ph: 8, dst: Rect{W: 2, H: 2}, srcW: 2, srcH: 2, clipped: true, clip: Rect{Y: -L, W: 1, H: 1}},
		{name: "clip y below lowest", pw: 8, ph: 8, dst: Rect{W: 2, H: 2}, srcW: 2, srcH: 2, clipped: true, clip: Rect{Y: -L - 1, W: 1, H: 1}, wide: true},
		{name: "clip w widest", pw: 8, ph: 8, dst: Rect{W: 2, H: 2}, srcW: 2, srcH: 2, clipped: true, clip: Rect{W: L - 1, H: 1}},
		{name: "clip w at limit", pw: 8, ph: 8, dst: Rect{W: 2, H: 2}, srcW: 2, srcH: 2, clipped: true, clip: Rect{W: L, H: 1}, wide: true},
		{name: "clip h tallest", pw: 8, ph: 8, dst: Rect{W: 2, H: 2}, srcW: 2, srcH: 2, clipped: true, clip: Rect{W: 1, H: L - 1}},
		{name: "clip h at limit", pw: 8, ph: 8, dst: Rect{W: 2, H: 2}, srcW: 2, srcH: 2, clipped: true, clip: Rect{W: 1, H: L}, wide: true},
	} {
		p := newPix(c.pw, c.ph)
		if c.clipped {
			p.clip = []Rect{c.clip}
		}
		wide := 0
		imageWideHook = func() { wide++ }
		func() {
			defer func() {
				if r := recover(); r != nil {
					t.Errorf("%s: the call failed instead of refusing: %v", c.name, r)
				}
			}()
			p.DrawImage(c.dst, pic(c.srcW, c.srcH), c.srcW, c.srcH)
		}()
		imageWideHook = nil
		if want := b2i(c.wide); wide != want {
			t.Errorf("%s: hardened path taken %d times, want %d", c.name, wide, want)
		}
	}
}

// A translated painter takes the hardened path (its shift is exact in wide
// arithmetic) and draws where the translation says.
func TestDrawImageTranslatedTakesTheHardenedPath(t *testing.T) {
	p := newPix(8, 8)
	p.PushTranslate(2, 3)
	wide := 0
	imageWideHook = func() { wide++ }
	defer func() { imageWideHook = nil }()
	p.DrawImage(Rect{W: 1, H: 1}, []byte{1, 2, 3, 255}, 1, 1)
	if wide != 1 {
		t.Fatalf("hardened path taken %d times, want 1", wide)
	}
	if !lit(p, 2, 3) {
		t.Fatal("the picture is not at the translated position")
	}
}

// The two icon shapes go from DrawImage to their loops without passing through
// drawImageRoute, whose dispatch is the same: a counter on drawImageRoute pins
// the shortcut, since it changes no pixel.
func TestDrawImageIconShapesSkipTheRoute(t *testing.T) {
	pic := func(w, h int) []byte {
		b := make([]byte, w*h*4)
		for i := range b {
			b[i] = 0xFF
		}
		return b
	}
	for _, c := range []struct {
		name       string
		dst        Rect
		srcW, srcH int
		swap       bool
		clip       Rect
		clipped    bool
		route      int
	}{
		{name: "1:1", dst: Rect{W: 4, H: 4}, srcW: 4, srcH: 4},
		{name: "1:1 shifted", dst: Rect{X: 2, W: 4, H: 4}, srcW: 4, srcH: 4},
		{name: "1:1 clipped in x", dst: Rect{W: 4, H: 4}, srcW: 4, srcH: 4, clipped: true, clip: Rect{X: 1, W: 2, H: 4}},
		{name: "1:1 wide", dst: Rect{W: 12, H: 2}, srcW: 12, srcH: 2},
		{name: "1:1 wide clipped left", dst: Rect{W: 12, H: 2}, srcW: 12, srcH: 2, clipped: true, clip: Rect{X: 1, W: 11, H: 2}, route: 1},
		{name: "1:1 wide clipped right", dst: Rect{W: 12, H: 2}, srcW: 12, srcH: 2, clipped: true, clip: Rect{W: 11, H: 2}, route: 1},
		{name: "enlarged, as wide as the limit", dst: Rect{W: 8, H: 8}, srcW: 4, srcH: 4},
		{name: "enlarged, one over the limit", dst: Rect{W: 9, H: 8}, srcW: 4, srcH: 4, route: 1},
		{name: "enlarged in height only", dst: Rect{W: 4, H: 8}, srcW: 4, srcH: 4},
		{name: "1:1 swapped", dst: Rect{W: 4, H: 4}, srcW: 4, srcH: 4, swap: true, route: 1},
		{name: "reduced in x", dst: Rect{W: 3, H: 4}, srcW: 4, srcH: 4, route: 1},
		{name: "reduced in y", dst: Rect{W: 4, H: 3}, srcW: 4, srcH: 4, route: 1},
	} {
		p := newPix(16, 16)
		p.swap = c.swap
		if c.clipped {
			p.clip = []Rect{c.clip}
		}
		routed := 0
		imageRouteHook = func() { routed++ }
		p.DrawImage(c.dst, pic(c.srcW, c.srcH), c.srcW, c.srcH)
		imageRouteHook = nil
		if routed != c.route {
			t.Errorf("%s: drawImageRoute ran %d times, want %d", c.name, routed, c.route)
		}
	}
}

// A translated painter reaches the route through drawImageHard; the same two
// shapes must still skip the general enlarged loop there, and a shape beside
// them must not.
func TestDrawImageHardPathKeepsTheIconShapes(t *testing.T) {
	for _, c := range []struct {
		name       string
		dst        Rect
		srcW, srcH int
		clip       Rect
		enlarged   int
	}{
		{name: "1:1", dst: Rect{W: 4, H: 4}, srcW: 4, srcH: 4},
		{name: "1:1 wide", dst: Rect{W: 12, H: 2}, srcW: 12, srcH: 2},
		{name: "1:1 wide clipped", dst: Rect{W: 12, H: 2}, srcW: 12, srcH: 2, clip: Rect{X: 1, W: 11, H: 2}, enlarged: 1},
		{name: "4 to 8", dst: Rect{W: 8, H: 8}, srcW: 4, srcH: 4},
		{name: "4 to 9", dst: Rect{W: 9, H: 8}, srcW: 4, srcH: 4, enlarged: 1},
	} {
		p := newPix(16, 16)
		p.PushTranslate(1, 1)
		if c.clip != (Rect{}) {
			p.PushClip(c.clip)
		}
		n := 0
		imageEnlargedHook = func() { n++ }
		src := make([]byte, c.srcW*c.srcH*4)
		p.DrawImage(c.dst, src, c.srcW, c.srcH)
		imageEnlargedHook = nil
		if n != c.enlarged {
			t.Errorf("%s: drawImageEnlarged ran %d times, want %d", c.name, n, c.enlarged)
		}
	}
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

// An image drawn on a painter whose buffer is short, or from a source that is,
// is refused on both sides of the range test.
func TestDrawImageRefusalOnBothPaths(t *testing.T) {
	for _, w := range []int{4, smallDim} {
		p := newPix(w, 1)
		p.Buf = p.Buf[:len(p.Buf)-4] // one pixel short of Width x Height
		DrawOne := func(src []byte) {
			p.DrawImage(Rect{W: 1, H: 1}, src, 1, 1)
		}
		DrawOne([]byte{9, 9, 9, 255})
		for i, b := range p.Buf {
			if b != 0 {
				t.Fatalf("width %d: an inconsistent painter drew (byte %d)", w, i)
			}
		}
		q := newPix(w, 1)
		DrawOne = func(src []byte) { q.DrawImage(Rect{W: 1, H: 1}, src, 1, 1) }
		DrawOne([]byte{9, 9, 9})
		for i, b := range q.Buf {
			if b != 0 {
				t.Fatalf("width %d: a short source drew (byte %d)", w, i)
			}
		}
		DrawOne([]byte{9, 9, 9, 255})
		if q.Buf[0] != 9 {
			t.Fatalf("width %d: the picture was not drawn", w)
		}
	}
}

// A degenerate size, and a picture wholly outside the surface or its clip, draw
// nothing and do not fail: the test asserts it, a panic included, so that the
// guard is held by an assertion and not by what happens after it is gone.
func TestDrawImageDegenerateAndEmptyAreRefused(t *testing.T) {
	px := []byte{9, 9, 9, 255, 9, 9, 9, 255, 9, 9, 9, 255, 9, 9, 9, 255}
	cases := []struct {
		name string
		clip bool
		dst  Rect
		w, h int
	}{
		{"srcW zero", false, Rect{W: 2, H: 2}, 0, 2},
		{"srcH zero", false, Rect{W: 2, H: 2}, 2, 0},
		{"srcW negative", false, Rect{W: 2, H: 2}, -2, 2},
		{"srcH negative", false, Rect{W: 2, H: 2}, 2, -2},
		{"dst.W zero", false, Rect{W: 0, H: 2}, 2, 2},
		{"dst.H zero", false, Rect{W: 2, H: 0}, 2, 2},
		{"dst.W negative", false, Rect{W: -2, H: 2}, 2, 2},
		{"dst.H negative", false, Rect{W: 2, H: -2}, 2, 2},
		{"right of the surface", false, Rect{X: 8, W: 2, H: 2}, 2, 2},
		{"below the surface", false, Rect{Y: 8, W: 2, H: 2}, 2, 2},
		{"left of the surface", false, Rect{X: -2, W: 2, H: 2}, 2, 2},
		{"above the surface", false, Rect{Y: -2, W: 2, H: 2}, 2, 2},
		{"shrunk, right of the surface", false, Rect{X: 8, W: 1, H: 1}, 2, 2},
		{"shrunk, outside the clip", true, Rect{X: 6, Y: 6, W: 1, H: 1}, 2, 2},
		{"enlarged, below the surface", false, Rect{Y: 8, W: 3, H: 3}, 2, 2},
		{"enlarged, outside the clip", true, Rect{X: 5, Y: 5, W: 3, H: 3}, 2, 2},
		{"wide enlarged, outside the clip", true, Rect{X: 5, Y: 5, W: 40, H: 3}, 2, 2},
		{"outside the clip", true, Rect{X: 5, Y: 5, W: 2, H: 2}, 2, 2},
		{"left of the clip", true, Rect{X: 0, Y: 5, W: 2, H: 2}, 2, 2},
		{"above the clip", true, Rect{X: 5, Y: 0, W: 2, H: 2}, 2, 2},
	}
	for _, c := range cases {
		p := newPix(8, 8)
		if c.clip {
			p.PushClip(Rect{X: 3, Y: 3, W: 2, H: 2})
		}
		func() {
			defer func() {
				if r := recover(); r != nil {
					t.Errorf("%s: the call failed instead of refusing: %v", c.name, r)
				}
			}()
			p.DrawImage(c.dst, px, c.w, c.h)
		}()
		for i, b := range p.Buf {
			if b != 0 {
				t.Fatalf("%s: drew (byte %d)", c.name, i)
			}
		}
	}
}

func TestScaleStartRangeGate(t *testing.T) {
	big := 0
	scaleStartBigHook = func() { big++ }
	defer func() { scaleStartBigHook = nil }()
	const L = smallDim
	for _, c := range []struct {
		i, n, d int
		big     bool
	}{
		{5, 7, 11, false},
		{L - 1, L - 1, L - 1, false},
		{L, 3, 5, true},
		{3, L, 5, true},
		{3, 5, L, true},
		{-1, 3, 5, true},
		{3, -1, 5, true},
	} {
		big = 0
		q, rem := scaleStart(c.i, c.n, c.d)
		if (big == 1) != c.big || big > 1 {
			t.Errorf("scaleStart%v: hardened path taken %d times, want %v", c, big, c.big)
		}
		if c.i >= 0 && c.n >= 0 && c.d > 0 && c.i < L*4 {
			if q != c.i*c.n/c.d || rem != c.i*c.n-q*c.d {
				t.Errorf("scaleStart%v = %d, %d", c, q, rem)
			}
		}
	}
}
