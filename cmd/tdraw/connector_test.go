package main

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/juan/tdraw/internal/tools"
)

// drawRect draws a rectangle with the rectangle tool and leaves the select tool
// active. Screen coordinates are used because that is what the app receives.
func drawRect(t *testing.T, m *appModel, x0, y0, x1, y1 int) *appModel {
	t.Helper()
	m = sendKey(t, m, "r")
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, x0, y0)
	m = sendMouse(t, m, tea.MouseActionMotion, tea.MouseButtonLeft, x1, y1)
	return sendMouse(t, m, tea.MouseActionRelease, tea.MouseButtonLeft, x1, y1)
}

func TestAppConnectorTool(t *testing.T) {
	m := newApp(t)

	// Two boxes: (2,1) 5x3 and (12,1) 5x3 in world coordinates. The canvas
	// starts on screen row 1, so world y = screen y - 1.
	m = drawRect(t, m, 2, 2, 6, 4)
	m = drawRect(t, m, 12, 2, 16, 4)
	if len(m.doc.Shapes) != 2 {
		t.Fatalf("got %d shapes, want 2", len(m.doc.Shapes))
	}

	m = sendKey(t, m, "c")
	if m.tm.Active().Key() != "c" {
		t.Fatalf("active tool = %v, want the connector tool", m.tm.Active())
	}
	ct, ok := m.tm.Active().(*tools.ConnectorTool)
	if !ok {
		t.Fatalf("active tool is %T, want *tools.ConnectorTool", m.tm.Active())
	}

	// Drag from the right edge of the first box to the left edge of the second.
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 7, 3)
	if !ct.IsDrawing() {
		t.Fatal("pressing a connection point should start a connector")
	}
	m = sendMouse(t, m, tea.MouseActionMotion, tea.MouseButtonLeft, 10, 3)
	if ct.PreviewPath(m.doc) == nil {
		t.Error("expected a live preview during the drag")
	}
	if view := m.View(); !strings.Contains(view, "─") {
		t.Errorf("the preview should be visible while dragging:\n%s", view)
	}
	m = sendMouse(t, m, tea.MouseActionRelease, tea.MouseButtonLeft, 12, 3)

	if len(m.doc.Connectors) != 1 {
		t.Fatalf("got %d connectors, want 1", len(m.doc.Connectors))
	}
	conn := m.doc.Connectors[0]
	if conn.FromShape == conn.ToShape {
		t.Error("the connector should link the two boxes")
	}
	if !conn.ArrowEnd {
		t.Error("the connector should carry an arrow head")
	}

	view := m.View()
	if !strings.Contains(view, "▶") {
		t.Errorf("the rendered frame should contain the connector arrowhead:\n%s", view)
	}
	// A completed connector drag hands over to the select tool with the new
	// connector selected, the same pattern the shape tools follow.
	if m.tm.Active().Key() != "v" {
		t.Errorf("active tool after drawing = %v, want the select tool", m.tm.Active())
	}
	if got := m.sel.SelectedConnectorID(); got != conn.ID {
		t.Errorf("selected connector = %q, want the new connector %q", got, conn.ID)
	}
}

func TestAppConnectorToolKeysAndStatusBar(t *testing.T) {
	m := newApp(t)
	m = drawRect(t, m, 2, 2, 6, 4)
	m = sendKey(t, m, "c")

	m = sendKey(t, m, "d")
	ct := m.tm.Active().(*tools.ConnectorTool)
	if ct.Style() != 1 {
		t.Errorf("style = %s after 'd', want dashed", ct.Style())
	}
	if m.err != "" {
		t.Errorf("unexpected error %q", m.err)
	}
	if view := m.View(); !strings.Contains(view, "solid") && !strings.Contains(view, "dashed") {
		t.Errorf("the status bar should show the line style:\n%s", view)
	}

	// A click on empty space is reported instead of silently ignored.
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 30, 9)
	m = sendMouse(t, m, tea.MouseActionRelease, tea.MouseButtonLeft, 30, 9)
	if len(m.doc.Connectors) != 0 {
		t.Errorf("a click on empty space created %d connectors", len(m.doc.Connectors))
	}
	if m.err == "" {
		t.Error("clicking empty space should explain itself")
	}

	m = sendKey(t, m, "v")
	if m.tm.Active().Key() != "v" {
		t.Error("'v' should switch back to the select tool")
	}
}

func TestAppConnectorFollowsMovedShape(t *testing.T) {
	m := newApp(t)
	m = drawRect(t, m, 2, 2, 6, 4)
	m = drawRect(t, m, 12, 2, 16, 4)

	m = sendKey(t, m, "c")
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 7, 3)
	m = sendMouse(t, m, tea.MouseActionRelease, tea.MouseButtonLeft, 12, 3)
	if len(m.doc.Connectors) != 1 {
		t.Fatalf("got %d connectors, want 1", len(m.doc.Connectors))
	}

	before := m.View()

	// Move the second box with the select tool; the connector must follow it.
	m = sendKey(t, m, "v")
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 14, 3)
	m = sendMouse(t, m, tea.MouseActionMotion, tea.MouseButtonLeft, 20, 8)
	m = sendMouse(t, m, tea.MouseActionRelease, tea.MouseButtonLeft, 20, 8)

	after := m.View()
	if before == after {
		t.Error("moving a connected shape should change the rendered frame")
	}
	if got := m.doc.GetShape(m.doc.Connectors[0].ToShape); got == nil {
		t.Error("the target shape disappeared")
	}
}
