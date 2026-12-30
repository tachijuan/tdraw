package render

import (
	"github.com/juan/tdraw/internal/model"
)

// renderShadow blits a dimmed copy of the shape offset by (1,1), but only onto
// cells that are currently empty so earlier drawing is never clobbered.
//
// The copy is made by drawing the shape's body into a scratch buffer positioned
// at the origin — renderBody draws at the shape's own absolute coordinates, so
// the scratch copy carries shifted X/Y rather than the live shape — and then
// blitted one cell down and right. Shadow cells keep the shape's rune (the
// outline follows the shape's silhouette, including slanted outlines) but take
// the flat ColorShadow foreground.
func (r *Renderer) renderShadow(buf *CellBuffer, shape *model.Shape) {
	w, h := shape.Width, shape.Height
	if w <= 0 || h <= 0 {
		return
	}
	// A parallelogram's top edge extends skew cells past its bounding box, so
	// the scratch buffer is that much wider to keep the whole silhouette.
	skew := 0
	if shape.Type == model.ShapeParallelogram {
		skew = h - 1
		if skew < 0 {
			skew = 0
		}
	}
	ghost := *shape
	ghost.X, ghost.Y = 0, 0
	tmp := NewCellBuffer(w+skew, h)
	r.renderBody(tmp, &ghost, false)
	for y := 0; y < h; y++ {
		for x := 0; x < w+skew; x++ {
			c, _ := tmp.Get(x, y)
			if c.Blank() {
				continue
			}
			tx, ty := shape.X+1+x, shape.Y+1+y
			if buf.IsBlank(tx, ty) {
				buf.Set(tx, ty, Cell{Rune: c.Rune, FGColor: ColorShadow})
			}
		}
	}
}

// RenderShadows draws the drop shadow of every visible, shadow-enabled shape of
// the document, in Z order. RenderDocument calls it as a pass of its own before
// any shape body is drawn, so every shadow composites under every shape and
// connector; callers that draw a single shape (a drag preview, for example) get
// the same effect through RenderShape instead.
func (r *Renderer) RenderShadows(buf *CellBuffer, doc *model.Document) {
	if r == nil || buf == nil || doc == nil {
		return
	}
	for _, i := range drawOrder(doc) {
		s := &doc.Shapes[i]
		if s.Hidden || !s.Shadow {
			continue
		}
		r.renderShadow(buf, s)
	}
}
