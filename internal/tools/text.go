package tools

import (
	"strings"
	"unicode/utf8"

	"github.com/juan/tdraw/internal/model"
)

// EditorState is the mutable text-editing state of a text tool. It records
// which shape is being edited and where the caret sits inside its content.
type EditorState struct {
	ShapeID string
	Cursor  model.TextCursor
	Editing bool
	// CreatedByTool is true when the text tool created the shape itself; an
	// empty shape left by a fresh text box is discarded on exit.
	CreatedByTool bool
	// StartedByTool is true when the text tool OPENED the editing session
	// itself — a click while it is the active tool, whether that click lands on
	// empty space (a new box) or on an existing shape (which is edited in
	// place). Ending such a session hands the shape to the select tool: the
	// click placed text, it did not put the app in a mode the user meant to
	// stay in. An edit reached the other way — double-clicking a shape while
	// the select tool is active — leaves it false, and that session keeps the
	// text tool active, as it always has.
	StartedByTool bool
}

// TextTool creates and edits text box shapes (FR-TEXT-01, FR-TEXT-04).
//
// Clicking a shape edits it in place; clicking empty space creates a new text
// box. While editing, keys are consumed by the editor rather than the tool
// manager, so tool-switch letters cannot be typed into the text.
type TextTool struct {
	state EditorState
}

// NewTextTool creates a text tool ready for use.
func NewTextTool() *TextTool {
	return &TextTool{}
}

// Name returns the display name of the tool.
func (t *TextTool) Name() string { return "Text" }

// Key returns the single-key shortcut for this tool.
func (t *TextTool) Key() string { return "t" }

// CursorShape returns the cursor character for this tool.
func (t *TextTool) CursorShape() rune { return 'I' }

// Activate is called when the tool becomes active.
func (t *TextTool) Activate(doc *model.Document) {}

// Deactivate is called when the tool is replaced by another. Any in-progress
// edit is committed as-is (the shape keeps whatever was typed).
func (t *TextTool) Deactivate(doc *model.Document) {
	t.state.Editing = false
}

// Editing reports whether the tool is currently capturing keys for text input.
// The application model uses this to route key events to the tool.
func (t *TextTool) Editing() bool { return t.state.Editing }

// State returns a copy of the editing state.
func (t *TextTool) State() EditorState { return t.state }

// Cursor returns the caret position, or the zero value when not editing.
func (t *TextTool) Cursor() model.TextCursor { return t.state.Cursor }

// Shape returns the shape being edited, or nil.
func (t *TextTool) Shape(doc *model.Document) *model.Shape {
	if !t.state.Editing {
		return nil
	}
	return doc.GetShape(t.state.ShapeID)
}

// HandleMouse starts editing an existing shape, or creates a new text box under
// the pointer. The tool stays active in both cases.
func (t *TextTool) HandleMouse(evt MouseEvent, doc *model.Document) Tool {
	if evt.Button != 0 {
		return nil
	}
	switch evt.Type {
	case MousePress:
	default:
		return nil
	}

	// A mouse event only ever reaches the ACTIVE tool, so a click that lands
	// here was made with the text tool active: the session it opens is the
	// tool's own gesture, and the app hands the shape over to select when it
	// ends — on an existing shape just as much as on a box it creates.
	if s := topShapeAt(doc, evt.X, evt.Y); s != nil {
		t.BeginInPlace(doc, s.ID)
		return nil
	}
	s := model.NewTextBox(evt.X, evt.Y, nil)
	doc.AddShape(s)
	t.beginShape(doc, s.ID, true, true)
	return nil
}

// beginShape marks shapeID as the edit target and parks the caret at its end,
// finishing any edit already in progress first. created marks a box the tool
// created itself, which an empty edit then discards; fromTool marks a session
// the tool opened with its own click, which ends with the hand-off to select
// (see EditorState.StartedByTool).
func (t *TextTool) beginShape(doc *model.Document, shapeID string, created, fromTool bool) {
	t.Stop(doc)
	t.state = EditorState{ShapeID: shapeID, CreatedByTool: created, StartedByTool: fromTool, Editing: true}
	t.placeCaretAtEnd(doc)
}

// HandleKey processes a key press. While not editing it does nothing (the tool
// waits for a click); while editing it mutates the shape's content.
func (t *TextTool) HandleKey(key string, doc *model.Document) Tool {
	if !t.state.Editing {
		return nil
	}
	switch key {
	case "esc", "escape":
		t.Stop(doc)
	case "enter", "shift+enter":
		t.newLine(doc)
	case "backspace", "ctrl+h":
		t.backspace(doc)
	case "delete", "ctrl+d":
		t.deleteForward(doc)
	case "left":
		t.moveLeft(doc)
	case "right":
		t.moveRight(doc)
	case "up":
		t.moveVertical(doc, -1)
	case "down":
		t.moveVertical(doc, 1)
	case "home", "ctrl+a":
		t.moveToLineStart()
	case "end", "ctrl+e":
		t.moveToLineEnd(doc)
	case "tab":
		t.insert(doc, "    ")
	case "ctrl+w":
		t.deleteWordBackward(doc)
	default:
		if isPrintableKey(key) {
			t.insert(doc, key)
		}
	}
	return nil
}

// Begin starts editing the shape with the given ID from OUTSIDE the text tool —
// double-clicking it while the select tool is active — placing the caret at its
// end. It reports whether the shape was found. Any shape can be edited: a shape
// with no content starts with a single empty line. The session belongs to the
// select tool's double-click, so ending it leaves the text tool active.
func (t *TextTool) Begin(doc *model.Document, shapeID string) bool {
	return t.beginExisting(doc, shapeID, false)
}

// BeginInPlace starts editing an existing shape from a click made with the text
// tool itself active. The edit is identical to Begin's, but the session is the
// tool's own gesture, so ending it hands the shape to the select tool (see
// EditorState.StartedByTool) instead of leaving the app in text mode.
func (t *TextTool) BeginInPlace(doc *model.Document, shapeID string) bool {
	return t.beginExisting(doc, shapeID, true)
}

// beginExisting starts editing an existing shape, placing the caret at its end.
// An edit already running on the same shape is kept as it is: re-clicking the
// shape being edited does not restart it. A click made with the text tool
// active still claims a running session on that shape as its own.
func (t *TextTool) beginExisting(doc *model.Document, shapeID string, fromTool bool) bool {
	s := doc.GetShape(shapeID)
	if s == nil {
		return false
	}
	if len(s.Content) == 0 {
		s.Content = []string{""}
	}
	if t.state.Editing && t.state.ShapeID == shapeID {
		if fromTool {
			t.state.StartedByTool = true
		}
		return true
	}
	t.beginShape(doc, shapeID, false, fromTool)
	return true
}

// BeginAt starts editing at (x, y): an existing shape there is edited, otherwise
// a new minimum-size text box is created and edited. It returns the shape ID,
// or "" when nothing could be edited.
func (t *TextTool) BeginAt(doc *model.Document, x, y int) string {
	if s := topShapeAt(doc, x, y); s != nil {
		t.BeginInPlace(doc, s.ID)
		return s.ID
	}
	s := model.NewTextBox(x, y, nil)
	doc.AddShape(s)
	t.beginShape(doc, s.ID, true, true)
	return s.ID
}

// Stop ends editing. A text box created by the tool that is still empty is
// removed, so a stray click does not leave debris on the canvas.
func (t *TextTool) Stop(doc *model.Document) {
	if !t.state.Editing {
		return
	}
	if t.state.CreatedByTool {
		if s := doc.GetShape(t.state.ShapeID); s != nil && s.IsEmpty() {
			doc.RemoveShape(s.ID)
		}
	}
	t.state = EditorState{}
}

// CycleAlignment rotates the edited shape's text alignment and reports the new
// value. It is a no-op when not editing.
func (t *TextTool) CycleAlignment(doc *model.Document) model.TextAlign {
	s := t.Shape(doc)
	if s == nil {
		return model.AlignLeft
	}
	s.TextAlign = model.NextAlign(s.TextAlign)
	doc.Dirty = true
	return s.TextAlign
}

// SetAlignment sets the edited shape's alignment explicitly.
func (t *TextTool) SetAlignment(doc *model.Document, a model.TextAlign) {
	if s := t.Shape(doc); s != nil {
		s.TextAlign = a
		doc.Dirty = true
	}
}

// insert appends text at the caret, splitting the insertion across lines when
// the text contains newlines.
func (t *TextTool) insert(doc *model.Document, text string) {
	s := t.Shape(doc)
	if s == nil {
		return
	}
	text = strings.ReplaceAll(text, "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	lines := strings.Split(strings.ReplaceAll(text, "\t", "    "), "\n")
	for i, part := range lines {
		if i > 0 {
			t.newLine(doc)
		}
		if part == "" {
			continue
		}
		t.insertAtCaret(s, part)
	}
	t.reflow(doc, s)
}

func (t *TextTool) insertAtCaret(s *model.Shape, text string) {
	line := clamp(t.state.Cursor.Line, 0, len(s.Content)-1)
	cur := s.Content[line]
	col := clamp(t.state.Cursor.Col, 0, utf8.RuneCountInString(cur))
	prefix, suffix := splitAtCol(cur, col)
	s.Content[line] = prefix + text + suffix
	t.state.Cursor = model.TextCursor{Line: line, Col: col + utf8.RuneCountInString(text)}
}

func (t *TextTool) newLine(doc *model.Document) {
	s := t.Shape(doc)
	if s == nil {
		return
	}
	line := clamp(t.state.Cursor.Line, 0, len(s.Content)-1)
	cur := s.Content[line]
	col := clamp(t.state.Cursor.Col, 0, utf8.RuneCountInString(cur))
	prefix, suffix := splitAtCol(cur, col)

	s.Content[line] = prefix
	newContent := make([]string, 0, len(s.Content)+1)
	newContent = append(newContent, s.Content[:line+1]...)
	newContent = append(newContent, suffix)
	newContent = append(newContent, s.Content[line+1:]...)
	s.Content = newContent

	t.state.Cursor = model.TextCursor{Line: line + 1, Col: 0}
	t.reflow(doc, s)
}

func (t *TextTool) backspace(doc *model.Document) {
	s := t.Shape(doc)
	if s == nil {
		return
	}
	line := clamp(t.state.Cursor.Line, 0, len(s.Content)-1)
	cur := s.Content[line]
	col := clamp(t.state.Cursor.Col, 0, utf8.RuneCountInString(cur))

	if col > 0 {
		// Drop the rune immediately before the caret.
		prefix, rest := splitAtCol(cur, col-1)
		_, after := splitAtCol(rest, 1)
		s.Content[line] = prefix + after
		t.state.Cursor = model.TextCursor{Line: line, Col: col - 1}
		t.reflow(doc, s)
		return
	}
	if line == 0 || len(s.Content) == 1 {
		if line == 0 {
			s.Content[0] = ""
			t.state.Cursor = model.TextCursor{Line: 0, Col: 0}
			t.reflow(doc, s)
		}
		return
	}
	// Join this line onto the end of the previous one. A fresh slice is used
	// because appending in place would overwrite the joined line first.
	prev := s.Content[line-1]
	col = utf8.RuneCountInString(prev)
	joined := make([]string, 0, len(s.Content)-1)
	joined = append(joined, s.Content[:line-1]...)
	joined = append(joined, prev+s.Content[line])
	joined = append(joined, s.Content[line+1:]...)
	s.Content = joined
	t.state.Cursor = model.TextCursor{Line: line - 1, Col: col}
	t.reflow(doc, s)
	// Removing a line shrinks the box: the extra row the newline added must go
	// away with it (FR-TEXT-04 keeps the box fitted to its content).
	s.ShrinkToFitText()
	doc.Dirty = true
}

func (t *TextTool) deleteForward(doc *model.Document) {
	s := t.Shape(doc)
	if s == nil {
		return
	}
	line := clamp(t.state.Cursor.Line, 0, len(s.Content)-1)
	cur := s.Content[line]
	col := clamp(t.state.Cursor.Col, 0, utf8.RuneCountInString(cur))

	if col < utf8.RuneCountInString(cur) {
		prefix, suffix := splitAtCol(cur, col)
		_, rest := splitAtCol(suffix, 1)
		s.Content[line] = prefix + rest
		t.reflow(doc, s)
		return
	}
	if line+1 >= len(s.Content) {
		return
	}
	s.Content[line] = cur + s.Content[line+1]
	s.Content = append(s.Content[:line+1], s.Content[line+2:]...)
	t.reflow(doc, s)
	// Joining lines shrinks the box, same as backspace at line start.
	s.ShrinkToFitText()
	doc.Dirty = true
}

func (t *TextTool) deleteWordBackward(doc *model.Document) {
	s := t.Shape(doc)
	if s == nil {
		return
	}
	line := clamp(t.state.Cursor.Line, 0, len(s.Content)-1)
	cur := s.Content[line]
	col := clamp(t.state.Cursor.Col, 0, utf8.RuneCountInString(cur))
	if col == 0 {
		// Nothing to the left on this line: leave line joining to backspace.
		return
	}
	runes := []rune(cur)
	i := col
	for i > 0 && runes[i-1] == ' ' {
		i--
	}
	for i > 0 && runes[i-1] != ' ' {
		i--
	}
	s.Content[line] = string(runes[:i]) + string(runes[col:])
	t.state.Cursor = model.TextCursor{Line: line, Col: i}
	t.reflow(doc, s)
}

func (t *TextTool) moveLeft(doc *model.Document) {
	s := t.Shape(doc)
	if s == nil {
		return
	}
	if t.state.Cursor.Col > 0 {
		t.state.Cursor.Col--
		return
	}
	if t.state.Cursor.Line > 0 {
		t.state.Cursor.Line--
		t.moveToLineEnd(doc)
	}
}

func (t *TextTool) moveRight(doc *model.Document) {
	s := t.Shape(doc)
	if s == nil {
		return
	}
	if t.state.Cursor.Col < utf8.RuneCountInString(s.Content[t.state.Cursor.Line]) {
		t.state.Cursor.Col++
		return
	}
	if t.state.Cursor.Line < len(s.Content)-1 {
		t.state.Cursor.Line++
		t.state.Cursor.Col = 0
	}
}

func (t *TextTool) moveVertical(doc *model.Document, delta int) {
	s := t.Shape(doc)
	if s == nil {
		return
	}
	line := clamp(t.state.Cursor.Line+delta, 0, len(s.Content)-1)
	col := t.state.Cursor.Col
	if col > utf8.RuneCountInString(s.Content[line]) {
		col = utf8.RuneCountInString(s.Content[line])
	}
	t.state.Cursor = model.TextCursor{Line: line, Col: col}
}

func (t *TextTool) moveToLineStart() { t.state.Cursor.Col = 0 }

func (t *TextTool) moveToLineEnd(doc *model.Document) {
	s := t.Shape(doc)
	if s == nil || t.state.Cursor.Line >= len(s.Content) {
		return
	}
	t.state.Cursor.Col = utf8.RuneCountInString(s.Content[t.state.Cursor.Line])
}

func (t *TextTool) placeCaretAtEnd(doc *model.Document) {
	s := t.Shape(doc)
	if s == nil || len(s.Content) == 0 {
		t.state.Cursor = model.TextCursor{}
		return
	}
	line := len(s.Content) - 1
	t.state.Cursor = model.TextCursor{Line: line, Col: utf8.RuneCountInString(s.Content[line])}
}

// reflow keeps the caret inside the content and grows the shape to fit what was
// typed (FR-TEXT-04).
func (t *TextTool) reflow(doc *model.Document, s *model.Shape) {
	if len(s.Content) == 0 {
		s.Content = []string{""}
	}
	t.state.Cursor.Line = clamp(t.state.Cursor.Line, 0, len(s.Content)-1)
	t.state.Cursor.Col = clamp(t.state.Cursor.Col, 0, utf8.RuneCountInString(s.Content[t.state.Cursor.Line]))
	s.GrowToFitText()
	doc.Dirty = true
}

func clamp(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// splitAtCol splits s at the given rune column.
func splitAtCol(s string, col int) (prefix, suffix string) {
	if col <= 0 {
		return "", s
	}
	n := 0
	for i := range s {
		if n == col {
			return s[:i], s[i:]
		}
		if s[i]&0xC0 != 0x80 { // only count rune starts, not continuations
			n++
		}
	}
	return s, ""
}

// isPrintableKey reports whether key is text that should be inserted verbatim
// rather than a named key such as "esc" or a control combination. A bare
// carriage return or newline counts as text: insert() splits it into lines.
func isPrintableKey(key string) bool {
	if key == "" {
		return false
	}
	r, size := utf8.DecodeRuneInString(key)
	if size != len(key) {
		return false
	}
	if r == '\n' || r == '\r' {
		return true
	}
	if r < 0x20 || r == 0x7f {
		return false
	}
	return r != utf8.RuneError
}

// topShapeAt returns the topmost visible shape containing the point, preferring
// higher ZIndex and, on ties, the most recently added shape.
func topShapeAt(doc *model.Document, x, y int) *model.Shape {
	var best *model.Shape
	for i := range doc.Shapes {
		s := &doc.Shapes[i]
		if s.Hidden || !s.ContainsPoint(x, y) {
			continue
		}
		if best == nil || s.ZIndex >= best.ZIndex {
			best = s
		}
	}
	return best
}
