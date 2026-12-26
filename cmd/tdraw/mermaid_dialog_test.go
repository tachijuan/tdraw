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