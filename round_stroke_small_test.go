package painter

import "testing"

// wholeBoxes is the pixels of the corner boxes of the rings 0..n-1 of the four
// corners of a stroke of radius rad0 (every box in view).
func wholeBoxes(rad0, n int) int {
	total := 0
	for i := 0; i < n; i++ {
		total += 4 * (rad0 - i) * (rad0 - i)
	}
	return total
}

// walkedByStroke is the pixels the corner arcs of one stroke walk, in view.
func walkedByStroke(size, radius, lineW int) int {
	walked := 0
	arcPixels = func(n int) { walked += n }
	defer func() { arcPixels = nil }()
	p := NewPixelPainter(make([]byte, size*size*4), size, size)
	p.StrokeRoundRect(Rect{X: 5, Y: 5, W: size - 10, H: size - 10}, radius, RGBA{R: 1, A: 200}, lineW)
	return walked
}

// A small corner (the usual widget border) is walked whole, a large one by its
// band; the line sits on the number of pixels in the boxes of the rings of a
// corner, from both sides.
func TestStrokeRoundRectWalksSmallCornersWholeAndLargeOnesByBand(t *testing.T) {
	for _, tc := range []struct {
		radius, lineW int
		whole         bool
	}{
		{6, 1, true},
		{6, 5, true},
		{40, 10, true},  // 10 rings * 1600 = 16000 <= 16384
		{40, 11, false}, // 11 rings * 1600 > 16384
		{128, 1, true},  // 16384 exactly
		{129, 1, false}, // 16641
		{60, 20, false}, // the thick border
		{0, 3, true},    // no arc at all: nothing walked either way
		{-5, 3, true},   // likewise
	} {
		rad0 := max(tc.radius, 0)
		got := walkedByStroke(300, tc.radius, tc.lineW)
		want := wholeBoxes(rad0, min(tc.lineW, max(rad0, 1)))
		switch {
		case rad0 == 0:
			if got != 0 {
				t.Errorf("radius %d lineW %d: walked %d pixels, want none", tc.radius, tc.lineW, got)
			}
		case tc.whole && got != want:
			t.Errorf("radius %d lineW %d: walked %d pixels, want the whole boxes %d", tc.radius, tc.lineW, got, want)
		case !tc.whole && got >= want/2:
			t.Errorf("radius %d lineW %d: walked %d pixels, want the band, well below the whole boxes %d", tc.radius, tc.lineW, got, want)
		}
	}
}

// What is painted does not depend on the walk: both sides of every limit of the
// whole-box path equal the ring loop.
func TestStrokeRoundRectSmallAndBandPathsEqualTheRingLoop(t *testing.T) {
	c := RGBA{R: 200, G: 40, B: 90, A: 0xC0}
	for _, tc := range []struct{ radius, lineW int }{
		{6, 1}, {6, 5}, {6, 40}, {40, 10}, {40, 11}, {128, 1}, {129, 1}, {128, 2}, {1, 1}, {2, 3},
	} {
		for _, clip := range []*Rect{nil, {X: 3, Y: 4, W: 60, H: 50}} {
			if !strokeRoundCase(300, 300, clip, 0, 0, Rect{X: 5, Y: 5, W: 290, H: 290}, tc.radius, c, tc.lineW) {
				t.Errorf("radius %d lineW %d clip %v: differs from the ring loop", tc.radius, tc.lineW, clip)
			}
		}
	}
}
