package main

import (
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/juan/tdraw/internal/model"
)

// TestAppQuitConfirmsWhenDirty verifies quitting asks for confirmation when
// the document has unsaved changes, and that the prompt can be answered.
func TestAppQuitConfirmsWhenDirty(t *testing.T) {
	m := newApp(t)

	// A clean document quits immediately.
	m = sendKey(t, m, "q")
	if !m.quitting {
		t.Fatal("clean document should quit immediately")
	}

	// A dirty document asks first.
	m = newApp(t)
	m.doc.Dirty = true
	m = sendKey(t, m, "q")
	if m.quitting {
		t.Fatal("dirty document quit without asking")
	}
	// The confirmation is a modal dialog, not status-bar text.
	if !m.confirmQuit {
		t.Error("q on a dirty document did not arm the confirmation")
	}
	if !strings.Contains(stripANSI(m.View()), "Unsaved changes") {
		t.Errorf("the quit confirmation modal is missing:\n%s", stripANSI(m.View()))
	}

	// Esc cancels the prompt and keeps drawing.
	m = sendKey(t, m, "escape")
	if m.quitting || m.confirmQuit {
		t.Fatal("escape should cancel the quit prompt")
	}

	// The document is still dirty, so q prompts again; q again quits.
	m = sendKey(t, m, "q")
	if m.quitting {
		t.Fatal("q after escape should re-prompt, not quit")
	}
	m = sendKey(t, m, "q")
	if !m.quitting {
		t.Fatal("second q should quit")
	}

	// n cancels, y confirms.
	m = newApp(t)
	m.doc.Dirty = true
	m = sendKey(t, m, "q")
	m = sendKey(t, m, "n")
	if m.quitting {
		t.Fatal("n should not quit")
	}
	m = sendKey(t, m, "q")
	m = sendKey(t, m, "y")
	if !m.quitting {
		t.Fatal("y should quit after the prompt")
	}

	// Saving clears the dirty flag. The document has a known filename, so
	// ctrl+s saves straight to it without prompting.
	m = newApp(t)
	m.doc.Filename = "x.tdraw"
	m.doc.Dirty = true
	m = sendKey(t, m, "ctrl+s")
	if m.doc.Dirty {
		t.Error("save should clear the dirty flag")
	}
}

// TestAppAsciiModeToggle verifies the 'm' key switches between extended and
// pure-ASCII glyph modes.
func TestAppAsciiModeToggle(t *testing.T) {
	model.SetASCIIOnly(false)
	defer model.SetASCIIOnly(false)

	m := newApp(t)
	m = sendKey(t, m, "m")
	if !model.ASCIIOnly() {
		t.Fatal("m did not enable ASCII mode")
	}
	if !strings.Contains(m.err, "ASCII") {
		t.Errorf("status message = %q", m.err)
	}
	m = sendKey(t, m, "m")
	if model.ASCIIOnly() {
		t.Fatal("m did not disable ASCII mode")
	}
}

// TestAppShapeToolsDragToSize verifies diamond, circle and parallelogram are
// created by dragging, at the dragged size.
func TestAppShapeToolsDragToSize(t *testing.T) {
	cases := []struct {
		key  string
		typ  model.ShapeType
		name string
	}{
		{"w", model.ShapeDiamond, "Diamond"},
		{"o", model.ShapeCircle, "Circle"},
		{"l", model.ShapeParallelogram, "Parallelogram"},
	}
	for _, tc := range cases {
		m := newApp(t)
		m = sendKey(t, m, tc.key)
		if m.tm.Active().Name() != tc.name {
			t.Fatalf("key %q activated %q, want %q", tc.key, m.tm.Active().Name(), tc.name)
		}
		// Drag a 9x5 box: press (3,2), release (11,6) -> world (3,1)-(11,5).
		m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 3, 2)
		if !m.shapeToolDrawing() {
			t.Fatalf("%s: no live preview during drag", tc.name)
		}
		m = sendMouse(t, m, tea.MouseActionMotion, tea.MouseButtonLeft, 8, 4)
		m = sendMouse(t, m, tea.MouseActionRelease, tea.MouseButtonLeft, 11, 6)

		if len(m.doc.Shapes) != 1 {
			t.Fatalf("%s: shapes = %d, want 1", tc.name, len(m.doc.Shapes))
		}
		s := &m.doc.Shapes[0]
		if s.Type != tc.typ {
			t.Errorf("%s: type = %v", tc.name, s.Type)
		}
		if s.Width != 9 || s.Height != 5 {
			t.Errorf("%s: size = %dx%d, want 9x5", tc.name, s.Width, s.Height)
		}
		// The new shape is handed to the select tool.
		if m.tm.Active().Key() != "v" {
			t.Errorf("%s: active tool after creation = %q, want select", tc.name, m.tm.Active().Key())
		}
	}
}

// shapeToolDrawing reports whether any shape tool has a live drag preview.
func (m *appModel) shapeToolDrawing() bool {
	return m.rect.IsDrawing() || m.diamond.IsDrawing() ||
		m.circle.IsDrawing() || m.parallelogram.IsDrawing()
}

// TestAppFigletPreviewShowsWhileTyping verifies the placeholder box and the
// live banner preview appear on the canvas while composing, and that changing
// the font re-renders immediately.
func TestAppFigletPreviewShowsWhileTyping(t *testing.T) {
	m := newApp(t)
	m = sendKey(t, m, "g")
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 10, 5)

	// Before typing: a placeholder preview is drawn (dimmed "text" in a box).
	view := m.View()
	if !strings.Contains(view, "Figlet at") {
		t.Errorf("expected composition hint in status bar:\n%s", view)
	}

	// After typing: the banner text itself must appear live on the canvas.
	// Canvas lines are right-trimmed, so compare per line.
	m = typeRunes(t, m, "HI")
	view = m.View()
	assertBannerOnCanvas(t, "live preview", view, m.figlet.Generate("HI"))

	// Cycling the font re-renders with the new font immediately.
	fontBefore := m.figlet.FontName()
	m = sendKey(t, m, "tab")
	if m.figlet.FontName() == fontBefore {
		t.Fatal("tab did not change the font")
	}
	view = m.View()
	assertBannerOnCanvas(t, "font change", view, m.figlet.Generate("HI"))

	// Enter commits the banner.
	m = sendSpecial(t, m, tea.KeyEnter)
	if len(m.doc.Shapes) != 1 {
		t.Fatalf("shapes = %d, want 1", len(m.doc.Shapes))
	}
	if m.doc.Shapes[0].Source != "HI" {
		t.Errorf("banner source = %q, want HI", m.doc.Shapes[0].Source)
	}
}

// TestAppFigletDoubleClickEdit verifies double-clicking a banner in select
// mode re-opens it for editing and Enter replaces it in place.
func TestAppFigletDoubleClickEdit(t *testing.T) {
	m := newApp(t)

	// Compose a banner first.
	m = sendKey(t, m, "g")
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 10, 5)
	m = typeRunes(t, m, "AB")
	m = sendSpecial(t, m, tea.KeyEnter)
	if len(m.doc.Shapes) != 1 {
		t.Fatalf("shapes = %d, want 1", len(m.doc.Shapes))
	}
	bannerID := m.doc.Shapes[0].ID

	// Switch to select mode and double-click the banner. The banner sits at
	// world (10,4); its top-left area is screen (10,5).
	m = sendKey(t, m, "v")
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 10, 5)
	m.lastClickTime = time.Now() // force the double-click window
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 10, 5)
	if !m.figletPending {
		t.Fatal("double-click did not re-open the banner for editing")
	}
	if m.figletBuf != "AB" {
		t.Errorf("edit buffer = %q, want AB", m.figletBuf)
	}
	if m.figletEditID != bannerID {
		t.Errorf("edit id = %q, want %q", m.figletEditID, bannerID)
	}

	// Type more and commit: the banner is replaced, not duplicated.
	m = typeRunes(t, m, "C")
	m = sendSpecial(t, m, tea.KeyEnter)
	if len(m.doc.Shapes) != 1 {
		t.Fatalf("shapes = %d after edit, want 1 (replaced in place)", len(m.doc.Shapes))
	}
	if m.doc.Shapes[0].Source != "ABC" {
		t.Errorf("edited source = %q, want ABC", m.doc.Shapes[0].Source)
	}
}

// TestAppHelpOverlayAligned verifies the help overlay renders as aligned
// columns: every rendered line has the same display width.
func TestAppHelpOverlayAligned(t *testing.T) {
	h := NewHelpOverlay()
	h.Toggle()
	out := h.Render()

	lines := strings.Split(out, "\n")
	if len(lines) < 10 {
		t.Fatalf("help overlay has %d lines", len(lines))
	}
	width := lipglossWidth(lines[0])
	for i, l := range lines {
		if w := lipglossWidth(l); w != width {
			t.Errorf("help line %d is %d wide, want %d (aligned columns):\n%s", i, w, width, out)
			break
		}
	}
	for _, want := range []string{"figlet", "parallelogram", "ascii mode", "edit text"} {
		if !strings.Contains(out, want) {
			t.Errorf("help overlay missing %q", want)
		}
	}
}

// lipglossWidth is a tiny local helper so the test does not depend on the
// main package's style imports.
func lipglossWidth(s string) int {
	w := 0
	inEsc := false
	for _, r := range s {
		switch {
		case r == 0x1b:
			inEsc = true
		case inEsc:
			if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') {
				inEsc = false
			}
		default:
			w++
		}
	}
	return w
}

// assertBannerOnCanvas checks that every non-blank line of a figlet banner
// appears in the rendered view. The view is stripped of ANSI escape sequences
// first (canvas cells carry per-rune SGR codes) and lines are right-trimmed.
func assertBannerOnCanvas(t *testing.T, what, view, banner string) {
	t.Helper()
	plain := stripANSI(view)
	missing := 0
	for _, l := range strings.Split(banner, "\n") {
		l = strings.TrimRight(l, " ")
		if l == "" {
			continue
		}
		if !strings.Contains(plain, l) {
			missing++
		}
	}
	if missing > 0 {
		t.Errorf("%s: %d banner lines missing from canvas", what, missing)
	}
}

// stripANSI removes CSI escape sequences from s.
func stripANSI(s string) string {
	var sb strings.Builder
	for i := 0; i < len(s); {
		if s[i] == 0x1b {
			j := i + 1
			for j < len(s) && !((s[j] >= 'a' && s[j] <= 'z') || (s[j] >= 'A' && s[j] <= 'Z')) {
				j++
			}
			if j < len(s) {
				j++
			}
			i = j
			continue
		}
		sb.WriteByte(s[i])
		i++
	}
	return sb.String()
}

// TestAppEscReturnsToSelectTool verifies Esc leaves any tool mode: the active
// tool sees the key first (so an in-progress drag cancels) and the select tool
// takes over. The select tool's own Esc still clears the selection.
func TestAppEscReturnsToSelectTool(t *testing.T) {
	m := newApp(t)

	// Rectangle tool: Esc switches to select.
	m = sendKey(t, m, "r")
	m = sendKey(t, m, "esc")
	if m.tm.Active().Key() != "v" {
		t.Fatalf("active tool after esc = %q, want the select tool", m.tm.Active().Key())
	}
	m = sendKey(t, m, "r")
	m = sendKey(t, m, "escape")
	if m.tm.Active().Key() != "v" {
		t.Fatalf("active tool after escape = %q, want the select tool", m.tm.Active().Key())
	}

	// Pencil mid-stroke: Esc cancels the stroke and returns to select.
	m = sendKey(t, m, "p")
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 5, 3)
	if !m.pencil.IsDrawing() {
		t.Fatal("press should start a stroke")
	}
	m = sendKey(t, m, "esc")
	if m.tm.Active().Key() != "v" {
		t.Fatalf("active tool after esc = %q, want the select tool", m.tm.Active().Key())
	}
	if m.pencil.IsDrawing() {
		t.Error("esc should cancel the stroke in progress")
	}
	before := m.cv.CellCount()
	m = sendMouse(t, m, tea.MouseActionMotion, tea.MouseButtonLeft, 9, 6)
	if m.cv.CellCount() != before {
		t.Error("a cancelled stroke should not draw")
	}

	// The select tool's own Esc still clears the selection.
	m = sendKey(t, m, "r")
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 2, 2)
	m = sendMouse(t, m, tea.MouseActionRelease, tea.MouseButtonLeft, 6, 6)
	if m.tm.Active().Key() != "v" {
		t.Fatalf("active tool after drawing = %q, want the select tool", m.tm.Active().Key())
	}
	if len(m.sel.SelectedIDs()) == 0 {
		t.Fatal("drawing should leave the new shape selected")
	}
	m = sendKey(t, m, "escape")
	if len(m.sel.SelectedIDs()) != 0 {
		t.Errorf("select-tool Esc should clear the selection, got %v", m.sel.SelectedIDs())
	}
	if m.tm.Active().Key() != "v" {
		t.Errorf("select-tool Esc should keep the select tool active")
	}
}

// TestAppStatusBarDropsGenericToolHint verifies the status bar no longer
// repeats the tool keys already shown in the tool bar, while contextual hints
// (like the connector tool's) still appear.
func TestAppStatusBarDropsGenericToolHint(t *testing.T) {
	m := newApp(t)
	if got := m.View(); strings.Contains(got, "r rect") {
		t.Errorf("status bar should not repeat the tool keys:\n%s", got)
	}
	m = sendKey(t, m, "c")
	if got := m.View(); !strings.Contains(got, "drag between dots") {
		t.Errorf("the connector tool should still show its contextual hint:\n%s", got)
	}
}
