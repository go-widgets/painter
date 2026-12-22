// Copyright (c) 2026 the go-widgets/painter authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package painter

import (
	"fmt"
	"testing"
)

// BenchmarkCutoff draws a picture enlarged by 3:2 at each visible width around
// the cutoff of drawImageSmall, opaque and translucent. Built with the cutoff at
// its value and at zero it gives the crossover of the no-table path against the
// pooled table path; smallCols is set from that measurement.
func BenchmarkCutoff(b *testing.B) {
	for _, w := range []int{4, 8, 12, 16, 24, 32} {
		for _, a := range []struct {
			name  string
			alpha byte
		}{{"opaque", 0xFF}, {"alpha", 0x80}} {
			b.Run(fmt.Sprintf("%s%d", a.name, w), func(b *testing.B) {
				benchSmall(b, w*2/3, w*2/3, w, w, a.alpha)
			})
		}
	}
}
