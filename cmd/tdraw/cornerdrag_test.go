package main

import (
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/juan/tdraw/internal/connector"
	"github.com/juan/tdraw/internal/fileio"
	"github.com/juan/tdraw/internal/model"
	"github.com/juan/tdraw/internal/render"
)

// cornerDragApp builds an app with two offset rectangles and an auto-routed
// connector between their facing sides — the same geometry the select tool's
// corner-drag tests use — and returns it with the header height captured. The
// route is an L with computed bends, so the connector has corners to grab.
func cornerDragApp(t *testing.T) (*appModel, int) {
	t.Helper()
	m := newApp(t)
	a := model.NewShape(model.ShapeRect, 2, 2, 5, 4)
	b := model.NewShape(model.ShapeRect, 14, 8, 5, 4)
	m.doc.AddShape(a)
	m.doc.AddShape(b)
	m.doc.AddConnector(model.NewConnector(a.ID, 1, b.ID, 3))
	m = sendKey(t, m, "v")
	_ = m.View() // paints once so headerH is set
	return m, m.headerH
}

// lineGrabCell returns a cell on the connector's route that is neither an
// endpoint nor a corner, so a click there selects the connector without
// grabbing a handle.
func lineGrabCell(path []connector.Pt) connector.Pt {
	corners := make(map[connector.Pt]bool)
	for _, c := range render.ConnectorCorners(path) {
		corners[c] = true
	}
	for i := 0; i+1 < len(path); i++ {
		a, b := path[i], path[i+1]
		for x, y := a.X, a.Y; ; {
			p := connector.Pt{X: x, Y: y}
			if p != path[0] && p != path[len(path)-1] && !corners[p] {
				return p
			}
			if x == b.X && y == b.Y {
				break
			}
			if x != b.X {
				if x < b.X {
					x++
				} else {
					x--
				}
			}
			if y != b.Y {
				if y < b.Y {
					y++
				} else {
					y--
				}
			}
		}
	}
	return path[len(path)/2]
}

// canvasCell returns the rune at world (x, y) in a rendered view, where the
// canvas starts on screen row top.
func canvasCell(t *testing.T, view []string, top, x, y int) rune {
	t.Helper()
	row := view[top+y]
	rs := []rune(row)
	if x < 0 || x >= len(rs) {
		return 0
	}
	return rs[x]
}

// TestAppCornerDragIsOneUndoStep covers the undo contract of the corner drag:
// the capture of a computed bend on the press and the move of the drag are ONE
// transaction — a single Ctrl+Z restores the waypoint list and the route the
// connector had before the grab.
func TestAppCornerDragIsOneUndoStep(t *testing.T) {
	m, top := cornerDragApp(t)
	c := &m.doc.Connectors[0]
	path0 := render.ConnectorPath(c, m.doc)
	corners := render.ConnectorCorners(path0)
	if len(corners) == 0 {
		t.Fatal("the auto-routed connector has no corners — the test proves nothing")
	}
	target := corners[0]

	// Click the bare line to select the connector.
	grab := lineGrabCell(path0)
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, grab.X, grab.Y+top)
	m = sendMouse(t, m, tea.MouseActionRelease, tea.MouseButtonLeft, grab.X, grab.Y+top)
	if m.sel.SelectedConnectorID() != c.ID {
		t.Fatalf("selected connector = %q, want %q", m.sel.SelectedConnectorID(), c.ID)
	}

	// Drag the computed corner.
	const dx, dy = 3, 2
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, target.X, target.Y+top)
	m = sendMouse(t, m, tea.MouseActionMotion, tea.MouseButtonLeft, target.X+dx, target.Y+dy+top)
	m = sendMouse(t, m, tea.MouseActionRelease, tea.MouseButtonLeft, target.X+dx, target.Y+dy+top)

	c = m.doc.GetConnector(c.ID)
	if len(c.Waypoints) != 1 || c.Waypoints[0] != (model.Point{X: target.X + dx, Y: target.Y + dy}) {
		t.Fatalf("waypoints = %+v, want the bend captured at (%d,%d)", c.Waypoints, target.X+dx, target.Y+dy)
	}

	// One Ctrl+Z undoes the whole gesture: the captured bend is gone and the
	// route is exactly what it was before the grab.
	m = sendKey(t, m, "ctrl+z")
	c = m.doc.GetConnector(c.ID)
	if len(c.Waypoints) != 0 {
		t.Errorf("after undo, waypoints = %+v, want none", c.Waypoints)
	}
	if got := render.ConnectorPath(c, m.doc); !reflect.DeepEqual(got, path0) {
		t.Errorf("after undo, route = %v, want the original %v", got, path0)
	}
}

// TestAppCornerHandleMarkersOnlyWhenSelected covers the visual contract of the
// corner handles: while a connector is selected, EVERY corner of its drawn
// route carries the '+' handle marker — including router-computed bends that
// are not stored waypoints — and no corner carries one while the connector is
// not selected.
func TestAppCornerHandleMarkersOnlyWhenSelected(t *testing.T) {
	m, top := cornerDragApp(t)
	c := &m.doc.Connectors[0]
	path := render.ConnectorPath(c, m.doc)
	corners := render.ConnectorCorners(path)
	if len(corners) == 0 {
		t.Fatal("the auto-routed connector has no corners — the test proves nothing")
	}

	// Unselected: no corner handle on any corner cell.
	view0 := trimRightLines(strings.Split(stripANSI(m.View()), "\n"))
	for _, p := range corners {
		if rn := canvasCell(t, view0, top, p.X, p.Y); rn == '+' {
			t.Errorf("corner handle painted at (%d,%d) while the connector is unselected:\n%s",
				p.X, p.Y, strings.Join(view0, "\n"))
		}
	}

	// Select the connector by clicking its bare line.
	grab := lineGrabCell(path)
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, grab.X, grab.Y+top)
	m = sendMouse(t, m, tea.MouseActionRelease, tea.MouseButtonLeft, grab.X, grab.Y+top)
	if m.sel.SelectedConnectorID() != c.ID {
		t.Fatalf("selected connector = %q, want %q", m.sel.SelectedConnectorID(), c.ID)
	}

	// Selected: every corner of the drawn route carries the handle.
	view1 := trimRightLines(strings.Split(stripANSI(m.View()), "\n"))
	for _, p := range corners {
		if rn := canvasCell(t, view1, top, p.X, p.Y); rn != '+' {
			t.Errorf("corner handle missing at (%d,%d) while the connector is selected (cell %q):\n%s",
				p.X, p.Y, string(rn), strings.Join(view1, "\n"))
		}
	}
}

// TestAppCornerDragSurvivesSaveLoad covers the persistence of a moved corner:
// the capture stores plain waypoints on the auto-routed connector (Verbatim
// stays false), the saved document round-trips them, and the loaded route is
// the reshaped route the user dragged the corner to.
func TestAppCornerDragSurvivesSaveLoad(t *testing.T) {
	m, top := cornerDragApp(t)
	c := &m.doc.Connectors[0]
	path := render.ConnectorPath(c, m.doc)
	corners := render.ConnectorCorners(path)
	if len(corners) == 0 {
		t.Fatal("the auto-routed connector has no corners — the test proves nothing")
	}
	target := corners[0]

	// Select and drag the corner.
	grab := lineGrabCell(path)
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, grab.X, grab.Y+top)
	m = sendMouse(t, m, tea.MouseActionRelease, tea.MouseButtonLeft, grab.X, grab.Y+top)
	const dx, dy = 3, 2
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, target.X, target.Y+top)
	m = sendMouse(t, m, tea.MouseActionMotion, tea.MouseButtonLeft, target.X+dx, target.Y+dy+top)
	m = sendMouse(t, m, tea.MouseActionRelease, tea.MouseButtonLeft, target.X+dx, target.Y+dy+top)

	c = m.doc.GetConnector(c.ID)
	if len(c.Waypoints) != 1 || c.Waypoints[0] != (model.Point{X: target.X + dx, Y: target.Y + dy}) {
		t.Fatalf("waypoints = %+v, want the bend captured at (%d,%d)", c.Waypoints, target.X+dx, target.Y+dy)
	}
	if c.Verbatim {
		t.Fatal("capturing a computed bend must leave Verbatim false")
	}
	wantPath := render.ConnectorPath(c, m.doc)

	// Save and reload: the moved corner and the reshaped route survive.
	path0 := filepath.Join(t.TempDir(), "reshaped.tdraw")
	if err := fileio.Save(path0, m.doc); err != nil {
		t.Fatalf("save: %v", err)
	}
	loaded, err := fileio.Load(path0)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	lc := loaded.GetConnector(c.ID)
	if lc == nil {
		t.Fatal("the connector disappeared on reload")
	}
	if !reflect.DeepEqual(lc.Waypoints, c.Waypoints) {
		t.Errorf("loaded waypoints = %+v, want %+v", lc.Waypoints, c.Waypoints)
	}
	if lc.Verbatim {
		t.Error("the reloaded connector must stay auto-routed (Verbatim false)")
	}
	if got := render.ConnectorPath(lc, loaded); !reflect.DeepEqual(got, wantPath) {
		t.Errorf("loaded route = %v, want the reshaped route %v", got, wantPath)
	}
}
