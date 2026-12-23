package tools

import (
	"github.com/juan/tdraw/internal/canvas"
)

// DefaultFreehandChar is the character the pencil and fill tools draw with
// until the caller picks another one.
const DefaultFreehandChar = '█'

// freehandBase carries the state shared by the pencil, eraser and fill tools:
// the drawing style and the canvas whose freehand layer they write to.
//
// The canvas is bound separately from the document because the Tool interface
// only hands tools a *model.Document, while the freehand layer lives on the
// canvas (canvas.Canvas.Cells). The application wires the two together with
// SetCanvas; a tool with no canvas simply draws nothing and records an error.
type freehandBase struct {
	cv   *canvas.Canvas
	char rune
	fg   string
	bg   string
	err  string
}

// SetCanvas binds the tool to the canvas holding the freehand layer.
func (b *freehandBase) SetCanvas(cv *canvas.Canvas) { b.cv = cv }

// Canvas returns the bound canvas, or nil when the tool is not bound yet.
func (b *freehandBase) Canvas() *canvas.Canvas { return b.cv }

// SetStyle sets the character and colors used for new freehand cells. A zero
// character falls back to DefaultFreehandChar so a stroke is always visible.
func (b *freehandBase) SetStyle(char rune, fg, bg string) {
	if char == 0 {
		char = DefaultFreehandChar
	}
	b.char = char
	b.fg = fg
	b.bg = bg
}

// Style returns the character and colors used for new freehand cells.
func (b *freehandBase) Style() (char rune, fg, bg string) {
	return b.drawChar(), b.fg, b.bg
}

// LastError returns the message from the most recent failed operation.
func (b *freehandBase) LastError() string { return b.err }

// drawChar returns the configured character, applying the default when unset.
func (b *freehandBase) drawChar() rune {
	if b.char == 0 {
		return DefaultFreehandChar
	}
	return b.char
}

// write draws a styled cell at (x, y), snapping to the grid when the canvas
// asks for it. It reports whether the cell content changed (false if the cell
// already had the same rune and colors).
func (b *freehandBase) write(x, y int) bool {
	if b.cv == nil {
		return false
	}
	x, y = b.cv.SnapToGrid(x, y)
	// Skip if the cell already has the same content.
	if old, ok := b.cv.GetCell(x, y); ok &&
		old.Rune == b.drawChar() && old.FGColor == b.fg && old.BGColor == b.bg {
		return false
	}
	b.cv.SetCell(x, y, b.drawChar(), b.fg, b.bg)
	return true
}

// erase removes the freehand cell at (x, y), snapping to the grid when the
// canvas asks for it. It reports whether a cell was there.
func (b *freehandBase) erase(x, y int) bool {
	if b.cv == nil {
		return false
	}
	x, y = b.cv.SnapToGrid(x, y)
	if !b.cv.HasCell(x, y) {
		return false
	}
	b.cv.ClearCell(x, y)
	return true
}

// eachLinePoint calls fn for every cell on the straight line from (x0,y0) to
// (x1,y1) inclusive, using Bresenham's line algorithm.
//
// A drag delivers mouse positions in coarse steps, so connecting consecutive
// positions with a line rather than plotting single points is what keeps a fast
// stroke free of gaps.
func eachLinePoint(x0, y0, x1, y1 int, fn func(x, y int)) {
	dx := absDiff(x1 - x0)
	dy := absDiff(y1 - y0)

	stepX, stepY := 1, 1
	if x1 < x0 {
		stepX = -1
	}
	if y1 < y0 {
		stepY = -1
	}

	err := dx - dy
	limit := dx + dy + 2
	for i := 0; ; i++ {
		fn(x0, y0)
		if x0 == x1 && y0 == y1 {
			return
		}
		if i >= limit {
			return
		}
		e2 := 2 * err
		if e2 > -dy {
			err -= dy
			x0 += stepX
		}
		if e2 < dx {
			err += dx
			y0 += stepY
		}
	}
}

func absDiff(v int) int {
	if v < 0 {
		return -v
	}
	return v
}
