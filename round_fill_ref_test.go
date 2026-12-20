package painter

import (
	"bytes"
	"math"
	"math/bits"
	"testing"
)

// refFillRoundRect is FillRoundRect as it was before the corner test was
// hoisted out of the pixel loop: every pixel asks which corner box it is in.
func refFillRoundRect(p *PixelPainter, r Rect, radius int, c RGBA) {
	if r.W <= 0 || r.H <= 0 {
		return
	}
	rad := clampRadius(radius, r)
	if rad <= 0 {
		p.FillRect(r, c)
		return
	}
	rf := float64(rad)
	v := p.visible(r)
	e := cornerEdges(r, rad)
	for y := v.Y; y < v.Y+v.H; y++ {
		for x := v.X; x < v.X+v.W; x++ {
			cov := 1.0
			var cx, cy float64
			in := true
			left, right, top, bottom := x < e.l, x >= e.rt, y < e.t, y >= e.bt
			switch {
			case left && top:
				cx, cy = float64(e.l), float64(e.t)
			case right && top:
				cx, cy = float64(e.rt), float64(e.t)
			case left && bottom:
				cx, cy = float64(e.l), float64(e.bt)
			case right && bottom:
				cx, cy = float64(e.rt), float64(e.bt)
			default:
				in = false
			}
			if in {
				cov = cornerCoverage(cornerDist(x, y, cx, cy), rf)
			}
			if cov <= 0 {
				continue
			}
			col := c
			if cov < 1 {
				col.A = uint8(float64(c.A)*cov + 0.5)
			}
			p.PutPixel(x, y, col)
		}
	}
}

// TestFillRoundRectMatchesPerPixelCornerTest pins the row-hoisted corner test
// to the per-pixel one, on ordinary rectangles (every radius, partly off the
// surface) and on rectangles at the edge of the int range, where the edges
// saturate and the corner bands overlap.
func TestFillRoundRectMatchesPerPixelCornerTest(t *testing.T) {
	const w, h = 48, 40
	big := math.MaxInt
	mid := 1 << (bits.UintSize/2 + 8) // 2^40 on 64 bits, 2^24 on 32
	rects := []Rect{
		{X: 3, Y: 4, W: 30, H: 20}, {X: -5, Y: -7, W: 30, H: 20}, {X: 30, Y: 25, W: 40, H: 40},
		{X: 0, Y: 0, W: w, H: h}, {X: 10, Y: 10, W: 1, H: 1}, {X: 10, Y: 10, W: 2, H: 9},
		{X: big - 20, Y: big - 20, W: 100, H: 100}, {X: big - 30, Y: 5, W: 100, H: 12},
		{X: math.MinInt, Y: math.MinInt, W: big, H: big}, {X: -mid, Y: -mid, W: 2 * mid, H: 2 * mid},
	}
	for _, r := range rects {
		for _, rad := range []int{-1, 0, 1, 2, 3, 5, 9, 17, 1 << 30} {
			got := make([]byte, 4*w*h)
			want := make([]byte, 4*w*h)
			for i := range got {
				got[i], want[i] = byte(i*7), byte(i*7)
			}
			c := RGBA{R: 200, G: 90, B: 40, A: 180}
			NewPixelPainter(got, w, h).FillRoundRect(r, rad, c)
			refFillRoundRect(NewPixelPainter(want, w, h), r, rad, c)
			if !bytes.Equal(got, want) {
				t.Errorf("FillRoundRect(%+v, %d) differs from the per-pixel corner test", r, rad)
			}
		}
	}
}
