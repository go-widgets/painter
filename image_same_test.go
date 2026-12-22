// Copyright (c) 2026 the go-widgets/painter authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package painter

import (
	"sync"
	"testing"
)

// poolMade runs f against a colsPool that is new, so that nothing in any
// processor's slot can serve a Get, and returns how many scratches f made.
func poolMade(f func()) int {
	made := 0
	colsPool = sync.Pool{New: func() any { made++; return new([]int) }}
	defer func() { colsPool = sync.Pool{New: newCols} }()
	f()
	return made
}

// A picture shown at its own width needs no column table, and one with few
// visible columns keeps its table on the stack: neither may take a scratch from
// colsPool. A wide enlargement needs one and must.
func TestDrawImageColumnPoolUse(t *testing.T) {
	p := newPix(128, 16)
	img := srcImage(8, 8)
	cases := []struct {
		name string
		dst  Rect
		want int
	}{
		{"1:1", Rect{X: 3, Y: 2, W: 8, H: 8}, 0},
		{"enlarged, few columns", Rect{X: 0, Y: 0, W: colsStack, H: 16}, 0},
		{"enlarged, many columns", Rect{X: 0, Y: 0, W: colsStack + 1, H: 16}, 1},
	}
	for _, c := range cases {
		if got := poolMade(func() { p.DrawImage(c.dst, img, 8, 8) }); got != c.want {
			t.Errorf("%s: %d scratch(es) made, want %d", c.name, got, c.want)
		}
	}
	// A 1:1 blit wider than the stack table still has no table at all.
	wide := srcImage(colsStack+8, 4)
	if got := poolMade(func() { p.DrawImage(Rect{X: 0, Y: 0, W: colsStack + 8, H: 4}, wide, colsStack+8, 4) }); got != 0 {
		t.Errorf("wide 1:1: %d scratch(es) made, want 0", got)
	}
}

// A column table above colsKeep goes back to the pool emptied, one at or below
// it goes back whole.
func TestColsReleaseDropsOversize(t *testing.T) {
	big := make([]int, colsKeep+1)
	colsRelease(&big)
	if big != nil {
		t.Errorf("a table of %d elements was kept, limit %d", colsKeep+1, colsKeep)
	}
	ok := make([]int, colsKeep)
	colsRelease(&ok)
	if cap(ok) != colsKeep {
		t.Errorf("a table of %d elements was dropped, limit %d", colsKeep, colsKeep)
	}
}
