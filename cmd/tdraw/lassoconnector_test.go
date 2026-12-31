package main

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/juan/tdraw/internal/model"
)

// twoBoxesAndLineApp draws the drawing the reported bug is about: two boxes with
// a connector between them, nothing selected. The boxes sit at world (2,1) and
// (12,1), five by three each, and the connector runs horizontally between their
// facing sides.
func twoBoxesAndLineApp(t *testing.T, m *appModel) *appModel {
	t.Helper()
	m = drawRect(t, m, 2, 2, 6, 4)
	m = drawRect(t, m, 12, 2, 16, 4)
	m = sendKey(t, m, "c")
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 7, 3)
	m = sendMouse(t, m, tea.MouseActionMotion, tea.MouseButtonLeft, 10, 3)
	m = sendMouse(t, m, tea.MouseActionRelease, tea.MouseButtonLeft, 12, 3)
	if len(m.doc.Shapes) != 2 || len(m.doc.Connectors) != 1 {
		t.Fatalf("test setup: %d shapes, %d connectors, want 2 and 1",
			len(m.doc.Shapes), len(m.doc.Connectors))
	}
	m = sendKey(t, m, "v")
	m = sendKey(t, m, "escape")
	return m
}

// lassoAllThree drags a selection rectangle over the whole drawing: the press
// lands in blank space above and left of it, the release below and right of the
// second box, so both boxes and the line between them are inside.
func lassoAllThree(t *testing.T, m *appModel) *appModel {
	t.Helper()
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 1, 1)
	m = sendMouse(t, m, tea.MouseActionMotion, tea.MouseButtonLeft, 9, 4)
	m = sendMouse(t, m, tea.MouseActionRelease, tea.MouseButtonLeft, 17, 6)
	return m
}

// TestAppLassoSelectsConnectorsWithShapes is the app-level regression test for
// "the lasso tool is not capturing the connectors I created": a marquee over a
// drawing and the line linking two of its shapes now selects the shapes AND the
// connector, so everything the user boxed in is one selection.
func TestAppLassoSelectsConnectorsWithShapes(t *testing.T) {
	m := twoBoxesAndLineApp(t, newApp(t))
	connID := m.doc.Connectors[0].ID

	m = lassoAllThree(t, m)

	ids := m.sel.SelectedIDs()
	if len(ids) != 2 {
		t.Fatalf("the marquee selected %d shapes (%v), want both boxes", len(ids), ids)
	}
	conns := m.sel.SelectedConnectorIDs()
	if len(conns) != 1 || conns[0] != connID {
		t.Fatalf("the marquee selected connectors %v, want just %q", conns, connID)
	}
	if m.sel.SelectedConnectorID() != connID {
		t.Errorf("primary connector = %q, want %q", m.sel.SelectedConnectorID(), connID)
	}
	// The selection is visible: the status line counts the lines it collected
	// once there is more than one, and here there is exactly the one.
	if view := stripANSI(m.View()); !strings.Contains(view, "connector") {
		t.Errorf("the status bar does not mention the selected connector:\n%s", view)
	}
}

// TestAppCopyPasteLassoedConnectorReanchorsToCopies walks the user's flow
// through the clipboard: lasso a drawing and its line, ctrl+c, ctrl+v. The pasted
// line re-anchors to the pasted boxes, so the copy is the same picture as the
// original, and one ctrl+Z removes the whole paste.
func TestAppCopyPasteLassoedConnectorReanchorsToCopies(t *testing.T) {
	m := twoBoxesAndLineApp(t, newApp(t))
	orig := m.doc.Connectors[0]
	origID := orig.ID
	// A waypoint so a copy can be checked for the route translation too.
	oc := m.doc.GetConnector(origID)
	oc.Label = "calls"
	oc.Waypoints = []model.Point{{X: 9, Y: 4}}
	fromX, toX := m.doc.GetShape(orig.FromShape).X, m.doc.GetShape(orig.ToShape).X
	shapeIDs := []string{orig.FromShape, orig.ToShape}

	m = lassoAllThree(t, m)
	if len(m.sel.SelectedIDs()) != 2 || len(m.sel.SelectedConnectorIDs()) != 1 {
		t.Fatalf("test setup: marquee selected %v shapes and %v connectors",
			m.sel.SelectedIDs(), m.sel.SelectedConnectorIDs())
	}

	m = sendKey(t, m, "ctrl+c")
	if m.clip == nil || len(m.clip.shapes) != 2 || len(m.clip.connectors) != 1 {
		t.Fatalf("clipboard = %+v, want 2 shapes and the connector", m.clip)
	}
	if !strings.Contains(m.err, "2 objects") || !strings.Contains(m.err, "1 connector") {
		t.Errorf("status = %q, want it to report the shapes and the connector copied", m.err)
	}

	m = sendKey(t, m, "ctrl+v")
	if len(m.doc.Shapes) != 4 || len(m.doc.Connectors) != 2 {
		t.Fatalf("after the paste: %d shapes, %d connectors, want 4 and 2",
			len(m.doc.Shapes), len(m.doc.Connectors))
	}
	got := pastedShapes(t, m, shapeIDs...)
	if len(got) != 2 {
		t.Fatalf("pasted %d shapes, want 2", len(got))
	}
	for _, s := range got {
		if s.GroupID == "" {
			t.Errorf("pasted shape %s carries no group", s.ID)
		}
	}
	// The copied line is the new one, and it hangs off the copied shapes.
	var pasted *model.Connector
	for i := range m.doc.Connectors {
		if m.doc.Connectors[i].ID != origID {
			pasted = &m.doc.Connectors[i]
		}
	}
	if pasted == nil {
		t.Fatal("the paste reused the source connector's ID")
	}
	if pasted.FromShape == origID || !hasID([]string{got[0].ID, got[1].ID}, pasted.FromShape) ||
		!hasID([]string{got[0].ID, got[1].ID}, pasted.ToShape) {
		t.Errorf("the pasted line anchors to %q..%q, want the two pasted boxes",
			pasted.FromShape, pasted.ToShape)
	}
	if pasted.Label != "calls" {
		t.Errorf("the pasted line lost its label: %q", pasted.Label)
	}
	if len(pasted.Waypoints) != 1 ||
		pasted.Waypoints[0] != (model.Point{X: oc.Waypoints[0].X + pasteOffset, Y: oc.Waypoints[0].Y + pasteOffset}) {
		t.Errorf("pasted waypoints = %v, want the source's translated by %d", pasted.Waypoints, pasteOffset)
	}
	newFrom, newTo := m.doc.GetShape(pasted.FromShape), m.doc.GetShape(pasted.ToShape)
	if newFrom == nil || newTo == nil {
		t.Fatal("the pasted line anchors to shapes that do not exist")
	}
	if newFrom.X != fromX+pasteOffset || newTo.X != toX+pasteOffset {
		t.Errorf("the pasted endpoints sit on shapes at (%d,%d), want copies offset by %d",
			newFrom.X, newTo.X, pasteOffset)
	}
	// The copies are the selection, connector included.
	if ids := m.sel.SelectedIDs(); len(ids) != 2 || !hasID(ids, newFrom.ID) || !hasID(ids, newTo.ID) {
		t.Errorf("selection = %v, want the 2 pasted shapes", ids)
	}
	if conns := m.sel.SelectedConnectorIDs(); len(conns) != 1 || conns[0] != pasted.ID {
		t.Errorf("connector selection = %v, want the pasted line %q", conns, pasted.ID)
	}

	// One undo removes the paste — shapes and line together.
	m = sendKey(t, m, "ctrl+z")
	if len(m.doc.Shapes) != 2 || len(m.doc.Connectors) != 1 {
		t.Errorf("after undo: %d shapes, %d connectors, want 2 and 1",
			len(m.doc.Shapes), len(m.doc.Connectors))
	}
	if m.doc.GetConnector(origID) == nil {
		t.Error("undo removed the source connector")
	}
}

// TestAppLassoConnectorDeletedWithSelection pins that the delete key takes the
// whole lasso with it: the boxes and the line the marquee collected all go, and
// one ctrl+Z brings all of them back.
//
// Removing a shape already removes the connectors anchored to it, so this alone
// would not prove the connector selection is deleted; TestSelectToolDeleteRemovesLassoedConnectors
// in internal/tools covers the same gesture where the line has to come out on
// its own. What this test adds is that the app routes the key to the tool inside
// ONE transaction, so the single ctrl+Z restores the whole drawing.
func TestAppLassoConnectorDeletedWithSelection(t *testing.T) {
	m := twoBoxesAndLineApp(t, newApp(t))
	connID := m.doc.Connectors[0].ID

	m = lassoAllThree(t, m)
	m = sendKey(t, m, "delete")

	if len(m.doc.Shapes) != 0 {
		t.Errorf("got %d shapes after delete, want 0", len(m.doc.Shapes))
	}
	if len(m.doc.Connectors) != 0 {
		t.Errorf("got %d connectors after delete, want 0 (the lassoed line %q survived)",
			len(m.doc.Connectors), connID)
	}
	if len(m.sel.SelectedIDs()) != 0 || len(m.sel.SelectedConnectorIDs()) != 0 {
		t.Errorf("selection after delete = %v / %v, want both cleared",
			m.sel.SelectedIDs(), m.sel.SelectedConnectorIDs())
	}

	m = sendKey(t, m, "ctrl+z")
	if len(m.doc.Shapes) != 2 || len(m.doc.Connectors) != 1 {
		t.Errorf("after undo: %d shapes, %d connectors, want the drawing back (2 and 1)",
			len(m.doc.Shapes), len(m.doc.Connectors))
	}
}

// TestAppMoveLassoedSelectionCarriesConnector is the move half of the bug: with
// the line part of the selection, dragging the selection carries the connector
// with it — its route stays glued to the shapes it links instead of shearing
// away — which is what makes a lassoed drawing movable as one object.
func TestAppMoveLassoedSelectionCarriesConnector(t *testing.T) {
	m := twoBoxesAndLineApp(t, newApp(t))
	connID := m.doc.Connectors[0].ID
	// A manual corner: the connector's route is then pinned to absolute cells,
	// so a move that leaves it behind is measurable instead of hidden by the
	// router recomputing a fresh line.
	cc := m.doc.GetConnector(connID)
	cc.Waypoints = []model.Point{{X: 9, Y: 6}}
	wpBefore := cc.Waypoints[0]
	before := make(map[string][2]int, len(m.doc.Shapes))
	for i := range m.doc.Shapes {
		before[m.doc.Shapes[i].ID] = [2]int{m.doc.Shapes[i].X, m.doc.Shapes[i].Y}
	}

	m = lassoAllThree(t, m)
	if len(m.sel.SelectedConnectorIDs()) != 1 {
		t.Fatalf("test setup: the marquee selected %v connectors", m.sel.SelectedConnectorIDs())
	}

	// Drag the selection: press inside the left box (a selected member) and
	// move four cells right and two down.
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 4, 3)
	m = sendMouse(t, m, tea.MouseActionMotion, tea.MouseButtonLeft, 8, 5)
	m = sendMouse(t, m, tea.MouseActionRelease, tea.MouseButtonLeft, 8, 5)

	for id, pos := range before {
		s := m.doc.GetShape(id)
		if s == nil {
			t.Fatalf("shape %q vanished", id)
		}
		if s.X != pos[0]+4 || s.Y != pos[1]+2 {
			t.Errorf("shape %q at (%d,%d), want (%d,%d)", s.ID, s.X, s.Y, pos[0]+4, pos[1]+2)
		}
	}
	after := m.doc.GetConnector(connID)
	if after == nil {
		t.Fatal("the lassoed connector vanished")
	}
	if len(after.Waypoints) != 1 || after.Waypoints[0] != (model.Point{X: wpBefore.X + 4, Y: wpBefore.Y + 2}) {
		t.Errorf("connector waypoints = %v, want the corner carried by the drag (+4,+2 from %+v)",
			after.Waypoints, wpBefore)
	}
	// The route still starts on the shape it came from: the connector was not
	// dropped from the selection on the way.
	if after.FromShape == "" || after.ToShape == "" {
		t.Errorf("the connector lost an endpoint: %+v", after)
	}
}
