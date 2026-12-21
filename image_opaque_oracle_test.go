// Copyright (c) 2026 the go-widgets/painter authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package painter

import (
	"math/rand"
	"testing"
)

// opaqueOracle is the byte-by-byte definition: every complete pixel's alpha, and
// the alpha of a final partial pixel when its fourth byte is present, is 0xFF.
func opaqueOracle(row []byte) bool {
	for i := 3; i < len(row); i += 4 {
		if row[i] != 0xFF {
			return false
		}
	}
	return true
}

// rowOpaque equals the byte-by-byte oracle on random buffers of every length
// 0..64 at every alignment (the row starts 0..7 bytes into its backing array),
// with every byte in turn set to each of a few non-0xFF values: the scan reads
// words, and a word-wide mask must see exactly the alpha bytes and nothing else.
func TestRowOpaqueEqualsTheByteOracle(t *testing.T) {
	rng := rand.New(rand.NewSource(1))
	for n := 0; n <= 64; n++ {
		for align := 0; align < 8; align++ {
			backing := make([]byte, align+n+8)
			for i := range backing {
				backing[i] = byte(rng.Intn(256))
			}
			row := backing[align : align+n]
			// Random colour bytes around opaque alphas.
			for i := 3; i < len(row); i += 4 {
				row[i] = 0xFF
			}
			check := func(what string) {
				t.Helper()
				if got, want := rowOpaque(row), opaqueOracle(row); got != want {
					t.Fatalf("len %d align %d %s: rowOpaque = %v, oracle %v (%v)", n, align, what, got, want, row)
				}
			}
			check("opaque")
			for pos := 0; pos < n; pos++ {
				was := row[pos]
				for _, v := range []byte{0x00, 0xFE, 0x7F, byte(rng.Intn(255))} {
					row[pos] = v
					check("byte changed")
				}
				row[pos] = was
			}
			// Fully random content, including bytes the oracle sees as translucent.
			for k := 0; k < 4; k++ {
				for i := range row {
					row[i] = byte(rng.Intn(256))
				}
				check("random")
			}
		}
	}
}

// The blit this scan serves: an opaque 1:1 image of a small widget's size.
func BenchmarkDrawImageOpaque200x150(b *testing.B) {
	p := newPix(200, 150)
	src := srcImage(200, 150)
	dst := Rect{W: 200, H: 150}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		p.DrawImage(dst, src, 200, 150)
	}
}

func BenchmarkRowOpaque(b *testing.B) {
	row := make([]byte, 200*4)
	for i := range row {
		row[i] = 0xFF
	}
	b.SetBytes(int64(len(row)))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if !rowOpaque(row) {
			b.Fatal("opaque row reported translucent")
		}
	}
}
