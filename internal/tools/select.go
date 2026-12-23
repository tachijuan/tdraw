package tools

import (
	"github.com/juan/tdraw/internal/model"
)

// SelectTool selects, moves and deletes shapes.
type SelectTool struct {
	doc        *model.Document
	selectedID string

	dragging bool
	lastX    int
	lastY    int
	moved    bool
}

// NewSelectTool creates a select tool.
func NewSelectTool() *SelectTool {
	return &SelectTool{}
}

// Name returns the display name of the tool.
func (t *SelectTool) Name() string { return "Select" }

// Key returns the single-key shortcut for this tool.
func (t *SelectTool) Key() string { return "v" }

// CursorShape returns the cursor character for this tool.
func (t *SelectTool) CursorShape() rune { return '*' }

// Activate makes the tool active.
func (t *SelectTool) Activate(doc *model.Document) {
	t.doc = doc
	t.dragging = false
}

// Deactivate drops any in-progress drag but keeps the selection.
func (t *SelectTool) Deactivate(doc *model.Document) {
	t.doc = doc
	t.dragging = false
}

// HandleKey processes a key press. "delete" and "backspace" remove the selected
// shape, "escape" clears the selection.
func (t *SelectTool) HandleKey(key string, doc *model.Document) Tool {
	t.doc = doc
	switch key {
	case "delete", "backspace":
		t.deleteSelected()
	case "escape":
		t.selectedID = ""
	}
	return nil
}

// HandleMouse processes a mouse event: press selects, drag moves, release ends.
func (t *SelectTool) HandleMouse(evt MouseEvent, doc *model.Document) Tool {
	t.doc = doc
	switch evt.Type {
	case MousePress:
		if evt.Button != 0 {
			return nil
		}
		t.dragging = false
		t.moved = false
		s := HitTest(doc, evt.X, evt.Y)
		if s == nil {
			t.selectedID = ""
			return nil
		}
		t.selectedID = s.ID
		t.dragging = true
		t.lastX, t.lastY = evt.X, evt.Y
	case MouseMove:
		if !t.dragging || t.selectedID == "" || doc == nil {
			return nil
		}
		dx, dy := evt.X-t.lastX, evt.Y-t.lastY
		if dx == 0 && dy == 0 {
			return nil
		}
		doc.MoveShape(t.selectedID, dx, dy)
		t.lastX, t.lastY = evt.X, evt.Y
		t.moved = true
	case MouseRelease:
		t.dragging = false
	}
	return nil
}

// SelectedID returns the ID of the currently selected shape, or "".
func (t *SelectTool) SelectedID() string { return t.selectedID }

// SetSelected selects a shape by ID ("" clears the selection).
func (t *SelectTool) SetSelected(id string) { t.selectedID = id }

// Selected returns the selected shape from the given document (or the tool's
// own document when doc is nil), or nil.
func (t *SelectTool) Selected(doc *model.Document) *model.Shape {
	if doc == nil {
		doc = t.doc
	}
	if doc == nil || t.selectedID == "" {
		return nil
	}
	return doc.GetShape(t.selectedID)
}

// IsDragging reports whether a shape is currently being dragged.
func (t *SelectTool) IsDragging() bool { return t.dragging }

// DeleteSelected removes the selected shape from the document.
func (t *SelectTool) DeleteSelected() { t.deleteSelected() }

func (t *SelectTool) deleteSelected() {
	doc := t.doc
	if doc == nil || t.selectedID == "" {
		return
	}
	doc.RemoveShape(t.selectedID)
	t.selectedID = ""
	t.dragging = false
}

// HitTest returns the topmost shape containing the point, or nil. Shapes are
// ordered by ZIndex; among equal ZIndex values the later shape wins.
func HitTest(doc *model.Document, x, y int) *model.Shape {
	if doc == nil {
		return nil
	}
	var best *model.Shape
	bestZ := 0
	for i := range doc.Shapes {
		s := &doc.Shapes[i]
		if s.Hidden {
			continue
		}
		if !s.ContainsPoint(x, y) {
			continue
		}
		if best == nil || s.ZIndex >= bestZ {
			best = s
			bestZ = s.ZIndex
		}
	}
	return best
}
