// Copyright (c) 2026 the go-widgets/painter authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package painter

import "math/bits"

// This file holds the arithmetic that keeps a primitive's work proportional to
// what it can show. A caller may hand any primitive a rectangle of any size at
// any position (a scroll extent, a layout that overflowed, a hostile value);
// the surface is a few thousand units wide whatever the rectangle says. A loop
// that walks the rectangle it was given instead of its visible part runs for as
// long as the rectangle is large, and a product of two caller sizes wraps.

// visibleRect is the part of r that a primitive can write, in the CALLER's
// coordinates: r moved by the translation in force, cut to the w x h surface and
// to the clip, and moved back. It is the zero Rect when nothing is visible. A
// loop over it visits every unit the primitive can write and no other, however
// large or far away r is, and the arithmetic cannot wrap: the surface and the
// clip are small, and moving back out of the translation saturates.
//
// Saturation has one visible consequence, at the very end of the int range: the
// right edge of the result is X+W, which cannot exceed MaxInt, so the unit at
// coordinate MaxInt itself is never in it (and nor in a Rect, whose own X+W must
// be representable). The primitives that walk the result in the caller's
// coordinates (the rounded pair) therefore do not draw that
// single unit when the translation puts it on the surface. StrokeRect
// does not use the caller's coordinates: it moves r onto the surface first, as
// FillRect does, and draws every unit.
func visibleRect(off []offset, clip []Rect, w, h int, r Rect) Rect {
	if len(off) == 0 {
		// No translation: nothing to move out and back, and the wide arithmetic
		// of the general case is a measurable part of a small primitive.
		if visibleUntranslated != nil {
			visibleUntranslated()
		}
		v := intersect(r, Rect{W: w, H: h})
		if n := len(clip); n > 0 {
			v = intersect(v, clip[n-1])
		}
		// intersect returns the zero Rect or a positive one inside the surface.
		return v
	}
	v := intersect(shiftRect(off, r), Rect{W: w, H: h})
	if n := len(clip); n > 0 {
		v = intersect(v, clip[n-1])
	}
	o := currentOffset(off) // an empty v is empty again below: its right edge is not past its left
	x0, x1 := unshiftExact(v.X, o.dx, o.ex), unshiftExact(satAdd(v.X, v.W), o.dx, o.ex)
	y0, y1 := unshiftExact(v.Y, o.dy, o.ey), unshiftExact(satAdd(v.Y, v.H), o.dy, o.ey)
	if x1 <= x0 || y1 <= y0 {
		return Rect{}
	}
	return Rect{X: x0, Y: y0, W: x1 - x0, H: y1 - y0}
}

// visibleUntranslated, when set, is told that visibleRect took the path without
// a translation (a test seam: the result is the same either way, so only the
// call shows which path ran).
var visibleUntranslated func()

// ringSpan is the range [lo, hi] of the rings of an inward stroke that can touch
// v, the visible part of r. Ring i is the outline of r shrunk by i on every
// side; n rings are asked for. Rings are nested, so the visible ones are one
// run: ring i misses v either because it lies wholly outside v (v is inside the
// next ring, i < lo) or because it has shrunk past v (i > hi). The run is as
// long as v is wide or tall at most, whatever n and r are. lo > hi means none.
func ringSpan(r, v Rect, n int) (lo, hi int) {
	right, bottom := satAdd(v.X, v.W), satAdd(v.Y, v.H)
	rx, ry := satAdd(r.X, r.W), satAdd(r.Y, r.H)
	hi = min(n-1, (min(r.W, r.H)-1)/2,
		satSub(satSub(right, r.X), 1), satSub(satSub(bottom, r.Y), 1),
		satSub(satSub(rx, v.X), 1), satSub(satSub(ry, v.Y), 1))
	lo = max(0, min(satSub(v.X, r.X), satSub(v.Y, r.Y), satSub(rx, right), satSub(ry, bottom)))
	return lo, hi
}

// clipRun clips the run [a, a+n) to [lo, hi), returning the clipped run's ends.
// The end saturates, so a run that reaches beyond the int range is cut, not
// wrapped.
func clipRun(a, n, lo, hi int) (from, to int) {
	return max(a, lo), min(satAdd(a, n), hi)
}

// scaleIdx is i*n/d, exact for 0 <= i < d and n > 0 even when i*n does not fit
// an int: the nearest-neighbour index of destination unit i of d in a source n
// units wide. The caller proves i < d, which is what keeps the quotient below
// 2^64 and so makes the division defined.
func scaleIdx(i, n, d int) int {
	q, _ := scaleStart(i, n, d)
	return q
}

// scaleStart is scaleIdx with its remainder: the source unit of destination unit
// i, and how far into that unit the destination unit starts, i*n - q*d (in
// [0, d)). A caller walking consecutive destination units steps from one to the
// next with that remainder and no division, see [DrawImage]. The same proof as
// scaleIdx's is required (i < d).
func scaleStart(i, n, d int) (q, rem int) {
	// One range test for i, n and d (a negative one is a huge unsigned): below
	// smallDim the product is below 2^28, which fits an int on every target, so
	// the plain expression is exact and inlines.
	if uint(i)|uint(n)|uint(d) < smallDim {
		q = i * n / d
		return q, i*n - q*d
	}
	return scaleStartBig(i, n, d)
}

// smallDim bounds the dimensions of a picture the plain-arithmetic paths take
// (Skia's bound too): two of them multiply to less than 2^28, and four times
// that is below 2^31, so no product formed from them wraps even on a 32-bit int.
const smallDim = 1 << 14

// scaleStartBigHook is called each time scaleStartBig runs. Nil outside tests.
var scaleStartBigHook func()

// scaleStartBig is scaleStart for any i, n and d: a 128-bit product when needed.
// Only speed sends a call here: the plain branch above is exact for what it
// takes. scaleStartBigHook pins which side a call took.
//
//go:noinline
func scaleStartBig(i, n, d int) (q, rem int) {
	if scaleStartBigHook != nil {
		scaleStartBigHook()
	}
	hi, lo := bits.Mul64(uint64(i), uint64(n))
	if hi != 0 {
		return scaleStartWide(hi, lo, d)
	}
	// Every picture of ordinary size: one native division.
	return int(lo / uint64(d)), int(lo % uint64(d))
}

// scaleStartWide is scaleStart for a product that needs more than 64 bits: the
// 128-bit division, which on some targets is a routine rather than an
// instruction. Out of line so that the common case inlines.
//
//go:noinline
func scaleStartWide(hi, lo uint64, d int) (q, rem int) {
	quo, r := bits.Div64(hi, lo, uint64(d))
	return int(quo), int(r)
}

// pixelsFit reports whether a w x h RGBA image fits in n bytes: w*h*4 <= n
// without forming a product that wraps, which it does for w near half the int
// range. The callers have checked w, h > 0. One widening multiply, not the two
// divisions the quotient form needs: it runs on every picture drawn.
func pixelsFit(n, w, h int) bool {
	return areaFitsPos(n/4, w, h)
}

// areaFits reports whether a w x h surface fits in n units: w, h >= 0 and
// w*h <= n, without forming a product that wraps (a 32-bit int wraps at 32768
// square). A painter asks it once per primitive of the sizes it was built with:
// where it is false the painter's fields disagree and it draws nothing, so no
// index below is ever computed from sizes the buffer does not back.
func areaFits(n, w, h int) bool {
	if w < 0 || h < 0 {
		return false
	}
	return areaFitsPos(n, w, h)
}

// areaFitsPos is areaFits for w, h >= 0, which a caller that has just compared a
// coordinate against them already knows.
func areaFitsPos(n, w, h int) bool {
	hi, lo := bits.Mul64(uint64(w), uint64(h))
	return hi == 0 && lo <= uint64(n)
}

// rowFits reports whether row*stride + w <= n, for row, stride, w >= 0, without
// letting the product wrap.
func rowFits(row, stride, w, n int) bool {
	hi, lo := bits.Mul64(uint64(row), uint64(stride))
	if hi != 0 {
		return false
	}
	sum, carry := bits.Add64(lo, uint64(w), 0)
	return carry == 0 && sum <= uint64(n)
}
