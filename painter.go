// Copyright (c) 2026 the go-widgets/painter authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

// Package painter is a prototype of the "Painter" abstraction that
// lets a single widget's Draw method target three deployment
// families:
//
//   - WUI (browser wasm + <canvas> + putImageData) → PixelPainter
//   - GUI (native window; SDL2, Ebitengine, image/png export…) → PixelPainter
//   - TUI (terminal cell grid + ANSI escape codes) → CellPainter
//
// The current go-widgets/toolkit widgets are hard-bound to a
// []byte + surfaceW pair — great for pixel back-ends, incompatible
// with a cell grid. This repo prototypes a redesign around a
// primitive-set interface:
//
//	type Painter interface {
//	    FillRect(r Rect, c RGBA)
//	    StrokeRect(r Rect, c RGBA, lineW int)
//	    Text(x, y int, s string, ink RGBA)
//	    PutPixel(x, y int, c RGBA)
//	}
//
// A widget's Draw becomes:
//
//	func (b *Button) Draw(p Painter, theme *Theme) {
//	    r := b.Bounds
//	    p.FillRect(r, theme.Surface)
//	    p.StrokeRect(r, theme.Border, 1)
//	    p.Text(r.X+8, r.Y+8, b.Label, theme.OnSurface)
//	}
//
// The same widget code renders identically in a browser canvas
// (PixelPainter), a native window (PixelPainter again — the host
// consumes the buffer differently), a terminal (CellPainter maps
// RGBA to ANSI 16-colour, snaps rects to cells + uses box-draw
// glyphs for strokes), or an SVG snapshot (not shipped in this
// prototype — see go-widgets/svg).
//
// Status: PROTOTYPE. The API surface is deliberately small (5
// primitives). Once validated the full toolkit widget set migrates
// + the prototype folds into go-widgets/toolkit as its v1.0
// rendering path.
package painter

import "math"

// Rect is a rectangle in the painter's coordinate system. toolkit
// aliases its own Rect to this one, so the method set is shared —
// keep any helpers a consumer might want on it (Contains, etc.)
// defined here.
type Rect struct{ X, Y, W, H int }

// Contains reports whether (px, py) falls inside r. The right +
// bottom edges are EXCLUSIVE so a w*h rectangle covers exactly w*h
// units (pixels for PixelPainter, cells for CellPainter). The edges are
// exact: X+W beyond math.MaxInt does not wrap.
func (r Rect) Contains(px, py int) bool {
	// px-r.X is formed only for px >= r.X, where it is exact as a uint.
	return px >= r.X && py >= r.Y && r.W > 0 && r.H > 0 &&
		uint(px-r.X) < uint(r.W) && uint(py-r.Y) < uint(r.H)
}

// Empty reports whether r covers no unit: a zero or negative width or height.
func (r Rect) Empty() bool { return r.W <= 0 || r.H <= 0 }

// Area is the number of units r covers, 0 for an empty rectangle and
// math.MaxInt for one that covers more units than an int counts.
func (r Rect) Area() int {
	if r.Empty() {
		return 0
	}
	return satMul(r.W, r.H)
}

// Intersect returns the part of r that lies inside o. When the two do not
// overlap the result is empty (Empty reports true); its position is then
// unspecified.
func (r Rect) Intersect(o Rect) Rect {
	x0, y0 := max(r.X, o.X), max(r.Y, o.Y)
	w := min(extent(r.X, r.W, x0), extent(o.X, o.W, x0))
	h := min(extent(r.Y, r.H, y0), extent(o.Y, o.H, y0))
	if w == 0 || h == 0 {
		return Rect{}
	}
	return Rect{X: x0, Y: y0, W: w, H: h}
}

// extent is how much of the side [at, at+n) lies at or after from, for
// from >= at. It is exact however far at+n reaches.
func extent(at, n, from int) int {
	past := uint(from - at)
	if n <= 0 || past >= uint(n) {
		return 0
	}
	return n - int(past)
}

// bothOrdinary is ordinary(a) && ordinary(b) as one comparison.
func bothOrdinary(a, b Rect) bool {
	return uint(a.X+ordinaryLimit)|uint(a.Y+ordinaryLimit)|uint(a.W)|uint(a.H)|
		uint(b.X+ordinaryLimit)|uint(b.Y+ordinaryLimit)|uint(b.W)|uint(b.H) < 2*ordinaryLimit
}

// reach is the width, from from, of a side [at, at+n) with n > 0 and
// from <= at: math.MaxInt where it does not fit an int.
func reach(at, n, from int) int {
	before := uint(at - from)
	if before > uint(math.MaxInt-n) {
		return math.MaxInt
	}
	return int(before) + n
}

// Union returns the smallest rectangle that contains both r and o: their
// bounding box. An empty rectangle is the identity, so Union(empty, o) is o and
// Union(r, empty) is r; the union of two empty rectangles is the zero Rect.
// Union is commutative and associative, which is what lets a host accumulate
// the damage of a frame with a fold. A side longer than math.MaxInt is
// math.MaxInt.
func (r Rect) Union(o Rect) Rect {
	switch {
	case r.Empty() && o.Empty():
		return Rect{}
	case r.Empty():
		return o
	case o.Empty():
		return r
	}
	x0, y0 := min(r.X, o.X), min(r.Y, o.Y)
	if bothOrdinary(r, o) {
		return Rect{X: x0, Y: y0, W: max(r.X+r.W, o.X+o.W) - x0, H: max(r.Y+r.H, o.Y+o.H) - y0}
	}
	if unionSaturated != nil {
		unionSaturated()
	}
	return Rect{
		X: x0, Y: y0,
		W: max(reach(r.X, r.W, x0), reach(o.X, o.W, x0)),
		H: max(reach(r.Y, r.H, y0), reach(o.Y, o.H, y0)),
	}
}

// unionSaturated is a test seam: called each time Union sizes its result with
// overflow checks, which ordinary rectangles must never need.
var unionSaturated func()

// RGBA is a 32-bit colour value. Painters that can't represent a
// given RGBA (a cell grid limited to 16 colours, for instance)
// pick the closest supported value.
type RGBA struct{ R, G, B, A uint8 }

// RGB constructs an opaque colour with A=0xFF.
func RGB(r, g, b uint8) RGBA { return RGBA{r, g, b, 0xFF} }

// Painter is the primitive-set every back-end implements. A widget
// composes only these calls; the back-end decides how they land on
// the actual output.
//
// Coordinates are in the painter's OWN unit — pixel for PixelPainter,
// cell for CellPainter. The widget doesn't need to know which; the
// host sets the widget's Bounds in the right units before Draw is
// called.
type Painter interface {
	// FillRect paints a solid rectangle.
	FillRect(r Rect, c RGBA)

	// StrokeRect paints a 1-line-wide border around r (no fill).
	// lineW is a hint; back-ends that can't do variable strokes
	// (a cell grid, for instance) ignore it.
	StrokeRect(r Rect, c RGBA, lineW int)

	// FillRoundRect fills r with the corners rounded to the given
	// radius (in painter units). radius is clamped to half the
	// smaller side. Pixel back-ends anti-alias the corners; back-ends
	// that can't round (a cell grid) fall back to a square FillRect.
	FillRoundRect(r Rect, radius int, c RGBA)

	// StrokeRoundRect paints a 1-unit rounded border around r. Like
	// StrokeRect, lineW is a hint; non-rounding back-ends fall back to
	// a square StrokeRect.
	StrokeRoundRect(r Rect, radius int, c RGBA, lineW int)

	// PutPixel paints a single pixel at (x, y). On a CellPainter
	// this promotes to a filled cell.
	PutPixel(x, y int, c RGBA)

	// Text paints ink text starting at (x, y). Font metrics come
	// from the painter's own bitmap (PixelPainter's 5×7 font) or
	// the terminal's own font (CellPainter — 1 cell per rune).
	Text(x, y int, s string, ink RGBA)

	// Size returns the painter's canvas dimensions in painter units
	// (pixels for PixelPainter, cells for CellPainter). A widget
	// that wants to fill the whole surface reads this instead of
	// hard-coding a size.
	Size() (w, h int)
}
