package painter

import (
	"math"
	"math/big"
	"testing"
)

func TestScaleIdxIsExact(t *testing.T) {
	cases := [][3]int{{0, 5, 7}, {6, 5, 7}, {3, 1, 4}, {math.MaxInt - 1, 3, math.MaxInt}, {math.MaxInt / 2, math.MaxInt / 3, math.MaxInt}, {math.MaxInt / 5, math.MaxInt / 3, math.MaxInt / 2}}
	for _, c := range cases {
		i, n, d := c[0], c[1], c[2]
		p := new(big.Int).Mul(big.NewInt(int64(i)), big.NewInt(int64(n)))
		want := p.Div(p, big.NewInt(int64(d))).Int64()
		if got := scaleIdx(i, n, d); int64(got) != want {
			t.Errorf("scaleIdx(%d,%d,%d) = %d, want %d", i, n, d, got, want)
		}
	}
}

func TestPixelsFit(t *testing.T) {
	for _, c := range []struct {
		n, w, h int
		want    bool
	}{{16, 2, 2, true}, {15, 2, 2, false}, {0, 0, 4, true}, {0, 1, 4, false}, {16, math.MaxInt/2 + 1, 4, false}, {16, 4, math.MaxInt/2 + 1, false}} {
		if got := pixelsFit(c.n, c.w, c.h); got != c.want {
			t.Errorf("pixelsFit(%d,%d,%d) = %v", c.n, c.w, c.h, got)
		}
	}
}

func TestRowFits(t *testing.T) {
	for _, c := range []struct {
		row, stride, w, n int
		want              bool
	}{{0, 4, 4, 4, true}, {1, 4, 4, 8, true}, {1, 4, 4, 7, false}, {2, math.MaxInt / 2, 2, 100, false}, {3, math.MaxInt / 2, 2, 100, false},
		{1, math.MaxInt, math.MaxInt, math.MaxInt, false}, {0, 1, math.MaxInt, math.MaxInt, true}} {
		if got := rowFits(c.row, c.stride, c.w, c.n); got != c.want {
			t.Errorf("rowFits%v = %v, want %v", c, got, c.want)
		}
	}
	// the carry branch: row*stride is a valid uint64 and adding w overflows it.
	if rowFits(2, math.MaxInt, 2, math.MaxInt) {
		t.Error("carry not refused")
	}
}

func TestVisibleRect(t *testing.T) {
	off := []offset{{dx: 2, dy: 3}}
	clip := []Rect{{X: 4, Y: 4, W: 3, H: 2}}
	if got := visibleRect(nil, nil, 10, 8, Rect{X: -5, Y: -5, W: math.MaxInt, H: math.MaxInt}); got != (Rect{W: 10, H: 8}) {
		t.Errorf("surface cut: %+v", got)
	}
	if got := visibleRect(nil, nil, 10, 8, Rect{X: 20, W: 3, H: 3}); got != (Rect{}) {
		t.Errorf("outside: %+v", got)
	}
	// translated and clipped: the result is in the caller's coordinates.
	got := visibleRect(off, clip, 10, 8, Rect{X: -100, Y: -100, W: 1000, H: 1000})
	if got != (Rect{X: 2, Y: 1, W: 3, H: 2}) {
		t.Errorf("clip+offset: %+v", got)
	}
}

// ringsNaive is the loop the primitives used to run: every ring, every cell.
func ringsNaive(r Rect, n int, put func(x, y int)) {
	for i := 0; i < n; i++ {
		x0, y0, x1, y1 := r.X+i, r.Y+i, r.X+r.W-1-i, r.Y+r.H-1-i
		if x0 > x1 || y0 > y1 {
			return
		}
		for x := x0; x <= x1; x++ {
			put(x, y0)
			put(x, y1)
		}
		for y := y0; y <= y1; y++ {
			put(x0, y)
			put(x1, y)
		}
	}
}

func TestRingSpanKeepsEveryVisibleRing(t *testing.T) {
	for rx := -3; rx <= 3; rx++ {
		for w := 0; w <= 7; w++ {
			for h := 0; h <= 7; h++ {
				for n := 0; n <= 5; n++ {
					r := Rect{X: rx, Y: rx, W: w, H: h}
					v := Rect{X: 0, Y: 0, W: 4, H: 4}
					want := map[[2]int]bool{}
					ringsNaive(r, n, func(x, y int) {
						if x >= 0 && x < 4 && y >= 0 && y < 4 {
							want[[2]int{x, y}] = true
						}
					})
					got := map[[2]int]bool{}
					lo, hi := ringSpan(r, v, n)
					ringsNaive(r, n, func(x, y int) {})
					for i := lo; i <= hi; i++ {
						ringsNaive(Rect{X: r.X + i, Y: r.Y + i, W: r.W - 2*i, H: r.H - 2*i}, 1, func(x, y int) {
							if x >= 0 && x < 4 && y >= 0 && y < 4 {
								got[[2]int{x, y}] = true
							}
						})
					}
					if len(got) != len(want) {
						t.Fatalf("r=%+v n=%d: span [%d,%d] draws %d cells, naive %d", r, n, lo, hi, len(got), len(want))
					}
					for k := range want {
						if !got[k] {
							t.Fatalf("r=%+v n=%d: span [%d,%d] misses %v", r, n, lo, hi, k)
						}
					}
				}
			}
		}
	}
}

// A ring stroke on ordinary rectangles, clipped or not, writes exactly the cells
// of the naive ring loop it replaced.
func TestStrokeRectMatchesTheRingLoopItReplaced(t *testing.T) {
	ink := RGBA{R: 200, G: 10, B: 30, A: 0xFF}
	for _, clip := range []*Rect{nil, {X: 3, Y: 2, W: 6, H: 4}} {
		for _, r := range []Rect{{X: 1, Y: 1, W: 10, H: 7}, {X: -4, Y: -3, W: 30, H: 20}, {X: 5, Y: 4, W: 2, H: 9}, {X: 0, Y: 0, W: 13, H: 9}} {
			for lw := 1; lw <= 6; lw++ {
				got := NewPixelPainter(make([]byte, 13*9*4), 13, 9)
				want := NewPixelPainter(make([]byte, 13*9*4), 13, 9)
				if clip != nil {
					got.PushClip(*clip)
					want.PushClip(*clip)
				}
				calm(t, "StrokeRect", func() { got.StrokeRect(r, ink, lw) })
				calm(t, "PutPixel ring loop", func() { ringsNaive(r, lw, func(x, y int) { want.PutPixel(x, y, ink) }) })
				if string(got.Buf) != string(want.Buf) {
					t.Fatalf("rect %+v clip %v lineW %d differs from the ring loop", r, clip, lw)
				}
			}
		}
	}
}

func TestCornerDistFloatBranchAgreesWithTheExactOne(t *testing.T) {
	// the float branch takes over past 1<<24; just below and above the seam the
	// ordering of distances against a radius must not flip.
	for _, o := range []int{cornerExact/2 - 1, cornerExact / 2, cornerExact/2 + 1, math.MaxInt / 4} {
		a, b := cornerDist(o, 0, 0, 0), cornerDist(o+1, 0, 0, 0)
		if b < a {
			t.Errorf("cornerDist not monotone at %d: %v then %v", o, a, b)
		}
	}
}

func FuzzPrimitivesOnExtremeRects(f *testing.F) {
	f.Add(-5, 0, math.MaxInt, 3, 4, 1)
	f.Add(0, 0, math.MaxInt, math.MaxInt, 4, 2)
	f.Add(math.MinInt, math.MinInt, math.MaxInt, math.MaxInt, math.MaxInt, math.MaxInt)
	f.Add(math.MaxInt-1, 2, math.MaxInt/2+1, 4, 0, -1)
	f.Fuzz(func(t *testing.T, x, y, w, h, radius, width int) {
		r := Rect{X: x, Y: y, W: w, H: h}
		ink := RGBA{R: 5, G: 6, B: 7, A: 0x90}
		mask := make([]byte, 20*16)
		img := make([]byte, 5*4*4)
		pp := NewPixelPainter(make([]byte, 13*9*4), 13, 9)
		cp := NewCellPainter(13, 9)
		pp.PushClip(Rect{X: 1, Y: 1, W: 8, H: 5})
		cp.PushClip(Rect{X: 1, Y: 1, W: 8, H: 5})
		returns(t, "fuzz", func() {
			for _, p := range []interface {
				FillRect(Rect, RGBA)
				StrokeRect(Rect, RGBA, int)
				FillRoundRect(Rect, int, RGBA)
				StrokeRoundRect(Rect, int, RGBA, int)
				DrawImage(Rect, []byte, int, int)
				DrawMask(Rect, []byte, int, RGBA)
			}{pp, cp} {
				p.FillRect(r, ink)
				p.StrokeRect(r, ink, width)
				p.FillRoundRect(r, radius, ink)
				p.StrokeRoundRect(r, radius, ink, width)
				p.DrawImage(r, img, 5, 4)
				p.DrawImage(r, img, w, h)
				p.DrawMask(r, mask, 20, ink)
				p.DrawMask(r, mask, w, ink)
			}
		})
	})
}
