// Copyright (c) 2026 the go-widgets/painter authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package painter

import (
	"math"
	"testing"
)

// The untranslated path of visibleRect is a shortcut: it must answer what the
// general path answers, and it must be the path taken when nothing is pushed
// (and only then).
func TestVisibleRectUntranslatedPath(t *testing.T) {
	taken := 0
	visibleUntranslated = func() { taken++ }
	defer func() { visibleUntranslated = nil }()

	clip := []Rect{{X: 2, Y: 2, W: 5, H: 5}}
	zero := []offset{{}} // a translation of zero: the general path
	rects := []Rect{
		{X: 0, Y: 0, W: 8, H: 8},
		{X: -5, Y: -5, W: 30, H: 30},
		{X: 3, Y: 3, W: 2, H: 2},
		{X: 50, Y: 50, W: 4, H: 4},
		{X: 0, Y: 0, W: 0, H: 4},
		{X: math.MinInt, Y: 0, W: 10, H: 4},
		{X: 1, Y: 1, W: math.MaxInt, H: math.MaxInt},
	}
	for _, cl := range [][]Rect{nil, clip} {
		for _, r := range rects {
			taken = 0
			got := visibleRect(nil, cl, 8, 8, r)
			if taken != 1 {
				t.Fatalf("%v clip %v: untranslated path taken %d times, want 1", r, cl, taken)
			}
			taken = 0
			want := visibleRect(zero, cl, 8, 8, r)
			if taken != 0 {
				t.Fatalf("%v clip %v: a pushed translation took the untranslated path", r, cl)
			}
			if got != want {
				t.Errorf("%v clip %v: untranslated %v, general %v", r, cl, got, want)
			}
		}
	}
}
