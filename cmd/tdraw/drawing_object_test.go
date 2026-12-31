package main

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/juan/tdraw/internal/canvas"
	"github.com/juan/tdraw/internal/fileio"
	"github.com/juan/tdraw/internal/model"
	"github.com/juan/tdraw/internal/tools"
)

// makeStroke draws a six-cell freehand stroke on world row 2 (x 5..10) and
// lasso-selects it, returning the app with the drawing object selected. The
// canvas starts on screen row 1, so world y = screen y - 1.
func makeStroke(t *testing.T) *appModel {
	t.Helper()
	m := newApp(t)
	m = sendKey(t, m, "p")
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 5, 3)
	m = sendMouse(t, m, tea.MouseActionMotion, tea.MouseButtonLeft, 10, 3)
	m = sendMouse(t, m, tea.MouseActionRelease, tea.MouseButtonLeft, 10, 3)
	if n := m.cv.CellCount(); n != 6 {
		t.Fatalf("the stroke wrote %d cells, want 6", n)
	}
	m = sendKey(t, m, "v")
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 3, 3)
	m = sendMouse(t, m, tea.MouseActionMotion, tea.MouseButtonLeft, 12, 5)
	m = sendMouse(t, m, tea.MouseActionRelease, tea.MouseButtonLeft, 12, 5)
	return m
}

// drawingShape returns the single freehand drawing object of the document.
func drawingShape(t *testing.T, m *appModel) *model.Shape {
	t.Helper()
	if len(m.doc.Shapes) != 1 {
		t.Fatalf("got %d shapes, want the 1 drawing object", len(m.doc.Shapes))
	}
	s := &m.doc.Shapes[0]
	if s.Type != model.ShapeFreehand {
		t.Fatalf("shape type = %v, want a freehand drawing", s.Type)
	}
	return s
}

// TestAppLassoTurnsFreehandStrokeIntoDrawingObject verifies the pencil object:
// lassoing freehand marks removes them from the canvas layer and creates one
// drawing object covering them, selected like any other shape.
func TestAppLassoTurnsFreehandStrokeIntoDrawingObject(t *testing.T) {
	m := makeStroke(t)

	if n := m.cv.CellCount(); n != 0 {
		t.Errorf("the canvas still holds %d cells, want the stroke objectified", n)
	}
	s := drawingShape(t, m)
	if s.X != 5 || s.Y != 2 || s.Width != 6 || s.Height != 1 {
		t.Errorf("drawing bounds = (%d,%d) %dx%d, want (5,2) 6x1", s.X, s.Y, s.Width, s.Height)
	}
	if len(s.Freehand) != 6 {
		t.Fatalf("drawing holds %d cells, want the 6 stroke cells", len(s.Freehand))
	}
	for i, c := range s.Freehand {
		if c.Rune != tools.DefaultFreehandChar || c.DY != 0 || c.DX != i {
			t.Errorf("cell %d = %+v, want the pencil character at offset (%d,0)", i, c, i)
		}
	}
	if m.sel.SelectedID() != s.ID {
		t.Errorf("selected %q, want the drawing %q", m.sel.SelectedID(), s.ID)
	}
	// The drawing renders like the canvas layer did.
	if view := m.View(); !strings.Contains(stripANSI(view), string(tools.DefaultFreehandChar)) {
		t.Errorf("the frame does not show the drawing:\n%s", view)
	}
}

// TestAppDrawingObjectMovesAndDeletes verifies the drawing participates in the
// select machinery: dragging translates its cells with the shape and delete
// removes it.
func TestAppDrawingObjectMovesAndDeletes(t *testing.T) {
	m := makeStroke(t)
	s := drawingShape(t, m)

	// Drag the drawing from a cell it covers to three right, one down.
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 7, 3)
	m = sendMouse(t, m, tea.MouseActionMotion, tea.MouseButtonLeft, 10, 4)
	m = sendMouse(t, m, tea.MouseActionRelease, tea.MouseButtonLeft, 10, 4)

	got := m.doc.GetShape(s.ID)
	if got == nil {
		t.Fatal("the drawing disappeared on the drag")
	}
	if got.X != 8 || got.Y != 3 {
		t.Errorf("drawing moved to (%d,%d), want (8,3)", got.X, got.Y)
	}
	if n := m.cv.CellCount(); n != 0 {
		t.Errorf("the drag left %d cells on the canvas, want the drawing to carry them", n)
	}
	for i, c := range got.Freehand {
		if c.DX != i || c.DY != 0 {
			t.Errorf("cell %d offset = (%d,%d), want it to ride along unchanged", i, c.DX, c.DY)
		}
	}

	// Delete removes it.
	m = sendKey(t, m, "delete")
	if len(m.doc.Shapes) != 0 {
		t.Errorf("delete left %d shapes, want 0", len(m.doc.Shapes))
	}
	if m.sel.SelectedID() != "" {
		t.Errorf("selection still holds %q after delete", m.sel.SelectedID())
	}
}

// TestAppInspectorEditsDrawingChar verifies the inspector opens over a drawing
// and its draw-char row steps the whole drawing through the character cycle.
func TestAppInspectorEditsDrawingChar(t *testing.T) {
	m := makeStroke(t)
	s := drawingShape(t, m)

	m = sendKey(t, m, "s")
	if m.insp == nil {
		t.Fatal("'s' did not open the inspector for the selected drawing")
	}
	// The first row is the draw char; right steps it through the cycle.
	if row := m.inspectorRowsFor()[m.insp.row]; row.kind != inspRowDrawChar {
		t.Fatalf("inspector opened on row %q, want the draw char row", row.label)
	}
	m = sendKey(t, m, "right")

	got := m.doc.GetShape(s.ID)
	if got == nil {
		t.Fatal("the drawing disappeared while inspecting")
	}
	want := tools.DrawChars[1]
	if got.FreehandChar() != want {
		t.Errorf("draw char = %q, want the next cycle entry %q", got.FreehandChar(), want)
	}
	for i, c := range got.Freehand {
		if c.Rune != want {
			t.Errorf("cell %d rune = %q, want every cell redrawn as %q", i, c.Rune, want)
		}
	}
	// The panel shows the new character, and the drawing renders with it.
	if rows := m.inspectorRowsFor(); !strings.Contains(rows[0].value, string(want)) {
		t.Errorf("inspector row value = %q, want the new character", rows[0].value)
	}
	if view := stripANSI(m.View()); !strings.Contains(view, string(want)) {
		t.Errorf("the frame does not show the redrawn drawing:\n%s", view)
	}
}

// TestAppDrawingObjectExportUnchanged verifies the objectification is
// invisible on paper: exporting a document whose drawing lives on the shape
// layer produces the same text as exporting the same cells on the canvas layer.
func TestAppDrawingObjectExportUnchanged(t *testing.T) {
	m := makeStroke(t)
	objectified := fileio.RenderCanvasToText(m.cv, m.doc)

	// The same stroke, left on the canvas layer instead.
	doc := model.NewDocument()
	cv := canvas.NewCanvas(doc, doc.Width, doc.Height)
	for i := 0; i < 6; i++ {
		cv.SetCell(5+i, 2, tools.DefaultFreehandChar, "", "")
	}
	layered := fileio.RenderCanvasToText(cv, doc)

	if objectified != layered {
		t.Errorf("export changed after objectification:\nobjectified:\n%s\nlayered:\n%s",
			objectified, layered)
	}
	if objectified == "" {
		t.Error("the export is empty")
	}
}
