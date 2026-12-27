package main

import (
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

// sendMouseAlt sends a mouse event carrying the Alt modifier. Terminals report
// Alt+click through tea.MouseMsg.Alt, which the select tool uses to add to or
// remove from a selection.
func sendMouseAlt(t *testing.T, m *appModel, action tea.MouseAction, button tea.MouseButton, x, y int, alt bool) *appModel {
	t.Helper()
	next, _ := m.Update(tea.MouseMsg{
		Action: action,
		Button: button,
		X:      x,
		Y:      y,
		Alt:    alt,
	})
	got, ok := next.(*appModel)
	if !ok {
		t.Fatalf("Update returned %T", next)
	}
	return got
}

// TestAppAltClickSelectsMultipleThenGroups verifies the multi-select path end
// to end: Alt+click adds a second shape to the selection, and shift+g groups
// the two selected rectangles into one group.
func TestAppAltClickSelectsMultipleThenGroups(t *testing.T) {
	m := newApp(t)

	a := drawRectAt(t, m, 2, 2, 8, 6) // interior around screen (5,4)
	drawRectAt(t, m, 14, 2, 20, 6)    // interior around screen (17,4)
	m = sendKey(t, m, "v")

	// Clear the auto-selection left behind by drawing, then plain-click a.
	m = sendKey(t, m, "escape")
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 5, 4)
	m = sendMouse(t, m, tea.MouseActionRelease, tea.MouseButtonLeft, 5, 4)
	if ids := m.sel.SelectedIDs(); len(ids) != 1 || ids[0] != a.ID {
		t.Fatalf("after plain click: selected %v, want [%s]", ids, a.ID)
	}

	// Alt+click adds b without disturbing a.
	m = sendMouseAlt(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 17, 4, true)
	m = sendMouseAlt(t, m, tea.MouseActionRelease, tea.MouseButtonLeft, 17, 4, true)
	ids := m.sel.SelectedIDs()
	if len(ids) != 2 {
		t.Fatalf("after alt+click: selected %d shapes (%v), want 2", len(ids), ids)
	}

	m = sendKey(t, m, "shift+g")
	if len(m.doc.Groups) != 1 {
		t.Fatalf("groups = %d, want 1 after shift+g", len(m.doc.Groups))
	}
}

// sendMouseShift sends a mouse event carrying the Shift modifier. Terminals
// using SGR mouse reporting report Shift+click through tea.MouseMsg.Shift,
// which the select tool uses to toggle shapes in and out of the selection.
func sendMouseShift(t *testing.T, m *appModel, action tea.MouseAction, x, y int) *appModel {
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

// TestAppShiftClickToggleAndGroupOps verifies the full shift-click flow end to
// end: a plain click selects one shape, Shift+click adds another, Shift+click
// on it again removes it, dragging a selected shape moves the whole
// selection, and Shift+G groups everything together.
func TestAppShiftClickToggleAndGroupOps(t *testing.T) {
	m := newApp(t)

	a := drawRectAt(t, m, 2, 2, 8, 6) // interior around screen (5,4)
	drawRectAt(t, m, 14, 2, 20, 6)    // interior around screen (17,4)
	m = sendKey(t, m, "v")

	// Clear the auto-selection left behind by drawing.
	m = sendKey(t, m, "escape")

	// A plain click selects a.
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 5, 4)
	m = sendMouse(t, m, tea.MouseActionRelease, tea.MouseButtonLeft, 5, 4)
	if ids := m.sel.SelectedIDs(); len(ids) != 1 || ids[0] != a.ID {
		t.Fatalf("after plain click: selected %v, want [%s]", ids, a.ID)
	}

	// Shift+click adds b without disturbing a.
	m = sendMouseShift(t, m, tea.MouseActionPress, 17, 4)
	m = sendMouseShift(t, m, tea.MouseActionRelease, 17, 4)
	if ids := m.sel.SelectedIDs(); len(ids) != 2 {
		t.Fatalf("after shift+click: selected %d shapes (%v), want 2", len(ids), ids)
	}

	// Shift+click on the selected a removes it again, keeping b.
	m = sendMouseShift(t, m, tea.MouseActionPress, 5, 4)
	m = sendMouseShift(t, m, tea.MouseActionRelease, 5, 4)
	if ids := m.sel.SelectedIDs(); len(ids) != 1 || ids[0] != m.doc.Shapes[1].ID {
		t.Fatalf("after second shift+click: selected %v, want [%s]", ids, m.doc.Shapes[1].ID)
	}

	// Shift+click on a again re-adds it: both selected.
	m = sendMouseShift(t, m, tea.MouseActionPress, 5, 4)
	m = sendMouseShift(t, m, tea.MouseActionRelease, 5, 4)
	if ids := m.sel.SelectedIDs(); len(ids) != 2 {
		t.Fatalf("after re-adding: selected %d shapes (%v), want 2", len(ids), ids)
	}

	// Dragging selected shape b moves both shapes together.
	aY := m.doc.GetShape(a.ID).Y
	bY := m.doc.GetShape(m.doc.Shapes[1].ID).Y
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 17, 4)
	m = sendMouse(t, m, tea.MouseActionMotion, tea.MouseButtonLeft, 17, 6)
	m = sendMouse(t, m, tea.MouseActionRelease, tea.MouseButtonLeft, 17, 6)
	if got := m.doc.GetShape(a.ID).Y; got != aY+2 {
		t.Errorf("a at y=%d, want %d (dragging one selected shape moves all)", got, aY+2)
	}
	if got := m.doc.GetShape(m.doc.Shapes[1].ID).Y; got != bY+2 {
		t.Errorf("b at y=%d, want %d", got, bY+2)
	}

	// Shift+G groups the whole selection.
	m = sendKey(t, m, "shift+g")
	if len(m.doc.Groups) != 1 {
		t.Fatalf("groups = %d, want 1 after shift+g", len(m.doc.Groups))
	}
}

// TestAppConnectorCornerDragCreatesSingleWaypoint verifies a double-click on a
// connector's line followed by a multi-step drag creates exactly ONE waypoint
// (Visio-style corner dragging) rather than a waypoint per motion event.
func TestAppConnectorCornerDragCreatesSingleWaypoint(t *testing.T) {
	m := newApp(t)
	drawRectAt(t, m, 2, 3, 8, 8)
	drawRectAt(t, m, 20, 3, 26, 8)

	m = sendKey(t, m, "c")
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 8, 5)
	m = sendMouse(t, m, tea.MouseActionMotion, tea.MouseButtonLeft, 15, 5)
	m = sendMouse(t, m, tea.MouseActionRelease, tea.MouseButtonLeft, 20, 5)
	if len(m.doc.Connectors) != 1 {
		t.Fatalf("connectors = %d, want 1", len(m.doc.Connectors))
	}
	connID := m.doc.Connectors[0].ID

	// Select the connector with a single click — it must NOT add a waypoint.
	m = sendKey(t, m, "v")
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 13, 5)
	m = sendMouse(t, m, tea.MouseActionRelease, tea.MouseButtonLeft, 13, 5)
	if m.sel.SelectedConnectorID() != connID {
		t.Fatalf("connector not selected: %q", m.sel.SelectedConnectorID())
	}
	if conn := m.doc.GetConnector(connID); conn != nil && len(conn.Waypoints) != 0 {
		t.Fatalf("single click added %d waypoints, want 0", len(conn.Waypoints))
	}
	// Double-click the line: the second press adds the waypoint and starts
	// dragging it.
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 13, 5)
	if !m.sel.IsConnectorDragging() {
		t.Fatal("waypoint drag did not start")
	}

	// Several motions along the drag: only the last position may survive, as a
	// single waypoint.
	m = sendMouse(t, m, tea.MouseActionMotion, tea.MouseButtonLeft, 13, 7)
	m = sendMouse(t, m, tea.MouseActionMotion, tea.MouseButtonLeft, 13, 9)
	m = sendMouse(t, m, tea.MouseActionMotion, tea.MouseButtonLeft, 13, 11)
	m = sendMouse(t, m, tea.MouseActionRelease, tea.MouseButtonLeft, 13, 11)

	conn := m.doc.GetConnector(connID)
	if conn == nil {
		t.Fatal("connector disappeared")
	}
	if len(conn.Waypoints) != 1 {
		t.Fatalf("waypoints = %d, want 1 (one per drag, not per motion): %+v", len(conn.Waypoints), conn.Waypoints)
	}
	wp := conn.Waypoints[0]
	if wp.X != 13 || wp.Y != 10 {
		t.Errorf("waypoint = (%d,%d), want (13,10)", wp.X, wp.Y)
	}
}
