package painter

import "encoding/binary"

// smallOpaqueRows draws n rows of a small picture shown from its own top-left
// corner and fully visible (the icon case) when every source row it reads is
// opaque, and says whether it did. It is a leaf over a few values, so its row
// loop keeps everything in registers; on false (a translucent row) the caller
// redraws the whole thing by drawImageSmall, which is safe because the rows
// already written are opaque overwrites.
func smallOpaqueRows(p *PixelPainter, dst *Rect, src []byte, n, srcW, srcH int) bool {
	buf := p.Buf
	width4 := p.Width * 4
	lo := dst.Y*width4 + dst.X*4
	w4 := dst.W * 4
	dstW, dstH := dst.W, dst.H
	span := srcW * 4
	back := dstH - srcH
	stepBack := dstW - srcW
	stepFwd := dstW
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
		q, r := 0, 0
		for i := 0; i+4 <= len(d); i += 4 {
			binary.LittleEndian.PutUint32(d[i:], binary.LittleEndian.Uint32(row[q*4:]))
			t := r - stepBack
			mask := t >> 63
			r = t + (mask & stepFwd)
			q += 1 + mask
		}
		prevRow, prevSY = lo, sy
		lo += width4
	}
	return true
}
