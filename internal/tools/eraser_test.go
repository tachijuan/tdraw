package tools

import (
	"testing"

	"github.com/juan/tdraw/internal/canvas"
	"github.com/juan/tdraw/internal/model"
)

// newEraserCanvas returns a canvas and an activated eraser bound to it.
func newEraserCanvas(t *testing.T, w, h int) (*canvas.Canvas, *EraserTool) {
	t.Helper()
	cv := canvas.NewCanvas(nil, w, h)
	et := NewEraserTool()
	et.SetCanvas(cv)
	et.Activate(cv.Doc)
	return cv, et
}

func TestEraserToolIdentity(t *testing.T) {
	et := NewEraserTool()
	if et.Name() != "Eraser" {
		t.Errorf("Name() = %q, want Eraser", et.Name())
	}
	if et.Key() != "e" {
		t.Errorf("Key() = %q, want \"e\"", et.Key())
	}
	if et.CursorShape() == 0 {
		t.Error("CursorShape() should not be zero")
	}
}

func TestEraserToolSatisfiesTool(t *testing.T) {
	var _ Tool = NewEraserTool()
}

func TestEraserToolErasesOnPress(t *testing.T) {
	cv, et := newEraserCanvas(t, 40, 20)
	cv.SetCell(3, 4, '#', "205", "")

	et.HandleMouse(press(3, 4), cv.Doc)
	if !et.IsDrawing() {
		t.Fatal("the eraser should be active after press")
	}
	if cv.HasCell(3, 4) {
		t.Error("press should erase the cell under the pointer")
	}
	if got := et.CellsErased(); got != 1 {
		t.Errorf("CellsErased() = %d, want 1", got)
	}
	if got := et.StrokeErased(); got != 1 {
		t.Errorf("StrokeErased() = %d, want 1", got)
	}

	et.HandleMouse(release(3, 4), cv.Doc)
	if et.IsDrawing() {
		t.Error("release should end the erase")
	}
}

func TestEraserToolDragErasesWholePath(t *testing.T) {
	cv, et := newEraserCanvas(t, 40, 20)
	for x := 0; x <= 19; x++ {
		cv.SetCell(x, 0, '#', "", "")
	}

	et.HandleMouse(press(0, 0), cv.Doc)
	et.HandleMouse(move(19, 0), cv.Doc)
	et.HandleMouse(release(19, 0), cv.Doc)

	if n := cv.CellCount(); n != 0 {
		t.Errorf("%d cells left after erasing, want 0", n)
	}
	if got := et.CellsErased(); got != 20 {
		t.Errorf("CellsErased() = %d, want 20", got)
	}
}

func TestEraserToolLeavesNeighbouringCells(t *testing.T) {
	cv, et := newEraserCanvas(t, 40, 20)
	cv.SetCell(5, 5, '#', "", "") // erased
	cv.SetCell(5, 6, '#', "", "") // kept
	cv.SetCell(6, 5, '#', "", "") // kept

	et.HandleMouse(press(5, 5), cv.Doc)
	et.HandleMouse(release(5, 5), cv.Doc)

	if cv.HasCell(5, 5) {
		t.Error("the clicked cell should be gone")
	}
	if !cv.HasCell(5, 6) || !cv.HasCell(6, 5) {
		t.Error("neighbouring cells should survive")
	}
	if n := cv.CellCount(); n != 2 {
		t.Errorf("CellCount() = %d, want 2", n)
	}
}

func TestEraserToolErasesEmptySpaceHarmlessly(t *testing.T) {
	cv, et := newEraserCanvas(t, 40, 20)

	et.HandleMouse(press(7, 7), cv.Doc)
	et.HandleMouse(release(7, 7), cv.Doc)

	if cv.CellCount() != 0 {
		t.Errorf("erasing empty space created %d cells", cv.CellCount())
	}
	if got := et.CellsErased(); got != 0 {
		t.Errorf("CellsErased() = %d, want 0", got)
	}
	if et.LastError() != "" {
		t.Errorf("LastError() = %q, want none", et.LastError())
	}
}

func TestEraserToolIgnoresOtherButtons(t *testing.T) {
	cv, et := newEraserCanvas(t, 40, 20)
	cv.SetCell(3, 3, '#', "", "")

	et.HandleMouse(MouseEvent{Type: MousePress, X: 3, Y: 3, Button: 1}, cv.Doc)
	if et.IsDrawing() {
		t.Error("middle button should not start an erase")
	}
	et.HandleMouse(move(9, 9), cv.Doc)
	if !cv.HasCell(3, 3) {
		t.Error("the cell should still be there")
	}
}

func TestEraserToolMoveAndReleaseWithoutPressAreIgnored(t *testing.T) {
	cv, et := newEraserCanvas(t, 40, 20)
	cv.SetCell(3, 3, '#', "", "")

	et.HandleMouse(move(3, 3), cv.Doc)
	et.HandleMouse(release(4, 4), cv.Doc)
	if cv.CellCount() != 1 {
		t.Errorf("got %d cells, want 1", cv.CellCount())
	}
}

func TestEraserToolEscapeCancelsErase(t *testing.T) {
	cv, et := newEraserCanvas(t, 40, 20)
	cv.SetCell(1, 1, '#', "", "")
	cv.SetCell(9, 9, '#', "", "")

	et.HandleMouse(press(1, 1), cv.Doc)
	et.HandleKey("escape", cv.Doc)
	if et.IsDrawing() {
		t.Fatal("escape should cancel the erase")
	}
	et.HandleMouse(move(9, 9), cv.Doc)
	if !cv.HasCell(9, 9) {
		t.Error("a cancelled erase should not remove the cell it moved onto")
	}
	if cv.HasCell(1, 1) {
		t.Error("the cell under the press should still be erased")
	}
}

func TestEraserToolDeactivateCancelsErase(t *testing.T) {
	cv, et := newEraserCanvas(t, 40, 20)
	cv.SetCell(1, 1, '#', "", "")

	et.HandleMouse(press(1, 1), cv.Doc)
	et.Deactivate(cv.Doc)
	if et.IsDrawing() {
		t.Error("deactivating should cancel the erase")
	}
}

func TestEraserToolWithoutCanvasReportsError(t *testing.T) {
	doc := newDoc()
	et := NewEraserTool()
	et.Activate(doc)

	et.HandleMouse(press(1, 1), doc)
	if et.LastError() == "" {
		t.Error("erasing without a canvas should record an error")
	}
	if et.IsDrawing() {
		t.Error("an erase with no canvas should not stay in progress")
	}
}

func TestEraserToolDoesNotTouchShapes(t *testing.T) {
	cv, et := newEraserCanvas(t, 40, 20)
	doc := cv.Doc
	s := model.NewShape(model.ShapeRect, 2, 2, 6, 4)
	doc.AddShape(s)
	for x := 2; x < 8; x++ {
		cv.SetCell(x, 3, '#', "", "")
	}

	et.HandleMouse(press(2, 3), cv.Doc)
	et.HandleMouse(release(7, 3), cv.Doc)

	got := doc.GetShape(s.ID)
	if got == nil {
		t.Fatal("erasing removed the shape")
	}
	if got.Width != 6 || got.Height != 4 {
		t.Errorf("shape is now %dx%d, want 6x4", got.Width, got.Height)
	}
	if cv.CellCount() != 0 {
		t.Errorf("CellCount() = %d, want 0", cv.CellCount())
	}
}

func TestEraserToolGridSnap(t *testing.T) {
	cv, et := newEraserCanvas(t, 40, 20)
	cv.GridSnap = true
	cv.GridSize = 4
	cv.SetCell(4, 4, '#', "", "")

	et.HandleMouse(press(6, 7), cv.Doc)
	et.HandleMouse(release(6, 7), cv.Doc)
	if cv.HasCell(4, 4) {
		t.Error("the erase should have hit the snapped cell")
	}
}
