package main

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/juan/tdraw/internal/model"
)

// sendShiftClick sends a left-button press with Shift held (the gesture that
// adds or removes an ad-hoc connection point); sendMouse has no modifier.
func sendShiftClick(t *testing.T, m *appModel, action tea.MouseAction, x, y int) *appModel {
	t.Helper()
	next, _ := m.Update(tea.MouseMsg{
		Action: action,
		Button: tea.MouseButtonLeft,
		X:      x,
		Y:      y,
		Shift:  true,
	})
	got, ok := next.(*appModel)
	if !ok {
		t.Fatalf("Update returned %T", next)
	}
	return got
}

// pointIndexAt returns the index of the shape's connection point at world
// position (x, y), or -1.
func pointIndexAt(s *model.Shape, x, y int) int {
	for j := range s.Connections {
		if px, py := s.ConnectionPointWorldPos(j); px == x && py == y {
			return j
		}
	}
	return -1
}

// TestAppShiftClickAddsConnectionPoint drives the whole gesture through the
// app: shift+click on a shape's edge with the connector tool places a point
// on the outline, the next press grabs it like any other point, and a drag
// from it creates a connector.
func TestAppShiftClickAddsConnectionPoint(t *testing.T) {
	m := newApp(t)
	a := model.NewShape(model.ShapeRect, 2, 2, 6, 3)
	b := model.NewShape(model.ShapeRect, 12, 2, 5, 3)
	m.doc.AddShape(a)
	m.doc.AddShape(b)
	a = m.doc.GetShape(a.ID)
	b = m.doc.GetShape(b.ID)

	m = sendKey(t, m, "c")

	// World (4,2) is A's top edge, one cell left of the default top point at
	// (5,2); the canvas starts on screen row 1, so screen y = world y + 1.
	m = sendShiftClick(t, m, tea.MouseActionPress, 4, 3)
	m = sendShiftClick(t, m, tea.MouseActionRelease, 4, 3)

	idx := pointIndexAt(a, 4, 2)
	if idx < 0 {
		t.Fatalf("no connection point at world (4,2); points = %+v", a.Connections)
	}
	if len(a.Connections) != 5 {
		t.Fatalf("connection points = %d, want 5", len(a.Connections))
	}
	if len(m.doc.Connectors) != 0 {
		t.Fatalf("a plain shift+click created %d connectors, want 0", len(m.doc.Connectors))
	}

	// Re-fetch the shape: committing the shift+click gesture replaced the
	// document's Shapes backing array, so the pointer above is stale.
	a = m.doc.GetShape(a.ID)
	b = m.doc.GetShape(b.ID)

	// A plain press on the new point starts a connector, and releasing on B's
	// left point finishes it.
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 4, 3)
	m = sendMouse(t, m, tea.MouseActionRelease, tea.MouseButtonLeft, 12, 4)
	if len(m.doc.Connectors) != 1 {
		t.Fatalf("got %d connectors, want 1", len(m.doc.Connectors))
	}
	if c := &m.doc.Connectors[0]; c.FromShape != a.ID || c.FromPoint != idx {
		t.Errorf("connector starts at (%q,%d), want (%q,%d)", c.FromShape, c.FromPoint, a.ID, idx)
	}
}

// TestAppSelectToolRemovesAdHocConnectionPoint verifies removal: a
// shift+click exactly on the point marker in select mode drops the point and
// the connector attached to it, while the defaults stay.
func TestAppSelectToolRemovesAdHocConnectionPoint(t *testing.T) {
	m := newApp(t)
	a := model.NewShape(model.ShapeRect, 2, 2, 6, 3)
	b := model.NewShape(model.ShapeRect, 12, 2, 5, 3)
	m.doc.AddShape(a)
	m.doc.AddShape(b)
	a = m.doc.GetShape(a.ID)
	b = m.doc.GetShape(b.ID)

	// Place an ad-hoc point and hang a connector off it.
	m = sendKey(t, m, "c")
	m = sendShiftClick(t, m, tea.MouseActionPress, 4, 3)
	m = sendShiftClick(t, m, tea.MouseActionRelease, 4, 3)
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 4, 3)
	m = sendMouse(t, m, tea.MouseActionRelease, tea.MouseButtonLeft, 12, 4)
	if len(m.doc.Connectors) != 1 {
		t.Fatalf("setup: got %d connectors, want 1", len(m.doc.Connectors))
	}

	// Remove the point with the select tool. The shape pointer is re-fetched
	// first: committing the connector gesture replaced the document's Shapes
	// backing array, so the pointer captured above is stale.
	a = m.doc.GetShape(a.ID)
	m = sendKey(t, m, "v")
	m = sendShiftClick(t, m, tea.MouseActionPress, 4, 3)
	m = sendShiftClick(t, m, tea.MouseActionRelease, 4, 3)

	if got := len(a.Connections); got != 4 {
		t.Errorf("connection points = %d, want 4 after removal", got)
	}
	if idx := pointIndexAt(a, 4, 2); idx >= 0 {
		t.Errorf("the ad-hoc point at (4,2) survived at index %d", idx)
	}
	if len(m.doc.Connectors) != 0 {
		t.Errorf("connectors = %d, want 0 (the one on the removed point is dropped)", len(m.doc.Connectors))
	}
}

// TestHelpListsConnectionPointGestures checks both ad-hoc gestures are
// discoverable from the help overlay.
func TestHelpListsConnectionPointGestures(t *testing.T) {
	h := NewHelpOverlay()
	h.Toggle()
	block := h.Render()
	for _, want := range []string{"add conn. pt", "remove point"} {
		if !strings.Contains(block, want) {
			t.Errorf("the help overlay does not mention %q:\n%s", want, block)
		}
	}
}
