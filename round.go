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
	// Walked in SURFACE coordinates, as StrokeRect and FillRect do: r moved by the
	// translation once, exactly, and none left for the pixel writes. In the
	// caller's coordinates the right edge of a box at the top of the int range is
	// not representable and its last unit was dropped.
	r = shiftRect(p.off, r)
	saved := p.xlate
	p.xlate = xlate{}
	defer func() { p.xlate = saved }()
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

// StrokeRoundRect paints a rounded border of lineW pixels around r. The straight
// runs are crisp 1-px lines; the four corners are an anti-aliased quarter-ring.
func (p *PixelPainter) StrokeRoundRect(r Rect, radius int, c RGBA, lineW int) {
	if r.W <= 0 || r.H <= 0 {
		return
	}
	// lineW concentric rings, inward, each with one less radius so the corners
	// stay concentric rather than fanning out. Like StrokeRect, this used to be
	// discarded, so a caller asking for a thicker rounded border got a hairline.
	if lineW < 1 {
		lineW = 1
	}
	// Walked in SURFACE coordinates, as FillRoundRect and StrokeRect do: the sums
	// below (v.X+v.W, ...) cannot wrap there, and the last unit of a box at the top
	// of the int range is not lost to the caller-coordinate saturation.
	r = shiftRect(p.off, r)
	saved := p.xlate
	p.xlate = xlate{}
	p.strokeRoundRectSurface(r, radius, c, lineW)
	// Not deferred: a defer costs 13 ns on a 1.9 us thin border, and nothing
	// between the save and this line calls out of the package (the surface is the
	// painter's own buffer), so only an already refused index could panic here.
	p.xlate = saved
}

// strokeRoundRectSurface is StrokeRoundRect with r in surface coordinates and no
// translation left on p.
func (p *PixelPainter) strokeRoundRectSurface(r Rect, radius int, c RGBA, lineW int) {
	// Only what reaches the visible part is drawn, see StrokeRect. Nothing visible
	// makes the visible part the zero Rect.
	// A rectangle that shows nothing leaves no ring (lo > hi) and no arc.
	v := p.visible(r)
	lo, hi := ringSpan(r, v, lineW)
	// Ring i is the outline of r shrunk by i with the radius rad0-i, rad0 being the
	// radius clamped for r: the clamp of every ring is exactly rad0-i (the sides
	// shrink by 2i, the half-side by i). A ring whose radius is not above 0 is a
	// plain outline. The subtraction saturates: radius-i wrapped to a huge radius
	// near the int minimum.
	rad0 := clampRadius(radius, r)
	// The straight runs and the plain rings never meet the corner arcs, nor each
	// other, so their order does not matter; the arcs of different rings overlap
	// and are blended in ring order (outermost last, as always), per corner.
	for i := max(lo, 1); i <= hi; i++ {
		p.strokeRingStraights(shrinkRect(r, i), satSub(rad0, i), v, c)
	}
	p.strokeRingStraights(r, rad0, v, c)
	// A radius not above 0 has no arc: arcRings finds an empty corner box.
	// The visible rings of a corner arc are NOT those whose straight edges are
	// visible (the arc of an inner ring crosses the corner box of the outer ones),
	// they are those whose circle crosses the visible part of the corner box.
	// A small radius (the usual widget border) takes the whole corner box of
	// every ring: finding the visible rings and the band of each row costs more
	// than the few pixels they save. The bound on rings * box keeps that walk
	// small whatever the surface; larger corners go through the band.
	n := max(min(hi, rad0-1), 0) + 1
	if rad0 > 0 && n <= smallWalk/rad0/rad0 {
		ihi := min(hi, rad0-1)
		// Ring-major: the four corner boxes of a ring come from one call. The
		// corners never overlap, so only the order of the rings of ONE corner
		// matters, and it is kept (inner rings first, the outermost last).
		for i := 1; i <= ihi; i++ {
			cs := corners(shrinkRect(r, i), rad0-i)
			for k := range 4 {
				p.strokeRingArcWhole(cs[k], rad0-i, v, c)
			}
		}
		cs := corners(r, rad0)
		for k := range 4 {
			p.strokeRingArcWhole(cs[k], rad0, v, c)
		}
		return
	}
	for k := range 4 {
		ilo, ihi := arcRings(r, rad0, k, v)
		ihi = min(ihi, hi, rad0-1)
		for i := max(ilo, 1); i <= ihi; i++ {
			p.strokeRingArc(cornerAt(shrinkRect(r, i), rad0-i, k), rad0-i, k, v, c)
		}
		if ilo <= 0 {
			p.strokeRingArc(cornerAt(r, rad0, k), rad0, k, v, c)
		}
	}
}

// smallWalk bounds the whole-box walk of StrokeRoundRect: at most this many
// pixels in the corner boxes of all the rings of one corner (which also bounds
// the radius). The test divides, so a radius near the int range cannot wrap.
const smallWalk = 1 << 14

// shrinkRect is r shrunk by i on every side. ringSpan stops at the middle of r:
// the result is never empty.
func shrinkRect(r Rect, i int) Rect {
	return Rect{X: r.X + i, Y: r.Y + i, W: r.W - 2*i, H: r.H - 2*i}
}

// strokeRingStraights paints the plain outline of r when rad is not above 0, its
// straight runs between the corner arcs otherwise, cut to the visible part.
//
// v is the visible part of the OUTERMOST ring, which holds every inner one: a run
// is cut to it rather than to its own visible part (PutPixel drops what the
// surface or the clip refuse), which spares a visibility computation per ring.
// The zero Rect, when nothing shows, makes every run empty.
func (p *PixelPainter) strokeRingStraights(r Rect, rad int, v Rect, c RGBA) {
	if rad <= 0 {
		p.strokeOutline(r, c)
		return
	}
	right, bottom := satAdd(r.X, r.W-1), satAdd(r.Y, r.H-1)
	x0, x1 := clipRun(r.X+rad, r.W-2*rad, v.X, v.X+v.W)
	p.blendRow(x0, x1, r.Y, v, c)
	p.blendRow(x0, x1, bottom, v, c)
	y0, y1 := clipRun(r.Y+rad, r.H-2*rad, v.Y, v.Y+v.H)
	p.blendCol(y0, y1, r.X, v, c)
	p.blendCol(y0, y1, right, v, c)
}

// blendRow paints the pixels [x0, x1) of row y with c. The run is already cut to
// v, the visible part of the surface (inside it and its clip, and the zero Rect
// for an unusable painter); only the row is tested here, once, where PutPixel
// would test every pixel.
func (p *PixelPainter) blendRow(x0, x1, y int, v Rect, c RGBA) {
	if y < v.Y || y >= v.Y+v.H {
		return
	}
	off := (y*p.Width + x0) * 4
	for x := x0; x < x1; x++ {
		p.blendInto(off, c)
		off += 4
	}
}

// blendCol is blendRow for the pixels [y0, y1) of column x.
func (p *PixelPainter) blendCol(y0, y1, x int, v Rect, c RGBA) {
	if x < v.X || x >= v.X+v.W {
		return
	}
	stride := p.Width * 4
	off := (y0*p.Width + x) * 4
	for y := y0; y < y1; y++ {
		p.blendInto(off, c)
		off += stride
	}
}

// arcRings is the range [lo, hi] of the rings (see StrokeRoundRect) whose corner
// arc k can put a pixel in v. Every ring of r shares the corner circle centre, so
// ring i, of radius rad0-i, colours the pixels whose centre is at a distance in
// (rad0-i-1.5, rad0-i+0.5) from it: the range of distances found in v's part of
// the corner box gives the rings. The range is widened by one ring each way for
// the rounding of the square roots; a ring too many costs a row walk, a ring
// too few a wrong pixel. lo > hi means none.
func arcRings(r Rect, rad0, k int, v Rect) (lo, hi int) {
	cn := corners(r, rad0)[k]
	xa, xb := clipRun(cn.x0, rad0, v.X, v.X+v.W)
	ya, yb := clipRun(cn.y0, rad0, v.Y, v.Y+v.H)
	if xa >= xb || ya >= yb {
		return 1, 0
	}
	// Pixel centres are at x+0.5; the nearest and the farthest to the centre cx.
	dxMin, dxMax := span(float64(xa)+0.5-cn.cx, float64(xb-1)+0.5-cn.cx)
	dyMin, dyMax := span(float64(ya)+0.5-cn.cy, float64(yb-1)+0.5-cn.cy)
	dMin := math.Hypot(dxMin, dyMin)
	dMax := math.Hypot(dxMax, dyMax)
	// ring radius ri = rad0 - i lies in (dMin-0.5, dMax+1.5); keep a ring of slack,
	// proportional to the size for radii beyond what a float holds exactly, and
	// capped: the number of rings (and with it the work) must not grow with the
	// radius. A float cannot place a distance beyond 2^51 to half a pixel anyway.
	slack := 2 + min(math.Abs(dMax)*0x1p-46, ringSlackCap)
	riMin := clampF(math.Floor(dMin-0.5-slack), 0, rad0)
	riMax := clampF(math.Ceil(dMax+1.5+slack), 0, rad0)
	return rad0 - riMax, rad0 - riMin
}

// ringSlackCap is the most rings arcRings widens its range by, for the rounding
// of a huge distance.
const ringSlackCap = 32

// span is the smallest and the largest |v| for v in [a, b]. Both ends are on
// one side of zero: the pixels of a corner box lie wholly on one side of the
// centre of its circle.
func span(a, b float64) (nearest, farthest float64) {
	return math.Min(math.Abs(a), math.Abs(b)), math.Max(math.Abs(a), math.Abs(b))
}

// clampF is f as an int, held to [lo, hi]; f beyond them (or beyond the int
// range, which a float can name) is cut, not converted.
func clampF(f float64, lo, hi int) int {
	if f <= float64(lo) {
		return lo
	}
	if f >= float64(hi) {
		return hi
	}
	return int(f)
}

// bandMargin is the margin of a row's band, in pixels, for the rounding of the
// roots; bandMarginCap caps what is added to it for a huge radius.
//
// The cap is what keeps the work of an arc proportional to what is visible
// whatever the radius. It costs nothing a pixel can show up to a radius of
// 2^28 (where the rounding of the roots is 8 pixels at worst, on the flat part
// of the arc); beyond it, and beyond a distance of 2^51 where a float cannot
// place a pixel to half a pixel anyway, the position of the arc is the one the
// capped band gives, to within the cap.
const (
	bandMargin    = 3
	bandMarginCap = 8
)

// arcPixels, when set, is told how many pixels a row of an arc walks (a test
// seam: the walk is bounded by the arc, not by the size of the corner box).
var arcPixels func(n int)

// strokeRingArcWhole is the same arc for a small corner, every row walked whole:
// the square roots of the band cost more than the pixels they spare. It is a
// loop of its own, not a flag of strokeRingArc, so that the pixel loop of the
// usual widget border carries none of the band's set-up or per-row tests.
func (p *PixelPainter) strokeRingArcWhole(cn cornerBox, rad int, v Rect, c RGBA) {
	xa, xb := clipRun(cn.x0, rad, v.X, v.X+v.W)
	ya, yb := clipRun(cn.y0, rad, v.Y, v.Y+v.H)
	rf := float64(rad)
	count := arcPixels // read once, not per row
	for y := ya; y < yb; y++ {
		if count != nil {
			count(max(0, xb-xa))
		}
		fy := 2 * (float64(y) - cn.cy)
		for x := xa; x < xb; x++ {
			// The corner box of a small walk is at most smallWalk pixels, so every
			// pixel is within a few hundred of the centre: well inside cornerExact.
			d := nearCornerDist(2*(float64(x)-cn.cx), fy)
			// Ring coverage peaks at 1 on the radius and falls off either side;
			// never exceeds 1, so no upper clamp is needed.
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

// strokeRingArc paints the anti-aliased corner arc k of the ring of radius rad
// whose corner box is cn, cut to v. Each row of the corner box is walked only
// where the circle can colour it: dx = sqrt(R²-dy²) for the inner and the outer
// radius, with a margin for the rounding of the roots (relative to the radius:
// beyond 2^24 pixels the distance is itself a float). Every pixel of that band
// goes through the one formula of the whole box, so what is painted is what a
// walk of the whole box paints.
func (p *PixelPainter) strokeRingArc(cn cornerBox, rad, k int, v Rect, c RGBA) {
	xa0, xb0 := clipRun(cn.x0, rad, v.X, v.X+v.W)
	ya, yb := clipRun(cn.y0, rad, v.Y, v.Y+v.H)
	rf := float64(rad)
	inner, outer := rf-1.5, rf+0.5
	// The error of a square root of R²-dy² is at most e/sqrt (e the rounding of
	// the squares, R²·2^-50): it is the margin the band needs, large only where
	// the arc is flat. It is capped, so the work of a row never grows with the
	// radius: see bandMarginCap.
	errE := rf * rf * 0x1p-50
	yMargin := bandMargin + min(rf*0x1p-50, bandMarginCap)
	left := k&1 == 0
	count := arcPixels // read once, not per row
	mid := cn.cx - 0.5
	// Whether every pixel of the walk is within cornerExact of the centre, checked
	// at the far ends of the walk once, so the loop below needs no test per pixel.
	near := 2*max(math.Abs(float64(xa0)-cn.cx), math.Abs(float64(xb0-1)-cn.cx)) <= cornerExact &&
		2*max(math.Abs(float64(ya)-cn.cy), math.Abs(float64(yb-1)-cn.cy)) <= cornerExact
	for y := ya; y < yb; y++ {
		dy := float64(y) + 0.5 - cn.cy
		// Held at 0 against the rounding of two squares of a huge radius; the
		// per-pixel formula below decides what is painted either way.
		if math.Abs(dy) > outer+yMargin {
			continue // the circle does not reach this row
		}
		out := math.Max(0, outer*outer-dy*dy)
		in := 0.0
		if inner > 0 {
			in = math.Max(0, inner*inner-dy*dy)
		}
		so, si := math.Sqrt(out), math.Sqrt(in)
		lo := si - bandMargin - min(errE/(si+1), bandMarginCap)
		hi := so + bandMargin + min(errE/(so+1), bandMarginCap)
		if lo < 0 {
			lo = 0
		}
		var from, to float64
		if left {
			from, to = mid-hi, mid-lo
		} else {
			from, to = mid+lo, mid+hi
		}
		xa := max(xa0, clampF(math.Floor(from), xa0, xb0))
		xb := min(xb0, satAdd(clampF(math.Ceil(to), xa0, xb0), 1))
		if count != nil {
			count(max(0, xb-xa))
		}
		for x := xa; x < xb; x++ {
			var d float64
			if near {
				d = nearCornerDist(2*(float64(x)-cn.cx), 2*(float64(y)-cn.cy))
			} else {
				d = cornerDist(x, y, cn.cx, cn.cy)
			}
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
		return farCornerDist(fx, fy)
	}
	return nearCornerDist(fx, fy)
}

// nearCornerDist is cornerDist for the doubled offsets fx, fy of a pixel, both
// within cornerExact: the squares are taken in integers. Small enough to be
// inlined into a pixel loop, whose caller has checked the bound once.
func nearCornerDist(fx, fy float64) float64 {
	dx, dy := int64(fx)+1, int64(fy)+1 // 2·(x + 0.5 − cx)
	return math.Sqrt(float64(dx*dx+dy*dy)) / 2
}

// farCornerDist is cornerDist for offsets beyond cornerExact, kept out of line so
// that cornerDist itself stays small enough to be inlined into the pixel loops.
//
//go:noinline
func farCornerDist(fx, fy float64) float64 {
	return math.Sqrt((fx+1)*(fx+1)+(fy+1)*(fy+1)) / 2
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

// cornerAt is corners(r, rad)[k] alone: one box and one centre, not four.
func cornerAt(r Rect, rad, k int) cornerBox {
	e := cornerEdges(r, rad)
	cn := cornerBox{r.X, r.Y, float64(e.l), float64(e.t)}
	if k&1 != 0 {
		cn.x0, cn.cx = e.rt, float64(e.rt)
	}
	if k&2 != 0 {
		cn.y0, cn.cy = e.bt, float64(e.bt)
	}
	return cn
}

func min2(a, b int) int {
	if a < b {
		return a
	}
	return b
}
