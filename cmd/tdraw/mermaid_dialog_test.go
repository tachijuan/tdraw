package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

// TestMermaidImportDialogOpens verifies that pressing 'i' opens the mermaid
// import dialog.
func TestMermaidImportDialogOpens(t *testing.T) {
	m := newApp(t)

	// Initially the dialog is closed.
	if m.importingMermaid {
		t.Fatal("dialog should start closed")
	}

	// Press 'i' to open it.
	m = sendKey(t, m, "i")

	if !m.importingMermaid {
		t.Fatal("pressing 'i' should open the mermaid import dialog")
	}
	if len(m.mermaidLines) != 1 || m.mermaidLines[0] != "" {
		t.Errorf("mermaidLines = %v, want [\"\"]", m.mermaidLines)
	}

	// The dialog should render when visible.
	view := stripANSI(m.View())
	if !strings.Contains(view, "import mermaid") && !strings.Contains(view, "Import") {
		t.Errorf("dialog not visible in view:\n%s", view)
	}
}

// TestMermaidImportDialogEscCloses verifies that Esc closes the dialog without
// importing.
func TestMermaidImportDialogEscCloses(t *testing.T) {
	m := newApp(t)

	// Open the dialog.
	m = sendKey(t, m, "i")
	if !m.importingMermaid {
		t.Fatal("dialog should be open")
	}

	// Press Esc to close.
	m = sendKey(t, m, "esc")

	if m.importingMermaid {
		t.Error("Esc should close the dialog")
	}
	if len(m.doc.Shapes) != 0 {
		t.Errorf("shapes = %d, want 0 (nothing imported)", len(m.doc.Shapes))
	}
}

// TestMermaidImportDialogTyping verifies that typing into the dialog works.
func TestMermaidImportDialogTyping(t *testing.T) {
	m := newApp(t)

	// Open the dialog.
	m = sendKey(t, m, "i")

	// Type a mermaid node.
	m = typeRunes(t, m, "A[Test]")

	if len(m.mermaidLines) != 1 {
		t.Fatalf("mermaidLines = %v, want one line", m.mermaidLines)
	}
	if m.mermaidLines[0] != "A[Test]" {
		t.Errorf("mermaidLines[0] = %q, want %q", m.mermaidLines[0], "A[Test]")
	}
}

// TestMermaidImportDialogImport verifies that typing a mermaid source and
// pressing Enter imports it.
func TestMermaidImportDialogImport(t *testing.T) {
	m := newApp(t)

	// Open the dialog.
	m = sendKey(t, m, "i")
	t.Logf("After 'i': importingMermaid=%v, mermaidLines=%#v", m.importingMermaid, m.mermaidLines)

	// Type a simple mermaid flowchart using proper key types for special keys.
	m = typeRunes(t, m, "graph TD")
	t.Logf("After 'graph TD': mermaidLines=%#v", m.mermaidLines)

	m = sendKeyMsg(t, m, tea.KeyMsg{Type: tea.KeyCtrlJ}) // newline
	t.Logf("After ctrl+j: mermaidLines=%#v", m.mermaidLines)

	m = typeRunes(t, m, "A[Start] --> B[End]")
	t.Logf("After 'A[Start] --> B[End]': mermaidLines=%#v", m.mermaidLines)

	// Press Enter to import (using the proper key type).
	m = sendKeyMsg(t, m, tea.KeyMsg{Type: tea.KeyEnter})
	t.Logf("After enter: importingMermaid=%v, shapes=%d, err=%q",
		m.importingMermaid, len(m.doc.Shapes), m.err)

	if m.importingMermaid {
		t.Error("dialog should close after import")
	}
	if len(m.doc.Shapes) < 2 {
		t.Errorf("shapes = %d, want at least 2", len(m.doc.Shapes))
	}
	if len(m.doc.Connectors) < 1 {
		t.Errorf("connectors = %d, want at least 1", len(m.doc.Connectors))
	}
	if !strings.Contains(m.err, "Imported") {
		t.Errorf("status = %q, want an Imported confirmation", m.err)
	}
}

// TestMermaidImportDialogFromFile verifies that the dialog can import from a
// file path.
func TestMermaidImportDialogFromFile(t *testing.T) {
	tmpDir := t.TempDir()
	origDir, _ := os.Getwd()
	if err := os.Chdir(tmpDir); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(origDir)

	// Write a mermaid file.
	mermaidPath := filepath.Join(tmpDir, "example.mmd")
	source := "flowchart LR\nX[Box] --> Y((Circle))\n"
	if err := os.WriteFile(mermaidPath, []byte(source), 0644); err != nil {
		t.Fatal(err)
	}

	m := newApp(t)

	// Open the dialog.
	m = sendKey(t, m, "i")

	// Type the file path.
	m = typeRunes(t, m, mermaidPath)

	// Press Enter to import.
	m = sendKeyMsg(t, m, tea.KeyMsg{Type: tea.KeyEnter})

	if m.importingMermaid {
		t.Error("dialog should close after import")
	}
	if len(m.doc.Shapes) < 2 {
		t.Errorf("shapes = %d, want at least 2 from file", len(m.doc.Shapes))
	}
	if !strings.Contains(m.err, "Imported") {
		t.Errorf("status = %q, want an Imported confirmation", m.err)
	}
}

// TestMermaidArrowKeysMoveCaret verifies the arrow keys move the caret through
// the mermaid source: left/right within a line, up/down between lines, and that
// typing after moving edits at the caret.
func TestMermaidArrowKeysMoveCaret(t *testing.T) {
	m := newApp(t)
	m = sendKey(t, m, "i")

	// Two source lines.
	m = typeRunes(t, m, "graph TD")
	m = sendKeyMsg(t, m, tea.KeyMsg{Type: tea.KeyCtrlJ})
	m = typeRunes(t, m, "A[x]")
	if len(m.mermaidLines) != 2 {
		t.Fatalf("mermaidLines = %q, want two lines", m.mermaidLines)
	}
	if m.mermaidCursorLine != 1 || m.mermaidCursorCol != 4 {
		t.Fatalf("caret = (%d,%d), want (1,4)", m.mermaidCursorLine, m.mermaidCursorCol)
	}

	// Up moves to the first line, clamping the column to what it holds.
	m = sendSpecial(t, m, tea.KeyUp)
	if m.mermaidCursorLine != 0 || m.mermaidCursorCol != 4 {
		t.Fatalf("caret after up = (%d,%d), want (0,4)", m.mermaidCursorLine, m.mermaidCursorCol)
	}

	// Down goes back, keeping the column.
	m = sendSpecial(t, m, tea.KeyDown)
	if m.mermaidCursorLine != 1 || m.mermaidCursorCol != 4 {
		t.Fatalf("caret after down = (%d,%d), want (1,4)", m.mermaidCursorLine, m.mermaidCursorCol)
	}

	// Left twice, then type: the text is spliced into the middle of the line.
	m = sendSpecial(t, m, tea.KeyLeft)
	m = sendSpecial(t, m, tea.KeyLeft)
	m = typeRunes(t, m, "-")
	if m.mermaidLines[1] != "A[-x]" {
		t.Errorf("mermaidLines[1] = %q, want A[-x]", m.mermaidLines[1])
	}
	if m.mermaidCursorCol != 3 {
		t.Errorf("caret column = %d, want 3", m.mermaidCursorCol)
	}

	// Left walks back to the start of this line and then onto the end of the
	// line above; further lefts stop at its front.
	for i := 0; i < 3; i++ {
		m = sendSpecial(t, m, tea.KeyLeft)
	}
	if m.mermaidCursorLine != 1 || m.mermaidCursorCol != 0 {
		t.Fatalf("caret = (%d,%d), want (1,0)", m.mermaidCursorLine, m.mermaidCursorCol)
	}
	m = sendSpecial(t, m, tea.KeyLeft)
	if m.mermaidCursorLine != 0 || m.mermaidCursorCol != len(m.mermaidLines[0]) {
		t.Errorf("caret = (%d,%d), want (0,%d)",
			m.mermaidCursorLine, m.mermaidCursorCol, len(m.mermaidLines[0]))
	}
	// Right at the end of a line moves to the start of the next one.
	m = sendSpecial(t, m, tea.KeyRight)
	if m.mermaidCursorLine != 1 || m.mermaidCursorCol != 0 {
		t.Errorf("caret = (%d,%d), want (1,0)", m.mermaidCursorLine, m.mermaidCursorCol)
	}
	// The caret stops at the front of the source.
	m = sendSpecial(t, m, tea.KeyUp)
	for i := 0; i < len(m.mermaidLines[0]); i++ {
		m = sendSpecial(t, m, tea.KeyLeft)
	}
	if m.mermaidCursorLine != 0 || m.mermaidCursorCol != 0 {
		t.Errorf("caret = (%d,%d), want (0,0) at the very front", m.mermaidCursorLine, m.mermaidCursorCol)
	}

	// The dialog draws the caret on its own line, at the caret's column.
	rows := modalRows(stripANSI(m.modalBlock()))
	caretRows := 0
	for _, r := range rows {
		if strings.Contains(r, modalCursorGlyph) {
			caretRows++
		}
	}
	if caretRows != 1 {
		t.Errorf("the dialog shows %d caret rows, want 1:\n%s", caretRows, strings.Join(rows, "\n"))
	}
}

// TestMermaidSplitAndJoinAtCaret verifies ctrl+j splits the source at the caret
// and backspace at the start of a line joins it back, in both cases leaving the
// source unchanged.
func TestMermaidSplitAndJoinAtCaret(t *testing.T) {
	m := newApp(t)
	m = sendKey(t, m, "i")
	m = typeRunes(t, m, "graph TD")

	// Split in the middle: the tail moves onto a new line below.
	m = sendKey(t, m, "home")
	m = sendKey(t, m, "end")
	m = sendSpecial(t, m, tea.KeyLeft)
	m = sendSpecial(t, m, tea.KeyLeft)
	m = sendKeyMsg(t, m, tea.KeyMsg{Type: tea.KeyCtrlJ})
	if got := strings.Join(m.mermaidLines, "|"); got != "graph |TD" {
		t.Fatalf("mermaidLines = %q, want graph TD split in two", got)
	}
	if m.mermaidCursorLine != 1 || m.mermaidCursorCol != 0 {
		t.Errorf("caret = (%d,%d), want (1,0)", m.mermaidCursorLine, m.mermaidCursorCol)
	}

	// Backspace at the start of the second line joins the source back.
	m = sendKey(t, m, "backspace")
	if got := strings.Join(m.mermaidLines, ""); got != "graph TD" {
		t.Errorf("mermaidLines = %q, want the source rejoined", got)
	}
	// The caret lands where the rejoined line ends.
	if m.mermaidCursorLine != 0 || m.mermaidCursorCol != 6 {
		t.Errorf("caret = (%d,%d), want (0,6)", m.mermaidCursorLine, m.mermaidCursorCol)
	}
}

// TestMermaidCaretScrollsLongSource verifies the dialog keeps the caret's line on
// screen when the source is longer than the dialog shows.
func TestMermaidCaretScrollsLongSource(t *testing.T) {
	m := newApp(t)
	m = sendKey(t, m, "i")
	for i := 0; i < 10; i++ {
		m = typeRunes(t, m, "line")
		if i < 9 {
			m = sendKeyMsg(t, m, tea.KeyMsg{Type: tea.KeyCtrlJ})
		}
	}
	if len(m.mermaidLines) != 10 {
		t.Fatalf("mermaidLines has %d lines, want 10", len(m.mermaidLines))
	}

	// Move to the first line: the dialog scrolls up so it is visible.
	for i := 0; i < 12; i++ {
		m = sendSpecial(t, m, tea.KeyUp)
	}
	if m.mermaidCursorLine != 0 {
		t.Fatalf("caret line = %d, want 0", m.mermaidCursorLine)
	}
	block := stripANSI(m.modalBlock())
	if !strings.Contains(block, modalCursorGlyph) {
		t.Errorf("the caret is not drawn when the dialog is scrolled:\n%s", block)
	}
	// The scrolled-away lines are counted.
	if !strings.Contains(block, "more lines") {
		t.Errorf("the scrolled dialog does not count the hidden lines:\n%s", block)
	}
}
