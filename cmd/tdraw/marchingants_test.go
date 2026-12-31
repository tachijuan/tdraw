package main

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/juan/tdraw/internal/model"
	"github.com/juan/tdraw/internal/render"
)

// selectTwoRects draws two rectangles and selects both of them with a lasso.
// The animated box belongs to marquee selections alone, so every test built on
// this helper picks its shapes the way the gesture that draws the box does.
func selectTwoRects(t *testing.T) *appModel {
	t.Helper()
	m := newApp(t)
	drawRectAt(t, m, 2, 2, 8, 6)    // world around (2,1)-(8,5)
	drawRectAt(t, m, 14, 8, 20, 12) // world around (14,7)-(20,11)
	m = sendKey(t, m, "v")
	// Clear the auto-selection the shape tools hand over.
	m = sendKey(t, m, "escape")
	// Marquee over both shapes: world (1,0)-(22,12).
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 1, 1)
	m = sendMouse(t, m, tea.MouseActionMotion, tea.MouseButtonLeft, 22, 13)
	m = sendMouse(t, m, tea.MouseActionRelease, tea.MouseButtonLeft, 22, 13)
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
// selection is cleared — and that a lasso around a SINGLE shape keeps one: one
// lassoed shape is selected just like several, so it gets its own box.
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

	// A single lassoed selection keeps a box: it is drawn tight around that one
	// shape, not around the pair it came from. The bottom-right corner of the
	// pair's box has to go blank while the single shape's own corners appear.
	m = selectTwoRects(t)
	_, _, pairX1, pairY1, _ := m.sel.SelectionBounds(m.doc)
	vx, vy := m.cv.ViewportX, m.cv.ViewportY
	pairCorner := [2]int{pairX1 - vx + 1, pairY1 - vy + 1}
	// Lasso the first shape alone: world (1,0)-(9,6) clips only (2,1)-(8,5).
	m = sendKey(t, m, "escape")
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 1, 1)
	m = sendMouse(t, m, tea.MouseActionMotion, tea.MouseButtonLeft, 9, 7)
	m = sendMouse(t, m, tea.MouseActionRelease, tea.MouseButtonLeft, 9, 7)
	first := m.sel.SelectedID()
	s := m.doc.GetShape(first)
	if s == nil {
		t.Fatal("the selected shape vanished")
	}
	bx0, by0 := s.X-vx-1, s.Y-vy-1
	bx1, by1 := s.X+s.Width-1-vx+1, s.Y+s.Height-1-vy+1
	buf := clearBox()
	for _, corner := range [][2]int{{bx0, by0}, {bx1, by0}, {bx0, by1}, {bx1, by1}} {
		c, found := buf.Get(corner[0], corner[1])
		if !found || c.Blank() || c.Rune != '+' {
			t.Errorf("single lassoed selection: corner (%d,%d) = %+v (found %v), want '+'",
				corner[0], corner[1], c, found)
		}
	}
	if c, _ := buf.Get(pairCorner[0], pairCorner[1]); !c.Blank() {
		t.Error("the single-selection box still spans the former multi-selection")
	}
}

// TestMarchingAntsCornersArePlus verifies the four corners of the marching
// ants bounding box carry a '+' instead of a dash fragment, at every frame of
// the animation: the corner anchors stay fixed while the edges march.
func TestMarchingAntsCornersArePlus(t *testing.T) {
	model.SetASCIIOnly(false)
	defer model.SetASCIIOnly(false)

	m := selectTwoRects(t)
	x0, y0, x1, y1, ok := m.sel.SelectionBounds(m.doc)
	if !ok {
		t.Fatal("no selection bounds")
	}
	vx, vy := m.cv.ViewportX, m.cv.ViewportY
	bx0, by0, bx1, by1 := x0-vx-1, y0-vy-1, x1-vx+1, y1-vy+1

	// Check several animation frames: the corners must be '+' in all of them,
	// never the dash glyphs of the edges.
	for _, offset := range []int{0, 1, 2, 3} {
		m.antsOffset = offset
		buf := render.NewCellBuffer(140, 22)
		m.paintMultiSelectionBox(buf, viewportShifted(m.doc, vx, vy))
		for _, corner := range [][2]int{{bx0, by0}, {bx1, by0}, {bx0, by1}, {bx1, by1}} {
			c, found := buf.Get(corner[0], corner[1])
			if !found || c.Blank() {
				t.Errorf("offset %d: corner (%d,%d) is not drawn", offset, corner[0], corner[1])
				continue
			}
			if c.Rune != '+' {
				t.Errorf("offset %d: corner (%d,%d) = %q, want '+'", offset, corner[0], corner[1], c.Rune)
			}
			if c.FGColor != render.ColorSelectionHandle {
				t.Errorf("offset %d: corner (%d,%d) has colour %q, want %q",
					offset, corner[0], corner[1], c.FGColor, render.ColorSelectionHandle)
			}
		}
	}
}

// cellAt returns the rune at display column x, row y of a rendered view, or 0
// when the coordinates fall outside it.
func cellAt(view string, x, y int) rune {
	lines := strings.Split(view, "\n")
	if y < 0 || y >= len(lines) {
		return 0
	}
	rs := []rune(lines[y])
	if x < 0 || x >= len(rs) {
		return 0
	}
	return rs[x]
}

// TestDragSelectRubberBandVisibleDuringDrag verifies that dragging on empty
// canvas with the select tool draws a rectangle outline that follows the
// cursor while the drag is in progress, and that it disappears on release.
func TestDragSelectRubberBandVisibleDuringDrag(t *testing.T) {
	model.SetASCIIOnly(false)
	defer model.SetASCIIOnly(false)

	m := newApp(t)
	drawRectAt(t, m, 2, 2, 8, 6)    // world (2,1)-(8,5)
	drawRectAt(t, m, 14, 8, 20, 12) // world (14,7)-(20,11)
	m = sendKey(t, m, "v")
	// Clear the auto-selection the shape tools hand over.
	m = sendKey(t, m, "escape")

	viewBefore := stripANSI(m.View())

	// Press on empty canvas and drag: screen (25,3)->(35,10) is world
	// (25,2)->(35,9) with the viewport at the origin.
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 25, 3)
	m = sendMouse(t, m, tea.MouseActionMotion, tea.MouseButtonLeft, 35, 10)
	if !m.sel.IsSelecting() {
		t.Fatal("drag-select did not start")
	}

	hdr := m.headerH
	viewDuring := stripANSI(m.View())

	// The rubber band must add line glyphs to the frame.
	if countGlyphs(viewDuring, lineGlyphSet) <= countGlyphs(viewBefore, lineGlyphSet) {
		t.Errorf("drag-select added no line glyphs to the frame:\nbefore:\n%s\nduring:\n%s", viewBefore, viewDuring)
	}

	// The rectangle outline spans screen (25,2)-(35,9): corners and an edge
	// midpoint carry the rubber-band glyphs.
	corners := []struct {
		x, y int
		r    rune
	}{
		{25, hdr + 2, '┌'}, {35, hdr + 2, '┐'},
		{25, hdr + 9, '└'}, {35, hdr + 9, '┘'},
	}
	for _, c := range corners {
		if got := cellAt(viewDuring, c.x, c.y); got != c.r {
			t.Errorf("rubber-band corner (%d,%d) = %q, want %q", c.x, c.y, got, c.r)
		}
	}
	if got := cellAt(viewDuring, 30, hdr+2); got != '─' {
		t.Errorf("rubber-band top edge at (30,%d) = %q, want %q", hdr+2, got, '─')
	}
	if got := cellAt(viewDuring, 25, hdr+5); got != '│' {
		t.Errorf("rubber-band left edge at (25,%d) = %q, want %q", hdr+5, got, '│')
	}

	// Release: the drag ends and the rubber band disappears.
	m = sendMouse(t, m, tea.MouseActionRelease, tea.MouseButtonLeft, 35, 10)
	if m.sel.IsSelecting() {
		t.Error("drag-select still active after release")
	}
	viewAfter := stripANSI(m.View())
	if got := cellAt(viewAfter, 25, hdr+2); got == '┌' {
		t.Error("rubber-band corner survived the release")
	}
}

// TestDragSelectMarchingAntsAfterRelease verifies that a drag-select over
// multiple shapes selects them and arms the marching-ants bounding box after
// the release (the rubber-band rectangle itself is gone by then) — and that
// the release event HANDS THE TIMER to Bubble Tea: the v0.4.5 "lasso box is
// not animated" bug was an armed-but-never-scheduled timer, a pending flag
// with its command dropped on the release path, which drew the box frozen.
func TestDragSelectMarchingAntsAfterRelease(t *testing.T) {
	model.SetASCIIOnly(false)
	defer model.SetASCIIOnly(false)

	m := newApp(t)
	drawRectAt(t, m, 2, 2, 8, 6)    // world (2,1)-(8,5)
	drawRectAt(t, m, 14, 8, 20, 12) // world (14,7)-(20,11)
	m = sendKey(t, m, "v")
	m = sendKey(t, m, "escape")

	// Marquee over both shapes: world (1,0)-(22,12).
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 1, 1)
	m = sendMouse(t, m, tea.MouseActionMotion, tea.MouseButtonLeft, 22, 13)
	next, cmd := m.Update(tea.MouseMsg{
		Action: tea.MouseActionRelease,
		Button: tea.MouseButtonLeft,
		X:      22,
		Y:      13,
	})
	m = next.(*appModel)
	if ids := m.sel.SelectedIDs(); len(ids) != 2 {
		t.Fatalf("drag-select selected %d shapes (%v), want 2", len(ids), ids)
	}
	if cmd == nil {
		t.Fatal("the drag-select release did not schedule the marching-ants timer — the box would freeze")
	}
	if !m.antsPending {
		t.Fatal("drag-select did not arm the marching-ants timer")
	}

	// The marching-ants box is drawn around the union of the selection.
	buf := render.NewCellBuffer(140, 22)
	m.paintMultiSelectionBox(buf, viewportShifted(m.doc, m.cv.ViewportX, m.cv.ViewportY))
	dashes := 0
	for y := 0; y < 22; y++ {
		for x := 0; x < 140; x++ {
			c, _ := buf.Get(x, y)
			if c.Blank() {
				continue
			}
			if c.FGColor != render.ColorSelectionHandle {
				t.Errorf("box cell (%d,%d) has colour %q, want %q", x, y, c.FGColor, render.ColorSelectionHandle)
			}
			dashes++
		}
	}
	if dashes == 0 {
		t.Fatal("no marching ants after the drag-select release")
	}

	// The box marches: one tick in, the dash pattern has shifted. A FRESH
	// buffer per frame — painting into the same one would keep the first
	// frame's dashes in the gap cells the second frame leaves blank.
	before := strings.Join(buf.ToLines(), "\n")
	m, cmd = tickOnce(t, m)
	if cmd == nil {
		t.Fatal("the animation tick did not re-arm the next frame")
	}
	buf2 := render.NewCellBuffer(140, 22)
	m.paintMultiSelectionBox(buf2, viewportShifted(m.doc, m.cv.ViewportX, m.cv.ViewportY))
	if strings.Join(buf2.ToLines(), "\n") == before {
		t.Error("the drag-select box did not march: the dash pattern is identical a tick apart")
	}

	// The rubber band itself is gone after the release.
	rub := render.NewCellBuffer(140, 22)
	m.paintDragSelectRect(rub)
	for y := 0; y < 22; y++ {
		for x := 0; x < 140; x++ {
			if c, _ := rub.Get(x, y); !c.Blank() {
				t.Fatalf("rubber band survived the release at (%d,%d)", x, y)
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
		t.Fatal("the lasso of two shapes did not arm the marching-ants timer")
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
		t.Error("the second lasso did not restart the marching-ants timer")
	}
}
