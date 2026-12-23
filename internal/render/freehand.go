package render

import (
	"github.com/juan/tdraw/internal/canvas"
)

// RenderFreehand draws a freehand cell layer into buf.
//
// cells maps world coordinates to cell content; originX/originY is the world
// coordinate that lands on the buffer's (0,0), so passing the viewport origin
// turns the sparse world-coordinate layer into screen coordinates. Cells that
// fall outside the buffer are dropped by CellBuffer.Set.
func RenderFreehand(buf *CellBuffer, cells map[canvas.Point]canvas.CellData, originX, originY int) {
	if buf == nil || len(cells) == 0 {
		return
	}
	for p, cd := range cells {
		rn := cd.Rune
		if rn == 0 {
			rn = BlankRune
		}
		buf.Set(p.X-originX, p.Y-originY, Cell{Rune: rn, FGColor: cd.FGColor, BGColor: cd.BGColor})
	}
}

// RenderCanvasFreehand draws the canvas's freehand layer into buf, shifted by
// the canvas viewport.
//
// Callers draw this before the shapes so that shapes composite on top of the
// freehand layer.
func (r *Renderer) RenderCanvasFreehand(buf *CellBuffer, cv *canvas.Canvas) {
	if r == nil || buf == nil || cv == nil {
		return
	}
	RenderFreehand(buf, cv.Cells, cv.ViewportX, cv.ViewportY)
}
