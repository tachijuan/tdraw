package main

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/juan/tdraw/internal/connector"
)

// lineGlyphSet lists every rune the connector renderer can draw a line with,
// box-drawing or ASCII.
const lineGlyphSet = "─│┌┐└┘├┤┬┴/\\-|+"

// TestAppConnectorEndpointDragPreview verifies that dragging an endpoint of a
// selected connector draws a live route that follows the cursor, and that the
// drag still re-attaches the endpoint on release.
func TestAppConnectorEndpointDragPreview(t *testing.T) {
	m := newApp(t)
	drawRectAt(t, m, 2, 3, 8, 8) // a: world (2,2) 7x6
	b := drawRectAt(t, m, 20, 3, 26, 8)
	c := drawRectAt(t, m, 20, 12, 26, 18)

	// Connect a -> b: the same mouse sequence as TestAppConnectorReattach.
	m = sendKey(t, m, "c")
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 8, 5)
	m = sendMouse(t, m, tea.MouseActionMotion, tea.MouseButtonLeft, 15, 5)
	m = sendMouse(t, m, tea.MouseActionRelease, tea.MouseButtonLeft, 20, 5)
	if len(m.doc.Connectors) != 1 {
		t.Fatalf("connectors = %d, want 1", len(m.doc.Connectors))
	}
	conn := m.doc.Connectors[0]
	if conn.ToShape != b.ID {
		t.Fatalf("connector targets %q, want %q", conn.ToShape, b.ID)
	}
	connID := conn.ID

	// Select the connector in select mode by clicking its line.
	m = sendKey(t, m, "v")
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 13, 5) // world (13,4)
	m = sendMouse(t, m, tea.MouseActionRelease, tea.MouseButtonLeft, 13, 5)
	if m.sel.SelectedConnectorID() != connID {
		t.Fatalf("connector not selected: %q", m.sel.SelectedConnectorID())
	}

	viewBefore := stripANSI(m.View())

	// Press on the `to` endpoint (b's left edge, world (20,5)) and drag it
	// down towards c.
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 20, 6)
	if !m.sel.IsConnectorDragging() {
		t.Fatal("endpoint drag did not start")
	}
	m = sendMouse(t, m, tea.MouseActionMotion, tea.MouseButtonLeft, 20, 15) // world (20,14)

	// The live preview route must exist and start at the fixed endpoint.
	path := m.sel.ConnectorDragPreviewPath(m.doc)
	if len(path) < 2 {
		t.Fatalf("preview path = %v, want a live route with at least 2 points", path)
	}
	live := m.doc.GetConnector(connID)
	if live == nil {
		t.Fatal("connector disappeared mid-drag")
	}
	a := m.doc.GetShape(live.FromShape)
	if a == nil {
		t.Fatal("anchor shape missing")
	}
	ax, ay := a.ConnectionPointWorldPos(live.FromPoint)
	anchor := connector.Pt{X: ax, Y: ay}
	if path[0] != anchor {
		t.Errorf("preview path starts at %v, want the anchor %v", path[0], anchor)
	}

	// The route must end at the snap target when one exists, otherwise at the
	// raw cursor position.
	last := path[len(path)-1]
	if sx, sy, ok := m.sel.ConnectorDragPreview(); ok {
		if last != (connector.Pt{X: sx, Y: sy}) {
			t.Errorf("preview path ends at %v, want the snap target (%d,%d)", last, sx, sy)
		}
	} else if last != (connector.Pt{X: 20, Y: 14}) {
		t.Errorf("preview path ends at %v, want the cursor (20,14)", last)
	}

	// The rendered frame must show the preview: it gains line characters, and
	// the preview path's own cells must be drawn as line glyphs.
	viewDuring := stripANSI(m.View())
	if countGlyphs(viewDuring, lineGlyphSet) <= countGlyphs(viewBefore, lineGlyphSet) {
		t.Errorf("endpoint drag added no line glyphs to the frame:\nbefore:\n%s\nduring:\n%s", viewBefore, viewDuring)
	}
	if n := previewPathGlyphCells(viewDuring, m, path); n == 0 {
		t.Errorf("no cell of the preview path drew a line glyph:\n%s", viewDuring)
	}

	// Releasing must still re-attach the endpoint, and end the preview.
	m = sendMouse(t, m, tea.MouseActionRelease, tea.MouseButtonLeft, 20, 15)
	after := m.doc.GetConnector(connID)
	if after == nil {
		t.Fatal("connector disappeared")
	}
	if after.ToShape != c.ID {
		t.Errorf("connector re-attached to %q, want %q", after.ToShape, c.ID)
	}
	if p := m.sel.ConnectorDragPreviewPath(m.doc); p != nil {
		t.Errorf("preview path = %v after release, want nil", p)
	}
}

// TestAppConnectorWaypointDragRendersLive verifies the reroute through a
// dragged waypoint is visible in the frame while the drag is in progress.
func TestAppConnectorWaypointDragRendersLive(t *testing.T) {
	m := newApp(t)
	drawRectAt(t, m, 2, 3, 8, 8)
	drawRectAt(t, m, 20, 3, 26, 8)

	m = sendKey(t, m, "c")
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 8, 5)
	m = sendMouse(t, m, tea.MouseActionMotion, tea.MouseButtonLeft, 15, 5)
	m = sendMouse(t, m, tea.MouseActionRelease, tea.MouseButtonLeft, 20, 5)
	if len(m.doc.Connectors) != 1 {
		t.Fatalf("connectors = %d, want 1", len(m.doc.Connectors))
	}
	connID := m.doc.Connectors[0].ID

	m = sendKey(t, m, "v")
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 13, 5) // select
	if m.sel.SelectedConnectorID() != connID {
		t.Fatal("connector not selected")
	}

	viewBefore := stripANSI(m.View())

	// Double-click the bare line: a waypoint is created at the click position
	// and dragging it immediately re-routes the line.
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 13, 5)
	if !m.sel.IsConnectorDragging() {
		t.Fatal("waypoint drag did not start")
	}
	m = sendMouse(t, m, tea.MouseActionMotion, tea.MouseButtonLeft, 13, 11) // world (13,10)

	conn := m.doc.GetConnector(connID)
	if conn == nil || len(conn.Waypoints) != 1 {
		t.Fatalf("waypoint not recorded live: %+v", conn)
	}
	// The frame must now route through the waypoint, adding line characters.
	viewDuring := stripANSI(m.View())
	if countGlyphs(viewDuring, lineGlyphSet) <= countGlyphs(viewBefore, lineGlyphSet) {
		t.Errorf("waypoint drag did not change the rendered route:\nbefore:\n%s\nduring:\n%s", viewBefore, viewDuring)
	}
	// The waypoint cell itself carries a line glyph while dragging.
	hdr := m.headerH
	if hdr < 1 {
		hdr = 1
	}
	lines := strings.Split(viewDuring, "\n")
	if hdr+10 < len(lines) {
		rs := []rune(lines[hdr+10])
		if 13 >= len(rs) || !strings.ContainsRune(lineGlyphSet, rs[13]) {
			t.Errorf("waypoint cell (%d,%d) has no line glyph: %q", 13, 10, lines[hdr+10])
		}
	} else {
		t.Errorf("frame too short to contain the waypoint at y=10")
	}
}

// countGlyphs counts the runes of s that appear in set.
func countGlyphs(s, set string) int {
	n := 0
	for _, r := range s {
		if strings.ContainsRune(set, r) {
			n++
		}
	}
	return n
}

// previewPathGlyphCells counts how many cells of a world-coordinate preview
// path are drawn as line glyphs in the stripped view.
func previewPathGlyphCells(view string, m *appModel, path []connector.Pt) int {
	lines := strings.Split(view, "\n")
	hdr := m.headerH
	if hdr < 1 {
		hdr = 1
	}
	n := 0
	for _, p := range expandPreviewPath(path) {
		y := hdr + p.Y
		if y < 0 || y >= len(lines) {
			continue
		}
		rs := []rune(lines[y])
		if p.X < 0 || p.X >= len(rs) {
			continue
		}
		if strings.ContainsRune(lineGlyphSet, rs[p.X]) {
			n++
		}
	}
	return n
}

// expandPreviewPath walks a corner-point route one cell at a time.
func expandPreviewPath(path []connector.Pt) []connector.Pt {
	var out []connector.Pt
	for _, seg := range connector.Segments(path) {
		x, y := seg.From.X, seg.From.Y
		out = append(out, connector.Pt{X: x, Y: y})
		for x != seg.To.X || y != seg.To.Y {
			if x != seg.To.X {
				if x < seg.To.X {
					x++
				} else {
					x--
				}
			}
			if y != seg.To.Y {
				if y < seg.To.Y {
					y++
				} else {
					y--
				}
			}
			out = append(out, connector.Pt{X: x, Y: y})
		}
	}
	return out
}
