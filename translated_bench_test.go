// Copyright (c) 2026 the go-widgets/painter authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package painter

import "testing"

// Benchmarks of the per-pixel and small-primitive paths under a translation,
// the cases where a per-call cost shows against the work done.

func BenchmarkReviewThinBorder(b *testing.B) {
	p := NewPixelPainter(make([]byte, 200*100*4), 200, 100)
	for b.Loop() {
		p.StrokeRoundRect(Rect{X: 10, Y: 10, W: 120, H: 30}, 6, RGBA{R: 1, A: 200}, 1)
	}
}

func BenchmarkReviewThickRound(b *testing.B) {
	p := NewPixelPainter(make([]byte, 400*300*4), 400, 300)
	for b.Loop() {
		p.StrokeRoundRect(Rect{X: 10, Y: 10, W: 300, H: 200}, 60, RGBA{R: 1, A: 200}, 20)
	}
}

func BenchmarkReviewFillRoundSmall(b *testing.B) {
	p := NewPixelPainter(make([]byte, 200*100*4), 200, 100)
	for b.Loop() {
		p.FillRoundRect(Rect{X: 10, Y: 10, W: 120, H: 30}, 6, RGBA{R: 1, A: 200})
	}
}

func BenchmarkReviewFillRoundLarge(b *testing.B) {
	p := NewPixelPainter(make([]byte, 400*300*4), 400, 300)
	for b.Loop() {
		p.FillRoundRect(Rect{X: 10, Y: 10, W: 300, H: 200}, 60, RGBA{R: 1, A: 200})
	}
}

func BenchmarkReviewStrokeRectTranslated(b *testing.B) {
	p := NewPixelPainter(make([]byte, 400*300*4), 400, 300)
	p.PushTranslate(3, 4)
	p.PushClip(Rect{X: 0, Y: 0, W: 380, H: 280})
	for b.Loop() {
		p.StrokeRect(Rect{X: 10, Y: 10, W: 300, H: 200}, RGBA{R: 1, A: 200}, 3)
	}
}

func BenchmarkReviewPutPixelTranslated(b *testing.B) {
	p := NewPixelPainter(make([]byte, 64*64*4), 64, 64)
	p.PushTranslate(1, 1)
	for b.Loop() {
		for i := 0; i < 60; i++ {
			p.PutPixel(i, i, RGBA{R: 9, A: 255})
		}
	}
}

func BenchmarkReviewText(b *testing.B) {
	p := NewPixelPainter(make([]byte, 400*40*4), 400, 40)
	p.PushTranslate(2, 2)
	for b.Loop() {
		p.Text(0, 0, "The quick brown fox jumps 0123456789", RGBA{A: 255})
	}
}

func BenchmarkReviewCellFillStroke(b *testing.B) {
	p := NewCellPainter(120, 40)
	p.PushTranslate(1, 1)
	for b.Loop() {
		p.FillRect(Rect{X: 2, Y: 2, W: 100, H: 30}, RGBA{A: 255})
		p.StrokeRect(Rect{X: 2, Y: 2, W: 100, H: 30}, RGBA{A: 255}, 1)
	}
}

func BenchmarkReviewDrawImageOpaque(b *testing.B) {
	p := NewPixelPainter(make([]byte, 200*150*4), 200, 150)
	src := make([]byte, 200*150*4)
	for i := range src {
		src[i] = 0xFF
	}
	for b.Loop() {
		p.DrawImage(Rect{W: 200, H: 150}, src, 200, 150)
	}
}
