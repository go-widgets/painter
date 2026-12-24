// Copyright (c) 2026 the go-widgets/painter authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package painter

import (
	"fmt"
	"math/rand/v2"
	"os/exec"
	"strconv"
	"strings"
	"testing"
)

func benchReduce(b *testing.B, src []byte, sw, sh, dw, dh int) {
	p := NewPixelPainter(make([]byte, dw*dh*4), dw, dh)
	d := Rect{W: dw, H: dh}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		p.DrawImage(d, src, sw, sh)
	}
}

// BenchmarkReduceVaryingAlpha is the worst case of the per-pixel division:
// random alpha, so that neighbouring destination pixels have different alpha
// sums and nothing computed for one serves the next.
func BenchmarkReduceVaryingAlpha(b *testing.B) {
	for _, c := range []struct{ sw, sh, dw, dh int }{
		{1000, 700, 500, 350},
		{1500, 1050, 1000, 700},
		{64, 64, 16, 16},
	} {
		b.Run(fmt.Sprintf("%dx%d-%dx%d/painter", c.sw, c.sh, c.dw, c.dh), func(b *testing.B) {
			src := smallIcon(c.sw, c.sh, 0)
			r := rand.New(rand.NewPCG(1, 2))
			for i := 3; i < len(src); i += 4 {
				src[i] = byte(r.Uint32())
			}
			benchReduce(b, src, c.sw, c.sh, c.dw, c.dh)
		})
	}
}

// BenchmarkReduce measures the area reduction next to Pillow, the reference of
// the domain, on the same pictures. The pillow rows are skipped where python3
// or Pillow is absent.
func BenchmarkReduce(b *testing.B) {
	for _, c := range []struct {
		sw, sh, dw, dh int
		alpha          byte
	}{
		{2000, 1400, 1000, 700, 0xFF},
		{2000, 1400, 1000, 700, 0x80},
		{1000, 700, 250, 175, 0xFF},
		{1500, 1050, 1000, 700, 0xFF},
		{256, 256, 24, 24, 0xFF},
		{64, 64, 16, 16, 0x80},
	} {
		name := fmt.Sprintf("%dx%d-%dx%d-a%02x", c.sw, c.sh, c.dw, c.dh, c.alpha)
		b.Run(name+"/painter", func(b *testing.B) {
			benchReduce(b, smallIcon(c.sw, c.sh, c.alpha), c.sw, c.sh, c.dw, c.dh)
		})
		modes := []string{"resize"}
		if c.sw%c.dw == 0 && c.sh%c.dh == 0 {
			modes = append(modes, "reduce")
		}
		for _, mode := range modes {
			b.Run(name+"/pillow-"+mode, func(b *testing.B) {
				args := []string{"testdata/pillow_box.py", mode}
				for _, v := range []int{c.sw, c.sh, c.dw, c.dh, int(c.alpha)} {
					args = append(args, strconv.Itoa(v))
				}
				out, err := exec.Command("python3", args...).Output()
				if err != nil {
					b.Skipf("no Pillow reference: %v", err)
				}
				ns, err := strconv.ParseFloat(strings.TrimSpace(string(out)), 64)
				if err != nil {
					b.Fatal(err)
				}
				b.ReportMetric(ns, "ns/op")
			})
		}
	}
}
