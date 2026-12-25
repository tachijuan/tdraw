package tools

import (
	"github.com/juan/tdraw/internal/model"
)

// PencilTool draws freehand strokes into the canvas's freehand cell layer.
//
// Pressing the left button starts a stroke, dragging extends it and releasing
// ends it. Every intermediate mouse position is connected to the previous one
// with a line, so a fast drag still produces a continuous stroke.
//
// The character a stroke uses is picked with the "," / "." cycle (see
// DrawChars), which runs from the densest texture to the lightest; the pencil
// starts on the densest. CursorShape reports it so the cursor previews the next
// stroke.
type PencilTool struct {
	freehandBase
	doc     *model.Document
	drawing bool

	lastX, lastY int
	cellsDrawn   int
}

// NewPencilTool creates a pencil tool drawing the densest character of the
// cycle, which is where the "," / "." cycle starts.
func NewPencilTool() *PencilTool {
	t := &PencilTool{}
	t.SetStyle(DefaultFreehandChar, "", "")
	return t
}

// Name returns the display name of the tool.
func (t *PencilTool) Name() string { return "Pencil" }

// Key returns the single-key shortcut for this tool.
func (t *PencilTool) Key() string { return "p" }

// CursorShape returns the cursor character for this tool: the character the
// next stroke will be drawn with, so the cursor previews the selection.
func (t *PencilTool) CursorShape() rune { return t.drawChar() }

// Activate makes the tool active.
func (t *PencilTool) Activate(doc *model.Document) {
	t.doc = doc
	t.err = ""
}

// Deactivate cancels a stroke in progress.
func (t *PencilTool) Deactivate(doc *model.Document) {
	t.doc = doc
	t.drawing = false
}

// IsDrawing reports whether a stroke is in progress.
func (t *PencilTool) IsDrawing() bool { return t.drawing }

// CellsDrawn returns the total number of cells the tool has drawn.
func (t *PencilTool) CellsDrawn() int { return t.cellsDrawn }

// HandleKey processes a key press. "escape" cancels the stroke in progress;
// "," steps toward the denser end of DrawChars and "." toward the lighter one,
// and each press records the new character as a status message so the choice is
// visible.
func (t *PencilTool) HandleKey(key string, doc *model.Document) Tool {
	t.doc = doc
	switch key {
	case "escape", "esc":
		t.drawing = false
	case ",":
		t.CycleChar(-1)
		t.announceChar("draw")
	case ".":
		t.CycleChar(1)
		t.announceChar("draw")
	}
	return nil
}

// HandleMouse processes a mouse event. Only the left button draws.
func (t *PencilTool) HandleMouse(evt MouseEvent, doc *model.Document) Tool {
	t.doc = doc
	switch evt.Type {
	case MousePress:
		if evt.Button != 0 {
			return nil
		}
		t.drawing = true
		t.lastX, t.lastY = evt.X, evt.Y
		if t.cv == nil {
			t.err = "pencil has no canvas"
			t.drawing = false
			return nil
		}
		t.err = ""
		// Paint the point under the pointer straight away so a click leaves a
		// dot and a drag has visible feedback before the first motion event.
		t.writeCell(evt.X, evt.Y)
	case MouseMove:
		if !t.drawing {
			return nil
		}
		t.strokeTo(evt.X, evt.Y)
	case MouseRelease:
		if !t.drawing {
			return nil
		}
		// Only draw if the release position differs from the last stroke
		// position; a plain click (press+release at the same spot) already
		// drew the cell on press.
		if evt.X != t.lastX || evt.Y != t.lastY {
			t.strokeTo(evt.X, evt.Y)
		}
		t.drawing = false
	}
	return nil
}

// strokeTo draws the line from the last stroke position to (x, y) and then
// remembers (x, y) as the new position.
func (t *PencilTool) strokeTo(x, y int) {
	if t.cv == nil {
		t.err = "pencil has no canvas"
		t.drawing = false
		return
	}
	t.err = ""
	fromX, fromY := t.cv.SnapToGrid(t.lastX, t.lastY)
	toX, toY := t.cv.SnapToGrid(x, y)
	eachLinePoint(fromX, fromY, toX, toY, func(cx, cy int) {
		if t.write(cx, cy) {
			t.cellsDrawn++
		}
	})
	if t.cv.Doc != nil {
		t.cv.Doc.Dirty = true
	}
	t.lastX, t.lastY = x, y
}

// writeCell draws a single cell at (x, y) and increments the counter. It is
// used for the initial press, where no line from a previous position is wanted.
func (t *PencilTool) writeCell(x, y int) {
	if t.write(x, y) {
		t.cellsDrawn++
	}
	if t.cv != nil && t.cv.Doc != nil {
		t.cv.Doc.Dirty = true
	}
}
