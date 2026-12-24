package tools

import (
	"testing"

	"github.com/juan/tdraw/internal/model"
)

func newDoc() *model.Document { return model.NewDocument() }

// typeText feeds a string to the tool one key at a time, the way the Bubble Tea
// model delivers key presses.
func typeText(tool *TextTool, doc *model.Document, s string) {
	for _, r := range s {
		tool.HandleKey(string(r), doc)
	}
}

func TestTextToolIdentity(t *testing.T) {
	tt := NewTextTool()
	if got := tt.Name(); got != "Text" {
		t.Errorf("Name() = %q, want Text", got)
	}
	if got := tt.Key(); got != "t" {
		t.Errorf("Key() = %q, want t", got)
	}
	if tt.CursorShape() == 0 {
		t.Error("CursorShape() = 0")
	}
	var _ Tool = tt
}

func TestTextToolCreatesBoxOnEmptySpace(t *testing.T) {
	doc := newDoc()
	tt := NewTextTool()

	next := tt.HandleMouse(MouseEvent{Type: MousePress, X: 5, Y: 7, Button: 0}, doc)
	if next != nil {
		t.Errorf("HandleMouse returned %v, want nil (stay on the text tool)", next)
	}
	if !tt.Editing() {
		t.Fatal("Editing() = false after clicking empty space")
	}
	if len(doc.Shapes) != 1 {
		t.Fatalf("shapes = %d, want 1", len(doc.Shapes))
	}

	s := doc.GetShape(tt.State().ShapeID)
	if s == nil {
		t.Fatal("editing shape not found in the document")
	}
	if s.Type != model.ShapeText {
		t.Errorf("type = %v, want text", s.Type)
	}
	if s.X != 5 || s.Y != 7 {
		t.Errorf("position = (%d,%d), want (5,7)", s.X, s.Y)
	}
	if s.Width < model.MinTextBoxWidth || s.Height < model.MinTextBoxHeight {
		t.Errorf("size = %dx%d, want at least %dx%d", s.Width, s.Height, model.MinTextBoxWidth, model.MinTextBoxHeight)
	}
}

func TestTextToolTyping(t *testing.T) {
	doc := newDoc()
	tt := NewTextTool()
	tt.HandleMouse(MouseEvent{Type: MousePress, X: 0, Y: 0, Button: 0}, doc)

	typeText(tt, doc, "hello")
	tt.HandleKey("enter", doc)
	typeText(tt, doc, "world")

	s := tt.Shape(doc)
	if s == nil {
		t.Fatal("no shape being edited")
	}
	want := []string{"hello", "world"}
	if len(s.Content) != 2 || s.Content[0] != want[0] || s.Content[1] != want[1] {
		t.Fatalf("content = %q, want %q", s.Content, want)
	}
	if got := s.Text(); got != "hello\nworld" {
		t.Errorf("Text() = %q", got)
	}
	// The box grew to fit both lines.
	if s.Width < 7 || s.Height < 4 {
		t.Errorf("size = %dx%d, want at least 7x4", s.Width, s.Height)
	}
	if !doc.Dirty {
		t.Error("document was not marked dirty by editing")
	}
}

func TestTextToolEscapeStopsEditing(t *testing.T) {
	doc := newDoc()
	tt := NewTextTool()
	tt.HandleMouse(MouseEvent{Type: MousePress, X: 0, Y: 0, Button: 0}, doc)
	typeText(tt, doc, "kept")

	tt.HandleKey("esc", doc)
	if tt.Editing() {
		t.Error("Editing() = true after Escape")
	}
	s := doc.GetShape(tt.State().ShapeID)
	if s != nil {
		t.Fatalf("shape lookup after Escape = %v, want none", s.ID)
	}
	if len(doc.Shapes) != 1 || doc.Shapes[0].Content[0] != "kept" {
		t.Errorf("typed text was lost: %#v", doc.Shapes)
	}
}

func TestTextToolDiscardsEmptyNewBox(t *testing.T) {
	doc := newDoc()
	tt := NewTextTool()
	tt.HandleMouse(MouseEvent{Type: MousePress, X: 2, Y: 2, Button: 0}, doc)
	if len(doc.Shapes) != 1 {
		t.Fatal("expected a new text box")
	}

	tt.HandleKey("esc", doc)
	if len(doc.Shapes) != 0 {
		t.Errorf("empty text box left behind: %d shapes", len(doc.Shapes))
	}
}

func TestTextToolBackspace(t *testing.T) {
	doc := newDoc()
	tt := NewTextTool()
	tt.HandleMouse(MouseEvent{Type: MousePress, X: 0, Y: 0, Button: 0}, doc)
	typeText(tt, doc, "abc")

	tt.HandleKey("backspace", doc)
	if got := tt.Shape(doc).Content[0]; got != "ab" {
		t.Errorf("after backspace = %q, want ab", got)
	}
	if got := tt.Cursor().Col; got != 2 {
		t.Errorf("cursor col = %d, want 2", got)
	}

	// Backspacing at the start of the second line joins the lines.
	tt.HandleKey("enter", doc)
	typeText(tt, doc, "z")
	tt.HandleKey("left", doc)
	tt.HandleKey("backspace", doc)
	s := tt.Shape(doc)
	if len(s.Content) != 1 || s.Content[0] != "abz" {
		t.Errorf("after joining lines = %q, want abz", s.Content)
	}
	// The caret stays at the join point, just before the "z".
	if got := tt.Cursor(); got.Line != 0 || got.Col != 2 {
		t.Errorf("cursor = %+v, want (0,2)", got)
	}
}

func TestTextToolDeleteForward(t *testing.T) {
	doc := newDoc()
	tt := NewTextTool()
	tt.HandleMouse(MouseEvent{Type: MousePress, X: 0, Y: 0, Button: 0}, doc)
	typeText(tt, doc, "abcd")

	tt.HandleKey("home", doc)
	tt.HandleKey("right", doc) // the caret now sits over the "b"
	tt.HandleKey("delete", doc)
	if got := tt.Shape(doc).Content[0]; got != "acd" {
		t.Errorf("after delete = %q, want acd", got)
	}

}

func TestTextToolDeleteJoinsLines(t *testing.T) {
	doc := newDoc()
	tt := NewTextTool()
	tt.HandleMouse(MouseEvent{Type: MousePress, X: 0, Y: 0, Button: 0}, doc)
	typeText(tt, doc, "ab")
	tt.HandleKey("enter", doc)
	typeText(tt, doc, "cd")

	if s := tt.Shape(doc); len(s.Content) != 2 {
		t.Fatalf("content = %q, want two lines", s.Content)
	}

	// Deleting the last character of the first line pulls the next one up.
	tt.HandleKey("up", doc)
	tt.HandleKey("end", doc)
	tt.HandleKey("delete", doc)

	s := tt.Shape(doc)
	if len(s.Content) != 1 || s.Content[0] != "abcd" {
		t.Errorf("after joining = %q, want [abcd]", s.Content)
	}
	if got := tt.Cursor(); got.Line != 0 || got.Col != 2 {
		t.Errorf("cursor = %+v, want (0,2)", got)
	}
}

func TestTextToolCursorMovement(t *testing.T) {
	doc := newDoc()
	tt := NewTextTool()
	tt.HandleMouse(MouseEvent{Type: MousePress, X: 0, Y: 0, Button: 0}, doc)
	typeText(tt, doc, "one")
	tt.HandleKey("enter", doc)
	typeText(tt, doc, "two")

	tt.HandleKey("home", doc)
	if got := tt.Cursor(); got.Line != 1 || got.Col != 0 {
		t.Fatalf("home = %+v, want (1,0)", got)
	}
	tt.HandleKey("up", doc)
	if got := tt.Cursor(); got.Line != 0 {
		t.Errorf("up = %+v, want line 0", got)
	}
	tt.HandleKey("end", doc)
	if got := tt.Cursor().Col; got != 3 {
		t.Errorf("end = col %d, want 3", got)
	}
	tt.HandleKey("left", doc)
	if got := tt.Cursor().Col; got != 2 {
		t.Errorf("left = col %d, want 2", got)
	}

	// Insertion happens at the caret, not at the end.
	typeText(tt, doc, "X")
	if got := tt.Shape(doc).Content[0]; got != "onXe" {
		t.Errorf("content = %q, want onXe", got)
	}
}

func TestTextToolAutoResizesWhileTyping(t *testing.T) {
	doc := newDoc()
	tt := NewTextTool()
	tt.HandleMouse(MouseEvent{Type: MousePress, X: 0, Y: 0, Button: 0}, doc)
	id := tt.State().ShapeID

	before := doc.GetShape(id).Width
	typeText(tt, doc, "a very long line indeed")
	after := doc.GetShape(id)

	if after.Width <= before {
		t.Errorf("width did not grow: %d -> %d", before, after.Width)
	}
	if want := 23 + 2; after.Width != want {
		t.Errorf("width = %d, want %d", after.Width, want)
	}
	if after.Height < model.MinTextBoxHeight {
		t.Errorf("height = %d", after.Height)
	}
	// Rendering the grown box must fit its text.
	if got := after.InnerWidth(); got < after.TextWidth() {
		t.Errorf("interior %d cells is narrower than the %d-cell text", got, after.TextWidth())
	}
}

func TestTextToolEditsExistingShape(t *testing.T) {
	doc := newDoc()
	s := model.NewShape(model.ShapeText, 0, 0, 10, 3)
	s.SetContent([]string{"old"})
	doc.AddShape(s)

	tt := NewTextTool()
	tt.HandleMouse(MouseEvent{Type: MousePress, X: 2, Y: 1, Button: 0}, doc)
	if !tt.Editing() {
		t.Fatal("clicking a text box should start editing")
	}
	if got := tt.Shape(doc).ID; got != s.ID {
		t.Fatalf("editing %s, want %s", got, s.ID)
	}

	typeText(tt, doc, "!")
	got := doc.GetShape(s.ID)
	if got.Content[0] != "old!" {
		t.Errorf("content = %q, want old!", got.Content[0])
	}
	if len(doc.Shapes) != 1 {
		t.Errorf("clicking a shape created a new one: %d shapes", len(doc.Shapes))
	}

	tt.HandleKey("esc", doc)
	if len(doc.Shapes) != 1 {
		t.Error("editing an existing shape should not remove it on Escape")
	}
}

func TestTextToolClickingAnotherShapeCommitsFirst(t *testing.T) {
	doc := newDoc()
	a := model.NewTextBox(0, 0, []string{"aaa"})
	b := model.NewTextBox(20, 0, []string{"bbb"})
	doc.AddShape(a)
	doc.AddShape(b)

	tt := NewTextTool()
	tt.HandleMouse(MouseEvent{Type: MousePress, X: 1, Y: 1, Button: 0}, doc)
	if id := tt.State().ShapeID; id != a.ID {
		t.Fatalf("editing %s, want %s", id, a.ID)
	}
	tt.HandleMouse(MouseEvent{Type: MousePress, X: 21, Y: 1, Button: 0}, doc)
	if id := tt.State().ShapeID; id != b.ID {
		t.Fatalf("editing %s after second click, want %s", id, b.ID)
	}
	if len(doc.Shapes) != 2 {
		t.Errorf("shapes = %d, want 2", len(doc.Shapes))
	}
}

func TestTextToolIgnoresMouseMoveAndRightClick(t *testing.T) {
	doc := newDoc()
	tt := NewTextTool()

	tt.HandleMouse(MouseEvent{Type: MouseMove, X: 3, Y: 3, Button: 0}, doc)
	tt.HandleMouse(MouseEvent{Type: MousePress, X: 3, Y: 3, Button: 2}, doc)
	if tt.Editing() {
		t.Error("motion or right click started editing")
	}
	if len(doc.Shapes) != 0 {
		t.Errorf("shapes = %d, want 0", len(doc.Shapes))
	}
}

func TestTextToolKeysIgnoredWhenNotEditing(t *testing.T) {
	doc := newDoc()
	tt := NewTextTool()
	if tt.HandleKey("a", doc) != nil {
		t.Error("HandleKey returned a tool while idle")
	}
	if len(doc.Shapes) != 0 {
		t.Errorf("typing without clicking created shapes: %d", len(doc.Shapes))
	}
}

func TestTextToolToolSwitchKeysDoNotLeakIntoText(t *testing.T) {
	doc := newDoc()
	tt := NewTextTool()
	tt.HandleMouse(MouseEvent{Type: MousePress, X: 0, Y: 0, Button: 0}, doc)

	// "v" and "r" are other tools' shortcuts but must be typed as text.
	typeText(tt, doc, "rv")
	if got := tt.Shape(doc).Content[0]; got != "rv" {
		t.Errorf("content = %q, want rv", got)
	}
}

func TestTextToolCycleAlignment(t *testing.T) {
	doc := newDoc()
	tt := NewTextTool()
	tt.HandleMouse(MouseEvent{Type: MousePress, X: 0, Y: 0, Button: 0}, doc)

	// A fresh text box defaults to centered, so the cycle starts from there.
	if got := tt.CycleAlignment(doc); got != model.AlignRight {
		t.Errorf("first cycle = %v, want right", got)
	}
	if got := tt.CycleAlignment(doc); got != model.AlignLeft {
		t.Errorf("second cycle = %v, want left", got)
	}
	if got := tt.CycleAlignment(doc); got != model.AlignCenter {
		t.Errorf("third cycle = %v, want center (wrap around)", got)
	}
	if got := tt.Shape(doc).TextAlign; got != model.AlignCenter {
		t.Errorf("shape align = %v", got)
	}
}

func TestTextToolSetAlignment(t *testing.T) {
	doc := newDoc()
	tt := NewTextTool()
	tt.HandleMouse(MouseEvent{Type: MousePress, X: 0, Y: 0, Button: 0}, doc)

	tt.SetAlignment(doc, model.AlignRight)
	if got := tt.Shape(doc).TextAlign; got != model.AlignRight {
		t.Errorf("align = %v, want right", got)
	}

	tt.HandleKey("esc", doc)
	tt.SetAlignment(doc, model.AlignCenter) // no shape being edited: no panic
}

func TestTextToolDeactivateStopsEditing(t *testing.T) {
	doc := newDoc()
	tt := NewTextTool()
	tt.HandleMouse(MouseEvent{Type: MousePress, X: 0, Y: 0, Button: 0}, doc)
	id := tt.State().ShapeID

	tt.Deactivate(doc)
	if tt.Editing() {
		t.Error("Deactivate left the tool editing")
	}
	typeText(tt, doc, "ignored")
	if s := tt.Shape(doc); s != nil {
		t.Errorf("Shape() returned non-nil after Deactivate")
	}
	if s := doc.GetShape(id); s.Content[0] != "" {
		t.Errorf("keys were accepted after Deactivate: %q", s.Content[0])
	}
}

func TestTextToolUnicode(t *testing.T) {
	doc := newDoc()
	tt := NewTextTool()
	tt.HandleMouse(MouseEvent{Type: MousePress, X: 0, Y: 0, Button: 0}, doc)

	typeText(tt, doc, "héllo→wörld")
	s := tt.Shape(doc)
	if got := s.Content[0]; got != "héllo→wörld" {
		t.Errorf("content = %q", got)
	}
	if w := s.TextWidth(); w != 11 {
		t.Errorf("TextWidth() = %d, want 11", w)
	}
	if s.Width != 13 {
		t.Errorf("Width = %d, want 13", s.Width)
	}

	// Backspace removes a whole rune, not a byte.
	tt.HandleKey("backspace", doc)
	if got := tt.Shape(doc).Content[0]; got != "héllo→wörl" {
		t.Errorf("after backspace = %q", got)
	}
}

func TestTextToolMultiLineInsert(t *testing.T) {
	doc := newDoc()
	tt := NewTextTool()
	tt.HandleMouse(MouseEvent{Type: MousePress, X: 0, Y: 0, Button: 0}, doc)

	typeText(tt, doc, "a\nb")
	s := tt.Shape(doc)
	if len(s.Content) != 2 || s.Content[0] != "a" || s.Content[1] != "b" {
		t.Errorf("content = %q, want [a b]", s.Content)
	}
	if got := tt.Cursor(); got.Line != 1 || got.Col != 1 {
		t.Errorf("cursor = %+v, want (1,1)", got)
	}
}

func TestTopShapeAtPrefersHigherZIndex(t *testing.T) {
	doc := newDoc()
	low := model.NewTextBox(0, 0, []string{"low"})
	low.ZIndex = 1
	high := model.NewTextBox(0, 0, []string{"high"})
	high.ZIndex = 5
	doc.AddShape(low)
	doc.AddShape(high)

	if got := topShapeAt(doc, 1, 1); got == nil || got.ID != high.ID {
		t.Errorf("topShapeAt = %v, want the higher Z-index shape", got)
	}

	hidden := model.NewTextBox(30, 0, []string{"hidden"})
	hidden.Hidden = true
	doc.AddShape(hidden)
	if got := topShapeAt(doc, 31, 1); got != nil {
		t.Errorf("topShapeAt found hidden shape %v", got.ID)
	}

	if got := topShapeAt(doc, 100, 100); got != nil {
		t.Errorf("topShapeAt outside all shapes = %v, want nil", got)
	}
}

func TestPrintable(t *testing.T) {
	printable := []string{"a", "Z", " ", "~", "é", "→"}
	for _, k := range printable {
		if !isPrintableKey(k) {
			t.Errorf("printable(%q) = false", k)
		}
	}
	notPrintable := []string{"", "esc", "enter", "ctrl+c", "up", "\x00"}
	for _, k := range notPrintable {
		if isPrintableKey(k) {
			t.Errorf("printable(%q) = true", k)
		}
	}
}
