// Copyright (c) 2026 the go-widgets/painter authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package svgrec

import "github.com/go-widgets/painter"

// SurfaceBounds implements [painter.SurfaceBounder]: the w by h surface in the
// caller's coordinates. The offsets are within +-MaxCoord, so nothing wraps.
func (r *Recorder) SurfaceBounds() painter.Rect {
	x, y := r.shift(0, 0)
	return painter.Rect{X: -x, Y: -y, W: r.w, H: r.h}
}
