// Copyright (c) 2026 the go-widgets/painter authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package painter

import (
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"testing"
)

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
			p := NewPixelPainter(make([]byte, c.dw*c.dh*4), c.dw, c.dh)
			src := smallIcon(c.sw, c.sh, c.alpha)
			d := Rect{W: c.dw, H: c.dh}
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				p.DrawImage(d, src, c.sw, c.sh)
			}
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
