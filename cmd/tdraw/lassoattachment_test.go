package main

import (
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/juan/tdraw/internal/connector"
	"github.com/juan/tdraw/internal/model"
	"github.com/juan/tdraw/internal/render"
)

// absI returns the absolute value of v.
func absI(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

// nearAnyHead reports whether p sits within one cell of any collected
// arrowhead cell — the clearance band an arrowhead standing off a slanted
// border leaves between itself and the shape it points at.
func nearAnyHead(p connector.Pt, heads []connector.Pt) bool {
	for _, h := range heads {
		if absI(p.X-h.X)+absI(p.Y-h.Y) <= 1 {
			return true
		}
	}
	return false
}

// TestAppPartialLassoMoveKeepsConnectorsAttached is the regression test for
// the reported bug: lassoing the top group of a mermaid-imported diagram and
// moving it sheared the vertical connector lanes — a jump leg from a moved
// connection point to a stale lane corner drew as its two endpoints only,
// leaving the line broken in mid-air and the lane torn away from the boxes.
//
// The lasso here covers exactly the top four shapes, so every connector
// crossing the group's border has ONE endpoint moved: the move must keep the
// classification (both-endpoints-moved connectors translate their waypoints
// once; one-endpoint-moved connectors keep theirs), and every connector's
// route must still land on its connection points — asserted on the rendered
// cells, not on the raw waypoints.
func TestAppPartialLassoMoveKeepsConnectorsAttached(t *testing.T) {
	m, _, _, _, _ := appViewAt(t, filepath.Join("..", "..", "examples", "mermaid-advanced.mmd"), 220, 160)
	m = sendKey(t, m, "v")
	top := m.headerH

	// The top group of the diagram. Everything below stays behind, so the
	// connectors crossing the group's border have exactly one endpoint moved.
	groupNames := []string{"Request", "Authenticated?", "Login Page", "Route Request"}
	inGroup := make(map[string]bool)
	x0, y0, x1, y1 := 1<<30, 1<<30, -1, -1
	for _, name := range groupNames {
		s := findShapeByContent(t, m.doc, name)
		inGroup[s.ID] = true
		if s.X < x0 {
			x0 = s.X
		}
		if s.Y < y0 {
			y0 = s.Y
		}
		if s.X+s.Width > x1 {
			x1 = s.X + s.Width
		}
		if s.Y+s.Height > y1 {
			y1 = s.Y + s.Height
		}
	}

	// Snapshot the pre-move state: shape positions and connector waypoints.
	posBefore := make(map[string]model.Point, len(m.doc.Shapes))
	for _, s := range m.doc.Shapes {
		posBefore[s.ID] = model.Point{X: s.X, Y: s.Y}
	}
	wpsBefore := make(map[string][]model.Point, len(m.doc.Connectors))
	for _, c := range m.doc.Connectors {
		wpsBefore[c.ID] = append([]model.Point(nil), c.Waypoints...)
	}

	// Lasso exactly the group: press in blank space above it, drag across the
	// group, release.
	pressX, pressY := x0-3, max(0, y0-2)
	for x := pressX; x >= 1; x-- {
		if spotIsBlank(m.doc, x, pressY) {
			pressX = x
			break
		}
	}
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, pressX, pressY+top)
	m = sendMouse(t, m, tea.MouseActionMotion, tea.MouseButtonLeft, x1+3, y1+2+top)
	m = sendMouse(t, m, tea.MouseActionRelease, tea.MouseButtonLeft, x1+3, y1+2+top)
	if len(m.sel.SelectedIDs()) != len(groupNames) {
		t.Fatalf("lasso selected %d shapes, want exactly the %d-shape group", len(m.sel.SelectedIDs()), len(groupNames))
	}
	for _, id := range m.sel.SelectedIDs() {
		if !inGroup[id] {
			t.Fatalf("lasso selected %s, which is outside the top group", id)
		}
	}

	// Drag the group by (+6,+4): press on the already-selected Request circle
	// and move.
	req := findShapeByContent(t, m.doc, "Request")
	const dx, dy = 6, 4
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, req.X+req.Width/2, req.Y+req.Height/2+top)
	m = sendMouse(t, m, tea.MouseActionMotion, tea.MouseButtonLeft, req.X+req.Width/2+dx, req.Y+req.Height/2+dy+top)
	m = sendMouse(t, m, tea.MouseActionRelease, tea.MouseButtonLeft, req.X+req.Width/2+dx, req.Y+req.Height/2+dy+top)

	// The group moved by exactly the delta; every other shape stayed put.
	for _, s := range m.doc.Shapes {
		want := posBefore[s.ID]
		if inGroup[s.ID] {
			want.X += dx
			want.Y += dy
		}
		if s.X != want.X || s.Y != want.Y {
			t.Errorf("shape %q at (%d,%d), want (%d,%d)", strings.Join(s.Content, "|"), s.X, s.Y, want.X, want.Y)
		}
	}

	// Connector classification and segment attachment.
	oneMovedVerbatim := 0
	for i := range m.doc.Connectors {
		c := &m.doc.Connectors[i]
		fromMoved, toMoved := inGroup[c.FromShape], inGroup[c.ToShape]
		wps := wpsBefore[c.ID]
		if len(c.Waypoints) != len(wps) {
			t.Errorf("connector %s has %d waypoints, want %d", c.ID[:8], len(c.Waypoints), len(wps))
		} else {
			for j := range wps {
				got := c.Waypoints[j]
				if fromMoved && toMoved {
					// Both endpoints moved: the whole lane translates once.
					if got.X != wps[j].X+dx || got.Y != wps[j].Y+dy {
						t.Errorf("connector %s waypoint %d = %+v, want %+v (translated once)",
							c.ID[:8], j, got, model.Point{X: wps[j].X + dx, Y: wps[j].Y + dy})
					}
				} else if got != wps[j] {
					// Fewer endpoints moved: the stored lane is kept; the
					// route re-anchors at draw time instead.
					t.Errorf("connector %s waypoint %d = %+v, want the kept lane %+v", c.ID[:8], j, got, wps[j])
				}
			}
		}
		if c.Verbatim && len(wps) > 0 && fromMoved != toMoved {
			oneMovedVerbatim++
		}

		// The route lands on both connection points and no leg is a jump:
		// a jump leg renders as a bare pair of endpoints with the cells in
		// between missing — the broken-in-mid-air lane of the bug report.
		fs, ts := m.doc.GetShape(c.FromShape), m.doc.GetShape(c.ToShape)
		if fs == nil || ts == nil {
			continue
		}
		path := render.ConnectorPath(c, m.doc)
		if len(path) < 2 {
			t.Errorf("connector %s has no route", c.ID[:8])
			continue
		}
		fx, fy := fs.ConnectionPointWorldPos(c.FromPoint)
		tx, ty := ts.ConnectionPointWorldPos(c.ToPoint)
		if path[0].X != fx || path[0].Y != fy {
			t.Errorf("connector %s route starts at %v, want the from port (%d,%d)", c.ID[:8], path[0], fx, fy)
		}
		if last := path[len(path)-1]; last.X != tx || last.Y != ty {
			t.Errorf("connector %s route ends at %v, want the to port (%d,%d)", c.ID[:8], last, tx, ty)
		}
		for j := 0; j+1 < len(path); j++ {
			a, b := path[j], path[j+1]
			ddx, ddy := b.X-a.X, b.Y-a.Y
			if ddx != 0 && ddy != 0 && absI(ddx) != absI(ddy) {
				t.Errorf("connector %s segment %d jumps %v->%v: the sheared leg was not recomputed", c.ID[:8], j, a, b)
			}
		}
	}
	if oneMovedVerbatim == 0 {
		t.Fatal("the move sheared no verbatim connector's single endpoint — the test proves nothing")
	}

	// Rendered cells: every connection point carries ink, and every solid
	// unlabelled connector's route is unbroken from port to port. (Labelled
	// and dashed routes break their own cells by design and are skipped.)
	// An arrowhead standing clear of a slanted border blanks the cells between
	// itself and the shape, so the head's cell counts as the ink landing on
	// the connection point, and cells within one of a head are exempt from
	// the unbroken-line walk — a sheared jump leg, by contrast, leaves a run
	// of blanks far from any head.
	buf := render.NewCellBuffer(m.doc.Width, m.doc.Height)
	r := render.NewRenderer()
	r.RenderDocument(buf, m.doc, nil)
	r.RenderConnectors(buf, m.doc)
	for i := range m.doc.Connectors {
		c := &m.doc.Connectors[i]
		fs, ts := m.doc.GetShape(c.FromShape), m.doc.GetShape(c.ToShape)
		if fs == nil || ts == nil {
			continue
		}
		path := render.ConnectorPath(c, m.doc)
		fx, fy := fs.ConnectionPointWorldPos(c.FromPoint)
		tx, ty := ts.ConnectionPointWorldPos(c.ToPoint)
		var heads []connector.Pt
		for _, end := range []struct {
			pt      [2]int
			shape   *model.Shape
			atStart bool
			arrow   bool
		}{
			{[2]int{fx, fy}, fs, true, c.ArrowStart},
			{[2]int{tx, ty}, ts, false, c.ArrowEnd},
		} {
			// The arrowhead's cell, when the end carries one: where the head
			// stands clear of a slant, it is the ink that lands on the port.
			var head connector.Pt
			hasHead := false
			if end.arrow && len(path) >= 2 {
				if hp, ok := r.RouteArrowHead(path, end.atStart, end.shape); ok {
					head, hasHead = hp, true
					heads = append(heads, hp)
				}
			}
			if cell, ok := buf.Get(end.pt[0], end.pt[1]); ok && !cell.Blank() {
				continue
			}
			if hasHead {
				if hc, _ := buf.Get(head.X, head.Y); !hc.Blank() {
					continue
				}
			}
			t.Errorf("connector %s: the cell at connection point (%d,%d) is blank — the line does not land on it",
				c.ID[:8], end.pt[0], end.pt[1])
		}
		if c.Label != "" || c.Style != model.ConnectorSolid {
			continue
		}
		for j := 0; j+1 < len(path); j++ {
			p, q := path[j], path[j+1]
			sdx, sdy := 0, 0
			if q.X > p.X {
				sdx = 1
			} else if q.X < p.X {
				sdx = -1
			}
			if q.Y > p.Y {
				sdy = 1
			} else if q.Y < p.Y {
				sdy = -1
			}
			for {
				if cell, ok := buf.Get(p.X, p.Y); ok && cell.Blank() && !nearAnyHead(p, heads) {
					t.Errorf("connector %s segment %d leaves (%d,%d) blank — the line is broken:\n%s",
						c.ID[:8], j, p.X, p.Y, buf.ToText())
					break
				}
				if p.X == q.X && p.Y == q.Y {
					break
				}
				p.X += sdx
				p.Y += sdy
			}
		}
	}

	// One undo restores the whole gesture: shapes and waypoints together.
	m = sendKey(t, m, "ctrl+z")
	for id, p := range posBefore {
		s := m.doc.GetShape(id)
		if s == nil || s.X != p.X || s.Y != p.Y {
			t.Errorf("after undo, shape %s at %+v, want (%d,%d)", id[:8], s, p.X, p.Y)
		}
	}
	for id, wps := range wpsBefore {
		c := m.doc.GetConnector(id)
		if c == nil {
			t.Fatalf("after undo, connector %s disappeared", id[:8])
		}
		if len(c.Waypoints) != len(wps) {
			t.Errorf("after undo, connector %s has %d waypoints, want %d", id[:8], len(c.Waypoints), len(wps))
			continue
		}
		for j := range wps {
			if c.Waypoints[j] != wps[j] {
				t.Errorf("after undo, connector %s waypoint %d = %+v, want %+v", id[:8], j, c.Waypoints[j], wps[j])
			}
		}
	}
}

// TestAppConnectorLabelVisibleWhileSelected covers the reported bug that a
// connector's text disappears when it is selected with the v tool: the
// selection highlight repaints the route after the batch render's label pass
// and used to leave the label cells as plain line glyphs. The label must be
// on the canvas at the cells the label pass placed it, while the connector is
// selected.
func TestAppConnectorLabelVisibleWhileSelected(t *testing.T) {
	m, _, _, _, _ := appViewAt(t, filepath.Join("..", "..", "examples", "mermaid-advanced.mmd"), 220, 160)
	m = sendKey(t, m, "v")

	// The Authenticated? -> Login Page edge carries the "No" label.
	connID := ""
	for i := range m.doc.Connectors {
		if m.doc.Connectors[i].Label == "No" {
			connID = m.doc.Connectors[i].ID
			break
		}
	}
	if connID == "" {
		t.Fatal("the example has no labelled connector")
	}
	c := m.doc.GetConnector(connID)
	path := render.ConnectorPath(c, m.doc)

	// Find where the label pass placed the label: scan the rows around the
	// connector's own route for the text. The diagram's other "No" label sits
	// far below the scan window, so the run found here is this connector's.
	buf := render.NewCellBuffer(m.doc.Width, m.doc.Height)
	r := render.NewRenderer()
	r.RenderDocument(buf, m.doc, nil)
	r.RenderConnectors(buf, m.doc)
	minY, maxY := path[0].Y, path[0].Y
	for _, p := range path {
		if p.Y < minY {
			minY = p.Y
		}
		if p.Y > maxY {
			maxY = p.Y
		}
	}
	type labelCell struct {
		x, y int
		rn   rune
	}
	var cells []labelCell
	for y := minY - 3; y <= maxY+3; y++ {
		for x := 0; x+1 < m.doc.Width; x++ {
			c1, ok1 := buf.Get(x, y)
			c2, ok2 := buf.Get(x+1, y)
			if ok1 && ok2 && c1.Rune == 'N' && c2.Rune == 'o' {
				cells = append(cells, labelCell{x, y, 'N'}, labelCell{x + 1, y, 'o'})
			}
		}
	}
	if len(cells) == 0 {
		t.Fatal("the label pass did not place the No label near its connector")
	}

	// Select the connector by clicking its line.
	mid := path[len(path)/2]
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, mid.X, mid.Y+m.headerH)
	m = sendMouse(t, m, tea.MouseActionRelease, tea.MouseButtonLeft, mid.X, mid.Y+m.headerH)
	if m.sel.SelectedConnectorID() != connID {
		t.Fatalf("selected connector = %q, want %q", m.sel.SelectedConnectorID(), connID)
	}

	// The label cells must still carry the label while the connector is
	// selected: the highlight's route repaint covers them, so the label has
	// to be repainted on top of it.
	view := trimRightLines(strings.Split(stripANSI(m.View()), "\n"))
	for _, lc := range cells {
		row := view[m.headerH+lc.y]
		rs := []rune(row)
		var got rune
		if lc.x < len(rs) {
			got = rs[lc.x]
		}
		if got != lc.rn {
			t.Errorf("label cell (%d,%d) = %q while the connector is selected, want %q — the highlight erased the label:\n%s",
				lc.x, lc.y, got, lc.rn, row)
		}
	}
}

// TestAppConnectorLabelEditAppliesWhileSelected covers the second reported
// symptom: after typing a label in the connector panel and applying it, the
// text did not show on the canvas until the connector was deselected — the
// selection highlight erased it. The label must appear as soon as the edit is
// applied and the panel is closed, while the connector stays selected.
func TestAppConnectorLabelEditAppliesWhileSelected(t *testing.T) {
	m, _, _, _, canvasH := appViewAt(t, filepath.Join("..", "..", "examples", "mermaid-advanced.mmd"), 220, 160)
	m = sendKey(t, m, "v")

	connID := ""
	for i := range m.doc.Connectors {
		if m.doc.Connectors[i].Label == "No" {
			connID = m.doc.Connectors[i].ID
			break
		}
	}
	if connID == "" {
		t.Fatal("the example has no labelled connector")
	}

	// Select the connector, open its panel, and replace the label with one
	// that only fits INLINE on the route's track — the placement the
	// highlight repaint used to erase.
	c := m.doc.GetConnector(connID)
	path := render.ConnectorPath(c, m.doc)
	mid := path[len(path)/2]
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, mid.X, mid.Y+m.headerH)
	m = sendMouse(t, m, tea.MouseActionRelease, tea.MouseButtonLeft, mid.X, mid.Y+m.headerH)
	if m.sel.SelectedConnectorID() != connID {
		t.Fatalf("selected connector = %q, want %q", m.sel.SelectedConnectorID(), connID)
	}

	m = sendKey(t, m, "s")
	if m.insp == nil || m.insp.connID != connID {
		t.Fatal("the connector panel did not open for the selected connector")
	}
	for i := 0; i < 4; i++ {
		m = sendKey(t, m, "down")
	}
	m = sendKey(t, m, "enter")
	if !m.insp.labelEdit {
		t.Fatal("enter did not start editing the label")
	}
	// The edit buffer starts out holding the connector's existing label:
	// clear it before typing the replacement.
	for range m.insp.labelBuf {
		m = sendKey(t, m, "backspace")
	}
	m = typeRunes(t, m, "failed")
	m = sendKey(t, m, "enter")
	if got := m.doc.GetConnector(connID).Label; got != "failed" {
		t.Fatalf("label = %q, want %q", got, "failed")
	}

	// Close the panel: the connector stays selected, and the new label must
	// be on the canvas right away. Only canvas rows count — the tool bar and
	// status bar sit outside them.
	m = sendKey(t, m, "esc")
	if m.insp != nil {
		t.Fatal("esc did not close the panel")
	}
	if m.sel.SelectedConnectorID() != connID {
		t.Fatalf("closing the panel deselected the connector (%q)", m.sel.SelectedConnectorID())
	}
	view := trimRightLines(strings.Split(stripANSI(m.View()), "\n"))
	found := false
	for y := m.headerH; y < m.headerH+canvasH && y < len(view); y++ {
		if strings.Contains(view[y], "failed") {
			found = true
			break
		}
	}
	if !found {
		t.Errorf("the applied label is not on the canvas while the connector is selected:\n%s",
			strings.Join(view, "\n"))
	}
}
