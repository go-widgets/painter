// Copyright (c) 2026 the go-widgets/painter authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package painter

import "testing"

// Small pictures are what icons are, and for them the fixed cost of a call (the
// checks, the row setup, the column table) is the whole cost: these rows keep it
// measured, on a 64x64 surface, with the destination off the origin.

func smallIcon(w, h int, alpha byte) []byte {
	s := make([]byte, w*h*4)
	for i := 0; i < len(s); i += 4 {
		s[i], s[i+1], s[i+2], s[i+3] = byte(i), byte(i>>3), byte(i>>5), alpha
	}
	return s
}

func benchSmall(b *testing.B, sw, sh, dw, dh int, alpha byte) {
	p := NewPixelPainter(make([]byte, 64*64*4), 64, 64)
	src := smallIcon(sw, sh, alpha)
	d := Rect{X: 3, Y: 5, W: dw, H: dh}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		p.DrawImage(d, src, sw, sh)
	}
}

func BenchmarkXSmallSameOpaque16(b *testing.B)       { benchSmall(b, 16, 16, 16, 16, 0xFF) }
func BenchmarkXSmallSameAlpha16(b *testing.B)        { benchSmall(b, 16, 16, 16, 16, 0x80) }
func BenchmarkXSmallScaledOpaque16to24(b *testing.B) { benchSmall(b, 16, 16, 24, 24, 0xFF) }
func BenchmarkXSmallScaledAlpha16to24(b *testing.B)  { benchSmall(b, 16, 16, 24, 24, 0x80) }
func BenchmarkXTinyScaledOpaque4to8(b *testing.B)    { benchSmall(b, 4, 4, 8, 8, 0xFF) }
func BenchmarkXTinySameOpaque4(b *testing.B)         { benchSmall(b, 4, 4, 4, 4, 0xFF) }
