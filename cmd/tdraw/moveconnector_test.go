package main

import (
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/juan/tdraw/internal/model"
	"github.com/juan/tdraw/internal/render"
	"github.com/juan/tdraw/internal/tools"
)

// wordLine finds the first view line at or below lineFrom containing the word
// w as a whole word (so "No" never matches inside "Notification"), and reports
// its line index and the column the word starts at. Punctuation around w does
// not break the word boundary: "Authenticated?" matches a search for it, but
// "No" inside "Notification" does not.
func wordLine(view []string, lineFrom int, w string) (int, int, bool) {
	for i := lineFrom; i < len(view); i++ {
		line := view[i]
		for start := 0; ; {
			j := strings.Index(line[start:], w)
			if j < 0 {
				break
			}
			abs, end := start+j, start+j+len(w)
			if (abs == 0 || !isWordByte(line[abs-1])) && (end >= len(line) || !isWordByte(line[end])) {
				return i, abs, true
			}
			start = abs + 1
		}
	}
	return 0, 0, false
}

// isWordByte reports whether b is a letter, digit, or underscore.
func isWordByte(b byte) bool {
	return b == '_' || ('0' <= b && b <= '9') || ('a' <= b && b <= 'z') || ('A' <= b && b <= 'Z')
}

// spotIsBlank reports whether world (x, y) holds no shape and sits a couple of
// cells clear of every connector route — a safe place to start a lasso, where
// neither a shape grab nor a connector grab may swallow the press.
func spotIsBlank(doc *model.Document, x, y int) bool {
	if tools.HitTest(doc, x, y) != nil {
		return false
	}
	for i := range doc.Connectors {
		path := render.ConnectorPath(&doc.Connectors[i], doc)
		for j := 0; j+1 < len(path); j++ {
			a, b := path[j], path[j+1]
			x0, x1 := min(a.X, b.X), max(a.X, b.X)
			y0, y1 := min(a.Y, b.Y), max(a.Y, b.Y)
			if x >= x0-2 && x <= x1+2 && y >= y0-2 && y <= y1+2 {
				return false
			}
		}
	}
	return true
}

// TestAppMoveLassoedMermaidSelectionMovesConnectorsAndLabels is the app-level
// regression test for the reported bug: a lasso over the mermaid-advanced
// diagram (Request, Authenticated?, Login Page, Route Request and everything
// between them) followed by a drag left the verbatim connectors' absolute
// waypoints — and the Yes/No labels placed along them — behind while the
// shapes moved.
//
// The test asserts on the user's own example file:
//   - every connector whose two endpoints both moved has its waypoints
//     translated by exactly the drag delta, exactly once,
//   - the rendered View keeps the No label the same distance from the
//     Authenticated? diamond it belongs to as before the move,
//   - one Ctrl+Z restores shapes and waypoints together.
func TestAppMoveLassoedMermaidSelectionMovesConnectorsAndLabels(t *testing.T) {
	m, _, _, _, _ := appViewAt(t, filepath.Join("..", "..", "examples", "mermaid-advanced.mmd"), 220, 160)
	m = sendKey(t, m, "v")

	// Record the pre-move state: every shape's position and every connector's
	// waypoints (deep-copied, since commits clone the document).
	type wpSnap struct {
		id  string
		wps []model.Point
	}
	posBefore := map[string]model.Point{}
	wpsBefore := []wpSnap{}
	maxX := 0
	for _, s := range m.doc.Shapes {
		posBefore[s.ID] = model.Point{X: s.X, Y: s.Y}
		if s.X+s.Width > maxX {
			maxX = s.X + s.Width
		}
	}
	for _, c := range m.doc.Connectors {
		wpsBefore = append(wpsBefore, wpSnap{id: c.ID, wps: append([]model.Point(nil), c.Waypoints...)})
	}

	// The No label of the Auth? -> Login edge sits a fixed distance below the
	// diamond in the rendered view; capture that relationship before the move.
	top := m.headerH
	view0 := trimRightLines(strings.Split(stripANSI(m.View()), "\n"))
	authLine, _, ok := wordLine(view0, 0, "Authenticated?")
	if !ok {
		t.Fatal("the view does not contain the Authenticated? diamond")
	}
	noLine0, noCol0, ok := wordLine(view0, authLine+1, "No")
	if !ok {
		t.Fatal("the view does not contain the No label below the diamond")
	}
	noDist0 := noLine0 - authLine

	// Lasso the whole diagram: press in blank space right of the drawing,
	// drag across everything, release.
	pressX, pressY := -1, -1
	for x := maxX + 4; x < 210 && pressX < 0; x++ {
		for y := 2; y < 150; y++ {
			if spotIsBlank(m.doc, x, y) {
				pressX, pressY = x, y
				break
			}
		}
	}
	if pressX < 0 {
		t.Fatal("no blank spot found to start the lasso")
	}
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, pressX, pressY+top)
	m = sendMouse(t, m, tea.MouseActionMotion, tea.MouseButtonLeft, 1, 150)
	m = sendMouse(t, m, tea.MouseActionRelease, tea.MouseButtonLeft, 1, 150)
	if len(m.sel.SelectedIDs()) < 4 {
		t.Fatalf("lasso selected %d shapes, want the whole diagram (>= 4)", len(m.sel.SelectedIDs()))
	}

	// Drag the selection by (+4,+6): press on the already-selected Request
	// circle and move.
	req := findShapeByContent(t, m.doc, "Request")
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, req.X+req.Width/2, req.Y+req.Height/2+top)
	m = sendMouse(t, m, tea.MouseActionMotion, tea.MouseButtonLeft, req.X+req.Width/2+4, req.Y+req.Height/2+6+top)
	m = sendMouse(t, m, tea.MouseActionRelease, tea.MouseButtonLeft, req.X+req.Width/2+4, req.Y+req.Height/2+6+top)

	const dx, dy = 4, 6
	// Every shape moved by exactly the delta.
	for id, p := range posBefore {
		s := m.doc.GetShape(id)
		if s == nil {
			t.Fatalf("shape %s disappeared", id)
		}
		if s.X != p.X+dx || s.Y != p.Y+dy {
			t.Errorf("shape %s at (%d,%d), want (%d,%d)", id, s.X, s.Y, p.X+dx, p.Y+dy)
		}
	}
	// Every connector with BOTH endpoints moved had its waypoints translated
	// by exactly the delta, exactly once; connectors with fewer moved
	// endpoints kept their waypoints.
	for _, snap := range wpsBefore {
		c := m.doc.GetConnector(snap.id)
		if c == nil {
			t.Fatalf("connector %s disappeared", snap.id)
		}
		// The lasso covered the whole diagram, so every shape moved; the
		// one-sided case still can not fire here (a locked shape would stay
		// behind), so the branches are kept for completeness.
		_, fromMoved := posBefore[c.FromShape]
		_, toMoved := posBefore[c.ToShape]
		switch {
		case fromMoved && toMoved:
			if len(c.Waypoints) != len(snap.wps) {
				t.Errorf("connector %s has %d waypoints, want %d", snap.id, len(c.Waypoints), len(snap.wps))
				continue
			}
			for j, wp := range c.Waypoints {
				if wp.X != snap.wps[j].X+dx || wp.Y != snap.wps[j].Y+dy {
					t.Errorf("connector %s waypoint %d = (%d,%d), want (%d,%d)",
						snap.id, j, wp.X, wp.Y, snap.wps[j].X+dx, snap.wps[j].Y+dy)
				}
			}
		case fromMoved || toMoved:
			if len(c.Waypoints) != len(snap.wps) {
				t.Errorf("connector %s (one endpoint moved) has %d waypoints, want %d (unchanged)",
					snap.id, len(c.Waypoints), len(snap.wps))
				continue
			}
			for j, wp := range c.Waypoints {
				if wp != snap.wps[j] {
					t.Errorf("connector %s (one endpoint moved) waypoint %d = %+v, want unchanged %+v",
						snap.id, j, wp, snap.wps[j])
				}
			}
		}
	}

	// The rendered view keeps the No label the same distance from its diamond:
	// shapes and the verbatim route — and the label placed along it — moved
	// together. Without the fix the label stayed at its old world position
	// while the diamond moved away from it.
	view1 := trimRightLines(strings.Split(stripANSI(m.View()), "\n"))
	authLine1, _, ok := wordLine(view1, 0, "Authenticated?")
	if !ok {
		t.Fatal("the moved view does not contain the Authenticated? diamond")
	}
	noLine1, noCol1, ok := wordLine(view1, authLine1+1, "No")
	if !ok {
		t.Fatal("the moved view does not contain the No label below the diamond")
	}
	if got := noLine1 - authLine1; got != noDist0 {
		t.Errorf("No label sits %d rows below the diamond after the move, was %d before — the label did not follow its connector", got, noDist0)
	}
	// The label's column shifted by exactly dx, like everything else.
	if noCol1 != noCol0+dx {
		t.Errorf("No label column = %d, want %d (original %d + dx)", noCol1, noCol0+dx, noCol0)
	}

	// One Ctrl+Z undoes the whole gesture: shapes and waypoints return to
	// their pre-move positions together.
	m = sendKey(t, m, "ctrl+z")
	for id, p := range posBefore {
		s := m.doc.GetShape(id)
		if s == nil || s.X != p.X || s.Y != p.Y {
			t.Errorf("after undo, shape %s at %+v, want (%d,%d)", id, s, p.X, p.Y)
		}
	}
	for _, snap := range wpsBefore {
		c := m.doc.GetConnector(snap.id)
		if c == nil {
			t.Fatalf("after undo, connector %s disappeared", snap.id)
		}
		if len(c.Waypoints) != len(snap.wps) {
			t.Errorf("after undo, connector %s has %d waypoints, want %d", snap.id, len(c.Waypoints), len(snap.wps))
			continue
		}
		for j, wp := range c.Waypoints {
			if wp != snap.wps[j] {
				t.Errorf("after undo, connector %s waypoint %d = %+v, want %+v", snap.id, j, wp, snap.wps[j])
			}
		}
	}
}

// findShapeByContent returns the shape whose visible text is content.
func findShapeByContent(t *testing.T, doc *model.Document, content string) *model.Shape {
	t.Helper()
	for i := range doc.Shapes {
		for _, line := range doc.Shapes[i].Content {
			if line == content {
				return &doc.Shapes[i]
			}
		}
	}
	t.Fatalf("no shape with content %q", content)
	return nil
}
