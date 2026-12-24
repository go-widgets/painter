package painter

import (
	"bytes"
	"testing"
)

// TestScaleStartStepsLikeScaleIdx walks the source row the way DrawImage does,
// from the first visible row on, and compares each with scaleIdx.
func TestScaleStartStepsLikeScaleIdx(t *testing.T) {
	for _, c := range [][2]int{{1, 1}, {1, 7}, {3, 7}, {7, 7}, {5, 6}, {6, 5 + 1}, {350, 700}, {13, 1000}, {999, 1000}} {
		n, d := c[0], c[1]
		for first := 0; first < d; first += 1 + d/9 {
			sy, rem := scaleStart(first, n, d)
			back := d - n
			for i := first; i < d; i++ {
				if i > first {
					if rem >= back {
						rem -= back
						sy++
					} else {
						rem += n
					}
				}
				if want := scaleIdx(i, n, d); sy != want {
					t.Fatalf("n=%d d=%d first=%d row %d: stepped %d, scaleIdx %d", n, d, first, i, sy, want)
				}
			}
		}
	}
}

// TestDrawImageRowsMatchScaleIdx draws enlarged images through a clip and a
// translation and compares them with a per-pixel nearest-neighbour reference.
func TestDrawImageRowsMatchScaleIdx(t *testing.T) {
	const w, h = 40, 36
	for _, sz := range [][4]int{{5, 4, 5, 4}, {5, 4, 9, 7}, {3, 3, 40, 36}, {1, 1, 17, 11}, {7, 5, 8, 9}, {6, 6, 61, 50}} {
		srcW, srcH, dw, dh := sz[0], sz[1], sz[2], sz[3]
		src := make([]byte, srcW*srcH*4)
		for i := range src {
			src[i] = byte(i*37 + 11)
		}
		for i := 3; i < len(src); i += 4 {
			src[i] = 0xFF
			if (i/4)%5 == 2 {
				src[i] = 0x80 // a translucent pixel in some rows, opaque rows in the others
			}
		}
		dst := Rect{X: -3, Y: -4, W: dw, H: dh}
		got := make([]byte, 4*w*h)
		want := make([]byte, 4*w*h)
		for i := range got {
			got[i], want[i] = byte(i), byte(i)
		}
		pg, pw := NewPixelPainter(got, w, h), NewPixelPainter(want, w, h)
		pg.PushClip(Rect{X: 2, Y: 3, W: 30, H: 25})
		pw.PushClip(Rect{X: 2, Y: 3, W: 30, H: 25})
		pg.DrawImage(dst, src, srcW, srcH)
		for y := 0; y < dh; y++ {
			for x := 0; x < dw; x++ {
				o := (scaleIdx(y, srcH, dh)*srcW + scaleIdx(x, srcW, dw)) * 4
				pw.PutPixel(dst.X+x, dst.Y+y, RGBA{R: src[o], G: src[o+1], B: src[o+2], A: src[o+3]})
			}
		}
		if !bytes.Equal(got, want) {
			t.Errorf("DrawImage %dx%d into %dx%d differs from the per-pixel reference", srcW, srcH, dw, dh)
		}
	}
}
