package main

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/juan/tdraw/internal/figlet"
	"github.com/juan/tdraw/internal/model"
)

// The object inspector is a Monodraw-style modal for the selected shape: it
// edits the shape's fill character, border style, colours, shadow and text
// alignment, manages how many connection points each side carries (renumbering
// the connectors that referenced removed points), and — for FIGlet banners —
// picks the banner font and regenerates the art.
//
// It opens with "s" while the select tool holds a selection, applies every
// edit live (each keypress is one undo step, like the select tool's own
// key-driven actions), and closes with Esc.

// inspectorState is the open object inspector: which shape it edits and which
// property row the cursor sits on.
type inspectorState struct {
	shapeID string
	row     int
}

// inspectorFillChars is the fill-character cycle: light to dense, wrapping at
// both ends. Space clears the fill.
var inspectorFillChars = []rune{' ', '.', ':', '-', '=', '+', '*', '#', '%', '@', '░', '▒', '▓', '█'}

// inspectorColors is the foreground/background colour cycle: the empty string
// is the terminal default; the rest are ANSI 256 indices.
var inspectorColors = []string{"", "196", "208", "226", "76", "45", "205", "141", "244"}

// inspectorFontChrome is the number of modal rows drawn around the font
// list: the two borders, the title and separator rows, the ten property rows
// and the connection-point group header, the font group header, the "more
// fonts" hints above and below the visible page, and the key-hint footer.
const inspectorFontChrome = 19

// inspectorFontPage returns how many figlet font rows the inspector draws at
// a time when its modal sits on a canvas of the given height. The font list
// carries every installed figlet font — hundreds on a machine with the
// homebrew figlet package — far more than the modal can draw, so the list is
// windowed to the page containing the cursor (which follows it, so no
// separate scroll state is needed) and the page grows with the terminal up
// to a cap. PageUp/PageDown step the cursor by the same amount, so one page
// press always moves exactly one screenful of fonts.
func inspectorFontPage(canvasH int) int {
	page := canvasH - inspectorFontChrome
	if page < 3 {
		page = 3
	}
	if page > 20 {
		page = 20
	}
	return page
}

// inspectorBorderOrder is the border-style cycle used by the inspector, in the
// order the border keys step through it.
var inspectorBorderOrder = []model.BorderStyle{
	model.BorderNone,
	model.BorderSingle,
	model.BorderDouble,
	model.BorderRounded,
	model.BorderASCII,
	model.BorderHeavy,
}

// inspectorRowKind identifies one property row of the inspector.
type inspectorRowKind int

const (
	inspRowFill inspectorRowKind = iota
	inspRowBorder
	inspRowFG
	inspRowBG
	inspRowShadow
	inspRowAlign
	inspRowPoints // the four per-side connection-point counts
	inspRowFont   // one row per available FIGlet font (banners only)
)

// inspectorRow is one editable line of the inspector.
type inspectorRow struct {
	kind  inspectorRowKind
	side  model.Side // inspRowPoints: which side the count edits
	font  *figlet.Font
	label string
	value string
}

// openInspector opens the object inspector for the shape with the given ID.
func (m *appModel) openInspector(id string) {
	m.insp = &inspectorState{shapeID: id}
	m.err = ""
}

// closeInspector dismisses the inspector. Edits already applied stay applied;
// every change was committed to the undo history when it was made.
func (m *appModel) closeInspector() {
	m.insp = nil
}

// inspectorShape returns the shape the inspector edits, or nil when it is
// closed or its shape no longer exists.
func (m *appModel) inspectorShape() *model.Shape {
	if m.insp == nil {
		return nil
	}
	return m.doc.GetShape(m.insp.shapeID)
}

// inspectorRows builds the inspector's row list for a shape: the six property
// rows, the four per-side connection-point rows, and — when the shape is a
// FIGlet banner — one row per available font.
func (m *appModel) inspectorRows(s *model.Shape) []inspectorRow {
	rows := []inspectorRow{
		{kind: inspRowFill, label: "fill", value: fmt.Sprintf("%q", string(s.FillChar))},
		{kind: inspRowBorder, label: "border", value: s.BorderStyle.String()},
		{kind: inspRowFG, label: "fg colour", value: colorLabel(s.FGColor)},
		{kind: inspRowBG, label: "bg colour", value: colorLabel(s.BGColor)},
		{kind: inspRowShadow, label: "shadow", value: onOff(s.Shadow)},
		{kind: inspRowAlign, label: "align", value: s.TextAlign.String()},
	}
	for _, side := range []model.Side{model.SideTop, model.SideRight, model.SideBottom, model.SideLeft} {
		rows = append(rows, inspectorRow{
			kind:  inspRowPoints,
			side:  side,
			label: side.String(),
			value: fmt.Sprintf("%d", s.SidePointCount(side)),
		})
	}
	if s.Source != "" {
		for _, f := range figlet.AvailableFonts() {
			rows = append(rows, inspectorRow{
				kind:  inspRowFont,
				font:  f,
				label: "font " + f.Name,
				value: onOff(f.Name == m.figlet.FontName()),
			})
		}
	}
	return rows
}

// colorLabel renders an ANSI colour index for the inspector, marking the empty
// string as the terminal default.
func colorLabel(idx string) string {
	if idx == "" {
		return "default"
	}
	return idx
}

// onOff renders a boolean as on/off.
func onOff(b bool) string {
	if b {
		return "on"
	}
	return "off"
}

// handleInspectorKey processes keys while the object inspector is open. It is
// modal: every key belongs to it. Up/Down (and Tab) move the cursor,
// PageUp/PageDown move it a page of font rows at a time, Left/Right adjust the
// row under it, Enter applies the font under it, and Esc closes. Undo and redo
// pass through to the history so the inspector's own edits can be walked back
// without closing it.
func (m *appModel) handleInspectorKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	key := msg.String()
	switch key {
	case "ctrl+z":
		m.closeInspector()
		if m.history.Undo(m.doc) {
			m.err = "Undo"
		} else {
			m.err = "Nothing to undo"
		}
		return m, nil
	case "ctrl+y":
		m.closeInspector()
		if m.history.Redo(m.doc) {
			m.err = "Redo"
		} else {
			m.err = "Nothing to redo"
		}
		return m, nil
	}

	s := m.inspectorShape()
	if s == nil {
		// The edited shape went away (undo, delete): close quietly.
		m.closeInspector()
		m.err = ""
		return m, nil
	}
	rows := m.inspectorRows(s)

	switch key {
	case "esc", "escape", "s":
		m.closeInspector()
		m.err = ""
		return m, nil
	case "up":
		if m.insp.row > 0 {
			m.insp.row--
		}
		return m, nil
	case "down", "tab":
		if m.insp.row < len(rows)-1 {
			m.insp.row++
		}
		return m, nil
	case "shift+tab":
		if m.insp.row > 0 {
			m.insp.row--
		}
		return m, nil
	case "pgdown":
		_, canvasH := m.canvasSize()
		m.insp.row = min(m.insp.row+inspectorFontPage(canvasH), len(rows)-1)
		return m, nil
	case "pgup":
		_, canvasH := m.canvasSize()
		m.insp.row = max(m.insp.row-inspectorFontPage(canvasH), 0)
		return m, nil
	case "left":
		m.inspectorAdjust(rows[m.insp.row], -1)
		return m, nil
	case "right":
		m.inspectorAdjust(rows[m.insp.row], 1)
		return m, nil
	case "enter":
		if r := rows[m.insp.row]; r.kind == inspRowFont {
			m.applyFigletFont(s, r.font)
		}
		return m, nil
	}
	return m, nil
}

// inspectorAdjust applies dir (+1/-1) to the property row r, as one undo step,
// and reports what changed on the status line.
func (m *appModel) inspectorAdjust(r inspectorRow, dir int) {
	s := m.inspectorShape()
	if s == nil {
		return
	}
	m.beginTransaction()
	defer m.commitTransaction()

	switch r.kind {
	case inspRowFill:
		i := cycleIndexRune(s.FillChar, inspectorFillChars, dir)
		s.FillChar = inspectorFillChars[i]
		m.err = fmt.Sprintf("fill: %s", string(s.FillChar))
	case inspRowBorder:
		s.BorderStyle = nextInspectorBorder(s.BorderStyle)
		m.err = fmt.Sprintf("border: %s", s.BorderStyle)
	case inspRowFG, inspRowBG:
		cur := &s.FGColor
		if r.kind == inspRowBG {
			cur = &s.BGColor
		}
		i := cycleIndexString(*cur, inspectorColors, dir)
		*cur = inspectorColors[i]
		name := "fg"
		if r.kind == inspRowBG {
			name = "bg"
		}
		m.err = fmt.Sprintf("%s colour: %s", name, colorLabel(*cur))
	case inspRowShadow:
		s.Shadow = !s.Shadow
		m.err = fmt.Sprintf("shadow: %s", onOff(s.Shadow))
	case inspRowAlign:
		s.TextAlign = nextAlign(s.TextAlign, dir)
		m.err = fmt.Sprintf("align: %s", s.TextAlign)
	case inspRowPoints:
		n := s.SidePointCount(r.side) + dir
		if n < 0 {
			n = 0
		}
		removed := m.doc.ReshapeConnections(s.ID, r.side, n)
		m.err = fmt.Sprintf("%s: %d connection points", r.side, s.SidePointCount(r.side))
		if removed > 0 {
			m.err += fmt.Sprintf(" (%d connector%s dropped)", removed, plural(removed))
		}
	case inspRowFont:
		m.applyFigletFont(s, r.font)
	}
	m.doc.Dirty = true
}

// applyFigletFont regenerates the banner shape's content in the given font and
// resizes the shape to fit, as one undo step. The shape keeps its position,
// colour and source text.
func (m *appModel) applyFigletFont(s *model.Shape, font *figlet.Font) {
	if s == nil || s.Source == "" || font == nil {
		return
	}
	m.beginTransaction()
	defer m.commitTransaction()

	m.figlet.SetFont(font.Name)
	lines := strings.Split(figlet.Render(s.Source, font), "\n")
	s.SetContent(lines)
	// Resize to the banner: the widest row sets the width, the row count the
	// height. A banner is left-aligned art, never centred.
	w := 1
	for _, l := range lines {
		if lw := lipgloss.Width(l); lw > w {
			w = lw
		}
	}
	s.Width = w
	s.Height = len(lines)
	s.TextAlign = model.AlignLeft
	m.err = fmt.Sprintf("figlet font: %s", font.Name)
}

// nextInspectorBorder steps a border style through the inspector's cycle.
func nextInspectorBorder(cur model.BorderStyle) model.BorderStyle {
	for i, b := range inspectorBorderOrder {
		if b == cur {
			return inspectorBorderOrder[(i+1)%len(inspectorBorderOrder)]
		}
	}
	return inspectorBorderOrder[0]
}

// nextAlign steps a text alignment one position in the given direction.
func nextAlign(cur model.TextAlign, dir int) model.TextAlign {
	vals := model.TextAlignValues
	for i, a := range vals {
		if a == cur {
			n := (i + dir) % len(vals)
			if n < 0 {
				n += len(vals)
			}
			return vals[n]
		}
	}
	return vals[0]
}

// cycleIndexRune returns the position dir steps to from cur in a rune cycle.
func cycleIndexRune(cur rune, cycle []rune, dir int) int {
	for i, r := range cycle {
		if r == cur {
			n := (i + dir) % len(cycle)
			if n < 0 {
				n += len(cycle)
			}
			return n
		}
	}
	if dir < 0 {
		return len(cycle) - 1
	}
	return 0
}

// cycleIndexString returns the position dir steps to from cur in a string
// cycle.
func cycleIndexString(cur string, cycle []string, dir int) int {
	for i, v := range cycle {
		if v == cur {
			n := (i + dir) % len(cycle)
			if n < 0 {
				n += len(cycle)
			}
			return n
		}
	}
	if dir < 0 {
		return len(cycle) - 1
	}
	return 0
}

// plural returns "s" for counts other than one.
func plural(n int) string {
	if n == 1 {
		return ""
	}
	return "s"
}

// inspectorBlock renders the open inspector as a modal block, or "" when it is
// closed. It is composited over the canvas like the other dialogs.
func (m *appModel) inspectorBlock() string {
	s := m.inspectorShape()
	if s == nil {
		return ""
	}
	rows := m.inspectorRows(s)
	row := m.insp.row
	if row >= len(rows) {
		row = len(rows) - 1
	}

	// inspRow lays out one property row: a cursor marker (only on the row the
	// cursor sits on), the label padded to a fixed column so every value
	// starts on the same column, then the value. The cursor row is drawn in
	// the accent colour instead.
	inspRow := func(cursor bool, label, value string) string {
		marker := "  "
		if cursor {
			marker = "▸ "
		}
		line := " " + marker + fmt.Sprintf("%-16s", label) + value
		if cursor {
			line = modalCursorSty.Render(line)
		} else {
			line = modalBodySty.Render(line)
		}
		return padModalRight(line, modalInnerWidth)
	}

	// The font list can run to hundreds of rows (every installed figlet
	// font), so only one page of it is drawn: the page containing the cursor,
	// with hint rows counting the fonts hidden above and below. The property
	// rows above the list are always drawn.
	fontStart, fontEnd := -1, len(rows)
	for i, r := range rows {
		if r.kind == inspRowFont {
			fontStart = i
			break
		}
	}
	fontFirst, fontLast, page := 0, 0, 0
	if fontStart >= 0 {
		_, canvasH := m.canvasSize()
		page = inspectorFontPage(canvasH)
		fontFirst = fontStart
		if row >= fontStart {
			fontFirst = min(row-page+1, fontEnd-page)
		}
		fontFirst = max(fontFirst, fontStart)
		fontLast = min(fontFirst+page, fontEnd)
	}

	title := fmt.Sprintf(" Inspector — %s shape %dx%d at (%d,%d) ",
		s.Type, s.Width, s.Height, s.X, s.Y)

	lines := []string{modalTitleSty.Render(padModalRight(" "+title, modalInnerWidth))}
	lines = append(lines, modalHintSty.Render(padModalRight(
		" "+strings.Repeat("─", modalInnerWidth-1), modalInnerWidth)))

	for i, r := range rows {
		if r.kind == inspRowFont && (i < fontFirst || i >= fontLast) {
			continue // windowed out of the visible page of the font list
		}
		cursor := i == row
		label := r.label
		value := r.value
		if r.kind == inspRowPoints {
			// A group header introduces the four per-side count rows.
			if i == 6 {
				lines = append(lines, modalHintSty.Render(padModalRight(
					"  connection points (connector tool attaches here)", modalInnerWidth)))
			}
			label = "  " + label
		}
		if r.kind == inspRowFont {
			// A group header introduces the font list, saying which slice of
			// it is on screen; only the current font carries a marker.
			if i == fontFirst {
				if fontFirst > fontStart {
					lines = append(lines, modalHintSty.Render(padModalRight(
						fmt.Sprintf("  ↑ %d more font%s", fontFirst-fontStart, plural(fontFirst-fontStart)),
						modalInnerWidth)))
				}
				header := "  figlet font (enter regenerates the banner)"
				if fontEnd-fontStart > page {
					header = fmt.Sprintf("  figlet fonts %d–%d of %d (enter regenerates)",
						i-fontStart+1, fontLast-fontStart, fontEnd-fontStart)
				}
				lines = append(lines, modalHintSty.Render(padModalRight(header, modalInnerWidth)))
			}
			label = "  " + r.font.Name
			if r.value == "on" {
				value = "◀ current"
			} else {
				value = ""
			}
		}
		lines = append(lines, inspRow(cursor, label, value))
	}

	if fontStart >= 0 && fontLast < fontEnd {
		lines = append(lines, modalHintSty.Render(padModalRight(
			fmt.Sprintf("  ↓ %d more font%s (pgdn pages)", fontEnd-fontLast, plural(fontEnd-fontLast)),
			modalInnerWidth)))
	}

	lines = append(lines, modalHintSty.Render(padModalRight(
		" ↑↓ row · pgup/pgdn page · ←→ adjust · enter pick · esc close ", modalInnerWidth)))

	return modalStyle.Render(lipgloss.JoinVertical(lipgloss.Left, lines...))
}
