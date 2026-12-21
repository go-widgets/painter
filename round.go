// Copyright (c) 2026 the go-widgets/painter authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package painter

import "math"

// FillRoundRect fills r with corners rounded to radius (in pixels), anti-
// aliasing the corner edge. radius is clamped to half the smaller side; a
// radius <= 0 degrades to a plain FillRect. Corner-edge pixels are plotted
// with fractional alpha, which PutPixel composites onto the destination -- so
// a rounded button/pill reads as a smooth macOS-style shape rather than a
// jagged one.
func (p *PixelPainter) FillRoundRect(r Rect, radius int, c RGBA) {
	if r.W <= 0 || r.H <= 0 {
		return
	}
	rad := clampRadius(radius, r)
	if rad <= 0 {
		p.FillRect(r, c)
		return
	}
	rf := float64(rad)
	// Only the visible part is walked: r may be far larger than the surface.
	v := p.visible(r)
	e := cornerEdges(r, rad)
	for y := v.Y; y < v.Y+v.H; y++ {
		// A row between the two corner bands is solid from end to end; in a
		// band only the pixels left of e.l or from e.rt on belong to a corner
		// circle, the run between them is solid too. (The top band wins over
		// the bottom one, the left corner over the right one, as they always
		// did where a saturated edge makes them overlap.)
		if y >= e.t && y < e.bt {
			for x := v.X; x < v.X+v.W; x++ {
				p.PutPixel(x, y, c)
			}
			continue
		}
		cy := float64(e.bt)
		if y < e.t {
			cy = float64(e.t)
		}
		for x := v.X; x < v.X+v.W; x++ {
			if x >= e.l && x < e.rt {
				p.PutPixel(x, y, c)
				continue
			}
			cx := float64(e.rt)
			if x < e.l {
				cx = float64(e.l)
			}
			cov := cornerCoverage(cornerDist(x, y, cx, cy), rf)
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

// StrokeRoundRect paints a 1-pixel rounded border around r. The straight runs
// are crisp 1-px lines; the four corners are an anti-aliased quarter-ring.
func (p *PixelPainter) StrokeRoundRect(r Rect, radius int, c RGBA, lineW int) {
	if r.W <= 0 || r.H <= 0 {
		return
	}
	// (Nothing visible makes the visible part the zero Rect, for which ringSpan
	// returns no ring: the outline below then paints nothing.)
	// lineW concentric rings, inward, each with one less radius so the corners
	// stay concentric rather than fanning out. Like StrokeRect, this used to be
	// discarded, so a caller asking for a thicker rounded border got a hairline.
	if lineW < 1 {
		lineW = 1
	}
	// Only the rings that reach the visible part are drawn, see StrokeRect.
	v := p.visible(r)
	lo, hi := ringSpan(r, v, lineW)
	for i := max(lo, 1); i <= hi; i++ {
		// ringSpan stops at the middle of the rect: the ring is never empty.
		p.strokeRoundOutline(Rect{X: r.X + i, Y: r.Y + i, W: r.W - 2*i, H: r.H - 2*i}, radius-i, c)
	}
	p.strokeRoundOutline(r, radius, c)
}

// strokeRoundOutline paints the one-pixel rounded outline of r. It walks the
// visible part of each edge and corner, not the whole of them.
func (p *PixelPainter) strokeRoundOutline(r Rect, radius int, c RGBA) {
	rad := clampRadius(radius, r)
	if rad <= 0 {
		p.strokeOutline(r, c)
		return
	}
	v := p.visible(r) // the zero Rect when nothing shows: every run below is then empty
	right, bottom := satAdd(r.X, r.W-1), satAdd(r.Y, r.H-1)
	// Straight edges (between the corner arcs).
	x0, x1 := clipRun(r.X+rad, r.W-2*rad, v.X, v.X+v.W)
	for x := x0; x < x1; x++ {
		p.PutPixel(x, r.Y, c)
		p.PutPixel(x, bottom, c)
	}
	y0, y1 := clipRun(r.Y+rad, r.H-2*rad, v.Y, v.Y+v.H)
	for y := y0; y < y1; y++ {
		p.PutPixel(r.X, y, c)
		p.PutPixel(right, y, c)
	}
	// Anti-aliased corner arcs: plot pixels within ~1px of the radius ring.
	rf := float64(rad)
	for _, cn := range corners(r, rad) {
		ya, yb := clipRun(cn.y0, rad, v.Y, v.Y+v.H)
		xa, xb := clipRun(cn.x0, rad, v.X, v.X+v.W)
		for y := ya; y < yb; y++ {
			for x := xa; x < xb; x++ {
				d := cornerDist(x, y, cn.cx, cn.cy)
				// Ring coverage peaks at 1 on the radius and falls off either
				// side; never exceeds 1, so no upper clamp is needed.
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

// clampRadius caps radius at half the smaller side of r.
func clampRadius(radius int, r Rect) int {
	if m := min2(r.W, r.H) / 2; radius > m {
		return m
	}
	return radius
}

// cornerCoverage is the anti-aliased inside-coverage (0..1) of a pixel at
// distance d from its corner circle's centre.
func cornerCoverage(d, rf float64) float64 {
	cov := rf + 0.5 - d
	if cov < 0 {
		return 0
	}
	if cov > 1 {
		return 1
	}
	return cov
}

// cornerDist is the distance from the centre of pixel (x, y) to the corner
// circle's centre (cx, cy), an integer point. The offsets are half-integers, so
// 4·D, four times the squared distance, is an exact integer: it is computed in
// integers, and math.Sqrt (correctly rounded, IEEE 754) gives the f64 nearest
// the true distance; the division by two is exact. math.Hypot promises no
// such rounding, and a GPU kernel can reproduce this definition exactly
// (gpu2d's Coverage is the same function), which it cannot reproduce Hypot.
func cornerDist(x, y int, cx, cy float64) float64 {
	fx, fy := 2*(float64(x)-cx), 2*(float64(y)-cy)
	if math.Abs(fx) > cornerExact || math.Abs(fy) > cornerExact {
		// A corner circle this large (a radius of a billion pixels) is no pixel
		// grid's: the integer products below would wrap, so the distance is
		// taken in floating point, which is as exact as such a radius can mean.
		return math.Sqrt((fx+1)*(fx+1)+(fy+1)*(fy+1)) / 2
	}
	dx, dy := int64(fx)+1, int64(fy)+1 // 2·(x + 0.5 − cx)
	return math.Sqrt(float64(dx*dx+dy*dy)) / 2
}

// cornerExact is the largest 2·|offset| for which cornerDist squares in integers:
// its square, twice, stays far below 2^63 (and below 2^53, so it is exact in a
// float64 too).
const cornerExact = 1 << 24

// edges are the four lines where r's corner circles start: the left and top
// ones are x+rad and y+rad, the right and bottom ones x+w-rad and y+h-rad. They
// are computed once per rectangle, saturating (a rectangle may reach past the int
// range, and a wrapped edge would put a corner in the middle of the fill), not
// once per pixel.
type edges struct{ l, rt, t, bt int }

func cornerEdges(r Rect, rad int) edges {
	return edges{
		l: satAdd(r.X, rad), rt: satSub(satAdd(r.X, r.W), rad),
		t: satAdd(r.Y, rad), bt: satSub(satAdd(r.Y, r.H), rad),
	}
}

type cornerBox struct {
	x0, y0 int
	cx, cy float64
}

// corners returns the four rad×rad corner boxes + their circle centres.
func corners(r Rect, rad int) [4]cornerBox {
	e := cornerEdges(r, rad)
	return [4]cornerBox{
		{r.X, r.Y, float64(e.l), float64(e.t)},
		{e.rt, r.Y, float64(e.rt), float64(e.t)},
		{r.X, e.bt, float64(e.l), float64(e.bt)},
		{e.rt, e.bt, float64(e.rt), float64(e.bt)},
	}
}

func min2(a, b int) int {
	if a < b {
		return a
	}
	return b
}
