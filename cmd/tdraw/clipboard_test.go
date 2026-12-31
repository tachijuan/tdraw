package main

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/juan/tdraw/internal/model"
)

// pastedShapes returns the shapes the document gained by the last paste: every
// shape whose ID is not one of the originals.
func pastedShapes(t *testing.T, m *appModel, originals ...string) []*model.Shape {
	t.Helper()
	known := make(map[string]bool, len(originals))
	for _, id := range originals {
		known[id] = true
	}
	var out []*model.Shape
	for i := range m.doc.Shapes {
		s := &m.doc.Shapes[i]
		if !known[s.ID] {
			out = append(out, s)
		}
	}
	return out
}

// hasID reports whether ids holds id.
func hasID(ids []string, id string) bool {
	for _, got := range ids {
		if got == id {
			return true
		}
	}
	return false
}

// TestAppCopyPasteSingleShape walks one shape through ctrl+c and ctrl+v: the
// copy carries a fresh ID, lands two cells from where the source WAS (the
// clipboard is a snapshot, not a live alias), keeps the source's attributes,
// arrives as a group of one, and is selected so it can be dragged at once. One
// ctrl+Z removes exactly the paste.
func TestAppCopyPasteSingleShape(t *testing.T) {
	m := newApp(t)
	drawRectAt(t, m, 2, 2, 8, 6)
	id := m.doc.Shapes[0].ID
	// Snapshot the source by value: drawing more shapes later can reallocate the
	// document's shape slice and leave a pointer into the old backing array.
	src := *m.doc.GetShape(id)
	wantX, wantY, wantW, wantH := src.X, src.Y, src.Width, src.Height
	// Attributes the inspector can set: the paste has to inherit all of them.
	s := m.doc.GetShape(id)
	s.FGColor, s.BGColor, s.Shadow, s.ZIndex = "203", "17", true, 4

	m = sendKey(t, m, "ctrl+c")
	if m.clip == nil || len(m.clip.shapes) != 1 {
		t.Fatalf("clipboard = %+v, want the one selected shape", m.clip)
	}
	if !strings.Contains(m.err, "1 object") {
		t.Errorf("status = %q, want it to report one copied object", m.err)
	}

	// Move the source after the copy: a clipboard that aliased the live shape
	// would paste at the moved position instead of where it was copied from.
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 5, 4)
	m = sendMouse(t, m, tea.MouseActionMotion, tea.MouseButtonLeft, 9, 7)
	m = sendMouse(t, m, tea.MouseActionRelease, tea.MouseButtonLeft, 9, 7)
	if got := m.doc.GetShape(id); got.X != wantX+4 || got.Y != wantY+3 {
		t.Fatalf("test setup: source moved to (%d,%d), want (%d,%d)",
			got.X, got.Y, wantX+4, wantY+3)
	}

	m = sendKey(t, m, "ctrl+v")
	if len(m.doc.Shapes) != 2 {
		t.Fatalf("got %d shapes after the paste, want 2", len(m.doc.Shapes))
	}
	got := pastedShapes(t, m, id)
	if len(got) != 1 {
		t.Fatalf("pasted %d shapes, want 1", len(got))
	}
	p := *got[0]
	if p.ID == id {
		t.Errorf("the paste reused the source ID %q", p.ID)
	}
	if p.X != wantX+pasteOffset || p.Y != wantY+pasteOffset {
		t.Errorf("paste at (%d,%d), want (%d,%d) — the position it was copied from, offset",
			p.X, p.Y, wantX+pasteOffset, wantY+pasteOffset)
	}
	if p.Type != src.Type || p.Width != wantW || p.Height != wantH {
		t.Errorf("paste is %v %dx%d, want %v %dx%d", p.Type, p.Width, p.Height, src.Type, wantW, wantH)
	}
	if p.FGColor != "203" || p.BGColor != "17" || !p.Shadow || p.ZIndex != 4 {
		t.Errorf("paste did not inherit the source's attributes: fg=%q bg=%q shadow=%v z=%d",
			p.FGColor, p.BGColor, p.Shadow, p.ZIndex)
	}
	if len(p.Connections) != len(src.Connections) {
		t.Errorf("paste has %d connection points, want %d", len(p.Connections), len(src.Connections))
	}

	// The paste is one group — here a group of one — and it is the selection.
	if p.GroupID == "" {
		t.Fatal("the pasted shape carries no GroupID")
	}
	if members := m.doc.Groups[p.GroupID]; len(members) != 1 || members[0] != p.ID {
		t.Errorf("group %q holds %v, want just the paste", p.GroupID, members)
	}
	if ids := m.sel.SelectedIDs(); len(ids) != 1 || ids[0] != p.ID {
		t.Errorf("selection = %v, want the pasted shape %q", ids, p.ID)
	}
	if a := m.tm.Active(); a == nil || a.Key() != m.sel.Key() {
		t.Errorf("active tool after the paste = %v, want the select tool so the copy can be dragged", a)
	}

	// One undo removes the paste and nothing else.
	m = sendKey(t, m, "ctrl+z")
	if len(m.doc.Shapes) != 1 {
		t.Fatalf("got %d shapes after undo, want the source alone", len(m.doc.Shapes))
	}
	if left := m.doc.GetShape(id); left == nil || left.X != wantX+4 || left.Y != wantY+3 {
		t.Errorf("the source after undo = %+v, want it back where the drag left it", left)
	}
	if len(m.doc.Groups) != 0 {
		t.Errorf("groups after undo = %v, want the paste's group gone", m.doc.Groups)
	}
}

// TestAppPastedShapeDragsAsItsGroup checks the point of keeping the paste
// selected: grabbing it moves the copy without touching the source.
func TestAppPastedShapeDragsAsItsGroup(t *testing.T) {
	m := newApp(t)
	drawRectAt(t, m, 2, 2, 8, 6)
	id := m.doc.Shapes[0].ID

	m = sendKey(t, m, "ctrl+c")
	m = sendKey(t, m, "ctrl+v")
	got := pastedShapes(t, m, id)
	if len(got) != 1 {
		t.Fatalf("pasted %d shapes, want 1", len(got))
	}
	p := *got[0]

	// The paste overlaps the source, so grab a cell inside the copy but clear of
	// both the source and the copy's own resize handle (screen y = world y + 1).
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 9, 8)
	m = sendMouse(t, m, tea.MouseActionMotion, tea.MouseButtonLeft, 13, 11)
	m = sendMouse(t, m, tea.MouseActionRelease, tea.MouseButtonLeft, 13, 11)

	after := m.doc.GetShape(p.ID)
	if after == nil || after.X != p.X+4 || after.Y != p.Y+3 {
		t.Errorf("the pasted shape is at (%d,%d), want (%d,%d)",
			after.X, after.Y, p.X+4, p.Y+3)
	}
	if src := m.doc.GetShape(id); src.X != p.X-pasteOffset || src.Y != p.Y-pasteOffset {
		t.Errorf("the source moved to (%d,%d), want it left at (%d,%d)",
			src.X, src.Y, p.X-pasteOffset, p.Y-pasteOffset)
	}
}

// TestAppCopyPasteLassoSelectionAsOneGroup is the multi-select case: a lasso
// over two grouped rectangles, a lone one and a freehand drawing object. The
// whole paste lands in ONE new group with the sources' own groups untouched, and
// the drawing's cells survive the copy.
func TestAppCopyPasteLassoSelectionAsOneGroup(t *testing.T) {
	m := newApp(t)
	aID := drawRectAt(t, m, 2, 2, 8, 6).ID
	bID := drawRectAt(t, m, 14, 2, 20, 6).ID
	m = sendKey(t, m, "v")
	m = sendKey(t, m, "escape")
	m = marqueeSelectBoth(t, m)
	m = sendKey(t, m, "G")
	// Read the group back through the document: drawRectAt's pointer into the
	// shape slice goes stale as soon as the next shape is appended.
	g1 := m.doc.GetShape(aID).GroupID
	if g1 == "" || g1 != m.doc.GetShape(bID).GroupID {
		t.Fatalf("test setup: a=%q b=%q, want one shared group", g1, m.doc.GetShape(bID).GroupID)
	}
	cID := drawRectAt(t, m, 2, 10, 8, 14).ID // a third box, ungrouped

	// A freehand stroke that the marquee below turns into a drawing object.
	m = sendKey(t, m, "p")
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 5, 18)
	m = sendMouse(t, m, tea.MouseActionMotion, tea.MouseButtonLeft, 10, 18)
	m = sendMouse(t, m, tea.MouseActionRelease, tea.MouseButtonLeft, 10, 18)
	m = sendKey(t, m, "v")

	// Lasso everything: the two grouped boxes, the lone box and the stroke.
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 1, 1)
	m = sendMouse(t, m, tea.MouseActionMotion, tea.MouseButtonLeft, 22, 19)
	m = sendMouse(t, m, tea.MouseActionRelease, tea.MouseButtonLeft, 22, 19)
	ids := m.sel.SelectedIDs()
	if len(ids) != 4 {
		t.Fatalf("the marquee selected %d objects (%v), want 4 (boxes a, b, c and a drawing)", len(ids), ids)
	}
	if !hasID(ids, aID) || !hasID(ids, bID) || !hasID(ids, cID) {
		t.Fatalf("the marquee selected %v, want the three boxes among them", ids)
	}
	drawingCells := 0
	for i := range m.doc.Shapes {
		if m.doc.Shapes[i].Type == model.ShapeFreehand {
			drawingCells = len(m.doc.Shapes[i].Freehand)
		}
	}
	if drawingCells == 0 {
		t.Fatal("the marquee produced no drawing object with cells")
	}

	m = sendKey(t, m, "ctrl+c")
	m = sendKey(t, m, "ctrl+v")

	got := pastedShapes(t, m, ids...)
	if len(got) != 4 {
		t.Fatalf("pasted %d shapes, want 4", len(got))
	}
	// One new group for the whole paste, and it is not the source's group.
	g2 := ""
	for _, p := range got {
		if p.GroupID == "" {
			t.Fatalf("pasted shape %s carries no group", p.ID)
		}
		if g2 == "" {
			g2 = p.GroupID
		} else if p.GroupID != g2 {
			t.Fatalf("the paste spans groups %q and %q, want one group for all of it", g2, p.GroupID)
		}
		if p.GroupID == g1 {
			t.Errorf("a pasted shape kept the source's group %q", g1)
		}
	}
	if members := m.doc.Groups[g2]; len(members) != 4 {
		t.Errorf("the paste's group holds %v, want all 4 copies", members)
	}
	// The sources keep exactly the grouping they were copied with.
	if a2, b2, c2 := m.doc.GetShape(aID), m.doc.GetShape(bID), m.doc.GetShape(cID); a2.GroupID != g1 ||
		b2.GroupID != g1 || c2.GroupID != "" {
		t.Errorf("source groups after the paste: a=%q b=%q c=%q, want %q/%q/\"\"",
			a2.GroupID, b2.GroupID, c2.GroupID, g1, g1)
	}
	if members := m.doc.Groups[g1]; len(members) != 2 {
		t.Errorf("the source group holds %v, want its 2 original members", members)
	}

	// Every copy matches a source in position (offset), geometry and content.
	for _, p := range got {
		match := false
		for _, id := range ids {
			o := m.doc.GetShape(id)
			if o == nil || o.X+pasteOffset != p.X || o.Y+pasteOffset != p.Y ||
				o.Type != p.Type || o.Width != p.Width || o.Height != p.Height {
				continue
			}
			match = true
			if len(o.Freehand) != len(p.Freehand) {
				t.Errorf("the drawing copy holds %d cells, its source %d", len(p.Freehand), len(o.Freehand))
				continue
			}
			for i := range o.Freehand {
				if o.Freehand[i] != p.Freehand[i] {
					t.Errorf("freehand cell %d = %+v, want the source's %+v", i, p.Freehand[i], o.Freehand[i])
				}
			}
		}
		if !match {
			t.Errorf("no source explains the copy at (%d,%d) %v", p.X, p.Y, p.Type)
		}
	}
	// The whole paste is the selection.
	ids2 := m.sel.SelectedIDs()
	if len(ids2) != 4 {
		t.Fatalf("selection after the paste = %v, want the 4 copies", ids2)
	}
	for _, id := range ids2 {
		if !hasID(pastedIDs(got), id) {
			t.Errorf("selection holds %q, which is not one of the pasted copies", id)
		}
	}

	// One undo removes the paste and its group, and nothing else.
	m = sendKey(t, m, "ctrl+z")
	if len(m.doc.Shapes) != 4 {
		t.Fatalf("got %d shapes after undo, want the 4 originals", len(m.doc.Shapes))
	}
	if len(m.doc.Groups) != 1 || len(m.doc.Groups[g1]) != 2 {
		t.Errorf("groups after undo = %v, want only the source group %q", m.doc.Groups, g1)
	}

	// Redo brings the paste back, and dragging the selection then moves the
	// copies as one group while the sources stay put.
	m = sendKey(t, m, "ctrl+y")
	if len(m.doc.Shapes) != 8 {
		t.Fatalf("got %d shapes after redo, want the paste back", len(m.doc.Shapes))
	}
	ids2 = m.sel.SelectedIDs()
	before := make(map[string][2]int, len(m.doc.Shapes))
	for i := range m.doc.Shapes {
		before[m.doc.Shapes[i].ID] = [2]int{m.doc.Shapes[i].X, m.doc.Shapes[i].Y}
	}
	// Screen (9,16) is world (9,15): inside the pasted lone box and outside every
	// source shape, so the drag grabs the copy rather than its original.
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 9, 16)
	m = sendMouse(t, m, tea.MouseActionMotion, tea.MouseButtonLeft, 13, 20)
	m = sendMouse(t, m, tea.MouseActionRelease, tea.MouseButtonLeft, 13, 20)
	for _, id := range ids2 {
		s := m.doc.GetShape(id)
		if s == nil {
			t.Fatalf("pasted shape %q vanished", id)
		}
		if s.X != before[id][0]+4 || s.Y != before[id][1]+4 {
			t.Errorf("copy %q at (%d,%d), want (%d,%d): the group must move as one",
				s.ID, s.X, s.Y, before[id][0]+4, before[id][1]+4)
		}
	}
	for _, id := range ids {
		s := m.doc.GetShape(id)
		if s.X != before[id][0] || s.Y != before[id][1] {
			t.Errorf("source %q moved to (%d,%d), want it left alone at (%d,%d)",
				s.ID, s.X, s.Y, before[id][0], before[id][1])
		}
	}
}

// pastedIDs collects the IDs of shapes.
func pastedIDs(shapes []*model.Shape) []string {
	out := make([]string, 0, len(shapes))
	for _, s := range shapes {
		out = append(out, s.ID)
	}
	return out
}

// twoBoxConnectorApp draws two boxes and a connector between them with the
// connector tool, which leaves the new connector selected, and gives it a label
// and a waypoint so a copy can be checked for both.
func twoBoxConnectorApp(t *testing.T, m *appModel) *appModel {
	t.Helper()
	m = drawRect(t, m, 2, 2, 6, 4)
	m = drawRect(t, m, 12, 2, 16, 4)
	m = sendKey(t, m, "c")
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 7, 3)
	m = sendMouse(t, m, tea.MouseActionMotion, tea.MouseButtonLeft, 10, 3)
	m = sendMouse(t, m, tea.MouseActionRelease, tea.MouseButtonLeft, 12, 3)
	if len(m.doc.Connectors) != 1 {
		t.Fatalf("got %d connectors, want 1", len(m.doc.Connectors))
	}
	c := &m.doc.Connectors[0]
	c.Label = "calls"
	c.Waypoints = []model.Point{{X: 9, Y: 6}}
	if m.sel.SelectedConnectorID() != c.ID {
		t.Fatalf("test setup: selected connector = %q, want %q", m.sel.SelectedConnectorID(), c.ID)
	}
	return m
}

// TestAppCopyPasteConnectorDuplicatesSelectedLine covers the connector half of
// the clipboard: a selected connector copies with its label, style, arrows and
// waypoints and pastes as a second line with a fresh ID, selected. Its
// endpoints keep pointing at the shapes they link, because those shapes were not
// part of the selection and did not move.
func TestAppCopyPasteConnectorDuplicatesSelectedLine(t *testing.T) {
	m := twoBoxConnectorApp(t, newApp(t))
	orig := m.doc.Connectors[0]

	m = sendKey(t, m, "ctrl+c")
	if m.clip == nil || m.clip.connector == nil {
		t.Fatalf("clipboard = %+v, want the connector", m.clip)
	}
	m = sendKey(t, m, "ctrl+v")
	if len(m.doc.Connectors) != 2 {
		t.Fatalf("got %d connectors after the paste, want 2", len(m.doc.Connectors))
	}
	var got *model.Connector
	for i := range m.doc.Connectors {
		if m.doc.Connectors[i].ID != orig.ID {
			got = &m.doc.Connectors[i]
		}
	}
	if got == nil {
		t.Fatal("the paste reused the source connector's ID")
	}
	if got.FromShape != orig.FromShape || got.ToShape != orig.ToShape ||
		got.FromPoint != orig.FromPoint || got.ToPoint != orig.ToPoint {
		t.Errorf("the copied line re-anchored to %q..%q, want the same shapes %q..%q",
			got.FromShape, got.ToShape, orig.FromShape, orig.ToShape)
	}
	if got.Label != orig.Label || got.Style != orig.Style || got.ArrowEnd != orig.ArrowEnd ||
		got.Router != orig.Router {
		t.Errorf("the copy lost the source's attributes: %+v, want %+v", got, orig)
	}
	if len(got.Waypoints) != 1 || got.Waypoints[0] != orig.Waypoints[0] {
		t.Errorf("waypoints = %v, want the source's %v (the shapes did not move)", got.Waypoints, orig.Waypoints)
	}
	if m.sel.SelectedConnectorID() != got.ID {
		t.Errorf("selected connector = %q, want the copy %q", m.sel.SelectedConnectorID(), got.ID)
	}

	m = sendKey(t, m, "ctrl+z")
	if len(m.doc.Connectors) != 1 {
		t.Errorf("got %d connectors after undo, want 1", len(m.doc.Connectors))
	}
}

// TestAppPasteReanchorsConnectorToPastedShapes covers the case where a copy
// holds shapes AND a connector: the pasted line re-anchors to the pasted
// shapes' connection points and its waypoints follow them.
//
// The clipboard is filled directly because the select tool keeps a shape
// selection and a connector selection mutually exclusive — no key press can
// currently select both — while the clipboard format and the paste still carry
// both.
func TestAppPasteReanchorsConnectorToPastedShapes(t *testing.T) {
	m := twoBoxConnectorApp(t, newApp(t))
	orig := m.doc.Connectors[0]

	m.clip = &clipSelection{
		shapes:    []model.Shape{*m.doc.GetShape(orig.FromShape).Clone(), *m.doc.GetShape(orig.ToShape).Clone()},
		connector: orig.Clone(),
	}
	fromX, toX := m.doc.GetShape(orig.FromShape).X, m.doc.GetShape(orig.ToShape).X

	m = sendKey(t, m, "ctrl+v")
	if len(m.doc.Shapes) != 4 || len(m.doc.Connectors) != 2 {
		t.Fatalf("after the paste: %d shapes, %d connectors, want 4 and 2",
			len(m.doc.Shapes), len(m.doc.Connectors))
	}
	var got *model.Connector
	for i := range m.doc.Connectors {
		if m.doc.Connectors[i].ID != orig.ID {
			got = &m.doc.Connectors[i]
		}
	}
	if got == nil {
		t.Fatal("the pasted line reused the source's ID")
	}
	newFrom, newTo := m.doc.GetShape(got.FromShape), m.doc.GetShape(got.ToShape)
	if newFrom == nil || newTo == nil {
		t.Fatalf("the pasted line anchors to shapes that do not exist: %q..%q", got.FromShape, got.ToShape)
	}
	if newFrom.X != fromX+pasteOffset || newTo.X != toX+pasteOffset {
		t.Errorf("the pasted endpoints sit on shapes at (%d,%d), want copies offset by %d",
			newFrom.X, newTo.X, pasteOffset)
	}
	if len(got.Waypoints) != 1 || got.Waypoints[0] != (model.Point{X: orig.Waypoints[0].X + pasteOffset, Y: orig.Waypoints[0].Y + pasteOffset}) {
		t.Errorf("waypoints = %v, want them translated by %d in both axes", got.Waypoints, pasteOffset)
	}
	// The copies are one group and the selection.
	if newFrom.GroupID == "" || newFrom.GroupID != newTo.GroupID {
		t.Errorf("the pasted shapes are not one group: %q and %q", newFrom.GroupID, newTo.GroupID)
	}
	if ids := m.sel.SelectedIDs(); len(ids) != 2 || !hasID(ids, newFrom.ID) || !hasID(ids, newTo.ID) {
		t.Errorf("selection = %v, want the 2 pasted shapes", ids)
	}
}

// TestAppCopyPasteEmptyClipboardMessages covers both no-ops: ctrl+c with nothing
// selected clears the clipboard, and ctrl+v with an empty one changes nothing.
func TestAppCopyPasteEmptyClipboardMessages(t *testing.T) {
	m := newApp(t)
	drawRectAt(t, m, 4, 3, 9, 7)

	m = sendKey(t, m, "v")
	m = sendKey(t, m, "escape")
	if ids := m.sel.SelectedIDs(); len(ids) != 0 {
		t.Fatalf("test setup: selection = %v, want empty", ids)
	}
	m = sendKey(t, m, "ctrl+c")
	if !m.clip.empty() {
		t.Errorf("clipboard still holds %+v after copying nothing", m.clip)
	}
	if !strings.Contains(m.err, "Clipboard cleared") {
		t.Errorf("status = %q, want it to say the clipboard was cleared", m.err)
	}

	m = sendKey(t, m, "ctrl+v")
	if len(m.doc.Shapes) != 1 {
		t.Errorf("got %d shapes after pasting into an empty clipboard, want 1", len(m.doc.Shapes))
	}
	if !strings.Contains(m.err, "empty") {
		t.Errorf("status = %q, want it to report an empty clipboard", m.err)
	}
}

// TestAppCopyPasteKeysBelongToOpenDialogs verifies ctrl+c/ctrl+v do not hijack
// the keys of a modal field: with the save prompt open they type into it (and
// the prompt's own ctrl+c still quits) and the clipboard stays empty, and the
// same holds inside the mermaid importer.
func TestAppCopyPasteKeysBelongToOpenDialogs(t *testing.T) {
	m := newApp(t)
	drawRectAt(t, m, 4, 3, 9, 7)
	m = sendKey(t, m, "v")
	m = sendKey(t, m, "ctrl+s")
	if m.promptKind != "save" {
		t.Fatalf("prompt = %q, want the save prompt", m.promptKind)
	}

	m = sendKey(t, m, "ctrl+v")
	if m.clip != nil {
		t.Errorf("ctrl+v pasted while the prompt was open: clipboard = %+v", m.clip)
	}
	if !strings.Contains(m.promptBuf, "ctrl+v") {
		t.Errorf("prompt buffer = %q, want the typed key in it", m.promptBuf)
	}
	if len(m.doc.Shapes) != 1 {
		t.Errorf("got %d shapes with the prompt open, want 1", len(m.doc.Shapes))
	}

	m = sendKey(t, m, "ctrl+c")
	if m.clip != nil {
		t.Errorf("ctrl+c copied while the prompt was open: clipboard = %+v", m.clip)
	}
	if !m.quitting {
		t.Error("the prompt's ctrl+c should still quit")
	}

	// The mermaid importer owns its keys the same way.
	m = newApp(t)
	drawRectAt(t, m, 4, 3, 9, 7)
	m = sendKey(t, m, "i")
	if !m.importingMermaid {
		t.Fatal("the mermaid dialog did not open")
	}
	m = sendKey(t, m, "ctrl+v")
	if m.clip != nil || len(m.doc.Shapes) != 1 {
		t.Errorf("ctrl+v leaked out of the mermaid dialog: clip=%+v shapes=%d", m.clip, len(m.doc.Shapes))
	}
	if len(m.mermaidLines) != 1 || m.mermaidLines[0] != "ctrl+v" {
		t.Errorf("mermaid source = %q, want the typed key in it", m.mermaidLines)
	}
	m = sendKey(t, m, "ctrl+c")
	if m.clip != nil || !m.quitting {
		t.Errorf("ctrl+c in the mermaid dialog: clip=%+v quitting=%v, want no copy and a quit", m.clip, m.quitting)
	}
}

// TestAppHelpOverlayDocumentsCopyPaste verifies the help overlay lists the new
// keys and that the entry survives compositing over a 24-row terminal: the
// dialog's bottom rows are clipped at that height, so an entry added to a
// column that is already cut off would document nothing.
func TestAppHelpOverlayDocumentsCopyPaste(t *testing.T) {
	h := NewHelpOverlay()
	h.Toggle()
	if out := h.Render(); !strings.Contains(out, "ctrl+c/v") || !strings.Contains(out, "copy/paste") {
		t.Errorf("help overlay is missing the copy/paste entry:\n%s", out)
	}

	m := newApp(t)
	drawRectAt(t, m, 5, 3, 14, 9)
	m = sendKey(t, m, "?")
	if !strings.Contains(stripANSI(m.View()), "copy/paste") {
		t.Errorf("the copy/paste entry is not visible in a %dx%d frame:\n%s",
			m.winW, m.winH, stripANSI(m.View()))
	}
}

// TestAppCopyPasteTextEditingKeepsCtrlC verifies text editing keeps its own
// ctrl+c (it quits) rather than copying the shape being edited.
func TestAppCopyPasteTextEditingKeepsCtrlC(t *testing.T) {
	m := newApp(t)
	s := drawRectAt(t, m, 4, 3, 14, 9)
	m = sendKey(t, m, "t")
	m.text.Begin(m.doc, s.ID)
	if !m.text.Editing() {
		t.Fatal("test setup: the text editor did not open")
	}

	m = sendKey(t, m, "ctrl+c")
	if m.clip != nil {
		t.Errorf("ctrl+c copied while editing text: clipboard = %+v", m.clip)
	}
	if !m.quitting {
		t.Error("ctrl+c while editing text should quit, as it always has")
	}
}
