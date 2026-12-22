// Copyright (c) 2026 the go-widgets/painter authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package painter

import "testing"

// The per-call fixed cost of DrawImage, fitted from a picture of 1, 4 and 56
// rows: the cost of a call is a + b*rows, and a is what a small icon pays.

func BenchmarkFixedCost(b *testing.B) {
	for _, rows := range []int{1, 4, 56} {
		b.Run("same4x"+itoa(rows), func(b *testing.B) { benchSmall(b, 4, rows, 4, rows, 0xFF) })
		b.Run("scaled4to8x"+itoa(rows), func(b *testing.B) { benchSmall(b, 4, rows, 8, rows, 0xFF) })
	}
}

func itoa(n int) string {
	if n >= 10 {
		return string(rune('0'+n/10)) + string(rune('0'+n%10))
	}
	return string(rune('0' + n))
}
