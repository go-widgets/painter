// Copyright (c) 2026 the go-widgets/painter authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package painter

import (
	"encoding/binary"
	"sync"
)

// colsPool holds the scratch DrawImage builds its source columns in: per call,
// not per painter, so that two goroutines drawing into different regions of one
// painter do not share it.
var colsPool = sync.Pool{New: newCols}

func newCols() any { return new([]int) }

// smallCols is the widest visible part of a picture that is drawn without a
// column table: the pool is for what is wider. It was set from a measurement of
// the two paths against each other at visible widths 4 to 32 (BenchmarkCutoff,
// 3:2 enlargement): stepping the column as the row goes wins at 4 on both
// machines tried, and up to 12 for a translucent picture, but a table built once
// and read back is faster from 12 columns for an opaque one (+10% at 12, +50% at
// 32 for the stepping), and at 8 the two are within a few percent.
const smallCols = 8

// colsKeep is the largest column table, in elements, that goes back to the pool;
// see boxKeep. A wider one is dropped for the collector, so that one blit across
// a huge surface does not pin a buffer of that size for the life of the process.
const colsKeep = 1 << 18

// colsRelease returns cs to colsPool, first dropping its table when above colsKeep.
func colsRelease(cs *[]int) {
	if cap(*cs) > colsKeep {
		*cs = nil
	}
	colsPool.Put(cs)
}

// ImagePainter is an optional Painter capability: it puts a block of RGBA
// pixels on the surface in one call.
//
// The base interface can draw rectangles, rounded rectangles, text and single
// pixels — and nothing that carries pixels of its own. Every widget showing an
// image therefore had to spell it out one pixel at a time: the toolkit's Image,
// Thumbnail, Wallpaper, Browser, ColorPicker and both font paths all loop over
// the destination calling PutPixel, which is an interface call per pixel —
// about 700,000 of them for a full 1000x700 window. Applications with their own
// framebuffer went further and bypassed the painter completely, reaching for
// the raw buffer, which is exactly what stops them being hosted by a back-end
// that hands out a Painter and nothing else.
//
// DrawImage scales src (srcW x srcH, 4 bytes per pixel, RGBA) into dst and
// honours the active clip and translation like every other primitive. An
// enlargement (or a 1:1 blit) samples the nearest source pixel — the same
// mapping the hand-written loops used, so output is unchanged. A reduction, on
// either axis, takes the area-weighted mean of the source pixels under each
// destination pixel, on premultiplied alpha, so a large icon shown small does
// not alias and a soft edge leaves no dark fringe (a PixelPainter; the
// CellPainter keeps one sample per cell).
//
// A src that is too short for srcW*srcH*4 is ignored rather than read past its
// end: the caller has a bug, and a painter is the wrong place to panic.
type ImagePainter interface {
	DrawImage(dst Rect, src []byte, srcW, srcH int)
}

// DrawImage blits src into dst. Implements ImagePainter.
//
// The fast path is one row at a time. When the destination is the same width as
// the source and the row is fully opaque and unclipped, the row is copied
// wholesale; otherwise each pixel is composited through the same blend the rest
// of the painter uses, so translucent images look identical to the per-PutPixel
// version that came before.
func (p *PixelPainter) DrawImage(dst Rect, src []byte, srcW, srcH int) {
	if srcW <= 0 || srcH <= 0 || dst.W <= 0 || dst.H <= 0 {
		return
	}

	// The surface and the clip are both rectangles, and the top of the clip
	// stack is already the intersection of every clip in force, so where the
	// blit may write is ONE rectangle known before the first row. Deciding it
	// here is what lets the row paths run under a clip: testing per pixel is
	// what used to make a clipped blit fall back to the slow loop, and a
	// clipped blit is what a wallpaper and a scrolled page actually are.
	//
	// The checks (usable, pixelsFit, intersect) are hardened against sizes near
	// the int range, which keeps them out of line and costs a small icon more than
	// the draw. One range test finds the ordinary case: no translation, every size
	// under smallDim and every position within +-smallDim, where no product or sum
	// can wrap on any target, and the same checks are plain expressions here. The
	// hardened path takes the rest, unchanged. Only speed depends on the test.
	// It is also kept out of line so that no argument is spilled for a call this
	// path never makes.
	var c Rect
	if n := len(p.clip); n > 0 {
		c = p.clip[n-1]
	}
	if len(p.off) != 0 ||
		uint(dst.W)|uint(dst.H)|uint(srcW)|uint(srcH)|uint(p.Width)|uint(p.Height)|
			uint(c.W)|uint(c.H) >= smallDim ||
		uint(dst.X+smallDim)|uint(dst.Y+smallDim)|uint(c.X+smallDim)|uint(c.Y+smallDim) >= 2*smallDim {
		p.drawImageHard(dst, src, srcW, srcH)
		return
	}
	// Width and Height are not negative (they passed the test), so usable is this
	// one comparison; so is pixelsFit, for srcW and srcH above zero.
	if len(p.Buf)/4 < p.Width*p.Height || len(src)/4 < srcW*srcH {
		return
	}
	// An icon drawn whole, inside the surface and the clip, needs no rectangle
	// work at all: the same test on the raw rectangle (no product or sum can
	// wrap here) sends it to a leaf that takes scalars, so that this frame keeps
	// nothing addressed or spilled for it. A translucent row makes the leaf give
	// up, and the general path below draws it all again: the rows already
	// written were opaque overwrites.
	if !p.swap && dst.W >= srcW && dst.H >= srcH &&
		dst.X >= 0 && dst.Y >= 0 && dst.X+dst.W <= p.Width && dst.Y+dst.H <= p.Height &&
		(len(p.clip) == 0 || dst.X >= c.X && dst.Y >= c.Y &&
			dst.X+dst.W <= c.X+c.W && dst.Y+dst.H <= c.Y+c.H) {
		lo := dst.Y*p.Width*4 + dst.X*4
		if dst.W == srcW {
			if dst.H == srcH && blitExact(p, src, lo, srcW, srcH) {
				return
			}
		} else if dst.W <= smallCols && smallOpaqueRows(p, src, lo, dst.W, dst.H, srcW, srcH) {
			return
		}
	}
	x0, y0 := max(dst.X, 0), max(dst.Y, 0)
	x1, y1 := min(dst.X+dst.W, p.Width), min(dst.Y+dst.H, p.Height)
	if len(p.clip) > 0 {
		x0, y0 = max(x0, c.X), max(y0, c.Y)
		x1, y1 = min(x1, c.X+c.W), min(y1, c.Y+c.H)
	}
	if x1 <= x0 || y1 <= y0 {
		return
	}
	eff := Rect{X: x0, Y: y0, W: x1 - x0, H: y1 - y0}
	// The two shapes an icon takes go straight to their loops, with the same
	// conditions drawImageRoute tests; everything else goes through it.
	if !p.swap && dst.W >= srcW && dst.H >= srcH {
		if dst.W == srcW && x0 == dst.X && eff.W == dst.W {
			p.drawImageSame(&dst, &eff, src, srcW, srcH)
			return
		}
		if eff.W <= smallCols {
			p.drawImageSmall(&dst, &eff, src, srcW, srcH)
			return
		}
	}
	p.drawImageRoute(dst, eff, src, srcW, srcH)
}

// drawImageHard is DrawImage for a translated painter and for sizes or positions
// near the int range: every check in its hardened, out-of-line form.
//
//go:noinline
func (p *PixelPainter) drawImageHard(dst Rect, src []byte, srcW, srcH int) {
	if imageWideHook != nil {
		imageWideHook()
	}
	if !p.usable() || !pixelsFit(len(src), srcW, srcH) {
		return
	}
	dst = shiftRect(p.off, dst)
	eff := intersect(dst, Rect{X: 0, Y: 0, W: p.Width, H: p.Height})
	if n := len(p.clip); n > 0 {
		eff = intersect(eff, p.clip[n-1])
	}
	if eff.W <= 0 || eff.H <= 0 {
		return
	}
	p.drawImageRoute(dst, eff, src, srcW, srcH)
}

// drawImageRoute draws src into the part eff of dst (not empty), by the path its
// shape allows.
func (p *PixelPainter) drawImageRoute(dst, eff Rect, src []byte, srcW, srcH int) {
	if imageRouteHook != nil {
		imageRouteHook()
	}
	// A picture shown smaller than it is, on either axis, is averaged (box
	// filter, premultiplied) rather than sampled: see box.go.
	if dst.W < srcW || dst.H < srcH {
		p.drawImageBox(dst, eff, src, srcW, srcH)
		return
	}

	// The source column of each visible one is the same for every row, so it is
	// found once, in a scratch that belongs to this call: two goroutines drawing
	// into different regions of one painter must not share it.
	// A 1:1 blit of whole rows needs no column table and never touches the pool;
	// it has a loop of its own so that nothing of the scaled path weighs on it.
	if !p.swap && dst.W == srcW && eff.X == dst.X && eff.W == dst.W {
		p.drawImageSame(&dst, &eff, src, srcW, srcH)
		return
	}
	if !p.swap && eff.W <= smallCols {
		p.drawImageSmall(&dst, &eff, src, srcW, srcH)
		return
	}
	var cs *[]int
	var cols []int
	if !p.swap {
		cs = colsPool.Get().(*[]int)
		cols = scaleCols(cs, srcW, dst.W, eff.X-dst.X, eff.W)
	}
	p.drawImageEnlarged(&dst, &eff, src, srcW, srcH, cols)
	if cs != nil {
		colsRelease(cs)
	}
}

// imageWideHook is called each time DrawImage takes the hardened path, which a
// picture of ordinary size on an untranslated painter must never need. Nil
// outside tests.
var imageWideHook func()

// imageRouteHook is called each time drawImageRoute runs, which is every
// DrawImage call that DrawImage did not send straight to the 1:1 or the small
// loop. Nil outside tests.
var imageRouteHook func()

// imageEnlargedHook is called each time drawImageEnlarged runs; a test counts
// it to tell the shapes that have a loop of their own from the ones that do not.
var imageEnlargedHook func()

// drawImageSmall is drawImageEnlarged for at most smallCols visible columns, on
// a painter that does not swap channels. There is no column table: a row of at
// most smallCols pixels is cheaper to build by stepping the source column as it
// goes (the walk fillCols makes) than to build a table, clear and fill it, and
// read it back, and the table's fixed cost was most of what a small icon paid.
// The same loop as drawImageEnlarged, with the opacity scan of the at most
// smallCols+1 source pixels inlined: every value live across a call is
// reloaded after it (Go has no callee-saved registers), and for an icon those
// reloads were the cost.
func (p *PixelPainter) drawImageSmall(dst, eff *Rect, src []byte, srcW, srcH int) {
	prevRow, prevSY := -1, -1
	// A picture drawn from its own top and left edge starts at source unit 0
	// with nothing consumed: scaleStart would divide to find that.
	sy, rem := 0, 0
	if eff.Y != dst.Y {
		sy, rem = scaleStart(eff.Y-dst.Y, srcH, dst.H)
	}
	back := dst.H - srcH
	// The first visible column's source pixel and how far into it the column
	// starts: the row loop walks on from there.
	qx, remx := 0, 0
	if eff.X != dst.X {
		qx, remx = scaleStart(eff.X-dst.X, srcW, dst.W)
	}
	spanFrom, spanTo := 0, srcW*4
	if eff.X != dst.X || eff.W != dst.W {
		spanFrom = qx * 4
		spanTo = (scaleIdx(eff.X-dst.X+eff.W-1, srcW, dst.W) + 1) * 4
	}
	effY, endY := eff.Y, eff.Y+eff.H
	x4, w4 := eff.X*4, eff.W*4
	width4 := p.Width * 4
	span := srcW * 4
	buf := p.Buf
	stepBack := dst.W - srcW
	stepFwd := dst.W

	for y := effY; y < endY; y++ {
		if y > effY {
			if rem >= back {
				rem -= back
				sy++
			} else {
				rem += srcH
			}
		}
		srcRow := sy * span
		lo := y*width4 + x4
		d := buf[lo : lo+w4]

		if sy == prevSY && prevRow >= 0 {
			copy(d, buf[prevRow:prevRow+w4])
			prevRow = lo
			continue
		}

		if scan := opaqueScan; scan != nil {
			scan(spanTo - spanFrom)
		}
		if smallOpaque(src[srcRow+spanFrom : srcRow+spanTo]) {
			// The walk fillCols makes, with no table: rem stays below dst.W and q
			// below srcW, so the last step never reads past row. Branchless, as
			// the step is taken or not in a pattern a predictor cannot learn for a
			// short row: t<0 (mask -1) is the "stay" case, rem+srcW.
			row := src[srcRow : srcRow+span]
			q, r := qx, remx
			for i := 0; i+4 <= len(d); i += 4 {
				binary.LittleEndian.PutUint32(d[i:], binary.LittleEndian.Uint32(row[q*4:]))
				t := r - stepBack
				mask := t >> 63
				r = t + (mask & stepFwd)
				q += 1 + mask
			}
			prevRow, prevSY = lo, sy
			continue
		}
		p.blendImageRow(dst, eff, src, srcW, srcRow, y*width4)
		prevRow, prevSY = -1, -1
	}
}

// smallOpaque is rowOpaque for the at most smallCols+1 source pixels of a small
// picture's row, short enough to be inlined: see drawImageSmall.
func smallOpaque(row []byte) bool {
	const alphaPair = 0xFF000000FF000000
	w := uint64(alphaPair)
	i := 0
	for ; i+8 <= len(row); i += 8 {
		w &= binary.LittleEndian.Uint64(row[i:])
	}
	if i+4 <= len(row) && row[i+3] != 0xFF {
		return false
	}
	return w&alphaPair == alphaPair
}

// drawImageSame is drawImageEnlarged for a picture shown at its own width, every
// column visible, on a painter that does not swap channels: an opaque row is a
// plain copy, so there is no column table to find.
func (p *PixelPainter) drawImageSame(dst, eff *Rect, src []byte, srcW, srcH int) {
	prevRow, prevSY := -1, -1
	// A picture drawn from its own top edge starts at source row 0 with nothing
	// consumed: scaleStart would divide to find that.
	sy, rem := 0, 0
	if eff.Y != dst.Y {
		sy, rem = scaleStart(eff.Y-dst.Y, srcH, dst.H)
	}
	back := dst.H - srcH
	spanTo := srcW * 4
	scan := opaqueScan
	// The rectangles are read through pointers, which the compiler reloads after
	// every call that might write them; the loop wants them in registers.
	effX, effY, effW := eff.X, eff.Y, eff.W
	endY := effY + eff.H
	width4 := p.Width * 4

	for y := effY; y < endY; y++ {
		if y > effY {
			if rem >= back {
				rem -= back
				sy++
			} else {
				rem += srcH
			}
		}
		srcRow := sy * spanTo
		dstRow := y * width4
		lo, hi := dstRow+effX*4, dstRow+(effX+effW)*4

		if sy == prevSY && prevRow >= 0 {
			copy(p.Buf[lo:hi], p.Buf[prevRow+effX*4:prevRow+(effX+effW)*4])
			prevRow = dstRow
			continue
		}
		if scan != nil {
			scan(spanTo)
		}
		if rowOpaque(src[srcRow : srcRow+spanTo]) {
			copy(p.Buf[lo:hi], src[srcRow:srcRow+srcW*4])
			prevRow, prevSY = dstRow, sy
			continue
		}
		p.blendImageRow(dst, eff, src, srcW, srcRow, dstRow)
		prevRow, prevSY = -1, -1
	}
}

// blendImageRow draws one destination row pixel by pixel, each through the
// blend, for a row that cannot be written verbatim.
func (p *PixelPainter) blendImageRow(dst, eff *Rect, src []byte, srcW, srcRow, dstRow int) {
	sx, xrem := scaleStart(eff.X-dst.X, srcW, dst.W)
	xback := dst.W - srcW
	for x := eff.X; x < eff.X+eff.W; x++ {
		if x > eff.X {
			if xrem >= xback {
				xrem -= xback
				sx++
			} else {
				xrem += srcW
			}
		}
		sOff := srcRow + sx*4
		dOff := dstRow + x*4
		if a := src[sOff+3]; a == 0xFF && !p.swap {
			copy(p.Buf[dOff:dOff+4], src[sOff:sOff+4])
		} else if a != 0 {
			p.blendInto(dOff, RGBA{
				R: src[sOff], G: src[sOff+1], B: src[sOff+2], A: a,
			})
		}
	}
}

// drawImageEnlarged draws src, shown at its size or larger, into the part eff of
// dst; cols is the source column of each visible one (nil on a swapping painter,
// which never takes the verbatim paths).
func (p *PixelPainter) drawImageEnlarged(dst, eff *Rect, src []byte, srcW, srcH int, cols []int) {
	if imageEnlargedHook != nil {
		imageEnlargedHook()
	}
	// An enlarged image draws several destination rows from ONE source row.
	// Building that row once and copying it to its repeats turns the cost from
	// the destination's height into the source's -- which is the whole point of
	// enlarging. prevRow is the byte offset of the last row written, prevSY the
	// source row it came from.
	prevRow, prevSY := -1, -1

	// The source row of each destination row is found once, for the first one,
	// and stepped from there: the image is not reduced here (that went to the
	// box filter above), so srcH <= dst.H, a step crosses into the next source
	// row or stays in this one, and what it adds to rem stays below dst.H. This
	// is the same index as scaleIdx(y-dst.Y, srcH, dst.H), without a 128-bit
	// division per row.
	sy, rem := scaleStart(eff.Y-dst.Y, srcH, dst.H)
	back := dst.H - srcH // what rem must reach for the next source row to start

	// The bytes of a source row that the visible columns are drawn from.
	// Every column visible is the common case, and then it is the whole row.
	spanFrom, spanTo := 0, srcW*4
	if eff.X != dst.X || eff.W != dst.W {
		spanFrom = scaleIdx(eff.X-dst.X, srcW, dst.W) * 4
		spanTo = (scaleIdx(eff.X-dst.X+eff.W-1, srcW, dst.W) + 1) * 4
	}
	scan := opaqueScan
	// The rectangles are read through pointers, which the compiler reloads after
	// every call that might write them; the loop wants them in registers.
	effX, effY, effW := eff.X, eff.Y, eff.W
	endY := effY + eff.H
	width4 := p.Width * 4
	buf, swap := p.Buf, p.swap
	x4, w4 := effX*4, effW*4
	span := srcW * 4

	for y := effY; y < endY; y++ {
		if y > effY {
			if rem >= back {
				rem -= back
				sy++
			} else {
				rem += srcH
			}
		}
		srcRow := sy * span
		dstRow := y * width4
		lo := dstRow + x4
		hi := lo + w4

		// A repeat is settled before anything is read from the source. prevSY
		// only holds a source row that was written whole, so matching it proves
		// the row is opaque as well as already built -- re-scanning its alphas
		// would be half the bytes of the blit spent proving what is known.
		if sy == prevSY && prevRow >= 0 {
			copy(buf[lo:hi], buf[prevRow+x4:prevRow+x4+w4])
			prevRow = dstRow
			continue
		}

		// A fully opaque row replaces what was underneath, so it can be written
		// without consulting it. A row with any translucency cannot: the result
		// depends on the ground, which differs from row to row.
		// A BGRA painter takes neither verbatim path: both copy source bytes as
		// they are, which would leave red and blue exchanged.
		// Only the source units the visible columns come from are read: the
		// others are never copied, and reading them made the cost of a row the
		// width of the source, however little of it shows.
		if !swap && scan != nil {
			scan(spanTo - spanFrom)
		}
		if !swap && rowOpaque(src[srcRow+spanFrom:srcRow+spanTo]) {
			scaleRow(buf[lo:hi], src[srcRow:srcRow+span], cols)
			prevRow, prevSY = dstRow, sy
			continue
		}

		p.blendImageRow(dst, eff, src, srcW, srcRow, dstRow)
		prevRow, prevSY = -1, -1
	}
}

// DrawImage maps the image onto the cell grid: each cell takes the colour of
// the source pixel it lands on, as a full-block glyph — which is what
// CellPainter.PutPixel already means by a pixel. Implements ImagePainter.
//
// A terminal cannot show an image, so this is the same honest degradation
// PutPixel already makes — a coloured cell rather than nothing at all.
func (p *CellPainter) DrawImage(dst Rect, src []byte, srcW, srcH int) {
	if srcW <= 0 || srcH <= 0 || dst.W <= 0 || dst.H <= 0 {
		return
	}
	if !pixelsFit(len(src), srcW, srcH) {
		return
	}
	// Only the cells the grid and the clip let through are visited: dst may be
	// far larger than the grid.
	// Walked in SURFACE coordinates, see CellPainter.StrokeRect: the visible part in
	// the caller's coordinates loses the unit at the top of the int range.
	dst = shiftRect(p.off, dst)
	off, far := p.off, p.far
	p.off, p.far = nil, false
	defer func() { p.off, p.far = off, far }()
	v := p.visible(dst)
	for y := v.Y; y < v.Y+v.H; y++ {
		sy := scaleIdx(y-dst.Y, srcH, dst.H)
		for x := v.X; x < v.X+v.W; x++ {
			sOff := (sy*srcW + scaleIdx(x-dst.X, srcW, dst.W)) * 4
			c := RGBA{R: src[sOff], G: src[sOff+1], B: src[sOff+2], A: src[sOff+3]}
			if c.A == 0 {
				continue
			}
			// PutPixel already promotes a pixel to a filled cell and applies
			// the clip and translation; going through it keeps one definition
			// of what a pixel means on a grid.
			p.PutPixel(x, y, c)
		}
	}
}

// scaleRow writes one destination row by nearest-neighbour sampling of one
// source row. Both are RGBA. cols holds, for each destination pixel, the byte
// offset of its source pixel (see scaleCols); the caller guarantees dst has
// 4*len(cols) bytes and every offset leaves four bytes in src.
func scaleRow(dst, src []byte, cols []int) {
	// One pixel is one 32-bit load and store: copy of a four byte window the
	// compiler cannot prove is four bytes long calls memmove for every pixel.
	i := 0
	for ; i+2 <= len(cols); i += 2 {
		a := binary.LittleEndian.Uint32(src[cols[i]:])
		b := binary.LittleEndian.Uint32(src[cols[i+1]:])
		binary.LittleEndian.PutUint64(dst[i*4:], uint64(a)|uint64(b)<<32)
	}
	if i < len(cols) {
		binary.LittleEndian.PutUint32(dst[i*4:], binary.LittleEndian.Uint32(src[cols[i]:]))
	}
}

// scaleCols returns, for each of the w columns from x0 of a row scaled from srcW
// to dstW, the byte offset in a source row of the pixel it takes. Every row of
// one image takes the same columns, so they are found once and each row is then
// a gather, with no division and no chain of steps from one pixel to the next.
// The slice is built in *buf, which a call takes from colsPool and gives back, so
// that two goroutines drawing on one painter never share it.
func scaleCols(buf *[]int, srcW, dstW, x0, w int) []int {
	if cap(*buf) < w {
		*buf = make([]int, w)
	}
	cols := (*buf)[:w]
	fillCols(cols, srcW, dstW, x0)
	return cols
}

// fillCols is scaleCols into a slice the caller owns: one entry per column.
func fillCols(cols []int, srcW, dstW, x0 int) {
	q, rem := scaleStart(x0, srcW, dstW)
	back := dstW - srcW
	for i := range cols {
		if i > 0 {
			if rem >= back {
				rem -= back
				q++
			} else {
				rem += srcW
			}
		}
		cols[i] = q * 4
	}
}

// rowOpaque reports whether every pixel of an RGBA row is fully opaque, which
// is what makes a wholesale copy equivalent to compositing it.
//
// The directive is not decoration. Inlined into the loop above -- which grew
// when the clip stopped being tested per pixel -- this scan measured 1,152,535
// ns/op on a full 1000x700 blit; kept out of line, the SAME code measures
// 238,252. The body is a tight strided scan whose cost lives entirely in
// register allocation, and folding it into an already register-hungry loop is
// what wrecks it. Remove the directive and the benchmark says so immediately.
//
//go:noinline
func rowOpaque(row []byte) bool {
	// A little-endian 64-bit load holds two pixels, their alphas the bytes under
	// alphaPair. Four loads are ANDed into one test per round (eight pixels, 32
	// bytes), so the cost is a handful of word operations per round and does not
	// hang on how a one-byte loop is laid out against a cache-line boundary.
	// The loads are unaligned, which every target this package builds for allows.
	const alphaPair = 0xFF000000FF000000
	i := 0
	for ; i+32 <= len(row); i += 32 {
		w := binary.LittleEndian.Uint64(row[i:]) & binary.LittleEndian.Uint64(row[i+8:]) &
			binary.LittleEndian.Uint64(row[i+16:]) & binary.LittleEndian.Uint64(row[i+24:])
		if w&alphaPair != alphaPair {
			return false
		}
	}
	for ; i+8 <= len(row); i += 8 {
		if binary.LittleEndian.Uint64(row[i:])&alphaPair != alphaPair {
			return false
		}
	}
	// A last pixel, or the first four bytes of a partial one.
	for ; i+4 <= len(row); i += 4 {
		if row[i+3] != 0xFF {
			return false
		}
	}
	return true
}

// opaqueScan, when set, is told how many bytes of a source row are read to decide
// whether it is opaque (a test seam: the scan follows the visible columns, not the
// width of the source).
var opaqueScan func(n int)
