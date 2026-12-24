// Copyright (c) 2026 the go-widgets/painter authors. All rights reserved.
// Use of this source code is governed by a BSD-3-Clause license that can be
// found in the LICENSE file at the root of this repository.

package painter

import (
	"errors"
	"io"
	"math"
	"strconv"
	"unicode"
	"unicode/utf8"
)

// errInconsistent is what WriteANSI returns for a grid whose W, H and Cells
// disagree.
var errInconsistent = errors.New("painter: grid size does not match its cells")

// Cell is one terminal cell — a rune plus a foreground and background
// colour. Painters serialize cell grids into ANSI escape sequences at
// render time.
type Cell struct {
	Rune rune
	Fg   RGBA
	Bg   RGBA
}

// CellPainter maps the primitive set onto a fixed-size cell grid.
// Coordinates are in cells; a rectangle of size (10, 3) is 10 cells
// wide and 3 cells tall regardless of the terminal's font.
//
// Colour: written to a 24-bit-ANSI-truecolor terminal at flush time.
// The primitive set carries full RGBA; the terminal handles quantiz-
// ation. This keeps the widget code identical between pixel + cell
// back-ends.
type CellPainter struct {
	W     int
	H     int
	Cells []Cell

	// clip confines writes to the top rect (empty = whole grid). See Clipper.
	clip []Rect

	// off is the active translation stack; the top is added to every
	// coordinate before it is clipped or written. Managed via
	// PushTranslate / PopTranslate — see Translator.
	off []offset

	// far is true while the top translation carries a residue; see PixelPainter.
	far bool
}

// PushClip confines subsequent writes to r (intersected with any enclosing
// clip). Implements Clipper.
func (p *CellPainter) PushClip(r Rect) { p.clip = pushClip(p.clip, shiftRect(p.off, r)) }

// PopClip removes the most recent PushClip. Implements Clipper.
func (p *CellPainter) PopClip() { p.clip = popClip(p.clip) }

// ClipBounds reports the clip in force in the caller's coordinates. Implements
// ClipBounder.
func (p *CellPainter) ClipBounds() (Rect, bool) { return clipBounds(p.clip, p.off) }

// PushTranslate shifts subsequent drawing by dx,dy, on top of any enclosing
// translation. Implements Translator.
func (p *CellPainter) PushTranslate(dx, dy int) {
	p.off = pushOffset(p.off, dx, dy)
	p.far = hasResidue(p.off)
}

// PopTranslate removes the most recent PushTranslate. Implements Translator.
func (p *CellPainter) PopTranslate() {
	p.off = popOffset(p.off)
	p.far = hasResidue(p.off)
}

// maxCells bounds the grid NewCellPainter allocates.
const maxCells = 1 << 22

// NewCellPainter builds a fresh painter over an allocated grid. The
// grid is initialized to space + black on black — the widget draws
// its own background. A CellPainter whose W, H and Cells disagree (a negative
// size, or fewer than W*H cells) draws nothing and WriteANSI returns an error.
//
// NewCellPainter allocates at most maxCells = 4194304 (1<<22) cells, 48 MiB:
// far above any terminal. A larger grid, or a negative size, is refused: the
// painter returned has that W and H and no cells. A caller that really wants a
// larger grid builds the CellPainter with its own Cells.
func NewCellPainter(w, h int) *CellPainter {
	// areaFits does not form w*h, which could wrap into a valid length.
	if !areaFits(maxCells, w, h) {
		return &CellPainter{W: w, H: h}
	}
	cells := make([]Cell, w*h)
	for i := range cells {
		cells[i].Rune = ' '
	}
	return &CellPainter{W: w, H: h, Cells: cells}
}

// FillRect paints a solid block of cells. The rune stays ' '; only
// the background colour is set. StrokeRect overlays box characters
// on top.
func (p *CellPainter) FillRect(r Rect, c RGBA) {
	// Where the fill may write is one rectangle, decided before the first cell:
	// the grid and the clip bound the loops, so a fill with a huge or negative
	// size neither runs for ever nor wraps.
	if !p.usable() {
		return
	}
	eff := intersect(shiftRect(p.off, r), Rect{W: p.W, H: p.H})
	if n := len(p.clip); n > 0 {
		eff = intersect(eff, p.clip[n-1])
	}
	for y := eff.Y; y < eff.Y+eff.H; y++ {
		for x := eff.X; x < eff.X+eff.W; x++ {
			p.Cells[y*p.W+x] = Cell{Rune: ' ', Bg: c}
		}
	}
}

// StrokeRect draws a 1-cell-wide box using Unicode box-draw runes.
// lineW is ignored — a terminal cell is atomic.
func (p *CellPainter) StrokeRect(r Rect, c RGBA, lineW int) {
	if r.W <= 0 || r.H <= 0 || !p.usable() {
		return
	}
	// Walked in SURFACE coordinates, as PixelPainter.StrokeRect does: r moved by
	// the translation once, exactly, and none left for the writes below.
	r = shiftRect(p.off, r)
	off, far := p.off, p.far
	p.off, p.far = nil, false
	// The runs are cut to the visible part first: r may be far larger than the
	// grid, and an edge the clip hides draws nothing.
	// Nothing visible makes v the zero Rect: setFg clips each corner and every run
	// below is empty, so no early return is needed (and none costs anything here).
	v := p.visible(r)
	x0, y0 := r.X, r.Y
	x1, y1 := satAdd(r.X, r.W-1), satAdd(r.Y, r.H-1)
	// corners
	p.setFg(x0, y0, '┌', c)
	p.setFg(x1, y0, '┐', c)
	p.setFg(x0, y1, '└', c)
	p.setFg(x1, y1, '┘', c)
	// horizontals
	xa, xb := clipRun(x0+1, r.W-2, v.X, v.X+v.W)
	for x := xa; x < xb; x++ {
		p.setFg(x, y0, '─', c)
		p.setFg(x, y1, '─', c)
	}
	// verticals
	ya, yb := clipRun(y0+1, r.H-2, v.Y, v.Y+v.H)
	for y := ya; y < yb; y++ {
		p.setFg(x0, y, '│', c)
		p.setFg(x1, y, '│', c)
	}
	// Not deferred: nothing between the save and this line calls out of the
	// package (setFg writes the painter's own cells), so there is no panic a
	// caller could recover from with the translation still dropped.
	p.off, p.far = off, far
	_ = lineW
}

// visible is the part of r this painter can write, in the caller's coordinates:
// see [visibleRect].
func (p *CellPainter) visible(r Rect) Rect {
	if !p.usable() {
		return Rect{}
	}
	return visibleRect(p.off, p.clip, p.W, p.H, r)
}

// FillRoundRect can't round on a cell grid (a cell is atomic), so it
// falls back to a square FillRect -- the rounding is a no-op here.
func (p *CellPainter) FillRoundRect(r Rect, radius int, c RGBA) {
	_ = radius
	p.FillRect(r, c)
}

// StrokeRoundRect falls back to the square box-draw StrokeRect on a cell grid.
func (p *CellPainter) StrokeRoundRect(r Rect, radius int, c RGBA, lineW int) {
	_ = radius
	p.StrokeRect(r, c, lineW)
}

// PutPixel paints a single cell as a filled block character. Useful
// for pixel-precise widgets that want to render "dots" on a terminal.
func (p *CellPainter) PutPixel(x, y int, c RGBA) {
	if !p.usable() {
		return
	}
	p.setFg(x, y, '█', c)
}

// usable reports whether W, H and Cells agree: both sizes non-negative and
// W*H cells held. A painter that fails this draws nothing; the product is
// never formed in an int, which wraps on 32 bits.
func (p *CellPainter) usable() bool { return areaFits(len(p.Cells), p.W, p.H) }

// Text writes s as-is starting at (x, y) — one rune per cell. UTF-8
// wide characters are not policed at this prototype stage; a produc-
// tion CellPainter would use golang.org/x/text/width.
func (p *CellPainter) Text(x, y int, s string, ink RGBA) {
	if !p.usable() {
		return
	}
	// x+i (i below len(s)) wraps only when x is this close to the int maximum;
	// under a translation the wrapped column could land on the grid.
	if x > math.MaxInt-len(s) {
		p.textWide(x, y, s, ink)
		return
	}
	i := 0
	for _, r := range s {
		p.setFg(x+i, y, r, ink)
		i++
	}
}

// textWide is Text for a run whose columns do not fit an int in the caller's
// coordinates: each column is moved onto the grid in wide arithmetic.
func (p *CellPainter) textWide(x, y int, s string, ink RGBA) {
	o := currentOffset(p.off)
	col := wideOf(x).add(wideOf(o.dx)).add(o.ex)
	row := shiftExact(y, o.dy, o.ey)
	off, far := p.off, p.far
	p.off, p.far = nil, false
	defer func() { p.off, p.far = off, far }()
	for _, r := range s {
		p.setFg(col.sat(), row, r, ink) // setFg drops what misses the grid
		col = col.add(wideOf(1))
	}
}

// Size returns width × height in cells.
func (p *CellPainter) Size() (int, int) { return p.W, p.H }

// setFg writes a rune + fg without touching the existing bg.
func (p *CellPainter) setFg(x, y int, r rune, fg RGBA) {
	if len(p.off) != 0 { // far implies a translation
		if p.far {
			x, y = shiftPointFar(p.off, x, y)
		} else if nx, ny, ok := shiftPoint(p.off, x, y); ok {
			x, y = nx, ny
		} else {
			x, y = shiftPointSat(p.off, x, y)
		}
	}
	if x < 0 || y < 0 || x >= p.W || y >= p.H {
		return
	}
	if !clipAllows(p.clip, x, y) {
		return
	}
	c := &p.Cells[y*p.W+x]
	c.Rune = r
	c.Fg = fg
}

// WriteANSI serializes the grid as a single ANSI-encoded string
// (24-bit truecolor). Each row is prefixed with `\x1b[<y+1>;1H` so
// it starts at column 1 of its own row regardless of terminal wrap /
// raw-mode CR handling — the previous `\n`-only terminator broke in
// raw-mode Terminal.app (ONLCR off): LF alone doesn't reset column,
// so rows 1..N would be written to wrapped positions and the frame
// would end up blank except for the last row.
//
// Control and format runes held by cells are replaced (see printable). A frame
// larger than ansiChunk reaches w in several Writes; the count returned is the
// total written, including on error.
func (p *CellPainter) WriteANSI(w io.Writer) (int, error) {
	if !p.usable() {
		return 0, errInconsistent
	}
	// A grid with no column has no cell to write, however many rows it claims: the
	// output would grow with H alone.
	if p.W == 0 || p.H == 0 {
		return 0, nil
	}
	// The output is handed over in pieces of about ansiChunk, so the memory held
	// does not grow with the grid.
	buf := make([]byte, 0, min(p.W*p.H, ansiChunk/cellBytes)*cellBytes+cellBytes)
	written := 0
	for y := 0; y < p.H; y++ {
		buf = append(buf, "\x1b["...)
		buf = strconv.AppendInt(buf, int64(y)+1, 10)
		buf = append(buf, ";1H"...)
		for _, c := range p.Cells[y*p.W : y*p.W+p.W] {
			// truecolor fg + bg + rune
			buf = appendColor(append(buf, "\x1b[38;2;"...), c.Fg)
			buf = appendColor(append(buf, "\x1b[48;2;"...), c.Bg)
			buf = utf8.AppendRune(buf, printable(c.Rune))
			if len(buf) >= ansiChunk {
				n, err := w.Write(buf)
				written += n
				if err != nil {
					return written, err
				}
				buf = buf[:0]
			}
		}
		buf = append(buf, "\x1b[0m"...)
	}
	n, err := w.Write(buf)
	return written + n, err
}

const (
	// ansiChunk is the size at which WriteANSI hands its buffer to the writer;
	// a smaller frame is one Write.
	ansiChunk = 1 << 20
	// cellBytes is room for one cell: two colour sequences and a rune.
	cellBytes = 48
)

// appendColor ends an SGR truecolor sequence with the three components of c.
func appendColor(buf []byte, c RGBA) []byte {
	buf = strconv.AppendUint(buf, uint64(c.R), 10)
	buf = append(buf, ';')
	buf = strconv.AppendUint(buf, uint64(c.G), 10)
	buf = append(buf, ';')
	buf = strconv.AppendUint(buf, uint64(c.B), 10)
	return append(buf, 'm')
}

// printable is the rune WriteANSI sends for a cell holding r: a C0, DEL or C1
// control and a Unicode format character (category Cf) become U+FFFD, and the
// zero rune of an unset Cell a space. It does not measure widths: a combining
// mark takes no column and a wide rune takes two.
func printable(r rune) rune {
	switch {
	case r == 0:
		return ' '
	case unicode.IsControl(r), unicode.Is(unicode.Cf, r):
		return utf8.RuneError
	}
	return r
}
