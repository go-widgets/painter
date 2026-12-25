// Copyright (c) 2026 the go-widgets/painter authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package painter_test

import (
	"math"
	"testing"

	"github.com/go-widgets/painter"
	"github.com/go-widgets/painter/svgrec"
)

type surfaceBounded interface {
	painter.SurfaceBounder
	painter.Translator
	painter.Clipper
}

func TestSurfaceBounds(t *testing.T) {
	rec, err := svgrec.New(7, 5)
	if err != nil {
		t.Fatal(err)
	}
	for name, p := range map[string]surfaceBounded{
		"pixel": painter.NewPixelPainter(make([]byte, 7*5*4), 7, 5),
		"cell":  painter.NewCellPainter(7, 5),
		"svg":   rec,
	} {
		check := func(want painter.Rect) {
			t.Helper()
			if got := p.SurfaceBounds(); got != want {
				t.Errorf("%s: got %v, want %v", name, got, want)
			}
		}
		check(painter.Rect{W: 7, H: 5})
		p.PushClip(painter.Rect{W: 1, H: 1}) // the clip is not taken into account
		p.PushTranslate(10, -1000)
		p.PushTranslate(1, 2)
		check(painter.Rect{X: -11, Y: 998, W: 7, H: 5})
		p.PopTranslate()
		p.PopTranslate()
		check(painter.Rect{W: 7, H: 5})
	}
}

// A surface that cannot be drawn on has no bounds, translated or not.
func TestSurfaceBoundsInconsistent(t *testing.T) {
	for _, p := range []surfaceBounded{
		painter.NewPixelPainter(make([]byte, 3), 7, 5),
		painter.NewCellPainter(-1, 5),
		&painter.CellPainter{W: 7, H: 5}, // fewer cells than W*H
	} {
		p.PushTranslate(3, 3)
		if got := p.SurfaceBounds(); got != (painter.Rect{}) {
			t.Errorf("%T: got %v", p, got)
		}
	}
}

// A translation at the end of the int range leaves X+W representable.
func TestSurfaceBoundsFarTranslation(t *testing.T) {
	p := painter.NewPixelPainter(make([]byte, 4*4*4), 4, 4)
	for _, d := range []int{math.MaxInt, math.MinInt} {
		p.PushTranslate(d, d)
		r := p.SurfaceBounds()
		if r.W < 0 || r.H < 0 || r.X > math.MaxInt-r.W || r.Y > math.MaxInt-r.H {
			t.Errorf("translation %d: %v", d, r)
		}
		p.PopTranslate()
	}
}

func TestSurfaceBoundsAllocatesNothing(t *testing.T) {
	p := painter.NewPixelPainter(make([]byte, 4*4*4), 4, 4)
	p.PushTranslate(1, 1)
	if n := testing.AllocsPerRun(100, func() { p.SurfaceBounds() }); n != 0 {
		t.Errorf("%v allocations", n)
	}
}
