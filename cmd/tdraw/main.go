// Command tdraw is a terminal ASCII drawing tool.
package main

import (
	"fmt"
	"os"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/juan/tdraw/internal/canvas"
	"github.com/juan/tdraw/internal/model"
	"github.com/juan/tdraw/internal/render"
	"github.com/juan/tdraw/internal/tools"
)

var (
	titleStyle  = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("205"))
	dimStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("241"))
	activeStyle = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("78"))
	statusStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("241"))
	errStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("203"))
)

// headerRows is the number of screen rows above the canvas (the tool bar).
const headerRows = 1

// Colors of the inverted text-editing caret cell.
const (
	cursorFG = "16"
	cursorBG = "255"
)

type appModel struct {
	doc      *model.Document
	cv       *canvas.Canvas
	renderer *render.Renderer
	tm       *tools.ToolManager
	rect     *tools.RectTool
	sel      *tools.SelectTool
	text     *tools.TextTool

	winW, winH     int
	mouseX, mouseY int

	err      string
	quitting bool
}

func initialModel() *appModel {
	doc := model.NewDocument()
	m := &appModel{
		doc:      doc,
		renderer: render.NewRenderer(),
		winW:     80,
		winH:     24,
		sel:      tools.NewSelectTool(),
		rect:     tools.NewRectTool(),
		text:     tools.NewTextTool(),
	}
	m.tm = tools.NewToolManager(m.sel, m.rect, m.text)
	m.cv = canvas.NewCanvas(doc, doc.Width, doc.Height)
	m.tm.SetActive(m.sel.Key(), doc)
	return m
}

// canvasSize returns the terminal area used by the drawing canvas.
func (m *appModel) canvasSize() (w, h int) {
	w, h = m.winW, m.winH-headerRows-1
	if w < 1 {
		w = 1
	}
	if h < 1 {
		h = 1
	}
	return
}

func (m *appModel) Init() tea.Cmd { return nil }

func (m *appModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		return m.handleKey(msg.String())
	case tea.WindowSizeMsg:
		m.winW, m.winH = msg.Width, msg.Height
		w, h := m.canvasSize()
		m.cv.SetViewportSize(w, h)
		return m, nil
	case tea.MouseMsg:
		return m.handleMouse(msg)
	}
	return m, nil
}

func (m *appModel) handleKey(key string) (tea.Model, tea.Cmd) {
	// While a text box is being edited every key belongs to the editor, so
	// tool-switch letters cannot be typed into the text and 'q' types a "q"
	// instead of quitting.
	if m.text.Editing() {
		switch key {
		case "ctrl+c":
			m.quitting = true
			return m, tea.Quit
		case "ctrl+l":
			m.text.CycleAlignment(m.doc)
			m.err = ""
			return m, nil
		}
		m.text.HandleKey(key, m.doc)
		m.err = ""
		return m, nil
	}

	switch key {
	case "q", "ctrl+c":
		m.quitting = true
		return m, tea.Quit
	case "home":
		m.cv.SetViewport(0, 0)
		return m, nil
	case "up":
		m.cv.Scroll(0, -1)
		return m, nil
	case "down":
		m.cv.Scroll(0, 1)
		return m, nil
	case "left":
		m.cv.Scroll(-1, 0)
		return m, nil
	case "right":
		m.cv.Scroll(1, 0)
		return m, nil
	case "pgup":
		m.cv.Scroll(0, -m.cv.ViewportH)
		return m, nil
	case "pgdown":
		m.cv.Scroll(0, m.cv.ViewportH)
		return m, nil
	case "shift+left":
		m.cv.Scroll(-m.cv.ViewportW, 0)
		return m, nil
	case "shift+right":
		m.cv.Scroll(m.cv.ViewportW, 0)
		return m, nil
	}

	// Single-key tool switching (FR-UI-04) takes priority over tool-local keys.
	if t := m.tm.GetTool(key); t != nil {
		m.tm.SetActive(key, m.doc)
		m.err = ""
		return m, nil
	}

	m.err = ""
	if active := m.tm.Active(); active != nil {
		active.HandleKey(key, m.doc)
	}
	return m, nil
}

func (m *appModel) handleMouse(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	// Terminal coordinates -> canvas-local coordinates -> world coordinates.
	sx, sy := msg.X, msg.Y-headerRows
	if sx < 0 || sy < 0 {
		return m, nil
	}
	wx, wy := m.cv.ScreenToWorld(sx, sy)
	m.mouseX, m.mouseY = wx, wy

	if tea.MouseEvent(msg).IsWheel() {
		dx, dy := 0, 0
		switch msg.Button {
		case tea.MouseButtonWheelUp:
			dy = -wheelStep(m.cv.ViewportH)
		case tea.MouseButtonWheelDown:
			dy = wheelStep(m.cv.ViewportH)
		case tea.MouseButtonWheelLeft:
			dx = -wheelStep(m.cv.ViewportW)
		case tea.MouseButtonWheelRight:
			dx = wheelStep(m.cv.ViewportW)
		}
		m.cv.Scroll(dx, dy)
		return m, nil
	}

	evt := tools.MouseEvent{X: wx, Y: wy, Button: mouseButton(msg.Button)}
	switch msg.Action {
	case tea.MouseActionPress:
		evt.Type = tools.MousePress
	case tea.MouseActionRelease:
		evt.Type = tools.MouseRelease
	case tea.MouseActionMotion:
		evt.Type = tools.MouseMove
	default:
		return m, nil
	}

	active := m.tm.Active()
	if active == nil {
		return m, nil
	}
	active.HandleMouse(evt, m.doc)

	// A drag finished with the rectangle tool hands the new shape over to the
	// select tool so it can be moved right away.
	if evt.Type == tools.MouseRelease {
		if s := m.rect.TakeCreated(); s != nil {
			// Make sure the new shape is inside the scrollable canvas.
			m.cv.EnsureSize()
			m.tm.SetActive(m.sel.Key(), m.doc)
			m.sel.SetSelected(s.ID)
		}
	}
	return m, nil
}

// wheelStep returns the number of cells a mouse wheel notch scrolls: roughly a
// tenth of the viewport, never less than one cell.
func wheelStep(viewportSize int) int {
	if step := viewportSize / 10; step > 1 {
		return step
	}
	return 1
}

func mouseButton(b tea.MouseButton) int {
	switch b {
	case tea.MouseButtonMiddle:
		return 1
	case tea.MouseButtonRight:
		return 2
	default:
		return 0
	}
}

func (m *appModel) View() string {
	if m.quitting {
		return "Goodbye!\n"
	}
	if m.winW < 4 || m.winH < 5 {
		return "Terminal too small.\n"
	}

	cw, ch := m.canvasSize()

	// Draw the document into a buffer covering the visible viewport.
	buf := render.NewCellBuffer(cw, ch)
	paintFreehand(m.cv, buf)
	m.renderer.RenderDocument(buf, viewportShifted(m.doc, m.cv.ViewportX, m.cv.ViewportY), m.selectedID())
	if p := m.rect.Preview(); p != nil {
		preview := p.Clone()
		preview.X -= m.cv.ViewportX
		preview.Y -= m.cv.ViewportY
		m.renderer.RenderShape(buf, preview, true)
	}
	m.paintTextCursor(buf)

	var sb strings.Builder
	sb.WriteString(m.toolBar())
	sb.WriteByte('\n')
	sb.WriteString(buf.Render())
	sb.WriteString(m.statusBar(cw))
	return sb.String()
}

// selectedID returns the ID of the selected shape, or "".
func (m *appModel) selectedID() string {
	if s := m.sel.Selected(m.doc); s != nil {
		return s.ID
	}
	return ""
}

// paintTextCursor inverts the cell under the editing caret so the user can see
// where the next character lands. The cell buffer has no reverse-video flag, so
// the cursor is drawn by swapping the cell's foreground and background colors.
func (m *appModel) paintTextCursor(buf *render.CellBuffer) {
	s := m.text.Shape(m.doc)
	if s == nil {
		return
	}
	cur := m.text.Cursor()
	if cur.Line < 0 || cur.Line >= len(s.Content) {
		return
	}
	x := s.InnerX() + cur.Col - m.cv.ViewportX
	y := s.InnerY() + cur.Line - m.cv.ViewportY
	cell, ok := buf.Get(x, y)
	if !ok {
		return
	}
	cell.FGColor, cell.BGColor = cursorBG, cursorFG
	buf.Set(x, y, cell)
}

// paintFreehand draws the canvas freehand layer into buf using screen
// coordinates. Cells outside the buffer are dropped by CellBuffer.Set, so no
// clipping is needed here.
func paintFreehand(cv *canvas.Canvas, buf *render.CellBuffer) {
	for p, cd := range cv.Cells {
		sx, sy := cv.WorldToScreen(p.X, p.Y)
		buf.Set(sx, sy, render.Cell{Rune: cd.Rune, FGColor: cd.FGColor, BGColor: cd.BGColor})
	}
}

// viewportShifted returns a copy of the document translated so that the
// viewport origin lands on (0,0).
func viewportShifted(doc *model.Document, vx, vy int) *model.Document {
	d := doc.Clone()
	for i := range d.Shapes {
		d.Shapes[i].X -= vx
		d.Shapes[i].Y -= vy
	}
	return d
}

func (m *appModel) toolBar() string {
	parts := make([]string, 0, len(m.tm.Tools())+2)
	parts = append(parts, titleStyle.Render("tdraw"))
	for _, t := range m.tm.Tools() {
		label := fmt.Sprintf("%s:%s", t.Key(), t.Name())
		if m.tm.Active() != nil && t.Key() == m.tm.Active().Key() {
			parts = append(parts, activeStyle.Render("["+label+"]"))
			continue
		}
		parts = append(parts, dimStyle.Render(label))
	}
	return " " + strings.Join(parts, "  ")
}

func (m *appModel) statusBar(cw int) string {
	tool := "?"
	if a := m.tm.Active(); a != nil {
		tool = a.Name()
	}
	extra := ""
	if s := m.sel.Selected(m.doc); s != nil {
		extra = fmt.Sprintf(" | sel %s @(%d,%d) %dx%d", s.Type, s.X, s.Y, s.Width, s.Height)
	}
	if m.rect.IsDrawing() {
		extra += fmt.Sprintf(" | border: %s", m.rect.BorderStyle())
	}
	hint := "r rect, v select, del delete, arrows scroll, q quit"
	if s := m.text.Shape(m.doc); s != nil {
		extra += fmt.Sprintf(" | text %dx%d align:%s", s.Width, s.Height, s.TextAlign)
		hint = "type to edit, enter newline, esc done, ctrl+l align, ctrl+c quit"
	}
	line := fmt.Sprintf(" %s | %d,%d | shapes:%d%s | %s ",
		tool, m.mouseX, m.mouseY, len(m.doc.Shapes), extra, hint)
	if m.err != "" {
		line = m.err
	}
	if pad := cw - lipgloss.Width(line); pad > 0 {
		line += strings.Repeat(" ", pad)
	}
	return statusStyle.Render(line)
}

func main() {
	p := tea.NewProgram(initialModel(), tea.WithAltScreen(), tea.WithMouseCellMotion())
	if _, err := p.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}
