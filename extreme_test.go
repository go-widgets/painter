package painter

import (
	"math"
	"testing"
	"time"
)

// A primitive's work is bounded by the surface, not by the rectangle it is
// given. Each case below used to run for as long as the rectangle was large or
// to panic on a wrapped product; every one must now return, quickly and without
// panicking, and an ordinary clipped result must not change.

func extremeSurface() (*PixelPainter, *CellPainter) {
	return NewPixelPainter(make([]byte, 13*9*4), 13, 9), NewCellPainter(13, 9)
}

// returns runs f and fails the test unless it returns, without panicking, well
// inside a generous deadline.
func returns(t *testing.T, name string, f func()) {
	t.Helper()
	done := make(chan any, 1)
	go func() {
		defer func() { done <- recover() }()
		f()
	}()
	select {
	case r := <-done:
		if r != nil {
			t.Errorf("%s: panicked: %v", name, r)
		}
	case <-time.After(5 * time.Second):
		t.Fatalf("%s: did not return: it walks the rectangle it was given, not its visible part", name)
	}
}

func TestPrimitivesReturnOnExtremeRectangles(t *testing.T) {
	ink := RGBA{R: 1, G: 2, B: 3, A: 0xFF}
	half := RGBA{R: 1, G: 2, B: 3, A: 0x80}
	mask := make([]byte, 20*16)
	for i := range mask {
		mask[i] = 255
	}
	img := make([]byte, 5*4*4)
	for i := range img {
		img[i] = 0xFF
	}
	huge := Rect{W: math.MaxInt, H: math.MaxInt}
	wide := Rect{X: -5, W: math.MaxInt, H: 3}
	tall := Rect{Y: -5, W: 3, H: math.MaxInt}
	far := Rect{X: math.MinInt / 2, Y: math.MinInt / 2, W: math.MaxInt, H: math.MaxInt}
	rects := map[string]Rect{"huge": huge, "wide": wide, "tall": tall, "far": far,
		"east": {X: math.MaxInt - 2, Y: math.MaxInt - 2, W: math.MaxInt, H: math.MaxInt}}
	for name, r := range rects {
		for _, c := range []RGBA{ink, half} {
			pp, cp := extremeSurface()
			returns(t, name+" pixel FillRect", func() { pp.FillRect(r, c) })
			returns(t, name+" pixel StrokeRect", func() { pp.StrokeRect(r, c, 1) })
			returns(t, name+" pixel StrokeRect thick", func() { pp.StrokeRect(r, c, math.MaxInt) })
			returns(t, name+" pixel FillRoundRect", func() { pp.FillRoundRect(r, 4, c) })
			returns(t, name+" pixel FillRoundRect huge radius", func() { pp.FillRoundRect(r, math.MaxInt, c) })
			returns(t, name+" pixel StrokeRoundRect", func() { pp.StrokeRoundRect(r, 4, c, 1) })
			returns(t, name+" pixel StrokeRoundRect thick", func() { pp.StrokeRoundRect(r, 4, c, math.MaxInt) })
			returns(t, name+" pixel DrawImage", func() { pp.DrawImage(r, img, 5, 4) })
			returns(t, name+" pixel DrawImage reduced", func() { pp.DrawImage(r, img, 5, 4) })
			returns(t, name+" pixel DrawMask", func() { pp.DrawMask(r, mask, 20, c) })
			returns(t, name+" cell FillRect", func() { cp.FillRect(r, c) })
			returns(t, name+" cell StrokeRect", func() { cp.StrokeRect(r, c, 1) })
			returns(t, name+" cell StrokeRoundRect", func() { cp.StrokeRoundRect(r, 3, c, 1) })
			returns(t, name+" cell DrawImage", func() { cp.DrawImage(r, img, 5, 4) })
			returns(t, name+" cell DrawMask", func() { cp.DrawMask(r, mask, 20, c) })
		}
	}
}

func TestSizeProductsDoNotWrap(t *testing.T) {
	ink := RGBA{R: 1, A: 0xFF}
	mask := make([]byte, 20*16)
	pp, cp := extremeSurface()
	r := Rect{W: 4, H: 4}
	// srcW*srcH*4 wraps to 0 for srcW = MaxInt/2+1, srcH = 4: the image is
	// claimed to fit in no bytes at all.
	returns(t, "pixel DrawImage product", func() { pp.DrawImage(r, nil, math.MaxInt/2+1, 4) })
	returns(t, "cell DrawImage product", func() { cp.DrawImage(r, nil, math.MaxInt/2+1, 4) })
	returns(t, "pixel DrawImage product 2", func() { pp.DrawImage(r, make([]byte, 16), 4, math.MaxInt/2+1) })
	// A stride of half the int range wraps row*stride to a small offset.
	returns(t, "pixel DrawMask stride", func() { pp.DrawMask(Rect{W: 2, H: 3}, mask, math.MaxInt/2, ink) })
	returns(t, "cell DrawMask stride", func() { cp.DrawMask(Rect{W: 2, H: 3}, mask, math.MaxInt/2, ink) })
	returns(t, "pixel DrawMask stride max", func() { pp.DrawMask(Rect{W: 2, H: 3}, mask, math.MaxInt, ink) })
	// A destination so tall that i*srcH wraps: it must sample the right row.
	returns(t, "pixel DrawImage far origin", func() {
		pp.DrawImage(Rect{Y: math.MinInt / 2, W: 13, H: math.MaxInt}, make([]byte, 5*4*4), 5, 4)
	})
}

// A destination far larger than the surface samples the source at the index the
// whole destination implies, not the one of its visible part.
func TestHugeDestinationSamplesTheRightColumn(t *testing.T) {
	k := 1 << 28
	img := []byte{255, 0, 0, 255, 0, 0, 255, 255} // red, blue
	pp, cp := extremeSurface()
	dst := Rect{X: -k, Y: 0, W: 2*k + 13, H: 9}
	pp.DrawImage(dst, img, 2, 1)
	cp.DrawImage(dst, img, 2, 1)
	for x := 0; x < 13; x++ {
		want := byte(255) // column 0 is red up to x = 6, column 1 is blue after
		if x > 6 {
			want = 0
		}
		if got := pp.Buf[x*4]; got != want {
			t.Errorf("pixel DrawImage x=%d: red %d, want %d", x, got, want)
		}
	}
}
