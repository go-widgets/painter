package painter

import (
	"bytes"
	"math"
	"testing"
	"time"
)

// A thick rounded stroke whose radius and width are near the size of the surface
// walked the visible part of every corner box for every ring: rings x surface
// pixels (3 s on amd64 at 1920x1080). Only the arcs are walked now, so the cost
// follows the pixels of the arcs.
func TestStrokeRoundRectWalksTheArcsNotTheCornerBoxes(t *testing.T) {
	const w, h = 1920, 1080
	p := NewPixelPainter(make([]byte, w*h*4), w, h)
	walked := 0
	arcPixels = func(n int) { walked += n }
	defer func() { arcPixels = nil }()
	start := time.Now()
	p.StrokeRoundRect(Rect{X: -100, Y: -100, W: 2200, H: 1300}, 1000, RGBA{R: 1, G: 2, B: 3, A: 0xFF}, 900)
	took := time.Since(start)
	// The rings together cover at most 4 corner boxes once over, in layers of
	// about three pixels per row (more where the arc is flat): a generous bound.
	if limit := 40 * w * h; walked > limit {
		t.Errorf("walked %d pixels of arcs, more than %d (40 surfaces)", walked, limit)
	}
	if took > 2*time.Second {
		t.Errorf("took %v", took)
	}
}

// The case the review sized: a rectangle of a billion pixels, rings of two
// thousand, a radius of 400 million.
func TestStrokeRoundRectHugeRectangleIsBounded(t *testing.T) {
	p := NewPixelPainter(make([]byte, 64*64*4), 64, 64)
	walked := 0
	arcPixels = func(n int) { walked += n }
	defer func() { arcPixels = nil }()
	start := time.Now()
	p.StrokeRoundRect(Rect{W: 1e9, H: 1e9}, 400_000_000, RGBA{A: 0xFF}, 2000)
	if took := time.Since(start); took > time.Second {
		t.Errorf("took %v", took)
	}
	if walked > 1<<22 {
		t.Errorf("walked %d pixels", walked)
	}
}

// The arc band must hold every pixel the whole-box walk paints, for radii where
// the distances are floats (beyond 2^24) as well: compared with the walk of the
// whole box on a surface that sees one corner's neighbourhood.
func TestStrokeRoundRectBandHoldsEveryPixelOfLargeRadii(t *testing.T) {
	c := RGBA{R: 3, G: 90, B: 200, A: 0xFF}
	for _, rad := range []int{1 << 12, 1 << 20, 1<<24 + 5, 1 << 26, 1 << 28} {
		for _, off := range []int{-10, 0, 1, 7, 15} {
			// Surface 48x48 placed where the arc of the top-left corner crosses
			// it (the diagonal of the corner circle passes at about 0.29 rad
			// from the corner of the box).
			x0 := 20 - int(float64(rad)*(1-math.Sqrt2/2)) + off
			r := Rect{X: x0, Y: x0, W: 4 * rad, H: 4 * rad}
			got := NewPixelPainter(make([]byte, 48*48*4), 48, 48)
			want := NewPixelPainter(make([]byte, 48*48*4), 48, 48)
			got.StrokeRoundRect(r, rad, c, 1)
			// One ring, so the reference is the box walk of ring 0 on the 48x48
			// window only (not the whole box: it is a billion pixels).
			refCornerWindow(want, r, rad, c)
			if bytes.Equal(want.Buf, make([]byte, len(want.Buf))) {
				t.Fatalf("radius %d off %d: the window does not see the arc", rad, off)
			}
			if !bytes.Equal(got.Buf, want.Buf) {
				t.Errorf("radius %d off %d: the arc band lost pixels", rad, off)
			}
		}
	}
}

// refCornerWindow paints the top-left corner arc of the one-pixel ring r by
// walking every pixel of the window [0,48)^2 with the formula of the whole box.
func refCornerWindow(p *PixelPainter, r Rect, radius int, c RGBA) {
	rad := clampRadius(radius, r)
	cn := corners(r, rad)[0]
	rf := float64(rad)
	for y := max(cn.y0, 0); y < min(cn.y0+rad, 48); y++ {
		for x := max(cn.x0, 0); x < min(cn.x0+rad, 48); x++ {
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
	// the straight edges of the ring that fall in the window
	for x := max(r.X+rad, 0); x < min(r.X+r.W-rad, 48); x++ {
		p.PutPixel(x, r.Y, c)
	}
	for y := max(r.Y+rad, 0); y < min(r.Y+r.H-rad, 48); y++ {
		p.PutPixel(r.X, y, c)
	}
}
