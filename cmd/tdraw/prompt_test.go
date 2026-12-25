package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
)

// clearPromptBuf deletes every character of the prompt buffer with backspace
// keys, emulating the user erasing the suggested default.
func clearPromptBuf(t *testing.T, m *appModel) *appModel {
	t.Helper()
	for len([]rune(m.promptBuf)) > 0 {
		m = sendKey(t, m, "backspace")
	}
	return m
}

// drawRectWithMouse drags a rectangle with the rect tool so the document has
// drawn content (and is dirty).
func drawRectWithMouse(t *testing.T, m *appModel) *appModel {
	t.Helper()
	m = sendKey(t, m, "r")
	m = sendMouse(t, m, tea.MouseActionPress, tea.MouseButtonLeft, 5, 3)
	m = sendMouse(t, m, tea.MouseActionMotion, tea.MouseButtonLeft, 15, 10)
	m = sendMouse(t, m, tea.MouseActionRelease, tea.MouseButtonLeft, 15, 10)
	if len(m.doc.Shapes) != 1 {
		t.Fatalf("shapes = %d, want 1 after rect drag", len(m.doc.Shapes))
	}
	return m
}

// TestPromptSaveNamesFile verifies that saving a document with no filename
// prompts for a name, and that confirming the prompt writes the file, records
// it as the document's filename, and clears the dirty flag. A second save
// goes straight to the recorded file without prompting.
func TestPromptSaveNamesFile(t *testing.T) {
	tmpDir := t.TempDir()
	origDir, _ := os.Getwd()
	if err := os.Chdir(tmpDir); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(origDir)

	m := newApp(t)
	m = drawRectWithMouse(t, m)
	m.doc.Dirty = true

	// ctrl+s with no filename opens the save prompt pre-filled with "drawing".
	m = sendKey(t, m, "ctrl+s")
	if m.promptKind != "save" {
		t.Fatalf("promptKind = %q, want save", m.promptKind)
	}
	if m.promptBuf != "drawing" {
		t.Errorf("promptBuf = %q, want drawing", m.promptBuf)
	}

	// Replace the default with "work" and confirm.
	m = clearPromptBuf(t, m)
	m = typeRunes(t, m, "work")
	m = sendSpecial(t, m, tea.KeyEnter)

	if _, err := os.Stat(filepath.Join(tmpDir, "work.tdraw")); err != nil {
		t.Fatalf("work.tdraw not created: %v", err)
	}
	if m.doc.Filename != "work.tdraw" {
		t.Errorf("doc.Filename = %q, want work.tdraw", m.doc.Filename)
	}
	if m.doc.Dirty {
		t.Error("save should clear the dirty flag")
	}
	if m.promptKind != "" {
		t.Errorf("prompt still open: %q", m.promptKind)
	}

	// A second ctrl+s saves to the known filename without prompting.
	m.doc.Dirty = true
	m = sendKey(t, m, "ctrl+s")
	if m.promptKind != "" {
		t.Fatalf("second ctrl+s prompted again (promptKind=%q)", m.promptKind)
	}
	if m.doc.Dirty {
		t.Error("direct save should clear the dirty flag")
	}
}

// TestPromptExport verifies that ctrl+e opens the export prompt with a
// suggested default, and that confirming it writes the drawn content to the
// chosen .txt file.
func TestPromptExport(t *testing.T) {
	tmpDir := t.TempDir()
	origDir, _ := os.Getwd()
	if err := os.Chdir(tmpDir); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(origDir)

	m := newApp(t)
	m = drawRectWithMouse(t, m)

	m = sendKey(t, m, "ctrl+e")
	if m.promptKind != "export" {
		t.Fatalf("promptKind = %q, want export", m.promptKind)
	}
	if m.promptBuf != "drawing.txt" {
		t.Errorf("promptBuf = %q, want drawing.txt", m.promptBuf)
	}

	m = clearPromptBuf(t, m)
	m = typeRunes(t, m, "out")
	m = sendSpecial(t, m, tea.KeyEnter)

	data, err := os.ReadFile(filepath.Join(tmpDir, "out.txt"))
	if err != nil {
		t.Fatalf("out.txt not created: %v", err)
	}
	if strings.TrimSpace(string(data)) == "" {
		t.Error("out.txt is empty; the rectangle should have been exported")
	}
	if m.promptKind != "" {
		t.Errorf("prompt still open after export: %q", m.promptKind)
	}
}

// TestPromptEscapeCancels verifies that Esc closes the prompt without
// writing anything.
func TestPromptEscapeCancels(t *testing.T) {
	tmpDir := t.TempDir()
	origDir, _ := os.Getwd()
	if err := os.Chdir(tmpDir); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(origDir)

	m := newApp(t)
	m = sendKey(t, m, "ctrl+s")
	if m.promptKind != "save" {
		t.Fatalf("promptKind = %q, want save", m.promptKind)
	}

	m = sendKey(t, m, "escape")
	if m.promptKind != "" {
		t.Errorf("promptKind = %q after esc, want cleared", m.promptKind)
	}
	if m.promptBuf != "" {
		t.Errorf("promptBuf = %q after esc, want cleared", m.promptBuf)
	}
	if _, err := os.Stat(filepath.Join(tmpDir, "drawing.tdraw")); err == nil {
		t.Error("esc should not create drawing.tdraw")
	}
}

// TestPromptOpenRoundTrip verifies that a document saved through the save
// prompt can be reopened through the open prompt, restoring its shapes.
func TestPromptOpenRoundTrip(t *testing.T) {
	tmpDir := t.TempDir()
	origDir, _ := os.Getwd()
	if err := os.Chdir(tmpDir); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(origDir)

	// Save a document with one rectangle as "proto".
	m := newApp(t)
	m = drawRectWithMouse(t, m)
	m = sendKey(t, m, "ctrl+s")
	m = clearPromptBuf(t, m)
	m = typeRunes(t, m, "proto")
	m = sendSpecial(t, m, tea.KeyEnter)
	if m.doc.Filename != "proto.tdraw" {
		t.Fatalf("doc.Filename = %q, want proto.tdraw", m.doc.Filename)
	}

	// Open it again from a fresh app through the open prompt.
	m2 := newApp(t)
	m2 = sendKey(t, m2, "ctrl+o")
	if m2.promptKind != "open" {
		t.Fatalf("promptKind = %q, want open", m2.promptKind)
	}
	if m2.promptBuf != "drawing.tdraw" {
		t.Errorf("promptBuf = %q, want drawing.tdraw", m2.promptBuf)
	}
	m2 = clearPromptBuf(t, m2)
	m2 = typeRunes(t, m2, "proto")
	m2 = sendSpecial(t, m2, tea.KeyEnter)

	if len(m2.doc.Shapes) != 1 {
		t.Fatalf("shapes after open = %d, want 1", len(m2.doc.Shapes))
	}
	if m2.doc.Dirty {
		t.Error("a freshly loaded document should not be dirty")
	}
	if m2.promptKind != "" {
		t.Errorf("prompt still open after load: %q", m2.promptKind)
	}
	if !strings.Contains(m2.err, "Loaded") {
		t.Errorf("status message = %q, want a Loaded confirmation", m2.err)
	}
}

// TestPromptModalShowsPrompt verifies the open prompt is presented as a modal
// dialog carrying its buffer and key hints, not as status-bar text.
func TestPromptModalShowsPrompt(t *testing.T) {
	m := newApp(t)
	m = sendKey(t, m, "ctrl+s")
	view := stripANSI(m.View())
	if !strings.Contains(view, "Save as") {
		t.Errorf("view missing the save prompt title:\n%s", view)
	}
	if !strings.Contains(view, "drawing") {
		t.Errorf("view missing the pre-filled prompt buffer:\n%s", view)
	}
	if !strings.Contains(view, "enter confirm · esc cancel") {
		t.Errorf("view missing the prompt hints:\n%s", view)
	}
	if strings.Contains(view, "Save as: drawing") {
		t.Error("the prompt is still drawn as status-bar text")
	}
}

// TestSaveAsPromptsEvenWithAFilename verifies Ctrl+Shift+S always opens the
// save prompt — pre-filled with the current filename when the document has
// one — and that confirming adopts the typed name.
func TestSaveAsPromptsEvenWithAFilename(t *testing.T) {
	tmpDir := t.TempDir()
	origDir, _ := os.Getwd()
	if err := os.Chdir(tmpDir); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(origDir)

	// A document that already has a filename: ctrl+s would save straight to
	// it, so the prompt must come only from save-as.
	m := newAppWithFile(t, filepath.Join(tmpDir, "original.tdraw"))
	m = drawRectWithMouse(t, m)
	m.doc.Dirty = true
	m.doc.Filename = filepath.Join(tmpDir, "original.tdraw")

	m = sendKey(t, m, "ctrl+shift+s")
	if m.promptKind != "save" {
		t.Fatalf("promptKind = %q, want save", m.promptKind)
	}
	if m.promptBuf != filepath.Join(tmpDir, "original.tdraw") {
		t.Errorf("promptBuf = %q, want the current filename pre-filled", m.promptBuf)
	}

	// Confirming with the pre-filled name saves back to the same file.
	m = sendSpecial(t, m, tea.KeyEnter)
	if m.promptKind != "" {
		t.Errorf("prompt still open: %q", m.promptKind)
	}
	if m.doc.Dirty {
		t.Error("document still dirty after save-as")
	}

	// Save-as under a different name adopts the new one.
	m.doc.Dirty = true
	m = sendKey(t, m, "ctrl+shift+s")
	m = clearPromptBuf(t, m)
	m = typeRunes(t, m, "copy")
	m = sendSpecial(t, m, tea.KeyEnter)

	if m.promptKind != "" {
		t.Errorf("prompt still open after second save-as: %q", m.promptKind)
	}
	if !strings.Contains(m.doc.Filename, "copy.tdraw") {
		t.Errorf("doc.Filename = %q, want the new copy.tdraw name", m.doc.Filename)
	}
	if _, err := os.Stat(filepath.Join(tmpDir, "copy.tdraw")); err != nil {
		t.Errorf("copy.tdraw was not written: %v", err)
	}
	if m.doc.Dirty {
		t.Error("document still dirty after save-as to a new name")
	}
}

// TestSaveAsOnUntitledDocPrompts verifies save-as on a document without a
// filename pre-fills the default name, exactly like the plain save prompt.
func TestSaveAsOnUntitledDocPrompts(t *testing.T) {
	m := newApp(t)
	m = sendKey(t, m, "ctrl+shift+s")
	if m.promptKind != "save" {
		t.Fatalf("promptKind = %q, want save", m.promptKind)
	}
	if m.promptBuf != "drawing" {
		t.Errorf("promptBuf = %q, want drawing", m.promptBuf)
	}
}
