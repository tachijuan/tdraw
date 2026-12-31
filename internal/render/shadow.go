package render

import (
	"github.com/juan/tdraw/internal/model"
)

// renderShadow blits a dimmed copy of the shape offset by (1,1) over whatever
// has already been drawn.
//
// Callers draw the shadow immediately before the shape's own body (RenderDocument
// and RenderShape both do), so the body covers the part of the shadow that falls
// under it and every shape drawn later — a higher Z, or the connectors — covers
// the rest. The shadow therefore paints OVER the objects below its shape, which
// is what a drop shadow is for, instead of hiding under everything.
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
			buf.Set(shape.X+1+x, shape.Y+1+y, Cell{Rune: c.Rune, FGColor: ColorShadow})
		}
	}
}

// RenderShadows draws the drop shadow of every visible, shadow-enabled shape of
// the document, in Z order, as a pass of its own. RenderDocument no longer
// calls it — it draws each shadow immediately before its own body so a shadow
// lands on the objects below its shape — but the standalone pass remains for
// callers that want every shadow under every body; RenderShape gives a single
// shape the same effect.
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
