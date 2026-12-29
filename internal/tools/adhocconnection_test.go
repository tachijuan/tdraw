package tools

import (
	"testing"

	"github.com/juan/tdraw/internal/model"
)

// shiftPress builds a left-button press with Shift held, the gesture that
// adds an ad-hoc connection point.
func shiftPress(x, y int) MouseEvent {
	return MouseEvent{Type: MousePress, X: x, Y: y, Button: 0, Shift: true}
}

// findPoint returns the index of the connection point at world position (x, y)
// of the shape, or -1 when there is none.
func findPoint(s *model.Shape, x, y int) int {
	for j := range s.Connections {
		if px, py := s.ConnectionPointWorldPos(j); px == x && py == y {
			return j
		}
	}
	return -1
}

func TestConnectorToolShiftClickAddsPointOnOutline(t *testing.T) {
	doc, a, _ := twoBoxes(t)
	ct := NewConnectorTool()
	ct.Activate(doc)

	// (1,0) is the top edge of the box, one cell left of the default top
	// point at (2,0): the press must add a point there and start a drag from
	// it in the same gesture.
	before := len(a.Connections)
	ct.HandleMouse(shiftPress(1, 0), doc)
	if !ct.IsDrawing() {
		t.Fatal("shift+click on a shape edge should start a connector from the new point")
	}
	if got := len(a.Connections); got != before+1 {
		t.Fatalf("connection points = %d, want %d", got, before+1)
	}
	idx := findPoint(a, 1, 0)
	if idx < before {
		t.Fatalf("no connection point at (1,0); points = %+v", a.Connections)
	}
	if cp := a.Connections[idx]; cp.Side != model.SideTop {
		t.Errorf("new point side = %v, want top", cp.Side)
	}
	if ct.fromPoint != idx {
		t.Errorf("drag starts from point %d, want the new point %d", ct.fromPoint, idx)
	}
	if !doc.Dirty {
		t.Error("document should be dirty after adding a point")
	}

	// Releasing on the other box's left point finishes a connector that uses
	// the ad-hoc point.
	ct.HandleMouse(release(10, 1), doc)
	if len(doc.Connectors) != 1 {
		t.Fatalf("got %d connectors, want 1", len(doc.Connectors))
	}
	if c := &doc.Connectors[0]; c.FromPoint != idx || c.FromShape != a.ID {
		t.Errorf("connector starts at (%q,%d), want (%q,%d)", c.FromShape, c.FromPoint, a.ID, idx)
	}
}

func TestConnectorToolShiftClickSnapsToSlantedOutline(t *testing.T) {
	doc := model.NewDocument()
	// A hexagon whose left edge slants: row 1's border sits one column inside
	// the bounding box (see rowSlant), so a point there must follow the
	// outline rather than the bounding box.
	hx := model.NewShape(model.ShapeHexagon, 0, 0, 9, 5)
	doc.AddShape(hx)
	hx = doc.GetShape(hx.ID)
	if inset := hx.RowLeftInset(1); inset != 1 {
		t.Fatalf("test setup: hexagon row-1 inset = %d, want 1", inset)
	}

	ct := NewConnectorTool()
	ct.Activate(doc)
	before := len(hx.Connections)

	// A click one cell outside the slanted border snaps onto it.
	ct.HandleMouse(shiftPress(0, 1), doc)
	if len(hx.Connections) != before+1 {
		t.Fatalf("connection points = %d, want %d", len(hx.Connections), before+1)
	}
	idx := findPoint(hx, 1, 1)
	if idx < before {
		t.Fatalf("no connection point on the slanted border at (1,1); points = %+v", hx.Connections)
	}
	cp := hx.Connections[idx]
	if cp.Side != model.SideLeft || cp.OffsetX != 1 || cp.OffsetY != 1 {
		t.Errorf("snapped point = %+v, want left side at offset (1,1)", cp)
	}
}

func TestConnectorToolShiftClickReusesExistingPoint(t *testing.T) {
	doc, a, _ := twoBoxes(t)
	ct := NewConnectorTool()
	ct.Activate(doc)

	// (2,0) is the default top point: shift+clicking it must not stack a
	// duplicate, and the drag starts from the existing point.
	before := len(a.Connections)
	ct.HandleMouse(shiftPress(2, 0), doc)
	if got := len(a.Connections); got != before {
		t.Fatalf("connection points = %d, want %d (no duplicate)", got, before)
	}
	if !ct.IsDrawing() || ct.fromPoint != 0 {
		t.Errorf("drag = (drawing:%v point:%d), want the existing top point 0", ct.IsDrawing(), ct.fromPoint)
	}
}

func TestConnectorToolShiftClickOffAnyShapeReportsError(t *testing.T) {
	doc, _, _ := twoBoxes(t)
	ct := NewConnectorTool()
	ct.Activate(doc)

	ct.HandleMouse(shiftPress(50, 50), doc)
	if ct.IsDrawing() {
		t.Error("shift+click on empty space should not start a connector")
	}
	if ct.LastError() == "" {
		t.Error("shift+click on empty space should explain what to do")
	}
}

func TestSelectToolShiftClickRemovesConnectionPoint(t *testing.T) {
	doc, a, b := twoBoxes(t)

	// An ad-hoc point appended to A, one connector hanging off it and one
	// hanging off a surviving default point.
	a.Connections = append(a.Connections, model.ConnectionPoint{Side: model.SideTop, OffsetX: 1, OffsetY: 0})
	adhoc := len(a.Connections) - 1
	dead := model.NewConnector(a.ID, adhoc, b.ID, 3)
	alive := model.NewConnector(a.ID, 0, b.ID, 3)
	doc.AddConnector(dead)
	doc.AddConnector(alive)

	sel := NewSelectTool()
	sel.Activate(doc)
	sel.HandleMouse(MouseEvent{Type: MousePress, X: 1, Y: 0, Button: 0, Shift: true}, doc)
	sel.HandleMouse(MouseEvent{Type: MouseRelease, X: 1, Y: 0, Button: 0, Shift: true}, doc)

	if got := len(a.Connections); got != 4 {
		t.Fatalf("connection points = %d, want 4 after removal", got)
	}
	if findPoint(a, 1, 0) >= 0 {
		t.Error("the ad-hoc point at (1,0) is still there")
	}
	if len(doc.Connectors) != 1 {
		t.Fatalf("connectors = %d, want 1 (the one on the removed point is dropped)", len(doc.Connectors))
	}
	if c := &doc.Connectors[0]; c.ID != alive.ID || c.FromPoint != 0 {
		t.Errorf("surviving connector = (%q,%d), want (%q,0)", c.ID, c.FromPoint, alive.ID)
	}
}

func TestSelectToolShiftClickOffMarkerStillToggles(t *testing.T) {
	doc, a, _ := twoBoxes(t)
	sel := NewSelectTool()
	sel.Activate(doc)

	// One cell away from the default top point: the marker is a single cell,
	// so a near miss must toggle the selection instead of removing a point.
	sel.HandleMouse(MouseEvent{Type: MousePress, X: 3, Y: 0, Button: 0, Shift: true}, doc)
	if len(a.Connections) != 4 {
		t.Errorf("connection points = %d, want 4 (near miss removes nothing)", len(a.Connections))
	}
	if sel.SelectedID() != a.ID {
		t.Errorf("selected = %q, want %q", sel.SelectedID(), a.ID)
	}
}

func TestRemoveConnectionPointRenumbering(t *testing.T) {
	doc := model.NewDocument()
	s := model.NewShape(model.ShapeRect, 0, 0, 5, 3)
	doc.AddShape(s)
	s = doc.GetShape(s.ID)
	// Four defaults plus one ad-hoc point at index 4.
	s.Connections = append(s.Connections, model.ConnectionPoint{Side: model.SideTop, OffsetX: 1, OffsetY: 0})

	mid := model.NewConnector(s.ID, 1, s.ID, 3)  // survives, index unchanged
	dead := model.NewConnector(s.ID, 4, s.ID, 2) // dropped: its point is removed
	tail := model.NewConnector(s.ID, 0, s.ID, 3) // survives
	doc.AddConnector(mid)
	doc.AddConnector(dead)
	doc.AddConnector(tail)

	if removed := doc.RemoveConnectionPoint(s.ID, 4); removed != 1 {
		t.Fatalf("RemoveConnectionPoint removed %d connectors, want 1", removed)
	}
	if len(s.Connections) != 4 {
		t.Fatalf("connection points = %d, want 4", len(s.Connections))
	}
	if len(doc.Connectors) != 2 {
		t.Fatalf("connectors = %d, want 2", len(doc.Connectors))
	}
	for _, c := range doc.Connectors {
		if c.ID == dead.ID {
			t.Error("the connector on the removed point survived")
		}
		if c.FromPoint > 3 || c.ToPoint > 3 {
			t.Errorf("connector %q references point beyond the list: (%d,%d)", c.ID, c.FromPoint, c.ToPoint)
		}
	}
	if !doc.Dirty {
		t.Error("document should be dirty after a removal")
	}

	// An out-of-range index is a no-op.
	if removed := doc.RemoveConnectionPoint(s.ID, 99); removed != 0 {
		t.Errorf("out-of-range removal reported %d, want 0", removed)
	}
}
