// Copyright (c) 2026 the go-widgets/painter authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package painter

import (
	"math/big"
	"testing"
)

// spanOracle is span computed with math/big: the overlap of [i*d, (i+1)*d) with
// [x*s, (x+1)*s).
func spanOracle(s, d int64, x int) boxSpan {
	bs, bd, bx := big.NewInt(s), big.NewInt(d), big.NewInt(int64(x))
	lo := new(big.Int).Mul(bx, bs)
	hi := new(big.Int).Add(lo, bs)
	i0 := new(big.Int).Div(lo, bd)
	i1 := new(big.Int).Div(new(big.Int).Add(hi, new(big.Int).Sub(bd, big.NewInt(1))), bd)
	out := boxSpan{i0: int(i0.Int64()), i1: int(i1.Int64()), wm: uint64(d)}
	end0 := new(big.Int).Mul(new(big.Int).Add(i0, big.NewInt(1)), bd)
	w0 := new(big.Int).Sub(bigMin(hi, end0), lo)
	out.w0 = w0.Uint64()
	if i1.Int64()-i0.Int64() > 1 {
		start1 := new(big.Int).Mul(new(big.Int).Sub(i1, big.NewInt(1)), bd)
		mx := lo
		if start1.Cmp(lo) > 0 {
			mx = start1
		}
		out.w1 = new(big.Int).Sub(hi, mx).Uint64()
	}
	return out
}

func bigMin(a, b *big.Int) *big.Int {
	if a.Cmp(b) < 0 {
		return a
	}
	return b
}

// TestBoxAxisSpanBeyondInt64 is the case the narrow product wrapped on: a
// reduction by 3.1e9 pixels on one axis, where srcN*dstN reaches 2^63.
func TestBoxAxisSpanBeyondInt64(t *testing.T) {
	big64 := int64(3_100_000_000)
	if int64(int(big64)) != big64 {
		t.Skip("an int of 32 bits cannot name this axis")
	}
	src, dst := int(big64), int(big64-1)
	a := newBoxAxis(src, dst)
	if !a.huge {
		t.Fatalf("axis %d -> %d not flagged huge", src, dst)
	}
	for _, x := range []int{0, 1, 2, dst / 2, dst - 2, dst - 1} {
		if got, want := a.span(x), spanOracle(a.srcN, a.dstN, x); got != want {
			t.Errorf("span(%d) = %+v, want %+v", x, got, want)
		}
	}
}

// TestBoxAxisSpanOfNonCoprimeAxes: span is asked for x up to the UNREDUCED
// destination size, so the wrap bound is the reduced srcN times that size. An axis
// whose gcd brings the reduced product under 2^63 still wrapped before.
func TestBoxAxisSpanOfNonCoprimeAxes(t *testing.T) {
	one := int64(1)
	if int64(int(one<<40)) != one<<40 {
		t.Skip("32-bit int")
	}
	for _, c := range [][2]int64{
		{one<<32 + 2, one << 32},
		{one << 33, one<<33 - 4},
		{one<<32 + 6, one<<32 + 2},
	} {
		src, dst := int(c[0]), int(c[1])
		a := newBoxAxis(src, dst)
		if !a.huge {
			t.Errorf("%v: not flagged huge", c)
		}
		for _, x := range []int{0, 1, dst / 2, dst - 2, dst - 1} {
			if got, want := a.span(x), spanOracle(a.srcN, a.dstN, x); got != want {
				t.Errorf("%v: span(%d) = %+v, want %+v", c, x, got, want)
			}
		}
	}
}

// TestBoxAxisSpanWideAgreesWithNarrow: both paths give the same spans wherever
// the narrow one is exact, and the flag is set only past int64.
func TestBoxAxisSpanWideAgreesWithNarrow(t *testing.T) {
	for _, c := range [][2]int{{10, 3}, {7, 5}, {1000, 7}, {64, 16}, {5, 4}, {9, 2}, {100, 99}} {
		a := newBoxAxis(c[0], c[1])
		if a.huge {
			t.Errorf("%v flagged huge", c)
		}
		for x := 0; x < int(a.dstN); x++ {
			want := a.span(x)
			if got := a.spanWide(x); got != want {
				t.Errorf("%v spanWide(%d) = %+v, narrow %+v", c, x, got, want)
			}
			if o := spanOracle(a.srcN, a.dstN, x); o != want {
				t.Errorf("%v span(%d) = %+v, oracle %+v", c, x, want, o)
			}
		}
	}
}

// TestBoxAxisHugeFlagThreshold: the product 2^63 flags, 2^63-1 does not.
func TestBoxAxisHugeFlagThreshold(t *testing.T) {
	one := int64(1)
	if int64(int(one<<40)) != one<<40 {
		t.Skip("32-bit int")
	}
	// span adds the reduced dstN to the product, so the bound is srcN*dstN + dstN:
	// (2^42 - 3) * 2^21 + 2^21 = 2^63 - 2^22 fits; (2^42 + 1) * (2^21 + 1) does
	// not. Both are pairs the gcd leaves alone (an odd number and a power of two,
	// or two odd numbers whose difference of products is 2).
	fits := newBoxAxis(int(one<<42-3), int(one<<21))
	if fits.huge {
		t.Errorf("(2^42-1)*2^21 < 2^63 flagged huge")
	}
	if got, want := fits.span(5), spanOracle(fits.srcN, fits.dstN, 5); got != want {
		t.Errorf("span = %+v, want %+v", got, want)
	}
	over := newBoxAxis(int(one<<42+1), int(one<<21+1))
	if !over.huge {
		t.Errorf("(2^42+1)*(2^21+1) >= 2^63 not flagged huge")
	}
	if got, want := over.span(7), spanOracle(over.srcN, over.dstN, 7); got != want {
		t.Errorf("span = %+v, want %+v", got, want)
	}
}
