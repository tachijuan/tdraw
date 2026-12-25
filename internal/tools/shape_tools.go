package tools

import (
	"github.com/juan/tdraw/internal/model"
)

// shapeToolBase implements the shared click-drag-create behaviour of the
// Diamond, Circle, Parallelogram and mermaid shape tools: press to anchor, drag
// to size, release to create. A live Preview tracks the drag.
type shapeToolBase struct {
	shapeType model.ShapeType
	name      string
	key       string
	cursor    rune

	drawing bool
	startX  int
	startY  int
	curX    int
	curY    int

	border  model.BorderStyle
	created *model.Shape
}

func (b *shapeToolBase) Name() string                 { return b.name }
func (b *shapeToolBase) Key() string                  { return b.key }
func (b *shapeToolBase) CursorShape() rune            { return b.cursor }
func (b *shapeToolBase) Activate(doc *model.Document) {}
func (b *shapeToolBase) Deactivate(doc *model.Document) {
	b.drawing = false
	b.created = nil
}

// HandleKey processes a key press. "b" cycles the border style and "escape"
// cancels an in-progress drag.
func (b *shapeToolBase) HandleKey(key string, doc *model.Document) Tool {
	switch key {
	case "escape":
		b.drawing = false
	case "b":
		b.border = nextBorderStyle(b.border)
	}
	return nil
}

// HandleMouse drives the drag: press anchors, move sizes, release creates.
func (b *shapeToolBase) HandleMouse(evt MouseEvent, doc *model.Document) Tool {
	switch evt.Type {
	case MousePress:
		if evt.Button != 0 {
			return nil
		}
		b.drawing = true
		b.startX, b.startY = evt.X, evt.Y
		b.curX, b.curY = evt.X, evt.Y
	case MouseMove:
		if b.drawing {
			b.curX, b.curY = evt.X, evt.Y
		}
	case MouseRelease:
		if !b.drawing {
			return nil
		}
		b.curX, b.curY = evt.X, evt.Y
		s := b.Preview()
		b.drawing = false
		if s != nil && doc != nil {
			doc.AddShape(s)
			b.created = s
		}
	}
	return nil
}

// IsDrawing reports whether a drag is in progress.
func (b *shapeToolBase) IsDrawing() bool { return b.drawing }

// Preview returns the shape the current drag would produce, or nil when no
// drag is in progress. The returned shape is not added to any document.
func (b *shapeToolBase) Preview() *model.Shape {
	if !b.drawing {
		return nil
	}
	x0, y0, w, h := normalizeRect(b.startX, b.startY, b.curX, b.curY)
	s := model.NewShape(b.shapeType, x0, y0, w, h)
	s.BorderStyle = b.border
	return s
}

// TakeCreated returns the shape created by the last drag and clears it.
func (b *shapeToolBase) TakeCreated() *model.Shape {
	s := b.created
	b.created = nil
	return s
}

// BorderStyle returns the border style new shapes use.
func (b *shapeToolBase) BorderStyle() model.BorderStyle { return b.border }

// DiamondTool creates diamond shapes by click-dragging on the canvas.
type DiamondTool struct {
	shapeToolBase
}

// NewDiamondTool creates a new diamond tool.
func NewDiamondTool() *DiamondTool {
	t := &DiamondTool{}
	t.shapeToolBase = shapeToolBase{
		shapeType: model.ShapeDiamond,
		name:      "Diamond",
		key:       "w",
		cursor:    '<',
		border:    model.BorderSingle,
	}
	return t
}

// CircleTool creates circles (ellipses inscribed in the dragged box) by
// click-dragging on the canvas.
type CircleTool struct {
	shapeToolBase
}

// NewCircleTool creates a new circle tool.
func NewCircleTool() *CircleTool {
	t := &CircleTool{}
	t.shapeToolBase = shapeToolBase{
		shapeType: model.ShapeCircle,
		name:      "Circle",
		key:       "o",
		cursor:    'O',
		border:    model.BorderSingle,
	}
	return t
}

// ParallelogramTool creates parallelogram shapes by click-dragging on the
// canvas.
type ParallelogramTool struct {
	shapeToolBase
}

// NewParallelogramTool creates a new parallelogram tool.
func NewParallelogramTool() *ParallelogramTool {
	t := &ParallelogramTool{}
	t.shapeToolBase = shapeToolBase{
		shapeType: model.ShapeParallelogram,
		name:      "Parallelogram",
		key:       "l",
		cursor:    '/',
		border:    model.BorderSingle,
	}
	return t
}

// SubroutineTool creates subroutine shapes (a box with double bars, Mermaid's
// [[text]] node) by click-dragging on the canvas.
type SubroutineTool struct {
	shapeToolBase
}

// NewSubroutineTool creates a new subroutine tool.
func NewSubroutineTool() *SubroutineTool {
	t := &SubroutineTool{}
	t.shapeToolBase = shapeToolBase{
		shapeType: model.ShapeSubroutine,
		name:      "Subroutine",
		key:       "u",
		cursor:    ']',
		border:    model.BorderSingle,
	}
	return t
}

// CylinderTool creates cylinder shapes (the database of Mermaid's [(text)]
// node) by click-dragging on the canvas.
type CylinderTool struct {
	shapeToolBase
}

// NewCylinderTool creates a new cylinder tool.
func NewCylinderTool() *CylinderTool {
	t := &CylinderTool{}
	t.shapeToolBase = shapeToolBase{
		shapeType: model.ShapeCylinder,
		name:      "Cylinder",
		key:       "k",
		cursor:    'D',
		border:    model.BorderSingle,
	}
	return t
}

// HexagonTool creates hexagon shapes (Mermaid's {{text}} preparation node) by
// click-dragging on the canvas.
type HexagonTool struct {
	shapeToolBase
}

// NewHexagonTool creates a new hexagon tool.
func NewHexagonTool() *HexagonTool {
	t := &HexagonTool{}
	t.shapeToolBase = shapeToolBase{
		shapeType: model.ShapeHexagon,
		name:      "Hexagon",
		key:       "x",
		cursor:    '}',
		border:    model.BorderSingle,
	}
	return t
}

// TrapezoidTool creates trapezoid shapes (Mermaid's /text\ node) by
// click-dragging on the canvas.
type TrapezoidTool struct {
	shapeToolBase
}

// NewTrapezoidTool creates a new trapezoid tool.
func NewTrapezoidTool() *TrapezoidTool {
	t := &TrapezoidTool{}
	t.shapeToolBase = shapeToolBase{
		shapeType: model.ShapeTrapezoid,
		name:      "Trapezoid",
		key:       "z",
		cursor:    '\\',
		border:    model.BorderSingle,
	}
	return t
}
