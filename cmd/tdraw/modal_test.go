package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// modalRows returns the plain-text rows of s.
func modalRows(s string) []string {
	return strings.Split(stripANSI(s), "\n")
}

// findRow returns the index of the first row of rows containing sub, or -1.
func findRow(rows []string, sub string) int {
	for i, r := range rows {
		if strings.Contains(r, sub) {
			return i
		}
	}
	return -1
}

// TestRenderModalUniformWidths verifies every dialog row occupies the same
// display width, which is what lets overlayBlock centre it on one column.
func TestRenderModalUniformWidths(t *testing.T) {
	modal := stripANSI(renderModal("Save as", "Some body text", "drawing.tdraw", true, len([]rune("drawing.tdraw")), "enter confirm · esc cancel"))
	rows := strings.Split(modal, "\n")
	if len(rows) < 5 {
		t.Fatalf("modal has %d rows, want at least 5:\n%s", len(rows), modal)
	}
	want := lipgloss.Width(rows[0])
	for i, r := range rows {
		if got := lipgloss.Width(r); got != want {
			t.Errorf("row %d is %d columns, want %d:\n%q", i, got, want, r)
		}
	}
	if want != modalInnerWidth+2 {
		t.Errorf("modal width = %d, want %d (interior + border)", want, modalInnerWidth+2)
	}
	// The title, the body, the typed text and the hint are all present.
	for _, sub := range []string{"Save as", "Some body text", "drawing.tdraw", modalCursorGlyph, "enter confirm"} {
		if findRow(rows, sub) < 0 {
			t.Errorf("modal is missing %q:\n%s", sub, modal)
		}
	}
	// The caret trails the typed text on the same row.
	caretRow := rows[findRow(rows, "drawing.tdraw")]
	if !strings.Contains(caretRow, "drawing.tdraw"+modalCursorGlyph) {
		t.Errorf("the caret does not follow the input text: %q", caretRow)
	}
}

// TestSavePromptModal verifies the save prompt is drawn as a modal dialog over
// the canvas, with the typed text and a caret, and that confirming it writes
// the file and dismisses the dialog.
func TestSavePromptModal(t *testing.T) {
	tmpDir := t.TempDir()
	origDir, _ := os.Getwd()
	if err := os.Chdir(tmpDir); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(origDir)

	m := newApp(t)
	m = drawRectWithMouse(t, m)
	m.doc.Dirty = true

	bare := m.View()
	m = sendKey(t, m, "ctrl+s")

	view := stripANSI(m.View())
	for _, sub := range []string{"Save as", "drawing", modalCursorGlyph, "enter confirm · esc cancel"} {
		if !strings.Contains(view, sub) {
			t.Errorf("save modal missing %q:\n%s", sub, view)
		}
	}
	if !strings.Contains(view, "╭") || !strings.Contains(view, "╰") {
		t.Errorf("save modal has no rounded border:\n%s", view)
	}

	// The dialog floats over the canvas: it changes no frame rows.
	if got, want := strings.Count(view, "\n"), strings.Count(stripANSI(bare), "\n"); got != want {
		t.Errorf("compositing the modal changed the frame height: %d newlines, want %d", got, want)
	}

	// Type a name and confirm.
	m = clearPromptBuf(t, m)
	m = typeRunes(t, m, "work")
	m = sendSpecial(t, m, tea.KeyEnter)

	if _, err := os.Stat(filepath.Join(tmpDir, "work.tdraw")); err != nil {
		t.Fatalf("work.tdraw not created: %v", err)
	}

	after := stripANSI(m.View())
	if strings.Contains(after, "Save as") {
		t.Errorf("the save modal is still up:\n%s", after)
	}
	if strings.Contains(after, modalCursorGlyph) {
		t.Errorf("a stray caret is left in the frame:\n%s", after)
	}
}

// TestPromptModalBeatsQuitConfirmation verifies that with both a filename
// prompt and the quit confirmation armed, the prompt is the dialog shown.
func TestPromptModalBeatsQuitConfirmation(t *testing.T) {
	m := newApp(t)
	m.doc.Dirty = true
	m = sendKey(t, m, "q")
	if !m.confirmQuit {
		t.Fatal("test setup: q did not arm the quit confirmation")
	}
	m.promptKind = "save"
	m.promptBuf = "drawing"

	view := stripANSI(m.View())
	if !strings.Contains(view, "Save as") {
		t.Errorf("the save prompt modal is missing:\n%s", view)
	}
	if strings.Contains(view, "Unsaved changes") {
		t.Errorf("the quit modal is drawn on top of the prompt:\n%s", view)
	}
}

// TestQuitConfirmationModal verifies the unsaved-changes confirmation is a
// modal dialog and that its keys answer it.
func TestQuitConfirmationModal(t *testing.T) {
	m := newApp(t)
	m.doc.Dirty = true
	m = sendKey(t, m, "q")

	if !m.confirmQuit {
		t.Fatal("q did not arm the quit confirmation")
	}
	if m.err != "" {
		t.Errorf("the status line still carries confirmation text: %q", m.err)
	}
	view := stripANSI(m.View())
	for _, sub := range []string{"Unsaved changes — quit?", "y or enter: quit", "keep drawing", "╭"} {
		if !strings.Contains(view, sub) {
			t.Errorf("quit modal missing %q:\n%s", sub, view)
		}
	}
	// The confirmation dialog has no input line.
	if strings.Contains(view, modalCursorGlyph) {
		t.Errorf("the quit modal shows an input caret:\n%s", view)
	}

	// n cancels and keeps drawing.
	m = sendKey(t, m, "n")
	if m.quitting || m.confirmQuit {
		t.Fatalf("n = confirmQuit %v quitting %v, want false/false", m.confirmQuit, m.quitting)
	}
	if strings.Contains(stripANSI(m.View()), "Unsaved changes") {
		t.Errorf("the quit modal is still up:\n%s", stripANSI(m.View()))
	}

	// Esc cancels too — both under the name bubbletea actually sends ("esc")
	// and under the legacy "escape" spelling.
	m = sendKey(t, m, "q")
	m = sendKey(t, m, "esc")
	if m.quitting || m.confirmQuit {
		t.Fatalf("esc = confirmQuit %v quitting %v, want false/false", m.confirmQuit, m.quitting)
	}
	m = sendKey(t, m, "q")
	m = sendSpecial(t, m, tea.KeyEsc)
	if m.quitting || m.confirmQuit {
		t.Fatalf("KeyEsc = confirmQuit %v quitting %v, want false/false", m.confirmQuit, m.quitting)
	}
	m = sendKey(t, m, "q")
	m = sendKey(t, m, "escape")
	if m.quitting || m.confirmQuit {
		t.Fatalf("escape = confirmQuit %v quitting %v, want false/false", m.confirmQuit, m.quitting)
	}

	// Esc answers the modal even while a drawing tool is active: the modal is
	// on top, so the tool's own Esc handling must not steal the key.
	m.tm.SetActive("t", m.doc)
	m = sendKey(t, m, "q")
	m = sendSpecial(t, m, tea.KeyEsc)
	if m.quitting || m.confirmQuit {
		t.Fatalf("esc under the text tool = confirmQuit %v quitting %v, want false/false", m.confirmQuit, m.quitting)
	}
	m.tm.SetActive(m.sel.Key(), m.doc)

	// y confirms.
	m = sendKey(t, m, "q")
	m = sendKey(t, m, "y")
	if !m.quitting {
		t.Error("y did not quit")
	}

	// So does a second q.
	m = newApp(t)
	m.doc.Dirty = true
	m = sendKey(t, m, "q")
	m = sendKey(t, m, "q")
	if !m.quitting {
		t.Error("a second q did not quit")
	}

	// So does Enter, which the modal advertises.
	m = newApp(t)
	m.doc.Dirty = true
	m = sendKey(t, m, "q")
	m = sendSpecial(t, m, tea.KeyEnter)
	if !m.quitting {
		t.Error("enter did not quit the confirmation")
	}
}

// TestModalIsCompositedOverCanvas checks a modal dialog is spliced into the
// canvas rows rather than appended to the frame.
func TestModalIsCompositedOverCanvas(t *testing.T) {
	m := newApp(t)
	drawRectAt(t, m, 5, 3, 14, 9)
	bareRows := modalRows(m.View())

	m = sendKey(t, m, "ctrl+s")
	rows := modalRows(m.View())
	if len(rows) != len(bareRows) {
		t.Fatalf("compositing the modal changed the frame: %d rows, want %d", len(rows), len(bareRows))
	}

	// The dialog's top border lands inside the canvas region (below the tool
	// bar) and starts at a common column on every dialog row.
	top := findRow(rows, "╭")
	if top <= 0 {
		t.Fatalf("the modal is not composited into the canvas:\n%s", strings.Join(rows, "\n"))
	}
	// The dialog is centred on the canvas region (tool bar row + canvas rows;
	// the canvas render ends with a newline, so it has one more split row).
	blockLines := strings.Split(stripANSI(m.modalBlock()), "\n")
	blockW := 0
	for _, l := range blockLines {
		if w := lipgloss.Width(l); w > blockW {
			blockW = w
		}
	}
	cw, ch := m.canvasSize()
	startX := (cw - blockW) / 2
	if startX <= 0 {
		t.Fatalf("test setup: startX = %d", startX)
	}
	canvasRows := ch + 1
	topY := 0
	if len(blockLines) <= canvasRows {
		topY = (canvasRows - len(blockLines)) / 2
	}
	for i, bl := range blockLines {
		frameRow := 1 + topY + i
		if frameRow >= len(rows) {
			break // clipped by the bottom of the canvas
		}
		row := rows[frameRow]
		off := displayOffset(row, startX)
		if off < 0 {
			t.Errorf("canvas row %d is %d columns, the dialog needs column %d", frameRow-1, displayWidth(row), startX)
			continue
		}
		if !strings.HasPrefix(row[off:], bl) {
			t.Errorf("canvas row %d starts with %q, want the dialog row %q", frameRow-1, row[off:], bl)
		}
	}
	if top != topY+1 {
		t.Errorf("the dialog is not centred: its top border is on row %d, want %d", top, topY+1)
	}
}
