package main

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/juan/tdraw/internal/model"
)

// TestAppMermaidShapeToolsAreWired verifies the u/k/x/z tools documented in
// the help are registered, activate on their key, create their shape type on
// a drag, hand it to the select tool, and appear in the tool bar.
func TestAppMermaidShapeToolsAreWired(t *testing.T) {
	tests := []struct {
		key  string
		name string
		want model.ShapeType
	}{
		{"u", "Subroutine", model.ShapeSubroutine},
		{"k", "Cylinder", model.ShapeCylinder},
		{"x", "Hexagon", model.ShapeHexagon},
		{"z", "Trapezoid", model.ShapeTrapezoid},
	}
	for _, tc := range tests {
		m := newApp(t)

		// The tool is registered and its key activates it.
		if m.tm.GetTool(tc.key) == nil {
			t.Fatalf("tool %q (%s) is not registered", tc.key, tc.name)
		}
		m = sendKey(t, m, tc.key)
		if m.tm.Active().Key() != tc.key {
			t.Fatalf("key %q activated %q, want %q", tc.key, m.tm.Active().Key(), tc.key)
		}

		// Dragging creates the shape type and returns to select, the pattern
		// every creation tool follows.
		m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 5, 3)
		m = sendMouse(t, m, tea.MouseActionMotion, tea.MouseButtonLeft, 12, 8)
		m = sendMouse(t, m, tea.MouseActionRelease, tea.MouseButtonLeft, 12, 8)

		if len(m.doc.Shapes) != 1 {
			t.Fatalf("%s drag created %d shapes, want 1", tc.name, len(m.doc.Shapes))
		}
		s := &m.doc.Shapes[0]
		if s.Type != tc.want {
			t.Errorf("%s drag created %v, want %v", tc.name, s.Type, tc.want)
		}
		if s.X != 5 || s.Y != 2 || s.Width < 3 || s.Height < 3 {
			t.Errorf("%s shape at (%d,%d) %dx%d, want (5,2) at least 3x3",
				tc.name, s.X, s.Y, s.Width, s.Height)
		}
		if m.tm.Active().Key() != "v" {
			t.Errorf("active tool after %s drag = %q, want select", tc.name, m.tm.Active().Key())
		}
		if m.sel.SelectedID() != s.ID {
			t.Errorf("selected %q, want the new %s shape", m.sel.SelectedID(), tc.name)
		}
	}
}

// TestAppMermaidShapeToolsInToolBar verifies the new tools appear in the tool
// bar and a click on their label activates them, like every other tool.
func TestAppMermaidShapeToolsInToolBar(t *testing.T) {
	m := newApp(t)

	for _, label := range []string{"u:Subroutine", "k:Cylinder", "x:Hexagon", "z:Trapezoid"} {
		row, col := labelCell(t, m, label)
		if row != 0 {
			t.Fatalf("label %q is on row %d, want the first row on a wide terminal", label, row)
		}
		m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, col, row)
		key := strings.SplitN(label, ":", 2)[0]
		if m.tm.Active().Key() != key {
			t.Errorf("clicking %q activated %q, want %q", label, m.tm.Active().Key(), key)
		}
		m = sendMouse(t, m, tea.MouseActionRelease, tea.MouseButtonLeft, col, row)
	}
}

// TestAppMermaidShapeToolDragPreview verifies the new tools show a live
// preview while dragging, like the rectangle tool.
func TestAppMermaidShapeToolDragPreview(t *testing.T) {
	m := newApp(t)
	m = sendKey(t, m, "x")
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 5, 3)
	m = sendMouse(t, m, tea.MouseActionMotion, tea.MouseButtonLeft, 12, 8)

	if p := m.hexagon.Preview(); p == nil {
		t.Error("expected a live preview during the hexagon drag")
	} else if p.Type != model.ShapeHexagon {
		t.Errorf("preview type = %v, want a hexagon", p.Type)
	}
	view := m.View()
	if !strings.Contains(view, "Hexagon") {
		t.Errorf("the status bar should name the active tool:\n%s", view)
	}
}
