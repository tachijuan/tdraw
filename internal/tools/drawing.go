package tools

import (
	"sort"

	"github.com/juan/tdraw/internal/canvas"
	"github.com/juan/tdraw/internal/model"
)

// CollectFreehandDrawing turns the freehand cells inside the world rectangle
// (x0,y0)-(x1,y1) — the corners may be given in any order — into a drawing
// object: a ShapeFreehand whose bounding box covers the collected cells and
// whose Freehand cells carry each cell's rune and colors as offsets from the
// box's top-left corner.
//
// The collected cells are removed from the canvas, so from here on the drawing
// lives on exactly one layer — the document — and the select, move, group and
// delete machinery treats it like any other shape. Moving the shape carries the
// whole drawing because its cells are offsets from the shape's position.
//
// It returns nil when the rectangle holds no freehand cells, leaving the canvas
// untouched, so callers can treat "no drawing here" as "nothing to do".
func CollectFreehandDrawing(cv *canvas.Canvas, x0, y0, x1, y1 int) *model.Shape {
	if cv == nil {
		return nil
	}
	if x1 < x0 {
		x0, x1 = x1, x0
	}
	if y1 < y0 {
		y0, y1 = y1, y0
	}
	inRect := func(p canvas.Point) bool {
		return p.X >= x0 && p.X <= x1 && p.Y >= y0 && p.Y <= y1
	}

	// Bounding box of the collected cells.
	minX, minY, maxX, maxY := 0, 0, 0, 0
	found := false
	for p := range cv.Cells {
		if !inRect(p) {
			continue
		}
		if !found {
			minX, minY, maxX, maxY = p.X, p.Y, p.X, p.Y
			found = true
			continue
		}
		if p.X < minX {
			minX = p.X
		}
		if p.Y < minY {
			minY = p.Y
		}
		if p.X > maxX {
			maxX = p.X
		}
		if p.Y > maxY {
			maxY = p.Y
		}
	}
	if !found {
		return nil
	}

	s := model.NewShape(model.ShapeFreehand, minX, minY, maxX-minX+1, maxY-minY+1)
	// A drawing has no border of its own; its cells are its silhouette.
	s.BorderStyle = model.BorderNone
	for p, cd := range cv.Cells {
		if !inRect(p) {
			continue
		}
		s.Freehand = append(s.Freehand, model.FreehandCell{
			DX:   p.X - minX,
			DY:   p.Y - minY,
			Rune: cd.Rune,
			FG:   cd.FGColor,
			BG:   cd.BGColor,
		})
	}
	// Row-major order: the map's iteration order is random, and a deterministic
	// cell list keeps the saved document (and the undo comparison) stable.
	sort.Slice(s.Freehand, func(i, j int) bool {
		if s.Freehand[i].DY != s.Freehand[j].DY {
			return s.Freehand[i].DY < s.Freehand[j].DY
		}
		return s.Freehand[i].DX < s.Freehand[j].DX
	})

	// The cells move to the shape: they leave the canvas layer behind.
	for p := range cv.Cells {
		if inRect(p) {
			cv.ClearCell(p.X, p.Y)
		}
	}
	if cv.Doc != nil {
		cv.Doc.Dirty = true
	}
	return s
}

// SetCanvas binds the select tool to the canvas whose freehand layer the lasso
// picks up: drag-selecting cells that hold freehand marks converts them into a
// drawing object (see CollectFreehandDrawing), so a pencil stroke can be
// selected, moved and deleted like any other object. A select tool with no
// canvas simply never picks strokes up.
func (t *SelectTool) SetCanvas(cv *canvas.Canvas) { t.fcv = cv }
