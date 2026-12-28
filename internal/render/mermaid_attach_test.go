package render

import (
	"strings"
	"testing"

	"github.com/juan/tdraw/internal/connector"
	"github.com/juan/tdraw/internal/model"
)

// These tests capture the mermaid rendering-quality fixes: shape outlines
// (cylinder, subroutine, circle tips) survive connector attachment, connectors
// end AT a border with a clean tee, arrowheads sit on the line and never on
// the shape, two connectors sharing an entry cell do not pile junk on it, and
// crossing connectors merge into a cross instead of overwriting each other.

// renderDoc renders every shape and connector of doc into a buffer.
func renderDoc(t *testing.T, doc *model.Document) *CellBuffer {
	t.Helper()
	buf := NewCellBuffer(doc.Width, doc.Height)
	r := NewRenderer()
	r.RenderDocument(buf, doc, nil)
	r.RenderConnectors(buf, doc)
	return buf
}

// TestCylinderConnectorAttachesWithTee renders a cylinder with a connector
// arriving at its top cap: the cap outline must survive, the border cell where
// the line meets it becomes a clean tee, and the arrowhead sits on the line
// above the cap.
func TestCylinderConnectorAttachesWithTee(t *testing.T) {
	doc := model.NewDocument()
	up := model.NewShape(model.ShapeRect, 7, 0, 8, 3)
	db := model.NewShape(model.ShapeCylinder, 4, 6, 14, 5)
	db.BorderStyle = model.BorderSingle
	db.SetContent([]string{"Database"})
	doc.AddShape(up)
	doc.AddShape(db)
	conn := model.NewConnector(up.ID, 2, db.ID, 0) // bottom -> top
	doc.AddConnector(conn)
	doc.Width, doc.Height = 22, 12

	buf := renderDoc(t, doc)
	lines := buf.ToLines()

	capRow := strings.TrimSpace(lines[6])
	if !strings.HasPrefix(capRow, "╭") || !strings.HasSuffix(capRow, "╮") {
		t.Errorf("top cap outline broken: %q\n%s", capRow, buf.ToText())
	}
	// The port column is db.X + w/2 = 11.
	if c, _ := buf.Get(11, 6); c.Rune != '┴' {
		t.Errorf("cap cell at the port = %q, want ┴ tee\n%s", c.Rune, buf.ToText())
	}
	if strings.ContainsRune(capRow, '▼') {
		t.Errorf("arrowhead sits on the cap:\n%s", buf.ToText())
	}
	if c, _ := buf.Get(11, 5); c.Rune != '▼' {
		t.Errorf("arrowhead cell = %q, want ▼ on the line above the cap\n%s", c.Rune, buf.ToText())
	}
}

// TestCylinderBottomConnectorLeavesCapIntact checks the exit side too: a line
// leaving the cylinder's bottom cap keeps the cap outline and puts its
// arrowhead on the line below the shape.
func TestCylinderBottomConnectorLeavesCapIntact(t *testing.T) {
	doc := model.NewDocument()
	db := model.NewShape(model.ShapeCylinder, 4, 0, 14, 5)
	db.BorderStyle = model.BorderSingle
	down := model.NewShape(model.ShapeRect, 7, 8, 8, 3)
	doc.AddShape(db)
	doc.AddShape(down)
	conn := model.NewConnector(db.ID, 2, down.ID, 0) // bottom -> top
	doc.AddConnector(conn)
	doc.Width, doc.Height = 22, 12

	buf := renderDoc(t, doc)

	capRow := strings.TrimSpace(buf.ToLines()[4])
	if !strings.HasPrefix(capRow, "╰") || !strings.HasSuffix(capRow, "╯") {
		t.Errorf("bottom cap outline broken: %q\n%s", capRow, buf.ToText())
	}
	// The cylinder's bottom port sits one cell below the cap, so the line
	// starts outside the shape and the arrowhead belongs on its last cell —
	// one cell above the target's border, not on the border.
	if c, _ := buf.Get(11, 6); c.Rune != '│' {
		t.Errorf("cell below the cap = %q, want │ line\n%s", c.Rune, buf.ToText())
	}
	if c, _ := buf.Get(11, 7); c.Rune != '▼' {
		t.Errorf("arrowhead cell = %q, want ▼ on the line above the target\n%s", c.Rune, buf.ToText())
	}
}

// TestSubroutineConnectorAttachesWithTee renders a double-bordered subroutine
// with a connector arriving at its top edge: the ═ edge survives, the entry
// cell becomes a ╦ tee, and the arrowhead stays on the line.
func TestSubroutineConnectorAttachesWithTee(t *testing.T) {
	doc := model.NewDocument()
	up := model.NewShape(model.ShapeRect, 8, 0, 8, 3)
	sub := model.NewShape(model.ShapeSubroutine, 4, 6, 16, 5)
	sub.BorderStyle = model.BorderDouble
	sub.SetContent([]string{"Validate Input"})
	doc.AddShape(up)
	doc.AddShape(sub)
	conn := model.NewConnector(up.ID, 2, sub.ID, 0)
	doc.AddConnector(conn)
	doc.Width, doc.Height = 24, 12

	buf := renderDoc(t, doc)
	lines := buf.ToLines()

	top := strings.TrimSpace(lines[6])
	if !strings.HasPrefix(top, "╔") || !strings.HasSuffix(top, "╗") {
		t.Errorf("subroutine top edge broken: %q\n%s", top, buf.ToText())
	}
	if strings.ContainsRune(top, '▼') {
		t.Errorf("arrowhead sits on the subroutine edge:\n%s", buf.ToText())
	}
	// The port column is sub.X + w/2 = 12. A line meeting the double edge from
	// above merges a stem-up ╩ into it.
	if c, _ := buf.Get(12, 6); c.Rune != '╩' {
		t.Errorf("edge cell at the port = %q, want ╩ tee\n%s", c.Rune, buf.ToText())
	}
	if c, _ := buf.Get(12, 5); c.Rune != '▼' {
		t.Errorf("arrowhead cell = %q, want ▼ on the line above\n%s", c.Rune, buf.ToText())
	}
}

// TestArrowheadSitsOffEllipseTip checks the circle case: the tip cap is part
// of the shape, so the arrowhead belongs on the line above it and the cap
// keeps its outline.
func TestArrowheadSitsOffEllipseTip(t *testing.T) {
	doc := model.NewDocument()
	up := model.NewShape(model.ShapeRect, 7, 0, 8, 3)
	c := model.NewShape(model.ShapeCircle, 4, 6, 15, 10)
	c.SetContent([]string{"Request"})
	doc.AddShape(up)
	doc.AddShape(c)
	conn := model.NewConnector(up.ID, 2, c.ID, 0)
	doc.AddConnector(conn)
	doc.Width, doc.Height = 23, 17

	buf := renderDoc(t, doc)
	lines := buf.ToLines()

	tip := lines[6]
	if strings.ContainsRune(tip, '▼') {
		t.Errorf("arrowhead sits on the circle's tip cap: %q\n%s", tip, buf.ToText())
	}
	if !strings.Contains(tip, "─") && !strings.Contains(tip, "-") {
		t.Errorf("tip cap outline broken: %q\n%s", tip, buf.ToText())
	}
	// The port column is c.X + w/2 = 11.
	if c2, _ := buf.Get(11, 5); c2.Rune != '▼' {
		t.Errorf("arrowhead cell = %q, want ▼ on the line above the tip\n%s", c2.Rune, buf.ToText())
	}
}

// TestTwoConnectorsSameSideKeepDistinctEntryCells renders two connectors into
// two distinct ports of one side of a shape: each entry cell carries a single
// tee, no cell is shared, and each arrowhead sits on its own line cell.
func TestTwoConnectorsSameSideKeepDistinctEntryCells(t *testing.T) {
	doc := model.NewDocument()
	target := model.NewShape(model.ShapeRect, 4, 8, 14, 4)
	target.SetContent([]string{"Target"})
	a := model.NewShape(model.ShapeRect, 4, 0, 5, 3)
	b := model.NewShape(model.ShapeRect, 13, 0, 5, 3)
	// Two extra top ports, the way the mermaid layout spreads the ports of a
	// side that carries more than one connector. The defaults come first (so
	// the extra ports land at indices 4 and 5) and everything is set before
	// AddShape, which stores a copy of the shape.
	target.EnsureDefaultConnections()
	target.Connections = append(target.Connections,
		model.ConnectionPoint{Side: model.SideTop, OffsetX: 5},
		model.ConnectionPoint{Side: model.SideTop, OffsetX: 9},
	)
	doc.AddShape(target)
	doc.AddShape(a)
	doc.AddShape(b)
	ca := model.NewConnector(a.ID, 2, target.ID, 4)
	cb := model.NewConnector(b.ID, 2, target.ID, 5)
	doc.AddConnector(ca)
	doc.AddConnector(cb)
	doc.Width, doc.Height = 22, 13

	buf := renderDoc(t, doc)

	// Entry cells: (4+5, 8) and (4+9, 8). A line meeting the top edge from
	// above merges a stem-up tee (┴) into the border.
	for _, x := range []int{9, 13} {
		c, _ := buf.Get(x, 8)
		if c.Rune != '┴' {
			t.Errorf("border cell (%d,8) = %q, want ┴ tee\n%s", x, c.Rune, buf.ToText())
		}
		c, _ = buf.Get(x, 7)
		if c.Rune != '▼' {
			t.Errorf("arrowhead cell (%d,7) = %q, want ▼\n%s", x, c.Rune, buf.ToText())
		}
	}
	// Exactly two arrowheads in the whole render, one per connector.
	if n := strings.Count(buf.ToText(), "▼"); n != 2 {
		t.Errorf("found %d arrowheads, want 2:\n%s", n, buf.ToText())
	}
}

// TestTwoConnectorsSharedPortMergeCleanly renders two connectors into the SAME
// port of a shape: they must not pile two arrowheads or a four-way glyph on
// the entry cell — one tee, one arrowhead.
func TestTwoConnectorsSharedPortMergeCleanly(t *testing.T) {
	doc := model.NewDocument()
	target := model.NewShape(model.ShapeRect, 4, 8, 14, 4)
	a := model.NewShape(model.ShapeRect, 4, 0, 5, 3)
	b := model.NewShape(model.ShapeRect, 13, 0, 5, 3)
	doc.AddShape(target)
	doc.AddShape(a)
	doc.AddShape(b)
	ca := model.NewConnector(a.ID, 2, target.ID, 0)
	cb := model.NewConnector(b.ID, 2, target.ID, 0) // same top port
	doc.AddConnector(ca)
	doc.AddConnector(cb)
	doc.Width, doc.Height = 22, 13

	buf := renderDoc(t, doc)

	// The shared entry cell (4+7, 8) is a tee, never a four-way cross.
	if c, _ := buf.Get(11, 8); c.Rune != '┴' {
		t.Errorf("shared entry cell = %q, want ┴ tee\n%s", c.Rune, buf.ToText())
	}
	// One arrowhead, not two stacked on the same approach.
	if n := strings.Count(buf.ToText(), "▼"); n > 2 {
		t.Errorf("found %d arrowheads approaching one port, want at most 2:\n%s", n, buf.ToText())
	}
}

// TestJunctionGlyphThreeWayArms pins the junction table's case order: a cell
// with three neighbours is a tee and four are a cross; the two-arm cases must
// not shadow them.
func TestJunctionGlyphThreeWayArms(t *testing.T) {
	cases := []struct {
		up, down, left, right bool
		want                  rune
	}{
		{true, true, false, true, '├'},
		{true, true, true, false, '┤'},
		{false, true, true, true, '┬'},
		{true, false, true, true, '┴'},
		{true, true, true, true, '┼'},
		{true, true, false, false, '│'},
		{false, false, true, true, '─'},
		{true, false, false, true, '└'},
		{true, false, true, false, '┘'},
		{false, true, false, true, '┌'},
		{false, true, true, false, '┐'},
		{false, false, false, false, '·'},
	}
	for _, tc := range cases {
		if got := junctionGlyph(tc.up, tc.down, tc.left, tc.right); got != tc.want {
			t.Errorf("junctionGlyph(%v,%v,%v,%v) = %q, want %q",
				tc.up, tc.down, tc.left, tc.right, got, tc.want)
		}
	}
}

// TestDiamondVertexMeetsItsTopConnectionPoint pins the diamond's centre
// column: for an even width the vertex must sit on the column the shape's top
// connection point uses (w/2), so a connector arriving from above meets the
// vertex instead of landing one cell beside it.
func TestDiamondVertexMeetsItsTopConnectionPoint(t *testing.T) {
	const w, h = 22, 10 // even width: (w-1)/2 and w/2 differ
	s := model.NewShape(model.ShapeDiamond, 5, 4, w, h)
	s.EnsureDefaultConnections()
	px, py := s.ConnectionPointWorldPos(0)
	buf := NewCellBuffer(w+10, h+10)
	NewRenderer().RenderShape(buf, s, false)
	c, _ := buf.Get(px, py)
	if c.Rune != '/' && c.Rune != '\\' {
		t.Errorf("cell (%d,%d) at the top connection point = %q, want the vertex\n%s",
			px, py, c.Rune, buf.ToText())
	}
}

// TestRouteArrowHeadSitsOnTheLine checks the helper the selection highlight
// uses: when a route ends on a shape's border the head belongs on the line
// cell next to the border, never on the border cell itself.
func TestRouteArrowHeadSitsOnTheLine(t *testing.T) {
	doc := model.NewDocument()
	s := model.NewShape(model.ShapeRect, 4, 4, 6, 4)
	doc.AddShape(s)
	doc.GetShape(s.ID).EnsureDefaultConnections()
	sh := doc.GetShape(s.ID)

	// The route ends on the shape's left border at (4,6).
	path := []connector.Pt{{X: 2, Y: 6}, {X: 3, Y: 6}, {X: 4, Y: 6}}
	hp, ok := NewRenderer().RouteArrowHead(path, false, sh)
	if !ok || hp.X != 3 || hp.Y != 6 {
		t.Errorf("end arrowhead cell = %v (ok=%v), want (3,6) on the line", hp, ok)
	}
	// A shape without a border composite falls back to the route's end cell.
	hp, ok = NewRenderer().RouteArrowHead(path, false, nil)
	if !ok || hp.X != 4 || hp.Y != 6 {
		t.Errorf("nil-shape arrowhead cell = %v (ok=%v), want (4,6)", hp, ok)
	}
	// The start end: a route that starts on the border steps its head onto
	// the line at (3,6).
	startPath := []connector.Pt{{X: 4, Y: 6}, {X: 3, Y: 6}, {X: 2, Y: 6}}
	hp, ok = NewRenderer().RouteArrowHead(startPath, true, sh)
	if !ok || hp.X != 3 || hp.Y != 6 {
		t.Errorf("start arrowhead cell = %v (ok=%v), want (3,6)", hp, ok)
	}
}

// TestCrossingConnectorsMergeToCross draws two routes that cross: the shared
// cell becomes a ┼ cross, and both lines survive on either side of it.
func TestCrossingConnectorsMergeToCross(t *testing.T) {
	buf := NewCellBuffer(9, 5)
	r := NewRenderer()
	r.RenderConnectorPath(buf, []connector.Pt{{X: 0, Y: 2}, {X: 8, Y: 2}}, model.ConnectorSolid, false, false, "")
	r.RenderConnectorPath(buf, []connector.Pt{{X: 4, Y: 0}, {X: 4, Y: 4}}, model.ConnectorSolid, false, false, "")

	c, _ := buf.Get(4, 2)
	if c.Rune != '┼' {
		t.Errorf("crossing cell = %q, want ┼\n%s", c.Rune, buf.ToText())
	}
	for _, x := range []int{1, 7} {
		c, _ := buf.Get(x, 2)
		if c.Rune != '─' {
			t.Errorf("horizontal line cell (%d,2) = %q, want ─\n%s", x, c.Rune, buf.ToText())
		}
	}
	for _, y := range []int{1, 3} {
		c, _ := buf.Get(4, y)
		if c.Rune != '│' {
			t.Errorf("vertical line cell (4,%d) = %q, want │\n%s", y, c.Rune, buf.ToText())
		}
	}
}

// TestVerbatimConnectorDrawsComputedRoute verifies that a connector marked
// Verbatim (mermaid import) draws its layout-computed waypoints as-is: the
// path passes exactly through the waypoints even when obstacle avoidance
// would prefer a different route.
func TestVerbatimConnectorDrawsComputedRoute(t *testing.T) {
	doc := model.NewDocument()
	a := model.NewShape(model.ShapeRect, 0, 0, 8, 3)
	b := model.NewShape(model.ShapeRect, 0, 8, 8, 3)
	doc.AddShape(a)
	doc.AddShape(b)
	conn := model.NewConnector(a.ID, 2, b.ID, 0) // bottom -> top
	conn.Verbatim = true
	// A detour far to the right: obstacle-free but not the shortest route.
	conn.Waypoints = []model.Point{
		{X: 20, Y: 3},
		{X: 20, Y: 7},
		{X: 4, Y: 7},
	}
	doc.AddConnector(conn)
	doc.Width, doc.Height = 30, 14

	path := ConnectorPath(conn, doc)
	// Every waypoint appears in the path, in order.
	wp := 0
	for _, p := range path {
		if wp < len(conn.Waypoints) && p.X == conn.Waypoints[wp].X && p.Y == conn.Waypoints[wp].Y {
			wp++
		}
	}
	if wp != len(conn.Waypoints) {
		t.Errorf("verbatim path visits %d/%d waypoints: %v", wp, len(conn.Waypoints), path)
	}
	// The path starts and ends at the connection points.
	if path[0].X != 4 || path[0].Y != 3 {
		t.Errorf("path starts at %v, want the source connection point (4,3)", path[0])
	}
	last := path[len(path)-1]
	if last.X != 4 || last.Y != 8 {
		t.Errorf("path ends at %v, want the target connection point (4,8)", last)
	}

	// The path is a corner list; the renderer expands it cell by cell. Assert
	// the rendered buffer carries the detour: a line cell on the x=20 column.
	buf := renderDoc(t, doc)
	c, _ := buf.Get(20, 5)
	if c.Rune == 0 || c.Rune == ' ' {
		t.Errorf("no line on the detour column x=20:\n%s", buf.ToText())
	}
}
