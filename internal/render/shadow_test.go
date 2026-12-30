package render

import (
	"testing"

	"github.com/juan/tdraw/internal/model"
)

// A shape away from the origin still casts its shadow: the scratch buffer the
// shadow is copied through must be positioned at the shape's own coordinates,
// not at (0,0).
func TestRenderShapeShadowAtOffsetPosition(t *testing.T) {
	s := model.NewShape(model.ShapeRect, 4, 2, 3, 3)
	s.Shadow = true
	s.FGColor = "196"

	got := renderToString(t, 10, 8, s, false)
	// The shadow is an L-shaped offset copy; the part hidden behind the box is
	// covered by the (opaque) shape body.
	want := "\n" + // the two rows above the shape
		"\n" +
		"    ┌─┐\n" +
		"    │ │┐\n" +
		"    └─┘│\n" +
		"     └─┘\n"
	if got != want {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}

	buf := NewCellBuffer(10, 8)
	NewRenderer().RenderShape(buf, s, false)
	// The shape keeps its own colors...
	c, _ := buf.Get(4, 2)
	if c.FGColor != "196" {
		t.Errorf("shape border fg = %q, want 196", c.FGColor)
	}
	// ...while the shadow cells take the shadow color.
	c, _ = buf.Get(7, 5)
	if c.Rune == BlankRune {
		t.Fatalf("no shadow cell at (7,5); got:\n%s", buf.ToText())
	}
	if c.FGColor != ColorShadow {
		t.Errorf("shadow cell fg = %q, want %q", c.FGColor, ColorShadow)
	}
}

func TestRenderShapeWithoutShadowHasNoShadowCells(t *testing.T) {
	s := model.NewShape(model.ShapeRect, 4, 2, 5, 3)

	buf := NewCellBuffer(12, 8)
	NewRenderer().RenderShape(buf, s, false)
	for y := 0; y < buf.Height; y++ {
		for x := 0; x < buf.Width; x++ {
			c, _ := buf.Get(x, y)
			if c.FGColor == ColorShadow {
				t.Errorf("cell (%d,%d) has shadow color on a shape without shadow:\n%s", x, y, buf.ToText())
			}
		}
	}
}

// In RenderDocument every shadow is drawn before any shape body, so a shape's
// body always wins over a shadow that falls underneath it.
func TestRenderDocumentShadowCompositesUnderShapes(t *testing.T) {
	a := model.NewShape(model.ShapeRect, 0, 0, 5, 3)
	a.Shadow = true
	b := model.NewShape(model.ShapeRect, 3, 2, 5, 3)
	b.FGColor = "39"
	b.FillChar = '░'
	b.BGColor = "235"

	doc := model.NewDocument()
	doc.AddShape(a)
	doc.AddShape(b)

	buf := NewCellBuffer(12, 8)
	NewRenderer().RenderDocument(buf, doc, nil)

	// A's shadow lands under B; B's border and fill overwrite it.
	c, _ := buf.Get(3, 3) // B's left border
	if c.Rune != '│' || c.FGColor != "39" {
		t.Errorf("cell (3,3) = %q/%q, want B's border in 39", c.Rune, c.FGColor)
	}
	c, _ = buf.Get(4, 3) // B's filled interior
	if c.BGColor != "235" || c.FGColor != "39" {
		t.Errorf("cell (4,3) fg/bg = %q/%q, want 39/235", c.FGColor, c.BGColor)
	}
	// A's shadow still shows where nothing covers it (below A, left of B).
	c, _ = buf.Get(1, 3)
	if c.Rune != '└' || c.FGColor != ColorShadow {
		t.Errorf("cell (1,3) = %q/%q, want shadow '└' in %s", c.Rune, c.FGColor, ColorShadow)
	}
}

// Toggling the flag on the live document changes the rendering immediately,
// which is what makes undo/redo of the shadow toggle work.
func TestRenderDocumentShadowFollowsLiveState(t *testing.T) {
	s := model.NewShape(model.ShapeRect, 1, 1, 3, 3)
	s.Shadow = true
	doc := model.NewDocument()
	doc.AddShape(s)

	r := NewRenderer()
	withShadow := NewCellBuffer(6, 6)
	r.RenderDocument(withShadow, doc, nil)
	found := false
	for y := 0; y < withShadow.Height; y++ {
		for x := 0; x < withShadow.Width; x++ {
			c, _ := withShadow.Get(x, y)
			if c.FGColor == ColorShadow {
				found = true
			}
		}
	}
	if !found {
		t.Fatalf("no shadow cells rendered:\n%s", withShadow.ToText())
	}

	// AddShape stores the shape by value, so the toggle goes through the
	// document's own copy — the same live state an undo restores.
	doc.GetShape(s.ID).Shadow = false
	withoutShadow := NewCellBuffer(6, 6)
	r.RenderDocument(withoutShadow, doc, nil)
	for y := 0; y < withoutShadow.Height; y++ {
		for x := 0; x < withoutShadow.Width; x++ {
			c, _ := withoutShadow.Get(x, y)
			if c.FGColor == ColorShadow {
				t.Errorf("shadow cell at (%d,%d) after clearing the flag:\n%s", x, y, withoutShadow.ToText())
			}
		}
	}
}

// A shaped outline's shadow follows the shape's silhouette: cells are cast only
// within the bounding box shifted by one, never further out.
func TestRenderDocumentShadowFollowsOutline(t *testing.T) {
	s := model.NewShape(model.ShapeDiamond, 2, 1, 7, 5)
	s.Shadow = true
	doc := model.NewDocument()
	doc.AddShape(s)

	buf := NewCellBuffer(14, 10)
	NewRenderer().RenderDocument(buf, doc, nil)

	// The diamond's bottom vertex casts a shadow one cell down and right.
	c, _ := buf.Get(6, 6)
	if c.Rune == BlankRune || c.FGColor != ColorShadow {
		t.Errorf("vertex shadow at (6,6) = %q/%q, want a shadow cell in %s", c.Rune, c.FGColor, ColorShadow)
	}

	// No shadow cell anywhere outside the bounding box shifted by (1,1).
	for y := 0; y < buf.Height; y++ {
		for x := 0; x < buf.Width; x++ {
			c, _ := buf.Get(x, y)
			if c.FGColor != ColorShadow {
				continue
			}
			if x < 2 || x > 2+7 || y < 1 || y > 1+5 {
				t.Errorf("shadow cell (%d,%d) outside the offset bounding box:\n%s", x, y, buf.ToText())
			}
		}
	}
}

// A parallelogram's top edge reaches past its bounding box, and its shadow has
// to cover that whole silhouette.
func TestRenderShapeShadowCoversParallelogramSkew(t *testing.T) {
	s := model.NewShape(model.ShapeParallelogram, 0, 0, 4, 3)
	s.Shadow = true

	buf := NewCellBuffer(10, 6)
	NewRenderer().RenderShape(buf, s, false)

	// The top edge's last cell sits at local x = w-1+skew = 5; its shadow lands
	// at (6,1), one cell past the bounding box.
	c, _ := buf.Get(6, 1)
	if c.Rune == BlankRune || c.FGColor != ColorShadow {
		t.Errorf("skew shadow at (6,1) = %q/%q, want a shadow cell in %s", c.Rune, c.FGColor, ColorShadow)
	}
}
