package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/juan/tdraw/internal/fileio"
	"github.com/juan/tdraw/internal/model"
)

// newAppWithFile is newApp with a command-line file argument applied, the way
// main() does it at startup.
func newAppWithFile(t *testing.T, path string) *appModel {
	t.Helper()
	m := newApp(t)
	openStartupFile(m, path)
	w, h := m.canvasSize()
	m.cv.SetViewportSize(w, h)
	return m
}

func TestParseArgs(t *testing.T) {
	tests := []struct {
		name        string
		args        []string
		path        string
		usage       bool
		versionFlag bool
		isErr       bool
	}{
		{name: "no arguments", args: nil, path: ""},
		{name: "one path", args: []string{"saved.tdraw"}, path: "saved.tdraw"},
		{name: "absolute path", args: []string{"/tmp/work.tdraw"}, path: "/tmp/work.tdraw"},
		{name: "help long", args: []string{"--help"}, usage: true},
		{name: "help short", args: []string{"-h"}, usage: true},
		{name: "version long", args: []string{"--version"}, versionFlag: true},
		{name: "version short", args: []string{"-v"}, versionFlag: true},
		{name: "too many", args: []string{"a.tdraw", "b.tdraw"}, isErr: true},
		{name: "too many with help first", args: []string{"--help", "a.tdraw"}, usage: true},
		{name: "unknown flag", args: []string{"--bogus"}, isErr: true},
		{name: "unknown short flag", args: []string{"-x"}, isErr: true},
		{name: "flag after path", args: []string{"a.tdraw", "-x"}, isErr: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			path, flags, err := parseArgs(tc.args)
			if flags.usage != tc.usage {
				t.Errorf("usage = %v, want %v (err %v)", flags.usage, tc.usage, err)
			}
			if flags.versionFlag != tc.versionFlag {
				t.Errorf("versionFlag = %v, want %v (err %v)", flags.versionFlag, tc.versionFlag, err)
			}
			if path != tc.path {
				t.Errorf("path = %q, want %q", path, tc.path)
			}
			if (err != nil) != tc.isErr {
				t.Errorf("err = %v, want an error: %v", err, tc.isErr)
			}
		})
	}
}

// TestMissingFileArmsConfirmation verifies that a command-line path that does
// not exist (and any other load failure) arms the create-new-file
// confirmation instead of crashing, and that the modal is drawn.
func TestMissingFileArmsConfirmation(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "nope.tdraw")
	m := newAppWithFile(t, missing)

	if m.newFilePrompt != missing {
		t.Fatalf("newFilePrompt = %q, want %q", m.newFilePrompt, missing)
	}
	if m.doc.Filename != "" {
		t.Errorf("doc.Filename = %q, want empty before the user answers", m.doc.Filename)
	}
	if len(m.doc.Shapes) != 0 {
		t.Errorf("document has %d shapes, want an empty one", len(m.doc.Shapes))
	}

	view := stripANSI(m.View())
	for _, sub := range []string{`nope.tdraw" does not exist.`, "Create a new file?", "y or enter: create · n: cancel", "╭"} {
		if !strings.Contains(view, sub) {
			t.Errorf("create-new-file modal missing %q:\n%s", sub, view)
		}
	}
	// The confirmation is not a text prompt: no input caret.
	if strings.Contains(view, modalCursorGlyph) {
		t.Errorf("the confirmation shows an input caret:\n%s", view)
	}
}

// TestNewFileModalBody checks the confirmation body renders the quoted path
// and question in full when it fits, and elides a too-long path at its front.
func TestNewFileModalBody(t *testing.T) {
	want := `"saved.tdraw" does not exist. Create a new file?`
	if got := newFileModalBody("saved.tdraw"); got != want {
		t.Errorf("newFileModalBody = %q, want %q", got, want)
	}
	long := newFileModalBody("/some/very/long/directory/tree/with/many/segments/and/a/long/leaf-name.tdraw")
	if !strings.HasSuffix(long, "leaf-name.tdraw\" does not exist. Create a new file?") {
		t.Errorf("the long path is not elided at the front, keeping the leaf: %q", long)
	}
	if w := lipgloss.Width(long) + 1; w > modalInnerWidth {
		t.Errorf("the elided body row is %d columns, want at most %d", w, modalInnerWidth)
	}
}

// TestUnreadableFileArmsConfirmation routes a file that exists but does not
// parse through the same confirmation.
func TestUnreadableFileArmsConfirmation(t *testing.T) {
	dir := t.TempDir()
	bad := filepath.Join(dir, "bad.tdraw")
	if err := os.WriteFile(bad, []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	m := newAppWithFile(t, bad)
	if m.newFilePrompt != bad {
		t.Fatalf("newFilePrompt = %q, want %q", m.newFilePrompt, bad)
	}
}

// TestNewFilePromptYesAdoptsPath verifies y keeps the pending path as the
// document's filename, dismisses the modal, and a subsequent ctrl+s saves
// straight to that file with no name prompt.
func TestNewFilePromptYesAdoptsPath(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "fresh.tdraw")
	m := newAppWithFile(t, target)

	m = sendKey(t, m, "y")
	if m.newFilePrompt != "" {
		t.Fatalf("newFilePrompt still set after y: %q", m.newFilePrompt)
	}
	if m.doc.Filename != target {
		t.Fatalf("doc.Filename = %q, want %q", m.doc.Filename, target)
	}
	if strings.Contains(stripANSI(m.View()), "does not exist") {
		t.Errorf("the confirmation is still up:\n%s", stripANSI(m.View()))
	}

	// ctrl+s must save to the adopted path directly, without a name prompt.
	drawRectAt(t, m, 5, 3, 14, 9)
	m.doc.Dirty = true
	m = sendKey(t, m, "ctrl+s")
	if m.promptKind != "" {
		t.Errorf("ctrl+s opened a prompt (%q) instead of saving to the filename", m.promptKind)
	}
	if _, err := os.Stat(target); err != nil {
		t.Fatalf("ctrl+s did not write %s: %v", target, err)
	}
	if m.doc.Dirty {
		t.Error("the document is still dirty after saving")
	}
}

// TestNewFilePromptNoStaysUntitled verifies n dismisses the confirmation and
// leaves the document untitled.
func TestNewFilePromptNoStaysUntitled(t *testing.T) {
	target := filepath.Join(t.TempDir(), "fresh.tdraw")
	m := newAppWithFile(t, target)

	m = sendKey(t, m, "n")
	if m.newFilePrompt != "" {
		t.Fatalf("newFilePrompt still set after n: %q", m.newFilePrompt)
	}
	if m.doc.Filename != "" {
		t.Errorf("doc.Filename = %q, want empty after cancelling", m.doc.Filename)
	}
	if strings.Contains(stripANSI(m.View()), "does not exist") {
		t.Errorf("the confirmation is still up:\n%s", stripANSI(m.View()))
	}

	// Esc cancels as well.
	m = newAppWithFile(t, target)
	next, _ := m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = next.(*appModel)
	if m.newFilePrompt != "" {
		t.Errorf("esc did not cancel the confirmation: %q", m.newFilePrompt)
	}

	// Enter confirms as the modal advertises.
	m = newAppWithFile(t, target)
	m = sendSpecial(t, m, tea.KeyEnter)
	if m.doc.Filename != target || m.newFilePrompt != "" {
		t.Errorf("enter = filename %q, prompt %q; want %q dismissed", m.doc.Filename, m.newFilePrompt, target)
	}
}

// TestNewFilePromptOtherKeysFallThrough verifies keys that are not part of
// the confirmation behave as with a normal empty document: a tool key still
// switches tools and the confirmation stays up.
func TestNewFilePromptOtherKeysFallThrough(t *testing.T) {
	m := newAppWithFile(t, filepath.Join(t.TempDir(), "nope.tdraw"))

	m = sendKey(t, m, "r")
	if m.tm.Active().Key() != "r" {
		t.Fatalf("active tool = %q, want r", m.tm.Active().Key())
	}
	if m.newFilePrompt == "" {
		t.Error("the confirmation was dismissed by an unrelated tool key")
	}
}

// TestStartupFileSeedsFilename verifies a readable command-line file is
// loaded, its contents become the document, and ctrl+s saves back to the
// same path.
func TestStartupFileSeedsFilename(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "saved.tdraw")

	seed := model.NewDocument()
	seed.AddShape(&model.Shape{Type: model.ShapeRect, X: 4, Y: 6, Width: 10, Height: 4})
	if err := fileio.Save(path, seed); err != nil {
		t.Fatal(err)
	}

	m := newAppWithFile(t, path)
	if m.newFilePrompt != "" {
		t.Fatalf("newFilePrompt armed for an existing file: %q", m.newFilePrompt)
	}
	if m.doc.Filename != path {
		t.Fatalf("doc.Filename = %q, want %q", m.doc.Filename, path)
	}
	if len(m.doc.Shapes) != 1 {
		t.Fatalf("loaded document has %d shapes, want 1", len(m.doc.Shapes))
	}
	if m.doc.Dirty {
		t.Error("a freshly loaded document is dirty")
	}

	// Quit confirmation still works on top of a CLI-loaded file: editing
	// makes it dirty and q asks before quitting.
	drawRectAt(t, m, 20, 20, 30, 26)
	m.doc.Dirty = true
	m = sendKey(t, m, "q")
	if !m.confirmQuit {
		t.Error("q on a dirty CLI-loaded document did not arm the quit confirmation")
	}

	// And ctrl+s writes back to the same path without a prompt.
	m = sendKey(t, m, "n")
	m.doc.Dirty = true
	m = sendKey(t, m, "ctrl+s")
	if m.promptKind != "" {
		t.Errorf("ctrl+s opened a prompt (%q) instead of saving", m.promptKind)
	}
	if !strings.Contains(m.err, "Saved to "+path) {
		t.Errorf("err = %q, want a save to %q", m.err, path)
	}
}

// TestNewFilePromptPrecedence verifies the dialog precedence
// prompt > confirmQuit > newFilePrompt and that the quit confirmation's
// keys are not stolen by the create-new-file branch.
func TestNewFilePromptPrecedence(t *testing.T) {
	m := newAppWithFile(t, filepath.Join(t.TempDir(), "nope.tdraw"))

	// A filename prompt beats the new-file confirmation.
	m.promptKind = "save"
	m.promptBuf = "drawing"
	view := stripANSI(m.View())
	if !strings.Contains(view, "Save as") {
		t.Errorf("the save prompt modal is missing:\n%s", view)
	}
	if strings.Contains(view, "does not exist") {
		t.Errorf("the new-file modal is drawn on top of the prompt:\n%s", view)
	}
	// While the prompt is up, its keys belong to it, not to the confirmation.
	m = sendKey(t, m, "y")
	if m.newFilePrompt == "" {
		t.Error("y typed into the prompt also dismissed the new-file confirmation")
	}
	m.promptKind = ""
	m.promptBuf = ""

	// The quit confirmation beats the new-file confirmation, both in the
	// dialog and in key handling.
	m.doc.Dirty = true
	m = sendKey(t, m, "q")
	if !m.confirmQuit {
		t.Fatal("test setup: q did not arm the quit confirmation")
	}
	view = stripANSI(m.View())
	if !strings.Contains(view, "Unsaved changes") {
		t.Errorf("the quit modal is missing:\n%s", view)
	}
	if strings.Contains(view, "does not exist") {
		t.Errorf("the new-file modal is drawn on top of the quit modal:\n%s", view)
	}
	m = sendKey(t, m, "n")
	if m.confirmQuit {
		t.Error("n did not cancel the quit confirmation")
	}
	if m.newFilePrompt == "" {
		t.Error("n meant for the quit confirmation also dismissed the new-file prompt")
	}
}
