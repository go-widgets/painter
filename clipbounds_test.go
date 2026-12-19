// Copyright (c) 2026 the go-widgets/painter authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package painter

import "testing"

var (
	_ ClipBounder = (*PixelPainter)(nil)
	_ ClipBounder = (*CellPainter)(nil)
)

type clipSurface interface {
	Clipper
	Translator
	ClipBounder
}

func eachClipSurface(t *testing.T, f func(t *testing.T, p clipSurface)) {
	t.Run("pixel", func(t *testing.T) { f(t, NewPixelPainter(make([]byte, 40*40*4), 40, 40)) })
	t.Run("cell", func(t *testing.T) { f(t, NewCellPainter(40, 40)) })
}

func wantBounds(t *testing.T, p clipSurface, want Rect, wantOK bool) {
	t.Helper()
	got, ok := p.ClipBounds()
	if got != want || ok != wantOK {
		t.Fatalf("ClipBounds() = %+v, %v; want %+v, %v", got, ok, want, wantOK)
	}
}

func TestClipBoundsNoClip(t *testing.T) {
	eachClipSurface(t, func(t *testing.T, p clipSurface) {
		wantBounds(t, p, Rect{}, false)
		p.PushTranslate(5, 6) // a translation alone is not a clip
		wantBounds(t, p, Rect{}, false)
		p.PopTranslate()
		p.PushClip(Rect{X: 1, Y: 2, W: 3, H: 4})
		p.PopClip()
		wantBounds(t, p, Rect{}, false)
	})
}

func TestClipBoundsNestedClipsIntersect(t *testing.T) {
	eachClipSurface(t, func(t *testing.T, p clipSurface) {
		p.PushClip(Rect{X: 0, Y: 0, W: 10, H: 10})
		wantBounds(t, p, Rect{X: 0, Y: 0, W: 10, H: 10}, true)
		p.PushClip(Rect{X: 4, Y: 6, W: 10, H: 10})
		wantBounds(t, p, Rect{X: 4, Y: 6, W: 6, H: 4}, true)
		p.PopClip()
		wantBounds(t, p, Rect{X: 0, Y: 0, W: 10, H: 10}, true)
	})
}

func TestClipBoundsAreInTheCallersCoordinates(t *testing.T) {
	eachClipSurface(t, func(t *testing.T, p clipSurface) {
		p.PushTranslate(10, 20)
		p.PushClip(Rect{X: 1, Y: 2, W: 3, H: 4}) // surface (11,22)
		wantBounds(t, p, Rect{X: 1, Y: 2, W: 3, H: 4}, true)
		p.PushTranslate(-4, 5) // the same clip, seen from a child shifted by (-4,5)
		wantBounds(t, p, Rect{X: 5, Y: -3, W: 3, H: 4}, true)
		p.PopTranslate()
		wantBounds(t, p, Rect{X: 1, Y: 2, W: 3, H: 4}, true)
		p.PopTranslate()
		wantBounds(t, p, Rect{X: 11, Y: 22, W: 3, H: 4}, true)
	})
}

func TestClipBoundsOfAnEmptyClipIsEmptyButPresent(t *testing.T) {
	eachClipSurface(t, func(t *testing.T, p clipSurface) {
		p.PushTranslate(3, 3)
		p.PushClip(Rect{X: 0, Y: 0, W: 2, H: 2})
		p.PushClip(Rect{X: 5, Y: 5, W: 2, H: 2}) // disjoint
		wantBounds(t, p, Rect{}, true)
		p.PopClip()
		p.PushClip(Rect{X: 0, Y: 0, W: 0, H: 7}) // zero width
		wantBounds(t, p, Rect{}, true)
		p.PopClip()
		p.PushClip(Rect{X: 0, Y: 0, W: 7, H: -1}) // negative height
		wantBounds(t, p, Rect{}, true)
	})
}
