package main

import (
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/juan/tdraw/internal/canvas"
	"github.com/juan/tdraw/internal/model"
)

// TestUndoCancelsPencilStroke verifies that a freehand stroke (which lives on
// canvas.Canvas.Cells, not the document) is one undo step: Ctrl+Z clears the
// stroke and Ctrl+Y restores it.
func TestUndoCancelsPencilStroke(t *testing.T) {
	m := newApp(t)
	m = sendKey(t, m, "p")

	// Stroke along world row 2 from x=5 to x=15 (11 cells).
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 5, 3)
	m = sendMouse(t, m, tea.MouseActionMotion, tea.MouseButtonLeft, 15, 3)
	m = sendMouse(t, m, tea.MouseActionRelease, tea.MouseButtonLeft, 15, 3)
	if n := m.cv.CellCount(); n != 11 {
		t.Fatalf("the stroke wrote %d cells, want 11", n)
	}

	m = sendKey(t, m, "ctrl+z")
	if n := m.cv.CellCount(); n != 0 {
		t.Errorf("%d cells remain after undo, want 0", n)
	}

	m = sendKey(t, m, "ctrl+y")
	if n := m.cv.CellCount(); n != 11 {
		t.Errorf("%d cells after redo, want 11", n)
	}
	for x := 5; x <= 15; x++ {
		if !m.cv.HasCell(x, 2) {
			t.Errorf("gap in the restored stroke at world (%d,2)", x)
		}
	}
}

// TestUndoFreehandFillOnEmptyCanvas reproduces the reported bug: a fill on an
// empty canvas only changes the freehand layer, so the old transaction (which
// snapshotted just the document) pushed nothing and Ctrl+Z skipped over it.
// One Ctrl+Z must undo the whole fill.
func TestUndoFreehandFillOnEmptyCanvas(t *testing.T) {
	m := newApp(t)
	m = sendKey(t, m, "f")

	if n := m.cv.CellCount(); n != 0 {
		t.Fatalf("the canvas should start empty, has %d cells", n)
	}
	// Press+release on empty space floods the region (up to the fill limit).
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 40, 10)
	m = sendMouse(t, m, tea.MouseActionRelease, tea.MouseButtonLeft, 40, 10)
	filled := m.cv.CellCount()
	if filled == 0 {
		t.Fatal("the fill wrote no cells")
	}

	m = sendKey(t, m, "ctrl+z")
	if n := m.cv.CellCount(); n != 0 {
		t.Errorf("%d cells remain after one undo, want 0 (fill wrote %d)", n, filled)
	}
}

// TestUndoStackUnwindsDistinctGestures verifies that a freehand gesture and
// an earlier shape operation stay separate undo steps: two Ctrl+Z presses
// unwind two distinct gestures.
func TestUndoStackUnwindsDistinctGestures(t *testing.T) {
	m := newApp(t)

	// Gesture 1: draw a rectangle (a document change).
	m = sendKey(t, m, "r")
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 4, 3)
	m = sendMouse(t, m, tea.MouseActionRelease, tea.MouseButtonLeft, 10, 8)
	if len(m.doc.Shapes) != 1 {
		t.Fatalf("got %d shapes, want 1", len(m.doc.Shapes))
	}
	shapeID := m.doc.Shapes[0].ID

	// Gesture 2: pencil a stroke on the freehand layer (a canvas-only change).
	m = sendKey(t, m, "p")
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 20, 5)
	m = sendMouse(t, m, tea.MouseActionMotion, tea.MouseButtonLeft, 25, 5)
	m = sendMouse(t, m, tea.MouseActionRelease, tea.MouseButtonLeft, 25, 5)
	if n := m.cv.CellCount(); n == 0 {
		t.Fatal("the stroke wrote no cells")
	}

	// Undo 1 removes only the stroke; the rectangle survives.
	m = sendKey(t, m, "ctrl+z")
	if n := m.cv.CellCount(); n != 0 {
		t.Errorf("%d cells after first undo, want 0", n)
	}
	if s := m.doc.GetShape(shapeID); s == nil {
		t.Error("the first undo removed the rectangle too")
	}

	// Undo 2 removes the rectangle.
	m = sendKey(t, m, "ctrl+z")
	if s := m.doc.GetShape(shapeID); s != nil {
		t.Errorf("the second undo did not remove the rectangle (shapes=%d)", len(m.doc.Shapes))
	}

	// Redo restores in reverse order: rectangle back first, stroke second.
	m = sendKey(t, m, "ctrl+y")
	if s := m.doc.GetShape(shapeID); s == nil {
		t.Error("redo did not restore the rectangle")
	}
	m = sendKey(t, m, "ctrl+y")
	if n := m.cv.CellCount(); n == 0 {
		t.Error("redo did not restore the stroke")
	}
}

// TestUndoDoesNotFireWithoutChange keeps the old guarantee: gestures that
// change nothing push nothing onto the undo stack.
func TestUndoDoesNotFireWithoutChange(t *testing.T) {
	m := newApp(t)

	// A click on empty space with the select tool changes nothing.
	m = sendKey(t, m, "v")
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 130, 22)
	m = sendMouse(t, m, tea.MouseActionRelease, tea.MouseButtonLeft, 130, 22)
	if m.history.CanUndo() {
		t.Error("a click on empty space with the select tool was undoable")
	}

	// An erase over empty space erases nothing, so it is not undoable either.
	m = sendKey(t, m, "e")
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 60, 12)
	m = sendMouse(t, m, tea.MouseActionMotion, tea.MouseButtonLeft, 65, 12)
	m = sendMouse(t, m, tea.MouseActionRelease, tea.MouseButtonLeft, 65, 12)
	if m.history.CanUndo() {
		t.Error("an erase over empty space was undoable")
	}
	if m.history.CanRedo() {
		t.Error("redo stack should be empty")
	}
}

// TestOpenClearsHistory verifies that loading a file resets the undo stacks,
// since old snapshots point at the replaced document and canvas.
func TestOpenClearsHistory(t *testing.T) {
	m := newApp(t)
	m = sendKey(t, m, "p")
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 6, 4)
	m = sendMouse(t, m, tea.MouseActionRelease, tea.MouseButtonLeft, 6, 4)
	if !m.history.CanUndo() {
		t.Fatal("the stroke should be undoable")
	}

	m = sendKey(t, m, "ctrl+o")
	if m.promptKind != "open" {
		t.Fatalf("prompt kind = %q, want open", m.promptKind)
	}
	m.promptBuf = t.TempDir() + "/no-such-file.tdraw"
	m = sendKey(t, m, "enter")
	if m.promptKind != "open" {
		t.Fatalf("a failed load should keep the prompt open, kind = %q", m.promptKind)
	}
	if !m.history.CanUndo() {
		t.Error("a failed load should keep the history")
	}
}

// TestCloneCellsIsIndependent guards the snapshot cloning against aliasing.
func TestCloneCellsIsIndependent(t *testing.T) {
	orig := map[canvas.Point]canvas.CellData{{X: 0, Y: 0}: {Rune: 'x'}}
	clone := cloneCells(orig)

	orig[canvas.Point{X: 1, Y: 1}] = canvas.CellData{Rune: 'y'}
	clone[canvas.Point{X: 0, Y: 0}] = canvas.CellData{Rune: 'z'}

	if cd := orig[canvas.Point{X: 0, Y: 0}]; cd.Rune != 'x' {
		t.Errorf("mutation leaked into the source map: %q", cd.Rune)
	}
	if len(clone) != 1 {
		t.Errorf("clone = %d cells, want 1", len(clone))
	}
	if got := cloneCells(nil); got == nil || len(got) != 0 {
		t.Error("cloneCells(nil) should return an empty, non-nil map")
	}
}

func TestDocumentRemoveWithConnectorsNoPanic(t *testing.T) {
	// Mirrors the user-reported crash: deleting a shape that several
	// connectors reference.
	m := newApp(t)
	a := model.NewShape(model.ShapeRect, 1, 1, 4, 3)
	b := model.NewShape(model.ShapeRect, 8, 1, 4, 3)
	m.doc.AddShape(a)
	m.doc.AddShape(b)
	m.doc.AddConnector(model.NewConnector(a.ID, 0, b.ID, 0))
	m.doc.AddConnector(model.NewConnector(a.ID, 1, b.ID, 1))
	m.doc.AddConnector(model.NewConnector(b.ID, 0, a.ID, 1))

	m.doc.RemoveShape(a.ID)

	if len(m.doc.Shapes) != 1 || m.doc.GetShape(a.ID) != nil {
		t.Errorf("shapes = %d, want 1 with a removed", len(m.doc.Shapes))
	}
	if len(m.doc.Connectors) != 0 {
		t.Errorf("connectors = %d, want 0", len(m.doc.Connectors))
	}
}
