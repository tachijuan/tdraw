package main

import (
	"fmt"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"github.com/juan/tdraw/internal/figlet"
	"github.com/juan/tdraw/internal/model"
	"github.com/juan/tdraw/internal/tools"
)

// The object inspector is a Monodraw-style modal for the selected object: for
// a shape it edits the fill character, border style, colours, shadow and text
// alignment, manages how many connection points each side carries (renumbering
// the connectors that referenced removed points), and — for FIGlet banners —
// picks the banner font and regenerates the art. For a connector it edits the
// line style, the arrow heads on each end, the router and the label, and
// deletes the line.
//
// It opens with "s" while the select tool holds a selection — a shape opens the
// shape panel, a selected connector the connector panel — applies every edit
// live (each keypress is one undo step, like the select tool's own key-driven
// actions), and closes with Esc.
//
// The panel is composited at an explicit position rather than centred, so it
// never covers the object being edited: it opens beside the object and "m"
// puts it in move mode, where the arrow keys slide it around the canvas — or
// its title row is dragged with the mouse (a click inside the panel moves the
// cursor to the row under it, a click outside dismisses it).

// inspectorState is the open object inspector: the object it edits (exactly one
// of shapeID and connID), which property row the cursor sits on, and where the
// modal is drawn.
type inspectorState struct {
	shapeID string // the shape being edited, when the panel edits a shape
	connID  string // the connector being edited, when it edits a connector
	row     int

	// x and y are the canvas-relative coordinates the modal is composited at.
	// placeInspector picks them when the panel opens so it does not cover the
	// object being edited, and move mode then slides them around. They are only
	// meaningful while the panel is open and are picked afresh on every open.
	x, y int
	// moving is true while the arrow keys slide the panel instead of adjusting
	// the row under the cursor; "m" toggles it.
	moving bool
	// dragging is true while the mouse holds the panel's title row: the panel
	// then follows the pointer 1:1 (see inspectorMousePress/Motion). dragDX and
	// dragDY are the offset of the grab point from the panel's top-left, so the
	// panel keeps the same grip while it moves.
	dragging       bool
	dragDX, dragDY int

	// labelEdit is true while the connector's label is being typed: labelBuf
	// holds it as runes and labelCaret the insertion point in it.
	labelEdit  bool
	labelBuf   []rune
	labelCaret int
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

	// The connector panel's rows: the line style, the arrow head on each end,
	// the router, the label (typed inline) and the connector's own removal.
	inspRowStyle
	inspRowArrowStart
	inspRowArrowEnd
	inspRowRouter
	inspRowLabel
	inspRowDelete

	// inspRowDrawChar is the freehand drawing panel's character row: it steps
	// the drawing's cells through the "," / "." cycle (tools.DrawChars).
	inspRowDrawChar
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
	m.placeInspector()
	m.err = ""
}

// openConnInspector opens the connector panel for the connector with the given
// ID: the same modal, editing a line's style, arrows, router and label instead
// of a shape's fill and border.
func (m *appModel) openConnInspector(id string) {
	m.insp = &inspectorState{connID: id}
	m.placeInspector()
	m.err = ""
}

// closeInspector dismisses the inspector. Edits already applied stay applied;
// every change was committed to the undo history when it was made.
func (m *appModel) closeInspector() {
	m.insp = nil
}

// inspectorShape returns the shape the inspector edits, or nil when it is
// closed, edits a connector, or its shape no longer exists.
func (m *appModel) inspectorShape() *model.Shape {
	if m.insp == nil {
		return nil
	}
	return m.doc.GetShape(m.insp.shapeID)
}

// inspectorConnector returns the connector the panel edits, or nil when the
// panel is closed, edits a shape, or the connector is gone.
func (m *appModel) inspectorConnector() *model.Connector {
	if m.insp == nil || m.insp.connID == "" {
		return nil
	}
	return m.doc.GetConnector(m.insp.connID)
}

// inspectorRowsFor returns the property rows of whatever the open panel edits,
// or nil when it is closed or its object went away.
func (m *appModel) inspectorRowsFor() []inspectorRow {
	if m.insp == nil {
		return nil
	}
	if m.insp.connID != "" {
		if c := m.inspectorConnector(); c != nil {
			return m.inspectorConnRows(c)
		}
		return nil
	}
	if s := m.inspectorShape(); s != nil {
		return m.inspectorRows(s)
	}
	return nil
}

// inspectorConnRows builds the connector panel's row list: the line style, the
// arrow head on each end, the router, the label and the connector's removal.
// Every connector carries a router — orthogonal is its zero value — so the
// router row is always offered.
func (m *appModel) inspectorConnRows(c *model.Connector) []inspectorRow {
	value := fmt.Sprintf("%q", c.Label)
	if m.insp.labelEdit {
		value = inspectorLabelValue(m.insp.labelBuf, m.insp.labelCaret)
	}
	return []inspectorRow{
		{kind: inspRowStyle, label: "line style", value: c.Style.String()},
		{kind: inspRowArrowStart, label: "arrow start", value: onOff(c.ArrowStart)},
		{kind: inspRowArrowEnd, label: "arrow end", value: onOff(c.ArrowEnd)},
		{kind: inspRowRouter, label: "router", value: c.Router.String()},
		{kind: inspRowLabel, label: "label", value: value},
		{kind: inspRowDelete, label: "delete", value: "enter removes it"},
	}
}

// inspectorGap is the blank margin the panel keeps around the object it edits
// when it picks its opening position.
const inspectorGap = 2

// placeInspector positions the open panel so it does not cover the object being
// edited, and clamps the result into the canvas.
func (m *appModel) placeInspector() {
	if m.insp == nil {
		return
	}
	bw, bh := inspectorBlockSize(m.inspectorBlock())
	ox, oy, ow, oh := m.inspectorObjectBox()
	cw, ch := m.canvasSize()
	m.insp.x, m.insp.y = inspectorPlace(bw, bh, cw, ch, ox, oy, ow, oh)
}

// inspectorPlace picks the top-left canvas coordinates of a panel bw×bh cells
// big that avoids the object box (ox,oy,ow,oh): beside it — right when there is
// room, then left, below and above — and centred when the canvas is too small
// for any of those. The choice is deterministic (the first candidate that fits
// the canvas wins) so the same drawing always opens the same way, and the
// result is always clamped inside the canvas.
func inspectorPlace(bw, bh, cw, ch, ox, oy, ow, oh int) (int, int) {
	for _, c := range [][2]int{
		{ox + ow + inspectorGap, oy},   // right of the object
		{ox - inspectorGap - bw, oy},   // left of it
		{ox, oy + oh + inspectorGap},   // below it
		{ox, oy - inspectorGap - bh},   // above it
		{(cw - bw) / 2, (ch - bh) / 2}, // nothing fits: centre it
	} {
		if c[0] >= 0 && c[1] >= 0 && c[0]+bw <= cw && c[1]+bh <= ch {
			return c[0], c[1]
		}
	}
	return max(0, min((cw-bw)/2, cw-bw)), max(0, min((ch-bh)/2, ch-bh))
}

// inspectorBlockSize returns the display size of a panel block: the width of
// its widest row and its row count.
func inspectorBlockSize(block string) (w, h int) {
	for _, l := range strings.Split(block, "\n") {
		if n := lipgloss.Width(l); n > w {
			w = n
		}
		h++
	}
	return
}

// inspectorObjectBox returns the screen-space bounding box of the object the
// open panel edits — the shape's frame, or for a connector the box its
// endpoints and waypoints span — so the panel can be placed beside it.
func (m *appModel) inspectorObjectBox() (x, y, w, h int) {
	vx, vy := m.cv.ViewportX, m.cv.ViewportY
	if s := m.inspectorShape(); s != nil {
		return s.X - vx, s.Y - vy, s.Width, s.Height
	}
	c := m.inspectorConnector()
	if c == nil {
		return 0, 0, 1, 1
	}
	first := true
	minX, minY, maxX, maxY := 0, 0, 0, 0
	add := func(px, py int) {
		if first {
			minX, minY, maxX, maxY = px, py, px, py
			first = false
			return
		}
		minX, minY, maxX, maxY = min(minX, px), min(minY, py), max(maxX, px), max(maxY, py)
	}
	for _, ep := range []struct {
		shape string
		point int
	}{{c.FromShape, c.FromPoint}, {c.ToShape, c.ToPoint}} {
		if s := m.doc.GetShape(ep.shape); s != nil {
			px, py := s.ConnectionPointWorldPos(ep.point)
			add(px-vx, py-vy)
		}
	}
	for _, wp := range c.Waypoints {
		add(wp.X-vx, wp.Y-vy)
	}
	if first {
		return 0, 0, 1, 1
	}
	return minX, minY, max(maxX-minX, 1), max(maxY-minY, 1)
}

// nudgeInspector slides the panel by (dx, dy) canvas cells, clamped into the
// canvas so move mode cannot lose it off screen.
func (m *appModel) nudgeInspector(dx, dy int) {
	if m.insp == nil {
		return
	}
	m.moveInspectorTo(m.insp.x+dx, m.insp.y+dy)
}

// moveInspectorTo places the panel's top-left at the canvas coordinates (x, y),
// clamped into the canvas: the shared positioning primitive behind move mode's
// nudges and the mouse drag of the title row, neither of which may lose the
// panel off screen.
func (m *appModel) moveInspectorTo(x, y int) {
	if m.insp == nil {
		return
	}
	cw, ch := m.canvasSize()
	bw, bh := inspectorBlockSize(m.inspectorBlock())
	m.insp.x = max(0, min(x, cw-bw))
	m.insp.y = max(0, min(y, ch-bh))
}

// inspectorMousePress handles a mouse press while the panel is open. A press
// inside the panel either grabs its title row — the title and the border above
// it — to start dragging the panel, or moves the cursor to the property row
// under it; a press anywhere outside dismisses the panel (click-out to close).
// The coordinates are canvas-local, the same space the panel is composited in.
func (m *appModel) inspectorMousePress(sx, sy int, button tea.MouseButton) {
	block := m.inspectorBlock()
	px, py := m.inspectorPosition(block)
	bw, bh := inspectorBlockSize(block)
	if sx < px || sx >= px+bw || sy < py || sy >= py+bh {
		m.closeInspector()
		m.err = ""
		return
	}
	if button != tea.MouseButtonLeft {
		return
	}
	lx, ly := sx-px, sy-py
	if ly <= 1 {
		// The title row: remember where the panel was grabbed so the drag that
		// follows moves it 1:1 with the pointer.
		m.insp.dragging = true
		m.insp.dragDX, m.insp.dragDY = lx, ly
		return
	}
	// A press on a property row selects it: the cursor moves to the row under
	// the mouse and the panel stays open.
	if r := m.inspectorRowAtLine(ly); r >= 0 {
		m.insp.row = r
	}
}

// inspectorMouseMotion drags the panel while its title row is held: the panel
// follows the pointer 1:1, clamped into the canvas. Motion without an armed
// drag is ignored, so a stray drag behind the open panel cannot move the shape
// being edited.
func (m *appModel) inspectorMouseMotion(sx, sy int) {
	if m.insp == nil || !m.insp.dragging {
		return
	}
	m.moveInspectorTo(sx-m.insp.dragDX, sy-m.insp.dragDY)
}

// inspectorMouseRelease ends a title drag.
func (m *appModel) inspectorMouseRelease() {
	if m.insp != nil {
		m.insp.dragging = false
	}
}

// inspectorPosition clamps the panel's stored position into the current canvas
// and returns it for compositing: a resize (or a smaller terminal) must not
// leave the dialog hanging off the edge.
func (m *appModel) inspectorPosition(block string) (int, int) {
	if m.insp == nil {
		return 0, 0
	}
	cw, ch := m.canvasSize()
	bw, bh := inspectorBlockSize(block)
	return max(0, min(m.insp.x, cw-bw)), max(0, min(m.insp.y, ch-bh))
}

// inspectorRows builds the inspector's row list for a shape: the six property
// rows, the four per-side connection-point rows, and — when the shape is a
// FIGlet banner — one row per available font.
func (m *appModel) inspectorRows(s *model.Shape) []inspectorRow {
	if s.Type == model.ShapeFreehand {
		return m.inspectorDrawingRows(s)
	}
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

// inspectorDrawingRows builds the panel of a freehand drawing object: the
// character its cells are drawn with (stepped through the same "," / "." cycle
// the pencil uses), the two colour rows — the renderer lets cells without a
// colour of their own fall back to the shape's — and the shadow flag. A
// drawing has no border, fill or text, so those rows are not offered; its
// connection points are, like every other shape's.
func (m *appModel) inspectorDrawingRows(s *model.Shape) []inspectorRow {
	rows := []inspectorRow{
		{kind: inspRowDrawChar, label: "draw char", value: string(s.FreehandChar())},
		{kind: inspRowFG, label: "fg colour", value: colorLabel(s.FGColor)},
		{kind: inspRowBG, label: "bg colour", value: colorLabel(s.BGColor)},
		{kind: inspRowShadow, label: "shadow", value: onOff(s.Shadow)},
	}
	for _, side := range []model.Side{model.SideTop, model.SideRight, model.SideBottom, model.SideLeft} {
		rows = append(rows, inspectorRow{
			kind:  inspRowPoints,
			side:  side,
			label: side.String(),
			value: fmt.Sprintf("%d", s.SidePointCount(side)),
		})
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
// row under it, Enter applies the row it acts on (picking a font, typing a
// connector's label, deleting the connector) and dismisses the panel on a row
// it does not act on, "m" puts the panel in move mode where the arrow keys
// slide it around the canvas instead, and Esc closes. Undo and redo pass
// through to the history so the inspector's own edits can be walked back
// without closing it.
func (m *appModel) handleInspectorKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	key := msg.String()

	// Typing a connector's label owns every key until it is applied: the keys
	// below would otherwise move the cursor off the row being edited.
	if m.insp.labelEdit {
		return m.handleInspectorLabelKey(msg)
	}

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

	// The edited object went away (undo, delete): close quietly.
	if m.inspectorRowsFor() == nil {
		m.closeInspector()
		m.err = ""
		return m, nil
	}
	s := m.inspectorShape()
	rows := m.inspectorRowsFor()
	if m.insp.row >= len(rows) {
		m.insp.row = len(rows) - 1
	}

	switch key {
	case "esc", "escape", "s":
		m.closeInspector()
		m.err = ""
		return m, nil
	case "m":
		// Move mode: the arrow keys slide the panel around the canvas instead of
		// adjusting the row under the cursor. The position is kept while the
		// panel stays open and picked afresh on the next open.
		m.insp.moving = !m.insp.moving
		if m.insp.moving {
			m.err = "Inspector: move mode — arrows move the panel, m resumes editing"
		} else {
			m.err = ""
		}
		return m, nil
	case "up":
		if m.insp.moving {
			m.nudgeInspector(0, -1)
		} else if m.insp.row > 0 {
			m.insp.row--
		}
		return m, nil
	case "down", "tab":
		if m.insp.moving && key == "down" {
			m.nudgeInspector(0, 1)
		} else if m.insp.row < len(rows)-1 {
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
		if m.insp.moving {
			m.nudgeInspector(0, inspectorFontPage(canvasH))
			return m, nil
		}
		m.insp.row = min(m.insp.row+inspectorFontPage(canvasH), len(rows)-1)
		return m, nil
	case "pgup":
		_, canvasH := m.canvasSize()
		if m.insp.moving {
			m.nudgeInspector(0, -inspectorFontPage(canvasH))
			return m, nil
		}
		m.insp.row = max(m.insp.row-inspectorFontPage(canvasH), 0)
		return m, nil
	case "left":
		if m.insp.moving {
			m.nudgeInspector(-1, 0)
		} else {
			m.inspectorAdjust(rows[m.insp.row], -1)
		}
		return m, nil
	case "right":
		if m.insp.moving {
			m.nudgeInspector(1, 0)
		} else {
			m.inspectorAdjust(rows[m.insp.row], 1)
		}
		return m, nil
	case "enter":
		if m.insp.moving {
			// Enter leaves move mode; the row under the cursor is untouched.
			m.insp.moving = false
			return m, nil
		}
		r := rows[m.insp.row]
		switch r.kind {
		case inspRowFont:
			m.applyFigletFont(s, r.font)
		case inspRowLabel:
			m.beginInspectorLabelEdit()
		case inspRowDelete:
			m.deleteInspectedConnector()
		default:
			// Enter on a row it does not act on — the cycle rows and the
			// connection-point counts, which the arrow keys adjust — dismisses
			// the panel like Esc: there is nothing left for Enter to apply.
			m.closeInspector()
			m.err = ""
		}
		return m, nil
	}
	return m, nil
}

// beginInspectorLabelEdit starts typing the inspected connector's label: the
// label becomes an editable buffer with the caret at its end.
func (m *appModel) beginInspectorLabelEdit() {
	c := m.inspectorConnector()
	if c == nil {
		return
	}
	m.insp.labelEdit = true
	m.insp.labelBuf = []rune(c.Label)
	m.insp.labelCaret = len(m.insp.labelBuf)
	m.err = "Label: type, backspace deletes, enter or esc applies"
}

// handleInspectorLabelKey processes keys while the connector's label is being
// typed. Printable keys insert at the caret, the arrows move it, backspace and
// delete remove characters, and Enter or Esc applies the label — Esc confirms
// the edit here rather than closing the panel, so a label can be corrected
// without dismissing the dialog.
func (m *appModel) handleInspectorLabelKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	key := msg.String()
	switch key {
	case "enter", "esc", "escape":
		m.commitInspectorLabel()
		return m, nil
	case "left":
		m.insp.labelCaret = clampCaret(m.insp.labelCaret-1, len(m.insp.labelBuf))
		return m, nil
	case "right":
		m.insp.labelCaret = clampCaret(m.insp.labelCaret+1, len(m.insp.labelBuf))
		return m, nil
	case "home", "ctrl+a":
		m.insp.labelCaret = 0
		return m, nil
	case "end":
		m.insp.labelCaret = len(m.insp.labelBuf)
		return m, nil
	case "backspace", "ctrl+h":
		if at := clampCaret(m.insp.labelCaret, len(m.insp.labelBuf)); at > 0 {
			m.insp.labelBuf = append(m.insp.labelBuf[:at-1], m.insp.labelBuf[at:]...)
			m.insp.labelCaret = at - 1
		}
		return m, nil
	case "delete", "ctrl+d":
		if at := clampCaret(m.insp.labelCaret, len(m.insp.labelBuf)); at < len(m.insp.labelBuf) {
			m.insp.labelBuf = append(m.insp.labelBuf[:at], m.insp.labelBuf[at+1:]...)
		}
		return m, nil
	case "ctrl+z":
		m.commitInspectorLabel()
		m.closeInspector()
		if m.history.Undo(m.doc) {
			m.err = "Undo"
		} else {
			m.err = "Nothing to undo"
		}
		return m, nil
	case "ctrl+y":
		m.commitInspectorLabel()
		m.closeInspector()
		if m.history.Redo(m.doc) {
			m.err = "Redo"
		} else {
			m.err = "Nothing to redo"
		}
		return m, nil
	default:
		// Anything else that carries text types at the caret.
		if runes := typedRunes(msg); runes != nil {
			at := clampCaret(m.insp.labelCaret, len(m.insp.labelBuf))
			buf := make([]rune, 0, len(m.insp.labelBuf)+len(runes))
			buf = append(buf, m.insp.labelBuf[:at]...)
			buf = append(buf, runes...)
			buf = append(buf, m.insp.labelBuf[at:]...)
			m.insp.labelBuf = buf
			m.insp.labelCaret = at + len(runes)
		}
	}
	return m, nil
}

// commitInspectorLabel writes the typed label back to the connector as one undo
// step and leaves label-editing mode.
func (m *appModel) commitInspectorLabel() {
	if m.insp == nil || !m.insp.labelEdit {
		return
	}
	text := string(m.insp.labelBuf)
	m.insp.labelEdit = false
	m.insp.labelBuf, m.insp.labelCaret = nil, 0
	c := m.inspectorConnector()
	if c == nil || c.Label == text {
		return
	}
	m.beginTransaction()
	c.Label = text
	m.commitTransaction()
	m.err = fmt.Sprintf("label: %q", text)
}

// deleteInspectedConnector removes the inspected connector as one undo step and
// closes the panel: there is nothing left to inspect.
func (m *appModel) deleteInspectedConnector() {
	if m.insp == nil || m.insp.connID == "" {
		return
	}
	id := m.insp.connID
	m.closeInspector()
	m.beginTransaction()
	defer m.commitTransaction()

	m.doc.RemoveConnector(id)
	// Drop the select tool's own reference to it, so the status bar stops
	// reporting a connector that is no longer in the document.
	m.sel.SetSelectedConnector("")
	m.err = "Connector deleted"
}

// inspectorLabelValue renders a label being typed: the text with a block caret
// at the insertion point, windowed so the caret always stays inside the row.
func inspectorLabelValue(buf []rune, caret int) string {
	caret = clampCaret(caret, len(buf))
	// The row gives its value the interior width less the marker, the label
	// column and the caret's own column.
	room := modalInnerWidth - 3 - 16
	start := caretWindow(buf, caret, room-1)
	head := string(buf[start:caret])
	tail := truncateRunes(buf[caret:], room-1-lipgloss.Width(head))
	return modalBodySty.Render(head) + modalCursorSty.Render(modalCursorGlyph) + modalBodySty.Render(string(tail))
}

// inspectorAdjust applies dir (+1/-1) to the property row r, as one undo step,
// and reports what changed on the status line. It dispatches to the connector
// panel's rows when the open panel edits a connector.
func (m *appModel) inspectorAdjust(r inspectorRow, dir int) {
	if m.insp != nil && m.insp.connID != "" {
		m.inspectorConnAdjust(r, dir)
		return
	}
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
	case inspRowDrawChar:
		// The drawing's character steps through the same cycle the "," / "."
		// keys drive, so the inspector and the pencil agree on what the cycle
		// is. Every cell of the drawing follows; its colors stay put.
		i := cycleIndexRune(s.FreehandChar(), tools.DrawChars, dir)
		s.SetFreehandChar(tools.DrawChars[i])
		m.err = fmt.Sprintf("draw char: %s", string(s.FreehandChar()))
	}
	m.doc.Dirty = true
}

// inspectorConnAdjust applies dir (+1/-1) to a connector property row, as one
// undo step, and reports what changed on the status line.
func (m *appModel) inspectorConnAdjust(r inspectorRow, dir int) {
	c := m.inspectorConnector()
	if c == nil {
		return
	}
	m.beginTransaction()
	defer m.commitTransaction()

	switch r.kind {
	case inspRowStyle:
		c.Style = nextInspectorConnStyle(c.Style, dir)
		m.err = fmt.Sprintf("line style: %s", c.Style)
	case inspRowArrowStart, inspRowArrowEnd:
		name, cur := "start", c.ArrowStart
		if r.kind == inspRowArrowEnd {
			name, cur = "end", c.ArrowEnd
		}
		if r.kind == inspRowArrowStart {
			c.ArrowStart = !cur
		} else {
			c.ArrowEnd = !cur
		}
		m.err = fmt.Sprintf("arrow %s: %s", name, onOff(!cur))
	case inspRowRouter:
		if c.Router == model.RouterStaircase {
			c.Router = model.RouterOrthogonal
		} else {
			c.Router = model.RouterStaircase
		}
		m.err = fmt.Sprintf("router: %s", c.Router)
	}
	m.doc.Dirty = true
}

// nextInspectorConnStyle steps a connector's line style through solid, dashed
// and dotted in the given direction, wrapping at both ends.
func nextInspectorConnStyle(cur model.ConnectorStyle, dir int) model.ConnectorStyle {
	vals := []model.ConnectorStyle{model.ConnectorSolid, model.ConnectorDashed, model.ConnectorDotted}
	for i, v := range vals {
		if v == cur {
			n := (i + dir) % len(vals)
			if n < 0 {
				n += len(vals)
			}
			return vals[n]
		}
	}
	return vals[0]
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

// inspectorPropertyRow lays out one inspector property row: a cursor marker
// (only on the row the cursor sits on), the label padded to a fixed column so
// every value starts on the same column, then the value. The cursor row is
// drawn in the accent colour instead.
func inspectorPropertyRow(cursor bool, label, value string) string {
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

// inspectorHintRow lays out a non-editable row of an inspector panel — the
// separator, a group header, an endpoint row or the key footer — in the muted
// hint colour.
func inspectorHintRow(text string) string {
	return modalHintSty.Render(padModalRight(" "+text, modalInnerWidth))
}

// inspectorFooter renders the key hints of an open panel as two rows: the keys
// that drive the rows — or, while move mode is armed, the keys that slide the
// panel around, which is all the user needs then — and the keys that move and
// close it. The rows are kept inside the dialog's width so the border never
// wraps one.
func inspectorFooter(moving bool, keys string) []string {
	if moving {
		keys = " move mode · arrows slide the panel "
	}
	return []string{inspectorHintRow(keys), inspectorHintRow(" m move panel · esc close ")}
}

// shortID abbreviates a shape UUID for the connector panel's endpoint row: a
// full UUID does not fit the dialog's width, and the first eight characters are
// enough to tell two shapes apart on a canvas.
func shortID(id string) string {
	if r := []rune(id); len(r) > 8 {
		return string(r[:8])
	}
	return id
}

// inspectorBlock renders the open inspector as a modal block, or "" when it is
// closed or the object it edits is gone. It is composited over the canvas at
// the panel's own position (see inspectorPosition), not centred.
func (m *appModel) inspectorBlock() string {
	block, _ := m.inspectorBlockMapped()
	return block
}

// inspectorBlockMapped renders the open inspector exactly like inspectorBlock
// and, besides, returns the block's row map: rowOf[i] is the index of the
// inspector row drawn on content line i of the block (the lines below the
// modal's top border), or -1 for chrome — the title, separators, group
// headers, the overflow hints and the key footer. The mouse handler turns a
// click inside the panel into the row under the cursor with it (see
// inspectorRowAtLine).
func (m *appModel) inspectorBlockMapped() (string, []int) {
	if m.insp != nil && m.insp.connID != "" {
		return m.inspectorConnBlockMapped()
	}
	s := m.inspectorShape()
	if s == nil {
		return "", nil
	}
	rows := m.inspectorRows(s)
	row := m.insp.row
	if row >= len(rows) {
		row = len(rows) - 1
	}

	// The font list can run to hundreds of rows (every installed figlet
	// font), so only one page of it is drawn: the page containing the cursor,
	// with hint rows counting the fonts hidden above and below. The property
	// rows above the list are always drawn.
	fontStart, fontEnd := -1, len(rows)
	// pointsHeaderDone marks the group header of the connection-point rows as
	// drawn; the rows' index depends on the shape kind (see inspectorDrawingRows).
	pointsHeaderDone := false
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
	rowOf := []int{-1} // the title is chrome
	lines = append(lines, inspectorHintRow(strings.Repeat("─", modalInnerWidth-1)))
	rowOf = append(rowOf, -1) // the separator is chrome

	for i, r := range rows {
		if r.kind == inspRowFont && (i < fontFirst || i >= fontLast) {
			continue // windowed out of the visible page of the font list
		}
		cursor := i == row
		label := r.label
		value := r.value
		if r.kind == inspRowPoints {
			// A group header introduces the four per-side count rows. It goes
			// before the first of them, whatever index that is: a drawing's
			// panel carries fewer property rows than a boxed shape's.
			if !pointsHeaderDone {
				lines = append(lines, inspectorHintRow(
					" connection points (connector tool attaches here)"))
				rowOf = append(rowOf, -1)
				pointsHeaderDone = true
			}
			label = "  " + label
		}
		if r.kind == inspRowFont {
			// A group header introduces the font list, saying which slice of
			// it is on screen; only the current font carries a marker.
			if i == fontFirst {
				if fontFirst > fontStart {
					lines = append(lines, inspectorHintRow(
						fmt.Sprintf("↑ %d more font%s", fontFirst-fontStart, plural(fontFirst-fontStart))))
					rowOf = append(rowOf, -1)
				}
				header := " figlet font (enter regenerates the banner)"
				if fontEnd-fontStart > page {
					header = fmt.Sprintf(" figlet fonts %d–%d of %d (enter regenerates)",
						i-fontStart+1, fontLast-fontStart, fontEnd-fontStart)
				}
				lines = append(lines, inspectorHintRow(header))
				rowOf = append(rowOf, -1)
			}
			label = "  " + r.font.Name
			if r.value == "on" {
				value = "◀ current"
			} else {
				value = ""
			}
		}
		lines = append(lines, inspectorPropertyRow(cursor, label, value))
		rowOf = append(rowOf, i)
	}

	if fontStart >= 0 && fontLast < fontEnd {
		lines = append(lines, inspectorHintRow(
			fmt.Sprintf("↓ %d more font%s (pgdn pages)", fontEnd-fontLast, plural(fontEnd-fontLast))))
		rowOf = append(rowOf, -1)
	}

	footer := inspectorFooter(m.insp.moving,
		" ↑↓ row · pgup/pgdn page · ←→ adjust · enter pick/close ")
	lines = append(lines, footer...)
	for range footer {
		rowOf = append(rowOf, -1)
	}

	return modalStyle.Render(lipgloss.JoinVertical(lipgloss.Left, lines...)), rowOf
}

// inspectorRowAtLine returns the inspector row drawn on block line n — the
// block as composited, counting the modal's top border as line 0 — or -1 when
// that line is chrome (borders, title, separators, group headers, overflow
// hints, footer) or falls outside the panel.
func (m *appModel) inspectorRowAtLine(n int) int {
	_, rowOf := m.inspectorBlockMapped()
	if n < 1 || n-1 >= len(rowOf) {
		return -1
	}
	return rowOf[n-1]
}

// inspectorConnBlockMapped renders the connector panel like inspectorBlockMapped
// renders the shape panel: the line's endpoints as a read-only row, then its
// editable properties — line style, the arrow head on each end, the router and
// the label — and its removal, plus the block's row map.
func (m *appModel) inspectorConnBlockMapped() (string, []int) {
	c := m.inspectorConnector()
	if c == nil {
		return "", nil
	}
	rows := m.inspectorConnRows(c)
	row := m.insp.row
	if row >= len(rows) {
		row = len(rows) - 1
	}

	title := " Inspector — connector "
	lines := []string{modalTitleSty.Render(padModalRight(" "+title, modalInnerWidth))}
	rowOf := []int{-1} // the title is chrome
	lines = append(lines, inspectorHintRow(strings.Repeat("─", modalInnerWidth-1)))
	rowOf = append(rowOf, -1) // the separator is chrome
	// Which two shapes the line joins and how many detours it is forced through:
	// the endpoints are re-attached by dragging, not edited here.
	lines = append(lines, inspectorHintRow(fmt.Sprintf(" %s → %s · %d waypoint%s",
		shortID(c.FromShape), shortID(c.ToShape), len(c.Waypoints), plural(len(c.Waypoints)))))
	rowOf = append(rowOf, -1) // the endpoint row is read-only chrome

	for i, r := range rows {
		lines = append(lines, inspectorPropertyRow(i == row, r.label, r.value))
		rowOf = append(rowOf, i)
	}

	footer := inspectorFooter(m.insp.moving,
		" ↑↓ row · ←→ adjust · enter edit label / delete ")
	lines = append(lines, footer...)
	for range footer {
		rowOf = append(rowOf, -1)
	}

	return modalStyle.Render(lipgloss.JoinVertical(lipgloss.Left, lines...)), rowOf
}
