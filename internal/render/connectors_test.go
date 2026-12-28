package render

import (
	"strings"
	"testing"

	"github.com/juan/tdraw/internal/connector"
	"github.com/juan/tdraw/internal/model"
)

// docWithTwoBoxes returns a document with a 3x3 box at (0,0) and one at (7,0).
func docWithTwoBoxes(t *testing.T) (*model.Document, *model.Shape, *model.Shape) {
	t.Helper()
	doc := model.NewDocument()
	a := model.NewShape(model.ShapeRect, 0, 0, 3, 3)
	b := model.NewShape(model.ShapeRect, 7, 0, 3, 3)
	doc.AddShape(a)
	doc.AddShape(b)
	return doc, doc.GetShape(a.ID), doc.GetShape(b.ID)
}

func TestRenderConnectorStraight(t *testing.T) {
	doc, a, b := twoBoxDoc(t)
	conn := model.NewConnector(a.ID, 1, b.ID, 3) // right -> left
	doc.AddConnector(conn)

	buf := NewCellBuffer(10, 3)
	NewRenderer().RenderDocument(buf, doc, nil)
	NewRenderer().RenderConnectors(buf, doc)

	// The arrowhead sits on the line, one cell short of the target's border,
	// and the border keeps its glyph as a clean tee (┤).
	want := []string{
		"┌─┐    ┌─┐",
		"│ │───▶┤ │",
		"└─┘    └─┘",
	}
	checkLines(t, buf, want)
}

func TestRenderConnectorArrowAtStart(t *testing.T) {
	doc, a, b := docWithTwoBoxes(t)
	conn := model.NewConnector(a.ID, 1, b.ID, 3)
	conn.ArrowStart = true
	doc.AddConnector(conn)

	buf := NewCellBuffer(10, 3)
	NewRenderer().RenderConnectors(buf, doc)

	c, _ := buf.Get(3, 1)
	if c.Rune != '◀' {
		t.Errorf("start cell = %q, want ◀", c.Rune)
	}
	// The end arrowhead sits on the line one cell short of the target's
	// border; the border cell itself keeps a line glyph.
	c, _ = buf.Get(6, 1)
	if c.Rune != '▶' {
		t.Errorf("end-of-line cell = %q, want ▶", c.Rune)
	}
	c, _ = buf.Get(7, 1)
	if c.Rune != '─' {
		t.Errorf("border cell = %q, want ─", c.Rune)
	}
}

func TestRenderConnectorNoArrows(t *testing.T) {
	doc, a, b := docWithTwoBoxes(t)
	conn := model.NewConnector(a.ID, 1, b.ID, 3)
	conn.ArrowEnd = false
	doc.AddConnector(conn)

	buf := NewCellBuffer(10, 3)
	NewRenderer().RenderConnectors(buf, doc)

	for _, x := range []int{3, 4, 5, 6, 7} {
		c, _ := buf.Get(x, 1)
		if c.Rune != '─' {
			t.Errorf("cell (%d,1) = %q, want ─", x, c.Rune)
		}
	}
}

// TestArrowHeadRune checks that the arrow glyph for each end of a route points
// the right way: out of the line at the start, along it at the end. The select
// tool draws these over its endpoint handles, so a wrong direction or a
// non-zero answer for a degenerate route would mislabel the handle.
func TestArrowHeadRune(t *testing.T) {
	horizontal := []connector.Pt{{X: 2, Y: 5}, {X: 9, Y: 5}}
	if got := ArrowHeadRune(horizontal, true); got != '◀' {
		t.Errorf("start of a rightward route = %q, want ◀", got)
	}
	if got := ArrowHeadRune(horizontal, false); got != '▶' {
		t.Errorf("end of a rightward route = %q, want ▶", got)
	}
	vertical := []connector.Pt{{X: 1, Y: 2}, {X: 1, Y: 8}}
	if got := ArrowHeadRune(vertical, true); got != '▲' {
		t.Errorf("start of a downward route = %q, want ▲", got)
	}
	if got := ArrowHeadRune(vertical, false); got != '▼' {
		t.Errorf("end of a downward route = %q, want ▼", got)
	}
	if got := ArrowHeadRune(nil, true); got != 0 {
		t.Errorf("empty route = %q, want 0", got)
	}
	if got := ArrowHeadRune([]connector.Pt{{X: 4, Y: 4}}, false); got != 0 {
		t.Errorf("single-cell route = %q, want 0", got)
	}
	// A route whose two ends coincide has no direction to draw.
	if got := ArrowHeadRune([]connector.Pt{{X: 4, Y: 4}, {X: 4, Y: 4}}, true); got != 0 {
		t.Errorf("zero-length route = %q, want 0", got)
	}
}

func TestRenderConnectorVerticalArrow(t *testing.T) {
	doc := model.NewDocument()
	a := model.NewShape(model.ShapeRect, 0, 0, 3, 3)
	b := model.NewShape(model.ShapeRect, 0, 6, 3, 3)
	doc.AddShape(a)
	doc.AddShape(b)
	conn := model.NewConnector(a.ID, 2, b.ID, 0) // bottom -> top
	doc.AddConnector(conn)

	buf := NewCellBuffer(3, 9)
	NewRenderer().RenderConnectors(buf, doc)

	// The line runs down the column between the two boxes.
	for y := 3; y <= 6; y++ {
		c, _ := buf.Get(1, y)
		if c.Rune != '│' && c.Rune != '▼' {
			t.Errorf("cell (1,%d) = %q, want │ or ▼", y, c.Rune)
		}
	}
	// The arrowhead sits on the line, one cell above the target's border.
	c, _ := buf.Get(1, 5)
	if c.Rune != '▼' {
		t.Errorf("end-of-line cell = %q, want ▼", c.Rune)
	}
	c, _ = buf.Get(1, 6)
	if c.Rune != '│' {
		t.Errorf("border cell = %q, want │", c.Rune)
	}
}

func TestRenderConnectorDashedAndDotted(t *testing.T) {
	doc, a, b := docWithTwoBoxes(t)

	dashed := model.NewConnector(a.ID, 1, b.ID, 3)
	dashed.Style = model.ConnectorDashed
	doc.AddConnector(dashed)

	dotted := model.NewConnector(a.ID, 1, b.ID, 3)
	dotted.Style = model.ConnectorDotted
	dotted.FromPoint = 2 // bottom of A, so the line does not overlap the first
	dotted.ToPoint = 0
	doc.AddConnector(dotted)

	buf := NewCellBuffer(10, 3)
	NewRenderer().RenderConnectors(buf, doc)

	row := strings.Split(buf.ToLines()[1], "")
	dashes := 0
	gaps := 0
	for _, x := range []int{3, 4, 5, 6} {
		switch row[x] {
		case "─":
			dashes++
		case " ":
			gaps++
		}
	}
	if dashes == 0 || gaps == 0 {
		t.Errorf("dashed line should alternate dashes and gaps, got %v", row[3:7])
	}
}

func TestRenderConnectorStaircase(t *testing.T) {
	doc := model.NewDocument()
	a := model.NewShape(model.ShapeRect, 0, 0, 3, 3)
	b := model.NewShape(model.ShapeRect, 8, 5, 3, 3)
	doc.AddShape(a)
	doc.AddShape(b)
	conn := model.NewConnector(a.ID, 1, b.ID, 3)
	conn.Router = model.RouterStaircase
	doc.AddConnector(conn)

	buf := NewCellBuffer(12, 8)
	NewRenderer().RenderConnectors(buf, doc)

	out := buf.ToText()
	if !strings.Contains(out, "\\") && !strings.Contains(out, "/") {
		t.Errorf("staircase connector should use / or \\:\n%s", out)
	}
}

func TestRenderConnectorTurnsCorners(t *testing.T) {
	doc := model.NewDocument()
	a := model.NewShape(model.ShapeRect, 0, 0, 3, 3)
	b := model.NewShape(model.ShapeRect, 8, 6, 3, 3)
	doc.AddShape(a)
	doc.AddShape(b)
	conn := model.NewConnector(a.ID, 2, b.ID, 0) // bottom -> top
	doc.AddConnector(conn)

	buf := NewCellBuffer(12, 9)
	NewRenderer().RenderConnectors(buf, doc)
	out := buf.ToText()

	// An L-shaped route needs at least one corner glyph.
	found := false
	for _, r := range "┌┐└┘" {
		if strings.ContainsRune(out, r) {
			found = true
		}
	}
	if !found {
		t.Errorf("connector has no corner glyph:\n%s", out)
	}
}

func TestRenderConnectorFollowsMovedShape(t *testing.T) {
	doc, a, b := docWithTwoBoxes(t)
	conn := model.NewConnector(a.ID, 1, b.ID, 3)
	doc.AddConnector(conn)

	before := NewCellBuffer(10, 3)
	NewRenderer().RenderConnectors(before, doc)

	// Moving the target must move the end of the connector with it, without
	// any bookkeeping: the route is derived from the shapes every frame.
	doc.MoveShape(b.ID, 6, 0)

	after := NewCellBuffer(16, 3)
	NewRenderer().RenderConnectors(after, doc)

	beforeLine := before.ToLines()[1]
	afterLine := after.ToLines()[1]
	if beforeLine == afterLine {
		t.Errorf("connector did not follow the moved shape:\n%q\n%q", beforeLine, afterLine)
	}
	// The arrowhead sits on the line one cell short of the moved shape's
	// border, not on the border itself.
	c, _ := after.Get(12, 1)
	if c.Rune != '▶' {
		t.Errorf("arrow after moving = %q at (12,1), want ▶", c.Rune)
	}
}

func TestRenderConnectorAvoidsOtherShapes(t *testing.T) {
	doc := model.NewDocument()
	a := model.NewShape(model.ShapeRect, 0, 0, 3, 3)
	blocker := model.NewShape(model.ShapeRect, 4, 0, 3, 3)
	b := model.NewShape(model.ShapeRect, 8, 0, 3, 3)
	doc.AddShape(a)
	doc.AddShape(blocker)
	doc.AddShape(b)
	conn := model.NewConnector(a.ID, 1, b.ID, 3)
	doc.AddConnector(conn)

	buf := NewCellBuffer(12, 5)
	NewRenderer().RenderConnectors(buf, doc)

	// The blocker is drawn by the caller, not by the connector renderer, so any
	// connector cell inside it means the route walked straight through.
	for y := blocker.Y; y < blocker.Y+blocker.Height; y++ {
		for x := blocker.X; x < blocker.X+blocker.Width; x++ {
			c, _ := buf.Get(x, y)
			if !c.Blank() {
				t.Errorf("connector drew %q inside the blocker at (%d,%d):\n%s",
					c.Rune, x, y, buf.ToText())
			}
		}
	}
}

func TestRenderConnectorMissingShape(t *testing.T) {
	doc, a, _ := docWithTwoBoxes(t)
	conn := model.NewConnector(a.ID, 1, "no-such-shape", 3)
	doc.AddConnector(conn)

	buf := NewCellBuffer(10, 3)
	NewRenderer().RenderConnectors(buf, doc)
	if strings.TrimRight(buf.ToText(), "\n") != "" {
		t.Errorf("a connector with a missing endpoint drew:\n%s", buf.ToText())
	}
}

func TestRenderConnectorNilSafety(t *testing.T) {
	r := NewRenderer()
	doc, a, b := docWithTwoBoxes(t)
	conn := model.NewConnector(a.ID, 1, b.ID, 3)

	r.RenderConnector(nil, conn, doc)
	r.RenderConnector(NewCellBuffer(4, 4), nil, doc)
	r.RenderConnector(NewCellBuffer(4, 4), conn, nil)
	r.RenderConnectors(nil, doc)
	r.RenderConnectors(NewCellBuffer(4, 4), nil)
	r.RenderConnectionPoints(nil, b, -1)
	r.RenderConnectionPoints(NewCellBuffer(4, 4), nil, 0)

	var nilRenderer *Renderer
	nilRenderer.RenderConnectors(NewCellBuffer(4, 4), doc)
	nilRenderer.RenderConnector(NewCellBuffer(4, 4), conn, doc)
	nilRenderer.RenderConnectionPoints(NewCellBuffer(4, 4), b, 0)
	nilRenderer.RenderConnectorPath(NewCellBuffer(4, 4), nil, model.ConnectorSolid, false, false, "")
}

func TestRenderConnectorOutOfRangePoint(t *testing.T) {
	doc, a, b := docWithTwoBoxes(t)
	// Point 9 does not exist; the connector must still be drawn using the
	// default geometry instead of panicking.
	conn := model.NewConnector(a.ID, 9, b.ID, 9)
	doc.AddConnector(conn)

	buf := NewCellBuffer(10, 3)
	NewRenderer().RenderConnectors(buf, doc)
	if strings.TrimRight(buf.ToText(), "\n") == "" {
		t.Error("connector with out-of-range points drew nothing")
	}
}

func TestRenderConnectionPoints(t *testing.T) {
	_, a, _ := docWithTwoBoxes(t)
	buf := NewCellBuffer(10, 5)
	NewRenderer().RenderConnectionPoints(buf, a, 1)

	for _, idx := range []int{0, 1, 2, 3} {
		x, y := a.ConnectionPointWorldPos(idx)
		c, ok := buf.Get(x, y)
		if !ok {
			t.Fatalf("connection point %d at (%d,%d) is off the buffer", idx, x, y)
		}
		if idx == 1 {
			if c.Rune != RuneConnectionPointActive || c.FGColor != ColorSelected {
				t.Errorf("hovered point = %q/%q, want %q/%q",
					c.Rune, c.FGColor, RuneConnectionPointActive, ColorSelected)
			}
			continue
		}
		if c.Rune != RuneConnectionPoint || c.FGColor != ColorConnectionPoint {
			t.Errorf("point %d = %q/%q, want %q/%q",
				idx, c.Rune, c.FGColor, RuneConnectionPoint, ColorConnectionPoint)
		}
	}
}

func TestRenderConnectionPointsSkipsHidden(t *testing.T) {
	_, _, b := docWithTwoBoxes(t)
	b.Hidden = true
	buf := NewCellBuffer(10, 5)
	NewRenderer().RenderConnectionPoints(buf, b, 0)
	if strings.TrimRight(buf.ToText(), "\n") != "" {
		t.Errorf("a hidden shape marked its connection points:\n%s", buf.ToText())
	}
}

func TestRenderConnectorPath(t *testing.T) {
	buf := NewCellBuffer(8, 4)
	path := []connector.Pt{{X: 0, Y: 1}, {X: 3, Y: 1}, {X: 3, Y: 3}, {X: 6, Y: 3}}
	NewRenderer().RenderConnectorPath(buf, path, model.ConnectorSolid, false, false, "")

	want := []string{
		"",
		"───┐",
		"   │",
		"   └───",
	}
	checkLines(t, buf, want)
}

func TestRenderConnectorPathEmpty(t *testing.T) {
	buf := NewCellBuffer(4, 4)
	r := NewRenderer()
	r.RenderConnectorPath(buf, nil, model.ConnectorSolid, true, true, "")
	r.RenderConnectorPath(buf, []connector.Pt{{X: 1, Y: 1}}, model.ConnectorSolid, true, true, "")
	if strings.TrimRight(buf.ToText(), "\n") != "" {
		t.Errorf("a one-point path drew:\n%s", buf.ToText())
	}
}

func TestRenderConnectorPathStyled(t *testing.T) {
	buf := NewCellBuffer(8, 1)
	path := []connector.Pt{{X: 0, Y: 0}, {X: 7, Y: 0}}
	NewRenderer().RenderConnectorPath(buf, path, model.ConnectorSolid, false, false, "196")
	for x := 0; x < 8; x++ {
		c, _ := buf.Get(x, 0)
		if c.FGColor != "196" {
			t.Errorf("cell (%d,0) fg = %q, want 196", x, c.FGColor)
		}
	}
}

func TestRenderConnectorsDrawsEveryConnector(t *testing.T) {
	doc := model.NewDocument()
	a := model.NewShape(model.ShapeRect, 0, 0, 3, 3)
	b := model.NewShape(model.ShapeRect, 6, 0, 3, 3)
	c := model.NewShape(model.ShapeRect, 0, 6, 3, 3)
	doc.AddShape(a)
	doc.AddShape(b)
	doc.AddShape(c)
	doc.AddConnector(model.NewConnector(a.ID, 1, b.ID, 3))
	doc.AddConnector(model.NewConnector(a.ID, 2, c.ID, 0))

	buf := NewCellBuffer(10, 9)
	NewRenderer().RenderConnectors(buf, doc)

	out := buf.ToText()
	if n := strings.Count(out, "▶") + strings.Count(out, "▼"); n != 2 {
		t.Errorf("expected 2 arrowheads, found %d in:\n%s", n, out)
	}
}

func TestExitDirAndRouteStyle(t *testing.T) {
	s := model.NewShape(model.ShapeRect, 0, 0, 5, 5)
	s.EnsureDefaultConnections()
	cases := []struct {
		idx  int
		want connector.Dir
	}{
		{0, connector.DirUp},
		{1, connector.DirRight},
		{2, connector.DirDown},
		{3, connector.DirLeft},
		{42, connector.DirRight},
	}
	for _, tc := range cases {
		if got := exitDir(s, tc.idx); got != tc.want {
			t.Errorf("exitDir(%d) = %s, want %s", tc.idx, got, tc.want)
		}
	}
	if routeStyleOf(model.RouterStaircase) != connector.RouteStaircase {
		t.Error("staircase router should route staircases")
	}
	if routeStyleOf(model.RouterOrthogonal) != connector.RouteOrthogonal {
		t.Error("orthogonal router should route orthogonally")
	}
}

func TestArrowHeadGlyphs(t *testing.T) {
	cases := map[connector.Dir]rune{
		connector.DirRight: '▶',
		connector.DirLeft:  '◀',
		connector.DirDown:  '▼',
		connector.DirUp:    '▲',
	}
	for dir, want := range cases {
		if got := arrowHead(dir); got != want {
			t.Errorf("arrowHead(%s) = %q, want %q", dir, got, want)
		}
	}
}

// checkLines compares the rendered buffer against a list of expected rows.
func checkLines(t *testing.T, buf *CellBuffer, want []string) {
	t.Helper()
	got := buf.ToLines()
	for i := range want {
		if i >= len(got) {
			t.Fatalf("buffer has %d lines, want at least %d", len(got), i+1)
		}
		if got[i] != want[i] {
			t.Errorf("line %d = %q, want %q\nfull buffer:\n%s", i, got[i], want[i], buf.ToText())
		}
	}
}

// twoBoxDoc is docWithTwoBoxes kept under a shorter name for readability.
func twoBoxDoc(t *testing.T) (*model.Document, *model.Shape, *model.Shape) {
	return docWithTwoBoxes(t)
}

func TestRenderConnectorLabel(t *testing.T) {
	doc, a, b := twoBoxDoc(t)
	conn := model.NewConnector(a.ID, 1, b.ID, 3) // right -> left
	conn.Label = "yes"
	doc.AddConnector(conn)

	buf := NewCellBuffer(10, 3)
	NewRenderer().RenderConnectors(buf, doc)

	// The route's straight horizontal run is only three cells wide — too short
	// to hold "yes" with a blank cell on each side — so the label falls back to
	// the row above the line, centred on the route's midpoint (5,1).
	for x, want := range map[int]rune{4: 'y', 5: 'e', 6: 's'} {
		c, _ := buf.Get(x, 0)
		if c.Rune != want {
			t.Errorf("cell (%d,0) = %q, want %q\nfull buffer:\n%s", x, c.Rune, want, buf.ToText())
		}
	}
	// The line itself stays unbroken: the arrowhead sits on it, the border cell
	// keeps a line glyph.
	if line := buf.ToLines()[1]; line != "   ───▶─" {
		t.Errorf("the labelled line was mangled: %q\n%s", line, buf.ToText())
	}
	// The label text is present in the rendered document.
	if !strings.Contains(buf.ToText(), "yes") {
		t.Errorf("label missing from render:\n%s", buf.ToText())
	}
}

// TestRenderConnectorLabelInline checks that a label on a long horizontal run
// is placed INLINE on the line, breaking it with a blank cell on each side,
// the way mermaid-ascii labels its edges.
func TestRenderConnectorLabelInline(t *testing.T) {
	doc := model.NewDocument()
	a := model.NewShape(model.ShapeRect, 0, 0, 3, 3)
	b := model.NewShape(model.ShapeRect, 14, 0, 3, 3)
	doc.AddShape(a)
	doc.AddShape(b)
	conn := model.NewConnector(a.ID, 1, b.ID, 3) // right -> left
	conn.Label = "yes"
	doc.AddConnector(conn)

	buf := NewCellBuffer(18, 3)
	NewRenderer().RenderDocument(buf, doc, nil)
	NewRenderer().RenderConnectors(buf, doc)

	line := buf.ToLines()[1]
	// "yes" sits on the line's own row, with a blank cell breaking the line on
	// each side of it.
	if !strings.Contains(line, " yes ") {
		t.Errorf("label is not inline on the line: %q\n%s", line, buf.ToText())
	}
	// Nothing was written above the line.
	if above := buf.ToLines()[0]; strings.Contains(above, "yes") {
		t.Errorf("row above the line carries the label: %q\n%s", above, buf.ToText())
	}
}

func TestRenderConnectorNoLabelLeavesLineIntact(t *testing.T) {
	doc, a, b := twoBoxDoc(t)
	conn := model.NewConnector(a.ID, 1, b.ID, 3)
	doc.AddConnector(conn)

	buf := NewCellBuffer(10, 3)
	NewRenderer().RenderConnectors(buf, doc)

	// Without a label the line runs unbroken between the boxes: the arrowhead
	// sits on the line and the border cell keeps its glyph.
	line := buf.ToLines()[1]
	if line != "   ───▶─" {
		t.Errorf("line between boxes mangled without a label: %q", line)
	}
}
