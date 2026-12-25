// Copyright (c) 2026 the go-widgets/painter authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package painter

// SurfaceBounder is the optional capability of a Painter that can say where its
// surface lies in the caller's coordinates, that is with any [Translator] shift
// taken back out. It is what a caller bounding its own work needs beside
// [ClipBounder]: a painter that translates and has no clip pushed reports
// nothing there, and Size alone does not say where the surface starts.
//
// The clip is not taken into account. A unit outside the rectangle (Contains
// false) is never written, with the same exception at math.MaxInt as
// [ClipBounder]. It is the zero Rect for a surface that cannot be drawn on. W
// and H are never negative, and X+W and Y+H never overflow: a surface that a
// translation moved past the int range is cut to what can be named, down to the
// zero Rect. PixelPainter, CellPainter and the svgrec Recorder implement it.
type SurfaceBounder interface {
	SurfaceBounds() Rect
}

// surfaceBounds is the w by h surface moved back out of the translation in
// force. The one-element stack does not escape, so it costs no allocation.
func surfaceBounds(off []offset, w, h int) Rect {
	r, _ := clipBounds([]Rect{{W: w, H: h}}, off)
	return r
}

// SurfaceBounds implements [SurfaceBounder].
func (p *PixelPainter) SurfaceBounds() Rect {
	if !p.usable() {
		return Rect{}
	}
	return surfaceBounds(p.off, p.Width, p.Height)
}

// SurfaceBounds implements [SurfaceBounder].
func (p *CellPainter) SurfaceBounds() Rect {
	if !p.usable() {
		return Rect{}
	}
	return surfaceBounds(p.off, p.W, p.H)
}
