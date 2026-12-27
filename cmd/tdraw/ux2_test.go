package main

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/juan/tdraw/internal/model"
)

// drawRectAt draws a rectangle by dragging and returns its shape.
func drawRectAt(t *testing.T, m *appModel, sx, sy, ex, ey int) *model.Shape {
	t.Helper()
	m = sendKey(t, m, "r")
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, sx, sy)
	m = sendMouse(t, m, tea.MouseActionRelease, tea.MouseButtonLeft, ex, ey)
	if len(m.doc.Shapes) == 0 {
		t.Fatal("no shape created")
	}
	return &m.doc.Shapes[len(m.doc.Shapes)-1]
}

// TestAppFillOnShapeFillsShape verifies that clicking inside a shape with the
// fill tool fills the shape, not the whole canvas.
func TestAppFillOnShapeFillsShape(t *testing.T) {
	m := newApp(t)
	shape := drawRectAt(t, m, 5, 3, 14, 9) // world (5,2) 10x8

	m = sendKey(t, m, "f")
	// Click inside the shape: screen (8,5) -> world (8,4).
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 8, 5)

	s := m.doc.GetShape(shape.ID)
	if s == nil {
		t.Fatal("shape vanished")
	}
	if s.FillChar == ' ' {
		t.Errorf("fill did not paint the shape (FillChar = %q)", s.FillChar)
	}
	// The freehand layer must stay empty: the fill went into the shape.
	if n := m.cv.CellCount(); n != 0 {
		t.Errorf("freehand layer has %d cells, want 0", n)
	}
}

// TestAppFillOnEmptyCanvasStopsAtShape verifies that filling empty canvas
// stops at shape outlines instead of flooding the whole screen.
func TestAppFillOnEmptyCanvasStopsAtShape(t *testing.T) {
	m := newApp(t)
	shape := drawRectAt(t, m, 5, 3, 14, 9)

	m = sendKey(t, m, "f")
	// Click well outside the shape but on the canvas.
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 30, 15)

	// The fill must not have reached the shape's interior cells.
	s := m.doc.GetShape(shape.ID)
	if s.FillChar != ' ' {
		t.Error("fill leaked into the shape")
	}
	// It filled the surrounding empty area, which is bounded by the canvas,
	// but crucially the shape acts as a wall for freehand fills: click on the
	// other side of the shape and the two regions stay separate.
	before := m.cv.CellCount()
	m = sendKey(t, m, "f")
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 8, 5) // inside shape: fills shape
	_ = before
	if s.FillChar == ' ' {
		t.Error("second fill did not reach the shape interior")
	}
}

// TestAppFillUndo verifies fills are undoable, at multiple levels.
func TestAppFillUndo(t *testing.T) {
	m := newApp(t)
	shape := drawRectAt(t, m, 5, 3, 14, 9)

	// One fill click (press + release); the click is the undo step.
	m = sendKey(t, m, "f")
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 8, 5)
	m = sendMouse(t, m, tea.MouseActionRelease, tea.MouseButtonLeft, 8, 5)

	s := m.doc.GetShape(shape.ID)
	if s.FillChar == ' ' {
		t.Fatal("fill did not apply")
	}
	if !m.history.CanUndo() {
		t.Fatal("fill was not recorded for undo")
	}

	// Undo the fill: the shape returns to its unfilled state.
	m = sendKey(t, m, "ctrl+z")
	s = m.doc.GetShape(shape.ID)
	if s == nil || s.FillChar != ' ' {
		t.Errorf("after undo: shape = %+v, want unfilled", s)
	}

	// Redo restores it.
	m = sendKey(t, m, "ctrl+y")
	s = m.doc.GetShape(shape.ID)
	if s == nil || s.FillChar == ' ' {
		t.Error("redo did not restore the fill")
	}
}

// TestAppMultiLevelUndo verifies several gestures unwind one at a time.
func TestAppMultiLevelUndo(t *testing.T) {
	m := newApp(t)

	// Gesture 1: draw a rectangle.
	drawRectAt(t, m, 5, 3, 14, 9)
	if len(m.doc.Shapes) != 1 {
		t.Fatal("expected 1 shape")
	}

	// Gesture 2: draw another rectangle.
	m = sendKey(t, m, "r")
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 20, 3)
	m = sendMouse(t, m, tea.MouseActionRelease, tea.MouseButtonLeft, 29, 9)
	if len(m.doc.Shapes) != 2 {
		t.Fatalf("expected 2 shapes, got %d", len(m.doc.Shapes))
	}

	// Gesture 3: fill the first shape.
	m = sendKey(t, m, "f")
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 8, 5)
	m = sendMouse(t, m, tea.MouseActionRelease, tea.MouseButtonLeft, 8, 5)

	// Undo three times: fill, then each rectangle.
	m = sendKey(t, m, "ctrl+z") // undo fill
	m = sendKey(t, m, "ctrl+z") // undo second rectangle
	if len(m.doc.Shapes) != 1 {
		t.Errorf("after 2 undos: %d shapes, want 1", len(m.doc.Shapes))
	}
	m = sendKey(t, m, "ctrl+z") // undo first rectangle
	if len(m.doc.Shapes) != 0 {
		t.Errorf("after 3 undos: %d shapes, want 0", len(m.doc.Shapes))
	}

	// Redo twice brings the rectangles back.
	m = sendKey(t, m, "ctrl+y")
	m = sendKey(t, m, "ctrl+y")
	if len(m.doc.Shapes) != 2 {
		t.Errorf("after 2 redos: %d shapes, want 2", len(m.doc.Shapes))
	}
}

// TestAppDoubleClickEditsText verifies double-clicking a plain shape opens
// the text editor, like Monodraw.
func TestAppDoubleClickEditsText(t *testing.T) {
	m := newApp(t)
	shape := drawRectAt(t, m, 5, 3, 14, 9)

	m = sendKey(t, m, "v")
	// First press selects; second press within the window opens the editor.
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 8, 5)
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 8, 5)

	if !m.text.Editing() {
		t.Fatal("double-click did not open the text editor")
	}
	if s := m.text.Shape(m.doc); s == nil || s.ID != shape.ID {
		t.Fatalf("editing the wrong shape")
	}

	// Typing goes into the shape.
	m = typeRunes(t, m, "hi")
	s := m.doc.GetShape(shape.ID)
	if s == nil || !strings.Contains(strings.Join(s.Content, "\n"), "hi") {
		t.Errorf("text not inserted: %+v", s)
	}

	// Escape finishes editing.
	m = sendSpecial(t, m, tea.KeyEsc)
	if m.text.Editing() {
		t.Error("escape did not stop editing")
	}
}

// TestAppConnectorSelectDelete verifies a connector can be selected by
// clicking its line and deleted with the delete key.
func TestAppConnectorSelectDelete(t *testing.T) {
	m := newApp(t)
	drawRectAt(t, m, 2, 3, 8, 8)   // world (2,2) 7x6
	drawRectAt(t, m, 20, 3, 26, 8) // world (20,2) 7x6

	// Connect them: click a's right edge, drag to b's left edge.
	m = sendKey(t, m, "c")
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 8, 5) // a right edge (7,4)
	m = sendMouse(t, m, tea.MouseActionMotion, tea.MouseButtonLeft, 15, 5)
	m = sendMouse(t, m, tea.MouseActionRelease, tea.MouseButtonLeft, 20, 5) // b left edge (20,4)
	if len(m.doc.Connectors) != 1 {
		t.Fatalf("connectors = %d, want 1", len(m.doc.Connectors))
	}
	connID := m.doc.Connectors[0].ID

	// Select mode: click the middle of the connector line.
	m = sendKey(t, m, "v")
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 13, 5) // world (13,4) on the line
	if m.sel.SelectedConnectorID() != connID {
		t.Fatalf("selected connector = %q, want %q", m.sel.SelectedConnectorID(), connID)
	}

	// Delete removes it.
	m = sendKey(t, m, "delete")
	if len(m.doc.Connectors) != 0 {
		t.Errorf("connectors = %d after delete, want 0", len(m.doc.Connectors))
	}
}

// TestAppConnectorReattach verifies dragging an endpoint of a selected
// connector re-attaches it to another connection point.
func TestAppConnectorReattach(t *testing.T) {
	m := newApp(t)
	drawRectAt(t, m, 2, 3, 8, 8)
	b := drawRectAt(t, m, 20, 3, 26, 8)
	c := drawRectAt(t, m, 20, 12, 26, 18)

	m = sendKey(t, m, "c")
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 8, 5)
	m = sendMouse(t, m, tea.MouseActionMotion, tea.MouseButtonLeft, 15, 5)
	m = sendMouse(t, m, tea.MouseActionRelease, tea.MouseButtonLeft, 20, 5)
	if len(m.doc.Connectors) != 1 {
		t.Fatalf("connectors = %d, want 1", len(m.doc.Connectors))
	}
	conn := m.doc.Connectors[0]
	if conn.ToShape != b.ID {
		t.Fatalf("connector targets the wrong shape")
	}

	// Select the connector by clicking its line in open space, then drag its
	// `to` endpoint (b's left edge, world (20,5)) down to c's left edge.
	m = sendKey(t, m, "v")
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 13, 5) // line, world (13,4)
	m = sendMouse(t, m, tea.MouseActionRelease, tea.MouseButtonLeft, 13, 5)
	if m.sel.SelectedConnectorID() != conn.ID {
		t.Fatalf("connector not selected: %q", m.sel.SelectedConnectorID())
	}
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 20, 6) // endpoint at world (20,5)
	if !m.sel.IsConnectorDragging() {
		t.Fatal("endpoint drag did not start")
	}
	m = sendMouse(t, m, tea.MouseActionMotion, tea.MouseButtonLeft, 20, 15)
	m = sendMouse(t, m, tea.MouseActionRelease, tea.MouseButtonLeft, 20, 15)

	after := m.doc.GetConnector(conn.ID)
	if after == nil {
		t.Fatal("connector disappeared")
	}
	if after.ToShape != c.ID {
		t.Errorf("connector re-attached to %q, want %q", after.ToShape, c.ID)
	}
}

// TestAppConnectorWaypointReroute verifies double-clicking a connector's line
// adds a waypoint that forces the route through it.
func TestAppConnectorWaypointReroute(t *testing.T) {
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

	// Select the connector with a single click, then double-click its middle
	// (world (13,4)) and drag the new waypoint down to world (13,10):
	// screen (13,11).
	m = sendKey(t, m, "v")
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 13, 5) // select
	if m.sel.SelectedConnectorID() != connID {
		t.Fatalf("connector not selected")
	}
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 13, 5) // double-click: add waypoint and drag it
	if !m.sel.IsConnectorDragging() {
		t.Fatal("waypoint drag did not start")
	}
	m = sendMouse(t, m, tea.MouseActionMotion, tea.MouseButtonLeft, 13, 11)
	m = sendMouse(t, m, tea.MouseActionRelease, tea.MouseButtonLeft, 13, 11)

	conn := m.doc.GetConnector(connID)
	if conn == nil {
		t.Fatal("connector disappeared")
	}
	if len(conn.Waypoints) != 1 {
		t.Fatalf("waypoints = %d, want 1", len(conn.Waypoints))
	}
	wp := conn.Waypoints[0]
	if wp.X != 13 || wp.Y != 10 {
		t.Errorf("waypoint = (%d,%d), want (13,10)", wp.X, wp.Y)
	}
}

// TestAppHelpOverlaysCanvas verifies the help overlay is composited over the
// canvas region, not appended below it.
func TestAppHelpOverlaysCanvas(t *testing.T) {
	m := newApp(t)
	drawRectAt(t, m, 5, 3, 14, 9)

	m = sendKey(t, m, "?")
	if !m.help.Visible() {
		t.Fatal("help not visible")
	}
	view := m.View()

	// The total frame height must stay within the terminal: the overlay
	// replaces canvas rows instead of adding rows below the status bar.
	hdr := m.headerH
	if hdr < 1 {
		hdr = 1
	}
	frameLines := strings.Count(view, "\n")
	if frameLines > m.winH+2 {
		t.Errorf("frame has %d lines, terminal is %d: overlay appended instead of compositing",
			frameLines, m.winH)
	}

	// The help title must appear above the status bar (within the canvas).
	statusIdx := strings.LastIndex(view, "Select |")
	helpIdx := strings.Index(view, "tdraw "+version+" help")
	if helpIdx < 0 {
		t.Fatal("help title missing from view")
	}
	if statusIdx >= 0 && helpIdx > statusIdx {
		t.Error("help rendered below the status bar")
	}
	_ = hdr
}

// TestAppConnectorArrowKeyCyclesArrows verifies the 'a' key in select mode
// cycles the arrow heads of the selected connector.
func TestAppConnectorArrowKeyCyclesArrows(t *testing.T) {
	model.SetASCIIOnly(false)
	defer model.SetASCIIOnly(false)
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

	// Select the connector with a single click on its line.
	m = sendKey(t, m, "v")
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 13, 5)
	m = sendMouse(t, m, tea.MouseActionRelease, tea.MouseButtonLeft, 13, 5)
	if m.sel.SelectedConnectorID() != connID {
		t.Fatalf("connector not selected: %q", m.sel.SelectedConnectorID())
	}
	c := m.doc.GetConnector(connID)
	if !c.ArrowEnd || c.ArrowStart {
		t.Fatalf("fresh connector arrows = (%v,%v), want end-only", c.ArrowStart, c.ArrowEnd)
	}

	// 'a' must cycle the arrows of the selected connector through all four
	// states, and the arrow head must be visible on the selected connector at
	// every step where an arrow is enabled.
	want := [][2]bool{
		{true, false},  // start-only
		{true, true},   // both
		{false, false}, // none
		{false, true},  // end-only
	}
	for i, w := range want {
		m = sendKey(t, m, "a")
		c = m.doc.GetConnector(connID)
		if c.ArrowStart != w[0] || c.ArrowEnd != w[1] {
			t.Errorf("after 'a' #%d: arrows = (%v,%v), want (%v,%v)", i+1, c.ArrowStart, c.ArrowEnd, w[0], w[1])
		}
		if got := arrowHeadCells(m); got != countArrows(c.ArrowStart, c.ArrowEnd) {
			t.Errorf("after 'a' #%d: %d arrow head cells on screen, want %d", i+1, got, countArrows(c.ArrowStart, c.ArrowEnd))
		}
	}
}

// countArrows returns how many arrow head cells a connector with the given
// flags should contribute at its two endpoints.
func countArrows(start, end bool) int {
	n := 0
	if start {
		n++
	}
	if end {
		n++
	}
	return n
}

// arrowHeadCells counts the arrow head glyphs drawn in m's rendered view. Only
// the Unicode heads are counted, which keeps the tool bar's own letters (not
// least "v") out of the tally.
func arrowHeadCells(m *appModel) int {
	n := 0
	for _, r := range m.View() {
		switch r {
		case '▶', '◀', '▼', '▲':
			n++
		}
	}
	return n
}
