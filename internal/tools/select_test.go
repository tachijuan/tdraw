package tools

import (
	"testing"

	"github.com/juan/tdraw/internal/model"
)

func addRect(doc *model.Document, x, y, w, h int) *model.Shape {
	s := model.NewShape(model.ShapeRect, x, y, w, h)
	doc.AddShape(s)
	return &doc.Shapes[len(doc.Shapes)-1]
}

func TestSelectToolIdentity(t *testing.T) {
	st := NewSelectTool()
	if st.Name() != "Select" {
		t.Errorf("Name() = %q", st.Name())
	}
	if st.Key() != "v" {
		t.Errorf("Key() = %q, want \"v\"", st.Key())
	}
	if st.CursorShape() == 0 {
		t.Error("CursorShape() should not be zero")
	}
	if st.SelectedID() != "" {
		t.Errorf("SelectedID() = %q, want empty", st.SelectedID())
	}
}

func TestSelectToolClickSelects(t *testing.T) {
	doc := model.NewDocument()
	st := NewSelectTool()
	st.Activate(doc)
	s := addRect(doc, 2, 2, 5, 4)

	st.HandleMouse(press(3, 3), doc)

	if st.SelectedID() != s.ID {
		t.Fatalf("selected %q, want %q", st.SelectedID(), s.ID)
	}
	if !st.IsDragging() {
		t.Error("press on a shape should start a drag")
	}
	if got := st.Selected(doc); got == nil || got.ID != s.ID {
		t.Errorf("Selected() = %v, want the clicked shape", got)
	}
}

func TestSelectToolClickEmptyDeselects(t *testing.T) {
	doc := model.NewDocument()
	st := NewSelectTool()
	st.Activate(doc)
	s := addRect(doc, 2, 2, 5, 4)
	st.SetSelected(s.ID)

	st.HandleMouse(press(20, 20), doc)

	if st.SelectedID() != "" {
		t.Errorf("selection should be cleared, got %q", st.SelectedID())
	}
	if st.IsDragging() {
		t.Error("clicking empty space should not start a drag")
	}
}

func TestSelectToolDragMovesShape(t *testing.T) {
	doc := model.NewDocument()
	st := NewSelectTool()
	st.Activate(doc)
	s := addRect(doc, 2, 2, 5, 4)

	st.HandleMouse(press(3, 3), doc)
	st.HandleMouse(move(5, 3), doc)
	st.HandleMouse(move(5, 6), doc)
	st.HandleMouse(release(5, 6), doc)

	got := doc.GetShape(s.ID)
	if got == nil {
		t.Fatal("shape disappeared")
	}
	if got.X != 4 || got.Y != 5 {
		t.Errorf("shape at (%d,%d), want (4,5)", got.X, got.Y)
	}
	if st.IsDragging() {
		t.Error("release should end the drag")
	}
	// The size must be untouched by a move.
	if got.Width != 5 || got.Height != 4 {
		t.Errorf("size changed to %dx%d", got.Width, got.Height)
	}
}

func TestSelectToolMoveWithoutPressIsIgnored(t *testing.T) {
	doc := model.NewDocument()
	st := NewSelectTool()
	st.Activate(doc)
	s := addRect(doc, 0, 0, 3, 3)

	st.HandleMouse(move(10, 10), doc)

	got := doc.GetShape(s.ID)
	if got.X != 0 || got.Y != 0 {
		t.Errorf("shape moved to (%d,%d) without a press", got.X, got.Y)
	}
}

func TestSelectToolMoveAfterReleaseIsIgnored(t *testing.T) {
	doc := model.NewDocument()
	st := NewSelectTool()
	st.Activate(doc)
	s := addRect(doc, 0, 0, 3, 3)

	st.HandleMouse(press(1, 1), doc)
	st.HandleMouse(release(1, 1), doc)
	st.HandleMouse(move(6, 6), doc)

	got := doc.GetShape(s.ID)
	if got.X != 0 || got.Y != 0 {
		t.Errorf("shape moved after release to (%d,%d)", got.X, got.Y)
	}
}

func TestSelectToolSelectsTopmostShape(t *testing.T) {
	doc := model.NewDocument()
	st := NewSelectTool()
	st.Activate(doc)

	low := addRect(doc, 0, 0, 6, 6)
	low.ZIndex = 1
	high := addRect(doc, 2, 2, 6, 6)
	high.ZIndex = 9

	st.HandleMouse(press(3, 3), doc)
	if st.SelectedID() != high.ID {
		t.Errorf("selected %q, want the higher ZIndex shape %q", st.SelectedID(), high.ID)
	}
}

func TestSelectToolIgnoresHiddenShapes(t *testing.T) {
	doc := model.NewDocument()
	st := NewSelectTool()
	st.Activate(doc)
	s := addRect(doc, 0, 0, 5, 5)
	s.Hidden = true

	st.HandleMouse(press(1, 1), doc)
	if st.SelectedID() != "" {
		t.Errorf("hidden shape selected: %q", st.SelectedID())
	}
}

func TestSelectToolDeleteRemovesShape(t *testing.T) {
	doc := model.NewDocument()
	st := NewSelectTool()
	st.Activate(doc)
	s := addRect(doc, 0, 0, 5, 5)

	st.HandleMouse(press(1, 1), doc)
	st.HandleKey("delete", doc)

	if len(doc.Shapes) != 0 {
		t.Fatalf("got %d shapes after delete, want 0", len(doc.Shapes))
	}
	if st.SelectedID() != "" {
		t.Errorf("selection should be cleared, got %q", st.SelectedID())
	}
	_ = s
}

func TestSelectToolBackspaceAlsoDeletes(t *testing.T) {
	doc := model.NewDocument()
	st := NewSelectTool()
	st.Activate(doc)
	addRect(doc, 0, 0, 5, 5)

	st.HandleMouse(press(1, 1), doc)
	st.HandleKey("backspace", doc)

	if len(doc.Shapes) != 0 {
		t.Errorf("got %d shapes, want 0", len(doc.Shapes))
	}
}

func TestSelectToolEscapeDeselects(t *testing.T) {
	doc := model.NewDocument()
	st := NewSelectTool()
	st.Activate(doc)
	s := addRect(doc, 0, 0, 5, 5)

	st.SetSelected(s.ID)
	st.HandleKey("escape", doc)

	if st.SelectedID() != "" {
		t.Errorf("escape should clear the selection, got %q", st.SelectedID())
	}
	if len(doc.Shapes) != 1 {
		t.Error("escape must not delete the shape")
	}
}

func TestSelectToolDeleteWithoutSelection(t *testing.T) {
	doc := model.NewDocument()
	st := NewSelectTool()
	st.Activate(doc)
	addRect(doc, 0, 0, 5, 5)

	st.HandleKey("delete", doc)
	if len(doc.Shapes) != 1 {
		t.Errorf("delete without a selection removed a shape: %d left", len(doc.Shapes))
	}
}

func TestSelectToolDoesNotMoveLockedShapes(t *testing.T) {
	doc := model.NewDocument()
	st := NewSelectTool()
	st.Activate(doc)
	s := addRect(doc, 2, 2, 5, 5)
	s.Locked = true

	st.HandleMouse(press(3, 3), doc)
	st.HandleMouse(move(8, 8), doc)

	got := doc.GetShape(s.ID)
	if got.X != 2 || got.Y != 2 {
		t.Errorf("locked shape moved to (%d,%d)", got.X, got.Y)
	}
}

func TestSelectToolMovesWholeGroup(t *testing.T) {
	doc := model.NewDocument()
	st := NewSelectTool()
	st.Activate(doc)

	a := addRect(doc, 0, 0, 3, 3)
	b := addRect(doc, 5, 0, 3, 3)
	doc.GroupShapes([]string{a.ID, b.ID})

	st.HandleMouse(press(1, 1), doc)
	st.HandleMouse(move(4, 2), doc)

	ga, gb := doc.GetShape(a.ID), doc.GetShape(b.ID)
	if ga.X != 3 || ga.Y != 1 {
		t.Errorf("A at (%d,%d), want (3,1)", ga.X, ga.Y)
	}
	if gb.X != 8 || gb.Y != 1 {
		t.Errorf("B at (%d,%d), want (8,1)", gb.X, gb.Y)
	}
}

func TestSelectToolHandlesNilDocument(t *testing.T) {
	st := NewSelectTool()
	st.Activate(nil)

	st.HandleMouse(press(1, 1), nil)
	st.HandleMouse(move(4, 4), nil)
	st.HandleMouse(release(4, 4), nil)
	st.HandleKey("delete", nil)

	if st.SelectedID() != "" {
		t.Errorf("selection = %q, want empty", st.SelectedID())
	}
	if st.Selected(nil) != nil {
		t.Error("Selected(nil) should be nil without a document")
	}
}

func TestSelectToolIgnoresOtherButtons(t *testing.T) {
	doc := model.NewDocument()
	st := NewSelectTool()
	st.Activate(doc)
	s := addRect(doc, 0, 0, 5, 5)

	st.HandleMouse(MouseEvent{Type: MousePress, X: 1, Y: 1, Button: 2}, doc)
	if st.SelectedID() != "" {
		t.Error("right button should not select")
	}
	if st.IsDragging() {
		t.Error("right button should not start a drag")
	}
	_ = s
}

func TestHitTest(t *testing.T) {
	doc := model.NewDocument()
	inside := addRect(doc, 5, 5, 4, 4)
	addRect(doc, 0, 0, 3, 3)

	if got := HitTest(doc, 6, 6); got == nil || got.ID != inside.ID {
		t.Errorf("HitTest(6,6) = %v, want the shape at (5,5)", got)
	}
	if got := HitTest(doc, 4, 4); got != nil {
		t.Errorf("HitTest(4,4) = %v, want nil (edges are exclusive)", got)
	}
	if got := HitTest(doc, 9, 9); got != nil {
		t.Errorf("HitTest(9,9) = %v, want nil (past the bottom-right edge)", got)
	}
	if got := HitTest(doc, 5, 5); got == nil || got.ID != inside.ID {
		t.Errorf("HitTest(5,5) = %v, want the top-left cell of the shape", got)
	}
	if got := HitTest(nil, 0, 0); got != nil {
		t.Errorf("HitTest on nil doc = %v, want nil", got)
	}
}

func TestSelectToolWithToolManager(t *testing.T) {
	doc := model.NewDocument()
	s := addRect(doc, 1, 1, 5, 5)

	tm := NewToolManager(NewSelectTool(), NewRectTool())
	tm.SetActive("v", doc)

	st := tm.Active().(*SelectTool)
	st.HandleMouse(press(2, 2), doc)
	if st.SelectedID() != s.ID {
		t.Fatalf("selected %q, want %q", st.SelectedID(), s.ID)
	}

	tm.SetActive("r", doc)
	if tm.Active().Key() != "r" {
		t.Fatalf("tool switch failed")
	}
}

func TestSelectToolBorderShadowKeys(t *testing.T) {
	doc := model.NewDocument()
	st := NewSelectTool()
	st.Activate(doc)
	s := addRect(doc, 2, 2, 5, 4)
	st.SetSelected(s.ID)
	doc.Dirty = false

	// "b" cycles the border style of the selected shape.
	st.HandleKey("b", doc)
	if got := doc.GetShape(s.ID).BorderStyle; got == model.BorderSingle {
		t.Errorf("border style = %v after 'b', want it cycled away from the default", got)
	}
	if !doc.Dirty {
		t.Error("'b' should mark the document dirty")
	}

	// "h" toggles the shadow on and back off.
	st.HandleKey("h", doc)
	if !doc.GetShape(s.ID).Shadow {
		t.Error("'h' should turn the shadow on")
	}
	st.HandleKey("h", doc)
	if doc.GetShape(s.ID).Shadow {
		t.Error("'h' should turn the shadow back off")
	}

	// With no selection the keys are no-ops and must not panic.
	other := NewSelectTool()
	other.Activate(doc)
	other.HandleKey("b", doc)
	other.HandleKey("h", doc)
}

func TestSelectionBoundsCoversAllSelected(t *testing.T) {
	doc := model.NewDocument()
	st := NewSelectTool()
	st.Activate(doc)
	a := addRect(doc, 2, 3, 4, 4)  // (2,3)-(5,6)
	b := addRect(doc, 10, 1, 3, 2) // (10,1)-(12,2)
	st.SetSelected(a.ID)
	st.toggleSelected(b.ID)

	x0, y0, x1, y1, ok := st.SelectionBounds(doc)
	if !ok {
		t.Fatal("SelectionBounds reported no selection")
	}
	if x0 != 2 || y0 != 1 || x1 != 12 || y1 != 6 {
		t.Errorf("bounds = (%d,%d)-(%d,%d), want (2,1)-(12,6)", x0, y0, x1, y1)
	}

	// A single selection still reports its own bounds.
	st.SetSelected(b.ID)
	x0, y0, x1, y1, ok = st.SelectionBounds(doc)
	if !ok || x0 != 10 || y0 != 1 || x1 != 12 || y1 != 2 {
		t.Errorf("single bounds = (%d,%d)-(%d,%d) ok=%v, want (10,1)-(12,2)", x0, y0, x1, y1, ok)
	}

	// Clearing the selection drops the bounds.
	st.SetSelected("")
	if _, _, _, _, ok := st.SelectionBounds(doc); ok {
		t.Error("SelectionBounds should report false after the selection is cleared")
	}
}

func TestSelectionBoundsSkipsHiddenAndMissing(t *testing.T) {
	doc := model.NewDocument()
	st := NewSelectTool()
	st.Activate(doc)
	a := addRect(doc, 2, 2, 4, 4)
	b := addRect(doc, 20, 20, 4, 4)
	b.Hidden = true
	st.SetSelected(a.ID)
	st.toggleSelected(b.ID)
	// An ID that no longer exists in the document must not break the bounds.
	st.selectedIDs = append(st.selectedIDs, "gone")

	x0, y0, x1, y1, ok := st.SelectionBounds(doc)
	if !ok {
		t.Fatal("SelectionBounds reported no selection")
	}
	if x0 != 2 || y0 != 2 || x1 != 5 || y1 != 5 {
		t.Errorf("bounds = (%d,%d)-(%d,%d), want (2,2)-(5,5) (hidden shape excluded)", x0, y0, x1, y1)
	}
}

func TestSelectionBoundsNoDoc(t *testing.T) {
	st := NewSelectTool()
	doc := model.NewDocument()
	st.Activate(doc)
	a := addRect(doc, 1, 1, 2, 2)
	st.SetSelected(a.ID)
	// Without a document (and before any event set t.doc) there are no bounds.
	fresh := NewSelectTool()
	fresh.SetSelected(a.ID)
	if _, _, _, _, ok := fresh.SelectionBounds(nil); ok {
		t.Error("SelectionBounds(nil) with no stored doc should report false")
	}
}

// connectorDoc builds a document with two rectangles and a connector between
// their facing sides, and returns the tool with the connector selected. The
// routed line runs horizontally between the two shapes.
func connectorDoc(t *testing.T) (*model.Document, *SelectTool, *model.Connector) {
	t.Helper()
	doc := model.NewDocument()
	st := NewSelectTool()
	st.Activate(doc)
	a := addRect(doc, 2, 3, 8, 8)
	b := addRect(doc, 20, 3, 26, 8)
	a.EnsureDefaultConnections()
	b.EnsureDefaultConnections()
	c := model.NewConnector(a.ID, 1, b.ID, 3)
	doc.AddConnector(c)
	conn := doc.GetConnector(c.ID)
	st.SetSelectedConnector(conn.ID)
	return doc, st, conn
}

func TestSelectToolArrowCycleKey(t *testing.T) {
	doc, st, c := connectorDoc(t)
	// A fresh connector carries a single end arrow; 'a' must walk the whole
	// cycle end-only → start-only → both → none → end-only.
	if !c.ArrowEnd || c.ArrowStart {
		t.Fatalf("fresh connector arrows = (%v,%v), want end-only", c.ArrowStart, c.ArrowEnd)
	}
	want := [][2]bool{
		{true, false},  // start-only
		{true, true},   // both
		{false, false}, // none
		{false, true},  // end-only, back where it started
	}
	for i, w := range want {
		st.HandleKey("a", doc)
		if c.ArrowStart != w[0] || c.ArrowEnd != w[1] {
			t.Errorf("after 'a' #%d: arrows = (%v,%v), want (%v,%v)", i+1, c.ArrowStart, c.ArrowEnd, w[0], w[1])
		}
	}
	if !doc.Dirty {
		t.Error("'a' should mark the document dirty")
	}

	// With no connector selected the key is a no-op and must not panic.
	other := NewSelectTool()
	other.Activate(doc)
	other.HandleKey("a", doc)
}

func TestSelectToolClickLineSelectsWithoutWaypoint(t *testing.T) {
	doc, st, c := connectorDoc(t)
	// Deselect first so the click has to select the connector itself.
	st.SetSelectedConnector("")

	// The line runs from (10,7) to (20,7); click its middle.
	st.HandleMouse(press(15, 7), doc)
	if st.SelectedConnectorID() != c.ID {
		t.Fatalf("selected %q, want %q", st.SelectedConnectorID(), c.ID)
	}
	if len(c.Waypoints) != 0 {
		t.Errorf("single click added %d waypoints, want 0", len(c.Waypoints))
	}
	// A click may jitter into motion events; none of them may create a corner.
	st.HandleMouse(move(15, 8), doc)
	st.HandleMouse(release(15, 8), doc)
	if len(c.Waypoints) != 0 {
		t.Errorf("click+motion added %d waypoints, want 0", len(c.Waypoints))
	}
}

func TestSelectToolDoubleClickLineAddsWaypoint(t *testing.T) {
	doc, st, c := connectorDoc(t)

	// First press selects the connector.
	st.HandleMouse(press(15, 7), doc)
	st.HandleMouse(release(15, 7), doc)
	if st.SelectedConnectorID() != c.ID {
		t.Fatalf("connector not selected: %q", st.SelectedConnectorID())
	}
	if len(c.Waypoints) != 0 {
		t.Fatalf("waypoints = %d after first press, want 0", len(c.Waypoints))
	}

	// Second press within the double-click window adds a waypoint AT the click
	// position and starts dragging it.
	second := press(15, 7)
	second.Double = true
	st.HandleMouse(second, doc)
	if len(c.Waypoints) != 1 {
		t.Fatalf("waypoints = %d after double-click, want 1", len(c.Waypoints))
	}
	if c.Waypoints[0] != (model.Point{X: 15, Y: 7}) {
		t.Errorf("waypoint = %+v, want (15,7)", c.Waypoints[0])
	}
	if !st.IsConnectorDragging() {
		t.Error("double-click should start dragging the new waypoint")
	}

	// Subsequent motion moves that single waypoint; no extra corners appear.
	st.HandleMouse(move(15, 12), doc)
	st.HandleMouse(move(16, 13), doc)
	st.HandleMouse(release(16, 13), doc)
	if len(c.Waypoints) != 1 {
		t.Fatalf("waypoints = %d after drag, want 1", len(c.Waypoints))
	}
	if c.Waypoints[0] != (model.Point{X: 16, Y: 13}) {
		t.Errorf("waypoint = %+v, want (16,13)", c.Waypoints[0])
	}
}

// containsID reports whether ids holds id.
func containsID(ids []string, id string) bool {
	for _, got := range ids {
		if got == id {
			return true
		}
	}
	return false
}

// lassoSelection drives a drag-select rectangle over the document, from the
// press at (px,py) to the release at (qx,qy), and returns the tool's selection.
func lassoSelection(st *SelectTool, doc *model.Document, px, py, qx, qy int) {
	st.HandleMouse(press(px, py), doc)
	st.HandleMouse(move((px+qx)/2, (py+qy)/2), doc)
	st.HandleMouse(release(qx, qy), doc)
}

// TestSelectToolLassoSelectsConnectorsWithShapes is the reported bug at the tool
// level: a marquee drawn over a drawing and the connector linking two of its
// shapes selected the shapes and left the line behind, so copying the selection
// dropped the link. The lasso now collects the connectors inside the rectangle
// alongside the shapes.
func TestSelectToolLassoSelectsConnectorsWithShapes(t *testing.T) {
	doc := model.NewDocument()
	st := NewSelectTool()
	st.Activate(doc)
	a := addRect(doc, 2, 3, 8, 8)
	b := addRect(doc, 20, 3, 26, 8)
	c := model.NewConnector(a.ID, 1, b.ID, 3)
	doc.AddConnector(c)

	// A marquee from blank space above the drawing across everything: both
	// boxes and the line between them at y=7.
	lassoSelection(st, doc, 1, 1, 27, 12)

	ids := st.SelectedIDs()
	if len(ids) != 2 || !containsID(ids, a.ID) || !containsID(ids, b.ID) {
		t.Fatalf("marquee selected %v, want both boxes", ids)
	}
	conns := st.SelectedConnectorIDs()
	if len(conns) != 1 || conns[0] != c.ID {
		t.Fatalf("marquee selected connectors %v, want just %q", conns, c.ID)
	}
	if st.SelectedConnectorID() != c.ID {
		t.Errorf("primary connector = %q, want %q", st.SelectedConnectorID(), c.ID)
	}
	if got := st.GetConnector(doc); got == nil || got.ID != c.ID {
		t.Errorf("GetConnector() = %v, want the lassoed connector", got)
	}
}

// TestSelectToolLassoLeavesCrossedConnectorAlone is the other half of the rule:
// a marquee that merely CUTS a line must not select it. The box below is inside
// the rectangle; the connector runs from it far to the right, so only a minority
// of the line's cells are inside and the line keeps its own selection.
func TestSelectToolLassoLeavesCrossedConnectorAlone(t *testing.T) {
	doc := model.NewDocument()
	st := NewSelectTool()
	st.Activate(doc)
	a := addRect(doc, 2, 3, 8, 8)
	b := addRect(doc, 20, 3, 26, 8)
	c := model.NewConnector(a.ID, 1, b.ID, 3)
	doc.AddConnector(c)

	// A box around the left shape only: it clips the first few cells of the
	// line, which mostly lies outside.
	lassoSelection(st, doc, 1, 2, 12, 11)

	if ids := st.SelectedIDs(); len(ids) != 1 || ids[0] != a.ID {
		t.Fatalf("marquee selected %v, want just the left box", ids)
	}
	if conns := st.SelectedConnectorIDs(); len(conns) != 0 {
		t.Errorf("marquee selected connectors %v, want none: it only crosses the line", conns)
	}
}

// TestSelectToolDeleteRemovesLassoedConnectors pins that the delete key acts on
// the whole lasso: the shapes and the connectors the marquee collected go
// together, in one selection.
func TestSelectToolDeleteRemovesLassoedConnectors(t *testing.T) {
	doc := model.NewDocument()
	st := NewSelectTool()
	st.Activate(doc)
	a := addRect(doc, 2, 3, 8, 8)
	b := addRect(doc, 20, 3, 26, 8)
	c := model.NewConnector(a.ID, 1, b.ID, 3)
	doc.AddConnector(c)

	lassoSelection(st, doc, 1, 1, 27, 12)
	st.HandleKey("delete", doc)

	if len(doc.Shapes) != 0 {
		t.Errorf("got %d shapes after delete, want 0", len(doc.Shapes))
	}
	if len(doc.Connectors) != 0 {
		t.Errorf("got %d connectors after delete, want 0", len(doc.Connectors))
	}
	if len(st.SelectedIDs()) != 0 || len(st.SelectedConnectorIDs()) != 0 {
		t.Errorf("selection after delete = %v / %v, want both cleared",
			st.SelectedIDs(), st.SelectedConnectorIDs())
	}
}

// TestSelectToolSetSelectedConnectorIDs covers the multi-connector selection
// API the paste and the marquee share: the whole set is stored, the first entry
// is the primary every single-connector consumer reads, and an empty slice
// clears it.
func TestSelectToolSetSelectedConnectorIDs(t *testing.T) {
	doc := model.NewDocument()
	st := NewSelectTool()
	st.Activate(doc)
	a := addRect(doc, 2, 3, 8, 8)
	b := addRect(doc, 20, 3, 26, 8)
	one := model.NewConnector(a.ID, 1, b.ID, 3)
	two := model.NewConnector(a.ID, 2, b.ID, 4)
	doc.AddConnector(one)
	doc.AddConnector(two)

	st.SetSelected(a.ID)
	st.SetSelectedConnectorIDs([]string{one.ID, two.ID})

	// The shape selection survives: setting connectors is not a click on one.
	if st.SelectedID() != a.ID {
		t.Errorf("shape selection = %q, want it kept", st.SelectedID())
	}
	if got := st.SelectedConnectorIDs(); len(got) != 2 || got[0] != one.ID || got[1] != two.ID {
		t.Fatalf("connector selection = %v, want both in order", got)
	}
	if st.SelectedConnectorID() != one.ID {
		t.Errorf("primary = %q, want the first of the selection", st.SelectedConnectorID())
	}
	// A single selection still clears the shapes, the gesture that has always
	// meant "this one line".
	st.SetSelectedConnector(one.ID)
	if len(st.SelectedIDs()) != 0 {
		t.Errorf("shape selection = %v, want it cleared by a single-connector selection", st.SelectedIDs())
	}
	st.SetSelectedConnectorIDs(nil)
	if len(st.SelectedConnectorIDs()) != 0 || st.GetConnector(doc) != nil {
		t.Errorf("connector selection = %v, want it cleared", st.SelectedConnectorIDs())
	}
}
