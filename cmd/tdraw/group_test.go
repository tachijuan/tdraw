package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/juan/tdraw/internal/fileio"
)

// marqueeSelectBoth drag-selects a region covering the two shapes the group
// tests draw at screen (2,2)-(8,6) and (14,2)-(20,6).
func marqueeSelectBoth(t *testing.T, m *appModel) *appModel {
	t.Helper()
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 1, 1)
	m = sendMouse(t, m, tea.MouseActionMotion, tea.MouseButtonLeft, 21, 7)
	m = sendMouse(t, m, tea.MouseActionRelease, tea.MouseButtonLeft, 21, 7)
	if ids := m.sel.SelectedIDs(); len(ids) != 2 {
		t.Fatalf("marquee selected %d shapes (%v), want 2", len(ids), ids)
	}
	return m
}

// groupSetup draws two rectangles, selects both, and groups them with the key
// a real terminal sends for Shift+G: bubbletea reports shifted printable keys
// as the shifted rune ("G"), never as "shift+g".
func groupSetup(t *testing.T, m *appModel) (idA, idB string) {
	t.Helper()
	a := drawRectAt(t, m, 2, 2, 8, 6)   // interior around screen (5,4)
	b := drawRectAt(t, m, 14, 2, 20, 6) // interior around screen (17,4)
	m = sendKey(t, m, "v")
	m = sendKey(t, m, "escape")
	m = marqueeSelectBoth(t, m)

	m = sendKey(t, m, "G")
	if len(m.doc.Groups) != 1 {
		t.Fatalf("groups = %d after Shift+G (\"G\"), want 1", len(m.doc.Groups))
	}
	return a.ID, b.ID
}

// TestAppGroupRealTerminalKeysEndToEnd walks the whole grouping lifecycle
// through the app with the keys a real terminal produces: group with "G",
// drag a multi-member selection (the group moves together exactly once),
// save with ctrl+s, load the file back, and ungroup with "U". The grouping
// must survive every step until Shift+U explicitly removes it.
func TestAppGroupRealTerminalKeysEndToEnd(t *testing.T) {
	m := newApp(t)
	idA, idB := groupSetup(t, m)

	gid := ""
	for k := range m.doc.Groups {
		gid = k
	}
	for _, id := range []string{idA, idB} {
		if s := m.doc.GetShape(id); s == nil || s.GroupID != gid {
			t.Fatalf("shape %s missing or not grouped: %+v (want GroupID %q)", id, s, gid)
		}
	}

	// Drag with BOTH members selected: each group must move exactly once per
	// motion event, so the drag delta (+3,+1) lands on both shapes unchanged.
	aX, aY := m.doc.GetShape(idA).X, m.doc.GetShape(idA).Y
	bX, bY := m.doc.GetShape(idB).X, m.doc.GetShape(idB).Y
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 5, 4)
	m = sendMouse(t, m, tea.MouseActionMotion, tea.MouseButtonLeft, 8, 5)
	m = sendMouse(t, m, tea.MouseActionRelease, tea.MouseButtonLeft, 8, 5)

	if s := m.doc.GetShape(idA); s.X != aX+3 || s.Y != aY+1 {
		t.Errorf("a at (%d,%d), want (%d,%d)", s.X, s.Y, aX+3, aY+1)
	}
	if s := m.doc.GetShape(idB); s.X != bX+3 || s.Y != bY+1 {
		t.Errorf("b at (%d,%d), want (%d,%d): the group must move together, once", s.X, s.Y, bX+3, bY+1)
	}

	// Save through the app's own ctrl+s path.
	path := filepath.Join(t.TempDir(), "grouped.tdraw")
	m.doc.Filename = path
	m = sendKey(t, m, "ctrl+s")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ctrl+s did not write %s: %v", path, err)
	}
	// The saved file must carry the group on disk, not just in memory.
	if !strings.Contains(string(data), `"groups"`) || !strings.Contains(string(data), gid) {
		t.Errorf("saved file does not mention the group:\n%s", data)
	}

	// Load it back: the grouping must be restored.
	loaded, err := fileio.Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	la, lb := loaded.GetShape(idA), loaded.GetShape(idB)
	if la == nil || lb == nil {
		t.Fatalf("shapes missing after load: a=%v b=%v", la != nil, lb != nil)
	}
	if la.GroupID != gid || lb.GroupID != gid {
		t.Errorf("GroupID lost across save/load: a=%q b=%q, want %q", la.GroupID, lb.GroupID, gid)
	}
	if members := loaded.Groups[gid]; len(members) != 2 {
		t.Errorf("group members after load = %v, want 2", members)
	}
	// The restored group must still move as a unit.
	bX = lb.X
	loaded.MoveShape(la.ID, 1, 0)
	if got := loaded.GetShape(lb.ID).X; got != bX+1 {
		t.Errorf("restored group did not move together: b.X = %d, want %d", got, bX+1)
	}

	// Ungroup with the key a real terminal sends for Shift+U: click one
	// member — the click selects the whole group — and press "U".
	m = sendKey(t, m, "escape")
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 8, 5)
	m = sendMouse(t, m, tea.MouseActionRelease, tea.MouseButtonLeft, 8, 5)
	if ids := m.sel.SelectedIDs(); len(ids) != 2 {
		t.Fatalf("selected %d shapes after clicking a group member, want 2 (the whole group)", len(ids))
	}
	m = sendKey(t, m, "U")
	if len(m.doc.Groups) != 0 {
		t.Errorf("groups = %d after Shift+U (\"U\"), want 0", len(m.doc.Groups))
	}
	if s := m.doc.GetShape(idA); s != nil && s.GroupID != "" {
		t.Errorf("a GroupID = %q after ungroup, want empty", s.GroupID)
	}
}

// TestAppClickGroupMemberSelectsWholeGroup verifies that clicking any member
// of a group selects the entire group (all members come back selected, which
// is what the renderer highlights), while clicking an ungrouped shape still
// selects only that shape.
func TestAppClickGroupMemberSelectsWholeGroup(t *testing.T) {
	m := newApp(t)
	a := drawRectAt(t, m, 2, 2, 8, 6)
	b := drawRectAt(t, m, 14, 2, 20, 6)
	c := drawRectAt(t, m, 26, 2, 32, 6)

	m = sendKey(t, m, "v")
	m = sendKey(t, m, "escape")

	// Marquee-select all three shapes and group them.
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 1, 1)
	m = sendMouse(t, m, tea.MouseActionMotion, tea.MouseButtonLeft, 41, 9)
	m = sendMouse(t, m, tea.MouseActionRelease, tea.MouseButtonLeft, 41, 9)
	if ids := m.sel.SelectedIDs(); len(ids) != 3 {
		t.Fatalf("marquee selected %d shapes (%v), want 3", len(ids), ids)
	}
	m = sendKey(t, m, "G")
	if len(m.doc.Groups) != 1 {
		t.Fatalf("groups = %d after Shift+G, want 1", len(m.doc.Groups))
	}

	// Click member b: the whole group must come back selected.
	m = sendKey(t, m, "escape")
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 17, 4)
	m = sendMouse(t, m, tea.MouseActionRelease, tea.MouseButtonLeft, 17, 4)
	ids := m.sel.SelectedIDs()
	if len(ids) != 3 {
		t.Fatalf("after clicking a group member: selected %d shapes (%v), want all 3", len(ids), ids)
	}
	for _, id := range []string{a.ID, b.ID, c.ID} {
		found := false
		for _, sid := range ids {
			if sid == id {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("group member %s not selected after clicking another member", id)
		}
	}

	// An ungrouped shape still selects alone.
	d := drawRectAt(t, m, 2, 12, 8, 16)
	m = sendKey(t, m, "v")
	m = sendKey(t, m, "escape")
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 5, 14)
	m = sendMouse(t, m, tea.MouseActionRelease, tea.MouseButtonLeft, 5, 14)
	if ids := m.sel.SelectedIDs(); len(ids) != 1 || ids[0] != d.ID {
		t.Fatalf("after clicking ungrouped shape: selected %v, want [%s]", ids, d.ID)
	}
}

// TestAppGroupSurvivesUndoRedo verifies the grouping survives undo/redo:
// undoing a drag keeps the group, undoing the grouping removes it, and redo
// restores both the group and the move.
func TestAppGroupSurvivesUndoRedo(t *testing.T) {
	m := newApp(t)
	idA, idB := groupSetup(t, m)

	gid := ""
	for k := range m.doc.Groups {
		gid = k
	}

	// Drag the group by (+2, 0).
	aX, aY := m.doc.GetShape(idA).X, m.doc.GetShape(idA).Y
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 5, 4)
	m = sendMouse(t, m, tea.MouseActionMotion, tea.MouseButtonLeft, 7, 4)
	m = sendMouse(t, m, tea.MouseActionRelease, tea.MouseButtonLeft, 7, 4)
	if s := m.doc.GetShape(idA); s.X != aX+2 || s.Y != aY {
		t.Fatalf("a at (%d,%d), want (%d,%d)", s.X, s.Y, aX+2, aY)
	}

	// Undo the drag: the group must survive and the move must revert.
	m = sendKey(t, m, "ctrl+z")
	s := m.doc.GetShape(idA)
	if s.X != aX || s.Y != aY {
		t.Errorf("after undo: a at (%d,%d), want (%d,%d)", s.X, s.Y, aX, aY)
	}
	if s.GroupID != gid {
		t.Errorf("grouping lost after undoing a drag: GroupID = %q, want %q", s.GroupID, gid)
	}
	if len(m.doc.Groups) != 1 {
		t.Errorf("groups = %d after undo, want 1", len(m.doc.Groups))
	}

	// Undo the grouping itself, then redo both steps.
	m = sendKey(t, m, "ctrl+z")
	if len(m.doc.Groups) != 0 {
		t.Errorf("groups = %d after undoing the grouping, want 0", len(m.doc.Groups))
	}
	if s := m.doc.GetShape(idA); s.GroupID != "" {
		t.Errorf("a GroupID = %q after undoing the grouping, want empty", s.GroupID)
	}
	m = sendKey(t, m, "ctrl+y")
	m = sendKey(t, m, "ctrl+y")
	if len(m.doc.Groups) != 1 {
		t.Fatalf("groups = %d after redo, want 1", len(m.doc.Groups))
	}
	if s := m.doc.GetShape(idB); s.GroupID != gid {
		t.Errorf("b GroupID = %q after redo, want %q", s.GroupID, gid)
	}
	if s := m.doc.GetShape(idA); s.X != aX+2 || s.Y != aY {
		t.Errorf("after redo: a at (%d,%d), want (%d,%d)", s.X, s.Y, aX+2, aY)
	}
}
