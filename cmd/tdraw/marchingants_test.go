package main

import (
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/juan/tdraw/internal/model"
	"github.com/juan/tdraw/internal/render"
)

// selectTwoRects draws two rectangles and selects both of them: a plain click
// picks the first, an Alt (modifying) click adds the second.
func selectTwoRects(t *testing.T) *appModel {
	t.Helper()
	m := newApp(t)
	drawRectAt(t, m, 2, 2, 8, 6)    // world around (2,1)-(8,5)
	drawRectAt(t, m, 14, 8, 20, 12) // world around (14,7)-(20,11)
	m = sendKey(t, m, "v")
	// Clear the auto-selection the shape tools hand over, then pick a.
	m = sendKey(t, m, "escape")
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 5, 3)
	m = sendMouse(t, m, tea.MouseActionRelease, tea.MouseButtonLeft, 5, 3)
	m = sendMouseAlt(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 17, 10, true)
	m = sendMouseAlt(t, m, tea.MouseActionRelease, tea.MouseButtonLeft, 17, 10, true)
	if ids := m.sel.SelectedIDs(); len(ids) != 2 {
		t.Fatalf("selected %d shapes (%v), want 2", len(ids), ids)
	}
	return m
}

// TestMultiSelectionBoundingBoxAppears verifies that selecting two shapes
// draws a marching-ants bounding box around their union: the outline carries
// dashes in the selection-handle colour and every selected shape sits
// strictly inside it.
func TestMultiSelectionBoundingBoxAppears(t *testing.T) {
	model.SetASCIIOnly(false)
	defer model.SetASCIIOnly(false)

	m := selectTwoRects(t)
	x0, y0, x1, y1, ok := m.sel.SelectionBounds(m.doc)
	if !ok {
		t.Fatal("no selection bounds")
	}
	vx, vy := m.cv.ViewportX, m.cv.ViewportY
	// The box outline sits one cell outside the union bounds.
	bx0, by0, bx1, by1 := x0-vx-1, y0-vy-1, x1-vx+1, y1-vy+1

	buf := render.NewCellBuffer(140, 22)
	m.paintMultiSelectionBox(buf, viewportShifted(m.doc, vx, vy))

	// Every selected shape is strictly inside the outline.
	for _, id := range m.sel.SelectedIDs() {
		s := m.doc.GetShape(id)
		if s == nil {
			t.Fatalf("selected shape %s vanished", id)
		}
		if s.X-vx <= bx0 || s.Y-vy <= by0 || s.X+s.Width-1-vx >= bx1 || s.Y+s.Height-1-vy >= by1 {
			t.Errorf("shape %s at (%d,%d)-(%d,%d) is not inside box (%d,%d)-(%d,%d)",
				id, s.X, s.Y, s.X+s.Width-1, s.Y+s.Height-1, bx0, by0, bx1, by1)
		}
	}

	// The outline is drawn with dashes in the selection colour, and the box
	// is tight: a cell beyond the outline stays blank.
	dashes := 0
	check := func(x, y int) {
		c, found := buf.Get(x, y)
		if !found {
			return
		}
		if c.Blank() {
			return
		}
		if c.FGColor != render.ColorSelectionHandle {
			t.Errorf("box cell (%d,%d) has colour %q, want %q", x, y, c.FGColor, render.ColorSelectionHandle)
		}
		dashes++
	}
	for x := bx0; x <= bx1; x++ {
		check(x, by0)
		check(x, by1)
	}
	for y := by0; y <= by1; y++ {
		check(bx0, y)
		check(bx1, y)
	}
	if dashes == 0 {
		t.Fatal("bounding box drew no dashes")
	}
	if c, _ := buf.Get(bx0-1, by0); !c.Blank() {
		t.Error("box is not tight: a cell outside the outline is painted")
	}
}

// TestMultiSelectionBoundingBoxDisappears verifies the box is gone once the
// selection is cleared or reduced to a single shape.
func TestMultiSelectionBoundingBoxDisappears(t *testing.T) {
	model.SetASCIIOnly(false)
	defer model.SetASCIIOnly(false)

	m := selectTwoRects(t)
	clearBox := func() *render.CellBuffer {
		buf := render.NewCellBuffer(140, 22)
		m.paintMultiSelectionBox(buf, viewportShifted(m.doc, m.cv.ViewportX, m.cv.ViewportY))
		return buf
	}
	// Sanity: with two shapes the box is there.
	found := false
	for _, l := range clearBox().ToLines() {
		if l != "" {
			found = true
		}
	}
	if !found {
		t.Fatal("no bounding box with two shapes selected")
	}

	// Esc clears the selection entirely.
	m = sendKey(t, m, "escape")
	if len(m.sel.SelectedIDs()) != 0 {
		t.Fatalf("selection not cleared: %v", m.sel.SelectedIDs())
	}
	for y := 0; y < 22; y++ {
		for x := 0; x < 140; x++ {
			if c, _ := clearBox().Get(x, y); !c.Blank() {
				t.Fatalf("bounding box survived the cleared selection at (%d,%d)", x, y)
			}
		}
	}

	// A single selection gets no union box either (it has its own highlight).
	m = selectTwoRects(t)
	first := m.sel.SelectedIDs()[0]
	m.sel.SetSelected(first)
	for y := 0; y < 22; y++ {
		for x := 0; x < 140; x++ {
			if c, _ := clearBox().Get(x, y); !c.Blank() {
				t.Fatalf("bounding box drawn for a single selection at (%d,%d)", x, y)
			}
		}
	}
}

// TestMarchingAntsAnimationWiring verifies the animation clock: arming a tick
// when a multi-selection appears, the dash offset advancing on each tick with
// a visible change in the rendered view, and the timer stopping once the
// selection is cleared.
func TestMarchingAntsAnimationWiring(t *testing.T) {
	model.SetASCIIOnly(false)
	defer model.SetASCIIOnly(false)

	m := selectTwoRects(t)
	if !m.antsPending {
		t.Fatal("selecting a second shape did not arm the marching-ants timer")
	}

	before := m.View()
	offsetBefore := m.antsOffset
	next, cmd := m.Update(antsTickMsg{})
	m2, isModel := next.(*appModel)
	if !isModel {
		t.Fatalf("Update returned %T", next)
	}
	if m2.antsOffset != offsetBefore+1 {
		t.Errorf("antsOffset = %d after a tick, want %d", m2.antsOffset, offsetBefore+1)
	}
	if cmd == nil {
		t.Error("tick did not re-arm the next animation frame")
	}
	after := m2.View()
	if before == after {
		t.Error("the animation tick did not change the rendered view")
	}

	// Clearing the selection stops the timer chain on the next tick.
	m2 = sendKey(t, m2, "escape")
	next, cmd = m2.Update(antsTickMsg{})
	m3 := next.(*appModel)
	if cmd != nil {
		t.Error("timer kept running after the selection was cleared")
	}
	if m3.antsPending {
		t.Error("antsPending stayed set after the timer stopped")
	}

	// Re-selecting two shapes arms it again.
	m3 = selectTwoRects(t)
	if !m3.antsPending {
		t.Error("re-selecting two shapes did not restart the marching-ants timer")
	}
}
