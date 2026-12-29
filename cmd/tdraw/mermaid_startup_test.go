package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"

	"github.com/juan/tdraw/internal/fileio"
	"github.com/juan/tdraw/internal/model"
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
	// The document stays untitled: adopting the .mmd path would make ctrl+s
	// overwrite the mermaid source with .tdraw JSON. The source path is kept
	// on importedFrom for the save-prompt pre-fill and the status bar.
	if m.doc.Filename != "" {
		t.Errorf("doc.Filename = %q, want empty (untitled import)", m.doc.Filename)
	}
	if m.importedFrom != mermaidPath {
		t.Errorf("importedFrom = %q, want %q", m.importedFrom, mermaidPath)
	}
	if m.doc.Dirty {
		t.Error("freshly loaded document should not be dirty")
	}
	// A status message should confirm the import.
	if m.err == "" {
		t.Error("expected a status message confirming the import")
	}
	if !strings.Contains(m.err, mermaidPath) {
		t.Errorf("status message %q does not mention the source path", m.err)
	}
}

// TestStartupMermaidSavePromptsForName verifies that ctrl+s on a document
// imported from a .mmd file opens the save prompt (pre-filled with the source's
// base name, not the .mmd path itself) instead of immediately writing, and
// that confirming it saves a .tdraw file while the mermaid source on disk is
// left untouched.
func TestStartupMermaidSavePromptsForName(t *testing.T) {
	tmpDir := t.TempDir()
	origDir, _ := os.Getwd()
	if err := os.Chdir(tmpDir); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(origDir)

	mermaidPath := filepath.Join(tmpDir, "diagram.mmd")
	source := "graph TD\n  A[Start] --> B{Decision}\n"
	if err := os.WriteFile(mermaidPath, []byte(source), 0644); err != nil {
		t.Fatal(err)
	}

	m := newApp(t)
	openStartupFile(m, mermaidPath)

	// ctrl+s must prompt, not write: the document has no filename of its own.
	m = sendKey(t, m, "ctrl+s")
	if m.promptKind != "save" {
		t.Fatalf("promptKind = %q, want \"save\" (no immediate write)", m.promptKind)
	}
	if m.promptBuf != "diagram" {
		t.Errorf("promptBuf = %q, want the source's base name %q", m.promptBuf, "diagram")
	}
	if _, err := os.Stat(filepath.Join(tmpDir, "diagram.tdraw")); err == nil {
		t.Error("ctrl+s wrote diagram.tdraw before the prompt was confirmed")
	}

	// Save under a different name via the prompt.
	m = clearPromptBuf(t, m)
	m = typeRunes(t, m, "out")
	m = sendSpecial(t, m, tea.KeyEnter)
	if m.promptKind != "" {
		t.Fatalf("prompt still open after confirming: %q", m.promptKind)
	}
	if m.doc.Filename != "out.tdraw" {
		t.Fatalf("doc.Filename = %q, want %q", m.doc.Filename, "out.tdraw")
	}

	// The saved file must be valid .tdraw JSON that reloads.
	saved, err := os.ReadFile(filepath.Join(tmpDir, "out.tdraw"))
	if err != nil {
		t.Fatal(err)
	}
	reloaded, err := fileio.Load(filepath.Join(tmpDir, "out.tdraw"))
	if err != nil {
		t.Fatalf("saved file does not reload as .tdraw: %v", err)
	}
	if len(reloaded.Shapes) != len(m.doc.Shapes) {
		t.Errorf("reloaded shapes = %d, want %d", len(reloaded.Shapes), len(m.doc.Shapes))
	}
	if !strings.HasPrefix(string(saved), "{") {
		t.Error("saved file does not look like JSON")
	}

	// The mermaid source on disk must be unchanged.
	after, err := os.ReadFile(mermaidPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(after) != source {
		t.Errorf("mermaid source was overwritten: %q", after)
	}
}

// TestStartupTdrawSaveGoesStraightBack pins the pre-existing behavior for
// .tdraw files: ctrl+s writes straight back to the opened path without a
// prompt (TestStartupFileSeedsFilename covers the flow end-to-end; this pins
// it against a mermaid import being confused with it).
func TestStartupTdrawSaveGoesStraightBack(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "opened.tdraw")

	seed := model.NewDocument()
	seed.AddShape(&model.Shape{Type: model.ShapeRect, X: 2, Y: 2, Width: 5, Height: 3})
	if err := fileio.Save(path, seed); err != nil {
		t.Fatal(err)
	}

	m := newAppWithFile(t, path)
	m = sendKey(t, m, "ctrl+s")
	if m.promptKind != "" {
		t.Errorf("promptKind = %q, want empty: .tdraw saves straight back", m.promptKind)
	}
	if !strings.Contains(m.err, path) {
		t.Errorf("status = %q, want a save confirmation naming %s", m.err, path)
	}
}

// TestOpenStartupFileMermaidKinds verifies that every mermaid diagram type the
// parser supports loads from the command line. Sequence and architecture
// diagrams used to fall through to the "file does not exist" prompt because the
// parser only recognised flowcharts.
func TestOpenStartupFileMermaidKinds(t *testing.T) {
	cases := map[string]string{
		"sequence": "sequenceDiagram\n  participant A as Alice\n  participant B as Bob\n" +
			"  Alice->>B: hello\n  B-->>A: hi\n",
		"architecture": "architecture-beta\n  group edge(cloud)[Cloud]\n" +
			"  service gw(internet)[Gateway] in edge\n  service db(database)[DB] in edge\n" +
			"  gw:R --> L:db\n",
		"architecture alias": "architecture\n  service a(server)[A]\n  service b(server)[B]\n  a:R --> L:b\n",
	}
	for name, source := range cases {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "diagram.mmd")
			if err := os.WriteFile(path, []byte(source), 0644); err != nil {
				t.Fatal(err)
			}
			m := newApp(t)
			openStartupFile(m, path)

			if m.newFilePrompt != "" {
				t.Errorf("newFilePrompt = %q, want empty: the diagram should have parsed", m.newFilePrompt)
			}
			if len(m.doc.Shapes) == 0 {
				t.Error("no shapes loaded from the diagram")
			}
			if len(m.doc.Connectors) == 0 {
				t.Error("no connectors loaded from the diagram")
			}
		})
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
