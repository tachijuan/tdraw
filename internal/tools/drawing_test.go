package tools

import (
	"testing"

	"github.com/juan/tdraw/internal/canvas"
	"github.com/juan/tdraw/internal/model"
)

// newDrawingCanvas returns a canvas with its own document, for the drawing
// object tests.
func newDrawingCanvas(t *testing.T, w, h int) *canvas.Canvas {
	t.Helper()
	return canvas.NewCanvas(nil, w, h)
}

// TestCollectFreehandDrawingGroupsAndRemoves verifies the conversion: the cells
// inside the rectangle become one ShapeFreehand whose cells carry their runes
// and colors as offsets from the bounding box, and they leave the canvas.
func TestCollectFreehandDrawingGroupsAndRemoves(t *testing.T) {
	cv := newDrawingCanvas(t, 40, 20)
	cv.SetCell(3, 2, '#', "", "")
	cv.SetCell(4, 2, '#', "205", "")
	cv.SetCell(9, 8, '*', "", "") // outside the lasso rectangle

	s := CollectFreehandDrawing(cv, 1, 1, 6, 4)
	if s == nil {
		t.Fatal("CollectFreehandDrawing returned nil for a rectangle holding two cells")
	}
	if s.Type != model.ShapeFreehand {
		t.Errorf("shape type = %v, want a freehand drawing", s.Type)
	}
	if s.X != 3 || s.Y != 2 || s.Width != 2 || s.Height != 1 {
		t.Errorf("drawing bounds = (%d,%d) %dx%d, want (3,2) 2x1", s.X, s.Y, s.Width, s.Height)
	}
	if len(s.Freehand) != 2 {
		t.Fatalf("drawing holds %d cells, want 2", len(s.Freehand))
	}
	// Row-major order, offsets from the top-left, colors preserved.
	if s.Freehand[0] != (model.FreehandCell{DX: 0, DY: 0, Rune: '#', FG: "", BG: ""}) {
		t.Errorf("cell 0 = %+v", s.Freehand[0])
	}
	if s.Freehand[1] != (model.FreehandCell{DX: 1, DY: 0, Rune: '#', FG: "205", BG: ""}) {
		t.Errorf("cell 1 = %+v", s.Freehand[1])
	}
	// The cells left the canvas; the untouched one stays.
	if n := cv.CellCount(); n != 1 {
		t.Errorf("canvas holds %d cells after the conversion, want 1", n)
	}
	if _, ok := cv.GetCell(9, 8); !ok {
		t.Error("the cell outside the rectangle was collected too")
	}
	if cv.Doc == nil || !cv.Doc.Dirty {
		t.Error("the conversion should mark the document dirty")
	}
}

// TestCollectFreehandDrawingEmptyAndNil verify the no-op paths: a rectangle
// with no freehand cells and a nil canvas both collect nothing.
func TestCollectFreehandDrawingEmptyAndNil(t *testing.T) {
	cv := newDrawingCanvas(t, 40, 20)
	cv.SetCell(5, 5, '#', "", "")

	if s := CollectFreehandDrawing(cv, 10, 10, 20, 20); s != nil {
		t.Errorf("empty rectangle collected %+v, want nil", s)
	}
	if s := CollectFreehandDrawing(nil, 0, 0, 39, 19); s != nil {
		t.Errorf("nil canvas collected %+v, want nil", s)
	}
	if n := cv.CellCount(); n != 1 {
		t.Errorf("no-op collections touched the canvas: %d cells, want 1", n)
	}
	// Corners may be given in any order.
	if s := CollectFreehandDrawing(cv, 6, 6, 4, 4); s == nil {
		t.Error("reversed rectangle corners collected nothing")
	}
}

// TestSelectToolLassoPicksUpFreehandDrawing drives the whole flow through the
// select tool: a lasso over freehand marks creates the drawing object and
// selects it, dragging moves it, delete removes it.
func TestSelectToolLassoPicksUpFreehandDrawing(t *testing.T) {
	cv := newDrawingCanvas(t, 40, 20)
	cv.SetCell(5, 3, '█', "", "")
	cv.SetCell(6, 3, '█', "", "")
	doc := cv.Doc

	sel := NewSelectTool()
	sel.SetCanvas(cv)
	sel.Activate(doc)

	// Lasso the stroke.
	sel.HandleMouse(press(3, 2), doc)
	sel.HandleMouse(move(9, 6), doc)
	sel.HandleMouse(release(9, 6), doc)

	if len(doc.Shapes) != 1 {
		t.Fatalf("lasso created %d shapes, want the 1 drawing object", len(doc.Shapes))
	}
	if doc.Shapes[0].Type != model.ShapeFreehand {
		t.Fatalf("shape type = %v, want a freehand drawing", doc.Shapes[0].Type)
	}
	if sel.SelectedID() != doc.Shapes[0].ID {
		t.Errorf("selected %q, want the drawing %q", sel.SelectedID(), doc.Shapes[0].ID)
	}
	if n := cv.CellCount(); n != 0 {
		t.Errorf("canvas holds %d cells after the lasso, want 0", n)
	}

	// Dragging the drawing translates its cells with it: the shape moves, the
	// cell offsets do not.
	sel.HandleMouse(press(5, 3), doc)
	sel.HandleMouse(move(8, 6), doc)
	sel.HandleMouse(release(8, 6), doc)
	s := doc.GetShape(doc.Shapes[0].ID)
	if s == nil {
		t.Fatal("the drawing disappeared on the drag")
	}
	if s.X != 8 || s.Y != 6 {
		t.Errorf("drawing moved to (%d,%d), want (8,6)", s.X, s.Y)
	}
	for i, c := range s.Freehand {
		if c.DY != 0 || c.DX != i {
			t.Errorf("cell %d offset = (%d,%d), want it to ride along unchanged", i, c.DX, c.DY)
		}
	}

	// Delete removes it.
	sel.HandleKey("delete", doc)
	if len(doc.Shapes) != 0 {
		t.Errorf("delete left %d shapes, want 0", len(doc.Shapes))
	}
}

// TestSelectToolLassoWithoutCanvasIsUnchanged verifies the select tool keeps
// its shape-only behaviour when no canvas is bound: a lasso over an empty
// canvas collects nothing and breaks nothing.
func TestSelectToolLassoWithoutCanvasIsUnchanged(t *testing.T) {
	doc := newDoc()
	sel := NewSelectTool()
	sel.Activate(doc)

	sel.HandleMouse(press(1, 1), doc)
	sel.HandleMouse(move(9, 9), doc)
	sel.HandleMouse(release(9, 9), doc)

	if len(doc.Shapes) != 0 {
		t.Errorf("lasso created %d shapes, want 0", len(doc.Shapes))
	}
	if sel.SelectedID() != "" {
		t.Errorf("selected %q, want nothing", sel.SelectedID())
	}
}
