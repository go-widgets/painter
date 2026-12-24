package painter

import (
	"math"
	"math/big"
	"math/rand"
	"testing"
)

// boxBig is the real-number area mean of destination pixel (x, y), in exact
// rationals: the source pixel covers [i*dw, (i+1)*dw) and the destination pixel
// [x*sw, (x+1)*sw) on a common axis of length sw*dw, and likewise vertically.
// Colours are weighted by alpha.
func boxBig(src []byte, sw, sh, dw, dh, x, y int) (mean [4]*big.Rat) {
	overlap := func(i, unit, j, span int) int64 {
		return int64(max(0, min((i+1)*unit, (j+1)*span)-max(i*unit, j*span)))
	}
	var sum [4]*big.Int
	for k := range sum {
		sum[k] = new(big.Int)
	}
	for sy := 0; sy < sh; sy++ {
		wy := overlap(sy, dh, y, sh)
		if wy == 0 {
			continue
		}
		for sx := 0; sx < sw; sx++ {
			w := wy * overlap(sx, dw, x, sw)
			if w == 0 {
				continue
			}
			p := src[(sy*sw+sx)*4:]
			a := int64(p[3])
			for k := 0; k < 3; k++ {
				sum[k].Add(sum[k], big.NewInt(w*a*int64(p[k])))
			}
			sum[3].Add(sum[3], big.NewInt(w*a))
		}
	}
	for k := 0; k < 3; k++ {
		if sum[3].Sign() == 0 {
			mean[k] = new(big.Rat)
			continue
		}
		mean[k] = new(big.Rat).SetFrac(sum[k], sum[3])
	}
	mean[3] = new(big.Rat).SetFrac(sum[3], big.NewInt(int64(sw)*int64(sh)))
	return mean
}

// The STATED error bound, against an exact rational oracle: every channel of
// every pixel is at most one half from the real-number area mean, with no
// epsilon, and a pixel is left out only when that mean alpha is below one half.
func TestBoxWithinHalfOfTheExactMean(t *testing.T) {
	half := big.NewRat(1, 2)
	rng := rand.New(rand.NewSource(3))
	for _, c := range [][4]int{{64, 48, 32, 24}, {37, 23, 11, 7}, {40, 40, 1, 1}, {9, 6, 6, 4},
		{100, 30, 100, 9}, {30, 100, 7, 100}, {600, 600, 1, 1}} {
		sw, sh, dw, dh := c[0], c[1], c[2], c[3]
		for _, alpha := range []int{-1, 0xFF, 0x80, 1} {
			src := make([]byte, sw*sh*4)
			rng.Read(src)
			if alpha >= 0 {
				for i := 3; i < len(src); i += 4 {
					src[i] = byte(alpha)
				}
			}
			rows := 0
			boxReduce(Rect{W: dw, H: dh}, Rect{W: dw, H: dh}, src, sw, sh, func(y int, row []RGBA) {
				rows++
				for x, got := range row {
					want := boxBig(src, sw, sh, dw, dh, x, y)
					if got.A == 0 {
						if want[3].Cmp(half) >= 0 || got != (RGBA{}) {
							t.Fatalf("%v alpha %d (%d,%d): %v, mean alpha %v", c, alpha, x, y, got, want[3])
						}
						continue
					}
					for k, v := range [4]uint8{got.R, got.G, got.B, got.A} {
						d := new(big.Rat).Sub(big.NewRat(int64(v), 1), want[k])
						if d.Abs(d).Cmp(half) > 0 {
							t.Fatalf("%v alpha %d (%d,%d) ch%d: got %d, mean %v", c, alpha, x, y, k, v, want[k])
						}
					}
				}
			})
			if rows != dh {
				t.Fatalf("%v: %d rows put, want %d", c, rows, dh)
			}
		}
	}
}

// boxDiv is the integer quotient for every n, including where the reciprocal's
// high half is one too large (which pictures of an ordinary size never reach).
func TestBoxDivIsTheQuotient(t *testing.T) {
	check := func(n, d uint64) {
		t.Helper()
		if got := boxDiv(n, d, boxRecip(d)); got != n/d {
			t.Fatalf("boxDiv(%d, %d) = %d, want %d", n, d, got, n/d)
		}
	}
	for _, d := range []uint64{2, 3, 5, 7, 1 << 20, 1<<40 + 1, 1<<63 - 25, 1 << 63, math.MaxUint64} {
		for _, n := range []uint64{0, 1, d - 1, d, d + 1, 2*d - 1, math.MaxUint64/d*d - 1, math.MaxUint64 - 1, math.MaxUint64} {
			check(n, d)
		}
	}
	rng := rand.New(rand.NewSource(5))
	for i := 0; i < 100000; i++ {
		d := rng.Uint64()>>rng.Intn(63) | 2
		check(rng.Uint64(), d)
		check(d*(rng.Uint64()/d)-1, d)
	}
}

// An alpha mean below one half gives RGBA{}, not the colour with a zero alpha,
// before and after the quotient has cached a divisor.
func TestBoxQuotDropsAlphaRoundingToZero(t *testing.T) {
	q := boxQuot{norm: 4}
	for _, c := range []struct {
		a    uint64
		want RGBA
	}{{1, RGBA{}}, {2, RGBA{R: 255, G: 255, B: 255, A: 1}}, {1, RGBA{}}, {0, RGBA{}}} {
		if got := q.pixel(255*c.a, 255*c.a, 255*c.a, c.a); got != c.want {
			t.Fatalf("alpha sum %d of %d: %v, want %v", c.a, q.norm, got, c.want)
		}
	}
}
