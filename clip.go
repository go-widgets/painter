// Copyright (c) 2026 the go-widgets/painter authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package painter

import (
	"math"
	"math/bits"
)

// Clipper is an optional Painter capability: while a clip rect is pushed, every
// drawing primitive is confined to it (intersected with any enclosing clip).
// It is the seam a scrollable/overflowing widget uses to keep a child inside
// its own bounds — the base Painter interface deliberately cannot draw-clip, so
// widgets that need it type-assert:
//
//	if c, ok := p.(painter.Clipper); ok {
//		c.PushClip(bounds)
//		defer c.PopClip()
//	}
//	child.Draw(p, theme)
//
// Both PixelPainter and CellPainter implement Clipper; a back-end that cannot
// clip simply does not, and the assertion is skipped.
type Clipper interface {
	PushClip(r Rect)
	PopClip()
}

// ClipBounder is an optional capability of a [Clipper]: it reads back the clip in
// force, so a widget can skip the work whose pixels the clip would discard
// (a terminal walking 2000 cells to repaint one row).
//
// ClipBounds returns the bounding rectangle of the clip in the CALLER's
// coordinates, that is the coordinates in force for the next primitive, with any
// [Translator] shift taken back out. ok is false when no clip is pushed (the
// whole surface may be drawn). A clip that excludes everything is ok == true
// with the zero Rect. The rectangle is not intersected with the surface: it is
// what the pushes asked for, so it may extend far beyond it. It is the clip
// that is drawn, with one direction of guarantee: a unit outside the rectangle
// (Contains false) is never written, while one inside it may still not be, since
// the rectangle is not cut to the surface and a unit off the surface is not
// written. The one exception to "outside is never written" is the unit at
// math.MaxInt, which no rectangle whose X+W must not overflow can contain: a
// caller that has translated the surface onto the top of the int range may see
// a primitive (FillRect, StrokeRect, PutPixel) write that unit although Contains
// is false for it; the rounded primitives are the ones that do not draw it. W and H are never negative, and X+W
// and Y+H never overflow, even when the pushes used extreme values (clip edges
// are clamped to a quarter of the int range, far outside any surface). Both
// PixelPainter and CellPainter
// implement it; a back-end that cannot, such as the svgrec Recorder (a clip there
// is a nested SVG group, not state), does not, and a widget draws everything.
type ClipBounder interface {
	ClipBounds() (r Rect, ok bool)
}

// clipBounds is the clip a painter holds, moved from surface space back into the
// caller's coordinates by the translation in force.
//
// A stored clip is normalised by [normClip]: every edge lies within
// +-clipLimit and an empty clip is the zero Rect. The edges are moved back out
// of the translation with saturating arithmetic, and a width is the difference
// of two saturated edges, so the rectangle returned has X+W and Y+H
// representable and W, H >= 0.
func clipBounds(clip []Rect, off []offset) (Rect, bool) {
	if len(clip) == 0 {
		return Rect{}, false
	}
	r := clip[len(clip)-1]
	o := currentOffset(off)
	x0, x1 := unshiftExact(r.X, o.dx, o.ex), unshiftExact(satAdd(r.X, r.W), o.dx, o.ex)
	y0, y1 := unshiftExact(r.Y, o.dy, o.ey), unshiftExact(satAdd(r.Y, r.H), o.dy, o.ey)
	if x1 <= x0 || y1 <= y0 {
		return Rect{}, true
	}
	return Rect{X: x0, Y: y0, W: x1 - x0, H: y1 - y0}, true
}

// clipLimit bounds every stored clip edge. It is a quarter of the int range, so
// that a stored width (at most 2*clipLimit) fits, and a surface is never
// anywhere near it: clamping to it changes no pixel.
const clipLimit = math.MaxInt / 4

func clampLimit(v int) int { return min(max(v, -clipLimit), clipLimit) }

// ordinaryLimit is 2^(bits-4): an origin within +-ordinaryLimit and an extent
// within [0, 2*ordinaryLimit) leave room for the sum of two such rectangles'
// edges (below 3*ordinaryLimit), so none of the saturating arithmetic is needed.
const ordinaryLimit = 1 << (bits.UintSize - 4)

// ordinary reports whether r is such a rectangle: every real layout is. One
// comparison covers the four fields, the range being a power of two: adding
// the limit moves the origin range onto [0, 2*ordinaryLimit) (a wrapped sum
// lands outside it), and a negative extent is a huge unsigned number.
func ordinary(r Rect) bool {
	return uint(r.X+ordinaryLimit)|uint(r.Y+ordinaryLimit)|uint(r.W)|uint(r.H) < 2*ordinaryLimit
}

// intersectSaturated is a test seam: called each time intersect takes the
// saturating path, which an ordinary rectangle must never need.
var intersectSaturated func()

// satMul is a*b for a, b >= 0, math.MaxInt where the product does not fit.
func satMul(a, b int) int {
	hi, lo := bits.Mul64(uint64(a), uint64(b))
	if hi != 0 || lo > math.MaxInt {
		return math.MaxInt
	}
	return int(lo)
}

// satAdd is a+b, saturating at the int range instead of wrapping.
func satAdd(a, b int) int {
	c := a + b
	// One test for both directions: the sum wrapped when a and b share a sign
	// that c does not.
	// The bound is MaxInt for a >= 0 and MinInt for a < 0 (MaxInt ^ -1).
	if (a^c)&(b^c) < 0 {
		return math.MaxInt ^ a>>(bits.UintSize-1)
	}
	return c
}

// satSub is a-b, saturating at the int range instead of wrapping.
func satSub(a, b int) int {
	c := a - b
	// Wrapped when a and b differ in sign and c does not keep a's.
	if (a^b)&(a^c) < 0 {
		return math.MaxInt ^ a>>(bits.UintSize-1)
	}
	return c
}

// normClip is the clip r as stored: edges clamped to +-clipLimit (the right and
// bottom edges are computed saturating, never wrapping), and every empty clip is
// the zero Rect. What is stored, what is drawn and what ClipBounds reports are
// then one rectangle.
func normClip(r Rect) Rect {
	// A zero or negative size needs no test of its own: its right (bottom) edge
	// is then at or before its left (top) one, which is empty below.
	x0, y0 := clampLimit(r.X), clampLimit(r.Y)
	x1, y1 := clampLimit(satAdd(r.X, r.W)), clampLimit(satAdd(r.Y, r.H))
	if x1 <= x0 || y1 <= y0 {
		return Rect{}
	}
	return Rect{X: x0, Y: y0, W: x1 - x0, H: y1 - y0}
}

// intersect returns the overlap of a and b, or an empty Rect (W or H == 0) when
// they do not overlap — an empty clip draws nothing, which is the correct result
// for a child scrolled entirely out of view. Edges saturate rather than wrap, so
// a rectangle with a huge width or an extreme origin is still intersected
// correctly.
func intersect(a, b Rect) Rect {
	// ordinary(a) && ordinary(b) as one comparison, which keeps this function
	// small enough to inline.
	if uint(a.X+ordinaryLimit)|uint(a.Y+ordinaryLimit)|uint(a.W)|uint(a.H)|
		uint(b.X+ordinaryLimit)|uint(b.Y+ordinaryLimit)|uint(b.W)|uint(b.H) < 2*ordinaryLimit {
		// Neither sum below can wrap: plain arithmetic, the same result.
		x0, y0 := max(a.X, b.X), max(a.Y, b.Y)
		x1, y1 := min(a.X+a.W, b.X+b.W), min(a.Y+a.H, b.Y+b.H)
		if x1 <= x0 || y1 <= y0 {
			return Rect{}
		}
		return Rect{X: x0, Y: y0, W: x1 - x0, H: y1 - y0}
	}
	return intersectWide(a, b)
}

// intersectWide is intersect's saturating path, kept out of line so that the
// ordinary one inlines into its callers.
func intersectWide(a, b Rect) Rect {
	if intersectSaturated != nil {
		intersectSaturated()
	}
	x0 := max(a.X, b.X)
	y0 := max(a.Y, b.Y)
	x1 := min(satAdd(a.X, a.W), satAdd(b.X, b.W))
	y1 := min(satAdd(a.Y, a.H), satAdd(b.Y, b.H))
	if x1 <= x0 || y1 <= y0 {
		return Rect{}
	}
	return Rect{X: x0, Y: y0, W: satSub(x1, x0), H: satSub(y1, y0)}
}

// pushClip appends r, normalised and intersected with the current top, to a clip
// stack.
func pushClip(stack []Rect, r Rect) []Rect {
	r = normClip(r)
	if len(stack) > 0 {
		r = intersect(r, stack[len(stack)-1])
	}
	return append(stack, r)
}

// popClip removes the top of a clip stack (a no-op on an empty stack).
func popClip(stack []Rect) []Rect {
	if len(stack) == 0 {
		return stack
	}
	return stack[:len(stack)-1]
}

// clipAllows reports whether (x, y) may be drawn given the clip stack: true when
// no clip is set, else the current (top) clip must contain the point.
func clipAllows(stack []Rect, x, y int) bool {
	if n := len(stack); n > 0 {
		return stack[n-1].Contains(x, y)
	}
	return true
}
