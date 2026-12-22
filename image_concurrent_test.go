// Copyright (c) 2026 the go-widgets/painter authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package painter

import (
	"sync"
	"testing"
)

// Two goroutines draw opaque enlargements of pictures of different widths into
// disjoint halves of one painter. Nothing they write overlaps, and DrawImage
// keeps no state on the painter, so neither may panic or misdraw: the scratch
// holding the source columns belongs to the call, not to the painter.
func TestDrawImageDisjointRegionsConcurrently(t *testing.T) {
	p := newPix(400, 100)
	a, b := srcImage(3, 2), srcImage(150, 2)
	var wg sync.WaitGroup
	var mu sync.Mutex
	panics := map[string]int{}
	run := func(name string, f func()) {
		defer wg.Done()
		for i := 0; i < 3000; i++ {
			func() {
				defer func() {
					if e := recover(); e != nil {
						mu.Lock()
						panics[name]++
						if panics[name] == 1 {
							t.Logf("%s panicked: %v", name, e)
						}
						mu.Unlock()
					}
				}()
				f()
			}()
		}
	}
	wg.Add(2)
	go run("narrow", func() { p.DrawImage(Rect{X: 0, Y: 0, W: 200, H: 50}, a, 3, 2) })
	go run("wide", func() { p.DrawImage(Rect{X: 200, Y: 50, W: 190, H: 50}, b, 150, 2) })
	wg.Wait()
	wrong := 0
	for y := 0; y < 50; y++ {
		for x := 0; x < 200; x++ {
			if got := pixAt(p, x, y); int(got.R) != x*3/200 || int(got.G) != y*2/50 {
				wrong++
			}
		}
	}
	if len(panics) > 0 || wrong > 0 {
		t.Fatalf("panics %v, wrong pixels in the narrow half: %d", panics, wrong)
	}
}
