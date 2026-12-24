// Copyright (c) 2026 the go-widgets/painter authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package painter

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"math"
	"math/big"
	"runtime"
	"slices"
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"
)

// bigSide is one side [at, at+n) of a rectangle in unbounded arithmetic.
func bigSide(at, n int) (lo, hi *big.Int) {
	lo = big.NewInt(int64(at))
	return lo, new(big.Int).Add(lo, big.NewInt(int64(max(n, 0))))
}

// bigLen is hi-lo clamped to what an int holds, and to 0.
func bigLen(lo, hi *big.Int) int {
	d := new(big.Int).Sub(hi, lo)
	switch {
	case d.Sign() <= 0:
		return 0
	case d.Cmp(big.NewInt(math.MaxInt)) > 0:
		return math.MaxInt
	}
	return int(d.Int64())
}

func pick(a, b *big.Int, larger bool) *big.Int {
	if (a.Cmp(b) > 0) == larger {
		return a
	}
	return b
}

func bigInside(at, n, p int) bool {
	lo, hi := bigSide(at, n)
	v := big.NewInt(int64(p))
	return v.Cmp(lo) >= 0 && v.Cmp(hi) < 0
}

var sideEnds = []int{math.MinInt, math.MinInt + 1, -7, -1, 0, 1, 7, math.MaxInt - 1, math.MaxInt}

func checkRectPair(t *testing.T, r, o Rect) {
	t.Helper()
	for _, pt := range [][2]int{{o.X, o.Y}, {o.W, o.H}, {r.X, r.Y}} {
		want := bigInside(r.X, r.W, pt[0]) && bigInside(r.Y, r.H, pt[1])
		if got := r.Contains(pt[0], pt[1]); got != want {
			t.Fatalf("%v.Contains(%d, %d) = %v", r, pt[0], pt[1], got)
		}
	}
	// Intersect: the overlap of the two exact ranges.
	rx0, rx1 := bigSide(r.X, r.W)
	ox0, ox1 := bigSide(o.X, o.W)
	ry0, ry1 := bigSide(r.Y, r.H)
	oy0, oy1 := bigSide(o.Y, o.H)
	w := bigLen(pick(rx0, ox0, true), pick(rx1, ox1, false))
	h := bigLen(pick(ry0, oy0, true), pick(ry1, oy1, false))
	want := Rect{}
	if w > 0 && h > 0 {
		want = Rect{max(r.X, o.X), max(r.Y, o.Y), w, h}
	}
	if got := r.Intersect(o); got != want {
		t.Fatalf("%v.Intersect(%v) = %v, want %v", r, o, got, want)
	}
	// Union: the bounding box of the two exact ranges.
	switch {
	case r.Empty() && o.Empty():
		want = Rect{}
	case r.Empty():
		want = o
	case o.Empty():
		want = r
	default:
		want = Rect{min(r.X, o.X), min(r.Y, o.Y),
			bigLen(pick(rx0, ox0, false), pick(rx1, ox1, true)),
			bigLen(pick(ry0, oy0, false), pick(ry1, oy1, true))}
	}
	if got := r.Union(o); got != want {
		t.Fatalf("%v.Union(%v) = %v, want %v", r, o, got, want)
	}
}

func TestRectAtTheIntBoundariesAgainstBig(t *testing.T) {
	var sides [][2]int
	for _, at := range sideEnds {
		for _, n := range sideEnds {
			sides = append(sides, [2]int{at, n})
		}
	}
	for _, a := range sides {
		for _, b := range sides {
			// One side under test, mirrored on the other axis.
			checkRectPair(t, Rect{a[0], b[0], a[1], b[1]}, Rect{b[0], a[0], b[1], a[1]})
			// Unmirrored: a small rect against one side of any extent, so that
			// each field is the only unusual one.
			for _, small := range []Rect{{0, 0, 1, 1}, {7, 3, 2, 5}} {
				checkRectPair(t, small, Rect{a[0], 0, a[1], 1})
				checkRectPair(t, small, Rect{0, b[0], 1, b[1]})
				checkRectPair(t, Rect{a[0], 0, a[1], 1}, small)
				checkRectPair(t, Rect{0, b[0], 1, b[1]}, small)
				checkRectPair(t, small, Rect{7, 0, a[1], 1})
				checkRectPair(t, small, Rect{0, 7, 1, b[1]})
			}
		}
	}
}

// Saturating a side does not cost Union its fold properties.
func TestUnionSaturatedIsAFold(t *testing.T) {
	rs := []Rect{
		{math.MinInt, 0, 1, 1}, {0, math.MinInt, 1, math.MaxInt},
		{math.MaxInt, math.MaxInt, math.MaxInt, 1}, {-1, -1, math.MaxInt, math.MaxInt}, {},
	}
	for _, a := range rs {
		for _, b := range rs {
			if a.Union(b) != b.Union(a) {
				t.Fatalf("Union(%v, %v) does not commute", a, b)
			}
			for _, c := range rs {
				if x, y := a.Union(b).Union(c), a.Union(b.Union(c)); x != y {
					t.Fatalf("Union of %v %v %v: %v and %v", a, b, c, x, y)
				}
			}
		}
	}
}

func FuzzRectAgainstBig(f *testing.F) {
	f.Add(math.MinInt, 0, math.MaxInt, 1, math.MaxInt, 0, math.MaxInt, 1)
	f.Add(-1, -1, math.MaxInt, math.MaxInt, math.MaxInt-1, 0, -1, 1)
	f.Fuzz(func(t *testing.T, ax, ay, aw, ah, bx, by, bw, bh int) {
		checkRectPair(t, Rect{ax, ay, aw, ah}, Rect{bx, by, bw, bh})
	})
}

// TextWidth and TextHeight against big, around the last product an int holds.
func TestTextSizeAgainstBig(t *testing.T) {
	for _, n := range []int{1, 2, textSmall - 1, textSmall, math.MaxInt / 7, math.MaxInt/7 + 1,
		math.MaxInt / 6, math.MaxInt/6 + 1, math.MaxInt/12 + 1, math.MaxInt} {
		p := NewPixelPainter(nil, 0, 0)
		p.SetTextScale(n)
		for _, s := range []string{"", "a", "ab", "abc"} {
			want := new(big.Int).Mul(big.NewInt(int64(len(s))), big.NewInt(6))
			want.Mul(want, big.NewInt(int64(n)))
			if got := p.TextWidth(s); got != bigLen(new(big.Int), want) {
				t.Errorf("TextWidth(%q) at %d = %d, want %v", s, n, got, want)
			}
		}
		want := new(big.Int).Mul(big.NewInt(7), big.NewInt(int64(n)))
		if got := p.TextHeight(); got != bigLen(new(big.Int), want) {
			t.Errorf("TextHeight at %d = %d, want %v", n, got, want)
		}
	}
}

// An ordinary label takes none of the saturating arithmetic.
func TestOrdinaryTextStaysOnTheShortPath(t *testing.T) {
	calls := 0
	textSaturated = func() { calls++ }
	defer func() { textSaturated = nil }()
	p := NewPixelPainter(make([]byte, 200*40*4), 200, 40)
	for _, at := range [][2]int{{0, 0}, {-30, 5}, {190, 33}} {
		p.Text(at[0], at[1], "Hello, world", RGB(1, 2, 3))
	}
	if calls != 0 {
		t.Fatalf("ordinary text reached the saturating path %d times", calls)
	}
	p.Text(math.MaxInt, 0, "a", RGB(1, 2, 3))
	if calls != 1 {
		t.Fatalf("the seam saw %d calls, want 1", calls)
	}
}

// The union of two ordinary rectangles takes none of the saturating arithmetic.
func TestOrdinaryUnionStaysOnTheShortPath(t *testing.T) {
	calls := 0
	unionSaturated = func() { calls++ }
	defer func() { unionSaturated = nil }()
	Rect{-30, 5, 200, 40}.Union(Rect{190, -33, 7, 8})
	if calls != 0 {
		t.Fatalf("ordinary rectangles reached the saturating path %d times", calls)
	}
	Rect{math.MaxInt - 1, 0, 2, 2}.Union(Rect{0, 0, 1, 1})
	if calls != 1 {
		t.Fatalf("the seam saw %d calls, want 1", calls)
	}
}

// fmtANSI is the frame as fmt writes it: the oracle for printable cells.
func fmtANSI(p *CellPainter) []byte {
	var b bytes.Buffer
	for y := range p.H {
		fmt.Fprintf(&b, "\x1b[%d;1H", y+1)
		for _, c := range p.Cells[y*p.W : (y+1)*p.W] {
			r := c.Rune
			switch {
			case r == 0:
				r = ' '
			case unicode.IsControl(r), unicode.In(r, unicode.Cf):
				r = utf8.RuneError
			}
			fmt.Fprintf(&b, "\x1b[38;2;%d;%d;%dm\x1b[48;2;%d;%d;%dm%c",
				c.Fg.R, c.Fg.G, c.Fg.B, c.Bg.R, c.Bg.G, c.Bg.B, r)
		}
		b.WriteString("\x1b[0m")
	}
	return b.Bytes()
}

// chunks records the size of each Write and fails from the one numbered fail.
type chunks struct {
	bytes.Buffer
	sizes []int
	fail  int
}

var errChunk = errors.New("chunk refused")

func (c *chunks) Write(b []byte) (int, error) {
	c.sizes = append(c.sizes, len(b))
	if len(c.sizes) == c.fail {
		n, _ := c.Buffer.Write(b[:len(b)/2])
		return n, errChunk
	}
	return c.Buffer.Write(b)
}

func TestWriteANSIReplacesControlRunes(t *testing.T) {
	runes := []rune{0, 1, '\t', '\n', '\r', 0x1b, 0x1f, ' ', 'a', '~', 0x7f, 0x80, 0x9b, 0x9f, 0xa0, 'é', '┌', 0xd800, 0x10ffff, -1}
	p := NewCellPainter(len(runes), 2)
	for i := range p.Cells {
		p.Cells[i] = Cell{Rune: runes[i%len(runes)], Fg: RGB(0, 9, 255), Bg: RGB(100, 10, 1)}
	}
	var out bytes.Buffer
	n, err := p.WriteANSI(&out)
	if err != nil || n != out.Len() || !bytes.Equal(out.Bytes(), fmtANSI(p)) {
		t.Fatalf("WriteANSI = %d, %v:\n%q\nwant\n%q", n, err, out.Bytes(), fmtANSI(p))
	}
}

// A frame larger than one chunk arrives in pieces, whole and in order.
func TestWriteANSIInChunks(t *testing.T) {
	p := NewCellPainter(300, 200)
	out := &chunks{}
	n, err := p.WriteANSI(out)
	if err != nil || n != out.Len() || !bytes.Equal(out.Bytes(), fmtANSI(p)) {
		t.Fatalf("WriteANSI = %d, %v; %d bytes", n, err, out.Len())
	}
	if len(out.sizes) < 2 {
		t.Fatalf("one Write of %v bytes", out.sizes)
	}
	for _, s := range out.sizes {
		if s > ansiChunk+cellBytes*2 {
			t.Fatalf("a Write of %d bytes", s)
		}
	}
	// The error of a piece in the middle stops the frame, and says what left.
	// 90000 cells of 27 bytes and more make three pieces: fail the second, not
	// the last.
	p = NewCellPainter(300, 300)
	bad := &chunks{fail: 2}
	n, err = p.WriteANSI(bad)
	if !errors.Is(err, errChunk) || n != bad.Len() || n <= bad.sizes[0] || len(bad.sizes) != 2 {
		t.Fatalf("WriteANSI = %d, %v after %d writes", n, err, len(bad.sizes))
	}
}

func TestWriteANSIReplacesFormatRunes(t *testing.T) {
	var runes []rune
	for r := rune(0); r <= unicode.MaxRune; r++ {
		if unicode.Is(unicode.Cf, r) {
			runes = append(runes, r)
		}
	}
	// The ones that reorder or hide text are among them.
	for _, r := range []rune{0xad, 0x200b, 0x200d, 0x202a, 0x202e, 0x2066, 0x2069, 0xfeff, 0xe0001} {
		if !slices.Contains(runes, r) {
			t.Fatalf("%U is not in Cf", r)
		}
	}
	p := NewCellPainter(len(runes), 1)
	for i, r := range runes {
		p.Cells[i] = Cell{Rune: r}
	}
	var out bytes.Buffer
	if _, err := p.WriteANSI(&out); err != nil {
		t.Fatal(err)
	}
	if got := strings.Count(out.String(), string(utf8.RuneError)); got != len(runes) {
		t.Fatalf("%d of %d format runes replaced", got, len(runes))
	}
}

// The largest grid of a wide terminal wall does not hold its frame in memory.
func TestWriteANSIMemoryDoesNotGrowWithTheGrid(t *testing.T) {
	p := NewCellPainter(2048, 2048)
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	n, err := p.WriteANSI(io.Discard)
	runtime.ReadMemStats(&after)
	if err != nil || n < 1<<26 {
		t.Fatalf("WriteANSI = %d, %v", n, err)
	}
	if d := after.TotalAlloc - before.TotalAlloc; d > 8<<20 {
		t.Fatalf("WriteANSI allocated %d bytes", d)
	}
}
