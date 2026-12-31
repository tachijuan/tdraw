package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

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

// newConnectorApp builds an app with two shapes joined by a connector that the
// select tool holds selected, ready for the connector panel to be opened over
// it.
func newConnectorApp(t *testing.T) (*appModel, *model.Connector) {
	t.Helper()
	m := newApp(t)
	a := testRect(5, 5, 10, 4)
	b := testRect(30, 5, 10, 4)
	m.doc.AddShape(a)
	m.doc.AddShape(b)
	// The right edge of A into the left edge of B: the default connection
	// points those two shapes carry.
	c := model.NewConnector(a.ID, 1, b.ID, 3)
	m.doc.AddConnector(c)
	m.sel.SetSelectedConnector(c.ID)
	return m, c
}

// openConnInspector presses 's' with a connector selected and fails the test
// when the connector panel does not open.
func openConnInspector(t *testing.T, m *appModel) *appModel {
	t.Helper()
	next := sendKey(t, m, "s")
	if next.insp == nil {
		t.Fatalf("inspector did not open with 's' on a selected connector")
	}
	if next.insp.shapeID != "" {
		t.Fatalf("the panel opened in shape mode for %q", next.insp.shapeID)
	}
	return next
}

// connAt fetches a connector from the document, re-fetched after every commit
// (the same reason as shapeAt).
func connAt(t *testing.T, m *appModel, id string) *model.Connector {
	t.Helper()
	c := m.doc.GetConnector(id)
	if c == nil {
		t.Fatalf("connector %q is gone", id)
	}
	return c
}

// TestConnectorInspectorEditsStyleArrowsRouterLabelAndDelete verifies 's' opens
// a panel for a selected connector and that every property it lists applies to
// the document and shows up in the rendered view: the line style, the arrow
// head on each end, the router, the label (typed inline), and the connector's
// removal.
func TestConnectorInspectorEditsStyleArrowsRouterLabelAndDelete(t *testing.T) {
	m, c := newConnectorApp(t)
	id := c.ID

	// Without a selected connector or shape 's' does nothing.
	bare := sendKey(t, newApp(t), "s")
	if bare.insp != nil {
		t.Fatal("inspector opened with nothing selected")
	}

	before := m.View()
	m = openConnInspector(t, m)
	if m.insp.connID != id {
		t.Fatalf("panel edits %q, want %q", m.insp.connID, id)
	}
	view := m.View()
	for _, sub := range []string{"Inspector — connector", "line style", "arrow start",
		"arrow end", "router", "label", "delete"} {
		if findRow(modalRows(view), sub) < 0 {
			t.Errorf("connector panel is missing %q:\n%s", sub, view)
		}
	}

	// Row 0 is the line style: right steps solid -> dashed, and the canvas
	// redraws the line.
	m = sendKey(t, m, "right")
	if got := connAt(t, m, id).Style; got != model.ConnectorDashed {
		t.Fatalf("style = %v, want dashed", got)
	}
	if findRow(modalRows(m.View()), "dashed") < 0 {
		t.Fatalf("the panel does not show the new style:\n%s", m.View())
	}

	// Row 1 is the start arrow (off by default): right turns it on.
	m = sendKey(t, m, "down")
	m = sendKey(t, m, "right")
	if got := connAt(t, m, id).ArrowStart; !got {
		t.Fatal("the start arrow did not turn on")
	}

	// Row 2 is the end arrow (on by default): right turns it off, and the
	// arrowhead leaves the canvas.
	m = sendKey(t, m, "down")
	m = sendKey(t, m, "right")
	if got := connAt(t, m, id).ArrowEnd; got {
		t.Fatal("the end arrow did not turn off")
	}

	// Row 3 is the router: right switches to staircase routing, which the
	// renderer follows.
	m = sendKey(t, m, "down")
	m = sendKey(t, m, "right")
	if got := connAt(t, m, id).Router; got != model.RouterStaircase {
		t.Fatalf("router = %v, want staircase", got)
	}
	if m.View() == before {
		t.Fatal("the canvas did not change after the connector edits")
	}

	// Row 4 is the label: enter starts typing it, the runes go in, and enter
	// applies them to the connector and the drawing.
	m = sendKey(t, m, "down")
	m = sendKey(t, m, "enter")
	if !m.insp.labelEdit {
		t.Fatal("enter did not start editing the label")
	}
	m = typeRunes(t, m, "data")
	m = sendSpecial(t, m, tea.KeyEnter)
	if got := connAt(t, m, id).Label; got != "data" {
		t.Fatalf("label = %q, want %q", got, "data")
	}
	if findRow(modalRows(m.View()), `"data"`) < 0 {
		t.Fatalf("the panel does not show the new label:\n%s", m.View())
	}
	if findRow(modalRows(m.View()), "data") < 0 {
		t.Errorf("the label is not drawn on the connector:\n%s", m.View())
	}

	// Each edit is one undo step: undo walks back the label.
	m = sendKey(t, m, "ctrl+z")
	if got := connAt(t, m, id).Label; got != "" {
		t.Fatalf("undo did not restore the empty label, got %q", got)
	}

	// Undo closed the panel with the rest of the history walk, so it is reopened
	// for the last row: entering the delete row removes the connector and closes
	// the panel with it.
	m = openConnInspector(t, m)
	for i := 0; i < 5; i++ {
		m = sendKey(t, m, "down")
	}
	m = sendKey(t, m, "enter")
	if m.doc.GetConnector(id) != nil {
		t.Fatal("the delete row did not remove the connector")
	}
	if m.insp != nil {
		t.Fatal("the panel stayed open after deleting its connector")
	}
}

// TestConnectorInspectorClosesOnEscAndMouseClick verifies the connector panel
// is dismissed by Esc and by a mouse press outside the panel (click-out to
// close), like the shape panel.
func TestConnectorInspectorClosesOnEscAndMouseClick(t *testing.T) {
	m, c := newConnectorApp(t)

	m = openConnInspector(t, m)
	m = sendKey(t, m, "esc")
	if m.insp != nil {
		t.Fatal("esc did not close the connector panel")
	}

	m = openConnInspector(t, m)
	// The panel opens beside the line it edits, to the right of the endpoint
	// box; a press well left of it is outside the panel.
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 5, 12)
	if m.insp != nil {
		t.Fatal("a mouse press outside the panel did not dismiss the connector panel")
	}
	// The connector itself survived the click that closed the panel.
	if m.doc.GetConnector(c.ID) == nil {
		t.Fatal("closing the panel deleted the connector")
	}
}

// TestConnectorInspectorLabelEditIsConfirmedNotCancelled verifies that Esc while
// typing a label applies it and leaves the panel open, so a label can be
// corrected without dismissing the dialog.
func TestConnectorInspectorLabelEditIsConfirmedNotCancelled(t *testing.T) {
	m, c := newConnectorApp(t)
	m = openConnInspector(t, m)

	m = sendKey(t, m, "down")
	m = sendKey(t, m, "down")
	m = sendKey(t, m, "down")
	m = sendKey(t, m, "down")
	m = sendKey(t, m, "enter")
	m = typeRunes(t, m, "abc")
	m = sendKey(t, m, "backspace")
	m = sendKey(t, m, "esc")

	if m.insp == nil {
		t.Fatal("esc closed the panel instead of confirming the label")
	}
	if m.insp.labelEdit {
		t.Fatal("esc did not leave label-editing mode")
	}
	if got := connAt(t, m, c.ID).Label; got != "ab" {
		t.Fatalf("label = %q, want %q (typed over, one character deleted)", got, "ab")
	}
}

// TestInspectorOpensBesideTheShapeItEdits verifies the smart default placement:
// a shape inspector opening over a drawing is composited beside the shape, so
// the shape's own cells are exactly what they were before the panel opened. A
// wide terminal is used so the placement is the same on every machine.
func TestInspectorOpensBesideTheShapeItEdits(t *testing.T) {
	m := newApp(t)
	m.winW, m.winH = 200, 40
	w, h := m.canvasSize()
	m.cv.SetViewportSize(w, h)

	s := testRect(5, 5, 10, 4)
	m.doc.AddShape(s)
	m.sel.SetSelected(s.ID)

	closed := stripANSI(m.View())
	m = openInspector(t, m)
	open := stripANSI(m.View())

	// The panel went to the right of the shape, clear of it.
	if m.insp.x < s.X+s.Width+inspectorGap {
		t.Fatalf("panel opened at column %d, not beside the shape at (%d,%d)",
			m.insp.x, s.X, s.Y)
	}
	if findRow(modalRows(open), "Inspector") < 0 {
		t.Fatalf("inspector modal is not composited over the canvas:\n%s", open)
	}

	// The shape's cells are unchanged: compositing the panel left them alone.
	for y := s.Y; y < s.Y+s.Height; y++ {
		row := headerRows + y // the canvas starts below the tool bar
		want := cellWindow(closed, row, s.X, s.Width)
		got := cellWindow(open, row, s.X, s.Width)
		if want == "" {
			t.Fatalf("test setup: the closed view has no row %d", row)
		}
		if got != want {
			t.Errorf("shape row %d changed under the panel:\n got %q\nwant %q", y, got, want)
		}
	}
}

// TestInspectorMoveModeSlidesAndClampsThePanel verifies that "m" arms move mode,
// that the arrow keys then slide the panel instead of the cursor row, and that
// the panel is clamped inside the terminal at every edge.
func TestInspectorMoveModeSlidesAndClampsThePanel(t *testing.T) {
	m := newApp(t)
	m.winW, m.winH = 200, 40
	w, h := m.canvasSize()
	m.cv.SetViewportSize(w, h)
	m.doc.AddShape(testRect(5, 5, 10, 4))
	m.sel.SetSelected(m.doc.Shapes[0].ID)
	m = openInspector(t, m)

	// titleColumn is the canvas column the panel's title is drawn at: it shifts
	// by exactly the distance the panel is moved.
	titleColumn := func(view string) int {
		for _, l := range modalRows(view) {
			if i := strings.Index(l, "Inspector —"); i >= 0 {
				return i
			}
		}
		return -1
	}
	start := titleColumn(m.View())
	if start < 0 {
		t.Fatalf("no inspector title in the view:\n%s", m.View())
	}

	m = sendKey(t, m, "m")
	if !m.insp.moving {
		t.Fatal("'m' did not arm move mode")
	}
	m = sendKey(t, m, "right")
	if got := titleColumn(m.View()); got != start+1 {
		t.Fatalf("the panel moved to column %d, want %d (one cell right)", got, start+1)
	}
	// The cursor row is untouched by move mode: the fill is still the default.
	if got := shapeAt(t, m, m.doc.Shapes[0].ID).FillChar; got != ' ' {
		t.Fatalf("move mode changed the shape's fill to %q", got)
	}
	m = sendKey(t, m, "down")
	m = sendKey(t, m, "right")
	if got := shapeAt(t, m, m.doc.Shapes[0].ID).FillChar; got != ' ' {
		t.Fatalf("moving down changed the fill to %q", got)
	}

	// A second 'm' leaves move mode and the arrows drive the rows again.
	m = sendKey(t, m, "m")
	if m.insp.moving {
		t.Fatal("the second 'm' did not leave move mode")
	}

	// Clamped at the left edge: pressing left far past it does not move the
	// panel any further.
	m = sendKey(t, m, "m")
	for i := 0; i < 60; i++ {
		m = sendKey(t, m, "left")
	}
	leftCol := titleColumn(m.View())
	for i := 0; i < 60; i++ {
		m = sendKey(t, m, "left")
	}
	if got := titleColumn(m.View()); got != leftCol {
		t.Fatalf("the panel slid past the left edge: column %d then %d", leftCol, got)
	}
	if leftCol < 2 {
		t.Fatalf("the panel's title is at column %d, off the left edge", leftCol)
	}

	// Clamped at the right and bottom edges the same way, and the panel stays
	// inside the terminal.
	cw, ch := m.canvasSize()
	for i := 0; i < 200; i++ {
		m = sendKey(t, m, "right")
		m = sendKey(t, m, "down")
	}
	rightCol := titleColumn(m.View())
	if rightCol < leftCol || rightCol >= cw {
		t.Fatalf("the panel's title is at column %d, outside the %d-column canvas "+
			"(left edge was %d)", rightCol, cw, leftCol)
	}
	for i := 0; i < 100; i++ {
		m = sendKey(t, m, "down")
	}
	after := titleColumn(m.View())
	if after != rightCol {
		t.Fatalf("the panel slid past the bottom edge: column %d then %d", rightCol, after)
	}
	// The whole panel is still on screen.
	if _, bh := inspectorBlockSize(m.inspectorBlock()); m.insp.y+bh > ch {
		t.Fatalf("the panel hangs off the bottom: %d rows from row %d on a %d-row canvas",
			bh, m.insp.y, ch)
	}

	// Esc still closes the panel from move mode.
	m = sendKey(t, m, "esc")
	if m.insp != nil {
		t.Fatal("esc did not close the panel while in move mode")
	}
}

// TestInspectorMouseClickSelectsRow verifies that a press inside the open
// panel moves the cursor to the property row under it and leaves the panel
// open, while a press outside still dismisses it (click-out to close).
func TestInspectorMouseClickSelectsRow(t *testing.T) {
	s := testRect(5, 5, 10, 4)
	m := newShapeApp(t, s)
	m = openInspector(t, m)

	block := m.inspectorBlock()
	px, py := m.inspectorPosition(block)

	// Move the cursor off row 0 so a click on a later row visibly moves it.
	m = sendKey(t, m, "down")
	m = sendKey(t, m, "down")
	if m.insp.row != 2 {
		t.Fatalf("cursor on row %d, want 2", m.insp.row)
	}

	// Find the block line that draws row 1 (the border): the row map is
	// indexed by content line, and the modal's top border sits above it.
	_, rowOf := m.inspectorBlockMapped()
	line := -1
	for i, r := range rowOf {
		if r == 1 {
			line = i + 1
			break
		}
	}
	if line < 0 {
		t.Fatal("the border row is not drawn on screen")
	}
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, px+5, py+line+1)
	m = sendMouse(t, m, tea.MouseActionRelease, tea.MouseButtonLeft, px+5, py+line+1)
	if m.insp == nil {
		t.Fatal("a click inside the panel dismissed it")
	}
	if m.insp.row != 1 {
		t.Fatalf("clicking the border row moved the cursor to %d, want 1", m.insp.row)
	}

	// A click outside the panel still dismisses it.
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 1, 1)
	if m.insp != nil {
		t.Fatal("a click outside the panel did not dismiss it")
	}
}

// TestInspectorMouseTitleDragMovesPanel verifies that pressing the panel's
// title row starts a drag, that motion then moves the panel 1:1 with the
// pointer clamped into the canvas, and that the release ends the drag.
func TestInspectorMouseTitleDragMovesPanel(t *testing.T) {
	m := newApp(t)
	m.winW, m.winH = 200, 40
	w, h := m.canvasSize()
	m.cv.SetViewportSize(w, h)
	m.doc.AddShape(testRect(5, 5, 10, 4))
	m.sel.SetSelected(m.doc.Shapes[0].ID)
	m = openInspector(t, m)

	block := m.inspectorBlock()
	px, py := m.inspectorPosition(block)

	// Press the title row (block line 1, one row below the canvas origin the
	// panel is composited at, i.e. screen row py+2 with the one-row header).
	// The grab lands 10 columns into the title and 1 row below its top.
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, px+10, py+2)
	if !m.insp.dragging {
		t.Fatal("pressing the title row did not start a drag")
	}
	// Dragging the pointer to canvas (px+15, py-2) puts the grabbed point —
	// 10 columns in, 1 row down — at (px+5, py-3): the panel follows 1:1.
	m = sendMouse(t, m, tea.MouseActionMotion, tea.MouseButtonLeft, px+15, py-1)
	if m.insp.x != px+5 || m.insp.y != py-3 {
		t.Fatalf("the panel moved to (%d,%d), want (%d,%d)", m.insp.x, m.insp.y, px+5, py-3)
	}

	// The release ends the drag: motion no longer follows the pointer.
	m = sendMouse(t, m, tea.MouseActionRelease, tea.MouseButtonLeft, px+15, py-1)
	if m.insp.dragging {
		t.Fatal("the release did not end the drag")
	}
	m = sendMouse(t, m, tea.MouseActionMotion, tea.MouseButtonLeft, px+40, py+10)
	if m.insp.x != px+5 || m.insp.y != py-3 {
		t.Fatalf("the panel kept following the pointer after the release: (%d,%d)", m.insp.x, m.insp.y)
	}

	// The drag is clamped into the canvas: dragging far past the right edge
	// pins the panel against it. The press lands on the moved panel's title
	// row, one row below its new canvas origin py-3+1.
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, px+15, py-1)
	m = sendMouse(t, m, tea.MouseActionMotion, tea.MouseButtonLeft, px+500, py-1)
	cw, _ := m.canvasSize()
	bw, _ := inspectorBlockSize(block)
	if m.insp.x != cw-bw {
		t.Fatalf("the panel slid past the right edge: x = %d, want %d", m.insp.x, cw-bw)
	}
}

// TestInspectorPlacementAvoidsTheObject covers the placement algorithm itself:
// the panel goes to the right when there is room, to the left, below or above
// when there is not, and is clamped into the terminal when nothing fits beside
// the object at all.
func TestInspectorPlacementAvoidsTheObject(t *testing.T) {
	const bw, bh = 60, 16 // the panel's display size

	// A wide canvas: the panel fits to the right of the object.
	if x, y := inspectorPlace(bw, bh, 200, 40, 5, 5, 10, 4); x != 17 || y != 5 {
		t.Errorf("placement on a wide canvas = (%d,%d), want (17,5)", x, y)
	}
	// The object sits at the right edge: the panel goes to its left.
	if x, _ := inspectorPlace(bw, bh, 200, 40, 130, 5, 10, 4); x != 68 {
		t.Errorf("placement left of an edge object = %d, want 68", x)
	}
	// The object is centred on a canvas too narrow for a panel beside it: the
	// panel goes below it.
	if x, y := inspectorPlace(bw, bh, 100, 40, 35, 5, 10, 4); x != 35 || y != 11 {
		t.Errorf("placement below a centred object = (%d,%d), want (35,11)", x, y)
	}
	// The same, with the object at the bottom: the panel goes above it.
	if x, y := inspectorPlace(bw, bh, 100, 40, 35, 25, 10, 4); x != 35 || y != 7 {
		t.Errorf("placement above a low object = (%d,%d), want (35,7)", x, y)
	}
	// A terminal too small for the panel: it is pinned inside it.
	for _, c := range [][2]int{{20, 10}, {40, 20}, {61, 17}} {
		x, y := inspectorPlace(bw, bh, c[0], c[1], 5, 5, 10, 4)
		if x < 0 || y < 0 || x > c[0] || y > c[1] {
			t.Errorf("placement on a %dx%d terminal = (%d,%d), outside it", c[0], c[1], x, y)
		}
	}
}

// cellWindow returns the display columns [start, start+n) of one row of a
// rendered view, or "" when that row is too short to reach them.
func cellWindow(view string, row, start, n int) string {
	lines := strings.Split(view, "\n")
	if row < 0 || row >= len(lines) {
		return ""
	}
	off := displayOffset(lines[row], start)
	if off < 0 {
		return ""
	}
	if end := displayOffset(lines[row], start+n); end >= 0 {
		return lines[row][off:end]
	}
	return lines[row][off:]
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
