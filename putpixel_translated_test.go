// Copyright (c) 2026 the go-widgets/painter authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package painter

import (
	"math"
	"math/big"
	"testing"
)

// TestPutPixelUnderTranslationOverExtremes: a pixel lands where x+dx, y+dy (exact,
// in big integers) falls inside a consistent surface, whatever the translation,
// the surface sides and the buffer. The fast path (a plain add) and the exact one
// (translations past 2^62, residues, sides at 2^30 or more) must both agree.
func TestPutPixelUnderTranslationOverExtremes(t *testing.T) {
	ints := []int{math.MinInt, math.MinInt + 1, math.MinInt / 2, -2, -1, 0, 1, 3, math.MaxInt / 2, math.MaxInt - 1, math.MaxInt}
	sides := []int{math.MinInt, -1, 0, 1, 3, sideLimit - 1, sideLimit, sideLimit + 1, math.MaxInt}
	deltas := []int{math.MinInt, -nearMax - 1, -nearMax, -5, 0, 2, nearMax, nearMax + 1, math.MaxInt}
	for _, w := range sides {
		for _, h := range sides {
			for _, n := range []int{0, 4 * 6} {
				for _, dx := range deltas {
					for _, dy := range deltas {
						for _, x := range ints {
							for _, y := range ints {
								p := &PixelPainter{Buf: make([]byte, n), Width: w, Height: h}
								p.PushTranslate(dx, dy)
								p.PutPixel(x, y, RGBA{R: 1, G: 2, B: 3, A: 255})
								got := false
								for _, b := range p.Buf {
									if b != 0 {
										got = true
									}
								}
								if want := putPixelOracle(w, h, n, dx, dy, x, y); got != want {
									t.Fatalf("W=%d H=%d len=%d d=(%d,%d) (%d,%d): painted=%v, want %v", w, h, n, dx, dy, x, y, got, want)
								}
							}
						}
					}
				}
			}
		}
	}
}

// TestPutPixelExactPathHonoursClip: a translation past nearMax takes the exact
// path, which must still refuse a pixel the clip excludes.
func TestPutPixelExactPathHonoursClip(t *testing.T) {
	p := NewPixelPainter(make([]byte, 4*4*4), 4, 4)
	p.PushClip(Rect{X: 0, Y: 0, W: 2, H: 2})
	p.PushTranslate(nearMax+1, nearMax+1)
	p.PutPixel(-nearMax+2, -nearMax, RGB(9, 9, 9)) // lands on (3,1): outside the clip
	if alphaAt(p, 3, 1) != 0 {
		t.Errorf("a pixel outside the clip was painted")
	}
	p.PutPixel(-nearMax, -nearMax, RGB(9, 9, 9)) // lands on (1,1): inside
	if alphaAt(p, 1, 1) != 0xFF {
		t.Errorf("a pixel inside the clip was not painted")
	}
}

// putPixelOracle reports whether PutPixel must paint, computed in big integers.
func putPixelOracle(w, h, n, dx, dy, x, y int) bool {
	if w < 0 || h < 0 || w == 0 || h == 0 {
		return false
	}
	area := new(big.Int).Mul(big.NewInt(int64(w)), big.NewInt(int64(h)))
	if area.Cmp(big.NewInt(int64(n/4))) > 0 {
		return false
	}
	nx := new(big.Int).Add(big.NewInt(int64(x)), big.NewInt(int64(dx)))
	ny := new(big.Int).Add(big.NewInt(int64(y)), big.NewInt(int64(dy)))
	return nx.Sign() >= 0 && ny.Sign() >= 0 && nx.Cmp(big.NewInt(int64(w))) < 0 && ny.Cmp(big.NewInt(int64(h))) < 0
}

// TestCompositeDisjointClipDrawsNothing: a clip that misses the grid leaves an
// empty column range; composite returns before it slices the coverage row.
func TestCompositeDisjointClipDrawsNothing(t *testing.T) {
	p := NewPixelPainter(make([]byte, 4*8*8), 8, 8)
	p.PushClip(Rect{X: 6, Y: 1, W: 1, H: 1}) // right of a grid at (0,0) 3 wide
	cov := make([]float64, 9)
	for i := range cov {
		cov[i] = 1
	}
	func() {
		defer func() {
			if r := recover(); r != nil {
				t.Errorf("a clip missing the grid crashed composite: %v", r)
			}
		}()
		p.composite(cov, 0, 0, 3, 3, RGB(0xFF, 0, 0))
	}()
	for _, b := range p.Buf {
		if b != 0 {
			t.Fatalf("a clip missing the grid inked the surface")
		}
	}
}
