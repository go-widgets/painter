package painter

import "testing"

// The usual widget border: a small radius, one pixel wide.
func BenchmarkStrokeRoundRectThinBorder(b *testing.B) {
	p := NewPixelPainter(make([]byte, 200*100*4), 200, 100)
	b.ReportAllocs()
	for b.Loop() {
		p.StrokeRoundRect(Rect{X: 10, Y: 10, W: 120, H: 30}, 6, RGBA{R: 1, A: 200}, 1)
	}
}

// A thick border with a large radius.
func BenchmarkStrokeRoundRectThick(b *testing.B) {
	p := NewPixelPainter(make([]byte, 400*300*4), 400, 300)
	b.ReportAllocs()
	for b.Loop() {
		p.StrokeRoundRect(Rect{X: 10, Y: 10, W: 300, H: 200}, 60, RGBA{R: 1, A: 200}, 20)
	}
}

func BenchmarkFillRoundRectSmall(b *testing.B) {
	p := NewPixelPainter(make([]byte, 200*100*4), 200, 100)
	b.ReportAllocs()
	for b.Loop() {
		p.FillRoundRect(Rect{X: 10, Y: 10, W: 120, H: 30}, 6, RGBA{R: 1, A: 200})
	}
}

func BenchmarkFillRoundRectLarge(b *testing.B) {
	p := NewPixelPainter(make([]byte, 400*300*4), 400, 300)
	b.ReportAllocs()
	for b.Loop() {
		p.FillRoundRect(Rect{X: 10, Y: 10, W: 300, H: 200}, 60, RGBA{R: 1, A: 200})
	}
}
