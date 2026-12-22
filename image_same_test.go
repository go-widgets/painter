// Copyright (c) 2026 the go-widgets/painter authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package painter

import "testing"

// A picture shown at its own width needs no column table, so drawing it must not
// take a scratch from colsPool; an enlargement needs one and must. The pool's
// constructor counts the scratches it has to make, and the pool is drained first
// so that a Get cannot be served from an earlier test.
func TestDrawImageSameWidthSkipsColumnPool(t *testing.T) {
	old := colsPool.New
	made := 0
	colsPool.New = func() any { made++; return new([]int) }
	defer func() { colsPool.New = old }()
	for i := 0; i < 64; i++ {
		colsPool.Get()
	}

	p := newPix(64, 64)
	same := srcImage(8, 8)
	made = 0
	p.DrawImage(Rect{X: 0, Y: 0, W: 8, H: 16}, same, 8, 8)
	p.DrawImage(Rect{X: 4, Y: 4, W: 8, H: 8}, same, 8, 8)
	if made != 0 {
		t.Fatalf("a 1:1 blit took %d scratch(es) from the column pool, want none", made)
	}

	for i := 0; i < 64; i++ {
		colsPool.Get()
	}
	made = 0
	p.DrawImage(Rect{X: 0, Y: 0, W: 16, H: 16}, same, 8, 8)
	if made != 1 {
		t.Fatalf("an enlargement made %d scratch(es), want 1", made)
	}
}
