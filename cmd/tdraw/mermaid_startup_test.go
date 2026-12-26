package main

import (
	"os"
	"path/filepath"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

// TestOpenStartupFileMermaid verifies that a .mmd file passed on the command
// line is parsed as mermaid rather than loaded as .tdraw JSON.
func TestOpenStartupFileMermaid(t *testing.T) {
	tmpDir := t.TempDir()
	origDir, _ := os.Getwd()
	if err := os.Chdir(tmpDir); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(origDir)

	// Write a mermaid file.
	mermaidPath := filepath.Join(tmpDir, "test.mmd")
	source := "graph TD\n  A[Start] --> B{Decision}\n  B -->|Yes| C[Process]\n  B -->|No| D((End))\n"
	if err := os.WriteFile(mermaidPath, []byte(source), 0644); err != nil {
		t.Fatal(err)
	}

	m := newApp(t)
	openStartupFile(m, mermaidPath)

	// The mermaid file should have been parsed, not treated as missing.
	if m.newFilePrompt != "" {
		t.Fatalf("newFilePrompt = %q, want empty (mermaid should have parsed)", m.newFilePrompt)
	}
	if len(m.doc.Shapes) == 0 {
		t.Error("no shapes loaded from mermaid file")
	}
	if m.doc.Filename != mermaidPath {
		t.Errorf("doc.Filename = %q, want %q", m.doc.Filename, mermaidPath)
	}
	if m.doc.Dirty {
		t.Error("freshly loaded document should not be dirty")
	}
	// A status message should confirm the import.
	if m.err == "" {
		t.Error("expected a status message confirming the import")
	}
}

// TestOpenStartupFileTdraw verifies that .tdraw JSON files still load normally.
func TestOpenStartupFileTdraw(t *testing.T) {
	tmpDir := t.TempDir()
	origDir, _ := os.Getwd()
	if err := os.Chdir(tmpDir); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(origDir)

	// Draw a shape and save it as .tdraw.
	m := newApp(t)
	m = drawRectWithMouse(t, m)
	m = sendKey(t, m, "ctrl+s")
	m = clearPromptBuf(t, m)
	m = typeRunes(t, m, "test")
	m = sendSpecial(t, m, tea.KeyEnter)

	// Open a fresh app and load it via openStartupFile.
	m2 := newApp(t)
	openStartupFile(m2, filepath.Join(tmpDir, "test.tdraw"))

	if m2.newFilePrompt != "" {
		t.Fatalf("newFilePrompt = %q, want empty", m2.newFilePrompt)
	}
	if len(m2.doc.Shapes) != 1 {
		t.Errorf("shapes = %d, want 1 from .tdraw file", len(m2.doc.Shapes))
	}
}

// TestOpenStartupFileMissing verifies that a nonexistent file still arms the
// new-file prompt.
func TestOpenStartupFileMissing(t *testing.T) {
	m := newApp(t)
	openStartupFile(m, "/nonexistent/path/file.mmd")

	if m.newFilePrompt != "/nonexistent/path/file.mmd" {
		t.Errorf("newFilePrompt = %q, want the path", m.newFilePrompt)
	}
}
