// Copyright (c) 2026 the go-widgets/painter authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package svgrec_test

import (
	"testing"

	"github.com/go-widgets/painter"
	"github.com/go-widgets/painter/svgrec"
)

var _ painter.SurfaceBounder = (*svgrec.Recorder)(nil)

func TestSurfaceBounds(t *testing.T) {
	r, err := svgrec.New(7, 5)
	if err != nil {
		t.Fatal(err)
	}
	r.PushTranslate(10, -1000)
	if got, want := r.SurfaceBounds(), (painter.Rect{X: -10, Y: 1000, W: 7, H: 5}); got != want {
		t.Errorf("got %v, want %v", got, want)
	}
}

// The zero Recorder has no surface, translated or not.
func TestSurfaceBoundsZeroRecorder(t *testing.T) {
	var r svgrec.Recorder
	r.PushTranslate(5, 6)
	if got := r.SurfaceBounds(); got != (painter.Rect{}) {
		t.Errorf("got %v", got)
	}
}
