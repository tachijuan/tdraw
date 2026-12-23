package tools

import (
	"github.com/juan/tdraw/internal/model"
)

// MinResizeSize is the smallest a shape may be resized to. Two cells is the
// minimum that still draws four distinct border corners.
const MinResizeSize = 2

// SelectTool selects, moves, resizes, groups, and deletes shapes.
type SelectTool struct {
	doc         *model.Document
	selectedIDs []string // ordered list of selected shape IDs
	focusMode   bool

	dragging bool
	lastX    int
	lastY    int
	moved    bool

	// drag-select rectangle (in world coords)
	selecting   bool
	selStartX   int
	selStartY   int
	selEndX     int
	selEndY     int

	// resize drag state (bottom-right corner handle)
	resizing      bool
	resizeID      string
	resizeStartX  int
	resizeStartY  int
	resizeStartW  int
	resizeStartH  int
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
	t.selecting = false
}

// Deactivate drops any in-progress drag but keeps the selection.
func (t *SelectTool) Deactivate(doc *model.Document) {
	t.doc = doc
	t.dragging = false
	t.selecting = false
}

// HandleKey processes a key press.
func (t *SelectTool) HandleKey(key string, doc *model.Document) Tool {
	t.doc = doc
	switch key {
	case "delete", "backspace":
		t.deleteSelected()
	case "escape":
		t.selectedIDs = nil
	case "shift+g":
		t.groupSelected(doc)
	case "shift+u":
		t.ungroupSelected(doc)
	case "f", "shift+f":
		t.toggleFocusMode(doc)
	case "left":
		t.nudgeSelected(doc, -1, 0)
	case "right":
		t.nudgeSelected(doc, 1, 0)
	case "up":
		t.nudgeSelected(doc, 0, -1)
	case "down":
		t.nudgeSelected(doc, 0, 1)
	}
	return nil
}

// HandleMouse processes a mouse event.
func (t *SelectTool) HandleMouse(evt MouseEvent, doc *model.Document) Tool {
	t.doc = doc
	switch evt.Type {
	case MousePress:
		if evt.Button != 0 {
			return nil
		}
		t.dragging = false
		t.moved = false
		t.selecting = false
		t.resizing = false

		// Shift-click: toggle shape in selection
		if isShiftClick(evt) {
			s := HitTest(doc, evt.X, evt.Y)
			if s != nil {
				t.toggleSelected(s.ID)
			}
			return nil
		}

		// A click on the resize handle of the selected shape resizes instead of
		// moving. The handle is drawn at the bottom-right corner.
		if s := t.Selected(doc); s != nil && onResizeHandle(s, evt.X, evt.Y) {
			t.resizing = true
			t.resizeID = s.ID
			t.resizeStartX, t.resizeStartY = evt.X, evt.Y
			t.resizeStartW, t.resizeStartH = s.Width, s.Height
			return nil
		}

		s := HitTest(doc, evt.X, evt.Y)
		if s == nil {
			// Start drag-select rectangle
			t.selectedIDs = nil
			t.selecting = true
			t.selStartX, t.selStartY = evt.X, evt.Y
			t.selEndX, t.selEndY = evt.X, evt.Y
			return nil
		}

		// If clicking an already-selected shape, keep selection for group move
		if !t.isSelected(s.ID) {
			t.selectedIDs = []string{s.ID}
		}
		t.dragging = true
		t.lastX, t.lastY = evt.X, evt.Y

	case MouseMove:
		if t.selecting {
			t.selEndX, t.selEndY = evt.X, evt.Y
			return nil
		}
		if t.resizing && doc != nil {
			s := doc.GetShape(t.resizeID)
			if s == nil {
				t.resizing = false
				return nil
			}
			w := t.resizeStartW + (evt.X - t.resizeStartX)
			h := t.resizeStartH + (evt.Y - t.resizeStartY)
			if w < MinResizeSize {
				w = MinResizeSize
			}
			if h < MinResizeSize {
				h = MinResizeSize
			}
			s.ResizeTo(w, h)
			doc.Dirty = true
			t.moved = true
			return nil
		}
		if !t.dragging || len(t.selectedIDs) == 0 || doc == nil {
			return nil
		}
		dx, dy := evt.X-t.lastX, evt.Y-t.lastY
		if dx == 0 && dy == 0 {
			return nil
		}
		for _, id := range t.selectedIDs {
			doc.MoveShape(id, dx, dy)
		}
		t.lastX, t.lastY = evt.X, evt.Y
		t.moved = true

	case MouseRelease:
		if t.selecting {
			t.selEndX, t.selEndY = evt.X, evt.Y
			t.finishDragSelect(doc)
		}
		t.dragging = false
		t.selecting = false
		t.resizing = false
	}
	return nil
}

// SelectedID returns the first selected shape's ID, or "".
func (t *SelectTool) SelectedID() string {
	if len(t.selectedIDs) == 0 {
		return ""
	}
	return t.selectedIDs[0]
}

// SetSelected selects a shape by ID ("" clears the selection).
func (t *SelectTool) SetSelected(id string) {
	if id == "" {
		t.selectedIDs = nil
	} else {
		t.selectedIDs = []string{id}
	}
}

// SelectedIDs returns all selected shape IDs.
func (t *SelectTool) SelectedIDs() []string { return t.selectedIDs }

// Selected returns the first selected shape from the given document.
func (t *SelectTool) Selected(doc *model.Document) *model.Shape {
	if doc == nil {
		doc = t.doc
	}
	if doc == nil || len(t.selectedIDs) == 0 {
		return nil
	}
	return doc.GetShape(t.selectedIDs[0])
}

// IsDragging reports whether a shape is currently being dragged.
func (t *SelectTool) IsDragging() bool { return t.dragging }

// IsResizing reports whether the selected shape is being resized.
func (t *SelectTool) IsResizing() bool { return t.resizing }

// IsSelecting reports whether a drag-select rectangle is in progress.
func (t *SelectTool) IsSelecting() bool { return t.selecting }

// SelectionRect returns the drag-select rectangle (min/max world coords).
func (t *SelectTool) SelectionRect() (x0, y0, x1, y1 int) {
	if !t.selecting {
		return 0, 0, 0, 0
	}
	x0, x1 = t.selStartX, t.selEndX
	y0, y1 = t.selStartY, t.selEndY
	if x0 > x1 {
		x0, x1 = x1, x0
	}
	if y0 > y1 {
		y0, y1 = y1, y0
	}
	return
}

// FocusMode reports whether focus mode is active.
func (t *SelectTool) FocusMode() bool { return t.focusMode }

// DeleteSelected removes the selected shapes from the document.
func (t *SelectTool) DeleteSelected() { t.deleteSelected() }

func (t *SelectTool) isSelected(id string) bool {
	for _, sid := range t.selectedIDs {
		if sid == id {
			return true
		}
	}
	return false
}

func (t *SelectTool) toggleSelected(id string) {
	if t.isSelected(id) {
		for i, sid := range t.selectedIDs {
			if sid == id {
				t.selectedIDs = append(t.selectedIDs[:i], t.selectedIDs[i+1:]...)
				break
			}
		}
	} else {
		t.selectedIDs = append(t.selectedIDs, id)
	}
}

func (t *SelectTool) groupSelected(doc *model.Document) {
	if len(t.selectedIDs) < 2 {
		return
	}
	doc.GroupShapes(t.selectedIDs)
}

func (t *SelectTool) ungroupSelected(doc *model.Document) {
	if len(t.selectedIDs) == 0 {
		return
	}
	s := doc.GetShape(t.selectedIDs[0])
	if s == nil || s.GroupID == "" {
		return
	}
	doc.UngroupShapes(s.GroupID)
}

func (t *SelectTool) toggleFocusMode(doc *model.Document) {
	t.focusMode = !t.focusMode
	if doc == nil {
		return
	}
	if t.focusMode {
		// Hide all shapes except selected
		selectedSet := make(map[string]bool)
		for _, id := range t.selectedIDs {
			selectedSet[id] = true
			// Also show group members
			if s := doc.GetShape(id); s != nil && s.GroupID != "" {
				for _, member := range doc.ShapesInGroup(s.GroupID) {
					selectedSet[member.ID] = true
				}
			}
		}
		for i := range doc.Shapes {
			doc.Shapes[i].Hidden = !selectedSet[doc.Shapes[i].ID]
		}
	} else {
		// Show all shapes
		for i := range doc.Shapes {
			doc.Shapes[i].Hidden = false
		}
	}
}

func (t *SelectTool) nudgeSelected(doc *model.Document, dx, dy int) {
	for _, id := range t.selectedIDs {
		doc.MoveShape(id, dx, dy)
	}
}

func (t *SelectTool) deleteSelected() {
	doc := t.doc
	if doc == nil {
		return
	}
	for _, id := range t.selectedIDs {
		doc.RemoveShape(id)
	}
	t.selectedIDs = nil
	t.dragging = false
}

func (t *SelectTool) finishDragSelect(doc *model.Document) {
	if doc == nil {
		return
	}
	x0, y0, x1, y1 := t.SelectionRect()
	t.selectedIDs = nil
	for i := range doc.Shapes {
		s := &doc.Shapes[i]
		if s.Hidden {
			continue
		}
		// Check if shape's center is inside the selection rectangle
		cx, cy := s.X+s.Width/2, s.Y+s.Height/2
		if cx >= x0 && cx <= x1 && cy >= y0 && cy <= y1 {
			t.selectedIDs = append(t.selectedIDs, s.ID)
		}
	}
}

// isShiftClick detects shift-click from the event (placeholder — the actual
// shift detection happens at the Bubble Tea layer which sets a flag).
func isShiftClick(evt MouseEvent) bool {
	// The MouseEvent doesn't carry modifier info yet; this is a placeholder.
	// In the real integration, main.go will set a field or use a different event type.
	return false
}

// onResizeHandle reports whether (x, y) is on the resize handle of s: the
// bottom-right corner cell, with a one-cell tolerance outside the shape so the
// handle is easy to grab.
func onResizeHandle(s *model.Shape, x, y int) bool {
	cx := s.X + s.Width - 1
	cy := s.Y + s.Height - 1
	return x >= cx && x <= cx+1 && y >= cy && y <= cy+1
}

// HitTest returns the topmost shape containing the point, or nil.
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