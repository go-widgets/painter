// Copyright (c) 2026 the go-widgets/painter authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package painter

import (
	"math"
	"testing"
)

// A translation so large that both edges of a rectangle saturate to the same
// value when moved back out of it leaves nothing: the zero Rect, never a
// negative width.
func TestMovingBackOutOfAnExtremeTranslationLeavesNothing(t *testing.T) {
	off := pushOffset(nil, math.MinInt, math.MinInt)
	v := visibleRect(off, nil, 100, 100, Rect{X: math.MaxInt, Y: math.MaxInt, W: 100, H: 100})
	if v != (Rect{}) {
		t.Fatalf("visibleRect %+v", v)
	}
	clip := []Rect{{X: 0, Y: 0, W: 5, H: 5}}
	if r, ok := clipBounds(clip, off); !ok || r != (Rect{}) {
		t.Fatalf("clipBounds %+v %v", r, ok)
	}
	// Only one axis saturating is enough.
	off = pushOffset(nil, 0, math.MinInt)
	if r, ok := clipBounds(clip, off); !ok || r != (Rect{}) {
		t.Fatalf("clipBounds y %+v %v", r, ok)
	}
	off = pushOffset(nil, math.MinInt, 0)
	if r, ok := clipBounds(clip, off); !ok || r != (Rect{}) {
		t.Fatalf("clipBounds x %+v %v", r, ok)
	}
}
