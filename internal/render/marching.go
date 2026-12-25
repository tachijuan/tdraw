package render

import (
	"github.com/juan/tdraw/internal/model"
)

// MarchingAntsPeriod is the length of the dash cycle used by the animated
// selection box: two dash cells followed by two gap cells. Shifting the
// pattern by one cell per frame makes the dashes appear to march.
const MarchingAntsPeriod = 4

// marchingAntsDash is how many consecutive cells of each period are drawn
// before a gap.
const marchingAntsDash = 2

// RenderMarchingBox draws an animated dashed rectangle ("marching ants") one
// cell outside the inclusive bounds (x0, y0)-(x1, y1), marking the extent of
// a multi-selection.
//
// The dash pattern is shifted by offset cells: animation frames pass
// increasing offsets so the dashes appear to crawl around the box. offset may
// be any integer; it is normalised internally. Coordinates outside the buffer
// are clipped by CellBuffer.Set, so a box hanging off the screen edge draws
// only its visible part.
func (r *Renderer) RenderMarchingBox(buf *CellBuffer, x0, y0, x1, y1, offset int) {
	if r == nil || buf == nil || x1 < x0 || y1 < y0 {
		return
	}
	horiz, vert := '─', '│'
	if model.ASCIIOnly() {
		horiz, vert = '-', '|'
	}
	// The box sits one cell outside the content bounds, matching the
	// single-shape selection box.
	bx0, by0, bx1, by1 := x0-1, y0-1, x1+1, y1+1
	dashOn := func(n int) bool {
		k := (n + offset) % MarchingAntsPeriod
		if k < 0 {
			k += MarchingAntsPeriod
		}
		return k < marchingAntsDash
	}
	cell := Cell{FGColor: ColorSelectionHandle}

	// Horizontal edges.
	cell.Rune = horiz
	for x := bx0; x <= bx1; x++ {
		if dashOn(x) {
			buf.Set(x, by0, cell)
			buf.Set(x, by1, cell)
		}
	}
	// Vertical edges. Corner cells belong to both loops; when the patterns
	// dash at a corner both, the vertical glyph is drawn last.
	cell.Rune = vert
	for y := by0; y <= by1; y++ {
		if dashOn(y) {
			buf.Set(bx0, y, cell)
			buf.Set(bx1, y, cell)
		}
	}
}
