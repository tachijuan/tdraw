package main

import (
	"strings"
	"testing"
	"unicode/utf8"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/juan/tdraw/internal/model"
)

// TestAppDoubleClickTextModeCentersAndHighlights verifies that double-clicking
// a shape enters text mode with clear visual cues — the edited shape is drawn
// with the selection highlight and an inverted caret cell — and that its text
// is centred in the object, horizontally and vertically, re-centring as more
// lines are typed.
func TestAppDoubleClickTextModeCentersAndHighlights(t *testing.T) {
	m := newApp(t)
	// A 10x7 rectangle at (2,2): interior is 8 wide, 5 tall (world rows 3..7).
	box := model.NewShape(model.ShapeRect, 2, 2, 10, 7)
	m.doc.AddShape(box)

	// Double-click inside the rectangle. Screen (6,5) is world (6,4); the
	// canvas starts one row below the tool bar.
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 6, 5)
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 6, 5)
	if !m.text.Editing() {
		t.Fatal("double-click did not enter text mode")
	}
	if a := m.tm.Active(); a == nil || a.Key() != "t" {
		t.Fatalf("active tool = %v, want the text tool", a)
	}

	m = typeRunes(t, m, "ab")

	if s := m.text.Shape(m.doc); s == nil || s.ID != box.ID {
		t.Fatal("editing the wrong shape")
	}
	// New shapes (and thus freshly double-clicked ones) centre their text.
	if box.TextAlign != model.AlignCenter {
		t.Errorf("align = %v, want center", box.TextAlign)
	}

	view := m.View()
	// Cue 1: the edited shape carries the selection highlight colour.
	if !strings.Contains(view, "\x1b[38;5;226m") {
		t.Errorf("view is missing the selection highlight:\n%q", view)
	}
	// Cue 2: the caret cell is drawn with the inverted cursor colours.
	if !strings.Contains(view, "\x1b[38;5;255m") || !strings.Contains(view, "\x1b[48;5;16m") {
		t.Errorf("view is missing the caret cell:\n%q", view)
	}

	// The single line is centred vertically: interior height 5, so the line
	// goes on interior row (5-1)/2 = 2 -> world row 5 -> view row 6 (the tool
	// bar occupies view row 0).
	lines := strings.Split(stripANSI(view), "\n")
	if len(lines) <= 7 {
		t.Fatalf("view too short:\n%s", view)
	}
	if !strings.Contains(lines[6], "ab") {
		t.Errorf("view row 6 = %q, want the centred text", lines[6])
	}
	for _, r := range []int{4, 5, 7, 8} {
		if strings.Contains(lines[r], "ab") {
			t.Errorf("text on view row %d (%q), expected only row 6", r, lines[r])
		}
	}
	// Horizontally centred: "ab" in an 8-wide interior starts at world x=6.
	if off := strings.Index(lines[6], "ab"); off < 0 || utf8.RuneCountInString(lines[6][:off]) != 6 {
		t.Errorf("text does not start at column 6 (%q)", lines[6])
	}

	// A second line re-centres the block: two lines in a 5-tall interior
	// start at row (5-2)/2 = 1 -> world rows 4 and 5 -> view rows 5 and 6.
	m = sendSpecial(t, m, tea.KeyEnter)
	m = typeRunes(t, m, "cd")
	view = m.View()
	lines = strings.Split(stripANSI(view), "\n")
	if !strings.Contains(lines[5], "ab") || !strings.Contains(lines[6], "cd") {
		t.Errorf("two lines not centred as a block: row5=%q row6=%q", lines[5], lines[6])
	}
	if strings.Contains(lines[4], "ab") || strings.Contains(lines[4], "cd") {
		t.Errorf("block not re-centred upward: row4=%q", lines[4])
	}
	if strings.Contains(lines[7], "ab") || strings.Contains(lines[7], "cd") {
		t.Errorf("block not re-centred: row7=%q", lines[7])
	}
}

// TestAppDoubleClickCaretFollowsVerticalCentre verifies the caret stays on the
// rendered text when the content block is vertically centred.
func TestAppDoubleClickCaretFollowsVerticalCentre(t *testing.T) {
	m := newApp(t)
	box := model.NewShape(model.ShapeRect, 2, 2, 10, 7)
	m.doc.AddShape(box)

	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 6, 5)
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 6, 5)
	if !m.text.Editing() {
		t.Fatal("double-click did not enter text mode")
	}

	m = typeRunes(t, m, "z")

	// The caret sits after "z" on the vertically centred interior row.
	s := m.text.Shape(m.doc)
	if s == nil {
		t.Fatal("no shape being edited")
	}
	if cur := m.text.Cursor(); cur.Line != 0 || cur.Col != 1 {
		t.Errorf("caret = %+v, want line 0 col 1", cur)
	}
	view := m.View()
	lines := strings.Split(stripANSI(view), "\n")
	if len(lines) <= 6 {
		t.Fatalf("view too short:\n%s", view)
	}
	if !strings.Contains(lines[6], "z") {
		t.Errorf("view row 6 = %q, want the centred text with the caret", lines[6])
	}
	// The caret cell itself is on the same row as the text.
	raw := strings.Split(view, "\n")
	if len(raw) <= 6 {
		t.Fatalf("view too short:\n%q", view)
	}
	if !strings.Contains(raw[6], "\x1b[38;5;255m") {
		t.Errorf("caret not on the text row: %q", raw[6])
	}
}
