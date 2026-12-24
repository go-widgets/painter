// Copyright (c) 2026 the go-widgets/painter authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package painter

import (
	"math"
	"math/bits"
)

// Translator is an optional Painter capability: while a translation is pushed,
// every coordinate handed to the painter is shifted by it before anything is
// clipped or written.
//
// Together with [Clipper] it is a VIEWPORT — the pair a scrolling or panning
// widget needs. Clipping alone was not enough, and the gap had a real cost:
// with no way to say "draw my child 250 pixels higher", [Clipper]'s only
// customer, ScrollView, moved the child's BOUNDS instead, drew, and put them
// back. Geometry that changes for the duration of a paint is invisible to
// anything reading it from outside — a screen reader was told a control sat a
// quarter of a window below where it was painted.
//
// A translation shifts the PAINT, not the widget: a child still lays out and
// reports its bounds wherever it genuinely is, and the viewport decides where
// those pixels land. Nothing has to be moved and restored.
//
//	if t, ok := p.(painter.Translator); ok {
//		t.PushTranslate(-offsetX, -offsetY)
//		defer t.PopTranslate()
//	}
//	child.Draw(p, theme)
//
// Translations nest: each push adds to the enclosing one, so a scrolled list
// inside a scrolled panel behaves as a reader would expect. A clip pushed while
// a translation is active is translated too, since the caller expresses it in
// the same coordinates as everything else it draws.
//
// Both PixelPainter and CellPainter implement Translator; a back-end that
// cannot translate simply does not, and the assertion is skipped — the same
// contract [Clipper] uses.
type Translator interface {
	PushTranslate(dx, dy int)
	PopTranslate()
}

// offset is one entry of a translation stack: the ACCUMULATED shift at that
// depth, so reading the current translation is a look at the top rather than a
// walk down the stack.
//
// The true shift is dx+ex (and dy+ey). dx, dy are that sum saturated to the int
// range, which is what every consumer applies; ex, ey are what saturation cut
// off, kept so that translations which cancel cancel exactly instead of leaving
// a residue (+MaxInt then -MaxInt is zero, not a clamped value).
type offset struct {
	dx, dy int
	ex, ey wide
}

// wide is a 128-bit two's complement integer: enough to hold the sum of any
// number of int translations that a stack can reach.
type wide struct {
	hi int
	lo uint
}

func wideOf(v int) wide { return wide{hi: v >> (bits.UintSize - 1), lo: uint(v)} }

func (a wide) add(b wide) wide {
	lo, c := bits.Add(a.lo, b.lo, 0)
	return wide{hi: a.hi + b.hi + int(c), lo: lo}
}

func (a wide) sub(b wide) wide {
	lo, c := bits.Sub(a.lo, b.lo, 0)
	return wide{hi: a.hi - b.hi - int(c), lo: lo}
}

// float is a as the nearest float64: exact below 2^53, rounded beyond, never
// saturated.
func (a wide) float() float64 {
	if (a.hi == 0 && int(a.lo) >= 0) || (a.hi == -1 && int(a.lo) < 0) {
		return float64(int(a.lo)) // fits an int: no cancellation between the halves
	}
	return math.Ldexp(float64(a.hi), bits.UintSize) + float64(a.lo)
}

// sat is a saturated to the int range.
func (a wide) sat() int {
	if (a.hi == 0 && int(a.lo) >= 0) || (a.hi == -1 && int(a.lo) < 0) {
		return int(a.lo)
	}
	if a.hi >= 0 {
		return math.MaxInt
	}
	return math.MinInt
}

// pushOffset adds dx,dy to the enclosing translation and returns the new stack.
func pushOffset(s []offset, dx, dy int) []offset {
	cur := currentOffset(s)
	tx := wideOf(cur.dx).add(cur.ex).add(wideOf(dx))
	ty := wideOf(cur.dy).add(cur.ey).add(wideOf(dy))
	nx, ny := tx.sat(), ty.sat()
	return append(s, offset{dx: nx, dy: ny, ex: tx.sub(wideOf(nx)), ey: ty.sub(wideOf(ny))})
}

// popOffset removes the innermost translation. Popping an empty stack is a
// no-op rather than a panic: a widget that pops without pushing is confused,
// not dangerous, and a painter is the wrong place to enforce that.
func popOffset(s []offset) []offset {
	if len(s) == 0 {
		return s
	}
	return s[:len(s)-1]
}

// currentOffset is the shift in force, or zero when nothing is pushed.
func currentOffset(s []offset) offset {
	if len(s) == 0 {
		return offset{}
	}
	return s[len(s)-1]
}

// shiftRectWide is a test seam: called each time shiftRect takes the wide
// arithmetic, which a painter with no translation must never need. Nil outside
// tests.
var shiftRectWide func()

// shiftRect and shiftPoint move a caller's coordinates into surface space.
//
// shiftRect is exact: the residue the saturated shift left out is applied in
// wide arithmetic, so a coordinate pushed beyond the int range by two
// translations is not pulled back onto the surface.
func shiftRect(s []offset, r Rect) Rect {
	if len(s) == 0 {
		return r // no translation: the wide sums below would add zero
	}
	return shiftRectOut(s, r)
}

// shiftRectOut is shiftRect under a translation, out of line so that the
// untranslated case inlines.
func shiftRectOut(s []offset, r Rect) Rect {
	if shiftRectWide != nil {
		shiftRectWide()
	}
	o := currentOffset(s)
	r.X = shiftExact(r.X, o.dx, o.ex)
	r.Y = shiftExact(r.Y, o.dy, o.ey)
	return r
}

// shiftExact is v+d+e, saturated once, at the end.
func shiftExact(v, d int, e wide) int {
	return wideOf(v).add(wideOf(d)).add(e).sat()
}

// unshiftExact is v-d-e, saturated once, at the end: v moved back out of the
// translation d+e into the caller's coordinates.
func unshiftExact(v, d int, e wide) int {
	return wideOf(v).sub(wideOf(d)).sub(e).sat()
}

// nearShift bounds the translations the per-pixel fast path takes: |d| <= 2^nearShift
// on both axes, so that with a surface side below sideLimit a sum x+d that wraps
// the int range lands at least 2^nearShift away from zero, outside any such
// surface, exactly where the saturated sum would be.
const (
	nearShift = bits.UintSize - 2
	nearMax   = 1 << nearShift
	// sideLimit bounds Width and Height for the fast path: with both below it,
	// (y*Width+x)*4 cannot wrap for x, y inside the surface.
	sideLimit = 1 << (bits.UintSize/2 - 2)
)

// xlate is the translation state a painter carries: the stack, and the top of
// it cached so that the per-pixel path reads two ints and a flag, not the stack.
type xlate struct {
	off []offset
	// dx, dy are the saturated top translation (zero with no translation).
	dx, dy int
	// far is true when the top translation is not simple: it carries a residue
	// (see offset) or exceeds nearMax. PutPixel then takes the exact shift.
	far bool
}

func (t *xlate) push(dx, dy int) {
	t.off = pushOffset(t.off, dx, dy)
	t.top()
}

func (t *xlate) pop() {
	t.off = popOffset(t.off)
	t.top()
}

// top refreshes the cached top of the stack.
func (t *xlate) top() {
	o := currentOffset(t.off)
	t.dx, t.dy = o.dx, o.dy
	t.far = hasResidue(t.off) || o.dx > nearMax || o.dx < -nearMax || o.dy > nearMax || o.dy < -nearMax
}

// hasResidue reports whether the translation in force is one saturation cut
// short, so that [shiftPoint] (which ignores the residue, to stay inlinable in
// the per-pixel path) is not exact.
func hasResidue(s []offset) bool {
	o := currentOffset(s)
	return o.ex != (wide{}) || o.ey != (wide{})
}

// shiftPointFar is shiftPoint with the residue applied. A painter whose
// translation has one calls it instead.
func shiftPointFar(s []offset, x, y int) (int, int) {
	o := currentOffset(s)
	return shiftExact(x, o.dx, o.ex), shiftExact(y, o.dy, o.ey)
}

// shiftPoint moves (x, y) by the top translation of s, which the caller has
// found non-empty (putPixelExact and setFg test it first: a painter with no
// translation pays for neither the call nor the read). ok is false when a sum
// wrapped; the point is then [shiftPointSat].
//
// The top entry is read in place: it is reached once per pixel, and copying the
// whole entry (the residues included) costs more than the shift. One test
// covers both axes: an axis wrapped when its operands share a sign that the sum
// does not. It is almost never true, so the common pixel pays two adds and one
// branch, not two saturating adds, and the function stays small enough to be
// inlined.
func shiftPoint(s []offset, x, y int) (nx, ny int, ok bool) {
	o := &s[len(s)-1]
	nx, ny = x+o.dx, y+o.dy
	return nx, ny, (x^nx)&(o.dx^nx)|(y^ny)&(o.dy^ny) >= 0
}

// shiftPointSat is the slow side of [shiftPoint]: a sum wrapped, so each axis is
// saturated at the int range instead.
func shiftPointSat(s []offset, x, y int) (int, int) {
	o := &s[len(s)-1]
	return satAdd(x, o.dx), satAdd(y, o.dy)
}
