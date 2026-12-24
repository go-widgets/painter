# Reference timing for BenchmarkReduce*/pillow: Pillow's area reduction of an
# RGBA picture on premultiplied alpha, one thread. Only the loop is timed.
# argv: mode(resize|reduce) srcW srcH dstW dstH alpha; loops for at least half a second
import sys
import time

from PIL import Image

mode = sys.argv[1]
sw, sh, dw, dh, alpha = map(int, sys.argv[2:7])
px = bytearray(sw * sh * 4)
for i in range(0, len(px), 4):
    px[i], px[i + 1], px[i + 2], px[i + 3] = i & 255, (i >> 3) & 255, (i >> 5) & 255, alpha
im = Image.frombytes("RGBA", (sw, sh), bytes(px))


def op():
    if mode == "reduce":
        return im.reduce((sw // dw, sh // dh))
    return im.resize((dw, dh), Image.Resampling.BOX)


op()
start = time.perf_counter_ns()
n = 0
while time.perf_counter_ns() - start < 500_000_000:
    op()
    n += 1
print((time.perf_counter_ns() - start) / n)
