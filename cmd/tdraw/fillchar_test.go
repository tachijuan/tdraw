package main

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/juan/tdraw/internal/model"
	"github.com/juan/tdraw/internal/tools"
)

// TestAppFillCharCycleIsVisible verifies that picking a drawing character with
// "," / "." has an immediate, readable effect: the status line names the new
// character and the keys that change it.
func TestAppFillCharCycleIsVisible(t *testing.T) {
	m := newApp(t)
	m = sendKey(t, m, "f")

	before := m.View()
	if !strings.Contains(before, "fill") {
		t.Fatalf("the status bar should describe the fill tool:\n%s", before)
	}

	m = sendKey(t, m, ".")
	after := m.View()

	// The message replaces the status line (that is how every tool message is
	// shown), so it must name the tool, the character and the keys.
	if !strings.Contains(m.err, "fill") {
		t.Errorf("status message = %q, want it to name the fill tool", m.err)
	}
	char, _, _ := m.fill.Style()
	if !strings.Contains(m.err, string(char)) {
		t.Errorf("status message = %q, want it to name the selected character", m.err)
	}
	if !strings.Contains(m.err, "[,.]") {
		t.Errorf("status message = %q, want it to repeat the keys that change it", m.err)
	}
	if after == before {
		t.Error("the rendered screen did not change after picking a character")
	}
}

// TestAppPencilCharCycleIsVisible is the pencil half of the same contract.
func TestAppPencilCharCycleIsVisible(t *testing.T) {
	m := newApp(t)
	m = sendKey(t, m, "p")

	start, _, _ := m.pencil.Style()
	m = sendKey(t, m, ".")
	now, _, _ := m.pencil.Style()
	if now == start {
		t.Fatal("'.' should change the pencil's draw character")
	}
	if !strings.Contains(m.err, string(now)) {
		t.Errorf("status message = %q, want it to name the selected character", m.err)
	}
	// "," walks back to where the pencil started.
	m = sendKey(t, m, ",")
	back, _, _ := m.pencil.Style()
	if back != start {
		t.Errorf("',' from the next entry gave %q, want %q", back, start)
	}
}

// TestAppFillToolStatusBarShowsTheSelectedCharacter checks the persistent part
// of the feedback: with no message pending, the status bar still names the
// character the tool will draw and where it sits in the cycle.
func TestAppFillToolStatusBarShowsTheSelectedCharacter(t *testing.T) {
	m := newApp(t)
	m = sendKey(t, m, "f")
	m.err = ""

	view := m.View()
	if !strings.Contains(view, "[,.]") {
		t.Errorf("the status bar should show the keys that change the fill character:\n%s", view)
	}
	if !strings.Contains(view, "9/9") {
		t.Errorf("the fill tool starts on the lightest entry, so the status bar should show 9/9:\n%s", view)
	}
	if !strings.Contains(view, string(tools.DrawChars[len(tools.DrawChars)-1])) {
		t.Errorf("the status bar should show the fill character:\n%s", view)
	}
}

// TestAppFillOnDiamondCornerFloodsCanvas verifies the shape-versus-canvas split
// follows what is drawn: the empty corner of a diamond's bounding box is canvas,
// so filling there floods the canvas instead of painting the diamond.
func TestAppFillOnDiamondCornerFloodsCanvas(t *testing.T) {
	m := newApp(t)

	// A diamond at world (10,5) 11x7: the bounding-box corner (10,5) is outside
	// the drawn outline.
	d := model.NewShape(model.ShapeDiamond, 10, 5, 11, 7)
	m.doc.AddShape(d)
	shape := &m.doc.Shapes[len(m.doc.Shapes)-1]

	m = sendKey(t, m, "f")
	// Screen coordinates carry the one-row canvas header.
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 10, 6)

	if shape.FillChar != ' ' {
		t.Errorf("clicking the diamond's empty corner painted the shape (FillChar = %q)", shape.FillChar)
	}
	if n := m.cv.CellCount(); n == 0 {
		t.Error("clicking the diamond's empty corner should flood the canvas")
	}

	// The middle row is on the drawn outline: that click fills the shape and
	// leaves the freehand layer alone.
	m2 := newApp(t)
	d2 := model.NewShape(model.ShapeDiamond, 10, 5, 11, 7)
	m2.doc.AddShape(d2)
	shape2 := &m2.doc.Shapes[len(m2.doc.Shapes)-1]
	m2 = sendKey(t, m2, "f")
	m2 = sendMouse(t, m2, tea.MouseActionPress, tea.MouseButtonLeft, 15, 9)

	if shape2.FillChar == ' ' {
		t.Errorf("clicking the diamond's interior did not paint it (FillChar = %q)", shape2.FillChar)
	}
	if n := m2.cv.CellCount(); n != 0 {
		t.Errorf("the click on the shape wrote %d freehand cells, want 0", n)
	}
}
