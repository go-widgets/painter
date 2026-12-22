package painter

import (
	"bytes"
	"testing"
)

// Deciding that a source row is opaque, so that it can be copied, read the whole
// row for every destination row: a translucent pixel two million columns right of
// the surface multiplied the paint cost by the source width. Only the source
// units the visible columns come from are read.
func TestDrawImageReadsOnlyTheVisibleSpanOfASourceRow(t *testing.T) {
	const srcW = 1 << 20
	const w, h = 64, 48
	src := make([]byte, srcW*4)
	for i := range src {
		src[i] = 0xFF
	}
	dst := Rect{W: srcW, H: h}
	opaque := NewPixelPainter(make([]byte, w*h*4), w, h)
	opaque.DrawImage(dst, src, srcW, 1)

	src[len(src)-1] = 0xFE // the last pixel, a million columns right of the surface
	scanned := 0
	opaqueScan = func(n int) { scanned += n }
	defer func() { opaqueScan = nil }()
	off := NewPixelPainter(make([]byte, w*h*4), w, h)
	off.DrawImage(dst, src, srcW, 1)
	if !bytes.Equal(opaque.Buf, off.Buf) {
		t.Error("an off-screen translucent pixel changed what is painted")
	}
	// h rows of w pixels (4 bytes) at most, with a source unit of slack.
	if limit := h * (w + 2) * 4; scanned > limit {
		t.Errorf("scanned %d source bytes for %d rows of %d columns, want at most %d", scanned, h, w, limit)
	}

	// A picture at its own width, every column visible, reads each row once whole.
	one := make([]byte, 5*3*4)
	for i := range one {
		one[i] = 0xFF
	}
	scanned = 0
	NewPixelPainter(make([]byte, 5*3*4), 5, 3).DrawImage(Rect{W: 5, H: 3}, one, 5, 3)
	if scanned != 3*5*4 {
		t.Errorf("same width: scanned %d bytes, want %d", scanned, 3*5*4)
	}

	// The same with a stretch (several destination columns per source unit) and
	// a visible span that does not start at the left edge: the first and the last
	// visible source unit are both inside the scan.
	src = make([]byte, 40*4)
	for i := range src {
		src[i] = 0xFF
	}
	src[3] = 0x80      // first source unit, off the visible span
	src[39*4+3] = 0x80 // last source unit, off the visible span
	dst = Rect{X: -100, Y: 0, W: 4000, H: 3}
	scanned = 0
	st := NewPixelPainter(make([]byte, 20*3*4), 20, 3)
	st.DrawImage(dst, src, 40, 1)
	if scanned == 0 || scanned > 3*2*4 {
		t.Errorf("stretch: scanned %d bytes", scanned)
	}
	// The same on a surface of 6 columns, the path of a few visible columns, which
	// reads the source units of its span only: 3 rows, 2 units of 4 bytes at most.
	scanned = 0
	NewPixelPainter(make([]byte, 6*3*4), 6, 3).DrawImage(dst, src, 40, 1)
	if scanned == 0 || scanned > 3*2*4 {
		t.Errorf("stretch, few columns: scanned %d bytes", scanned)
	}
	// a translucent unit INSIDE the span still takes the blending path
	src[(100/100)*4+3] = 0x80 // source unit 1: columns 100..199 of dst, i.e. x 0..99 of the surface
	st2 := NewPixelPainter(make([]byte, 20*3*4), 20, 3)
	st2.DrawImage(dst, src, 40, 1)
	if st2.Buf[3] == 0xFF && st2.Buf[0] == 0xFF {
		// opaque white would mean the translucent unit was copied as opaque
		t.Error("a translucent source unit inside the visible span was treated as opaque")
	}
}
