package tools

import (
	"github.com/juan/tdraw/internal/model"
)

// EraserTool removes freehand cells by dragging over them.
//
// Only the freehand layer is touched: shapes, connectors and text are left
// alone, so erasing over a box does not damage it. Cells that are already empty
// are simply skipped.
type EraserTool struct {
	freehandBase
	doc     *model.Document
	drawing bool

	lastX, lastY   int
	cellsErased    int
	strokeErased   int
}

// NewEraserTool creates an eraser tool.
func NewEraserTool() *EraserTool {
	return &EraserTool{}
}

// Name returns the display name of the tool.
func (t *EraserTool) Name() string { return "Eraser" }

// Key returns the single-key shortcut for this tool.
func (t *EraserTool) Key() string { return "e" }

// CursorShape returns the cursor character for this tool.
func (t *EraserTool) CursorShape() rune { return '-' }

// Activate makes the tool active.
func (t *EraserTool) Activate(doc *model.Document) {
	t.doc = doc
	t.err = ""
}

// Deactivate cancels an erase in progress.
func (t *EraserTool) Deactivate(doc *model.Document) {
	t.doc = doc
	t.drawing = false
}

// IsDrawing reports whether an erase is in progress.
func (t *EraserTool) IsDrawing() bool { return t.drawing }

// CellsErased returns the total number of cells the tool has erased.
func (t *EraserTool) CellsErased() int { return t.cellsErased }

// StrokeErased returns the number of cells the most recent erase removed.
func (t *EraserTool) StrokeErased() int { return t.strokeErased }

// HandleKey processes a key press. "escape" cancels the erase in progress.
func (t *EraserTool) HandleKey(key string, doc *model.Document) Tool {
	t.doc = doc
	if key == "escape" || key == "esc" {
		t.drawing = false
	}
	return nil
}

// HandleMouse processes a mouse event. Only the left button erases.
func (t *EraserTool) HandleMouse(evt MouseEvent, doc *model.Document) Tool {
	t.doc = doc
	switch evt.Type {
	case MousePress:
		if evt.Button != 0 {
			return nil
		}
		t.drawing = true
		t.strokeErased = 0
		t.lastX, t.lastY = evt.X, evt.Y
		t.eraseTo(evt.X, evt.Y)
	case MouseMove:
		if !t.drawing {
			return nil
		}
		t.eraseTo(evt.X, evt.Y)
	case MouseRelease:
		if !t.drawing {
			return nil
		}
		t.eraseTo(evt.X, evt.Y)
		t.drawing = false
	}
	return nil
}

// eraseTo erases the line from the last position to (x, y), snapping the
// endpoints when the canvas asks for it.
func (t *EraserTool) eraseTo(x, y int) {
	if t.cv == nil {
		t.err = "eraser has no canvas"
		t.drawing = false
		return
	}
	t.err = ""
	fromX, fromY := t.cv.SnapToGrid(t.lastX, t.lastY)
	toX, toY := t.cv.SnapToGrid(x, y)
	eachLinePoint(fromX, fromY, toX, toY, func(cx, cy int) {
		if t.erase(cx, cy) {
			t.cellsErased++
			t.strokeErased++
		}
	})
	if t.cv.Doc != nil {
		t.cv.Doc.Dirty = true
	}
	t.lastX, t.lastY = x, y
}