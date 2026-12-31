package render

import (
	"strings"
	"testing"

	"github.com/juan/tdraw/internal/connector"
	"github.com/juan/tdraw/internal/model"
)

// TestVerbatimShearedRouteReanchors is the regression test for the partial
// lasso bug: a mermaid-imported (verbatim) connector's waypoints are absolute
// coordinates, so moving one of its endpoint shapes leaves the legs beside the
// moved connection point sheared off the lane corners — the cell walker drew
// such a jump as its two endpoints only, breaking the line in mid-air and
// tearing the lane away from the box. The repaired route must start and end at
// the connection points, keep every leg orthogonal or diagonal (no jumps), and
// render as an unbroken line; the stored waypoints are not rewritten.
func TestVerbatimShearedRouteReanchors(t *testing.T) {
	doc := model.NewDocument()
	a := model.NewShape(model.ShapeRect, 2, 2, 6, 4)
	b := model.NewShape(model.ShapeRect, 8, 14, 6, 4)
	doc.AddShape(a)
	doc.AddShape(b)
	conn := model.NewConnector(a.ID, 2, b.ID, 0) // bottom -> top
	conn.Verbatim = true
	// The layout engine's route: down the source's port column, across the
	// track row, down into the target's top port.
	conn.Waypoints = []model.Point{{X: 5, Y: 9}, {X: 11, Y: 9}}
	doc.AddConnector(conn)
	doc.Width, doc.Height = 30, 24

	// A healthy route is drawn verbatim: exactly the ports and the waypoints.
	healthy := ConnectorPath(&doc.Connectors[0], doc)
	wantHealthy := []connector.Pt{{X: 5, Y: 6}, {X: 5, Y: 9}, {X: 11, Y: 9}, {X: 11, Y: 14}}
	if len(healthy) != len(wantHealthy) {
		t.Fatalf("healthy verbatim path = %v, want %v", healthy, wantHealthy)
	}
	for i, p := range wantHealthy {
		if healthy[i] != p {
			t.Errorf("healthy verbatim path[%d] = %v, want %v", i, healthy[i], p)
		}
	}

	// Move the source sideways: its bottom port follows, the waypoints do
	// not, and the leg beside the port shears into a jump. AddShape stored a
	// copy, so read the shapes back from the document after the move.
	doc.MoveShape(a.ID, 4, 0)
	c := doc.GetConnector(conn.ID)
	if len(c.Waypoints) != 2 || c.Waypoints[0] != (model.Point{X: 5, Y: 9}) {
		t.Fatalf("move rewrote the waypoints: %+v, want the stale lane kept", c.Waypoints)
	}
	path := ConnectorPath(c, doc)

	// The repaired route lands on both connection points.
	aMoved, bFixed := doc.GetShape(a.ID), doc.GetShape(b.ID)
	fx, fy := aMoved.ConnectionPointWorldPos(2)
	if path[0].X != fx || path[0].Y != fy {
		t.Errorf("path starts at %v, want the moved source port (%d,%d)", path[0], fx, fy)
	}
	tx, ty := bFixed.ConnectionPointWorldPos(0)
	last := path[len(path)-1]
	if last.X != tx || last.Y != ty {
		t.Errorf("path ends at %v, want the target port (%d,%d)", last, tx, ty)
	}
	// No leg is a jump any more: every segment is axis-aligned or 45 degrees,
	// so the cell walker fills the whole line.
	for i := 0; i+1 < len(path); i++ {
		dx := path[i+1].X - path[i].X
		dy := path[i+1].Y - path[i].Y
		if dx != 0 && dy != 0 && abs(dx) != abs(dy) {
			t.Errorf("segment %d jumps %v->%v: the sheared leg was not recomputed", i, path[i], path[i+1])
		}
	}

	// The rendered line is continuous: every cell of every segment carries
	// ink, none of the mid-air gaps a jump leg used to leave.
	buf := renderDoc(t, doc)
	for i := 0; i+1 < len(path); i++ {
		p := path[i]
		q := path[i+1]
		sdx, sdy := sign(q.X-p.X), sign(q.Y-p.Y)
		for {
			if c, ok := buf.Get(p.X, p.Y); ok && c.Blank() {
				t.Errorf("cell (%d,%d) of segment %d is blank — the line is broken:\n%s",
					p.X, p.Y, i, buf.ToText())
			}
			if p.X == q.X && p.Y == q.Y {
				break
			}
			p.X += sdx
			p.Y += sdy
		}
	}
}

// TestVerbatimLabelRepaintStaysOnOneRow covers the selection highlight's
// interaction with labels: the highlight repaints the route in the selection
// colour after the batch render's label pass, which erases the label cells on
// the line, and puts the label back with RenderConnectorLabel. A stacked
// (fallback) label must land back on the row the label pass chose, not walk to
// a second row and leave a duplicate behind.
func TestVerbatimLabelRepaintStaysOnOneRow(t *testing.T) {
	doc, a, b := twoBoxDoc(t)
	conn := model.NewConnector(a.ID, 1, b.ID, 3) // right -> left
	conn.Label = "yes"
	doc.AddConnector(conn)

	buf := NewCellBuffer(10, 3)
	r := NewRenderer()
	r.RenderDocument(buf, doc, nil)
	r.RenderConnectors(buf, doc)
	if n := strings.Count(buf.ToText(), "yes"); n != 1 {
		t.Fatalf("the label pass placed %d copies of the label, want 1:\n%s", n, buf.ToText())
	}

	// The selection highlight: repaint the route over the label, then put the
	// label back on top, exactly like paintConnectorSelection does.
	path := ConnectorPath(&doc.Connectors[0], doc)
	r.RenderConnectorPathBetween(buf, path, conn.Style, conn.ArrowStart, conn.ArrowEnd,
		ColorSelected, a, b)
	r.RenderConnectorLabel(buf, path, conn.Label, ColorSelected)

	if n := strings.Count(buf.ToText(), "yes"); n != 1 {
		t.Errorf("the repainted highlight left %d copies of the label, want 1:\n%s", n, buf.ToText())
	}
	// The label's cells carry the selection colour now.
	for _, x := range []int{4, 5, 6} {
		if c, _ := buf.Get(x, 0); c.FGColor != ColorSelected {
			t.Errorf("label cell (%d,0) fg = %q, want the selection colour", x, c.FGColor)
		}
	}
}
