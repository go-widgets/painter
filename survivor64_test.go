// Copyright (c) 2026 the go-widgets/painter authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

//go:build !386 && !arm && !mips && !mipsle

package painter

import (
	"math"
	"testing"
)

// The product of the row and the stride wraps 64 bits with a low word that
// fits: only the high word tells. (The constants do not fit a 32-bit int.)
func TestRowFitsRefusesAProductThatWrapsToASmallOne(t *testing.T) {
	if rowFits(1<<33, 1<<33, 0, math.MaxInt) {
		t.Error("row*stride = 2^66 accepted: its low 64 bits are 0")
	}
	if rowFits(1<<32+1, 1<<32, 0, math.MaxInt) {
		t.Error("row*stride = 2^64 + 2^32 accepted")
	}
}

// The cut of a corner circle this large must be taken in floating point: in
// integers 2^41 squared wraps to 0 and the corner would be at distance 0.
func TestCornerDistOfAHugeOffsetIsNotWrapped(t *testing.T) {
	for _, x := range []int{1 << 33, 1 << 40, 1 << 45} {
		got, want := cornerDist(x, 0, 0, 0), float64(x)
		if math.Abs(got-want) > want*1e-9 {
			t.Errorf("cornerDist(%d, 0, 0, 0) = %v, want about %v", x, got, want)
		}
		got = cornerDist(0, x, 0, 0)
		if math.Abs(got-want) > want*1e-9 {
			t.Errorf("cornerDist(0, %d, 0, 0) = %v, want about %v", x, got, want)
		}
	}
}
