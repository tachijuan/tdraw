package tools

import (
	"testing"

	"github.com/juan/tdraw/internal/model"
)

// addVerbatim adds a verbatim (mermaid-imported style) connector with fixed
// waypoints between two shapes.
func addVerbatim(doc *model.Document, from, to *model.Shape, wps ...model.Point) *model.Connector {
	c := model.NewConnector(from.ID, 0, to.ID, 0)
	c.Verbatim = true
	c.Waypoints = wps
	doc.AddConnector(c)
	return &doc.Connectors[len(doc.Connectors)-1]
}

// lassoSelect drag-selects the rectangle (x0,y0)-(x1,y1) with the select tool.
func lassoSelect(st *SelectTool, doc *model.Document, x0, y0, x1, y1 int) {
	st.HandleMouse(MouseEvent{Type: MousePress, X: x0, Y: y0, Button: 0}, doc)
	st.HandleMouse(MouseEvent{Type: MouseMove, X: x1, Y: y1}, doc)
	st.HandleMouse(MouseEvent{Type: MouseRelease, X: x1, Y: y1}, doc)
}

// TestMoveSelectionTranslatesVerbatimConnectorWaypoints covers the reported
// bug: a lasso-selected group of shapes with verbatim connectors between them
// was dragged, the shapes moved, but the connectors' absolute waypoints — and
// the labels placed along them — stayed behind. Both endpoints moved, so the
// waypoints must translate by the same delta; a connector with only one
// endpoint moved keeps its waypoints.
func TestMoveSelectionTranslatesVerbatimConnectorWaypoints(t *testing.T) {
	doc := model.NewDocument()
	a := addRect(doc, 2, 2, 5, 4)
	b := addRect(doc, 12, 2, 5, 4)
	c := addRect(doc, 2, 20, 5, 4)
	ab := addVerbatim(doc, a, b, model.Point{X: 8, Y: 3}, model.Point{X: 10, Y: 3})
	ac := addVerbatim(doc, a, c, model.Point{X: 4, Y: 12})

	st := NewSelectTool()
	st.Activate(doc)

	// Lasso a and b; c sits below the marquee and stays unselected.
	lassoSelect(st, doc, 0, 0, 20, 8)
	if ids := st.SelectedIDs(); len(ids) != 2 {
		t.Fatalf("lasso selected %v, want 2 shapes", ids)
	}

	// Drag the already-selected a by (+3,+2).
	st.HandleMouse(MouseEvent{Type: MousePress, X: 4, Y: 4, Button: 0}, doc)
	st.HandleMouse(MouseEvent{Type: MouseMove, X: 7, Y: 6}, doc)
	st.HandleMouse(MouseEvent{Type: MouseRelease, X: 7, Y: 6}, doc)

	if got := doc.GetShape(a.ID); got.X != 5 || got.Y != 4 {
		t.Errorf("a at (%d,%d), want (5,4)", got.X, got.Y)
	}
	if got := doc.GetShape(b.ID); got.X != 15 || got.Y != 4 {
		t.Errorf("b at (%d,%d), want (15,4)", got.X, got.Y)
	}
	if got := doc.GetConnector(ab.ID).Waypoints; len(got) != 2 ||
		got[0] != (model.Point{X: 11, Y: 5}) || got[1] != (model.Point{X: 13, Y: 5}) {
		t.Errorf("ab waypoints = %+v, want [(11,5) (13,5)] (translated with the selection)", got)
	}
	// Only a moved of ac's endpoints: its waypoints stay where they are and
	// its route re-anchors on a's new border.
	if got := doc.GetConnector(ac.ID).Waypoints; len(got) != 1 || got[0] != (model.Point{X: 4, Y: 12}) {
		t.Errorf("ac waypoints = %+v, want unchanged [(4,12)]", got)
	}
}

// TestMoveSelectionGroupedConnectorsTranslateOnce verifies the group-dedupe
// interaction: when every member of a group is selected and the group is
// dragged, each shape moves exactly once (MoveShape's group walk must not be
// doubled) and each connector between group members is translated exactly
// once — not once per selected member.
func TestMoveSelectionGroupedConnectorsTranslateOnce(t *testing.T) {
	doc := model.NewDocument()
	a := addRect(doc, 2, 2, 5, 4)
	b := addRect(doc, 12, 2, 5, 4)
	ab := addVerbatim(doc, a, b, model.Point{X: 8, Y: 3}, model.Point{X: 10, Y: 3})
	doc.GroupShapes([]string{a.ID, b.ID})

	st := NewSelectTool()
	st.Activate(doc)

	// Lasso selects both members of the group.
	lassoSelect(st, doc, 0, 0, 20, 8)
	if ids := st.SelectedIDs(); len(ids) != 2 {
		t.Fatalf("lasso selected %v, want both group members", ids)
	}

	// Drag a by (+3,0).
	st.HandleMouse(MouseEvent{Type: MousePress, X: 4, Y: 4, Button: 0}, doc)
	st.HandleMouse(MouseEvent{Type: MouseMove, X: 7, Y: 4}, doc)
	st.HandleMouse(MouseEvent{Type: MouseRelease, X: 7, Y: 4}, doc)

	if got := doc.GetShape(a.ID); got.X != 5 {
		t.Errorf("a at x=%d, want 5 (moved once, not twice)", got.X)
	}
	if got := doc.GetShape(b.ID); got.X != 15 {
		t.Errorf("b at x=%d, want 15 (moved once, not twice)", got.X)
	}
	if got := doc.GetConnector(ab.ID).Waypoints; len(got) != 2 ||
		got[0] != (model.Point{X: 11, Y: 3}) || got[1] != (model.Point{X: 13, Y: 3}) {
		t.Errorf("ab waypoints = %+v, want [(11,3) (13,3)] (translated once)", got)
	}
}

// TestNudgeMovesConnectorWaypoints verifies the keyboard path shares the fix:
// arrow-key nudges of a multi-selection translate the attached connectors'
// waypoints too.
func TestNudgeMovesConnectorWaypoints(t *testing.T) {
	doc := model.NewDocument()
	a := addRect(doc, 2, 2, 5, 4)
	b := addRect(doc, 12, 2, 5, 4)
	ab := addVerbatim(doc, a, b, model.Point{X: 8, Y: 3})

	st := NewSelectTool()
	st.Activate(doc)
	lassoSelect(st, doc, 0, 0, 20, 8)

	st.HandleKey("right", doc)

	if got := doc.GetShape(a.ID); got.X != 3 {
		t.Errorf("a at x=%d, want 3", got.X)
	}
	if got := doc.GetShape(b.ID); got.X != 13 {
		t.Errorf("b at x=%d, want 13", got.X)
	}
	if got := doc.GetConnector(ab.ID).Waypoints; len(got) != 1 || got[0] != (model.Point{X: 9, Y: 3}) {
		t.Errorf("ab waypoints = %+v, want [(9,3)] (nudged with the selection)", got)
	}
}

// TestMoveSelectionDirectlySelectedConnectorMoves verifies a connector
// selected DIRECTLY (a click on its bare line, not covered by a lasso) still
// moves with the selection: after Shift+clicking its two endpoint shapes into
// the selection, dragging a selected shape moves the shapes AND translates the
// connector's waypoints exactly once, by the same delta.
func TestMoveSelectionDirectlySelectedConnectorMoves(t *testing.T) {
	doc := model.NewDocument()
	a := addRect(doc, 2, 2, 5, 4)
	b := addRect(doc, 35, 2, 5, 4)
	// A long straight run between the shapes so the press point below is far
	// from every waypoint and endpoint (a click there selects the connector
	// without starting a waypoint or endpoint drag).
	ab := addVerbatim(doc, a, b, model.Point{X: 8, Y: 3}, model.Point{X: 30, Y: 3})

	st := NewSelectTool()
	st.Activate(doc)

	// Click the connector's bare line: it becomes the selection on its own.
	st.HandleMouse(MouseEvent{Type: MousePress, X: 19, Y: 3, Button: 0}, doc)
	st.HandleMouse(MouseEvent{Type: MouseRelease, X: 19, Y: 3, Button: 0}, doc)
	if st.SelectedConnectorID() != ab.ID {
		t.Fatalf("selected connector = %q, want %q", st.SelectedConnectorID(), ab.ID)
	}
	if st.IsConnectorDragging() {
		t.Fatal("a single click on the bare line must not start a drag")
	}

	// Shift+click both endpoint shapes into the selection; the directly
	// selected connector stays selected alongside them.
	st.HandleMouse(MouseEvent{Type: MousePress, X: 3, Y: 4, Button: 0, Shift: true}, doc)
	st.HandleMouse(MouseEvent{Type: MousePress, X: 37, Y: 3, Button: 0, Shift: true}, doc)
	if ids := st.SelectedIDs(); len(ids) != 2 {
		t.Fatalf("selected shapes = %v, want both endpoints", ids)
	}

	// Drag the already-selected a by (+3,+2).
	st.HandleMouse(MouseEvent{Type: MousePress, X: 3, Y: 4, Button: 0}, doc)
	st.HandleMouse(MouseEvent{Type: MouseMove, X: 6, Y: 6}, doc)
	st.HandleMouse(MouseEvent{Type: MouseRelease, X: 6, Y: 6}, doc)

	if got := doc.GetShape(a.ID); got.X != 5 || got.Y != 4 {
		t.Errorf("a at (%d,%d), want (5,4)", got.X, got.Y)
	}
	if got := doc.GetShape(b.ID); got.X != 38 || got.Y != 4 {
		t.Errorf("b at (%d,%d), want (38,4)", got.X, got.Y)
	}
	if got := doc.GetConnector(ab.ID).Waypoints; len(got) != 2 ||
		got[0] != (model.Point{X: 11, Y: 5}) || got[1] != (model.Point{X: 33, Y: 5}) {
		t.Errorf("directly selected connector waypoints = %+v, want [(11,5) (33,5)] (translated once)", got)
	}
}
