// Copyright (c) 2026 the go-widgets/painter authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package painter

import "testing"

// TestBoxAxisSpanCeilingNeverWraps: span forms hi + dstN - 1 (the ceiling of
// hi/dstN) and (i0+1)*dstN. Those exceed srcN*dstN by up to dstN, so a guard on
// the product alone let them wrap int64 while the axis was not flagged huge.
// This sweeps every size boundary (sqrt(2^63), 2^32, 2^63 split in several
// ways), coprime and sharing a factor, with small deltas either side, against the
// math/big oracle, at the first and last spans where the sums are largest.
func TestBoxAxisSpanCeilingNeverWraps(t *testing.T) {
	one := int64(1)
	if int64(int(one<<62)) != one<<62 {
		t.Skip("32-bit int")
	}
	// The two pairs that wrapped before the product bound included dstN.
	pairs := [][2]int64{
		{3037000500, 3037000499},
		{4294967298, 4294967294},
	}
	centres := []int64{
		3037000499,      // floor(sqrt(2^63))
		one << 32,       // 2^32
		one<<32 + 1<<31, // between 2^32 and 2^33
		one << 31,       // 2^31
		3 << 30,         // 3 * 2^30
		one << 33,       // 2^33
	}
	factors := []int64{1, 2, 3, 5}
	for _, c := range centres {
		for _, f := range factors {
			for ds := int64(-4); ds <= 4; ds++ {
				for dd := int64(1); dd <= 6; dd++ {
					src := (c + ds) * f
					dst := src - dd
					if src > 0 && dst > 0 {
						pairs = append(pairs, [2]int64{src, dst})
					}
				}
			}
		}
	}
	// 2^63 split unevenly: srcN near 2^k, dstN near 2^(63-k).
	for k := uint(21); k <= 42; k++ {
		for ds := int64(-3); ds <= 3; ds++ {
			src := one<<k + ds
			dst := one<<(63-k) + ds
			if dst < src && dst > 0 {
				pairs = append(pairs, [2]int64{src, dst})
			}
			if k > 31 { // the larger side is the source being reduced
				pairs = append(pairs, [2]int64{one<<(63-k) + ds + one<<k, one<<k + ds})
			}
		}
	}
	checked := 0
	for _, c := range pairs {
		src, dst := int(c[0]), int(c[1])
		if dst >= src || dst < 1 {
			continue
		}
		a := newBoxAxis(src, dst)
		for _, x := range []int{0, 1, 2, dst / 2, dst - 3, dst - 2, dst - 1} {
			if x < 0 || x >= dst {
				continue
			}
			got, want := a.span(x), spanOracle(a.srcN, a.dstN, x)
			checked++
			if got != want {
				t.Fatalf("%d -> %d: span(%d) = %+v, oracle %+v", src, dst, x, got, want)
			}
			if got.i1 < got.i0 || got.i0 < 0 {
				t.Fatalf("%d -> %d: span(%d) = [%d, %d) is not a forward range", src, dst, x, got.i0, got.i1)
			}
		}
	}
	if checked < 1000 {
		t.Fatalf("only %d spans checked", checked)
	}
}

// TestBoxAxisCeilingRepros pins the two spans the review found wrapping.
func TestBoxAxisCeilingRepros(t *testing.T) {
	one := int64(1)
	if int64(int(one<<62)) != one<<62 {
		t.Skip("32-bit int")
	}
	cases := []struct{ src, dst, x int64 }{
		{3037000500, 3037000499, 3037000498},
		{4294967298, 4294967294, 4294967293},
		{12153494658, 758906989, 758906988},
	}
	// 2^63-1 = 7^2 * 73 * 127 * 337 * 92737 * 649657: for each divisor d the
	// axis (2^63-1)/d -> d has srcN*dstN = 2^63-1, just under the bound, and its
	// last span is where the ceiling sum is largest.
	for _, d := range []int64{73, 127, 337, 49, 92737, 649657} {
		cases = append(cases, struct{ src, dst, x int64 }{(1<<63 - 1) / d, d, d - 1})
	}
	for _, c := range cases {
		a := newBoxAxis(int(c.src), int(c.dst))
		got, want := a.span(int(c.x)), spanOracle(a.srcN, a.dstN, int(c.x))
		if got != want {
			t.Errorf("%d -> %d: span(%d) = %+v, oracle %+v", c.src, c.dst, c.x, got, want)
		}
	}
}
