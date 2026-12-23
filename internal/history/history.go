// Package history implements undo/redo for tdraw documents.
package history

import (
	"github.com/juan/tdraw/internal/model"
)

// Command represents a reversible action on the document.
type Command interface {
	// Execute applies the command to the document.
	Execute(doc *model.Document)
	// Undo reverses the command.
	Undo(doc *model.Document)
	// Description returns a human-readable description.
	Description() string
}

// History tracks undo/redo stacks.
type History struct {
	undoStack []Command
	redoStack []Command
	maxSize   int
}

// New creates a new history with the given maximum size.
func New(maxSize int) *History {
	if maxSize <= 0 {
		maxSize = 100
	}
	return &History{
		maxSize: maxSize,
	}
}

// Execute runs a command and pushes it onto the undo stack.
func (h *History) Execute(cmd Command, doc *model.Document) {
	cmd.Execute(doc)
	h.undoStack = append(h.undoStack, cmd)
	h.redoStack = h.redoStack[:0] // clear redo stack

	// Trim undo stack if too large
	if len(h.undoStack) > h.maxSize {
		h.undoStack = h.undoStack[1:]
	}
}

// Undo reverses the last command.
func (h *History) Undo(doc *model.Document) bool {
	if len(h.undoStack) == 0 {
		return false
	}
	cmd := h.undoStack[len(h.undoStack)-1]
	h.undoStack = h.undoStack[:len(h.undoStack)-1]
	cmd.Undo(doc)
	h.redoStack = append(h.redoStack, cmd)
	return true
}

// Redo reapplies the last undone command.
func (h *History) Redo(doc *model.Document) bool {
	if len(h.redoStack) == 0 {
		return false
	}
	cmd := h.redoStack[len(h.redoStack)-1]
	h.redoStack = h.redoStack[:len(h.redoStack)-1]
	cmd.Execute(doc)
	h.undoStack = append(h.undoStack, cmd)
	return true
}

// CanUndo reports whether there is a command to undo.
func (h *History) CanUndo() bool {
	return len(h.undoStack) > 0
}

// CanRedo reports whether there is a command to redo.
func (h *History) CanRedo() bool {
	return len(h.redoStack) > 0
}

// Clear empties both stacks.
func (h *History) Clear() {
	h.undoStack = h.undoStack[:0]
	h.redoStack = h.redoStack[:0]
}

// --- Concrete Commands ---

// AddShapeCommand adds a shape to the document.
type AddShapeCommand struct {
	Shape *model.Shape
}

func (c *AddShapeCommand) Execute(doc *model.Document) {
	doc.AddShape(c.Shape)
}

func (c *AddShapeCommand) Undo(doc *model.Document) {
	doc.RemoveShape(c.Shape.ID)
}

func (c *AddShapeCommand) Description() string {
	return "Add shape"
}

// RemoveShapeCommand removes a shape from the document.
type RemoveShapeCommand struct {
	ShapeID string
	shape   *model.Shape // saved for undo
}

func (c *RemoveShapeCommand) Execute(doc *model.Document) {
	c.shape = doc.GetShape(c.ShapeID)
	doc.RemoveShape(c.ShapeID)
}

func (c *RemoveShapeCommand) Undo(doc *model.Document) {
	if c.shape != nil {
		doc.AddShape(c.shape)
	}
}

func (c *RemoveShapeCommand) Description() string {
	return "Remove shape"
}

// MoveShapeCommand moves a shape by a delta.
type MoveShapeCommand struct {
	ShapeID string
	DX, DY  int
}

func (c *MoveShapeCommand) Execute(doc *model.Document) {
	shape := doc.GetShape(c.ShapeID)
	if shape != nil {
		shape.X += c.DX
		shape.Y += c.DY
	}
}

func (c *MoveShapeCommand) Undo(doc *model.Document) {
	shape := doc.GetShape(c.ShapeID)
	if shape != nil {
		shape.X -= c.DX
		shape.Y -= c.DY
	}
}

func (c *MoveShapeCommand) Description() string {
	return "Move shape"
}

// AddConnectorCommand adds a connector to the document.
type AddConnectorCommand struct {
	Connector *model.Connector
}

func (c *AddConnectorCommand) Execute(doc *model.Document) {
	doc.AddConnector(c.Connector)
}

func (c *AddConnectorCommand) Undo(doc *model.Document) {
	doc.RemoveConnector(c.Connector.ID)
}

func (c *AddConnectorCommand) Description() string {
	return "Add connector"
}

// RemoveConnectorCommand removes a connector from the document.
type RemoveConnectorCommand struct {
	ConnectorID string
	connector   *model.Connector
}

func (c *RemoveConnectorCommand) Execute(doc *model.Document) {
	c.connector = doc.GetConnector(c.ConnectorID)
	doc.RemoveConnector(c.ConnectorID)
}

func (c *RemoveConnectorCommand) Undo(doc *model.Document) {
	if c.connector != nil {
		doc.AddConnector(c.connector)
	}
}

func (c *RemoveConnectorCommand) Description() string {
	return "Remove connector"
}
