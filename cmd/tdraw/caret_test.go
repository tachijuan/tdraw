package main

import (
	"strings"
	"testing"
	"unicode/utf8"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/juan/tdraw/internal/model"
	"github.com/juan/tdraw/internal/render"
)

// caretCell is one cell drawn with the editing caret's inverted colours,
// together with the glyph it actually shows.
type caretCell struct {
	row, col int
	r        rune
}

// findCarets scans a styled view for cells painted with the inverted caret
// colours (the cell's foreground is cursorBG and its background cursorFG, the
// swap paintTextCursor performs) and reports where each one sits and which
// glyph occupies it. A caret whose glyph is a blank space is invisible on a
// dark terminal, which is exactly the bug these tests guard against.
func findCarets(t *testing.T, view string) []caretCell {
	t.Helper()
	// CellBuffer renders a styled cell as its foreground sequence, then its
	// background sequence, then the glyph, so a caret cell always contains this
	// exact prefix followed by the rune it shows.
	prefix := "\x1b[38;5;" + cursorBG + "m\x1b[48;5;" + cursorFG + "m"
	var out []caretCell
	for row, line := range strings.Split(view, "\n") {
		searched := 0
		// colAt maps a byte offset in the styled line to its screen column:
		// escape sequences carry no columns and every other rune is one cell.
		colAt := func(off int) int {
			col := 0
			for i := 0; i < off && i < len(line); {
				if line[i] == 0x1b {
					for i < len(line) && line[i] != 'm' {
						i++
					}
					i++
					continue
				}
				_, size := utf8.DecodeRuneInString(line[i:])
				i += size
				col++
			}
			return col
		}
		for {
			off := strings.Index(line[searched:], prefix)
			if off < 0 {
				break
			}
			off += searched
			searched = off + len(prefix)
			rest := []rune(line[searched:])
			r := rune(' ')
			if len(rest) > 0 {
				r = rest[0]
			}
			out = append(out, caretCell{row: row, col: colAt(off + len(prefix)), r: r})
		}
	}
	return out
}

// assertVisibleCaret checks that the view carries exactly one caret cell, that
// it is visible (not a blank space), and that it sits at (wantRow, wantCol).
func assertVisibleCaret(t *testing.T, view string, wantRow, wantCol int) {
	t.Helper()
	carets := findCarets(t, view)
	if len(carets) != 1 {
		t.Fatalf("caret cells = %d (%+v), want exactly 1:\n%q", len(carets), carets, view)
	}
	c := carets[0]
	if c.r == ' ' || c.r == 0 {
		t.Errorf("caret cell at (%d,%d) shows %q: a white space on black is "+
			"invisible on a dark terminal, so no cursor is seen", c.row, c.col, c.r)
	}
	if c.row != wantRow || c.col != wantCol {
		t.Errorf("caret at (%d,%d), want (%d,%d): row %d = %q",
			c.row, c.col, wantRow, wantCol, c.row, stripANSI(strings.Split(view, "\n")[c.row]))
	}
}

// TestCaretVisibleAfterTypingShapeText verifies that editing a shape's text
// shows a visible caret after the last typed character, on the row the
// vertically centred content occupies.
func TestCaretVisibleAfterTypingShapeText(t *testing.T) {
	m := newApp(t)
	// 10x7 rectangle at (2,2): interior is 8 wide, 5 tall (world rows 3..7).
	box := model.NewShape(model.ShapeRect, 2, 2, 10, 7)
	m.doc.AddShape(box)

	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 6, 5)
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 6, 5)
	if !m.text.Editing() {
		t.Fatal("double-click did not enter text mode")
	}
	m = typeRunes(t, m, "ab")

	// The centred text "ab" starts at world x=6, so the caret goes at x=8 on
	// the centred row (world y 5 -> view row 6 under the one-row tool bar).
	assertVisibleCaret(t, m.View(), 6, 8)
}

// TestCaretVisibleInEmptyTextBox verifies the caret is visible before anything
// has been typed, and that it sits exactly where the first keystroke will land.
func TestCaretVisibleInEmptyTextBox(t *testing.T) {
	m := newApp(t)
	m = sendKey(t, m, "t")
	// Click empty canvas space; screen y 3 is world y 2.
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 5, 3)
	if !m.text.Editing() {
		t.Fatal("clicking empty space did not start editing")
	}
	s := m.text.Shape(m.doc)
	if s == nil {
		t.Fatal("no shape being edited")
	}
	// contentRow is the screen row the shape's first content line renders on:
	// the vertically centred content row, plus the tool bar row above the canvas.
	contentRow := func(sh *model.Shape) int {
		return sh.InnerY() + render.ContentTopOffset(sh, len(sh.Content)) - m.cv.ViewportY + 1
	}

	// A fresh text box is 5x3: its 3-wide interior starts at world x=6 and its
	// single empty line is centred horizontally, so the first typed character
	// lands at world x = 6 + 3/2 = 7. The caret has to be there before the
	// first keystroke, not at the interior's left edge, or it would promise the
	// wrong insertion point.
	assertVisibleCaret(t, m.View(), contentRow(s), s.InnerX()+s.InnerWidth()/2-m.cv.ViewportX)

	// And the caret really does track the text: after typing "x" it sits
	// immediately after it, wherever the centring puts that character.
	m = typeRunes(t, m, "x")
	view := m.View()
	row := contentRow(s)
	carets := findCarets(t, view)
	if len(carets) != 1 {
		t.Fatalf("caret cells = %d (%+v), want 1:\n%q", len(carets), carets, view)
	}
	text := []rune(stripANSI(strings.Split(view, "\n")[row]))
	at := -1
	for i, r := range text {
		if r == 'x' {
			at = i
			break
		}
	}
	if at < 0 {
		t.Fatalf("typed text missing from row %d (%q)", row, string(text))
	}
	if carets[0].row != row || carets[0].col != at+1 {
		t.Errorf("caret at (%d,%d), want (%d,%d) just after the x in %q",
			carets[0].row, carets[0].col, row, at+1, string(text))
	}
}

// TestCaretFollowsHorizontalAlignment verifies the caret tracks the rendered
// position of the text, not the raw content column: with left alignment the
// caret sits right after the text at the interior's left edge.
func TestCaretFollowsHorizontalAlignment(t *testing.T) {
	m := newApp(t)
	box := model.NewShape(model.ShapeRect, 2, 2, 10, 7)
	box.TextAlign = model.AlignLeft
	m.doc.AddShape(box)

	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 6, 5)
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 6, 5)
	m = typeRunes(t, m, "ab")

	// Left aligned: text starts at the interior's left edge (world x=3), so
	// the caret after "ab" is at world x=5 -> view column 5.
	assertVisibleCaret(t, m.View(), 6, 5)
}

// TestCaretVisibleInAsciiMode verifies the caret stays visible in pure-ASCII
// mode, where it is drawn with an ASCII glyph instead of a block.
func TestCaretVisibleInAsciiMode(t *testing.T) {
	model.SetASCIIOnly(true)
	defer model.SetASCIIOnly(false)

	m := newApp(t)
	box := model.NewShape(model.ShapeRect, 2, 2, 10, 7)
	m.doc.AddShape(box)

	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 6, 5)
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 6, 5)
	m = typeRunes(t, m, "ab")

	assertVisibleCaret(t, m.View(), 6, 8)
	for _, c := range findCarets(t, m.View()) {
		if c.r < 0x20 || c.r > 0x7e {
			t.Errorf("ASCII-mode caret glyph %q is not printable ASCII", c.r)
		}
	}
}

// TestCaretMovesWithArrowKeys verifies the caret follows the cursor when the
// user moves it with the arrow keys.
func TestCaretMovesWithArrowKeys(t *testing.T) {
	m := newApp(t)
	box := model.NewShape(model.ShapeRect, 2, 2, 10, 7)
	box.TextAlign = model.AlignLeft
	m.doc.AddShape(box)

	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 6, 5)
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 6, 5)
	m = typeRunes(t, m, "abcd")
	m = sendSpecial(t, m, tea.KeyLeft)
	m = sendSpecial(t, m, tea.KeyLeft)

	// Caret is now between "ab" and "cd": world x = 3+2 = 5, on row 6.
	assertVisibleCaret(t, m.View(), 6, 5)
}

// TestFigletCaretVisibleWhileTyping verifies the figlet composer shows a
// visible caret once text has been typed, and that the caret follows the text
// as it grows.
func TestFigletCaretVisibleWhileTyping(t *testing.T) {
	m := newApp(t)
	m = sendKey(t, m, "g")
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 10, 5)

	caretOf := func(view string) caretCell {
		t.Helper()
		carets := findCarets(t, view)
		if len(carets) != 1 {
			t.Fatalf("caret cells = %d (%+v), want exactly 1:\n%q", len(carets), carets, view)
		}
		for _, c := range carets {
			if c.r == ' ' || c.r == 0 {
				t.Errorf("figlet caret at (%d,%d) shows a blank space, so it is invisible", c.row, c.col)
			}
		}
		return carets[0]
	}

	m = typeRunes(t, m, "H")
	first := caretOf(m.View())
	m = typeRunes(t, m, "I")
	second := caretOf(m.View())

	if first.row != second.row {
		t.Errorf("caret row %d != %d: the caret left the banner preview", first.row, second.row)
	}
	if second.col <= first.col {
		t.Errorf("caret did not move on with the text: column %d then %d", first.col, second.col)
	}
	// The caret sits inside the banner preview, not off in empty space: the
	// preview rows are the ones carrying figlet glyphs.
	lines := strings.Split(stripANSI(m.View()), "\n")
	if second.row < 0 || second.row >= len(lines) {
		t.Fatalf("caret row %d outside the view", second.row)
	}
	if second.col < 0 || second.col >= len([]rune(lines[second.row])) {
		t.Fatalf("caret column %d outside row %d (%q)", second.col, second.row, lines[second.row])
	}
}

// TestFigletCaretVisibleBeforeTyping verifies the caret is already visible
// before the first keystroke, at the start of the placeholder text.
func TestFigletCaretVisibleBeforeTyping(t *testing.T) {
	m := newApp(t)
	m = sendKey(t, m, "g")
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 10, 5)

	view := m.View()
	carets := findCarets(t, view)
	if len(carets) == 0 {
		t.Fatalf("no caret cell in the empty figlet preview:\n%q", view)
	}
	for _, c := range carets {
		if c.r == ' ' || c.r == 0 {
			t.Errorf("figlet caret at (%d,%d) shows a blank space, so it is invisible", c.row, c.col)
		}
	}
}
