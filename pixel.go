// Copyright (c) 2026 the go-widgets/painter authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package painter

import (
	"math"
	"strconv"

	"github.com/go-gfx/gfx/vector"
)

// PixelPainter writes the primitive set into an RGBA byte buffer —
// the deployment target for the WUI (browser canvas + putImageData)
// and GUI (native window that consumes a []byte) families. The
// buffer + stride mirror the toolkit's current Draw signature; a
// widget migrated to Painter renders identically to today's toolkit
// output.
//
// A PixelPainter is not safe for concurrent use: its clip and translation
// stacks and its rasterizer are shared by every call, so one painter is drawn on
// by one goroutine at a time. DrawImage keeps no state of its own on the painter,
// so it may run on several goroutines into disjoint regions of one buffer, with
// no clip or translation being changed meanwhile.
type PixelPainter struct {
	// textScale magnifies the built-in bitmap font; 0 and 1 both mean 1:1.
	textScale int
	// Buf is the destination RGBA byte slice (4 bytes per pixel).
	// The buffer is written in place; callers own its lifecycle.
	Buf []byte

	// Width is the stride in pixels — number of pixels per row.
	// The buffer's actual byte-stride is Width*4.
	Width int

	// Height is the number of rows.
	Height int

	// swap writes BLUE where red goes and red where blue goes. See
	// [NewPixelPainterBGRA].
	swap bool

	// clip is the active clip stack; the top rect confines every write. Empty
	// means the whole surface. Managed via PushClip / PopClip.
	clip []Rect

	// xlate is the active translation: the top is added to every coordinate
	// before it is clipped or written. Managed via PushTranslate / PopTranslate
	// — see Translator.
	xlate

	// rz is the go-gfx/gfx/vector rasterizer that turns FillPath / StrokePath
	// outlines into per-pixel coverage. It owns reusable scratch (the coverage
	// accumulator, a per-stroke-segment temporary, and a scanline crossings
	// list), so a steady stream of vector draws amortises to ~zero
	// coverage-buffer allocation. It carries no state between calls; the painter
	// consumes each returned coverage grid immediately in composite.
	rz vector.Rasterizer
}

// PushClip confines subsequent drawing to r (intersected with any enclosing
// clip). Implements Clipper.
func (p *PixelPainter) PushClip(r Rect) { p.clip = pushClip(p.clip, shiftRect(p.off, r)) }

// PopClip removes the most recent PushClip. Implements Clipper.
func (p *PixelPainter) PopClip() { p.clip = popClip(p.clip) }

// ClipBounds reports the clip in force in the caller's coordinates. Implements
// ClipBounder.
func (p *PixelPainter) ClipBounds() (Rect, bool) { return clipBounds(p.clip, p.off) }

// PushTranslate shifts subsequent drawing by dx,dy, on top of any enclosing
// translation. Implements Translator.
func (p *PixelPainter) PushTranslate(dx, dy int) { p.push(dx, dy) }

// PopTranslate removes the most recent PushTranslate. Implements Translator.
func (p *PixelPainter) PopTranslate() { p.pop() }

// NewPixelPainter builds a fresh painter over an already-allocated
// buffer. The buffer must hold `4*width*height` bytes at least. A painter
// whose width, height and buffer disagree (a negative size, or a buffer too
// short) is not refused here: every primitive on it draws nothing, and none
// panics, whatever the sizes (the check does not form width*height*4, which
// wraps a 32-bit int).
func NewPixelPainter(buf []byte, width, height int) *PixelPainter {
	return &PixelPainter{Buf: buf, Width: width, Height: height}
}

// NewPixelPainterBGRA is [NewPixelPainter] for a buffer whose pixels are BLUE,
// green, red, alpha -- the order a screen capture, a video frame and several
// native surfaces arrive in.
//
// It exists because the alternative is worse in every direction. A consumer
// drawing widgets over captured pixels can swap the CAPTURE, which is the
// largest thing in the frame and the one part that must not be copied twice; or
// it can hand every colour in the theme over pre-swapped, which is dozens of
// values and one forgotten one away from a wrong colour nobody traces back.
// Swapping here costs two byte stores per pixel WRITTEN, and a widget writes a
// small part of a frame.
//
// Measured in go-xrkit/desk: its canvas holds BGRA because ScreenCaptureKit
// hands over BGRA and the frame is swapped once on the way to the window. Every
// overlay the toolkit drew into it -- the screen number, the gallery marks, the
// application tiles -- came out with red and blue exchanged, so the orange
// selection ring was blue on the glasses.
func NewPixelPainterBGRA(buf []byte, width, height int) *PixelPainter {
	return &PixelPainter{Buf: buf, Width: width, Height: height, swap: true}
}

// order returns the three colour bytes in the order this painter writes them.
func (p *PixelPainter) order(c RGBA) (b0, b1, b2 uint8) {
	if p.swap {
		return c.B, c.G, c.R
	}
	return c.R, c.G, c.B
}

// FillRect fills r with c. Out-of-bounds bytes are dropped so a widget that
// ranges past the edge doesn't panic.
//
// This is the primitive the toolkit leans on hardest -- every background, every
// button, every table row -- and it used to be a PutPixel per pixel, which is a
// shift, two bounds tests, a clip test and a blend each: 700,000 of them for a
// window-sized fill. Where a fill may write is a rectangle, decided once; and
// an opaque fill writes the SAME four bytes everywhere, so one row is built and
// the rest of the rectangle is that row copied. A translucent fill still
// composites pixel by pixel, because its result depends on what was underneath.
func (p *PixelPainter) FillRect(r Rect, c RGBA) {
	if r.W <= 0 || r.H <= 0 || c.A == 0 || !p.usable() {
		return
	}
	r = shiftRect(p.off, r)

	eff := intersect(r, Rect{X: 0, Y: 0, W: p.Width, H: p.Height})
	if n := len(p.clip); n > 0 {
		eff = intersect(eff, p.clip[n-1])
	}
	if eff.W <= 0 || eff.H <= 0 {
		return
	}

	// usable and eff inside the surface: every row lies inside Buf, and the byte
	// offset of the first one is stepped by one stride per row, not multiplied.
	stride, rowBytes := p.Width*4, eff.W*4
	first := -1
	for y, lo := 0, eff.Y*stride+eff.X*4; y < eff.H; y, lo = y+1, lo+stride {
		hi := lo + rowBytes

		if c.A != 0xFF {
			for off := lo; off < hi; off += 4 {
				p.blendInto(off, c)
			}
			continue
		}

		if first >= 0 {
			copy(p.Buf[lo:hi], p.Buf[first:first+rowBytes])
			continue
		}

		// Build the first row by writing one pixel and doubling it: each copy
		// moves as many bytes as are already there, so a row of N pixels costs
		// log2(N) copies rather than N stores.
		row := p.Buf[lo:hi]
		b0, b1, b2 := p.order(c)
		row[0], row[1], row[2], row[3] = b0, b1, b2, 0xFF
		// The step is bounded by what is left: filled*2 wrapped a 32-bit int for a
		// row above 2^30 bytes.
		for filled := 4; filled < len(row); filled += min(filled, len(row)-filled) {
			copy(row[filled:], row[:filled])
		}
		first = lo
	}
}

// StrokeRect draws a 1-line-wide border around r. lineW is
// currently ignored — the pixel back-end can't easily draw thick
// strokes without antialiasing, which is out of scope for this
// prototype.
func (p *PixelPainter) StrokeRect(r Rect, c RGBA, lineW int) {
	if r.W <= 0 || r.H <= 0 {
		return
	}
	// lineW concentric outlines, drawn INWARD from r's edge: the border stays
	// inside the rect it frames, which is what a widget laying out to its own
	// bounds needs. It was ignored here until now -- accepted and discarded --
	// so every caller asking for a thicker border silently got one pixel, and a
	// toolkit could not scale its chrome for a HiDPI screen.
	if lineW < 1 {
		lineW = 1
	}
	// The rings are walked in SURFACE coordinates, the way FillRect does: r moved
	// by the translation once, exactly, with no translation left for the pixel
	// writes below. In the caller's coordinates the right edge of a box at the
	// top of the int range is not representable and its units were dropped.
	r = shiftRect(p.off, r)
	saved := p.xlate
	p.xlate = xlate{}
	// Only the rings that reach the visible part are drawn: a rect far larger
	// than the surface has as many rings as lineW and half its side, nearly all
	// of them off the surface.
	// Nothing visible makes v the zero Rect, for which ringSpan returns no ring.
	v := p.visible(r)
	lo, hi := ringSpan(r, v, lineW)
	for i := lo; i <= hi; i++ {
		// ringSpan stops at the middle of the rect: the ring is never empty.
		p.strokeOutline(Rect{X: r.X + i, Y: r.Y + i, W: r.W - 2*i, H: r.H - 2*i}, c)
	}
	// Not deferred: a defer costs 13 ns on a 1.9 us thin border, and nothing
	// between the save and this line calls out of the package (the surface is the
	// painter's own buffer), so only an already refused index could panic here.
	p.xlate = saved
}

// usable reports whether Width, Height and Buf agree: Width and Height are not
// negative and Buf holds Width*Height pixels. A painter that fails it draws
// nothing, and every primitive asks once, before it forms an index.
func (p *PixelPainter) usable() bool { return areaFits(len(p.Buf)/4, p.Width, p.Height) }

// visible is the part of r this painter can write, in the caller's coordinates:
// see [visibleRect]. It is the zero Rect for an inconsistent painter.
func (p *PixelPainter) visible(r Rect) Rect {
	if !p.usable() {
		return Rect{}
	}
	return visibleRect(p.off, p.clip, p.Width, p.Height, r)
}

// strokeOutline paints the one-pixel outline of r. It walks the visible part of
// each edge, not the edge: r may be far larger than the surface.
func (p *PixelPainter) strokeOutline(r Rect, c RGBA) {
	v := p.visible(r) // the zero Rect when nothing shows: every run below is then empty
	right, bottom := satAdd(r.X, r.W-1), satAdd(r.Y, r.H-1)
	x0, x1 := clipRun(r.X, r.W, v.X, v.X+v.W)
	for x := x0; x < x1; x++ {
		p.PutPixel(x, r.Y, c)
		p.PutPixel(x, bottom, c)
	}
	// Skip the corner rows here — the horizontal runs above already painted the
	// four corner pixels. Painting them again double-composites a translucent
	// stroke, darkening the corners relative to the edges.
	y0, y1 := clipRun(r.Y+1, r.H-2, v.Y, v.Y+v.H)
	for y := y0; y < y1; y++ {
		p.PutPixel(r.X, y, c)
		p.PutPixel(right, y, c)
	}
}

// PutPixel writes one RGBA at (x, y). Out-of-bounds writes are
// silently dropped.
//
// Semi-transparent colours are src-over composited onto the existing
// pixel, so a theme colour like WhiteSur's borders rgba(0,0,0,0.12)
// paints as a subtle 12%-black hairline instead of a harsh opaque line.
// The two common cases stay exact and allocation-free:
//   - A == 0xFF (the vast majority of widget paint) overwrites verbatim,
//     so opaque rendering is byte-identical to before.
//   - A == 0 (fully transparent) is a no-op.
//
// Compositing over an opaque destination yields an opaque result, so a
// surface stays fully opaque for the host compositor.
func (p *PixelPainter) PutPixel(x, y int, c RGBA) {
	// The translation is applied HERE, in the one write every primitive
	// funnels through — FillRect, StrokeRect and the rounded pair all reach
	// the surface by calling this. Shifting in each public method instead
	// would apply the offset once per layer of composition.
	//
	// The common painter has a simple translation (cached as dx, dy, zero when
	// none) and a surface whose sides are far below sideLimit: the shift is then
	// one add per axis, and a sum that wraps the int range lands outside the
	// surface, as the saturated one would. Anything else takes putPixelExact.
	if p.far || uint(p.Width)|uint(p.Height) >= sideLimit {
		p.putPixelExact(x, y, c)
		return
	}
	x += p.dx
	y += p.dy
	// One unsigned compare is both sign and upper bound; Width and Height are
	// below sideLimit, so the area below cannot wrap. A buffer shorter than the
	// surface draws nothing at all (usable), not only the pixels past its end.
	if uint(x) >= uint(p.Width) || uint(y) >= uint(p.Height) || uint(p.Width)*uint(p.Height) > uint(len(p.Buf))/4 {
		return
	}
	if !clipAllows(p.clip, x, y) {
		return
	}
	off := (y*p.Width + x) * 4
	p.blendInto(off, c)
}

// putPixelExact is PutPixel for a translation with a residue or beyond nearMax,
// or a surface of sizes the fast path does not take (a side at sideLimit or
// more, or a negative one).
func (p *PixelPainter) putPixelExact(x, y int, c RGBA) {
	if len(p.off) != 0 {
		if p.far {
			x, y = shiftPointFar(p.off, x, y)
		} else if nx, ny, ok := shiftPoint(p.off, x, y); ok {
			x, y = nx, ny
		} else {
			x, y = shiftPointSat(p.off, x, y)
		}
	}
	// x and y are inside the surface here, so Width and Height are positive and
	// the sign tests of usable are already paid.
	// One unsigned compare is both sign and upper bound. A negative Width makes
	// uint(Width) huge, but then areaFitsPos fails (its product reaches 2^63 or
	// more, past any buffer) unless Height is 0, where every y is refused.
	if uint(x) >= uint(p.Width) || uint(y) >= uint(p.Height) || !areaFitsPos(len(p.Buf)/4, p.Width, p.Height) {
		return
	}
	if !clipAllows(p.clip, x, y) {
		return
	}
	off := (y*p.Width + x) * 4
	p.blendInto(off, c)
}

// blendInto writes c at byte offset off, which the caller has already proven is
// in range and clip-allowed. It is the shared pixel-write core of PutPixel and
// the path rasterizer's composite loop:
//   - A == 0xFF overwrites verbatim (opaque paint stays byte-identical to a raw
//     store);
//   - A == 0 is a no-op;
//   - otherwise src-over composites (out = src*a + dst*(1-a), rounded), alpha
//     byte included so the result over an opaque ground stays opaque.
func (p *PixelPainter) blendInto(off int, c RGBA) {
	b0, b1, b2 := p.order(c)
	// One bounds check for the four bytes, not one per store.
	if c.A == 0 {
		return
	}
	px := p.Buf[off : off+4 : off+4]
	if c.A == 0xFF {
		px[0] = b0
		px[1] = b1
		px[2] = b2
		px[3] = 0xFF
		return
	}
	a := uint32(c.A)
	ia := 255 - a
	blend := func(src, dst uint8) uint8 { return uint8((uint32(src)*a + uint32(dst)*ia + 127) / 255) }
	px[0] = blend(b0, px[0])
	px[1] = blend(b1, px[1])
	px[2] = blend(b2, px[2])
	px[3] = uint8(a + uint32(px[3])*ia/255)
}

// SetTextScale magnifies the built-in font by a whole number.
//
// The font is 5×7 PIXELS and was drawn at that size whatever the display: on a
// screen with two device pixels to the point, a glyph is three and a half
// points tall, which is not small type -- it is type nobody can read. Every
// other metric in the toolkit above this passes through a HiDPI scale; the one
// thing a person actually reads did not.
//
// A whole number, because a bitmap font magnified by 1.5 has rows of unequal
// thickness and reads worse than the smaller size it came from. Anything below
// 1 is 1.
func (p *PixelPainter) SetTextScale(n int) {
	if n < 1 {
		n = 1
	}
	p.textScale = n
}

// TextScale is the magnification the built-in font is drawn at.
func (p *PixelPainter) TextScale() int {
	if p.textScale < 1 {
		return 1
	}
	return p.textScale
}

// TextWidth is how wide s will be drawn, so a caller can right-align it or
// decide it does not fit. It was arithmetic every caller did for itself, with
// the advance hard-coded, which is a number that has just changed. A width
// beyond the int range is math.MaxInt.
func (p *PixelPainter) TextWidth(s string) int {
	n := p.TextScale()
	if uint(len(s))|uint(n) < textSmall {
		return len(s) * glyphAdvance * n
	}
	return textWidthSaturated(len(s), n)
}

// TextHeight is how tall a line of the built-in font is drawn, math.MaxInt at
// most.
func (p *PixelPainter) TextHeight() int {
	if n := p.TextScale(); n <= math.MaxInt/glyphHeight {
		return glyphHeight * n
	}
	return math.MaxInt
}

// textSmall is 2^28 where an int is 64 bits, 2^12 where it is 32: coordinates
// within +-textSmall, and a length and a scale below it, form no sum or product
// near the int range.
const textSmall = 1 << (strconv.IntSize/2 - 4)

// textSaturated is a test seam: called each time text is measured or placed
// with overflow checks, which ordinary text must never need.
var textSaturated func()

// textWidthSaturated is TextWidth for a length or a scale of textSmall or more.
func textWidthSaturated(length, n int) int {
	if textSaturated != nil {
		textSaturated()
	}
	return satMul(satMul(length, glyphAdvance), n)
}

// smallText reports, in one comparison, that x, y, length and n are all small
// enough for Text's plain loop. A wrapped x+textSmall is a huge uint.
func smallText(x, y, length, n int) bool {
	return uint(x+textSmall)|uint(y+textSmall)|uint(length)|uint(n) < 2*textSmall
}

// Text paints s at (x, y) using the built-in 5×7 bitmap font (see font.go).
// Each glyph is 5 columns × 7 rows + 1 pixel of inter-glyph spacing (advance =
// 6), magnified by [PixelPainter.TextScale].
func (p *PixelPainter) Text(x, y int, s string, ink RGBA) {
	n := p.TextScale()
	if !smallText(x, y, len(s), n) && !textFits(x, y, len(s), n) {
		p.textWide(x, y, s, n, ink)
		return
	}
	p.textPlain(x, y, s, n, ink)
}

// textPlain is Text's loop, for coordinates textFits accepts.
func (p *PixelPainter) textPlain(x, y int, s string, n int, ink RGBA) {
	for k := 0; k < len(s); k++ {
		bits, ok := font5x7[s[k]]
		if !ok {
			continue
		}
		gx := x + k*glyphAdvance*n
		for col := 0; col < 5; col++ {
			cb := bits[col]
			for row := 0; row < glyphHeight; row++ {
				if cb&(1<<row) == 0 {
					continue
				}
				if n == 1 {
					p.PutPixel(gx+col, y+row, ink)
					continue
				}
				// One lit bit becomes an n×n block, which is what magnifying a
				// bitmap font means. Drawn as a rect rather than n² PutPixel
				// calls: a window of text is tens of thousands of bits.
				p.FillRect(Rect{X: gx + col*n, Y: y + row*n, W: n, H: n}, ink)
			}
		}
	}
}

// textFits reports whether every coordinate Text's plain loop forms is an int:
// none passes x+length*glyphAdvance*n or y+glyphHeight*n. A sum that reaches
// math.MaxInt exactly is sent the wide way too.
func textFits(x, y, length, n int) bool {
	if textSaturated != nil {
		textSaturated()
	}
	// glyphAdvance*n and glyphHeight*n are both below 8*n.
	if n > math.MaxInt/8 {
		return false
	}
	// The width is judged on its own: added to a negative x, a saturated
	// product would fall back below the maximum.
	width := satMul(length, glyphAdvance*n)
	return width < math.MaxInt &&
		satAdd(x, width) < math.MaxInt &&
		satAdd(y, glyphHeight*n) < math.MaxInt
}

// textWide is Text for coordinates or a scale whose sums do not fit an int. The
// glyph positions are formed in wide arithmetic, in surface coordinates, and
// each lit block is cut to the surface before it becomes a Rect.
func (p *PixelPainter) textWide(x, y int, s string, n int, ink RGBA) {
	// FillRect drops every block of an inconsistent painter.
	o := currentOffset(p.off)
	gx := wideOf(x).add(wideOf(o.dx)).add(o.ex)
	gy := wideOf(y).add(wideOf(o.dy)).add(o.ey)
	saved := p.xlate
	p.xlate = xlate{}
	defer func() { p.xlate = saved }()
	advance := wideTimes(n, glyphAdvance)
	for k := 0; k < len(s); k++ {
		bits, ok := font5x7[s[k]]
		for col := 0; ok && col < 5; col++ {
			x0, x1 := cutSpan(gx.add(wideTimes(n, col)), n, p.Width)
			for row := 0; row < glyphHeight; row++ {
				if bits[col]&(1<<row) == 0 {
					continue
				}
				y0, y1 := cutSpan(gy.add(wideTimes(n, row)), n, p.Height)
				// An empty block is FillRect's to drop.
				p.FillRect(Rect{X: x0, Y: y0, W: x1 - x0, H: y1 - y0}, ink)
			}
		}
		gx = gx.add(advance)
	}
}

// wideTimes is n added k times, for the small k of a glyph.
func wideTimes(n, k int) wide {
	var t wide
	for range k {
		t = t.add(wideOf(n))
	}
	return t
}

// cutSpan is the run [at, at+n) cut to [0, size).
func cutSpan(at wide, n, size int) (from, to int) {
	from = min(max(at.sat(), 0), size)
	to = min(max(at.add(wideOf(n)).sat(), 0), size)
	return from, to
}

// Size returns Width × Height in pixels.
func (p *PixelPainter) Size() (int, int) { return p.Width, p.Height }
