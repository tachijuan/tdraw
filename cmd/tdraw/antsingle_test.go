package main

import (
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/juan/tdraw/internal/model"
	"github.com/juan/tdraw/internal/render"
)

// antsBox paints the selection bounding box the way View does and returns it,
// so a test can assert on the box cells instead of parsing the frame.
func antsBox(m *appModel) *render.CellBuffer {
	buf := render.NewCellBuffer(140, 22)
	m.paintMultiSelectionBox(buf, viewportShifted(m.doc, m.cv.ViewportX, m.cv.ViewportY))
	return buf
}

// boxCorners returns the four cells the box's '+' corner anchors occupy for a
// shape measured in world coordinates, shifted into the viewport.
func boxCorners(m *appModel, shapes ...*model.Shape) [][2]int {
	vx, vy := m.cv.ViewportX, m.cv.ViewportY
	minX, minY := shapes[0].X, shapes[0].Y
	maxX, maxY := shapes[0].X+shapes[0].Width-1, shapes[0].Y+shapes[0].Height-1
	for _, s := range shapes[1:] {
		if s.X < minX {
			minX = s.X
		}
		if s.Y < minY {
			minY = s.Y
		}
		if s.X+s.Width-1 > maxX {
			maxX = s.X + s.Width - 1
		}
		if s.Y+s.Height-1 > maxY {
			maxY = s.Y + s.Height - 1
		}
	}
	return [][2]int{
		{minX - vx - 1, minY - vy - 1},
		{maxX - vx + 1, minY - vy - 1},
		{minX - vx - 1, maxY - vy + 1},
		{maxX - vx + 1, maxY - vy + 1},
	}
}

// assertAntsAt reports a test error unless the box carries a '+' corner anchor
// at each of corners and drew something at all.
func assertAntsAt(t *testing.T, m *appModel, corners [][2]int) {
	t.Helper()
	buf := antsBox(m)
	for _, c := range corners {
		got, found := buf.Get(c[0], c[1])
		if !found || got.Blank() || got.Rune != '+' {
			t.Errorf("no marching-ants corner at (%d,%d): %+v (found %v)", c[0], c[1], got, found)
			continue
		}
		if got.FGColor != render.ColorSelectionHandle {
			t.Errorf("corner (%d,%d) has colour %q, want %q", c[0], c[1], got.FGColor, render.ColorSelectionHandle)
		}
	}
	cells := 0
	for y := 0; y < 22; y++ {
		for x := 0; x < 140; x++ {
			c, _ := buf.Get(x, y)
			if c.Blank() {
				continue
			}
			if c.FGColor != render.ColorSelectionHandle {
				t.Errorf("box cell (%d,%d) has colour %q, want %q", x, y, c.FGColor, render.ColorSelectionHandle)
			}
			cells++
		}
	}
	if cells == 0 {
		t.Error("the selection bounding box drew nothing")
	}
}

// TestClickSelectionHasNoAntsBox pins the click contract: a plain click on one
// shape highlights it but draws NO marching-ants box and arms NO timer — the
// animated box belongs to lasso (marquee) selections alone. A stale tick
// (one left over from an earlier lasso) must change nothing either.
func TestClickSelectionHasNoAntsBox(t *testing.T) {
	model.SetASCIIOnly(false)
	defer model.SetASCIIOnly(false)

	m := newApp(t)
	shape := drawRectAt(t, m, 2, 2, 8, 6) // world (2,1)-(8,5)
	m = sendKey(t, m, "v")
	// Clear the hand-off selection the shape tool left behind, then click the
	// shape alone.
	m = sendKey(t, m, "escape")
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 5, 3)
	m = sendMouse(t, m, tea.MouseActionRelease, tea.MouseButtonLeft, 5, 3)
	if ids := m.sel.SelectedIDs(); len(ids) != 1 || ids[0] != shape.ID {
		t.Fatalf("selection = %v, want just the clicked shape %q", ids, shape.ID)
	}

	// The selection highlights — but carries no box.
	if !boxEmpty(m) {
		t.Error("a plain click drew the marching-ants box; only lasso selections carry one")
	}
	if m.antsPending {
		t.Error("a plain click armed the marching-ants timer")
	}

	// A stale tick advances nothing and re-arms nothing.
	offsetBefore := m.antsOffset
	next, cmd := m.Update(antsTickMsg{})
	if cmd != nil {
		t.Error("a stale tick kept the animation chain running for a click selection")
	}
	if next.(*appModel).antsOffset != offsetBefore {
		t.Error("the marching-ants offset advanced for a click selection")
	}
	if next.(*appModel).antsPending {
		t.Error("antsPending stayed set for a click selection")
	}
}

// TestClickAfterLassoDropsTheBox verifies a click REPLACES a lasso selection:
// the animated box dies with it, and the click-made selection never re-arms
// the timer even though the gesture right before it did.
func TestClickAfterLassoDropsTheBox(t *testing.T) {
	model.SetASCIIOnly(false)
	defer model.SetASCIIOnly(false)

	m := newApp(t)
	drawRectAt(t, m, 2, 2, 8, 6)     // world (2,1)-(8,5)
	drawRectAt(t, m, 40, 10, 46, 14) // world (40,9)-(46,13)
	m = sendKey(t, m, "v")
	m = sendKey(t, m, "escape")

	// Lasso the first shape: the box appears and the timer runs.
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 1, 1)
	m = sendMouse(t, m, tea.MouseActionMotion, tea.MouseButtonLeft, 10, 7)
	m = sendMouse(t, m, tea.MouseActionRelease, tea.MouseButtonLeft, 10, 7)
	if len(m.sel.SelectedIDs()) != 1 {
		t.Fatalf("the marquee selected %v, want 1 shape", m.sel.SelectedIDs())
	}
	if boxEmpty(m) {
		t.Fatal("the lasso selection carries no box")
	}
	if !m.antsPending {
		t.Fatal("the lasso did not arm the marching-ants timer")
	}

	// Click the second shape: the selection is replaced, and the replacement
	// is click-made — no box, no timer.
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 43, 11)
	m = sendMouse(t, m, tea.MouseActionRelease, tea.MouseButtonLeft, 43, 11)
	ids := m.sel.SelectedIDs()
	if len(ids) != 1 {
		t.Fatalf("the click selected %v, want just the clicked shape", ids)
	}
	if !boxEmpty(m) {
		t.Error("the box survived a click that replaced the lasso selection")
	}
	// The still-running chain stops on its next tick: the gate now sees a
	// click-made selection.
	next, cmd := m.Update(antsTickMsg{})
	if cmd != nil {
		t.Error("the animation kept running for a click-made selection")
	}
	if next.(*appModel).antsPending {
		t.Error("antsPending stayed set after the click replaced the lasso")
	}
}

// TestMarchingAntsOnSingleLassoedShape verifies the lasso contract end to end:
// a marquee that encloses exactly one shape draws its box — and the box
// MARCHES. The release event must hand the animation timer to Bubble Tea (the
// v0.4.5 "not animated" regression: the timer was armed but the command was
// dropped on the release path, freezing the box), and every tick must shift
// the dash pattern.
func TestMarchingAntsOnSingleLassoedShape(t *testing.T) {
	model.SetASCIIOnly(false)
	defer model.SetASCIIOnly(false)

	m := newApp(t)
	drawRectAt(t, m, 2, 2, 8, 6)     // world (2,1)-(8,5)
	drawRectAt(t, m, 40, 10, 46, 14) // world (40,9)-(46,13), outside the marquee
	m = sendKey(t, m, "v")
	m = sendKey(t, m, "escape")

	// Marquee around the first shape only: world (1,0)-(10,7).
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 1, 1)
	m = sendMouse(t, m, tea.MouseActionMotion, tea.MouseButtonLeft, 10, 7)
	next, cmd := m.Update(tea.MouseMsg{
		Action: tea.MouseActionRelease,
		Button: tea.MouseButtonLeft,
		X:      10,
		Y:      7,
	})
	m = next.(*appModel)
	if ids := m.sel.SelectedIDs(); len(ids) != 1 {
		t.Fatalf("the marquee selected %d shapes (%v), want 1", len(ids), ids)
	}
	// The release must SCHEDULE the timer, not merely mark it pending: a
	// pending flag with no command behind it draws the box once and freezes.
	if cmd == nil {
		t.Fatal("the marquee release did not schedule the marching-ants timer")
	}
	if !m.antsPending {
		t.Fatal("the marquee did not arm the marching-ants timer")
	}

	one := m.doc.GetShape(m.sel.SelectedIDs()[0])
	if one == nil {
		t.Fatal("the lassoed shape vanished")
	}
	assertAntsAt(t, m, boxCorners(m, one))

	// The dash pattern visibly marches: one tick apart, the box buffer differs.
	first := strings.Join(antsBox(m).ToLines(), "\n")
	m, cmd = tickOnce(t, m)
	if cmd == nil {
		t.Fatal("the animation tick did not re-arm the next frame")
	}
	if m.antsOffset != 1 {
		t.Fatalf("antsOffset = %d after one tick, want 1", m.antsOffset)
	}
	second := strings.Join(antsBox(m).ToLines(), "\n")
	if first == second {
		t.Error("the lasso's box did not march: the dash pattern is identical a tick apart")
	}
}

// tickOnce delivers one animation tick to the model and reports the new model
// together with the command the tick scheduled (nil when the chain stopped).
func tickOnce(t *testing.T, m *appModel) (*appModel, tea.Cmd) {
	t.Helper()
	next, cmd := m.Update(antsTickMsg{})
	got, ok := next.(*appModel)
	if !ok {
		t.Fatalf("Update returned %T", next)
	}
	return got, cmd
}

// TestMarchingAntsClearedWithSelection verifies the box goes away when the
// selection is cleared by clicking empty canvas, and that the timer stops.
func TestMarchingAntsClearedWithSelection(t *testing.T) {
	model.SetASCIIOnly(false)
	defer model.SetASCIIOnly(false)

	m := newApp(t)
	drawRectAt(t, m, 2, 2, 8, 6)
	m = sendKey(t, m, "v")
	m = sendKey(t, m, "escape")
	// Lasso the shape: the box appears and the timer runs.
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 1, 1)
	m = sendMouse(t, m, tea.MouseActionMotion, tea.MouseButtonLeft, 10, 7)
	m = sendMouse(t, m, tea.MouseActionRelease, tea.MouseButtonLeft, 10, 7)
	if len(m.sel.SelectedIDs()) != 1 {
		t.Fatalf("selection = %v, want the one shape", m.sel.SelectedIDs())
	}
	if boxEmpty(m) {
		t.Fatal("no box around the lassoed selection")
	}

	// Click empty canvas: the selection — and with it the box — is cleared.
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 60, 20)
	m = sendMouse(t, m, tea.MouseActionRelease, tea.MouseButtonLeft, 60, 20)
	if ids := m.sel.SelectedIDs(); len(ids) != 0 {
		t.Fatalf("selection after the empty click = %v, want empty", ids)
	}
	if !boxEmpty(m) {
		t.Error("the bounding box survived the cleared selection")
	}
	// The next tick stops the animation chain.
	next, cmd := m.Update(antsTickMsg{})
	if cmd != nil {
		t.Error("the animation kept running with nothing selected")
	}
	if next.(*appModel).antsPending {
		t.Error("antsPending stayed set with nothing selected")
	}
}

// boxEmpty reports whether the selection box painted nothing at all.
func boxEmpty(m *appModel) bool {
	buf := antsBox(m)
	for y := 0; y < 22; y++ {
		for x := 0; x < 140; x++ {
			if c, _ := buf.Get(x, y); !c.Blank() {
				return false
			}
		}
	}
	return true
}

// pastePair lassoed two small rectangles, copies them and pastes the copy,
// returning the model and the pasted shapes. The originals are deliberately
// tiny and far apart so the pasted copies (which land two cells right and down)
// do not overlap them: a test that marquee-later touches one copy can then be
// sure it did not also clip an original.
//
// Layout: originals at world (2,1)-(4,3) and (14,7)-(16,9); copies at
// (4,3)-(6,5) and (16,9)-(18,11).
func pastePair(t *testing.T) (*appModel, []*model.Shape) {
	t.Helper()
	m := newApp(t)
	a := drawRectAt(t, m, 2, 2, 4, 3)   // world (2,1)-(4,3)
	b := drawRectAt(t, m, 14, 8, 16, 9) // world (14,7)-(16,9)
	m = sendKey(t, m, "v")
	m = sendKey(t, m, "escape")

	// Lasso both originals: world (1,0)-(17,9).
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 1, 1)
	m = sendMouse(t, m, tea.MouseActionMotion, tea.MouseButtonLeft, 17, 9)
	m = sendMouse(t, m, tea.MouseActionRelease, tea.MouseButtonLeft, 17, 9)
	if len(m.sel.SelectedIDs()) != 2 {
		t.Fatalf("the lasso selected %d shapes (%v), want 2", len(m.sel.SelectedIDs()), m.sel.SelectedIDs())
	}
	m = sendKey(t, m, "ctrl+c")
	m = sendKey(t, m, "ctrl+v")

	paste := pastedShapes(t, m, a.ID, b.ID)
	if len(paste) != 2 {
		t.Fatalf("the paste produced %d shapes, want 2", len(paste))
	}
	return m, paste
}

// TestPastedGroupSelectedWithoutAnts pins the paste semantics end to end:
// lasso two objects, ctrl+c, ctrl+v — the paste lands SELECTED, every member
// highlighted as one group, but WITHOUT the animated box: only marquee-created
// selections animate (see pasteSelection), and a paste is not a lasso. Clicking
// one pasted member keeps the whole group selected and still box-free.
func TestPastedGroupSelectedWithoutAnts(t *testing.T) {
	model.SetASCIIOnly(false)
	defer model.SetASCIIOnly(false)

	m, paste := pastePair(t)
	if ids := m.sel.SelectedIDs(); len(ids) != 2 {
		t.Fatalf("selection after the paste = %v, want the whole paste", ids)
	}
	// Every member of the paste is highlighted...
	rendered := m.selectedIDsForRender()
	for _, s := range paste {
		if !hasID(rendered, s.ID) {
			t.Errorf("pasted member %s is not rendered as selected: %v", s.ID, rendered)
		}
	}
	// ...but the paste carries no animated box and arms no timer.
	if !boxEmpty(m) {
		t.Error("the paste drew the marching-ants box; only lasso selections carry one")
	}
	if m.antsPending {
		t.Error("pasting armed the marching-ants timer")
	}

	// Click one pasted member: the group it belongs to has to stay selected,
	// and the selection stays box-free.
	clicked := paste[0]
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, clicked.X+1, clicked.Y+1)
	m = sendMouse(t, m, tea.MouseActionRelease, tea.MouseButtonLeft, clicked.X+1, clicked.Y+1)
	ids := m.sel.SelectedIDs()
	if len(ids) != 2 {
		t.Fatalf("clicking one pasted member selected %v, want both members of the paste", ids)
	}
	for _, s := range paste {
		if !hasID(ids, s.ID) {
			t.Errorf("pasted member %s is not selected any more: %v", s.ID, ids)
		}
	}
	if !boxEmpty(m) {
		t.Error("the click on a pasted member drew the marching-ants box")
	}
	if m.antsPending {
		t.Error("clicking a pasted member armed the marching-ants timer")
	}
}

// TestMarchingAntsGroupExpansionOnLasso verifies the group-highlight rule for
// the lasso as well: sweeping a marquee over ONE member of a group selects the
// whole group, so the box covers every member — including a pasted group.
func TestMarchingAntsGroupExpansionOnLasso(t *testing.T) {
	model.SetASCIIOnly(false)
	defer model.SetASCIIOnly(false)

	m, paste := pastePair(t)
	gid := paste[0].GroupID
	if gid == "" || paste[1].GroupID != gid {
		t.Fatalf("the paste is not one group: %q and %q", paste[0].GroupID, paste[1].GroupID)
	}
	m = sendKey(t, m, "escape")

	// Marquee world (5,4)-(7,5) — screen (7,6) to (5,5) — clips only the first
	// pasted copy at (4,3)-(6,5) and no other shape.
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 7, 6)
	m = sendMouse(t, m, tea.MouseActionMotion, tea.MouseButtonLeft, 5, 5)
	m = sendMouse(t, m, tea.MouseActionRelease, tea.MouseButtonLeft, 5, 5)
	ids := m.sel.SelectedIDs()
	if len(ids) != 2 {
		t.Fatalf("lassoing one group member selected %v, want both members of group %q", ids, gid)
	}
	for _, s := range paste {
		if !hasID(ids, s.ID) {
			t.Errorf("group member %s is not selected: %v", s.ID, ids)
		}
	}

	// The box covers the whole group, not the one member the marquee touched.
	assertAntsAt(t, m, boxCorners(m, paste...))
}

// TestGroupClickHighlightsWithoutAnts verifies the group rule for a group built
// in the document itself: clicking one member highlights every member — but a
// click is a click, so the highlight carries NO marching-ants box and arms NO
// timer, exactly like a click on a lone shape.
func TestGroupClickHighlightsWithoutAnts(t *testing.T) {
	model.SetASCIIOnly(false)
	defer model.SetASCIIOnly(false)

	m := newApp(t)
	drawRectAt(t, m, 2, 2, 8, 6)     // world (2,1)-(8,5)
	drawRectAt(t, m, 40, 10, 46, 14) // world (40,9)-(46,13)
	m = sendKey(t, m, "v")
	m = sendKey(t, m, "escape")
	m = sendMouseShift(t, m, tea.MouseActionPress, 5, 3)
	m = sendMouseShift(t, m, tea.MouseActionRelease, 5, 3)
	m = sendMouseShift(t, m, tea.MouseActionPress, 43, 11)
	m = sendMouseShift(t, m, tea.MouseActionRelease, 43, 11)
	m = sendKey(t, m, "shift+g")
	if len(m.doc.Groups) != 1 {
		t.Fatalf("groups = %v, want one after shift+g", m.doc.Groups)
	}
	var members []*model.Shape
	for _, id := range m.doc.Groups[m.doc.GetShape(m.doc.Shapes[0].ID).GroupID] {
		if s := m.doc.GetShape(id); s != nil {
			members = append(members, s)
		}
	}
	if len(members) != 2 {
		t.Fatalf("the group holds %d members, want 2", len(members))
	}

	// Click the first member: both join the selection.
	m = sendKey(t, m, "escape")
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 5, 3)
	m = sendMouse(t, m, tea.MouseActionRelease, tea.MouseButtonLeft, 5, 3)
	ids := m.sel.SelectedIDs()
	if len(ids) != 2 {
		t.Fatalf("clicking one group member selected %v, want both members", ids)
	}
	for _, s := range members {
		if !hasID(ids, s.ID) {
			t.Errorf("group member %s is not highlighted: %v", s.ID, ids)
		}
	}

	// Both are drawn with the selection highlight — but the click carries no
	// box and arms no timer: only lasso selections animate.
	rendered := m.selectedIDsForRender()
	for _, id := range ids {
		if !hasID(rendered, id) {
			t.Errorf("group member %s is not rendered as selected: %v", id, rendered)
		}
	}
	if !boxEmpty(m) {
		t.Error("a click on a group member drew the marching-ants box")
	}
	if m.antsPending {
		t.Error("a click on a group member armed the marching-ants timer")
	}

	// A group that is only PARTLY selected is completed by a plain click on the
	// member it holds: shift+click selects one member alone, and clicking that
	// member again brings its sibling back into the selection.
	m = sendKey(t, m, "escape")
	m = sendMouseShift(t, m, tea.MouseActionPress, 5, 3)
	m = sendMouseShift(t, m, tea.MouseActionRelease, 5, 3)
	got := m.sel.SelectedIDs()
	if len(got) != 1 {
		t.Fatalf("shift+click selected %v, want just the one member", got)
	}
	if s := m.doc.GetShape(got[0]); s == nil || s.GroupID == "" {
		t.Fatalf("the shift+clicked shape %q is not in the group", got[0])
	}
	// The click has to fall outside the double-click window, or the second press
	// on the same cell would open the text editor instead of selecting.
	m.lastClickTime = time.Time{}
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 5, 3)
	m = sendMouse(t, m, tea.MouseActionRelease, tea.MouseButtonLeft, 5, 3)
	ids = m.sel.SelectedIDs()
	if len(ids) != 2 {
		t.Fatalf("clicking the partly-selected member selected %v, want the whole group", ids)
	}
	// The completed group highlights like any click-made selection: no box.
	if !boxEmpty(m) {
		t.Error("completing a partly-selected group by click drew the marching-ants box")
	}
	if m.antsPending {
		t.Error("completing a partly-selected group by click armed the timer")
	}
}
