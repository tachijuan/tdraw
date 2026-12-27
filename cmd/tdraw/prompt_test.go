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

// TestPromptArrowKeysMoveCaret verifies the arrow keys move the caret through a
// filename prompt instead of doing nothing: typing after moving left splices the
// text in at the caret, and the caret glyph is drawn at that position.
func TestPromptArrowKeysMoveCaret(t *testing.T) {
	m := newApp(t)
	m = sendKey(t, m, "ctrl+o")
	if m.promptKind != "open" {
		t.Fatalf("promptKind = %q, want open", m.promptKind)
	}
	// The pre-filled name has the caret at its end.
	if got, want := m.promptCursor, len([]rune(m.promptBuf)); got != want {
		t.Fatalf("promptCursor = %d, want %d (end of %q)", got, want, m.promptBuf)
	}

	m = clearPromptBuf(t, m)
	m = typeRunes(t, m, "abcd")
	if m.promptCursor != 4 {
		t.Fatalf("promptCursor = %d, want 4", m.promptCursor)
	}

	// Two lefts park the caret between "ab" and "cd".
	m = sendSpecial(t, m, tea.KeyLeft)
	m = sendSpecial(t, m, tea.KeyLeft)
	if m.promptCursor != 2 {
		t.Fatalf("promptCursor after two lefts = %d, want 2", m.promptCursor)
	}
	// The dialog draws the caret there, not after the text.
	rows := modalRows(m.modalBlock())
	row := rows[findRow(rows, "ab")]
	if !strings.Contains(row, "ab"+modalCursorGlyph+"cd") {
		t.Errorf("the caret is not between ab and cd: %q", row)
	}

	// Typing there splices the text in and moves the caret past it.
	m = typeRunes(t, m, "X")
	if m.promptBuf != "abXcd" {
		t.Errorf("promptBuf = %q, want abXcd", m.promptBuf)
	}
	if m.promptCursor != 3 {
		t.Errorf("promptCursor = %d, want 3", m.promptCursor)
	}

	// Right moves forward again; the buffer is unchanged.
	m = sendSpecial(t, m, tea.KeyRight)
	if m.promptCursor != 4 || m.promptBuf != "abXcd" {
		t.Errorf("after right: cursor %d buf %q, want 4 and abXcd", m.promptCursor, m.promptBuf)
	}

	// The caret stops at both ends of the buffer.
	for i := 0; i < 10; i++ {
		m = sendSpecial(t, m, tea.KeyLeft)
	}
	if m.promptCursor != 0 {
		t.Errorf("promptCursor = %d, want 0 at the front", m.promptCursor)
	}
	for i := 0; i < 10; i++ {
		m = sendSpecial(t, m, tea.KeyRight)
	}
	if m.promptCursor != 5 {
		t.Errorf("promptCursor = %d, want 5 at the end", m.promptCursor)
	}
}

// TestPromptBackspaceAndDeleteRespectCaret verifies backspace cuts behind the
// caret and delete in front of it, at the caret rather than at the buffer's end.
func TestPromptBackspaceAndDeleteRespectCaret(t *testing.T) {
	m := newApp(t)
	m = sendKey(t, m, "ctrl+o")
	m = clearPromptBuf(t, m)
	m = typeRunes(t, m, "abcd")

	// Home, then delete removes the character under the caret ("a").
	m = sendKey(t, m, "home")
	if m.promptCursor != 0 {
		t.Fatalf("home left the cursor at %d, want 0", m.promptCursor)
	}
	m = sendKey(t, m, "delete")
	if m.promptBuf != "bcd" || m.promptCursor != 0 {
		t.Errorf("after delete: %q cursor %d, want bcd and 0", m.promptBuf, m.promptCursor)
	}

	// Right twice, then backspace removes "c".
	m = sendSpecial(t, m, tea.KeyRight)
	m = sendSpecial(t, m, tea.KeyRight)
	m = sendKey(t, m, "backspace")
	if m.promptBuf != "bd" || m.promptCursor != 1 {
		t.Errorf("after backspace: %q cursor %d, want bd and 1", m.promptBuf, m.promptCursor)
	}

	// End puts the caret back at the end, where backspace deletes normally.
	m = sendKey(t, m, "end")
	m = sendKey(t, m, "backspace")
	if m.promptBuf != "b" || m.promptCursor != 1 {
		t.Errorf("after end+backspace: %q cursor %d, want b and 1", m.promptBuf, m.promptCursor)
	}
}

// TestPromptCaretSurvivesLongNames verifies a name longer than the dialog scrolls
// so the caret stays visible, and that typing at the front still edits there.
func TestPromptCaretSurvivesLongNames(t *testing.T) {
	m := newApp(t)
	m = sendKey(t, m, "ctrl+o")
	m = clearPromptBuf(t, m)
	m = typeRunes(t, m, strings.Repeat("x", modalInnerWidth))

	// Home scrolls the window to the front of the name.
	m = sendKey(t, m, "home")
	if m.promptCursor != 0 {
		t.Fatalf("promptCursor = %d, want 0", m.promptCursor)
	}
	rows := modalRows(stripANSI(m.modalBlock()))
	row := rows[findRow(rows, modalCursorGlyph)]
	if strings.Count(row, modalCursorGlyph) != 1 {
		t.Fatalf("the caret is not drawn exactly once in %q", row)
	}
	// The caret sits at the front of the scrolled window: the first non-blank
	// cell of the row is the caret.
	trimmed := strings.TrimLeft(row, " │")
	if !strings.HasPrefix(trimmed, modalCursorGlyph) {
		t.Errorf("the caret is not at the front of the long name: %q", row)
	}

	// Typing at the front still splices into the buffer.
	m = typeRunes(t, m, "Y")
	if got, want := m.promptBuf, "Y"+strings.Repeat("x", modalInnerWidth); got != want {
		t.Errorf("promptBuf = %q, want %q", got, want)
	}
}

// TestPromptTypingBurstIsNotDropped verifies that a key message carrying more
// than one rune — what a fast burst of typing or a paste delivers — is typed at
// the caret instead of being dropped.
func TestPromptTypingBurstIsNotDropped(t *testing.T) {
	m := newApp(t)
	m = sendKey(t, m, "ctrl+o")
	m = clearPromptBuf(t, m)
	m = sendKeyMsg(t, m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("plan")})
	if m.promptBuf != "plan" || m.promptCursor != 4 {
		t.Errorf("promptBuf = %q cursor %d, want plan and 4", m.promptBuf, m.promptCursor)
	}

	// A burst in the middle of the name splices there.
	m = sendSpecial(t, m, tea.KeyLeft)
	m = sendSpecial(t, m, tea.KeyLeft)
	m = sendKeyMsg(t, m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("-")})
	if m.promptBuf != "pl-an" || m.promptCursor != 3 {
		t.Errorf("promptBuf = %q cursor %d, want pl-an and 3", m.promptBuf, m.promptCursor)
	}
}

// TestPromptPasteCarriesNoBrackets verifies that a pasted message types only
// its own text. KeyMsg.String() wraps a paste in "[...]" so that shortcuts do
// not fire on pasted keys; reading the text back out of that string would type
// the brackets into the name as well.
func TestPromptPasteCarriesNoBrackets(t *testing.T) {
	m := newApp(t)
	m = sendKey(t, m, "ctrl+o")
	m = clearPromptBuf(t, m)
	m = sendKeyMsg(t, m, tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("plan.txt"), Paste: true})
	if m.promptBuf != "plan.txt" || m.promptCursor != 8 {
		t.Errorf("promptBuf = %q cursor %d, want plan.txt and 8", m.promptBuf, m.promptCursor)
	}
}

// TestPromptChordIsNotTypedAsItsName verifies that a key the prompt does not
// bind types nothing: the chord's spelling ("ctrl+g") is a label, not text.
func TestPromptChordIsNotTypedAsItsName(t *testing.T) {
	m := newApp(t)
	m = sendKey(t, m, "ctrl+o")
	m = clearPromptBuf(t, m)
	m = sendSpecial(t, m, tea.KeyCtrlG)
	if m.promptBuf != "" {
		t.Errorf("promptBuf = %q, want empty", m.promptBuf)
	}
}
