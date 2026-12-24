package painter

import (
	"bytes"
	"math"
	"math/rand"
	"testing"
)

// refStrokeRoundRect is StrokeRoundRect as it was before the rings were cut to
// the visible part: every ring, every pixel of every corner box, through
// PutPixel (which applies the clip, the translation and the surface). It is the
// oracle: only ordinary rectangles are given to it, its cost follows their size.
func refStrokeRoundRect(p *PixelPainter, r Rect, radius int, c RGBA, lineW int) {
	if r.W <= 0 || r.H <= 0 {
		return
	}
	if lineW < 1 {
		lineW = 1
	}
	for i := 1; i < lineW; i++ {
		in := Rect{X: r.X + i, Y: r.Y + i, W: r.W - 2*i, H: r.H - 2*i}
		if in.W <= 0 || in.H <= 0 {
			break
		}
		refStrokeRoundOutline(p, in, radius-i, c)
	}
	refStrokeRoundOutline(p, r, radius, c)
}

func refStrokeRoundOutline(p *PixelPainter, r Rect, radius int, c RGBA) {
	rad := clampRadius(radius, r)
	if rad <= 0 {
		p.strokeOutline(r, c)
		return
	}
	for x := r.X + rad; x < r.X+r.W-rad; x++ {
		p.PutPixel(x, r.Y, c)
		p.PutPixel(x, r.Y+r.H-1, c)
	}
	for y := r.Y + rad; y < r.Y+r.H-rad; y++ {
		p.PutPixel(r.X, y, c)
		p.PutPixel(r.X+r.W-1, y, c)
	}
	rf := float64(rad)
	for _, cn := range corners(r, rad) {
		for y := cn.y0; y < cn.y0+rad; y++ {
			for x := cn.x0; x < cn.x0+rad; x++ {
				d := cornerDist(x, y, cn.cx, cn.cy)
				cov := 1 - math.Abs(d-(rf-0.5))
				if cov <= 0 {
					continue
				}
				col := c
				col.A = uint8(float64(c.A)*cov + 0.5)
				p.PutPixel(x, y, col)
			}
		}
	}
}

// strokeRoundCase draws one stroke through the painter and through the oracle on
// a w x h surface, under an optional clip and translation, and reports whether
// the surfaces agree.
func strokeRoundCase(w, h int, clip *Rect, dx, dy int, r Rect, radius int, c RGBA, lineW int) bool {
	got := NewPixelPainter(make([]byte, w*h*4), w, h)
	want := NewPixelPainter(make([]byte, w*h*4), w, h)
	for _, p := range []*PixelPainter{got, want} {
		p.PushTranslate(dx, dy)
		if clip != nil {
			p.PushClip(*clip)
		}
	}
	got.StrokeRoundRect(r, radius, c, lineW)
	refStrokeRoundRect(want, r, radius, c, lineW)
	return bytes.Equal(got.Buf, want.Buf)
}

// The two reproducers of the review: a ring whose own corner ARC crosses the
// visible part although the ring's straight edges are all outside it.
func TestStrokeRoundRectArcOfAnOuterRingReachesTheVisiblePart(t *testing.T) {
	c := RGBA{R: 200, G: 40, B: 90, A: 0xFF}
	if !strokeRoundCase(20, 20, nil, 0, 0, Rect{X: -15, Y: -15, W: 100, H: 100}, 40, c, 10) {
		t.Error("no clip: a thick stroke of a rectangle whose corner is just off the surface differs from the ring loop")
	}
	if !strokeRoundCase(20, 20, &Rect{X: 10, Y: 10, W: 10, H: 10}, 0, 0, Rect{W: 100, H: 100}, 40, c, 10) {
		t.Error("clip: a thick stroke whose corner arcs cross the clip differs from the ring loop")
	}
}

// The sweep the review ran: interior clips, radius up to 60, lineW up to 14, a
// translation now and then. Every one of them must equal the ring loop.
func TestStrokeRoundRectMatchesTheRingLoopOnRandomCases(t *testing.T) {
	rng := rand.New(rand.NewSource(20260221))
	c := RGBA{R: 7, G: 120, B: 250, A: 0xC0}
	for n := 0; n < 20000; n++ {
		w, h := 12+rng.Intn(20), 12+rng.Intn(20)
		r := Rect{X: rng.Intn(61) - 30, Y: rng.Intn(61) - 30, W: 1 + rng.Intn(110), H: 1 + rng.Intn(110)}
		var clip *Rect
		if rng.Intn(3) > 0 {
			clip = &Rect{X: rng.Intn(w), Y: rng.Intn(h), W: 1 + rng.Intn(w), H: 1 + rng.Intn(h)}
		}
		dx, dy := 0, 0
		if rng.Intn(3) == 0 {
			dx, dy = rng.Intn(41)-20, rng.Intn(41)-20
		}
		radius, lineW := rng.Intn(75)-8, rng.Intn(15)
		if c.A = uint8(rng.Intn(2)) * 0x40; c.A == 0 {
			c.A = 0xFF
		}
		if !strokeRoundCase(w, h, clip, dx, dy, r, radius, c, lineW) {
			t.Fatalf("surface %dx%d clip %v shift %d,%d: StrokeRoundRect(%+v, %d, lineW %d) differs from the ring loop", w, h, clip, dx, dy, r, radius, lineW)
		}
	}
}

func FuzzStrokeRoundRectVsRingLoop(f *testing.F) {
	f.Add(-15, -15, 100, 100, 40, 10, 0, 0, 20, 20, 0)
	f.Add(0, 0, 100, 100, 40, 10, 10, 10, 10, 10, 1)
	f.Add(3, 4, 30, 25, 9, 4, 5, 5, 8, 8, 1)
	f.Fuzz(func(t *testing.T, x, y, w, h, radius, lineW, cx, cy, cw, ch, useClip int) {
		cut := func(v, m int) int { return v % m }
		r := Rect{X: cut(x, 80), Y: cut(y, 80), W: 1 + cut(w, 160)&127, H: 1 + cut(h, 160)&127}
		var clip *Rect
		if useClip&1 == 1 {
			clip = &Rect{X: cut(cx, 40), Y: cut(cy, 40), W: cut(cw, 40), H: cut(ch, 40)}
		}
		if !strokeRoundCase(28, 24, clip, 0, 0, r, cut(radius, 90), RGBA{R: 1, G: 2, B: 3, A: 0xB0}, cut(lineW, 30)) {
			t.Fatalf("StrokeRoundRect(%+v, %d, %d) clip %v differs from the ring loop", r, radius, lineW, clip)
		}
	})
}

// radius-i wrapped for a radius near MinInt, turning the inner rings of a
// negative-radius stroke into huge-radius (clamped, so round) ones.
func TestStrokeRoundRectRadiusNearMinIntDrawsLikeRadiusZero(t *testing.T) {
	ink := RGBA{R: 9, A: 0xFF}
	for _, radius := range []int{math.MinInt, math.MinInt + 1, math.MinInt + 2, math.MinInt + 7} {
		a := NewPixelPainter(make([]byte, 40*40*4), 40, 40)
		b := NewPixelPainter(make([]byte, 40*40*4), 40, 40)
		a.StrokeRoundRect(Rect{X: 2, Y: 2, W: 30, H: 30}, radius, ink, 3)
		b.StrokeRoundRect(Rect{X: 2, Y: 2, W: 30, H: 30}, 0, ink, 3)
		if !bytes.Equal(a.Buf, b.Buf) {
			t.Errorf("radius %d does not draw like radius 0", radius)
		}
	}
}
