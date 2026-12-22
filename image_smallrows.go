package painter

import "encoding/binary"

// smallOpaqueRows draws a small picture, scaled up from srcW x srcH to dstW x
// dstH and fully visible with its top-left pixel at byte offset lo of the
// surface (the icon case), when every source row it reads is opaque, and says
// whether it did. Everything is a scalar, nine words in all, so that the call
// passes them in registers and nothing is addressed or spilled. It is a leaf
// over a few values, so its row loop keeps everything in registers; on false (a translucent row) the caller
// redraws the whole thing by drawImageSmall, which is safe because the rows
// already written are opaque overwrites.
func smallOpaqueRows(p *PixelPainter, src []byte, lo, dstW, dstH, srcW, srcH int) bool {
	buf := p.Buf
	width4 := p.Width * 4
	n := dstH
	w4 := dstW * 4
	span := srcW * 4
	back := dstH - srcH
	stepBack := dstW - srcW
	scan := opaqueScan
	sy, rem := 0, 0
	prevRow, prevSY := -1, -1
	for y := 0; y < n; y++ {
		if y > 0 {
			if rem >= back {
				rem -= back
				sy++
			} else {
				rem += srcH
			}
		}
		d := buf[lo : lo+w4]
		if sy == prevSY {
			copy(d, buf[prevRow:prevRow+w4])
			prevRow = lo
			lo += width4
			continue
		}
		if scan != nil {
			scan(span)
		}
		row := src[sy*span : sy*span+span]
		if !smallOpaque(row) {
			return false
		}
		if k := dstW / srcW; k*srcW == dstW {
			repeatRow(d, row, k)
		} else {
			walkRow(d, row, srcW, stepBack)
		}
		prevRow, prevSY = lo, sy
		lo += width4
	}
	return true
}

// blitExact draws a picture shown at its own size, fully visible, with its
// top-left pixel at byte offset lo of the surface, when every row is opaque,
// and says whether it did: the 1:1 icon. Like smallOpaqueRows it takes
// scalars and gives up on the first translucent row, which the caller then
// draws by the general path (the rows before it were opaque overwrites).
func blitExact(p *PixelPainter, src []byte, lo, w, h int) bool {
	buf := p.Buf
	width4 := p.Width * 4
	w4 := w * 4
	scan := opaqueScan
	for y := 0; y < h; y++ {
		row := src[y*w4 : y*w4+w4]
		if scan != nil {
			scan(w4)
		}
		if !rowOpaque(row) {
			return false
		}
		copy(buf[lo:lo+w4], row)
		lo += width4
	}
	return true
}

// repeatRow fills d, whole pixels, with each pixel of row k times over: the
// walk of walkRow when the width is a whole multiple of the source's, where the
// source pixel of column x is x/k and no remainder has to be carried. The
// picture is wider than its source (DrawImage sends a same-width one elsewhere),
// so k is 2 or more.
//
//go:noinline
func repeatRow(d, row []byte, k int) {
	if k == 2 {
		for len(row) >= 4 && len(d) >= 8 {
			v := uint64(binary.LittleEndian.Uint32(row))
			binary.LittleEndian.PutUint64(d, v|v<<32)
			row = row[4:]
			d = d[8:]
		}
		return
	}
	// From here k is 3 or more: the first three copies are written outright, and
	// the loop below adds the rest. A pair would need its own loop, which is
	// the one above.
	k4 := k * 4
	for len(row) >= 4 && len(d) >= 12 {
		v := binary.LittleEndian.Uint32(row)
		binary.LittleEndian.PutUint32(d, v)
		binary.LittleEndian.PutUint32(d[4:], v)
		binary.LittleEndian.PutUint32(d[8:], v)
		for i := 12; i+4 <= k4 && i+4 <= len(d); i += 4 {
			binary.LittleEndian.PutUint32(d[i:], v)
		}
		row = row[4:]
		d = d[k4:]
	}
}

// walkRow fills d, whole pixels, from the pixels of row, stepping the source
// pixel as fillCols does: t is the remainder less stepBack, and the step is
// taken when it is not negative. It is a function of its own, and not inlined,
// because inside smallOpaqueRows the loop had more live values than registers
// and every pixel went through the stack; the next t is chosen between two sums
// computed beside it, so a pixel adds two cycles to the chain that carries t.
//
//go:noinline
func walkRow(d, row []byte, srcW, stepBack int) {
	q, t := 0, -stepBack
	for len(d) >= 4 {
		binary.LittleEndian.PutUint32(d, binary.LittleEndian.Uint32(row[q*4:]))
		d = d[4:]
		q += 1 + t>>63
		a, b := t-stepBack, t+srcW
		if t < 0 {
			a = b
		}
		t = a
	}
}
