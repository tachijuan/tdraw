package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/juan/tdraw/internal/figlet"
	"github.com/juan/tdraw/internal/model"
)

// newShapeApp builds an app with one shape already in the document and
// selected, ready for the object inspector to be opened over it.
func newShapeApp(t *testing.T, s *model.Shape) *appModel {
	t.Helper()
	m := newApp(t)
	m.doc.AddShape(s)
	m.sel.SetSelected(s.ID)
	return m
}

func testRect(x, y, w, h int) *model.Shape {
	s := model.NewShape(model.ShapeRect, x, y, w, h)
	s.Content = []string{strings.Repeat(" ", w-2), strings.Repeat(" ", w-2)}
	return s
}

// openInspector presses 's' and fails the test when the inspector does not
// open.
func openInspector(t *testing.T, m *appModel) *appModel {
	t.Helper()
	next := sendKey(t, m, "s")
	if next.insp == nil {
		t.Fatalf("inspector did not open with 's'")
	}
	return next
}

// shapeAt fetches a shape from the document. Every inspector edit commits a
// transaction, and committing replaces the document's shapes with clones, so
// pointers held across edits go stale: always re-fetch.
func shapeAt(t *testing.T, m *appModel, id string) *model.Shape {
	t.Helper()
	s := m.doc.GetShape(id)
	if s == nil {
		t.Fatalf("shape %q is gone", id)
	}
	return s
}

// TestInspectorOpensWithSelectionAndCloses verifies 's' opens the object
// inspector only while the select tool holds a selection, that the modal is
// composited over the canvas, and that Esc closes it.
func TestInspectorOpensWithSelectionAndCloses(t *testing.T) {
	s := testRect(5, 5, 10, 4)
	m := newShapeApp(t, s)

	// Without a selection 's' does nothing.
	m2 := newApp(t)
	m2 = sendKey(t, m2, "s")
	if m2.insp != nil {
		t.Fatalf("inspector opened with no selection")
	}

	m = openInspector(t, m)
	if m.insp.shapeID != s.ID {
		t.Fatalf("inspector edits %q, want %q", m.insp.shapeID, s.ID)
	}
	view := m.View()
	if findRow(modalRows(view), "Inspector") < 0 {
		t.Fatalf("inspector modal is not composited over the canvas:\n%s", view)
	}
	// The property rows are all listed.
	for _, sub := range []string{"fill", "border", "shadow", "align", "top", "right", "bottom", "left"} {
		if findRow(modalRows(view), sub) < 0 {
			t.Errorf("inspector modal is missing row %q:\n%s", sub, view)
		}
	}

	// Esc closes it.
	m = sendKey(t, m, "esc")
	if m.insp != nil {
		t.Fatalf("esc did not close the inspector")
	}
	// Re-pressing 's' from inside also closes it.
	m = openInspector(t, m)
	m = sendKey(t, m, "s")
	if m.insp != nil {
		t.Fatalf("'s' did not close the inspector")
	}
}

// TestInspectorFillAndBorderEditsApplyLive verifies the fill-character and
// border cycles apply to the shape immediately and change the rendered canvas.
func TestInspectorFillAndBorderEditsApplyLive(t *testing.T) {
	s := testRect(5, 5, 10, 4)
	m := openInspector(t, newShapeApp(t, s))

	before := m.View()

	// Row 0 is the fill: right steps it to the next cycle entry ('.' after
	// the default space).
	m = sendKey(t, m, "right")
	if got := shapeAt(t, m, s.ID).FillChar; got != '.' {
		t.Fatalf("fill char = %q, want '.'", got)
	}

	// Row 1 is the border: right steps single -> double.
	m = sendKey(t, m, "down")
	m = sendKey(t, m, "right")
	if got := shapeAt(t, m, s.ID).BorderStyle; got != model.BorderDouble {
		t.Fatalf("border = %v, want double", got)
	}

	if m.View() == before {
		t.Fatalf("canvas did not change after fill/border edits")
	}

	// Rows 2-3 are the colours, row 4 the shadow, row 5 the alignment.
	m = sendKey(t, m, "down") // fg
	m = sendKey(t, m, "right")
	if got := shapeAt(t, m, s.ID).FGColor; got != "196" {
		t.Fatalf("fg = %q, want the first palette entry 196", got)
	}
	m = sendKey(t, m, "down") // bg
	m = sendKey(t, m, "right")
	if got := shapeAt(t, m, s.ID).BGColor; got != "196" {
		t.Fatalf("bg = %q, want the first palette entry 196", got)
	}
	m = sendKey(t, m, "down") // shadow
	m = sendKey(t, m, "right")
	if !shapeAt(t, m, s.ID).Shadow {
		t.Fatalf("shadow did not toggle on")
	}
	m = sendKey(t, m, "down") // align
	m = sendKey(t, m, "right")
	if got := shapeAt(t, m, s.ID).TextAlign; got != model.AlignRight {
		t.Fatalf("align = %v, want right", got)
	}

	// Each edit is one undo step: undo walks back the last one (align).
	m = sendKey(t, m, "ctrl+z")
	if got := shapeAt(t, m, s.ID).TextAlign; got != model.AlignCenter {
		t.Fatalf("undo did not restore the alignment, got %v", got)
	}
}

// TestInspectorConnectionPointCountsAndConnectorRenumbering covers the
// templated connection points: raising a side's count adds evenly spread
// points a connector can reference, lowering it renumbers surviving references
// and drops connectors on removed points.
func TestInspectorConnectionPointCountsAndConnectorRenumbering(t *testing.T) {
	a := testRect(5, 5, 10, 6)
	b := testRect(30, 5, 10, 4)
	m := newShapeApp(t, a)
	m.doc.AddShape(b)
	m = openInspector(t, m)

	// A connector from B into A's left point (default index 3) must survive a
	// top-side reshaping, renumbered to the point's new index.
	sa := shapeAt(t, m, a.ID)
	left := -1
	for i, cp := range sa.Connections {
		if cp.Side == model.SideLeft {
			left = i
		}
	}
	if left < 0 {
		t.Fatalf("shape has no left connection point")
	}
	c := model.NewConnector(b.ID, 0, a.ID, left)
	m.doc.AddConnector(c)

	// Row 6 is the top-side count: two presses of right set it to 3.
	for i := 0; i < 6; i++ {
		m = sendKey(t, m, "down")
	}
	m = sendKey(t, m, "right")
	m = sendKey(t, m, "right")

	sa = shapeAt(t, m, a.ID)
	if got := sa.SidePointCount(model.SideTop); got != 3 {
		t.Fatalf("top points = %d, want 3", got)
	}
	if got := len(sa.Connections); got != 6 {
		t.Fatalf("connections = %d, want 6 (3 kept + 2 spread)", got)
	}
	// The surviving left-point connector was renumbered, not dropped.
	got := m.doc.GetConnector(c.ID)
	if got == nil {
		t.Fatalf("connector was dropped while its point survived")
	}
	if got.ToShape != a.ID || got.ToPoint < 0 || got.ToPoint >= len(sa.Connections) {
		t.Fatalf("renumbered endpoint %d does not index the shape's points", got.ToPoint)
	}
	if sa.Connections[got.ToPoint].Side != model.SideLeft {
		t.Fatalf("renumbered point changed side: %v", sa.Connections[got.ToPoint].Side)
	}
	// The new top points sit on the top edge, spread along it.
	for i, cp := range sa.Connections {
		if cp.Side != model.SideTop {
			continue
		}
		if cp.OffsetY != 0 || cp.OffsetX < 1 || cp.OffsetX > sa.Width-1 {
			t.Fatalf("top point %d at offset (%d,%d) is not spread along the top edge", i, cp.OffsetX, cp.OffsetY)
		}
	}

	// A connector onto one of the new top points references a point that
	// lowering the count back to 1 removes.
	topIdx := -1
	for i, cp := range sa.Connections {
		if cp.Side == model.SideTop {
			// The last top point is one of the two spread additions.
			topIdx = i
		}
	}
	c2 := model.NewConnector(a.ID, topIdx, b.ID, 0)
	m.doc.AddConnector(c2)

	m = sendKey(t, m, "left")
	m = sendKey(t, m, "left")
	sa = shapeAt(t, m, a.ID)
	if got := sa.SidePointCount(model.SideTop); got != 1 {
		t.Fatalf("top points = %d, want 1 after lowering", got)
	}
	if m.doc.GetConnector(c2.ID) != nil {
		t.Fatalf("connector on a removed point survived the count drop")
	}
	// The renumbered left-point connector still exists and still attaches to
	// the left side.
	got = m.doc.GetConnector(c.ID)
	if got == nil {
		t.Fatalf("surviving connector was dropped")
	}
	if sa.Connections[got.ToPoint].Side != model.SideLeft {
		t.Fatalf("surviving connector no longer attaches to the left side")
	}
}

// TestInspectorFigletFontSwitchRegeneratesBanner verifies that picking a font
// on the inspector regenerates a banner's content in that font and resizes the
// shape to fit.
func TestInspectorFigletFontSwitchRegeneratesBanner(t *testing.T) {
	m := newApp(t)
	banner := m.figlet.GenerateAt("AB", 5, 5, m.doc)
	m.sel.SetSelected(banner.ID)
	m = openInspector(t, m)

	if banner.Source != "AB" {
		t.Fatalf("banner source = %q, want AB", banner.Source)
	}
	if got := len(banner.Content); got != 6 {
		t.Fatalf("standard banner has %d rows, want 6", got)
	}

	// The font rows sit after the ten property rows; the second one is Small.
	for i := 0; i < 11; i++ {
		m = sendKey(t, m, "down")
	}
	m = sendKey(t, m, "enter")

	if m.figlet.FontName() != "Small" {
		t.Fatalf("tool font = %q, want Small", m.figlet.FontName())
	}
	s := shapeAt(t, m, banner.ID)
	if len(s.Content) != 5 {
		t.Fatalf("banner has %d rows after switching to Small, want 5", len(s.Content))
	}
	if s.Source != "AB" {
		t.Fatalf("banner source changed to %q", s.Source)
	}
	// The shape was resized to the regenerated banner.
	wantW := 0
	for _, l := range s.Content {
		if n := len([]rune(l)); n > wantW {
			wantW = n
		}
	}
	if s.Height != len(s.Content) || s.Width < wantW {
		t.Fatalf("banner shape not resized to fit: %dx%d for %d rows", s.Width, s.Height, len(s.Content))
	}
	// The regenerated banner is left-aligned art, and the still-open inspector
	// marks the new font as current.
	if s.TextAlign != model.AlignLeft {
		t.Fatalf("banner alignment = %v, want left", s.TextAlign)
	}
	if findRow(modalRows(m.View()), "◀ current") < 0 {
		t.Fatalf("no font row is marked current:\n%s", m.View())
	}
}

// pagedFixtureFLF writes a directory of synthetic 2-line-tall figlet fonts
// and points FIGLET_FONTDIR at it, so the font-list paging test has a known
// number of fonts regardless of what the machine has installed. The external
// font cache is reset before and after.
func pagedFixtureFonts(t *testing.T, count int) {
	t.Helper()
	dir := t.TempDir()
	var codes []int
	for c := 32; c <= 126; c++ {
		codes = append(codes, c)
	}
	codes = append(codes, 196, 214, 220, 228, 246, 252, 223)
	var body strings.Builder
	for _, code := range codes {
		fmt.Fprintf(&body, "%c1@\n%c2@@\n", code, code)
	}
	for i := 0; i < count; i++ {
		content := fmt.Sprintf("flf2a$ 2 2 12 -1 1\n# paged fixture\n%s", body.String())
		name := filepath.Join(dir, fmt.Sprintf("pagefont%02d.flf", i))
		if err := os.WriteFile(name, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("FIGLET_FONTDIR", dir)
	figlet.ResetExternalFonts()
	t.Cleanup(figlet.ResetExternalFonts)
}

// TestInspectorFontListPages verifies that the inspector windows the font
// list when there are more fonts than fit: one page is drawn with a header
// counting the whole list, PageDown/PageUp move the cursor a page at a time
// and the window follows the cursor.
func TestInspectorFontListPages(t *testing.T) {
	const extra = 25 // 5 built-ins + 25 fixtures = 30 fonts, more than one page
	pagedFixtureFonts(t, extra)

	m := newApp(t)
	// A tall window so the page is the capped 20 fonts and the math below is
	// the same on any machine's default terminal height.
	m.winH = 60
	w, h := m.canvasSize()
	m.cv.SetViewportSize(w, h)
	page := inspectorFontPage(h)

	banner := m.figlet.GenerateAt("AB", 5, 5, m.doc)
	m.sel.SetSelected(banner.ID)
	m = openInspector(t, m)

	total := 5 + extra
	fontNames := append([]string{"Standard", "Small", "Big", "Shadow", "Banner3"},
		fmt.Sprintf("pagefont%02d", extra-1))
	for i := 0; i < extra-1; i++ {
		fontNames = append(fontNames, fmt.Sprintf("pagefont%02d", i))
	}
	countFontRows := func(view string) int {
		n := 0
		for _, l := range modalRows(view) {
			for _, name := range fontNames {
				if strings.Contains(l, name) {
					n++
					break
				}
			}
		}
		return n
	}

	view := m.View()
	header := fmt.Sprintf("figlet fonts 1–%d of %d", page, total)
	if findRow(modalRows(view), header) < 0 {
		t.Fatalf("font list is not windowed with a %q header:\n%s", header, view)
	}
	// Exactly one page of font rows is drawn, not all 30.
	if n := countFontRows(view); n != page {
		t.Fatalf("%d font rows drawn, want one page of %d:\n%s", n, page, view)
	}
	if findRow(modalRows(view), fmt.Sprintf("↓ %d more fonts", total-page)) < 0 {
		t.Fatalf("no hint counting the fonts below the page:\n%s", view)
	}

	// Two PageDowns move the cursor two pages down; with 30 fonts the second
	// press lands on the last row, and the window re-anchors on the final
	// page of fonts.
	m = sendKey(t, m, "pgdown")
	m = sendKey(t, m, "pgdown")
	view = m.View()
	want := fmt.Sprintf("figlet fonts %d–%d of %d", total-page+1, total, total)
	if findRow(modalRows(view), want) < 0 {
		t.Fatalf("pgdown did not re-anchor the font list on %q:\n%s", want, view)
	}
	if findRow(modalRows(view), fmt.Sprintf("↑ %d more fonts", total-page)) < 0 {
		t.Fatalf("no hint counting the fonts scrolled above the page:\n%s", view)
	}

	// PageUp walks the cursor back onto the first page.
	m = sendKey(t, m, "pgup")
	view = m.View()
	if findRow(modalRows(view), header) < 0 {
		t.Fatalf("pgup did not return to the first page:\n%s", view)
	}
}

// TestSpreadSideOffsets covers the point-spreading helper the inspector's
// per-side counts are built on.
func TestSpreadSideOffsets(t *testing.T) {
	if got := model.SpreadSideOffsets(0, 10); len(got) != 0 {
		t.Fatalf("n=0 returned %v, want none", got)
	}
	// A single point sits at the middle, matching the default connection point.
	if got := model.SpreadSideOffsets(1, 10); len(got) != 1 || got[0] != 5 {
		t.Fatalf("n=1 span=10 returned %v, want [5]", got)
	}
	// More points spread evenly between the first and last interior cells.
	got := model.SpreadSideOffsets(3, 10)
	if len(got) != 3 || got[0] != 1 || got[1] != 5 || got[2] != 9 {
		t.Fatalf("n=3 span=10 returned %v, want [1 5 9]", got)
	}
	// The count clamps to the side's interior cells.
	if got := model.SpreadSideOffsets(20, 10); len(got) != 9 {
		t.Fatalf("n=20 span=10 returned %d points, want 9", len(got))
	}
	// Every spread position is strictly inside the corners.
	for _, off := range model.SpreadSideOffsets(5, 12) {
		if off < 1 || off > 11 {
			t.Fatalf("offset %d outside the interior cells [1,11]", off)
		}
	}
}

// TestReshapeConnectionsRenumbers covers the document-level renumbering the
// inspector drives: surviving points keep their connectors (renumbered) and
// removed points drop them.
func TestReshapeConnectionsRenumbers(t *testing.T) {
	doc := model.NewDocument()
	a := testRect(5, 5, 10, 6)
	doc.AddShape(a)
	b := testRect(30, 5, 4, 4)
	doc.AddShape(b)
	sa := doc.GetShape(a.ID)

	// A connector onto A's left point (default index 3) and one onto its top
	// point (index 0).
	toLeft := model.NewConnector(b.ID, 0, a.ID, 3)
	toTop := model.NewConnector(b.ID, 0, a.ID, 0)
	doc.AddConnector(toLeft)
	doc.AddConnector(toTop)

	removed := doc.ReshapeConnections(a.ID, model.SideTop, 3)
	if removed != 0 {
		t.Fatalf("ReshapeConnections removed %d connectors, want 0", removed)
	}
	// The left-point connector follows its point to the rebuilt index and
	// still resolves on the left side.
	got := doc.GetConnector(toLeft.ID)
	if got == nil {
		t.Fatalf("left-point connector was dropped")
	}
	if sa.Connections[got.ToPoint].Side != model.SideLeft {
		t.Fatalf("renumbered endpoint is on side %v, want left", sa.Connections[got.ToPoint].Side)
	}
	// The top-point connector followed the old top point to one of the three
	// spread positions.
	got = doc.GetConnector(toTop.ID)
	if got == nil {
		t.Fatalf("top-point connector was dropped")
	}
	if sa.Connections[got.ToPoint].Side != model.SideTop {
		t.Fatalf("renumbered endpoint is on side %v, want top", sa.Connections[got.ToPoint].Side)
	}

	// Dropping the top side back to one point keeps both: each referenced the
	// original top point, which survives the reshaping.
	removed = doc.ReshapeConnections(a.ID, model.SideTop, 1)
	if removed != 0 {
		t.Fatalf("dropping to one point removed %d connectors, want 0", removed)
	}
	if doc.GetConnector(toTop.ID) == nil {
		t.Fatalf("connector on the surviving top point was dropped")
	}
	// Emptying the top side removes every connector that referenced a top
	// point, and only those.
	removed = doc.ReshapeConnections(a.ID, model.SideTop, 0)
	if removed != 1 {
		t.Fatalf("emptying the top side removed %d connectors, want 1", removed)
	}
	if doc.GetConnector(toTop.ID) != nil {
		t.Fatalf("connector on a removed point survived")
	}
	if doc.GetConnector(toLeft.ID) == nil {
		t.Fatalf("the left-side connector was dropped with the top side")
	}
}
