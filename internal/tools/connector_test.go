package tools

import (
	"testing"

	"github.com/juan/tdraw/internal/connector"
	"github.com/juan/tdraw/internal/model"
)

// twoBoxes builds a document with a 5x3 box at (0,0) and one at (10,0) and
// returns them along with the document.
func twoBoxes(t *testing.T) (*model.Document, *model.Shape, *model.Shape) {
	t.Helper()
	doc := model.NewDocument()
	a := model.NewShape(model.ShapeRect, 0, 0, 5, 3)
	b := model.NewShape(model.ShapeRect, 10, 0, 5, 3)
	doc.AddShape(a)
	doc.AddShape(b)
	return doc, doc.GetShape(a.ID), doc.GetShape(b.ID)
}

func TestConnectorToolIdentity(t *testing.T) {
	ct := NewConnectorTool()
	if ct.Name() != "Connector" {
		t.Errorf("Name() = %q", ct.Name())
	}
	if ct.Key() != "c" {
		t.Errorf("Key() = %q, want \"c\"", ct.Key())
	}
	if ct.CursorShape() == 0 {
		t.Error("CursorShape() should not be zero")
	}
	if ct.Style() != model.ConnectorSolid {
		t.Errorf("default style = %s, want solid", ct.Style())
	}
	if ct.Router() != model.RouterOrthogonal {
		t.Errorf("default router = %s, want orthogonal", ct.Router())
	}
	if start, end := ct.Arrows(); !end || start {
		t.Errorf("default arrows = (start:%v end:%v), want (false,true)", start, end)
	}
	var _ Tool = ct
}

func TestConnectorToolCreatesConnector(t *testing.T) {
	doc, a, b := twoBoxes(t)
	ct := NewConnectorTool()
	ct.Activate(doc)

	// Press on the right edge of A and release on the left edge of B.
	ct.HandleMouse(press(5, 1), doc)
	if !ct.IsDrawing() {
		t.Fatal("tool should be drawing after pressing a connection point")
	}
	ct.HandleMouse(move(8, 1), doc)
	if ct.PreviewPath(doc) == nil {
		t.Fatal("Preview should be non-nil during a drag")
	}
	if len(doc.Connectors) != 0 {
		t.Fatalf("connector added before release: %d", len(doc.Connectors))
	}

	ct.HandleMouse(release(10, 1), doc)
	if ct.IsDrawing() {
		t.Error("tool should not be drawing after release")
	}
	if len(doc.Connectors) != 1 {
		t.Fatalf("got %d connectors, want 1", len(doc.Connectors))
	}
	c := &doc.Connectors[0]
	if c.FromShape != a.ID || c.ToShape != b.ID {
		t.Errorf("connector endpoints = (%q,%q), want (%q,%q)", c.FromShape, c.ToShape, a.ID, b.ID)
	}
	if c.FromPoint != 1 || c.ToPoint != 3 {
		t.Errorf("connection points = (%d,%d), want (1,3) (right, left)", c.FromPoint, c.ToPoint)
	}
	if !c.ArrowEnd {
		t.Error("new connectors should carry an end arrow")
	}
	if c.ID == "" {
		t.Error("connector has no ID")
	}
	if !doc.Dirty {
		t.Error("document should be dirty after adding a connector")
	}
	if doc.GetConnector(c.ID) == nil {
		t.Error("document does not find the connector it was given")
	}
}

func TestConnectorToolStoresReferencesNotCoordinates(t *testing.T) {
	doc, a, b := twoBoxes(t)
	ct := NewConnectorTool()
	ct.Activate(doc)

	ct.HandleMouse(press(5, 1), doc)
	ct.HandleMouse(release(10, 1), doc)
	if len(doc.Connectors) != 1 {
		t.Fatalf("got %d connectors, want 1", len(doc.Connectors))
	}

	// Moving a shape must leave the connector's references alone: the route is
	// recomputed from the shapes at draw time.
	doc.MoveShape(b.ID, 7, 4)
	c := doc.GetConnector(doc.Connectors[0].ID)
	if c.ToShape != b.ID || c.ToPoint != 3 {
		t.Errorf("moving the target rewired the connector to (%q,%d)", c.ToShape, c.ToPoint)
	}
	if x, y := b.ConnectionPointWorldPos(3); x != 17 || y != 5 {
		t.Errorf("target connection point = (%d,%d), want (17,5)", x, y)
	}

	// The same holds for the source.
	doc.MoveShape(a.ID, -3, 0)
	if c.FromShape != a.ID || c.FromPoint != 1 {
		t.Errorf("moving the source rewired the connector to (%q,%d)", c.FromShape, c.FromPoint)
	}
}

func TestConnectorToolClickOnShapeBodySnapsToNearestPoint(t *testing.T) {
	doc := model.NewDocument()
	// A large box: a click in the middle is farther than the snap radius from
	// every connection point, so the fallback to the closest point applies.
	big := model.NewShape(model.ShapeRect, 0, 0, 11, 7)
	other := model.NewShape(model.ShapeRect, 20, 0, 5, 3)
	doc.AddShape(big)
	doc.AddShape(other)

	ct := NewConnectorTool()
	ct.Activate(doc)

	ct.HandleMouse(press(5, 3), doc)
	if !ct.IsDrawing() {
		t.Fatal("pressing a shape body should start a connector")
	}
	ct.HandleMouse(release(20, 1), doc)

	if len(doc.Connectors) != 1 {
		t.Fatalf("got %d connectors, want 1", len(doc.Connectors))
	}
	c := &doc.Connectors[0]
	if c.FromShape != big.ID || c.ToShape != other.ID {
		t.Errorf("connector endpoints = (%q,%q)", c.FromShape, c.ToShape)
	}
	// The top connection point of the big box is the closest one to (5,3).
	if c.FromPoint != 0 {
		t.Errorf("snapped to point %d, want 0 (top)", c.FromPoint)
	}
}

func TestConnectorToolReleaseOnEmptySpaceCancels(t *testing.T) {
	doc, _, _ := twoBoxes(t)
	ct := NewConnectorTool()
	ct.Activate(doc)

	ct.HandleMouse(press(5, 1), doc)
	ct.HandleMouse(release(30, 30), doc)

	if len(doc.Connectors) != 0 {
		t.Fatalf("got %d connectors, want 0", len(doc.Connectors))
	}
	if ct.IsDrawing() {
		t.Error("the drag should have been cancelled")
	}
	if ct.LastError() == "" {
		t.Error("releasing on empty space should report why nothing was created")
	}
}

func TestConnectorToolPressOnEmptySpaceStartsNothing(t *testing.T) {
	doc, _, _ := twoBoxes(t)
	ct := NewConnectorTool()
	ct.Activate(doc)

	ct.HandleMouse(press(7, 20), doc)
	if ct.IsDrawing() {
		t.Error("pressing empty space should not start a connector")
	}
	ct.HandleMouse(release(10, 1), doc)
	if len(doc.Connectors) != 0 {
		t.Errorf("got %d connectors, want 0", len(doc.Connectors))
	}
}

func TestConnectorToolSamePointTwiceIsRejected(t *testing.T) {
	doc, _, _ := twoBoxes(t)
	ct := NewConnectorTool()
	ct.Activate(doc)

	ct.HandleMouse(press(5, 1), doc)
	ct.HandleMouse(release(5, 1), doc)
	if len(doc.Connectors) != 0 {
		t.Errorf("got %d connectors, want 0", len(doc.Connectors))
	}
	if ct.LastError() == "" {
		t.Error("connecting a point to itself should report an error")
	}
}

func TestConnectorToolPreviewPathFollowsCursor(t *testing.T) {
	doc, a, _ := twoBoxes(t)
	ct := NewConnectorTool()
	ct.Activate(doc)

	if ct.PreviewPath(doc) != nil {
		t.Error("Preview should be nil before a press")
	}
	ct.HandleMouse(press(5, 1), doc)
	ct.HandleMouse(move(8, 1), doc)
	path := ct.PreviewPath(doc)
	if len(path) < 2 {
		t.Fatalf("preview path = %v, want at least 2 points", path)
	}
	if path[0].X != 5 || path[0].Y != 1 {
		t.Errorf("preview starts at %v, want the source connection point (5,1)", path[0])
	}
	if last := path[len(path)-1]; last.X != 8 || last.Y != 1 {
		t.Errorf("preview ends at %v, want the cursor (8,1)", last)
	}
	// The first step leaves along the right-hand connection point.
	if path[1].X != 6 || path[1].Y != 1 {
		t.Errorf("preview leaves the source at %v, want (6,1)", path[1])
	}
	if _ = a; a == nil {
		t.Fatal("shape missing")
	}
}

func TestConnectorToolAvoidsShapesInPreview(t *testing.T) {
	doc := model.NewDocument()
	a := model.NewShape(model.ShapeRect, 0, 0, 5, 3)
	blocker := model.NewShape(model.ShapeRect, 6, 0, 3, 5)
	b := model.NewShape(model.ShapeRect, 12, 0, 5, 3)
	doc.AddShape(a)
	doc.AddShape(blocker)
	doc.AddShape(b)

	ct := NewConnectorTool()
	ct.Activate(doc)
	ct.HandleMouse(press(5, 1), doc)
	ct.HandleMouse(move(12, 1), doc)

	path := ct.PreviewPath(doc)
	if len(path) < 2 {
		t.Fatalf("preview path = %v", path)
	}
	// The blocker sits directly between the two boxes, so the preview has to go
	// around it rather than straight through.
	if len(expandPath(path)) <= 8 {
		t.Errorf("preview %v does not appear to detour around the blocker", path)
	}
	for _, p := range expandPath(path) {
		if blocker.ContainsPoint(p.X, p.Y) {
			t.Errorf("preview cell %v is inside the blocker %v", p, blocker)
		}
	}
}

// expandPath walks a route into the cells it covers.
func expandPath(path []connector.Pt) []connector.Pt {
	if len(path) == 0 {
		return nil
	}
	out := []connector.Pt{path[0]}
	for i := 0; i+1 < len(path); i++ {
		a, b := path[i], path[i+1]
		sdx, sdy := signOf(b.X-a.X), signOf(b.Y-a.Y)
		steps := maxInt(absOf(b.X-a.X), absOf(b.Y-a.Y))
		for step := 1; step <= steps; step++ {
			out = append(out, connector.Pt{X: X: a.X + sdx*step, Y: Y: a.Y + sdy*step})
		}
	}
	return out
}

func signOf(v int) int {
	switch {
	case v > 0:
		return 1
	case v < 0:
		return -1
	default:
		return 0
	}
}

func absOf(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func TestConnectorToolKeys(t *testing.T) {
	doc, _, _ := twoBoxes(t)
	ct := NewConnectorTool()
	ct.Activate(doc)

	if got := ct.CycleStyle(); got != model.ConnectorDashed {
		t.Errorf("style = %s, want dashed", got)
	}
	if got := ct.CycleStyle(); got != model.ConnectorDotted {
		t.Errorf("style = %s, want dotted", got)
	}
	if got := ct.CycleStyle(); got != model.ConnectorSolid {
		t.Errorf("style = %s, want solid (wrap around)", got)
	}
	if got := ct.CycleRouter(); got != model.RouterStaircase {
		t.Errorf("router = %s, want staircase", got)
	}
	if got := ct.CycleRouter(); got != model.RouterOrthogonal {
		t.Errorf("router = %s, want orthogonal (wrap around)", got)
	}

	ct.HandleKey("a", doc)
	if _, end := ct.Arrows(); end {
		t.Error("'a' should remove the end arrow")
	}
	ct.HandleKey("a", doc)
	if _, end := ct.Arrows(); !end {
		t.Error("'a' twice should restore the end arrow")
	}

	ct.HandleMouse(press(5, 1), doc)
	if ct.HandleKey("escape", doc) != nil {
		t.Error("HandleKey should return nil to stay on the tool")
	}
	if ct.IsDrawing() {
		t.Error("escape should cancel the drag")
	}
	ct.HandleMouse(release(10, 1), doc)
	if len(doc.Connectors) != 0 {
		t.Errorf("cancelled drag created %d connectors", len(doc.Connectors))
	}
}

func TestConnectorToolHonoursStyleSettings(t *testing.T) {
	doc, _, _ := twoBoxes(t)
	ct := NewConnectorTool()
	ct.Activate(doc)
	ct.SetStyle(model.ConnectorDashed)
	ct.SetRouter(model.RouterStaircase)
	ct.SetArrows(true, false)

	ct.HandleMouse(press(5, 1), doc)
	ct.HandleMouse(release(10, 1), doc)
	if len(doc.Connectors) != 1 {
		t.Fatalf("got %d connectors, want 1", len(doc.Connectors))
	}
	c := &doc.Connectors[0]
	if c.Style != model.ConnectorDashed {
		t.Errorf("style = %s, want dashed", c.Style)
	}
	if c.Router != model.RouterStaircase {
		t.Errorf("router = %s, want staircase", c.Router)
	}
	if !c.ArrowStart || c.ArrowEnd {
		t.Errorf("arrows = (start:%v end:%v), want (true,false)", c.ArrowStart, c.ArrowEnd)
	}
}

func TestConnectorToolIgnoresOtherButtons(t *testing.T) {
	doc, _, _ := twoBoxes(t)
	ct := NewConnectorTool()
	ct.Activate(doc)

	ct.HandleMouse(MouseEvent{Type: MousePress, X: 5, Y: 1, Button: 2}, doc)
	if ct.IsDrawing() {
		t.Error("the right button should not start a connector")
	}
	ct.HandleMouse(MouseEvent{Type: MouseRelease, X: 10, Y: 1, Button: 2}, doc)
	if len(doc.Connectors) != 0 {
		t.Errorf("got %d connectors, want 0", len(doc.Connectors))
	}
}

func TestConnectorToolTakeCreated(t *testing.T) {
	doc, _, _ := twoBoxes(t)
	ct := NewConnectorTool()
	ct.Activate(doc)

	if ct.TakeCreated() != nil {
		t.Error("TakeCreated should be nil before any drag")
	}
	ct.HandleMouse(press(5, 1), doc)
	ct.HandleMouse(release(10, 1), doc)

	c := ct.TakeCreated()
	if c == nil {
		t.Fatal("TakeCreated should return the created connector")
	}
	if doc.GetConnector(c.ID) == nil {
		t.Error("the created connector should be in the document")
	}
	if ct.TakeCreated() != nil {
		t.Error("TakeCreated should clear the created connector")
	}
}

func TestConnectorToolTracksHover(t *testing.T) {
	doc, a, _ := twoBoxes(t)
	ct := NewConnectorTool()
	ct.Activate(doc)

	if _, _, ok := ct.Hover(); ok {
		t.Error("nothing should be hovered before any mouse event")
	}
	ct.HandleMouse(move(5, 1), doc)
	id, idx, ok := ct.Hover()
	if !ok {
		t.Fatal("the connection point at (5,1) should be hovered")
	}
	if id != a.ID || idx != 1 {
		t.Errorf("hover = (%q,%d), want (%q,1)", id, idx, a.ID)
	}

	ct.HandleMouse(move(7, 20), doc)
	if _, _, ok := ct.Hover(); ok {
		t.Error("nothing should be hovered over empty space")
	}
}

func TestConnectorToolPreviewIgnoresHiddenShapes(t *testing.T) {
	doc := model.NewDocument()
	a := model.NewShape(model.ShapeRect, 0, 0, 5, 3)
	b := model.NewShape(model.ShapeRect, 10, 0, 5, 3)
	b.Hidden = true
	doc.AddShape(a)
	doc.AddShape(b)

	ct := NewConnectorTool()
	ct.Activate(doc)
	ct.HandleMouse(press(5, 1), doc)
	if !ct.IsDrawing() {
		t.Fatal("a visible shape should still be connectable")
	}
	ct.HandleMouse(release(10, 1), doc)
	if len(doc.Connectors) != 0 {
		t.Errorf("got %d connectors, want 0 (a hidden shape has no visible points)", len(doc.Connectors))
	}
}

func TestConnectorToolDeactivateResets(t *testing.T) {
	doc, _, _ := twoBoxes(t)
	ct := NewConnectorTool()
	ct.Activate(doc)

	ct.HandleMouse(press(5, 1), doc)
	ct.Deactivate(doc)
	if ct.IsDrawing() {
		t.Error("Deactivate should cancel the drag")
	}
	ct.HandleMouse(release(10, 1), doc)
	if len(doc.Connectors) != 0 {
		t.Errorf("drag survived Deactivate: %d connectors", len(doc.Connectors))
	}
}

func TestConnectorToolHandlesNilDocument(t *testing.T) {
	ct := NewConnectorTool()
	ct.Activate(nil)
	ct.HandleMouse(press(0, 0), nil)
	ct.HandleMouse(release(4, 4), nil) // must not panic
	if ct.IsDrawing() {
		t.Error("release should end the drag even without a document")
	}
	if ct.PreviewPath(nil) != nil {
		t.Error("PreviewPath should be nil without a document")
	}
	ct.HandleKey("escape", nil)
}

func TestConnectorToolWithToolManager(t *testing.T) {
	doc, _, _ := twoBoxes(t)
	ct := NewConnectorTool()
	tm := NewToolManager(NewSelectTool(), NewRectTool(), ct)

	tm.SetActive("c", doc)
	if tm.Active().Key() != "c" {
		t.Fatalf("active tool = %v", tm.Active())
	}
	tm.Active().HandleMouse(press(5, 1), doc)
	tm.Active().HandleMouse(release(10, 1), doc)
	if len(doc.Connectors) != 1 {
		t.Errorf("got %d connectors, want 1", len(doc.Connectors))
	}

	tm.SetActive("v", doc)
	if tm.Active().Key() != "v" {
		t.Fatalf("active tool = %v", tm.Active())
	}
}

func TestNearestConnectionPointPrefersNearestShape(t *testing.T) {
	doc, a, b := twoBoxes(t)
	// (7,1) is two cells from A's right point and three from B's left point.
	id, idx, ok := nearestConnectionPoint(doc, 7, 1)
	if !ok {
		t.Fatal("expected a connection point within the snap radius")
	}
	if id != a.ID || idx != 1 {
		t.Errorf("nearest = (%q,%d), want (%q,1)", id, idx, a.ID)
	}
	if b == nil {
		t.Fatal("shape missing")
	}
	if _, _, ok := nearestConnectionPoint(doc, 50, 50); ok {
		t.Error("nothing should be within reach of (50,50)")
	}
	if _, _, ok := nearestConnectionPoint(nil, 0, 0); ok {
		t.Error("a nil document has no connection points")
	}
}

func TestConnectorToolConnectsToSelf(t *testing.T) {
	doc, a, _ := twoBoxes(t)
	ct := NewConnectorTool()
	ct.Activate(doc)

	ct.HandleMouse(press(5, 1), doc)
	ct.HandleMouse(release(0, 1), doc)
	if len(doc.Connectors) != 1 {
		t.Fatalf("got %d connectors, want 1", len(doc.Connectors))
	}
	c := &doc.Connectors[0]
	if c.FromShape != a.ID || c.ToShape != a.ID {
		t.Errorf("self connector endpoints = (%q,%q), want (%q,%q)", c.FromShape, c.ToShape, a.ID, a.ID)
	}
}
