package tools

import (
	"github.com/juan/tdraw/internal/model"
)

// MinShapeSize is the smallest rectangle the rectangle tool will create:
// 3x3 leaves a single interior cell between the border characters.
const MinShapeSize = 3

// RectTool creates rectangle shapes by click-dragging on the canvas.
type RectTool struct {
	doc     *model.Document
	drawing bool

	startX, startY int
	curX, curY     int

	border    model.BorderStyle
	fillChar  rune
	fgColor   string
	bgColor   string
	shadow    bool
	created   *model.Shape
	lastError string
}

// NewRectTool creates a rectangle tool with single-line borders.
func NewRectTool() *RectTool {
	return &RectTool{
		border:   model.BorderSingle,
		fillChar: ' ',
	}
}

// Name returns the display name of the tool.
func (t *RectTool) Name() string { return "Rectangle" }

// Key returns the single-key shortcut for this tool.
func (t *RectTool) Key() string { return "r" }

// CursorShape returns the cursor character for this tool.
func (t *RectTool) CursorShape() rune { return '+' }

// Activate makes the tool active.
func (t *RectTool) Activate(doc *model.Document) {
	t.doc = doc
}

// Deactivate cancels an in-progress drag.
func (t *RectTool) Deactivate(doc *model.Document) {
	t.doc = doc
	t.reset()
}

// HandleKey processes a key press. Only "b" (cycle border style), "h" (toggle
// shadow) and "escape" (cancel) are handled; other keys are ignored.
func (t *RectTool) HandleKey(key string, doc *model.Document) Tool {
	t.doc = doc
	switch key {
	case "escape":
		t.reset()
	case "b":
		t.border = nextBorderStyle(t.border)
	case "h":
		t.shadow = !t.shadow
	}
	return nil
}

// HandleMouse processes a mouse event.
func (t *RectTool) HandleMouse(evt MouseEvent, doc *model.Document) Tool {
	t.doc = doc
	switch evt.Type {
	case MousePress:
		if evt.Button != 0 {
			return nil
		}
		t.reset()
		t.drawing = true
		t.startX, t.startY = evt.X, evt.Y
		t.curX, t.curY = evt.X, evt.Y
	case MouseMove:
		if !t.drawing {
			return nil
		}
		t.curX, t.curY = evt.X, evt.Y
	case MouseRelease:
		if !t.drawing {
			return nil
		}
		t.curX, t.curY = evt.X, evt.Y
		s := t.Preview()
		t.drawing = false
		if s != nil && doc != nil {
			doc.AddShape(s)
			t.created = s
		}
	}
	return nil
}

// IsDrawing reports whether a drag is in progress.
func (t *RectTool) IsDrawing() bool { return t.drawing }

// Preview returns the rectangle that the current drag would produce, or nil if
// no drag is in progress. The returned shape is not added to any document.
func (t *RectTool) Preview() *model.Shape {
	if !t.drawing {
		return nil
	}
	x0, y0, w, h := normalizeRect(t.startX, t.startY, t.curX, t.curY)
	s := model.NewShape(model.ShapeRect, x0, y0, w, h)
	s.BorderStyle = t.border
	s.FillChar = t.fillChar
	s.FGColor = t.fgColor
	s.BGColor = t.bgColor
	s.Shadow = t.shadow
	return s
}

// TakeCreated returns the shape created by the last drag and clears it, so a
// caller can select the freshly drawn rectangle exactly once.
func (t *RectTool) TakeCreated() *model.Shape {
	s := t.created
	t.created = nil
	return s
}

// BorderStyle returns the border style new rectangles will use.
func (t *RectTool) BorderStyle() model.BorderStyle { return t.border }

// SetBorderStyle sets the border style used for new rectangles.
func (t *RectTool) SetBorderStyle(b model.BorderStyle) { t.border = b }

// SetStyle sets the fill character, colors and shadow flag for new rectangles.
func (t *RectTool) SetStyle(fillChar rune, fg, bg string, shadow bool) {
	t.fillChar = fillChar
	t.fgColor = fg
	t.bgColor = bg
	t.shadow = shadow
}

// LastError returns the message from the most recent failed operation.
func (t *RectTool) LastError() string { return t.lastError }

func (t *RectTool) reset() {
	t.drawing = false
	t.startX, t.startY = 0, 0
	t.curX, t.curY = 0, 0
	t.created = nil
	t.lastError = ""
}

// normalizeRect returns the top-left corner and size of the rectangle spanned
// by the two drag points, clamped to at least MinShapeSize in each dimension.
func normalizeRect(x0, y0, x1, y1 int) (int, int, int, int) {
	if x1 < x0 {
		x0, x1 = x1, x0
	}
	if y1 < y0 {
		y0, y1 = y1, y0
	}
	w := x1 - x0 + 1
	h := y1 - y0 + 1
	if w < MinShapeSize {
		w = MinShapeSize
	}
	if h < MinShapeSize {
		h = MinShapeSize
	}
	return x0, y0, w, h
}

// borderStyleOrder lists the cycle used by the "b" key.
var borderStyleOrder = []model.BorderStyle{
	model.BorderSingle,
	model.BorderDouble,
	model.BorderRounded,
	model.BorderASCII,
	model.BorderHeavy,
	model.BorderNone,
}

func nextBorderStyle(cur model.BorderStyle) model.BorderStyle {
	for i, b := range borderStyleOrder {
		if b == cur {
			return borderStyleOrder[(i+1)%len(borderStyleOrder)]
		}
	}
	return borderStyleOrder[0]
}
