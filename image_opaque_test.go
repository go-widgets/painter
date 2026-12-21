package painter

import "testing"

// rowOpaque must agree with the plain scan for every row length, whichever
// pixel is not opaque (the unrolled rounds and the tail both have to see it).
func TestRowOpaqueSeesEveryPixel(t *testing.T) {
	for px := 0; px <= 40; px++ {
		row := make([]byte, px*4)
		for i := range row {
			row[i] = 0xFF
		}
		if !rowOpaque(row) {
			t.Fatalf("%d opaque pixels: reported not opaque", px)
		}
		// Bytes other than the alpha never matter.
		for i := 0; i < len(row); i += 4 {
			row[i] = 0
		}
		if !rowOpaque(row) {
			t.Fatalf("%d pixels, colour bytes cleared: reported not opaque", px)
		}
		for hole := 0; hole < px; hole++ {
			row[hole*4+3] = 0xFE
			if rowOpaque(row) {
				t.Fatalf("%d pixels, pixel %d translucent: reported opaque", px, hole)
			}
			row[hole*4+3] = 0xFF
		}
	}
}
