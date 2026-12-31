package tools

import (
	"testing"

	"github.com/juan/tdraw/internal/connector"
	"github.com/juan/tdraw/internal/model"
	"github.com/juan/tdraw/internal/render"
)

// hasJumpLeg reports whether any consecutive pair of a route's points is a
// jump — a step that is neither axis-aligned nor a 45-degree diagonal. A jump
// leg renders as its two endpoints only, breaking the line in mid-air; the
// assertions here reuse the legSheared check the lasso-attachment regression
// test makes on every connector after a move.
func hasJumpLeg(path []connector.Pt) bool {
	for i := 0; i+1 < len(path); i++ {
		dx := path[i+1].X - path[i].X
		dy := path[i+1].Y - path[i].Y
		if dx != 0 && dy != 0 {
			ax, ay := dx, dy
			if ax < 0 {
				ax = -ax
			}
			if ay < 0 {
				ay = -ay
			}
			if ax != ay {
				return true
			}
		}
	}
	return false
}

// pathReachesPorts reports whether the route's first and last cells land on
// the connector's two connection points.
func pathReachesPorts(doc *model.Document, c *model.Connector, path []connector.Pt) bool {
	if len(path) < 2 {
		return false
	}
	fs, ts := doc.GetShape(c.FromShape), doc.GetShape(c.ToShape)
	if fs == nil || ts == nil {
		return false
	}
	fx, fy := fs.ConnectionPointWorldPos(c.FromPoint)
	tx, ty := ts.ConnectionPointWorldPos(c.ToPoint)
	return path[0].X == fx && path[0].Y == fy &&
		path[len(path)-1].X == tx && path[len(path)-1].Y == ty
}

// cornerDragDoc builds a document with two offset rectangles and a connector
// between their facing sides, with the connector selected. The route is an L
// with a single computed bend, so the connector has corners to grab.
func cornerDragDoc(t *testing.T) (*model.Document, *SelectTool, *model.Connector) {
	t.Helper()
	doc := model.NewDocument()
	st := NewSelectTool()
	st.Activate(doc)
	a := addRect(doc, 2, 2, 5, 4)
	b := addRect(doc, 14, 8, 5, 4)
	doc.AddConnector(model.NewConnector(a.ID, 1, b.ID, 3))
	// AddConnector stores a copy: hand back the document's own connector.
	c := doc.GetConnector(doc.Connectors[len(doc.Connectors)-1].ID)
	st.SetSelectedConnector(c.ID)
	return doc, st, c
}

// TestCornerDragMovesStoredWaypointCorner covers dragging a corner that IS a
// stored waypoint (the verbatim / mermaid-imported case): the waypoint moves
// to the drag position, the connector stays Verbatim, and the route — repaired
// through the shear re-anchor when the moved corner shears a leg — still
// lands on both ports with no jump leg.
func TestCornerDragMovesStoredWaypointCorner(t *testing.T) {
	doc, st, c := cornerDragDoc(t)
	c.Verbatim = true
	c.Waypoints = []model.Point{{X: 10, Y: 4}, {X: 10, Y: 10}}

	// The drawn route turns at both stored waypoints.
	path := render.ConnectorPath(c, doc)
	if corners := render.ConnectorCorners(path); len(corners) != 2 ||
		corners[0] != (connector.Pt{X: 10, Y: 4}) || corners[1] != (connector.Pt{X: 10, Y: 10}) {
		t.Fatalf("route corners = %v, want [(10,4) (10,10)]", corners)
	}

	// Press the first corner and drag it to (12,7).
	st.HandleMouse(press(10, 4), doc)
	if !st.IsConnectorDragging() {
		t.Fatal("press on a corner of the selected connector should start a drag")
	}
	st.HandleMouse(move(12, 7), doc)
	st.HandleMouse(release(12, 7), doc)

	if len(c.Waypoints) != 2 || c.Waypoints[0] != (model.Point{X: 12, Y: 7}) ||
		c.Waypoints[1] != (model.Point{X: 10, Y: 10}) {
		t.Errorf("waypoints = %+v, want [(12,7) (10,10)] (the dragged corner moved)", c.Waypoints)
	}
	if !c.Verbatim {
		t.Error("dragging a corner of a verbatim connector must keep it verbatim")
	}

	// The moved corner shears the legs beside it; the route must re-anchor
	// through the waypoints instead of drawing broken jump legs.
	path = render.ConnectorPath(c, doc)
	if !pathReachesPorts(doc, c, path) {
		t.Errorf("route %v no longer lands on both connection points", path)
	}
	if hasJumpLeg(path) {
		t.Errorf("route %v has a jump leg after the corner moved", path)
	}
}

// TestCornerDragCapturesComputedBend covers dragging a corner of an
// AUTO-ROUTED connector: the bend is not a stored waypoint, so the drag
// captures it into the waypoint list (Verbatim stays false, the route is
// recomputed through the captured bend on every render and load). Dragging at
// the drop position keeps the route's shape; dragging elsewhere re-anchors the
// route through the new corner position.
func TestCornerDragCapturesComputedBend(t *testing.T) {
	// Capture at the drop position: the route keeps its shape.
	doc, st, c := cornerDragDoc(t)
	path0 := render.ConnectorPath(c, doc)
	corners := render.ConnectorCorners(path0)
	if len(corners) == 0 {
		t.Fatal("the auto-routed connector has no corners — the test proves nothing")
	}
	target := corners[0]
	st.HandleMouse(press(target.X, target.Y), doc)
	st.HandleMouse(move(target.X, target.Y), doc)
	st.HandleMouse(release(target.X, target.Y), doc)

	if len(c.Waypoints) != 1 || c.Waypoints[0] != (model.Point{X: target.X, Y: target.Y}) {
		t.Fatalf("waypoints = %+v, want the captured bend (%d,%d)", c.Waypoints, target.X, target.Y)
	}
	if c.Verbatim {
		t.Error("capturing a computed bend must leave Verbatim false")
	}
	path1 := render.ConnectorPath(c, doc)
	if !pathReachesPorts(doc, c, path1) {
		t.Errorf("route %v no longer lands on both connection points", path1)
	}
	if hasJumpLeg(path1) {
		t.Errorf("route %v has a jump leg after the capture", path1)
	}
	// The route's SHAPE is unchanged: the same cells are drawn. The captured
	// bend may re-anchor the legs with extra collinear points, so the drawn
	// cells — not the raw point list — are what must match.
	r := render.NewRenderer()
	buf0 := render.NewCellBuffer(40, 24)
	r.RenderConnectorPath(buf0, path0, c.Style, c.ArrowStart, c.ArrowEnd, "")
	buf1 := render.NewCellBuffer(40, 24)
	r.RenderConnectorPath(buf1, path1, c.Style, c.ArrowStart, c.ArrowEnd, "")
	if buf0.ToText() != buf1.ToText() {
		t.Errorf("the route changed shape after a capture at the drop position:\nbefore:\n%s\nafter:\n%s",
			buf0.ToText(), buf1.ToText())
	}
	// The captured bend is still a corner of the route.
	stillACorner := false
	for _, p := range render.ConnectorCorners(path1) {
		if p == target {
			stillACorner = true
		}
	}
	if !stillACorner {
		t.Errorf("the captured bend (%d,%d) is no longer a corner of route %v", target.X, target.Y, path1)
	}

	// Dragging elsewhere re-anchors the route through the new position.
	doc, st, c = cornerDragDoc(t)
	path0 = render.ConnectorPath(c, doc)
	corners = render.ConnectorCorners(path0)
	target = corners[0]
	drop := connector.Pt{X: target.X + 3, Y: target.Y + 2}
	st.HandleMouse(press(target.X, target.Y), doc)
	st.HandleMouse(move(drop.X, drop.Y), doc)
	st.HandleMouse(release(drop.X, drop.Y), doc)

	if len(c.Waypoints) != 1 || c.Waypoints[0] != (model.Point{X: drop.X, Y: drop.Y}) {
		t.Fatalf("waypoints = %+v, want the bend captured at the drop (%d,%d)", c.Waypoints, drop.X, drop.Y)
	}
	path1 = render.ConnectorPath(c, doc)
	if !pathReachesPorts(doc, c, path1) {
		t.Errorf("route %v no longer lands on both connection points", path1)
	}
	if hasJumpLeg(path1) {
		t.Errorf("route %v has a jump leg after the corner moved", path1)
	}
	onPath := false
	for _, p := range path1 {
		if p == drop {
			onPath = true
		}
	}
	if !onPath {
		t.Errorf("route %v does not pass through the dragged corner's new position (%d,%d)", path1, drop.X, drop.Y)
	}
}

// TestCornerGrabRequiresSelection covers the selection precondition: a press
// on a corner of an UNSELECTED connector only selects it — the bend is not
// captured and no drag starts.
func TestCornerGrabRequiresSelection(t *testing.T) {
	doc := model.NewDocument()
	st := NewSelectTool()
	st.Activate(doc)
	addRect(doc, 2, 2, 5, 4)
	addRect(doc, 14, 8, 5, 4)
	doc.AddConnector(model.NewConnector(doc.Shapes[0].ID, 1, doc.Shapes[1].ID, 3))
	c := doc.GetConnector(doc.Connectors[len(doc.Connectors)-1].ID)

	path := render.ConnectorPath(c, doc)
	corners := render.ConnectorCorners(path)
	if len(corners) == 0 {
		t.Fatal("the auto-routed connector has no corners — the test proves nothing")
	}
	target := corners[0]
	st.HandleMouse(press(target.X, target.Y), doc)
	st.HandleMouse(release(target.X, target.Y), doc)

	if st.SelectedConnectorID() != c.ID {
		t.Errorf("selected connector = %q, want %q", st.SelectedConnectorID(), c.ID)
	}
	if st.IsConnectorDragging() {
		t.Error("a press on an unselected connector's corner should not start a drag")
	}
	if len(c.Waypoints) != 0 {
		t.Errorf("waypoints = %+v, want none (the bend must not be captured before selection)", c.Waypoints)
	}
}
