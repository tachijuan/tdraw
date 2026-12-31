package main

import (
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

// TestFocusModeHidesUnselectedShapesAndTheirConnectors verifies that focus
// mode (Shift+F) hides every shape outside the current selection, and that
// the render pass drops the connectors — and the labels riding them — that
// touch a hidden shape, so nothing floats over the emptied canvas. Toggling
// the mode back restores everything.
func TestFocusModeHidesUnselectedShapesAndTheirConnectors(t *testing.T) {
	m, c := newConnectorApp(t)
	aID, bID := m.doc.Shapes[0].ID, m.doc.Shapes[1].ID
	m.doc.GetConnector(c.ID).Label = "data"
	// Drop the connector selection: its highlight redraws the whole route and
	// would paint over the inline label the assertions look for.
	m.sel.SetSelectedConnector("")

	// The label renders while the mode is off.
	if findRow(modalRows(m.View()), "data") < 0 {
		t.Fatalf("test setup: the label is not drawn on the connector:\n%s", m.View())
	}

	// Select only the first shape and arm focus mode.
	m.sel.SetSelected(aID)
	m = sendKey(t, m, "F")
	if !m.sel.FocusMode() {
		t.Fatal("'F' did not arm focus mode")
	}
	if s := m.doc.GetShape(aID); s == nil || s.Hidden {
		t.Fatal("focus mode hid the selected shape")
	}
	if s := m.doc.GetShape(bID); s == nil || !s.Hidden {
		t.Fatal("focus mode did not hide the unselected shape")
	}
	// The connector touches the hidden shape: its line and label go with it.
	if findRow(modalRows(m.View()), "data") >= 0 {
		t.Fatalf("the label of a connector touching a hidden shape still renders:\n%s", m.View())
	}

	// Toggling the mode back restores everything.
	m = sendKey(t, m, "F")
	if m.sel.FocusMode() {
		t.Fatal("the second 'F' did not leave focus mode")
	}
	if s := m.doc.GetShape(bID); s == nil || s.Hidden {
		t.Fatal("leaving focus mode did not unhide the shape")
	}
	if findRow(modalRows(m.View()), "data") < 0 {
		t.Fatalf("the label did not come back:\n%s", m.View())
	}
}

// TestFocusModeKeepsConnectorsBetweenSelectedShapes verifies that a
// connector whose two endpoints both stay visible keeps its line and label
// while focus mode is on: focus mode hides everything EXCEPT the selection
// and the connectors and labels between the selected shapes.
func TestFocusModeKeepsConnectorsBetweenSelectedShapes(t *testing.T) {
	m, c := newConnectorApp(t)
	aID, bID := m.doc.Shapes[0].ID, m.doc.Shapes[1].ID
	m.doc.GetConnector(c.ID).Label = "data"
	// Drop the connector selection so its highlight cannot paint over the
	// inline label (the shape clicks below select shapes, not the line).
	m.sel.SetSelectedConnector("")
	// A third, unconnected shape outside the selection.
	other := testRect(5, 15, 10, 4)
	m.doc.AddShape(other)

	// Select both shapes: a plain click picks the first, an Alt click adds
	// the second to the selection.
	m.sel.SetSelected("")
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 8, 6)
	m = sendMouse(t, m, tea.MouseActionRelease, tea.MouseButtonLeft, 8, 6)
	m = sendMouseAlt(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 33, 6, true)
	m = sendMouseAlt(t, m, tea.MouseActionRelease, tea.MouseButtonLeft, 33, 6, true)
	if len(m.sel.SelectedIDs()) != 2 {
		t.Fatalf("selected %d shapes (%v), want 2", len(m.sel.SelectedIDs()), m.sel.SelectedIDs())
	}

	m = sendKey(t, m, "F")
	if !m.sel.FocusMode() {
		t.Fatal("'F' did not arm focus mode")
	}
	if s := m.doc.GetShape(aID); s == nil || s.Hidden {
		t.Fatal("focus mode hid a selected shape")
	}
	if s := m.doc.GetShape(bID); s == nil || s.Hidden {
		t.Fatal("focus mode hid a selected shape")
	}
	if s := m.doc.GetShape(other.ID); s == nil || !s.Hidden {
		t.Fatal("focus mode did not hide the unselected shape")
	}
	// The connector between the two selected shapes keeps its label.
	if findRow(modalRows(m.View()), "data") < 0 {
		t.Fatalf("the connector between the selected shapes lost its label:\n%s", m.View())
	}
}

// TestFocusModeKeepsGroupMembersVisible verifies that focusing one member of
// a group keeps the whole group visible: a group reads and moves as one
// object, so hiding its other members would split it.
func TestFocusModeKeepsGroupMembersVisible(t *testing.T) {
	m := newApp(t)
	a := testRect(5, 5, 10, 4)
	b := testRect(20, 5, 10, 4)
	m.doc.AddShape(a)
	m.doc.AddShape(b)
	m.doc.GroupShapes([]string{a.ID, b.ID})

	m.sel.SetSelected(a.ID)
	m = sendKey(t, m, "F")
	if !m.sel.FocusMode() {
		t.Fatal("'F' did not arm focus mode")
	}
	if s := m.doc.GetShape(a.ID); s == nil || s.Hidden {
		t.Fatal("focus mode hid the selected group member")
	}
	if s := m.doc.GetShape(b.ID); s == nil || s.Hidden {
		t.Fatal("focus mode hid an unselected member of the group")
	}
}

// TestDropConnectorsAtHiddenShapes covers the render-pass filter directly: a
// connector survives only when both endpoint shapes exist and are visible.
func TestDropConnectorsAtHiddenShapes(t *testing.T) {
	m, c := newConnectorApp(t)
	bID := m.doc.Shapes[1].ID
	doc := viewportShifted(m.doc, 0, 0)

	// Both endpoints visible: the connector survives.
	dropConnectorsAtHiddenShapes(doc)
	if doc.GetConnector(c.ID) == nil {
		t.Fatal("a connector between visible shapes was dropped")
	}

	// One endpoint hidden: the connector goes with it.
	doc.GetShape(bID).Hidden = true
	dropConnectorsAtHiddenShapes(doc)
	if doc.GetConnector(c.ID) != nil {
		t.Fatal("a connector touching a hidden shape survived")
	}
}
