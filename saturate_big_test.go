// Copyright (c) 2026 the go-widgets/painter authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package painter

import (
	"math"
	"math/big"
	"testing"
)

// satEdges is every sign and magnitude class at the ends of the int range, so
// that each pair of them lands on one side or the other of a wrap-around.
func satEdges() []int {
	return []int{
		math.MinInt, math.MinInt + 1, math.MinInt / 2, math.MinInt/2 - 1, -3, -1,
		0, 1, 3, math.MaxInt / 2, math.MaxInt/2 + 1, math.MaxInt - 1, math.MaxInt,
	}
}

// satClamp is the exact value v held to the int range.
func satClamp(v *big.Int) int {
	if v.Cmp(big.NewInt(math.MaxInt)) > 0 {
		return math.MaxInt
	}
	if v.Cmp(big.NewInt(math.MinInt)) < 0 {
		return math.MinInt
	}
	return int(v.Int64())
}

// TestSaturatingArithmeticAgainstBigInt checks satAdd and satSub against the
// exact result held to the int range, for every pair of edge values: both
// directions of wrap-around, and the sums and differences that do not wrap.
func TestSaturatingArithmeticAgainstBigInt(t *testing.T) {
	edges := satEdges()
	wrapped := map[string]int{}
	for _, a := range edges {
		for _, b := range edges {
			sum := new(big.Int).Add(big.NewInt(int64(a)), big.NewInt(int64(b)))
			if got, want := satAdd(a, b), satClamp(sum); got != want {
				t.Errorf("satAdd(%d,%d) = %d, want %d", a, b, got, want)
			}
			diff := new(big.Int).Sub(big.NewInt(int64(a)), big.NewInt(int64(b)))
			if got, want := satSub(a, b), satClamp(diff); got != want {
				t.Errorf("satSub(%d,%d) = %d, want %d", a, b, got, want)
			}
			if sum.Cmp(big.NewInt(math.MaxInt)) > 0 {
				wrapped["add high"]++
			}
			if sum.Cmp(big.NewInt(math.MinInt)) < 0 {
				wrapped["add low"]++
			}
			if diff.Cmp(big.NewInt(math.MaxInt)) > 0 {
				wrapped["sub high"]++
			}
			if diff.Cmp(big.NewInt(math.MinInt)) < 0 {
				wrapped["sub low"]++
			}
		}
	}
	// The grid must reach both sides of each helper, or it proves nothing.
	for _, k := range []string{"add high", "add low", "sub high", "sub low"} {
		if wrapped[k] == 0 {
			t.Errorf("no pair of edge values makes %s overflow", k)
		}
	}
}

// TestExactShiftsWithoutResidueEqualTheSaturatedSum: with no residue the 128-bit
// shifts must give what the saturating helpers give. The shortcut that used to
// return that sum is gone, so this is what holds the two together.
func TestExactShiftsWithoutResidueEqualTheSaturatedSum(t *testing.T) {
	for _, v := range satEdges() {
		for _, d := range satEdges() {
			if got, want := shiftExact(v, d, wide{}), satAdd(v, d); got != want {
				t.Errorf("shiftExact(%d,%d,0) = %d, satAdd = %d", v, d, got, want)
			}
			if got, want := unshiftExact(v, d, wide{}), satSub(v, d); got != want {
				t.Errorf("unshiftExact(%d,%d,0) = %d, satSub = %d", v, d, got, want)
			}
		}
	}
}
