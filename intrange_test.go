// Copyright (c) 2026 the go-widgets/painter authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package painter

import (
	"bytes"
	"math"
	"math/big"
	"runtime"
	"slices"
	"testing"
)

// bigSat is b cut to the int range.
func bigSat(b *big.Int) int {
	if b.Cmp(big.NewInt(math.MaxInt)) > 0 {
		return math.MaxInt
	}
	return int(b.Int64())
}

func bigProduct(f ...int) *big.Int {
	p := big.NewInt(1)
	for _, v := range f {
		p.Mul(p, big.NewInt(int64(v)))
	}
	return p
}

// edgeSizes are non-negative ints around every boundary a product crosses.
var edgeSizes = []int{0, 1, 2, 3, 5, 7, 1 << 15, 1<<16 - 1, 1 << 16, math.MaxInt32,
	math.MaxInt / 7, math.MaxInt/7 + 1, math.MaxInt / 6, math.MaxInt / 2, math.MaxInt - 1, math.MaxInt}

func TestSatMulAndAreaAgainstBig(t *testing.T) {
	for _, a := range edgeSizes {
		for _, b := range edgeSizes {
			want := bigSat(bigProduct(a, b))
			if got := satMul(a, b); got != want {
				t.Errorf("satMul(%d, %d) = %d, want %d", a, b, got, want)
			}
			if got := (Rect{W: a, H: b}).Area(); got != want {
				t.Errorf("Area(%d x %d) = %d, want %d", a, b, got, want)
			}
		}
	}
	for _, r := range []Rect{{W: math.MinInt, H: 2}, {W: 2, H: math.MinInt}, {W: math.MinInt, H: math.MinInt}} {
		if got := r.Area(); got != 0 {
			t.Errorf("Area(%+v) = %d, want 0", r, got)
		}
	}
}

func TestTextMetricsSaturate(t *testing.T) {
	p := NewPixelPainter(nil, 0, 0)
	for _, n := range edgeSizes {
		p.SetTextScale(n)
		n = max(n, 1)
		if got, want := p.TextWidth("abc"), bigSat(bigProduct(3, glyphAdvance, n)); got != want {
			t.Errorf("TextWidth at scale %d = %d, want %d", n, got, want)
		}
		if got, want := p.TextHeight(), bigSat(bigProduct(glyphHeight, n)); got != want {
			t.Errorf("TextHeight at scale %d = %d, want %d", n, got, want)
		}
	}
}

// NewCellPainter refuses a grid above maxCells without allocating it.
func TestNewCellPainterRefusesAHugeGrid(t *testing.T) {
	for _, s := range [][2]int{
		{maxCells + 1, 1}, {1, maxCells + 1}, {1 << 13, 1 << 13}, {1 << 15, 1 << 15},
		{math.MaxInt, 1}, {math.MaxInt, math.MaxInt}, {math.MaxInt32, math.MaxInt32},
		{math.MinInt, 0}, {0, math.MinInt},
	} {
		var before, after runtime.MemStats
		runtime.ReadMemStats(&before)
		p := NewCellPainter(s[0], s[1])
		runtime.ReadMemStats(&after)
		if p.Cells != nil || p.W != s[0] || p.H != s[1] {
			t.Errorf("NewCellPainter(%d, %d): %d cells, size %dx%d; want a refusal", s[0], s[1], len(p.Cells), p.W, p.H)
		}
		if grew := after.TotalAlloc - before.TotalAlloc; grew > 1<<20 {
			t.Errorf("NewCellPainter(%d, %d) allocated %d bytes to refuse", s[0], s[1], grew)
		}
		if _, err := p.WriteANSI(&bytes.Buffer{}); err == nil {
			t.Errorf("NewCellPainter(%d, %d).WriteANSI: no error", s[0], s[1])
		}
	}
}

func TestNewCellPainterTakesTheLimit(t *testing.T) {
	if p := NewCellPainter(1<<11, 1<<11); len(p.Cells) != maxCells {
		t.Fatalf("%d cells, want %d", len(p.Cells), maxCells)
	}
}

// wantPixels is Text computed in big.Int: which surface pixels of a w x h
// painter translated by (dx, dy) the string lights.
func wantPixels(w, h, x, y, n int, s string, dx, dy []int) []byte {
	buf := make([]byte, w*h*4)
	bx, by := big.NewInt(int64(x)), big.NewInt(int64(y))
	for _, d := range dx {
		bx.Add(bx, big.NewInt(int64(d)))
	}
	for _, d := range dy {
		by.Add(by, big.NewInt(int64(d)))
	}
	for py := 0; py < h; py++ {
		for px := 0; px < w; px++ {
			u := new(big.Int).Sub(big.NewInt(int64(px)), bx)
			v := new(big.Int).Sub(big.NewInt(int64(py)), by)
			if u.Sign() < 0 || v.Sign() < 0 {
				continue
			}
			u.Quo(u, big.NewInt(int64(n))) // font column, counting every glyph
			v.Quo(v, big.NewInt(int64(n)))
			if v.Cmp(big.NewInt(glyphHeight)) >= 0 || u.Cmp(big.NewInt(int64(len(s)*glyphAdvance))) >= 0 {
				continue
			}
			k, col := int(u.Int64())/glyphAdvance, int(u.Int64())%glyphAdvance
			bits, ok := font5x7[s[k]]
			if ok && col < 5 && bits[col]&(1<<v.Int64()) != 0 {
				copy(buf[(py*w+px)*4:], []byte{1, 2, 3, 255})
			}
		}
	}
	return buf
}

// textCase draws s at (x, y), scale n, under the translations (dx[i], dy[i]),
// on both painters and compares with big.Int.
func textCase(t *testing.T, x, y, n int, s string, dx, dy []int) {
	t.Helper()
	const w, h = 23, 11
	p := NewPixelPainter(make([]byte, w*h*4), w, h)
	c := NewCellPainter(w, h)
	p.SetTextScale(n)
	for i := range dx {
		p.PushTranslate(dx[i], dy[i])
		c.PushTranslate(dx[i], dy[i])
	}
	before := p.xlate
	p.Text(x, y, s, RGB(1, 2, 3))
	if p.dx != before.dx || p.dy != before.dy || len(p.off) != len(before.off) {
		t.Fatalf("Text left the translation changed")
	}
	if want := wantPixels(w, h, x, y, p.TextScale(), s, dx, dy); !bytes.Equal(p.Buf, want) {
		t.Errorf("PixelPainter.Text(%d, %d, %q) scale %d under %v %v differs from big.Int", x, y, s, n, dx, dy)
	}

	off := slices.Clone(c.off)
	c.Text(x, y, s, RGB(1, 2, 3))
	if !slices.Equal(c.off, off) {
		t.Fatalf("CellPainter.Text left the translation changed")
	}
	sx, sy := big.NewInt(int64(x)), big.NewInt(int64(y))
	for i := range dx {
		sx.Add(sx, big.NewInt(int64(dx[i])))
		sy.Add(sy, big.NewInt(int64(dy[i])))
	}
	runes := []rune(s)
	for py := 0; py < h; py++ {
		for px := 0; px < w; px++ {
			i := new(big.Int).Sub(big.NewInt(int64(px)), sx)
			want := ' '
			if sy.Cmp(big.NewInt(int64(py))) == 0 && i.Sign() >= 0 && i.Cmp(big.NewInt(int64(len(runes)))) < 0 {
				want = runes[i.Int64()]
			}
			if got := c.Cells[py*w+px].Rune; got != want {
				t.Errorf("CellPainter.Text(%d, %d, %q) under %v %v: cell %d,%d = %q, want %q", x, y, s, dx, dy, px, py, got, want)
				return
			}
		}
	}
}

func TestTextAtTheIntBoundaries(t *testing.T) {
	const top, bot = math.MaxInt, math.MinInt
	s := "AB C" // the space is a glyph the font may skip
	for _, c := range []struct {
		x, y, n int
		dx, dy  []int
	}{
		// The untranslated int ends.
		{top, 0, 1, nil, nil}, {top - 2, 0, 1, nil, nil}, {bot, 0, 1, nil, nil}, {0, top, 1, nil, nil}, {0, top - 6, 2, nil, nil},
		// Glyphs that wrap an int in the caller's coordinates and land on the grid.
		{top - 1, 1, 1, []int{-top}, []int{0}},
		{top - 7, 1, 1, []int{-top, 3}, []int{0, 0}},
		{2, top - 2, 1, []int{0}, []int{-top + 1}},
		{top, top, 1, []int{-top, -3}, []int{-top, 2}},
		{top, top, 1, []int{top, bot, bot}, []int{top, bot, bot}},
		{bot, bot, 1, []int{top, 4}, []int{top, 4}},
		// Scales near the int range: k*6*n and col*n wrap.
		{1, 1, top, nil, nil}, {1, 1, top / 6, nil, nil}, {1, 1, top/8 + 1, nil, nil},
		{0, 0, top / 8, nil, nil}, {bot, bot, top, nil, nil}, {-top / 2, 0, top / 4, nil, nil},
		{1, 1, top / 2, []int{-top / 2}, []int{0}},
		{5, 2, 3, nil, nil}, {-4, -3, 2, []int{1}, []int{1}},
		// A negative x with a width that saturates: nothing is on the surface.
		{-1, -3 * (top / 8), top / 8, nil, nil}, {-2*(top/8+1) + 18, 0, top / 8, nil, nil},
	} {
		textCase(t, c.x, c.y, c.n, s, c.dx, c.dy)
	}
}

// textFits sends every case whose sums reach math.MaxInt the wide way.
func TestTextFits(t *testing.T) {
	const top = math.MaxInt
	for _, c := range []struct {
		x, y, length, n int
		want            bool
	}{
		{0, 0, 3, 1, true},
		{top - 19, 0, 3, 1, true}, {top - 18, 0, 3, 1, false},
		{0, top - 8, 3, 1, true}, {0, top - 7, 3, 1, false},
		{0, 0, 0, top / 8, true}, {0, 0, 0, top/8 + 1, false},
		{0, 0, 2, top / 8, false},
		// A saturated width stays refused whatever negative x is added.
		{-1, 0, 3, top / 8, false}, {math.MinInt, 0, 3, top / 8, false},
		{math.MinInt, math.MinInt, 3, 1, true},
	} {
		if got := textFits(c.x, c.y, c.length, c.n); got != c.want {
			t.Errorf("textFits(%d, %d, %d, %d) = %v", c.x, c.y, c.length, c.n, got)
		}
	}
}

// A painter whose sizes disagree with its buffer draws no wide text either.
func TestWideTextOfAnInconsistentPainter(t *testing.T) {
	p := NewPixelPainter(make([]byte, 8), math.MaxInt, math.MaxInt)
	p.SetTextScale(math.MaxInt)
	p.Text(0, 0, "A", RGB(1, 2, 3))
	if !bytes.Equal(p.Buf, make([]byte, 8)) {
		t.Fatal("an inconsistent painter was written")
	}
}

func FuzzTextAgainstBig(f *testing.F) {
	f.Add(math.MaxInt-1, 1, 1, -math.MaxInt, 0, "AB")
	f.Add(1, 1, math.MaxInt, 0, 0, "Az")
	f.Add(math.MinInt, math.MaxInt, math.MaxInt/6, math.MaxInt, math.MinInt, "0 ~")
	f.Add(-1, -3*(math.MaxInt/8), math.MaxInt/8, 0, 0, "  -")
	f.Fuzz(func(t *testing.T, x, y, n, dx, dy int, s string) {
		if len(s) > 8 {
			s = s[:8]
		}
		for i := range len(s) {
			if s[i] < 0x20 || s[i] > 0x7e {
				return // the oracle indexes runes and bytes alike
			}
		}
		textCase(t, x, y, n, s, []int{dx}, []int{dy})
	})
}
