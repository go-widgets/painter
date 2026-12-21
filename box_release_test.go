// Copyright (c) 2026 the go-widgets/painter authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package painter

import "testing"

// A reduction of a very wide picture must not leave its working rows in the pool:
// they are several times the size of the picture.
func TestBoxReleaseDropsOversizedScratch(t *testing.T) {
	big := &boxScratch{
		xs:  make([]boxSpan, boxKeep+1),
		v32: make([]uint32, boxKeep+1),
		v64: make([]uint64, boxKeep+1),
		g32: make([]uint32, boxKeep+1),
		res: make([]RGBA, boxKeep+1),
	}
	boxRelease(big)
	if big.xs != nil || big.v32 != nil || big.v64 != nil || big.g32 != nil || big.res != nil {
		t.Fatalf("oversized scratch kept: %d %d %d %d %d",
			cap(big.xs), cap(big.v32), cap(big.v64), cap(big.g32), cap(big.res))
	}
	small := &boxScratch{
		xs:  make([]boxSpan, boxKeep),
		v32: make([]uint32, boxKeep),
		v64: make([]uint64, boxKeep),
		g32: make([]uint32, boxKeep),
		res: make([]RGBA, boxKeep),
	}
	boxRelease(small)
	if small.xs == nil || small.v32 == nil || small.v64 == nil || small.g32 == nil || small.res == nil {
		t.Fatal("ordinary scratch dropped")
	}
}

// The widest realistic reduction still draws correctly through the release path.
func TestBoxReduceOfAWideSingleRowSource(t *testing.T) {
	const w = boxKeep + 1000
	src := make([]byte, w*4)
	for i := range src {
		src[i] = 0xFF
	}
	p := NewPixelPainter(make([]byte, 64*4*4), 64, 4)
	p.DrawImage(Rect{W: 64, H: 1}, src, w, 1)
	if p.Buf[3] != 0xFF {
		t.Fatalf("alpha %d", p.Buf[3])
	}
}
