package painter

import "testing"

// The two fast paths give the pixels of the general ones, so the seams are what
// shows they are taken, and only where they apply.
func TestBoxFastPathsAreTaken(t *testing.T) {
	grouped, direct := 0, 0
	boxRowGrouped = func() { grouped++ }
	boxRowDirect = func(n int) { direct += n }
	defer func() { boxRowGrouped, boxRowDirect = nil, nil }()

	for _, c := range []struct {
		name           string
		sw, sh, dw, dh int
		alpha          byte
		swap           bool
		grouped        int
		direct         int
	}{
		{"whole columns, uneven rows", 8, 9, 4, 6, 0xFF, false, 6, 24},
		{"whole columns, one source row each", 8, 3, 4, 6, 0xFF, false, 3, 24},
		{"uneven columns", 9, 9, 6, 6, 0xFF, false, 0, 36},
		{"uneven columns, rows stretched", 9, 3, 6, 6, 0xFF, false, 0, 36},
		{"whole blocks", 8, 8, 4, 4, 0xFF, false, 0, 16},
		{"translucent", 8, 8, 4, 4, 0x80, false, 0, 0},
		{"swapped channels", 8, 8, 4, 4, 0xFF, true, 0, 0},
	} {
		grouped, direct = 0, 0
		src := make([]byte, c.sw*c.sh*4)
		for i := range src {
			src[i] = c.alpha
		}
		p := NewPixelPainter(make([]byte, c.dw*c.dh*4), c.dw, c.dh)
		p.swap = c.swap
		r := Rect{W: c.dw, H: c.dh}
		p.drawImageBox(r, r, src, c.sw, c.sh)
		if grouped != c.grouped || direct != c.direct {
			t.Errorf("%s: %d grouped rows, %d direct pixels, want %d and %d", c.name, grouped, direct, c.grouped, c.direct)
		}
	}
}
