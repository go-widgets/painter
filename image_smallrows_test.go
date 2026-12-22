package painter

import (
	"bytes"
	"runtime"
	"strings"
	"testing"
)

// The opaque icon loop that DrawImage tries first (smallOpaqueRows) must paint
// what drawImageSmall paints, for every placement: whole, cut on any side,
// stretched on either axis, opaque or with one translucent pixel in any row.
func TestSmallOpaqueRowsPaintsWhatDrawImageSmallPaints(t *testing.T) {
	const W, H = 12, 10
	pic := func(srcW, srcH, translucentRow int) []byte {
		s := make([]byte, srcW*srcH*4)
		for i := range s {
			s[i] = byte(i*7 + 3)
		}
		for i := 3; i < len(s); i += 4 {
			s[i] = 0xFF
		}
		if translucentRow >= 0 {
			s[(translucentRow*srcW+srcW/2)*4+3] = 0x80
		}
		return s
	}
	for _, sz := range [][4]int{{4, 4, 4, 4}, {4, 4, 8, 8}, {4, 4, 4, 9}, {3, 5, 7, 5}, {4, 2, 5, 7}, {1, 1, 3, 3}, {2, 2, 8, 4}, {4, 4, 11, 4}} {
		srcW, srcH, dstW, dstH := sz[0], sz[1], sz[2], sz[3]
		for _, at := range [][2]int{{0, 0}, {2, 3}, {-1, 0}, {0, -2}, {W - 3, 0}, {0, H - 4}, {-3, -2}, {W - 2, H - 3}} {
			for tr := -1; tr < srcH; tr++ {
				src := pic(srcW, srcH, tr)
				dst := Rect{X: at[0], Y: at[1], W: dstW, H: dstH}
				x0, y0 := max(dst.X, 0), max(dst.Y, 0)
				x1, y1 := min(dst.X+dst.W, W), min(dst.Y+dst.H, H)
				if x1 <= x0 || y1 <= y0 || x1-x0 > smallCols {
					continue
				}
				eff := Rect{X: x0, Y: y0, W: x1 - x0, H: y1 - y0}
				fill := func(b []byte) {
					for i := range b {
						b[i] = byte(i*13 + 1)
					}
				}
				want := NewPixelPainter(make([]byte, W*H*4), W, H)
				fill(want.Buf)
				want.drawImageSmall(&dst, &eff, src, srcW, srcH)
				got := NewPixelPainter(make([]byte, W*H*4), W, H)
				fill(got.Buf)
				got.DrawImage(dst, src, srcW, srcH)
				if !bytes.Equal(got.Buf, want.Buf) {
					t.Errorf("src %dx%d at %v, dst %dx%d, translucent row %d: DrawImage differs from drawImageSmall", srcW, srcH, at, dstW, dstH, tr)
				}
			}
		}
	}
}

// The loop is taken for an icon shown whole from its own corner and only then: a
// picture cut on the left or the top never reaches it. Each opaque source row is
// read once by it and, if it gives up, again by drawImageSmall.
func TestSmallOpaqueRowsIsTakenOnlyForAWholeIcon(t *testing.T) {
	src := make([]byte, 4*4*4)
	for i := range src {
		src[i] = 0xFF
	}
	scans := func(dst Rect) int {
		n := 0
		opaqueScan = func(int) { n++ }
		defer func() { opaqueScan = nil }()
		NewPixelPainter(make([]byte, 8*8*4), 8, 8).DrawImage(dst, src, 4, 4)
		return n
	}
	if got := scans(Rect{W: 8, H: 8}); got != 4 {
		t.Errorf("whole icon: %d row scans, want 4", got)
	}
	// Scan parity with the generic path: one scan per distinct source row, each
	// over the whole row (srcW*4 bytes), as rowOpaque does.
	bytes := 0
	opaqueScan = func(n int) { bytes += n }
	NewPixelPainter(make([]byte, 8*8*4), 8, 8).DrawImage(Rect{W: 8, H: 8}, src, 4, 4)
	opaqueScan = nil
	if bytes != 4*4*4 {
		t.Errorf("whole icon: %d bytes scanned, want %d", bytes, 4*4*4)
	}
	src[3] = 0x80 // the first row is translucent: the loop gives up and drawImageSmall reads it all again
	// One scan by the loop, then drawImageSmall: a translucent row is blended, so
	// the second destination row of it is scanned again (5 scans), 6 in all.
	if got := scans(Rect{W: 8, H: 8}); got != 1+5 {
		t.Errorf("translucent first row: %d row scans, want 6", got)
	}
}

// The whole-icon test in DrawImage (no rectangle work for an icon inside the
// surface and the clip) must paint what the hardened path paints, at every edge
// of the test: touching or crossing the surface, touching or crossing a clip,
// narrower or shorter than the source, wider than smallCols, translucent, and
// at coordinates around zero, +-smallDim and the int range.
func TestDrawImageWholeIconMatchesHardPath(t *testing.T) {
	const W, H = 12, 10
	mk := func(srcW, srcH int, translucent bool) []byte {
		s := make([]byte, srcW*srcH*4)
		for i := range s {
			s[i] = byte(i*5 + 1)
		}
		for i := 3; i < len(s); i += 4 {
			s[i] = 0xFF
		}
		if translucent {
			s[(srcH-1)*srcW*4+3] = 0x40
		}
		return s
	}
	fill := func(b []byte) {
		for i := range b {
			b[i] = byte(i*13 + 1)
		}
	}
	clips := []*Rect{nil, {X: 0, Y: 0, W: W, H: H}, {X: 2, Y: 1, W: 6, H: 6}, {X: 3, Y: 3, W: 4, H: 4}}
	sizes := [][4]int{{4, 4, 4, 4}, {4, 4, 8, 8}, {4, 4, 3, 4}, {4, 4, 4, 3}, {2, 2, 9, 2}, {1, 1, 12, 1}, {3, 3, 11, 9}}
	xs := []int{0, 1, 2, 4, 8, 9, 11, 12, -1, smallDim - 1, smallDim, -smallDim, -smallDim - 1, maxInt, minInt}
	for _, sz := range sizes {
		for _, tr := range []bool{false, true} {
			src := mk(sz[0], sz[1], tr)
			for _, cl := range clips {
				for _, x := range xs {
					for _, y := range []int{0, 1, 3, 6, -1, 9, 10, maxInt, minInt} {
						dst := Rect{X: x, Y: y, W: sz[2], H: sz[3]}
						want := NewPixelPainter(make([]byte, W*H*4), W, H)
						got := NewPixelPainter(make([]byte, W*H*4), W, H)
						fill(want.Buf)
						fill(got.Buf)
						if cl != nil {
							want.PushClip(*cl)
							got.PushClip(*cl)
						}
						want.drawImageHard(dst, src, sz[0], sz[1])
						got.DrawImage(dst, src, sz[0], sz[1])
						if !bytes.Equal(got.Buf, want.Buf) {
							t.Fatalf("src %dx%d translucent=%v dst %v clip %v: DrawImage differs from drawImageHard", sz[0], sz[1], tr, dst, cl)
						}
					}
				}
			}
		}
	}
}

const (
	maxInt = int(^uint(0) >> 1)
	minInt = -maxInt - 1
)

// A picture shown at its own width, cut only at the top or the bottom, goes
// straight to drawImageSame, small or not: both paint the same pixels, so the
// caller of the row scan is what tells them apart.
func TestSameWidthPictureGoesToDrawImageSame(t *testing.T) {
	var callers []string
	opaqueScan = func(int) {
		pc, _, _, _ := runtime.Caller(1)
		callers = append(callers, runtime.FuncForPC(pc).Name())
	}
	defer func() { opaqueScan = nil }()
	for _, w := range []int{4, smallCols + 4} {
		src := make([]byte, w*4*4)
		for i := range src {
			src[i] = 0xFF
		}
		callers = callers[:0]
		NewPixelPainter(make([]byte, 64*8*4), 64, 8).DrawImage(Rect{Y: -2, W: w, H: 8}, src, w, 4)
		if len(callers) == 0 {
			t.Fatalf("width %d: no row scan", w)
		}
		for _, c := range callers {
			if !strings.HasSuffix(c, ".drawImageSame") {
				t.Errorf("width %d: rows scanned by %s, want drawImageSame", w, c)
			}
		}
	}
}

// A picture shown at its own size is read once by blitExact and, when a row is
// translucent, again row by row by drawImageSame.
func TestBlitExactGivesUpOnATranslucentRow(t *testing.T) {
	src := make([]byte, 4*4*4)
	for i := range src {
		src[i] = 0xFF
	}
	n := 0
	opaqueScan = func(int) { n++ }
	defer func() { opaqueScan = nil }()
	NewPixelPainter(make([]byte, 8*8*4), 8, 8).DrawImage(Rect{W: 4, H: 4}, src, 4, 4)
	if n != 4 {
		t.Errorf("opaque 1:1 icon: %d row scans, want 4", n)
	}
	n = 0
	src[3] = 0x80
	p := NewPixelPainter(make([]byte, 8*8*4), 8, 8)
	p.DrawImage(Rect{W: 4, H: 4}, src, 4, 4)
	if n != 1+4 {
		t.Errorf("translucent first row: %d row scans, want 5", n)
	}
}
