package main

import (
	"fmt"
	"os"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/juan/tdraw/internal/mermaid"
	"github.com/juan/tdraw/internal/model"
)

// mermaidImportGap is the empty space left between the drawing already on the
// canvas and an imported diagram.
const mermaidImportGap = 4

// handleMermaidKey processes keys while the Import Mermaid dialog is open.
// Printable keys type at the caret, the arrow keys move it through the source,
// ctrl+j starts a new line (a pasted multi-line diagram needs more than the
// Enter that confirms), backspace and delete cut, Enter imports, and Escape
// cancels.
//
// Every key is consumed here: while the dialog is up 'i', 'q' and 'm' are text
// to type, not shortcuts to run.
func (m *appModel) handleMermaidKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	key := msg.String()
	switch key {
	case "ctrl+c":
		m.closeMermaidDialog()
		m.quitting = true
		return m, tea.Quit
	case "escape", "esc":
		m.closeMermaidDialog()
		m.err = "Import cancelled"
		return m, nil
	case "enter":
		m.confirmImportMermaid()
		return m, nil
	case "ctrl+j", "shift+enter", "alt+enter":
		// A line break inside the source. Terminals report ctrl+j as a bare
		// newline and the modified Enters as themselves; all three mean "next
		// line" here.
		m.mermaidSplitLine()
		return m, nil
	case "backspace", "ctrl+h":
		m.mermaidBackspace()
		return m, nil
	case "delete", "ctrl+d":
		m.mermaidDeleteForward()
		return m, nil
	case "left", "ctrl+b":
		m.mermaidMoveLeft()
		return m, nil
	case "right", "ctrl+f":
		m.mermaidMoveRight()
		return m, nil
	case "up", "ctrl+p":
		m.mermaidMoveVertical(-1)
		return m, nil
	case "down", "ctrl+n":
		m.mermaidMoveVertical(1)
		return m, nil
	case "home", "ctrl+a":
		m.mermaidCursorCol = 0
		return m, nil
	case "end":
		m.mermaidCursorCol = len(m.mermaidLine(m.mermaidCursorLine))
		return m, nil
	default:
		// A key carrying text is inserted at the caret. A paste that arrives as
		// one message with embedded newlines becomes several source lines.
		if r := typedRunes(msg); len(r) > 0 {
			m.mermaidInsert(string(r))
		}
		return m, nil
	}
}

// closeMermaidDialog dismisses the import dialog and forgets its source.
func (m *appModel) closeMermaidDialog() {
	m.mermaidLines = nil
	m.mermaidCursorLine = 0
	m.mermaidCursorCol = 0
	m.importingMermaid = false
}

// mermaidLine returns source line i as runes, or nil when i is out of range.
func (m *appModel) mermaidLine(i int) []rune {
	if i < 0 || i >= len(m.mermaidLines) {
		return nil
	}
	return []rune(m.mermaidLines[i])
}

// mermaidClampCaret keeps the caret inside the source: on an existing line, at a
// column that line can hold.
func (m *appModel) mermaidClampCaret() {
	if len(m.mermaidLines) == 0 {
		m.mermaidLines = []string{""}
	}
	m.mermaidCursorLine = clampCaret(m.mermaidCursorLine, len(m.mermaidLines)-1)
	m.mermaidCursorCol = clampCaret(m.mermaidCursorCol, len(m.mermaidLine(m.mermaidCursorLine)))
}

// mermaidMoveLeft steps the caret one character left, moving onto the end of the
// previous line when it sits at the start of one.
func (m *appModel) mermaidMoveLeft() {
	m.mermaidClampCaret()
	if m.mermaidCursorCol > 0 {
		m.mermaidCursorCol--
		return
	}
	if m.mermaidCursorLine > 0 {
		m.mermaidCursorLine--
		m.mermaidCursorCol = len(m.mermaidLine(m.mermaidCursorLine))
	}
}

// mermaidMoveRight steps the caret one character right, moving onto the start of
// the next line when it sits at the end of one.
func (m *appModel) mermaidMoveRight() {
	m.mermaidClampCaret()
	if m.mermaidCursorCol < len(m.mermaidLine(m.mermaidCursorLine)) {
		m.mermaidCursorCol++
		return
	}
	if m.mermaidCursorLine < len(m.mermaidLines)-1 {
		m.mermaidCursorLine++
		m.mermaidCursorCol = 0
	}
}

// mermaidMoveVertical moves the caret to another source line, keeping its column
// where that line is long enough to hold it.
func (m *appModel) mermaidMoveVertical(delta int) {
	m.mermaidClampCaret()
	next := m.mermaidCursorLine + delta
	if next < 0 || next >= len(m.mermaidLines) {
		return
	}
	m.mermaidCursorLine = next
	m.mermaidClampCaret()
}

// mermaidInsert types text at the caret, starting as many new lines as the text
// contains line breaks.
func (m *appModel) mermaidInsert(text string) {
	lines := strings.Split(text, "\n")
	for i, l := range lines {
		l = strings.ReplaceAll(l, "\r", "")
		if i > 0 {
			m.mermaidSplitLine()
		}
		m.mermaidInsertAt(l)
	}
}

// mermaidInsertAt splices text into the current source line at the caret and
// leaves the caret after what it inserted.
func (m *appModel) mermaidInsertAt(text string) {
	m.mermaidClampCaret()
	r := m.mermaidLine(m.mermaidCursorLine)
	at := m.mermaidCursorCol
	ins := []rune(text)
	merged := make([]rune, 0, len(r)+len(ins))
	merged = append(merged, r[:at]...)
	merged = append(merged, ins...)
	merged = append(merged, r[at:]...)
	m.mermaidLines[m.mermaidCursorLine] = string(merged)
	m.mermaidCursorCol = at + len(ins)
}

// mermaidSplitLine breaks the current source line at the caret and starts a new
// one below it, with the caret at the start of the new line.
func (m *appModel) mermaidSplitLine() {
	m.mermaidClampCaret()
	r := m.mermaidLine(m.mermaidCursorLine)
	at := m.mermaidCursorCol
	m.mermaidLines[m.mermaidCursorLine] = string(r[:at])
	rest := append([]string{string(r[at:])}, m.mermaidLines[m.mermaidCursorLine+1:]...)
	m.mermaidLines = append(m.mermaidLines[:m.mermaidCursorLine+1], rest...)
	m.mermaidCursorLine++
	m.mermaidCursorCol = 0
}

// mermaidBackspace deletes the character before the caret, joining two source
// lines when the caret sits at the start of one.
func (m *appModel) mermaidBackspace() {
	m.mermaidClampCaret()
	if m.mermaidCursorCol > 0 {
		r := m.mermaidLine(m.mermaidCursorLine)
		at := m.mermaidCursorCol
		m.mermaidLines[m.mermaidCursorLine] = string(append(r[:at-1], r[at:]...))
		m.mermaidCursorCol = at - 1
		return
	}
	if m.mermaidCursorLine > 0 {
		// Dropping the line the caret opens joins it to the one above it.
		prev := m.mermaidLine(m.mermaidCursorLine - 1)
		cur := m.mermaidLine(m.mermaidCursorLine)
		joined := make([]rune, 0, len(prev)+len(cur))
		joined = append(joined, prev...)
		joined = append(joined, cur...)
		m.mermaidCursorLine--
		m.mermaidCursorCol = len(prev)
		m.mermaidLines[m.mermaidCursorLine] = string(joined)
		m.mermaidLines = append(m.mermaidLines[:m.mermaidCursorLine+1], m.mermaidLines[m.mermaidCursorLine+2:]...)
	}
}

// mermaidDeleteForward removes the character under the caret, joining the next
// line when the caret sits at the end of one.
func (m *appModel) mermaidDeleteForward() {
	m.mermaidClampCaret()
	r := m.mermaidLine(m.mermaidCursorLine)
	if m.mermaidCursorCol < len(r) {
		m.mermaidLines[m.mermaidCursorLine] = string(append(r[:m.mermaidCursorCol], r[m.mermaidCursorCol+1:]...))
		return
	}
	if m.mermaidCursorLine < len(m.mermaidLines)-1 {
		next := m.mermaidLine(m.mermaidCursorLine + 1)
		joined := make([]rune, 0, len(r)+len(next))
		joined = append(joined, r...)
		joined = append(joined, next...)
		m.mermaidLines[m.mermaidCursorLine] = string(joined)
		m.mermaidLines = append(m.mermaidLines[:m.mermaidCursorLine+1], m.mermaidLines[m.mermaidCursorLine+2:]...)
	}
}

// confirmImportMermaid imports the source in the dialog and closes it.
//
// A single line naming a readable file is read as a path, so a diagram too
// large to paste can be imported from disk; anything else is mermaid source.
// A parse error leaves the dialog open with the error in the status line and
// in the dialog itself, so the source can be corrected and retried.
func (m *appModel) confirmImportMermaid() {
	joined := strings.Join(m.mermaidLines, "\n")
	source, origin := joined, "pasted text"
	if trimmed := strings.TrimSpace(joined); trimmed != "" && !strings.Contains(trimmed, "\n") {
		if data, err := os.ReadFile(trimmed); err == nil {
			source, origin = string(data), trimmed
		}
	}
	if strings.TrimSpace(source) == "" {
		m.err = "Import: nothing to import"
		return
	}

	imported, err := mermaid.Parse(source)
	if err != nil {
		m.err = fmt.Sprintf("Import failed: %v", err)
		return
	}
	if len(imported.Shapes) == 0 {
		m.err = "Import: the diagram has no shapes"
		return
	}

	m.beginTransaction()
	shapes, connectors := m.mergeImported(imported)
	m.commitTransaction()

	m.closeMermaidDialog()
	// The imported diagram is placed beside the existing drawing, so make sure
	// the canvas is large enough to scroll to all of it.
	m.cv.EnsureSize()
	// Hand the diagram to the select tool: it can be moved or resized right
	// away, exactly as a freshly drawn shape is.
	m.tm.SetActive(m.sel.Key(), m.doc)
	m.err = fmt.Sprintf("Imported %d shapes, %d connectors from %s", shapes, connectors, origin)
}

// mergeImported appends an imported diagram to the document, translated so it
// does not cover the drawing already there, and returns what was added.
func (m *appModel) mergeImported(imported *model.Document) (shapes, connectors int) {
	dx, dy := m.mermaidOrigin(imported)
	addedIDs := make(map[string]bool, len(imported.Shapes))
	for i := range imported.Shapes {
		s := imported.Shapes[i].Clone()
		s.X += dx
		s.Y += dy
		addedIDs[s.ID] = true
		m.doc.AddShape(s)
		shapes++
	}
	for i := range imported.Connectors {
		c := imported.Connectors[i].Clone()
		// A connector whose endpoint did not make it over is dropped rather
		// than added dangling.
		if !addedIDs[c.FromShape] || !addedIDs[c.ToShape] {
			continue
		}
		for j := range c.Waypoints {
			c.Waypoints[j].X += dx
			c.Waypoints[j].Y += dy
		}
		m.doc.AddConnector(c)
		connectors++
	}
	return shapes, connectors
}

// mermaidOrigin returns where an imported diagram is placed so it does not
// cover the drawing already on the canvas: to the right of existing content
// when the document is wide enough for it, below it otherwise. An empty
// document gets the diagram where the parser laid it out.
func (m *appModel) mermaidOrigin(imported *model.Document) (dx, dy int) {
	existingMaxX, existingMaxY := -1, -1
	for i := range m.doc.Shapes {
		s := &m.doc.Shapes[i]
		if v := s.X + s.Width; v > existingMaxX {
			existingMaxX = v
		}
		if v := s.Y + s.Height; v > existingMaxY {
			existingMaxY = v
		}
	}
	if existingMaxX < 0 && existingMaxY < 0 {
		return 0, 0
	}

	// The imported diagram is translated as a whole, so only its own extent
	// matters for deciding whether it fits beside the existing drawing.
	importedMaxX := 0
	for i := range imported.Shapes {
		if v := imported.Shapes[i].X + imported.Shapes[i].Width; v > importedMaxX {
			importedMaxX = v
		}
	}
	if side := existingMaxX + mermaidImportGap; side+importedMaxX <= m.doc.Width {
		return side, 0
	}
	below := existingMaxY + mermaidImportGap
	if below < 0 {
		below = 0
	}
	return 0, below
}
