package history

import (
	"testing"

	"github.com/juan/tdraw/internal/model"
)

func TestHistoryEmpty(t *testing.T) {
	h := New(10)
	doc := model.NewDocument()

	if h.CanUndo() {
		t.Error("CanUndo should be false on empty history")
	}
	if h.CanRedo() {
		t.Error("CanRedo should be false on empty history")
	}
	if h.Undo(doc) {
		t.Error("Undo should return false on empty history")
	}
	if h.Redo(doc) {
		t.Error("Redo should return false on empty history")
	}
}

func TestHistoryExecuteAndUndo(t *testing.T) {
	h := New(10)
	doc := model.NewDocument()

	shape := model.NewShape(model.ShapeRect, 5, 5, 10, 5)
	cmd := &AddShapeCommand{Shape: shape}

	h.Execute(cmd, doc)
	if len(doc.Shapes) != 1 {
		t.Errorf("after execute: %d shapes, want 1", len(doc.Shapes))
	}
	if !h.CanUndo() {
		t.Error("CanUndo should be true after execute")
	}

	h.Undo(doc)
	if len(doc.Shapes) != 0 {
		t.Errorf("after undo: %d shapes, want 0", len(doc.Shapes))
	}
	if h.CanUndo() {
		t.Error("CanUndo should be false after undo")
	}
	if !h.CanRedo() {
		t.Error("CanRedo should be true after undo")
	}
}

func TestHistoryRedo(t *testing.T) {
	h := New(10)
	doc := model.NewDocument()

	shape := model.NewShape(model.ShapeRect, 5, 5, 10, 5)
	cmd := &AddShapeCommand{Shape: shape}

	h.Execute(cmd, doc)
	h.Undo(doc)
	h.Redo(doc)

	if len(doc.Shapes) != 1 {
		t.Errorf("after redo: %d shapes, want 1", len(doc.Shapes))
	}
	if !h.CanUndo() {
		t.Error("CanUndo should be true after redo")
	}
	if h.CanRedo() {
		t.Error("CanRedo should be false after redo")
	}
}

func TestHistoryMaxSize(t *testing.T) {
	h := New(3)
	doc := model.NewDocument()

	for i := 0; i < 5; i++ {
		shape := model.NewShape(model.ShapeRect, i*10, 0, 5, 3)
		h.Execute(&AddShapeCommand{Shape: shape}, doc)
	}

	if len(h.undoStack) != 3 {
		t.Errorf("undo stack size = %d, want 3", len(h.undoStack))
	}
	if len(doc.Shapes) != 5 {
		t.Errorf("document shapes = %d, want 5", len(doc.Shapes))
	}
}

func TestHistoryClear(t *testing.T) {
	h := New(10)
	doc := model.NewDocument()

	shape := model.NewShape(model.ShapeRect, 5, 5, 10, 5)
	h.Execute(&AddShapeCommand{Shape: shape}, doc)
	h.Clear()

	if h.CanUndo() {
		t.Error("CanUndo should be false after clear")
	}
	if h.CanRedo() {
		t.Error("CanRedo should be false after clear")
	}
}

func TestMoveShapeCommand(t *testing.T) {
	doc := model.NewDocument()
	shape := model.NewShape(model.ShapeRect, 5, 5, 10, 5)
	doc.AddShape(shape)

	cmd := &MoveShapeCommand{ShapeID: shape.ID, DX: 10, DY: 20}
	cmd.Execute(doc)

	s := doc.GetShape(shape.ID)
	if s.X != 15 || s.Y != 25 {
		t.Errorf("after move: (%d,%d), want (15,25)", s.X, s.Y)
	}

	cmd.Undo(doc)
	s = doc.GetShape(shape.ID)
	if s.X != 5 || s.Y != 5 {
		t.Errorf("after undo: (%d,%d), want (5,5)", s.X, s.Y)
	}
}

func TestRemoveShapeCommand(t *testing.T) {
	doc := model.NewDocument()
	shape := model.NewShape(model.ShapeRect, 5, 5, 10, 5)
	doc.AddShape(shape)

	cmd := &RemoveShapeCommand{ShapeID: shape.ID}
	cmd.Execute(doc)

	if len(doc.Shapes) != 0 {
		t.Errorf("after remove: %d shapes, want 0", len(doc.Shapes))
	}

	cmd.Undo(doc)
	if len(doc.Shapes) != 1 {
		t.Errorf("after undo: %d shapes, want 1", len(doc.Shapes))
	}
}

func TestAddConnectorCommand(t *testing.T) {
	doc := model.NewDocument()
	shape1 := model.NewShape(model.ShapeRect, 0, 0, 5, 3)
	shape2 := model.NewShape(model.ShapeRect, 10, 0, 5, 3)
	doc.AddShape(shape1)
	doc.AddShape(shape2)

	conn := model.NewConnector(shape1.ID, 0, shape2.ID, 2)
	cmd := &AddConnectorCommand{Connector: conn}

	cmd.Execute(doc)
	if len(doc.Connectors) != 1 {
		t.Errorf("after execute: %d connectors, want 1", len(doc.Connectors))
	}

	cmd.Undo(doc)
	if len(doc.Connectors) != 0 {
		t.Errorf("after undo: %d connectors, want 0", len(doc.Connectors))
	}
}
