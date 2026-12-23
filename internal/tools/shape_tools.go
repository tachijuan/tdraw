package tools

import (
	"github.com/juan/tdraw/internal/model"
)

// DiamondTool creates diamond shapes.
type DiamondTool struct{}

// NewDiamondTool creates a new diamond tool.
func NewDiamondTool() *DiamondTool {
	return &DiamondTool{}
}

// Name returns the display name of the tool.
func (t *DiamondTool) Name() string { return "Diamond" }

// Key returns the single-key shortcut for this tool.
func (t *DiamondTool) Key() string { return "w" }

// CursorShape returns the cursor character for this tool.
func (t *DiamondTool) CursorShape() rune { return '◇' }

// Activate makes the tool active.
func (t *DiamondTool) Activate(doc *model.Document) {}

// Deactivate is called when the tool is replaced by another.
func (t *DiamondTool) Deactivate(doc *model.Document) {}

// HandleKey processes a key press.
func (t *DiamondTool) HandleKey(key string, doc *model.Document) Tool {
	return nil
}

// HandleMouse processes a mouse event.
func (t *DiamondTool) HandleMouse(evt MouseEvent, doc *model.Document) Tool {
	if evt.Type == MousePress && evt.Button == 0 {
		return t.createAt(doc, evt.X, evt.Y)
	}
	return nil
}

// createAt creates a diamond shape at the specified position.
func (t *DiamondTool) createAt(doc *model.Document, x, y int) Tool {
	shape := model.NewShape(model.ShapeDiamond, x, y, 9, 7)
	shape.BorderStyle = model.BorderSingle
	shape.FillChar = ' '
	doc.AddShape(shape)
	return t
}

// CircleTool creates circle shapes.
type CircleTool struct{}

// NewCircleTool creates a new circle tool.
func NewCircleTool() *CircleTool {
	return &CircleTool{}
}

// Name returns the display name of the tool.
func (t *CircleTool) Name() string { return "Circle" }

// Key returns the single-key shortcut for this tool.
func (t *CircleTool) Key() string { return "o" }

// CursorShape returns the cursor character for this tool.
func (t *CircleTool) CursorShape() rune { return '○' }

// Activate makes the tool active.
func (t *CircleTool) Activate(doc *model.Document) {}

// Deactivate is called when the tool is replaced by another.
func (t *CircleTool) Deactivate(doc *model.Document) {}

// HandleKey processes a key press.
func (t *CircleTool) HandleKey(key string, doc *model.Document) Tool {
	return nil
}

// HandleMouse processes a mouse event.
func (t *CircleTool) HandleMouse(evt MouseEvent, doc *model.Document) Tool {
	if evt.Type == MousePress && evt.Button == 0 {
		return t.createAt(doc, evt.X, evt.Y)
	}
	return nil
}

// createAt creates a circle shape at the specified position.
func (t *CircleTool) createAt(doc *model.Document, x, y int) Tool {
	shape := model.NewShape(model.ShapeCircle, x, y, 9, 9)
	shape.BorderStyle = model.BorderSingle
	shape.FillChar = ' '
	doc.AddShape(shape)
	return t
}

// ParallelogramTool creates parallelogram shapes.
type ParallelogramTool struct{}

// NewParallelogramTool creates a new parallelogram tool.
func NewParallelogramTool() *ParallelogramTool {
	return &ParallelogramTool{}
}

// Name returns the display name of the tool.
func (t *ParallelogramTool) Name() string { return "Parallelogram" }

// Key returns the single-key shortcut for this tool.
func (t *ParallelogramTool) Key() string { return "l" }

// CursorShape returns the cursor character for this tool.
func (t *ParallelogramTool) CursorShape() rune { return '▱' }

// Activate makes the tool active.
func (t *ParallelogramTool) Activate(doc *model.Document) {}

// Deactivate is called when the tool is replaced by another.
func (t *ParallelogramTool) Deactivate(doc *model.Document) {}

// HandleKey processes a key press.
func (t *ParallelogramTool) HandleKey(key string, doc *model.Document) Tool {
	return nil
}

// HandleMouse processes a mouse event.
func (t *ParallelogramTool) HandleMouse(evt MouseEvent, doc *model.Document) Tool {
	if evt.Type == MousePress && evt.Button == 0 {
		return t.createAt(doc, evt.X, evt.Y)
	}
	return nil
}

// createAt creates a parallelogram shape at the specified position.
func (t *ParallelogramTool) createAt(doc *model.Document, x, y int) Tool {
	shape := model.NewShape(model.ShapeParallelogram, x, y, 10, 6)
	shape.BorderStyle = model.BorderSingle
	shape.FillChar = ' '
	doc.AddShape(shape)
	return t
}