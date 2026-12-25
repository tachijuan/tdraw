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
// Printable keys type into the source, ctrl+j starts a new line (a pasted
// multi-line diagram needs more than the Enter that confirms), backspace
// deletes, Enter imports, and Escape cancels.
//
// Every key is consumed here: while the dialog is up 'i', 'q' and 'm' are text
// to type, not shortcuts to run.
func (m *appModel) handleMermaidKey(key string) (tea.Model, tea.Cmd) {
	switch key {
	case "ctrl+c":
		m.mermaidLines = nil
		m.importingMermaid = false
		m.quitting = true
		return m, tea.Quit
	case "escape", "esc":
		m.mermaidLines = nil
		m.importingMermaid = false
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
	case "backspace":
		m.mermaidBackspace()
		return m, nil
	default:
		if r := []rune(key); len(r) > 0 && r[0] >= 0x20 {
			// A key carrying text is inserted as typed. A paste that arrives as
			// one message with embedded newlines becomes several source lines.
			m.mermaidInsert(string(r))
		}
		return m, nil
	}
}

// mermaidInsert types text at the end of the source, starting as many new
// lines as the text contains line breaks.
func (m *appModel) mermaidInsert(text string) {
	lines := strings.Split(text, "\n")
	for i, l := range lines {
		l = strings.ReplaceAll(l, "\r", "")
		if i == 0 {
			m.mermaidLines[len(m.mermaidLines)-1] += l
			continue
		}
		m.mermaidSplitLine()
		m.mermaidLines[len(m.mermaidLines)-1] += l
	}
}

// mermaidSplitLine breaks the current source line at the caret (the end) and
// starts a new one.
func (m *appModel) mermaidSplitLine() {
	last := m.mermaidLines[len(m.mermaidLines)-1]
	m.mermaidLines[len(m.mermaidLines)-1] = ""
	m.mermaidLines = append(m.mermaidLines, last)
}

// mermaidBackspace deletes the character before the caret, joining two source
// lines when the caret sits at the start of one.
func (m *appModel) mermaidBackspace() {
	last := len(m.mermaidLines) - 1
	r := []rune(m.mermaidLines[last])
	if len(r) > 0 {
		m.mermaidLines[last] = string(r[:len(r)-1])
		return
	}
	if last > 0 {
		// Dropping the empty line joins the two source lines again.
		m.mermaidLines = m.mermaidLines[:last]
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

	m.importingMermaid = false
	m.mermaidLines = nil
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
