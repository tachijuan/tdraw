// Command tdraw is a terminal ASCII drawing tool.
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/juan/tdraw/internal/canvas"
	"github.com/juan/tdraw/internal/connector"
	"github.com/juan/tdraw/internal/figlet"
	"github.com/juan/tdraw/internal/fileio"
	"github.com/juan/tdraw/internal/history"
	"github.com/juan/tdraw/internal/mermaid"
	"github.com/juan/tdraw/internal/model"
	"github.com/juan/tdraw/internal/render"
	"github.com/juan/tdraw/internal/tools"
)

// doubleClickWindow is the maximum gap between two clicks at the same cell for
// them to count as a double-click.
const doubleClickWindow = 400 * time.Millisecond

// marchingAntsInterval is how often the animated multi-selection bounding box
// advances its dash pattern.
const marchingAntsInterval = 150 * time.Millisecond

// antsTickMsg is the internal timer message that drives the marching-ants
// animation around a multi-selection.
type antsTickMsg struct{}

// antsTickCmd returns the tea.Cmd that delivers the next animation tick after
// marchingAntsInterval.
func antsTickCmd() tea.Cmd {
	return tea.Tick(marchingAntsInterval, func(time.Time) tea.Msg { return antsTickMsg{} })
}

// armMarchingAnts starts the animation timer when a LASSO selection is on
// screen and the timer is not already running, and returns the command that
// runs it. The animated bounding box belongs to marquee (lasso) selections
// alone — one lassoed shape or a hundred (see paintMultiSelectionBox); a
// plain click highlights its selection without arming anything (see
// SelectTool.Lassoed). It returns nil when the selection is click-made,
// empty, or the chain is already running, so callers can hand the result
// straight to Bubble Tea.
func (m *appModel) armMarchingAnts() tea.Cmd {
	if len(m.sel.SelectedIDs()) == 0 || !m.sel.Lassoed() || m.antsPending {
		return nil
	}
	m.antsPending = true
	m.antsOffset = 0
	return antsTickCmd()
}

var (
	titleStyle  = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("205"))
	dimStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("241"))
	activeStyle = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("78"))
	statusStyle = lipgloss.NewStyle().Foreground(lipgloss.Color("252"))
	errStyle    = lipgloss.NewStyle().Foreground(lipgloss.Color("203"))
)

// headerRows is the default number of screen rows above the canvas (the tool
// bar). The real height is m.headerH, which grows when the tool bar wraps on
// narrow terminals.
const headerRows = 1

// toolBarGap separates tool labels in the tool bar.
const toolBarGap = "  "

// Colors of the inverted text-editing caret cell.
const (
	cursorFG = "16"
	cursorBG = "255"
)

// ansiResetSeq clears any SGR attribute, so text appended after it (overlay
// padding) cannot inherit the colour of the cell it follows.
const ansiResetSeq = "\x1b[0m"

type appModel struct {
	doc           *model.Document
	cv            *canvas.Canvas
	renderer      *render.Renderer
	tm            *tools.ToolManager
	rect          *tools.RectTool
	sel           *tools.SelectTool
	text          *tools.TextTool
	pencil        *tools.PencilTool
	eraser        *tools.EraserTool
	fill          *tools.FillTool
	conn          *tools.ConnectorTool
	diamond       *tools.DiamondTool
	circle        *tools.CircleTool
	parallelogram *tools.ParallelogramTool
	subroutine    *tools.SubroutineTool
	cylinder      *tools.CylinderTool
	hexagon       *tools.HexagonTool
	trapezoid     *tools.TrapezoidTool
	figlet        *tools.FigletTool
	history       *history.History
	help          *HelpOverlay

	winW, winH     int
	mouseX, mouseY int
	headerH        int // actual tool bar height in rows (>= headerRows)

	// Figlet text entry: a click with the figlet tool places the banner anchor,
	// typed keys fill figletBuf, Enter converts it to a banner shape.
	// figletEditID is the shape being re-edited via double-click (replaced on
	// Enter); empty when composing a new banner.
	figletPending bool
	figletBuf     string
	// figletCursor is the caret into figletBuf, in runes: where the next
	// keystroke types and what backspace cuts behind.
	figletCursor int
	figletX      int
	figletY      int
	figletEditID string

	// Double-click detection for editing figlet banners in select mode.
	lastClickTime time.Time
	lastClickX    int
	lastClickY    int

	// confirmQuit asks the user to confirm quitting with unsaved changes.
	confirmQuit bool

	// newFilePrompt is the path given on the command line that does not
	// exist: while it is set, a lightweight confirmation asks whether to
	// create a new document under that name (y/enter) or start untitled
	// (n/esc). Every other key behaves as with a normal empty document.
	newFilePrompt string

	// importedFrom is the mermaid source path a startup import loaded, or ""
	// for every other document. It is NOT the save target — the imported
	// document stays untitled so ctrl+s prompts for a name instead of writing
	// the .tdraw JSON over the mermaid source — but the save prompt pre-fills
	// with its base name (see defaultSaveName) and the status bar shows it
	// while the document is untitled.
	importedFrom string

	// promptKind is the active filename prompt: "" (none), "save", "open", or
	// "export". While it is set every keystroke belongs to the prompt: printable
	// keys edit promptBuf, the arrow keys move promptCursor through it, Enter
	// confirms, Esc cancels.
	// promptCursor is the caret's index in promptBuf, counted in runes.
	promptKind   string
	promptBuf    string
	promptCursor int

	// importingMermaid is true while the Import Mermaid dialog is open.
	// mermaidLines holds the multi-line mermaid source being edited, and
	// mermaidCursorLine/Col the caret's position in it (a line index and a rune
	// column on that line).
	importingMermaid  bool
	mermaidLines      []string
	mermaidCursorLine int
	mermaidCursorCol  int

	// insp is the open Monodraw-style object inspector for the selected shape
	// ("s"), or nil when it is closed. See inspector.go.
	insp *inspectorState

	// antsOffset advances the marching-ants dash pattern each frame.
	// antsPending is true when the animation timer should be running.
	antsOffset  int
	antsPending bool

	// clip is the in-process clipboard ctrl+c filled and ctrl+v empties into the
	// document. It is never written to disk and never leaves the process; see
	// clipboard.go.
	clip *clipSelection

	// txBefore is the document snapshot opening the current editing gesture.
	txBefore *model.Document
	// txCellsBefore is the freehand canvas cell snapshot opening the same
	// gesture; freehand strokes live on the canvas, not the document.
	txCellsBefore map[canvas.Point]canvas.CellData

	err      string
	quitting bool
}

func initialModel() *appModel {
	doc := model.NewDocument()
	m := &appModel{
		doc:           doc,
		renderer:      render.NewRenderer(),
		winW:          80,
		winH:          24,
		sel:           tools.NewSelectTool(),
		rect:          tools.NewRectTool(),
		text:          tools.NewTextTool(),
		pencil:        tools.NewPencilTool(),
		eraser:        tools.NewEraserTool(),
		fill:          tools.NewFillTool(),
		conn:          tools.NewConnectorTool(),
		diamond:       tools.NewDiamondTool(),
		circle:        tools.NewCircleTool(),
		parallelogram: tools.NewParallelogramTool(),
		subroutine:    tools.NewSubroutineTool(),
		cylinder:      tools.NewCylinderTool(),
		hexagon:       tools.NewHexagonTool(),
		trapezoid:     tools.NewTrapezoidTool(),
		figlet:        tools.NewFigletTool(),
		history:       history.New(100),
		help:          NewHelpOverlay(),
	}
	m.tm = tools.NewToolManager(m.sel, m.rect, m.text, m.pencil, m.eraser, m.fill, m.conn, m.diamond, m.circle, m.parallelogram, m.subroutine, m.cylinder, m.hexagon, m.trapezoid, m.figlet)
	m.cv = canvas.NewCanvas(doc, doc.Width, doc.Height)
	// The freehand tools write into the canvas's cell layer, which the Tool
	// interface does not carry, so bind them to it explicitly. The select tool
	// reads the same layer: the lasso turns freehand marks into drawing objects
	// (see internal/tools/drawing.go).
	for _, t := range []interface {
		SetCanvas(*canvas.Canvas)
	}{m.pencil, m.eraser, m.fill, m.sel} {
		t.SetCanvas(m.cv)
	}
	m.tm.SetActive(m.sel.Key(), doc)
	return m
}

// canvasSize returns the terminal area used by the drawing canvas.
func (m *appModel) canvasSize() (w, h int) {
	hdr := m.headerH
	if hdr < headerRows {
		hdr = headerRows
	}
	w, h = m.winW, m.winH-hdr-1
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
	case antsTickMsg:
		// Advance the marching-ants animation while a LASSO selection is on
		// screen: the box is drawn for marquee selections alone (see
		// paintMultiSelectionBox), so a click-made selection or a cleared one
		// stops the timer on this very tick.
		if m.antsPending && len(m.sel.SelectedIDs()) > 0 && m.sel.Lassoed() {
			m.antsOffset++
			return m, antsTickCmd()
		}
		// Nothing to animate: stop the timer.
		m.antsPending = false
		return m, nil
	case tea.KeyMsg:
		return m.handleKeyMsg(msg)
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

// typedRunes returns the text a key message types into a text field: the runes
// it carries, or nil when the message is a chord rather than typing (ctrl+z,
// alt+x, a bare arrow key, ...).
//
// The runes are read straight off the message rather than parsed back out of
// KeyMsg.String(). That matters in two ways: String() wraps a paste in
// brackets, so parsing it back would type a stray "[" and "]" around pasted
// text, and String() spells a chord "ctrl+z", which parsing back would type as
// the six characters "ctrl+z". It also keeps a paste's embedded newlines, which
// the mermaid importer turns into source lines.
func typedRunes(msg tea.KeyMsg) []rune {
	switch msg.Type {
	case tea.KeyRunes, tea.KeySpace:
	default:
		return nil
	}
	if msg.Alt {
		// Alt prefixes a chord (alt+x); the terminal does not mean the letter.
		return nil
	}
	out := make([]rune, 0, len(msg.Runes))
	for _, r := range msg.Runes {
		// Printable text only: control bytes inside a message carry no text.
		if r >= 0x20 || r == '\n' || r == '\t' {
			out = append(out, r)
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

// handleKeyMsg dispatches one key press. The message, not its String(), is what
// the text-entry handlers need: see typedRunes.
func (m *appModel) handleKeyMsg(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	key := msg.String()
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
		// The edit target is remembered before the key runs: ending the edit
		// clears the tool's state, and the hand-off below still needs it.
		st := m.text.State()
		m.text.HandleKey(key, m.doc)
		// Ending the edit closes the transaction that opened with it, so the
		// whole editing session is one undo step.
		if !m.text.Editing() {
			m.commitTransaction()
			// EVERY editing session the text tool opened itself ends with the
			// shape handed to the select tool, the pattern every creation tool
			// follows: a click with the text tool active placed text, it did
			// not switch the app to a mode the user meant to stay in. That
			// covers both a box the tool created (CreatedByTool) and an existing
			// shape the tool clicked to edit in place — the second one is what
			// left the app stuck in text mode after typing. An edit opened by
			// double-clicking a shape while select was active keeps the text
			// tool active, as it always has.
			if st.StartedByTool && st.ShapeID != "" {
				if s := m.doc.GetShape(st.ShapeID); s != nil {
					m.handOffToSelect(s)
				} else {
					// The empty box was discarded on exit; there is nothing
					// to select, but the creation gesture is still over.
					m.tm.SetActive(m.sel.Key(), m.doc)
				}
			}
		}
		m.err = ""
		return m, nil
	}

	// While a figlet banner is being composed every key belongs to the
	// composer: letters type the banner text, Enter generates it.
	if m.figletPending {
		return m.handleFigletKey(msg)
	}

	// While a filename prompt is open every key belongs to it: the prompt
	// takes priority over tool switching and other global shortcuts.
	if m.promptKind != "" {
		return m.handlePromptKey(msg)
	}

	// The mermaid import dialog is modal: while it is open, every key goes to
	// its handler (typing, ctrl+j for newline, enter to import, esc to cancel).
	if m.importingMermaid {
		return m.handleMermaidKey(msg)
	}

	// The object inspector is modal too: while it is open every key belongs to
	// it (arrows move, left/right adjust, enter picks a font or closes the
	// panel, esc closes).
	if m.insp != nil {
		return m.handleInspectorKey(msg)
	}

	// The help dialog is modal for the keys that close it: 'q' must not quit
	// behind it and Esc must not fall through to the tool underneath. It sits
	// behind the prompt above so a prompt opened over the dialog keeps every
	// key it needs.
	if m.help.Visible() {
		switch key {
		case "q", "esc", "escape", "?":
			m.help.Toggle()
			m.err = ""
			return m, nil
		}
	}

	// The create-new-file confirmation for a command-line path that does not
	// exist answers y or enter (adopt the path as the document's filename) and
	// n or esc (start with an empty untitled document). Every other key falls
	// through to the normal handlers: this is a lightweight confirmation, not a
	// mode. The quit confirmation takes precedence when it is armed, so its
	// y/n/esc are never stolen from it.
	if m.newFilePrompt != "" && !m.confirmQuit {
		switch key {
		case "y", "enter":
			path := m.newFilePrompt
			m.newFilePrompt = ""
			m.doc.Filename = path
			m.err = fmt.Sprintf("New file: %s (ctrl+s saves to it)", path)
			return m, nil
		case "n", "esc", "escape":
			m.newFilePrompt = ""
			m.err = ""
			return m, nil
		}
	}

	// Esc leaves any tool mode: the active tool first sees the key (so an
	// in-progress drag cancels), then the select tool takes over. The select
	// tool's own Esc handling (clearing the selection) is untouched. When the
	// quit confirmation is armed, Esc answers the modal instead (see below).
	if (key == "esc" || key == "escape") && !m.confirmQuit {
		if active := m.tm.Active(); active != nil && active.Key() != m.sel.Key() {
			active.HandleKey(key, m.doc)
			m.tm.SetActive(m.sel.Key(), m.doc)
			m.err = ""
			return m, nil
		}
	}

	// 's' opens the Monodraw-style object inspector for the selected object —
	// a shape opens the shape panel, a selected connector the connector panel —
	// but only while the select tool is active with a selection, so the
	// connector tool keeps its own 's' (router cycle) and an empty selection
	// does nothing. The inspector is closed by re-pressing 's' or Esc from
	// within itself (see handleInspectorKey).
	if key == "s" && !m.confirmQuit {
		if active := m.tm.Active(); active != nil && active.Key() == m.sel.Key() {
			if sel := m.sel.Selected(m.doc); sel != nil {
				m.openInspector(sel.ID)
				m.err = ""
				return m, nil
			}
			// Selecting a line clears the shape selection and vice versa, so this
			// is the connector half of the same key.
			if conn := m.sel.GetConnector(m.doc); conn != nil {
				m.openConnInspector(conn.ID)
				m.err = ""
				return m, nil
			}
		}
	}

	// "," and "." step the freehand drawing character (see tools.DrawChars).
	// They are global rather than tool-local keys: every creation tool hands
	// back to select when its gesture finishes, so a press most often lands
	// while select is active, and a key that only answered on the pencil and
	// fill tools read as disconnected from the rest of the app. Both freehand
	// tools step together, so the pick follows the user to whichever one they
	// switch to next, and the status line names the character under the
	// active tool's role. Text fields and dialogs above own these keys while
	// they are open (typing a "." in a text box is a ".", not a cycle).
	if (key == "," || key == ".") && !m.confirmQuit {
		dir := 1
		if key == "," {
			dir = -1
		}
		m.pencil.CycleChar(dir)
		m.fill.CycleChar(dir)
		label := "draw"
		char, _, _ := m.pencil.Style()
		if _, ok := m.tm.Active().(*tools.FillTool); ok {
			label = "fill"
			char, _, _ = m.fill.Style()
		}
		m.err = tools.DrawCharStatus(label, char)
		return m, nil
	}

	switch key {
	case "ctrl+c":
		// Copy the selection (see clipboard.go). Quitting is 'q' — ctrl+c used to
		// be a second quit key, but a drawing tool that eats ctrl+c has no copy.
		// Text editing keeps its own ctrl+c (the handler above), as does every
		// open prompt or dialog, which all return before this switch.
		m.err = m.copySelection()
		return m, nil
	case "ctrl+v":
		// Paste the clipboard back into the document, offset, as one group and
		// selected so it can be dragged straight away.
		msg, cmd := m.pasteSelection()
		m.err = msg
		return m, cmd
	case "q":
		// Quitting with unsaved changes asks for confirmation first; a second
		// q (or y) confirms.
		if m.doc.Dirty && !m.confirmQuit {
			// The confirmation modal is the cue; the status line stays clear.
			m.confirmQuit = true
			m.err = ""
			return m, nil
		}
		m.quitting = true
		return m, tea.Quit
	case "y", "enter":
		// The quit modal advertises both keys as confirming.
		if m.confirmQuit {
			m.quitting = true
			return m, tea.Quit
		}
	case "n", "esc", "escape":
		if m.confirmQuit {
			m.confirmQuit = false
			m.err = ""
			return m, nil
		}
	case "i":
		m.importingMermaid = true
		m.mermaidLines = []string{""}
		m.mermaidCursorLine, m.mermaidCursorCol = 0, 0
		m.err = ""
		return m, nil
	case "?":
		m.help.Toggle()
		m.err = ""
		return m, nil
	case "m":
		model.SetASCIIOnly(!model.ASCIIOnly())
		if model.ASCIIOnly() {
			m.err = "Drawing mode: pure ASCII (32-127)"
		} else {
			m.err = "Drawing mode: extended glyphs"
		}
		return m, nil
	case "ctrl+l":
		// Force a full repaint. bubbletea diffs each frame against the last
		// one, so a terminal that has been garbled by an external resize, a
		// stray escape sequence or a crashed shell redraw keeps showing stale
		// cells: nothing the model does will overwrite them. ClearScreen wipes
		// the screen and resets the renderer's frame cache, so the next frame
		// is written from a clean slate. Outside text editing this key is
		// otherwise free; inside it, it cycles the alignment.
		m.err = "Screen redrawn"
		return m, func() tea.Msg { return tea.ClearScreen() }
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
	case "ctrl+s":
		// A document with a known filename saves straight to it; a new
		// document prompts for a name first. A mermaid import stays untitled
		// so its source is never overwritten: the prompt pre-fills with the
		// source's base name (see defaultSaveName).
		if m.doc.Filename != "" {
			path := m.doc.Filename
			if err := fileio.Save(path, m.doc); err != nil {
				m.err = fmt.Sprintf("Save failed: %v", err)
			} else {
				m.doc.Dirty = false
				m.confirmQuit = false
				m.err = fmt.Sprintf("Saved to %s", path)
			}
		} else {
			m.openPrompt("save", m.defaultSaveName())
			m.err = ""
		}
		return m, nil
	case "ctrl+shift+s", "ctrl+shift+S":
		// Save As: always prompts, pre-filled with the current filename so the
		// user can edit it. Confirming adopts the new name (the document keeps
		// its contents and simply gains a second home on disk).
		if m.doc.Filename != "" {
			m.openPrompt("save", m.doc.Filename)
		} else {
			m.openPrompt("save", m.defaultSaveName())
		}
		m.err = ""
		return m, nil
	case "ctrl+o":
		// Opening always prompts, pre-filled with the current filename.
		if m.doc.Filename != "" {
			m.openPrompt("open", m.doc.Filename)
		} else {
			m.openPrompt("open", "drawing.tdraw")
		}
		m.err = ""
		return m, nil
	case "ctrl+e":
		// Exporting always prompts, pre-filled with the document's stem.
		if m.doc.Filename != "" {
			m.openPrompt("export", strings.TrimSuffix(m.doc.Filename, filepath.Ext(m.doc.Filename))+".txt")
		} else {
			m.openPrompt("export", "drawing.txt")
		}
		m.err = ""
		return m, nil
	case "ctrl+z":
		// Undo
		if m.history.Undo(m.doc) {
			m.err = "Undo"
		} else {
			m.err = "Nothing to undo"
		}
		return m, nil
	case "ctrl+y":
		// Redo
		if m.history.Redo(m.doc) {
			m.err = "Redo"
		} else {
			m.err = "Nothing to redo"
		}
		return m, nil
	}

	// Single-key tool switching (FR-UI-04) takes priority over tool-local keys.
	if t := m.tm.GetTool(key); t != nil {
		m.tm.SetActive(key, m.doc)
		m.err = ""
		return m, nil
	}

	// Key-driven tool actions (delete, group, nudge, ...) run inside a
	// transaction so each keypress that changes the document is one undo step.
	m.beginTransaction()
	m.err = ""
	if active := m.tm.Active(); active != nil {
		active.HandleKey(key, m.doc)
		// A key can have a visible effect that is not obvious on screen: "," and
		// "." pick the character the pencil and fill tools draw with. The tool
		// records that as its message and it is surfaced here, exactly as a
		// mouse press surfaces a tool complaint.
		if e := m.activeToolError(); e != "" {
			m.err = e
		}
	}
	m.commitTransaction()
	return m, nil
}

// openPrompt opens the filename prompt kind with buf pre-filled and the caret
// at the end of it, ready to be typed over.
func (m *appModel) openPrompt(kind, buf string) {
	m.promptKind = kind
	m.promptBuf = buf
	m.promptCursor = len([]rune(buf))
}

// defaultSaveName is the save prompt's default filename for an untitled
// document: the base name of a mermaid import's source (confirming the prompt
// adds the .tdraw extension, so the source file is never overwritten), and
// "drawing" otherwise.
func (m *appModel) defaultSaveName() string {
	if m.importedFrom != "" {
		base := filepath.Base(m.importedFrom)
		return strings.TrimSuffix(base, filepath.Ext(base))
	}
	return "drawing"
}

// promptRunes returns the prompt buffer as runes.
func (m *appModel) promptRunes() []rune { return []rune(m.promptBuf) }

// closePrompt dismisses the filename prompt and forgets what was typed.
func (m *appModel) closePrompt() {
	m.promptKind = ""
	m.promptBuf = ""
	m.promptCursor = 0
}

// handlePromptKey processes keys while a filename prompt (save, open, or
// export) is open. Printable keys type at the caret, the arrow keys and Home/End
// move it, backspace deletes behind it and delete in front of it; Enter
// confirms, and Escape cancels. A failed operation keeps the prompt open with
// the error in the status line so the name can be corrected.
func (m *appModel) handlePromptKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	key := msg.String()
	switch key {
	case "ctrl+c":
		m.closePrompt()
		m.quitting = true
		return m, tea.Quit
	case "enter":
		switch m.promptKind {
		case "save":
			m.confirmSavePrompt()
		case "open":
			m.confirmOpenPrompt()
		case "export":
			m.confirmExportPrompt()
		}
		return m, nil
	case "escape", "esc":
		m.closePrompt()
		m.err = ""
		return m, nil
	case "left", "ctrl+b":
		// Move the caret one character left, stopping at the front.
		m.promptCursor = clampCaret(m.promptCursor-1, len(m.promptRunes()))
		return m, nil
	case "right", "ctrl+f":
		m.promptCursor = clampCaret(m.promptCursor+1, len(m.promptRunes()))
		return m, nil
	case "home", "ctrl+a":
		m.promptCursor = 0
		return m, nil
	case "end":
		m.promptCursor = len(m.promptRunes())
		return m, nil
	case "backspace", "ctrl+h":
		// Delete the character behind the caret and pull the rest left.
		if r := m.promptRunes(); m.promptCursor > 0 && len(r) > 0 {
			at := clampCaret(m.promptCursor, len(r))
			m.promptBuf = string(append(r[:at-1], r[at:]...))
			m.promptCursor = at - 1
		}
		return m, nil
	case "delete", "ctrl+d":
		// Delete the character under the caret.
		if r := m.promptRunes(); len(r) > 0 {
			at := clampCaret(m.promptCursor, len(r))
			m.promptBuf = string(append(r[:at], r[at+1:]...))
		}
		return m, nil
	default:
		// Printable keys type at the caret. A key can carry more than one rune
		// (a fast burst of typing or a paste reaches the app as a single key
		// message), so every rune of it is inserted; named keys with no
		// printable text (pgup, ...) type nothing.
		typed := typedRunes(msg)
		if len(typed) == 0 {
			return m, nil
		}
		b := m.promptRunes()
		at := clampCaret(m.promptCursor, len(b))
		merged := make([]rune, 0, len(b)+len(typed))
		merged = append(merged, b[:at]...)
		merged = append(merged, typed...)
		merged = append(merged, b[at:]...)
		m.promptBuf = string(merged)
		m.promptCursor = at + len(typed)
		return m, nil
	}
}

// confirmSavePrompt saves the document under the name typed into the save
// prompt. On success the prompt closes and the file becomes the document's
// filename; on failure the prompt stays open with the error.
func (m *appModel) confirmSavePrompt() {
	path := fileio.EnsureTdrawExtension(strings.TrimSpace(m.promptBuf))
	if err := fileio.Save(path, m.doc); err != nil {
		m.err = fmt.Sprintf("Save failed: %v", err)
		return
	}
	m.doc.Filename = path
	m.doc.Dirty = false
	m.confirmQuit = false
	m.closePrompt()
	m.err = fmt.Sprintf("Saved to %s", path)
}

// confirmOpenPrompt loads the document named in the open prompt. On success
// the prompt closes and the canvas is rebuilt around the new document; on
// failure the prompt stays open with the error.
func (m *appModel) confirmOpenPrompt() {
	path := fileio.EnsureTdrawExtension(strings.TrimSpace(m.promptBuf))
	doc, err := fileio.Load(path)
	if err != nil {
		m.err = fmt.Sprintf("Load failed: %v", err)
		return
	}
	doc.Dirty = false
	if doc.Filename == "" {
		doc.Filename = path
	}
	m.doc = doc
	m.cv = canvas.NewCanvas(doc, 200, 100)
	// Old undo snapshots hold pointers to the replaced document and canvas;
	// undoing them would restore state into stale objects, so drop the stacks.
	m.history.Clear()
	// The loaded document replaces whatever a mermaid import produced, so the
	// import's source path no longer applies.
	m.importedFrom = ""
	m.confirmQuit = false
	m.closePrompt()
	m.err = fmt.Sprintf("Loaded %s", path)
}

// confirmExportPrompt exports the full drawing to the name typed into the
// export prompt. On success the prompt closes; on failure it stays open with
// the error.
func (m *appModel) confirmExportPrompt() {
	path := strings.TrimSpace(m.promptBuf)
	if !strings.HasSuffix(path, ".txt") {
		path += ".txt"
	}
	if err := fileio.ExportCanvas(path, m.cv, m.doc); err != nil {
		m.err = fmt.Sprintf("Export failed: %v", err)
		return
	}
	m.closePrompt()
	m.err = fmt.Sprintf("Exported to %s", path)
}

// isDoubleClick reports whether the previous press was within the double-click
// window at the same world cell.
func (m *appModel) isDoubleClick(x, y int) bool {
	return time.Since(m.lastClickTime) <= doubleClickWindow &&
		m.lastClickX == x && m.lastClickY == y && !m.lastClickTime.IsZero()
}

// startFigletEdit re-opens an existing banner for editing: the composer takes
// over with the banner's source text, and Enter replaces the shape in place.
func (m *appModel) startFigletEdit(s *model.Shape) {
	m.beginTransaction()
	m.figletPending = true
	m.figletBuf = s.Source
	m.figletCursor = len([]rune(s.Source))
	m.figletX, m.figletY = s.X, s.Y
	m.figletEditID = s.ID
	m.err = fmt.Sprintf("Editing figlet %q — Enter to update, Esc to cancel", s.Source)
}

// figletRunes returns the composer's buffer as runes.
func (m *appModel) figletRunes() []rune { return []rune(m.figletBuf) }

// endFigletComposition closes the composer and the transaction its placement
// click opened: the gesture — plus the banner it generated, or the shape a
// double-click edit replaced — is one undo step.
func (m *appModel) endFigletComposition() {
	m.commitTransaction()
	m.figletPending = false
	m.figletBuf = ""
	m.figletCursor = 0
	m.figletEditID = ""
}

// commitFigletBanner generates the banner the composer holds, at the anchor it
// was placed at: what Enter does, and what a click over the canvas accepts the
// composition into (see handleMouse). It replaces the shape a double-click edit
// is standing in for, hands a brand-new banner to the select tool, and closes
// the gesture's transaction. An empty buffer generates nothing and only ends
// the composition. It reports whether a banner was generated.
func (m *appModel) commitFigletBanner() bool {
	if m.figletBuf == "" {
		m.err = "Figlet: nothing to generate"
		m.endFigletComposition()
		return false
	}
	wasEdit := m.figletEditID != ""
	// Replacing an existing banner (double-click edit) removes the old shape
	// first so the edit updates it in place.
	if wasEdit {
		m.doc.RemoveShape(m.figletEditID)
		m.figletEditID = ""
	}
	banner := m.figlet.GenerateAt(m.figletBuf, m.figletX, m.figletY, m.doc)
	m.cv.EnsureSize()
	m.err = fmt.Sprintf("Generated %q banner (font: %s)", m.figletBuf, m.figlet.FontName())
	// The creation gesture is complete: hand the banner to the select tool so it
	// can be moved or resized right away, the same pattern the rectangle,
	// diamond and circle tools follow. A double-click edit starts in select mode
	// already, so it is left alone.
	if banner != nil && !wasEdit {
		m.handOffToSelect(banner)
	}
	m.endFigletComposition()
	return true
}

// handleFigletKey processes keys while a figlet banner is being composed. It is
// an ordinary text field: printable keys type at the caret, the arrow keys and
// Home/End move it, backspace and delete cut at it, Enter generates the banner,
// Escape cancels, and Tab cycles the font. The preview re-renders on every
// keystroke and font change, so font cycling is immediate.
func (m *appModel) handleFigletKey(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	ft := m.figlet
	key := msg.String()
	switch key {
	case "ctrl+c":
		m.figletPending = false
		m.quitting = true
		return m, tea.Quit
	case "enter":
		m.commitFigletBanner()
		return m, nil
	case "escape", "esc":
		m.endFigletComposition()
		m.err = "Figlet cancelled"
		return m, nil
	case "backspace", "ctrl+h":
		// Delete the character behind the caret and pull the rest left. Terminals
		// disagree on what Backspace sends (DEL or ^H); both mean backspace here.
		if r := m.figletRunes(); m.figletCursor > 0 && len(r) > 0 {
			at := clampCaret(m.figletCursor, len(r))
			m.figletBuf = string(append(r[:at-1], r[at:]...))
			m.figletCursor = at - 1
			m.figletStatus()
		}
		return m, nil
	case "delete", "ctrl+d":
		// Delete the character under the caret.
		if r := m.figletRunes(); len(r) > 0 {
			at := clampCaret(m.figletCursor, len(r))
			m.figletBuf = string(append(r[:at], r[at+1:]...))
			m.figletStatus()
		}
		return m, nil
	case "left", "ctrl+b":
		m.figletCursor = clampCaret(m.figletCursor-1, len(m.figletRunes()))
		return m, nil
	case "right", "ctrl+f":
		m.figletCursor = clampCaret(m.figletCursor+1, len(m.figletRunes()))
		return m, nil
	case "home", "ctrl+a":
		m.figletCursor = 0
		return m, nil
	case "end":
		m.figletCursor = len(m.figletRunes())
		return m, nil
	case "tab":
		ft.CycleFont()
		m.err = fmt.Sprintf("Figlet font: %s (type text, Enter to generate)", ft.FontName())
		return m, nil
	default:
		// Printable keys type at the caret. A key can carry more than one rune
		// (a fast burst of typing or a paste reaches the app as a single key
		// message), so every rune of it is inserted; a chord types nothing.
		typed := typedRunes(msg)
		if len(typed) == 0 {
			return m, nil
		}
		b := m.figletRunes()
		at := clampCaret(m.figletCursor, len(b))
		merged := make([]rune, 0, len(b)+len(typed))
		merged = append(merged, b[:at]...)
		merged = append(merged, typed...)
		merged = append(merged, b[at:]...)
		m.figletBuf = string(merged)
		m.figletCursor = at + len(typed)
		m.figletStatus()
		return m, nil
	}
}

// figletStatus puts the composer's current text in the status line. Cutting
// text leaves the banner preview nearly unchanged, so the status line is what
// tells the user what Enter would generate.
func (m *appModel) figletStatus() {
	m.err = fmt.Sprintf("Figlet: %q (font: %s, Enter to generate)", m.figletBuf, m.figlet.FontName())
}

func (m *appModel) handleMouse(msg tea.MouseMsg) (tea.Model, tea.Cmd) {
	// Terminal coordinates -> canvas-local coordinates -> world coordinates.
	hdr := m.headerH
	if hdr < headerRows {
		hdr = headerRows
	}
	sx, sy := msg.X, msg.Y-hdr
	if sx < 0 || sy < 0 {
		// The event landed in the tool bar. The wheel still scrolls the canvas
		// from there; a left press on a tool label activates that tool, which is
		// the same switch the tool's shortcut key performs. Everything else
		// (title, gaps, releases, other buttons) is dropped so a header click
		// never reaches the canvas or the active tool.
		if tea.MouseEvent(msg).IsWheel() && msg.Y >= 0 {
			m.scrollByWheel(msg)
		}
		if msg.Y >= 0 && msg.Y < hdr && msg.Action == tea.MouseActionPress && msg.Button == tea.MouseButtonLeft {
			key := m.toolAtHeader(msg.X, msg.Y)
			// Re-activating the current tool would restart an in-progress drag,
			// so clicking its own label changes nothing.
			if key != "" && (m.tm.Active() == nil || key != m.tm.Active().Key()) {
				m.tm.SetActive(key, m.doc)
				m.err = ""
			}
		}
		return m, nil
	}
	wx, wy := m.cv.ScreenToWorld(sx, sy)
	m.mouseX, m.mouseY = wx, wy

	if tea.MouseEvent(msg).IsWheel() {
		m.scrollByWheel(msg)
		return m, nil
	}

	// While the object inspector is open it owns the mouse: a press inside the
	// panel selects the row under the cursor or grabs its title row to drag the
	// panel, and a press outside dismisses it (click-out to close). Motion only
	// matters while the title is being dragged, so a stray drag behind the
	// dialog cannot move the shape being edited.
	if m.insp != nil {
		switch msg.Action {
		case tea.MouseActionPress:
			m.inspectorMousePress(sx, sy, msg.Button)
		case tea.MouseActionMotion:
			m.inspectorMouseMotion(sx, sy)
		case tea.MouseActionRelease:
			m.inspectorMouseRelease()
		}
		return m, nil
	}

	evt := tools.MouseEvent{X: wx, Y: wy, Button: mouseButton(msg.Button), Shift: msg.Shift, Alt: msg.Alt}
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

	// The figlet tool takes a click as "place the banner here", then keys type
	// the text (see handleFigletKey). A left click while text is already
	// composed accepts it instead of throwing it away: the banner is generated
	// where it was anchored — Enter's effect — the composer hands it to the
	// select tool, and the press then falls through to the shared press
	// handling below, which selects whatever was clicked (or starts a drag,
	// and double-clicks a shape to edit it). Only an empty buffer keeps the
	// old behaviour: the click simply re-anchors the placement.
	if ft, ok := active.(*tools.FigletTool); ok {
		if evt.Type == tools.MousePress && evt.Button == 0 && m.figletPending && m.figletBuf != "" {
			m.commitFigletBanner()
			// The press belongs to the select tool from here on: it is the tool
			// the composer handed over to, so the handling below has to see it
			// rather than the figlet tool captured above.
			active = m.tm.Active()
		} else {
			if evt.Type == tools.MousePress && evt.Button == 0 {
				m.beginTransaction()
				m.figletBuf = ""
				m.figletCursor = 0
				m.figletX, m.figletY = wx, wy
				m.figletEditID = ""
				m.figletPending = true
				m.err = fmt.Sprintf("Figlet at (%d,%d): type text, Enter to generate, click to accept, Esc to cancel (font: %s, Tab to cycle)",
					wx, wy, ft.FontName())
			}
			return m, nil
		}
	}

	// Double-clicking a shape in select mode edits it: figlet banners re-open
	// their composer, any other shape opens its text editor (like Monodraw).
	// Only presses count towards the double-click window, so a press that
	// follows a release at the same cell (e.g. grabbing a resize handle right
	// after drawing) is not mistaken for a double-click. A modified press
	// (Shift/Alt) never TRIGGERS the editor — repeated shift+clicks keep
	// toggling the selection — but it still records its click, so the plain
	// press right after a shift+click on the same cell is not mistaken for
	// the second half of a double-click either.
	if evt.Type == tools.MousePress && evt.Button == 0 {
		modified := evt.Shift || evt.Alt
		wasDouble := !modified && active.Key() == m.sel.Key() && m.isDoubleClick(wx, wy)
		m.lastClickTime = time.Now()
		m.lastClickX, m.lastClickY = wx, wy
		// Tools receive the flag so a double-click can do something different
		// from a single click (e.g. adding a connector waypoint).
		evt.Double = wasDouble
		if wasDouble {
			if s := tools.HitTest(m.doc, wx, wy); s != nil {
				if s.Source != "" {
					m.startFigletEdit(s)
					return m, nil
				}
				m.beginTransaction()
				m.tm.SetActive(m.text.Key(), m.doc)
				m.text.Begin(m.doc, s.ID)
				m.err = "Editing text — Enter for newline, Esc to finish"
				return m, nil
			}
		}
	}

	stroking := m.pencil.IsDrawing() || m.eraser.IsDrawing()
	if evt.Type == tools.MousePress {
		m.beginTransaction()
	}
	active.HandleMouse(evt, m.doc)

	switch evt.Type {
	case tools.MousePress, tools.MouseRelease:
		// Surface a tool complaint (a fill off the edge of the canvas, a
		// missing canvas) instead of silently doing nothing.
		if e := m.activeToolError(); e != "" {
			m.err = e
		}
	}

	// Arm the marching-ants animation for a lasso selection the gesture leaves
	// behind (see armMarchingAnts). The command has to ride out on EVERY return
	// path below: v0.4.5 armed here and then dropped the command on the release
	// path — the second armMarchingAnts call at the end returned nil because the
	// chain was already "pending", but no timer had actually been scheduled —
	// which left the lasso's box drawn yet frozen, its offset never advancing.
	antsCmd := m.armMarchingAnts()

	if evt.Type != tools.MouseRelease {
		return m, antsCmd
	}

	// Commit the press-to-release transaction to the undo history — unless the
	// press opened a text-editing session, which commits when it ends.
	if !m.text.Editing() {
		m.commitTransaction()
	}

	// A freehand stroke can reach outside the canvas; grow the canvas so the
	// cells stay scrollable to.
	if stroking {
		m.cv.EnsureSize()
		return m, antsCmd
	}

	// A drag finished with a shape tool hands the new shape over to the select
	// tool so it can be moved or resized right away.
	if s := m.rect.TakeCreated(); s != nil {
		m.handOffToSelect(s)
	}
	if s := m.diamond.TakeCreated(); s != nil {
		m.handOffToSelect(s)
	}
	if s := m.circle.TakeCreated(); s != nil {
		m.handOffToSelect(s)
	}
	if s := m.parallelogram.TakeCreated(); s != nil {
		m.handOffToSelect(s)
	}
	if s := m.subroutine.TakeCreated(); s != nil {
		m.handOffToSelect(s)
	}
	if s := m.cylinder.TakeCreated(); s != nil {
		m.handOffToSelect(s)
	}
	if s := m.hexagon.TakeCreated(); s != nil {
		m.handOffToSelect(s)
	}
	if s := m.trapezoid.TakeCreated(); s != nil {
		m.handOffToSelect(s)
	}
	// A completed connector drag hands over to the select tool too, with the
	// new connector selected so its corners and endpoints can be grabbed
	// right away — the same pattern the shape tools follow.
	if c := m.conn.TakeCreated(); c != nil {
		m.cv.EnsureSize()
		m.tm.SetActive(m.sel.Key(), m.doc)
		m.sel.SetSelectedConnector(c.ID)
	}
	// The hand-offs above select through the setters, which drop the lasso
	// origin — a created shape or connector is not a lasso selection and does
	// not animate. The only selection that can have armed a timer here is a
	// marquee finished by this very release, and its command is the one armed
	// above: it rides out unchanged instead of being re-armed (which would
	// return nil and lose it).
	return m, antsCmd
}

// handOffToSelect selects a freshly created shape and switches to the select
// tool so it can be moved or resized immediately.
func (m *appModel) handOffToSelect(s *model.Shape) {
	m.cv.EnsureSize()
	m.tm.SetActive(m.sel.Key(), m.doc)
	m.sel.SetSelected(s.ID)
}

// activeToolError returns the message of the active tool, if any. It is not
// always an error: the freehand tools also record the character they will draw
// next, which the status line shows so picking one is visible.
func (m *appModel) activeToolError() string {
	active := m.tm.Active()
	switch t := active.(type) {
	case *tools.PencilTool:
		return t.LastError()
	case *tools.EraserTool:
		return t.LastError()
	case *tools.FillTool:
		return t.LastError()
	case *tools.ConnectorTool:
		return t.LastError()
	}
	return ""
}

// wheelStep returns the number of cells a mouse wheel notch scrolls: roughly a
// tenth of the viewport, never less than one cell.
func wheelStep(viewportSize int) int {
	if step := viewportSize / 10; step > 1 {
		return step
	}
	return 1
}

// scrollByWheel scrolls the viewport by one wheel notch in the direction the
// event reports. It runs wherever the wheel lands, tool bar included.
func (m *appModel) scrollByWheel(msg tea.MouseMsg) {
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

	// Build the tool bar first: its wrapped height determines the canvas size,
	// so mouse coordinates and the viewport stay aligned on narrow terminals.
	lines := m.toolBarLines()
	m.headerH = len(lines)

	cw, ch := m.canvasSize()

	// Draw the document into a buffer covering the visible viewport. The
	// freehand layer goes in first so shapes composite on top of it.
	buf := render.NewCellBuffer(cw, ch)
	m.renderer.RenderCanvasFreehand(buf, m.cv)
	shifted := viewportShifted(m.doc, m.cv.ViewportX, m.cv.ViewportY)
	m.hideFigletEditTarget(shifted)
	m.renderer.RenderDocument(buf, shifted, m.selectedIDsForRender())
	m.paintSelectionHandles(buf, shifted)
	m.paintMultiSelectionBox(buf, shifted)
	// The rubber-band rectangle follows an in-progress drag-select.
	m.paintDragSelectRect(buf)
	// Grabbable connection points are marked under the connectors, so a line
	// and its arrowhead are never hidden by a point marker.
	m.paintConnectionPointHints(buf, shifted)
	// Focus mode hides every shape outside the selection: the render copy also
	// drops the connectors — and the labels riding them — that touch a hidden
	// shape, so nothing floats over the empty canvas (see
	// dropConnectorsAtHiddenShapes).
	if m.sel.FocusMode() {
		dropConnectorsAtHiddenShapes(shifted)
	}
	// Connectors are drawn on top of the shapes they link.
	m.renderer.RenderConnectors(buf, shifted)
	m.paintConnectorSelection(buf, shifted)
	m.paintConnectorPreview(buf)
	// Live preview of any shape tool's in-progress drag.
	for _, p := range []*model.Shape{m.rect.Preview(), m.diamond.Preview(), m.circle.Preview(), m.parallelogram.Preview(),
		m.subroutine.Preview(), m.cylinder.Preview(), m.hexagon.Preview(), m.trapezoid.Preview()} {
		if p == nil {
			continue
		}
		preview := p.Clone()
		preview.X -= m.cv.ViewportX
		preview.Y -= m.cv.ViewportY
		m.renderer.RenderShape(buf, preview, true)
	}
	m.paintFigletPreview(buf)
	m.paintTextCursor(buf)

	canvasOut := buf.Render()

	// The help overlay is composited over the canvas, not appended below it,
	// so it floats above the drawing like a dialog.
	if m.help.Visible() {
		canvasOut = overlayBlock(canvasOut, m.help.Render(), cw)
	}

	// Modal dialogs (the filename prompts and the quit confirmation) are
	// composited after the help overlay so they sit on top of it.
	if modal := m.modalBlock(); modal != "" {
		canvasOut = overlayBlock(canvasOut, modal, cw)
	}

	// The object inspector floats over the canvas like the other dialogs, but at
	// its own position rather than centred: it opens beside the object it edits
	// so it never covers it, and move mode slides it from there.
	if insp := m.inspectorBlock(); insp != "" {
		x, y := m.inspectorPosition(insp)
		canvasOut = overlayBlockAt(canvasOut, insp, x, y, cw)
	}

	var sb strings.Builder
	for _, l := range lines {
		sb.WriteString(l)
		sb.WriteByte('\n')
	}
	sb.WriteString(canvasOut)
	sb.WriteString(m.statusBar(cw))

	return sb.String()
}

// overlayBlock draws block over base, centred horizontally and vertically.
// Both are newline-separated text; base lines are edited in place at
// display-column boundaries so their ANSI styling survives. When the block is
// taller than the canvas it is pinned to the top and clipped.
func overlayBlock(base, block string, canvasW int) string {
	blockLines := strings.Split(block, "\n")
	baseLines := strings.Split(base, "\n")
	blockW := overlayBlockWidth(blockLines)

	startX := (canvasW - blockW) / 2
	if startX < 0 {
		startX = 0
	}
	// Centre vertically when the block fits; otherwise pin to the top.
	topY := 0
	if len(blockLines) <= len(baseLines) {
		topY = (len(baseLines) - len(blockLines)) / 2
	}
	return overlayBlockAt(base, block, startX, topY, canvasW)
}

// overlayBlockWidth is the display width of a block: that of its widest row.
func overlayBlockWidth(blockLines []string) int {
	blockW := 0
	for _, l := range blockLines {
		if w := lipgloss.Width(l); w > blockW {
			blockW = w
		}
	}
	return blockW
}

// overlayBlockAt draws block over base with its top-left corner at canvas
// column x and row y. It is the positioning primitive the object inspector
// composites with: the dialog has to sit beside the object it edits rather than
// over it, so its place is chosen instead of centred. Rows and columns above or
// left of the canvas are clipped, and a block taller than the canvas is cut off
// at the bottom, exactly as overlayBlock does.
func overlayBlockAt(base, block string, x, y, canvasW int) string {
	baseLines := strings.Split(base, "\n")
	blockLines := strings.Split(block, "\n")
	blockW := overlayBlockWidth(blockLines)
	if x < 0 {
		x = 0
	}

	for bi, bl := range blockLines {
		row := y + bi
		if row < 0 {
			continue // above the canvas
		}
		if row >= len(baseLines) {
			break // taller than the canvas: clip it
		}
		baseLines[row] = spliceLine(baseLines[row], x, blockW, bl)
	}
	return strings.Join(baseLines, "\n")
}

// spliceLine replaces the display columns [start, start+width) of line with
// replacement. Cut points are chosen at display-column boundaries so escape
// sequences are never split. Canvas rows are right-trimmed, so a row very often
// ends before `start`: it is padded out with spaces first, which keeps every
// column of an overlay on the same screen column on every row instead of
// starting wherever the row happened to end.
func spliceLine(line string, start, width int, replacement string) string {
	// Byte offset of display column `start`.
	off := displayOffset(line, start)
	offEnd := displayOffset(line, start+width)
	if off < 0 {
		// The row ends at or before `start`; pad it up to `start` so the
		// replacement still begins in the right column.
		return padLineTo(line, start) + replacement
	}
	if offEnd < 0 {
		// The row ends inside the replaced region: keep only the part before
		// `start`.
		offEnd = len(line)
	}
	return line[:off] + replacement + line[offEnd:]
}

// skipEscape returns the byte index just past the escape sequence that starts
// at s[i] (which must hold 0x1b).
func skipEscape(s string, i int) int {
	j := i + 1
	for j < len(s) && !((s[j] >= 'a' && s[j] <= 'z') || (s[j] >= 'A' && s[j] <= 'Z')) {
		j++
	}
	if j < len(s) {
		j++
	}
	return j
}

// displayWidth returns the number of display columns s occupies, skipping ANSI
// escape sequences. Canvas cells carry per-cell SGR codes, so a row's byte
// length says nothing about where its last column sits.
func displayWidth(s string) int {
	w := 0
	for i := 0; i < len(s); {
		if s[i] == 0x1b {
			i = skipEscape(s, i)
			continue
		}
		r, size := decodeRuneAt(s, i)
		w += runeDisplayWidth(r)
		i += size
	}
	return w
}

// padLineTo appends spaces until s occupies at least col display columns.
func padLineTo(s string, col int) string {
	n := col - displayWidth(s)
	if n <= 0 {
		return s
	}
	pad := strings.Repeat(" ", n)
	// A row can end on a colour code with no text after it (a run of coloured
	// trailing spaces is right-trimmed away, leaving the SGR sequence behind),
	// so reset before padding or the padding inherits that colour.
	if i := strings.LastIndexByte(s, 0x1b); i >= 0 && skipEscape(s, i) == len(s) {
		return s + ansiResetSeq + pad
	}
	return s + pad
}

// displayOffset returns the byte index of display column col in s, or -1 when
// col is beyond the end of s.
func displayOffset(s string, col int) int {
	if col <= 0 {
		return 0
	}
	w := 0
	for i := 0; i < len(s); {
		if s[i] == 0x1b {
			i = skipEscape(s, i)
			continue
		}
		r, size := decodeRuneAt(s, i)
		rw := runeDisplayWidth(r)
		if w+rw > col {
			return i
		}
		w += rw
		i += size
	}
	return -1
}

func decodeRuneAt(s string, i int) (rune, int) {
	for j := i; j < len(s); j++ {
		b := s[j]
		switch {
		case b&0xF0 == 0xF0:
			return '�', 4
		case b&0xE0 == 0xE0:
			return '�', 3
		case b&0xC0 == 0xC0:
			return '�', 2
		default:
			return rune(b), 1
		}
	}
	return '�', 1
}

func runeDisplayWidth(r rune) int {
	// Only ASCII and box-drawing glyphs appear on the canvas; both are one
	// column wide. Wide CJK input is not part of the drawing surface.
	if r == 0 {
		return 0
	}
	return 1
}

// selectedID returns the ID of the selected shape, or "". While a text edit is
// in progress the edited shape is reported too, so it is drawn with the
// selection highlight: that is a visible cue that the object is being edited.
// With a multi-selection this is the first selected shape; the resize handle
// and text-edit cue attach to it.
func (m *appModel) selectedID() string {
	if s := m.text.Shape(m.doc); s != nil {
		return s.ID
	}
	if s := m.sel.Selected(m.doc); s != nil {
		return s.ID
	}
	return ""
}

// selectedIDsForRender returns the IDs of every shape that should be drawn
// with the selection highlight: the whole select-tool selection (so every
// member of a multi-selection is highlighted, not just the first), plus the
// shape being text-edited, which is highlighted as a cue that it is being
// edited.
func (m *appModel) selectedIDsForRender() []string {
	ids := append([]string(nil), m.sel.SelectedIDs()...)
	if s := m.text.Shape(m.doc); s != nil {
		ids = append(ids, s.ID)
	}
	return ids
}

// paintSelectionHandles marks the resize handle (bottom-right corner) of the
// selected shape so it is visible and grabbable with the select tool.
func (m *appModel) paintSelectionHandles(buf *render.CellBuffer, shifted *model.Document) {
	handle := '◆'
	if model.ASCIIOnly() {
		handle = '+'
	}
	for i := range shifted.Shapes {
		s := &shifted.Shapes[i]
		if s.ID != m.selectedID() || s.Hidden {
			continue
		}
		hx, hy := s.X+s.Width-1, s.Y+s.Height-1
		buf.Set(hx, hy, render.Cell{Rune: handle, FGColor: render.ColorSelectionHandle})
	}
}

// paintMultiSelectionBox draws an animated dashed bounding box around a LASSO
// selection: every shape the marquee grabbed, one or many, inside one box. The
// box belongs to marquee selections alone — a plain click highlights its
// selection without one (see armMarchingAnts and SelectTool.Lassoed) — and a
// lasso that clips one member of a group gets the box around the WHOLE group,
// because the select tool expands the selection to every group member before
// the frame is rendered. The dashes "march" around the box using the antsOffset
// counter, which advances each animation tick. The four corners carry a '+'
// instead of a dash fragment: fixed corner anchors keep the box readable while
// its edges crawl.
func (m *appModel) paintMultiSelectionBox(buf *render.CellBuffer, shifted *model.Document) {
	if len(m.sel.SelectedIDs()) == 0 || !m.sel.Lassoed() {
		return
	}
	// The union bounds of every selected shape, measured in the viewport-shifted
	// copy the shapes are drawn from. Nothing selected that is still on the
	// document (everything deleted or hidden) leaves the box undrawn.
	minX, minY, maxX, maxY, ok := m.sel.SelectionBounds(shifted)
	if !ok {
		return
	}
	m.renderer.RenderMarchingBox(buf, minX, minY, maxX, maxY, m.antsOffset)
	// The corners are drawn over whatever dash fragment the animation happens
	// to leave there, so they never blink out between frames.
	corner := render.Cell{Rune: '+', FGColor: render.ColorSelectionHandle}
	bx0, by0, bx1, by1 := minX-1, minY-1, maxX+1, maxY+1
	buf.Set(bx0, by0, corner)
	buf.Set(bx1, by0, corner)
	buf.Set(bx0, by1, corner)
	buf.Set(bx1, by1, corner)
}

// paintDragSelectRect draws the rubber-band rectangle while a drag-select is
// in progress: a solid outline around the region being dragged, so the user
// can see what the selection will cover before releasing. The rectangle is
// reported in world coordinates by the select tool; it is shifted into screen
// space here. Out-of-buffer cells are clipped by CellBuffer.Set.
func (m *appModel) paintDragSelectRect(buf *render.CellBuffer) {
	if !m.sel.IsSelecting() {
		return
	}
	x0, y0, x1, y1 := m.sel.SelectionRect()
	// World -> screen.
	x0 -= m.cv.ViewportX
	y0 -= m.cv.ViewportY
	x1 -= m.cv.ViewportX
	y1 -= m.cv.ViewportY
	horiz, vert := '─', '│'
	tl, tr, bl, br := '┌', '┐', '└', '┘'
	if model.ASCIIOnly() {
		horiz, vert = '-', '|'
		tl, tr, bl, br = '+', '+', '+', '+'
	}
	cell := render.Cell{FGColor: render.ColorSelectionHandle}
	// Horizontal edges.
	cell.Rune = horiz
	for x := x0; x <= x1; x++ {
		buf.Set(x, y0, cell)
		buf.Set(x, y1, cell)
	}
	// Vertical edges.
	cell.Rune = vert
	for y := y0; y <= y1; y++ {
		buf.Set(x0, y, cell)
		buf.Set(x1, y, cell)
	}
	// Corners last, so they are never overwritten by an edge.
	cell.Rune = tl
	buf.Set(x0, y0, cell)
	cell.Rune = tr
	buf.Set(x1, y0, cell)
	cell.Rune = bl
	buf.Set(x0, y1, cell)
	cell.Rune = br
	buf.Set(x1, y1, cell)
}

// figletCaretColumn returns the banner column the composer's caret sits in:
// the width the text before the caret already occupies, measured with the
// font's real layout. The old estimate charged every character one cell plus
// the letter spacing, which drifted further from the banner the more the font
// kerned: the per-character advance widths vary, and an estimate that overshoots
// pads the preview with blank columns to the right of the text. Before anything
// is typed the caret sits at the start of the placeholder.
func figletCaretColumn(text string, at int, placeholder bool, font *figlet.Font) int {
	if placeholder {
		at = 0
	}
	return font.CaretColumn(text, at)
}

// hideFigletEditTarget takes the banner a double-click re-edit is standing in
// for out of the frame, so the live preview (see paintFigletPreview) stands in
// for it exactly as it does when a banner is composed from scratch. Left drawn
// underneath, the old banner keeps showing the glyphs the composer just cut —
// the preview box only covers the part of it the new text still occupies — so
// cutting text looks like it did nothing until Enter replaces the shape. The
// document keeps the shape: cancelling with Esc puts it back untouched.
func (m *appModel) hideFigletEditTarget(shifted *model.Document) {
	if !m.figletPending || m.figletEditID == "" {
		return
	}
	if s := shifted.GetShape(m.figletEditID); s != nil {
		s.Hidden = true
	}
}

// paintFigletPreview draws a live preview of the banner being composed: a
// dashed placeholder box sized to the current text, with the banner rendered
// inside it. It re-renders on every keystroke and on font changes, so cycling
// fonts gives immediate visual feedback.
func (m *appModel) paintFigletPreview(buf *render.CellBuffer) {
	if !m.figletPending {
		return
	}
	dash := '·'
	if model.ASCIIOnly() {
		dash = '.'
	}

	// The preview shows what has been typed; before the first keystroke it
	// shows a placeholder so the anchor position is visible.
	previewText := m.figletBuf
	placeholder := previewText == ""
	if placeholder {
		previewText = "text"
	}

	banner := m.figlet.Generate(previewText)
	lines := strings.Split(banner, "\n")
	w := 0
	for _, l := range lines {
		if lw := lipgloss.Width(l); lw > w {
			w = lw
		}
	}

	// The caret's column follows the composer's caret index, measured with the
	// font's real layout: the width the text before the caret already occupies.
	// The old per-character estimate overshot the kerned banner and padded the
	// preview with blank columns to the right of the text.
	caretCol := figletCaretColumn(previewText, m.figletCursor, placeholder, m.figlet.Font())
	// The caret never sits past the banner's right edge: the layout's trailing
	// separator columns are blank, and a caret beyond the ink would pad the
	// preview with blank columns to the right of the text.
	if caretCol > w {
		caretCol = w
	}
	// The box has to be wide enough to hold the caret, or the caret would be
	// drawn on the border (or past it). With the real column this only ever
	// widens the box by the caret's own cell — at most one column past the
	// banner's right edge.
	if w < caretCol+1 {
		w = caretCol + 1
	}
	// A banner of nothing but spaces trims to zero columns; keep the box at
	// least one column wide so the caret has a cell of its own.
	if w < 1 {
		w = 1
	}

	x0 := m.figletX - m.cv.ViewportX - 1
	y0 := m.figletY - m.cv.ViewportY - 1
	h := len(lines) + 2
	w += 2

	// Dashed placeholder box around the preview.
	dashCell := render.Cell{Rune: dash, FGColor: render.ColorSelectionHandle}
	for x := x0; x < x0+w; x++ {
		if (x-x0)%2 == 0 {
			buf.Set(x, y0, dashCell)
			buf.Set(x, y0+h-1, dashCell)
		}
	}
	for y := y0; y < y0+h; y++ {
		if (y-y0)%2 == 0 {
			buf.Set(x0, y, dashCell)
			buf.Set(x0+w-1, y, dashCell)
		}
	}

	// The banner itself: dimmed while it is just the placeholder, in the
	// banner colour once real text has been typed.
	fg := "240"
	if !placeholder {
		fg = "205"
	}
	for i, l := range lines {
		for j, r := range []rune(l) {
			buf.Set(x0+1+j, y0+1+i, render.Cell{Rune: r, FGColor: fg})
		}
	}

	// The caret shows where the next keystroke lands. It rides the lowest banner
	// row that carries art — the row the eye reads the banner off — at the
	// column the caret index maps to, so the arrow keys move it on screen.
	cx, cy := x0+1+caretCol, y0+1
	if !placeholder {
		for i, l := range lines {
			last := -1
			for j, r := range []rune(l) {
				if r != ' ' {
					last = j
				}
			}
			if last < 0 {
				continue
			}
			cy = y0 + 1 + i
		}
	}
	// Keep the caret inside the box: a banner line as wide as the box would
	// otherwise push it onto the border.
	if cx > x0+w-2 {
		cx = x0 + w - 2
	}
	caret := render.Cell{}
	setCaretCell(&caret)
	buf.Set(cx, cy, caret)
}

// paintConnectionPointHints marks the connection points of every visible shape
// while the connector tool is active. The point under the pointer is drawn as
// the active one.
func (m *appModel) paintConnectionPointHints(buf *render.CellBuffer, shifted *model.Document) {
	t, ok := m.tm.Active().(*tools.ConnectorTool)
	if !ok {
		return
	}
	hoverID, hoverPoint, hovered := t.Hover()
	for i := range shifted.Shapes {
		s := &shifted.Shapes[i]
		idx := -1
		if hovered && s.ID == hoverID {
			idx = hoverPoint
		}
		m.renderer.RenderConnectionPoints(buf, s, idx)
	}
}

// paintConnectorPreview draws the connector being dragged, following the
// pointer. It does nothing when no drag is in progress.
func (m *appModel) paintConnectorPreview(buf *render.CellBuffer) {
	t, ok := m.tm.Active().(*tools.ConnectorTool)
	if !ok {
		return
	}
	path := t.PreviewPath(m.doc)
	if len(path) < 2 {
		return
	}
	screen := make([]connector.Pt, len(path))
	for i, p := range path {
		screen[i] = connector.Pt{X: p.X - m.cv.ViewportX, Y: p.Y - m.cv.ViewportY}
	}
	start, end := t.Arrows()
	m.renderer.RenderConnectorPath(buf, screen, t.Style(), start, end, "")
}

// paintConnectorSelection highlights the connector selection: EVERY selected
// connector's path is redrawn in the selection colour with its label on top (a
// lasso can collect several lines, and each has to read as selected), and the
// primary one — the first of the selection — additionally gets grabbable
// markers on its endpoints and the corners of its drawn route (an endpoint that
// carries an arrow head is marked by that head, so the arrow state stays
// visible), because only it can be reshaped or re-attached by dragging. An
// endpoint drag shows where it would re-attach.
func (m *appModel) paintConnectorSelection(buf *render.CellBuffer, shifted *model.Document) {
	for _, id := range m.sel.SelectedConnectorIDs() {
		m.paintConnectorHighlight(buf, shifted, id)
	}
	conn := m.sel.GetConnector(m.doc)
	if conn == nil {
		return
	}
	// Everything below paints into a screen-space buffer, so the connector has
	// to be read from the viewport-shifted copy too: its waypoints are absolute
	// world coordinates and the shapes it links have already been translated.
	// Mixing the unshifted connector with the shifted document shears the
	// highlight away from the line it is highlighting.
	if sc := shifted.GetConnector(conn.ID); sc != nil {
		conn = sc
	} else if m.sel.FocusMode() {
		// Focus mode filtered the connector out of the render copy because an
		// endpoint shape is hidden: the line and its highlight are gone with
		// it, and the unshifted fallback above would draw from stale world
		// coordinates.
		return
	}
	path := render.ConnectorPath(conn, shifted)
	// Endpoint drag: draw the live route from the fixed endpoint to the cursor
	// (or its snap target) so the line follows the drag, like the connector
	// tool's creation preview. Drawn under the markers so the grabbable
	// endpoint, waypoint, and snap markers stay on top.
	if m.sel.IsConnectorDragging() {
		if previewPath := m.sel.ConnectorDragPreviewPath(m.doc); len(previewPath) >= 2 {
			screen := make([]connector.Pt, len(previewPath))
			for i, p := range previewPath {
				screen[i] = connector.Pt{X: p.X - m.cv.ViewportX, Y: p.Y - m.cv.ViewportY}
			}
			m.renderer.RenderConnectorPath(buf, screen, conn.Style, false, false, render.ColorSelected)
		}
	}
	// Endpoint markers: grabbable to re-attach. Where the connector carries an
	// arrow head, the head is redrawn at the cell the route renderer draws it
	// on — on the line next to the border when the route ends on the shape —
	// so cycling the arrows with 'a' keeps the arrow state visible and the
	// head is never counted or drawn twice.
	for _, ref := range []struct {
		shapeID string
		point   int
		atStart bool
		arrow   bool
	}{
		{conn.FromShape, conn.FromPoint, true, conn.ArrowStart},
		{conn.ToShape, conn.ToPoint, false, conn.ArrowEnd},
	} {
		s := shifted.GetShape(ref.shapeID)
		if s == nil {
			continue
		}
		x, y := s.ConnectionPointWorldPos(ref.point)
		buf.Set(x, y, render.Cell{Rune: 'o', FGColor: render.ColorSelected})
		if ref.arrow {
			if head := render.ArrowHeadRune(path, ref.atStart); head != 0 {
				if hp, ok := m.renderer.RouteArrowHead(path, ref.atStart, s); ok {
					buf.Set(hp.X, hp.Y, render.Cell{Rune: head, FGColor: render.ColorSelected})
				}
			}
		}
	}
	// Corner markers: drag to re-route. EVERY corner of the drawn route is a
	// grab handle — stored waypoints and router-computed bends alike (a bend
	// the user drags is captured into the waypoint list on the press, see
	// the select tool's beginCornerDrag) — so the markers cover the whole
	// set, not just the stored waypoints. The '+' glyph is the waypoint
	// marker this painting has always used and stays pure ASCII, so corner
	// handles read the same in plain-ASCII mode.
	marked := make(map[connector.Pt]bool, len(conn.Waypoints)+4)
	for _, wp := range conn.Waypoints {
		p := connector.Pt{X: wp.X, Y: wp.Y}
		marked[p] = true
		buf.Set(p.X, p.Y, render.Cell{Rune: '+', FGColor: render.ColorSelected})
	}
	for _, c := range render.ConnectorCorners(path) {
		if marked[c] {
			continue
		}
		buf.Set(c.X, c.Y, render.Cell{Rune: '+', FGColor: render.ColorSelected})
	}
	// Endpoint drag preview: show the connection point it would snap to.
	if x, y, ok := m.sel.ConnectorDragPreview(); ok {
		buf.Set(x-m.cv.ViewportX, y-m.cv.ViewportY, render.Cell{Rune: '*', FGColor: render.ColorSelected})
	}
}

// paintConnectorHighlight redraws one selected connector's route in the
// selection colour over the normal render, composited against the endpoint
// shapes' borders so the highlight keeps the clean tees and on-line arrowheads
// of the normal render. The connector is read from the viewport-shifted copy:
// its waypoints are absolute world coordinates and the shapes it links have
// already been translated, so mixing the two shears the highlight away from the
// line it is highlighting. A connector the render copy dropped — focus mode
// hides the connectors that touch a shape outside the selection — is simply not
// highlighted; there is no line left to highlight.
//
// The repaint covers the cells the batch render's label pass drew the label on,
// so the label goes back on top here — in the selection colour, like the line it
// rides on — instead of vanishing while the connector is selected, or staying
// hidden after the label editor applies a new one while it stays selected.
func (m *appModel) paintConnectorHighlight(buf *render.CellBuffer, shifted *model.Document, id string) {
	conn := shifted.GetConnector(id)
	if conn == nil {
		return
	}
	path := render.ConnectorPath(conn, shifted)
	if len(path) < 2 {
		return
	}
	m.renderer.RenderConnectorPathBetween(buf, path, conn.Style, conn.ArrowStart, conn.ArrowEnd, render.ColorSelected,
		shifted.GetShape(conn.FromShape), shifted.GetShape(conn.ToShape))
	m.renderer.RenderConnectorLabel(buf, path, conn.Label, render.ColorSelected)
}

// paintTextCursor marks the cell under the editing caret so the user can see
// where the next character lands.
func (m *appModel) paintTextCursor(buf *render.CellBuffer) {
	s := m.text.Shape(m.doc)
	if s == nil {
		return
	}
	cur := m.text.Cursor()
	// renderContent applies two offsets to the text — the alignment pad that
	// centres it horizontally and the centring that positions the content block
	// vertically — so the caret has to apply both too, or it lands on the
	// padding instead of on the text.
	x, y, ok := render.ContentCell(s, cur.Line, cur.Col)
	if !ok {
		return
	}
	x -= m.cv.ViewportX
	y -= m.cv.ViewportY
	cell, ok := buf.Get(x, y)
	if !ok {
		return
	}
	setCaretCell(&cell)
	buf.Set(x, y, cell)
}

// setCaretCell draws a cell as the editing caret: inverted colours, the
// technique standing in for the reverse-video flag the cell buffer lacks. The
// cell the caret lands on is usually blank (after the last typed character),
// and an inverted space is a black block that disappears on a dark terminal,
// so a block glyph is substituted to keep the caret visible.
func setCaretCell(c *render.Cell) {
	if c.Rune == ' ' || c.Rune == 0 {
		c.Rune = caretBlockRune()
	}
	c.FGColor, c.BGColor = cursorBG, cursorFG
}

// caretBlockRune returns the glyph filling an empty caret cell: a full block on
// a Unicode terminal, a hash when only ASCII is drawn.
func caretBlockRune() rune {
	if model.ASCIIOnly() {
		return '#'
	}
	return '█'
}

// viewportShifted returns a copy of the document translated so that the
// viewport origin lands on (0,0).
//
// Connector waypoints move with the shapes. They are absolute world
// coordinates, and a verbatim (mermaid-imported) route is drawn through them
// as-is, so leaving them at their old position detaches the line from the box
// it links the moment the viewport scrolls. The further the viewport has
// moved, the more the routes shear away from the drawing.
func viewportShifted(doc *model.Document, vx, vy int) *model.Document {
	d := doc.Clone()
	for i := range d.Shapes {
		d.Shapes[i].X -= vx
		d.Shapes[i].Y -= vy
	}
	for i := range d.Connectors {
		for j := range d.Connectors[i].Waypoints {
			d.Connectors[i].Waypoints[j].X -= vx
			d.Connectors[i].Waypoints[j].Y -= vy
		}
	}
	return d
}

// dropConnectorsAtHiddenShapes removes, in place, every connector of the
// document that does not end on two visible shapes. Focus mode (Shift+F) hides
// all shapes outside the selection; the renderer draws connectors regardless
// of the Hidden flag, so without this pass the lines and the labels riding
// them would keep floating over the canvas where their shapes used to be.
// What survives is exactly the set focus mode promises: the connectors and
// labels between the shapes that stay visible. The document handed in is the
// per-frame render copy (see viewportShifted), so mutating it is safe.
func dropConnectorsAtHiddenShapes(doc *model.Document) {
	kept := doc.Connectors[:0]
	for _, c := range doc.Connectors {
		from, to := doc.GetShape(c.FromShape), doc.GetShape(c.ToShape)
		if from == nil || to == nil || from.Hidden || to.Hidden {
			continue
		}
		kept = append(kept, c)
	}
	doc.Connectors = kept
}

// toolBarSpan locates one tool bar segment in the wrapped tool bar: the
// terminal row it is painted on and the half-open cell range [colStart, colEnd)
// it covers. toolKey is "" for the "tdraw" title, which selects no tool.
type toolBarSpan struct {
	toolKey  string
	row      int
	colStart int
	colEnd   int
}

// toolBarLines builds the tool bar, wrapping it across as many terminal rows
// as the labels need so every tool stays visible on narrow terminals. The
// number of lines is the header height: canvasSize and handleMouse rely on it.
func (m *appModel) toolBarLines() []string {
	lines, _ := m.toolBarLayout()
	return lines
}

// toolBarLayout builds the tool bar and reports where every segment landed, so
// a mouse click can be mapped back to the tool label it hits (see
// toolAtHeader). Wrapping is the same walk the rendered lines come from, and it
// has to mirror it exactly: the first row is preceded by a space, so its
// segments start one cell in, while a wrapped row starts at cell 0.
func (m *appModel) toolBarLayout() ([]string, []toolBarSpan) {
	width := m.winW
	if width < 20 {
		width = 20
	}

	type segment struct {
		text    string
		w       int
		toolKey string // "" for the title segment
	}
	segs := make([]segment, 0, len(m.tm.Tools())+1)
	segs = append(segs, segment{text: titleStyle.Render("tdraw"), w: lipgloss.Width(titleStyle.Render("tdraw"))})
	for _, t := range m.tm.Tools() {
		label := fmt.Sprintf("%s:%s", t.Key(), t.Name())
		var s segment
		if m.tm.Active() != nil && t.Key() == m.tm.Active().Key() {
			s.text = activeStyle.Render("[" + label + "]")
		} else {
			s.text = dimStyle.Render(label)
		}
		s.w = lipgloss.Width(s.text)
		s.toolKey = t.Key()
		segs = append(segs, s)
	}

	gapW := lipgloss.Width(toolBarGap)
	var lines []string
	var spans []toolBarSpan
	var cur strings.Builder
	cur.WriteString(" ")
	curW := 1 // leading space, painted above so cells and spans agree
	row := 0
	for i, s := range segs {
		if i > 0 {
			if curW+gapW+s.w > width {
				lines = append(lines, cur.String())
				cur.Reset()
				curW = 0
				row++
			} else {
				cur.WriteString(toolBarGap)
				curW += gapW
			}
		}
		spans = append(spans, toolBarSpan{toolKey: s.toolKey, row: row, colStart: curW, colEnd: curW + s.w})
		cur.WriteString(s.text)
		curW += s.w
	}
	if curW > 0 {
		lines = append(lines, cur.String())
	}
	if len(lines) == 0 {
		lines = append(lines, "")
	}
	return lines, spans
}

// toolAtHeader returns the key of the tool whose label covers terminal cell
// (x, y), counted from the top of the window, or "" when that cell holds the
// title, a gap, or nothing at all.
func (m *appModel) toolAtHeader(x, y int) string {
	if x < 0 || y < 0 {
		return ""
	}
	_, spans := m.toolBarLayout()
	for _, s := range spans {
		if s.row == y && x >= s.colStart && x < s.colEnd {
			return s.toolKey
		}
	}
	return ""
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
	if n := m.cv.CellCount(); n > 0 {
		extra += fmt.Sprintf(" | cells:%d", n)
	}
	// An untitled mermaid import keeps its source visible as a reference; the
	// source is not the save target (ctrl+s prompts), so this must not read as
	// "this file will be saved".
	if m.importedFrom != "" && m.doc.Filename == "" {
		extra += fmt.Sprintf(" | imported from %s", m.importedFrom)
	}
	switch t := m.tm.Active().(type) {
	case *tools.PencilTool:
		char, _, _ := t.Style()
		extra += " | " + tools.DrawCharStatus("draw", char)
	case *tools.EraserTool:
		extra += fmt.Sprintf(" | erased %d cells", t.CellsErased())
	case *tools.FillTool:
		char, _, _ := t.Style()
		extra += " | " + tools.DrawCharStatus("fill", char)
	case *tools.ConnectorTool:
		if t.IsDrawing() {
			extra += " | connecting..."
		} else {
			extra += fmt.Sprintf(" | %s %s", t.Style(), t.Router())
		}
	}

	// The tool bar already lists every tool and its key, so the status bar
	// only carries contextual hints; without one it stays empty.
	hint := ""
	if t, ok := m.tm.Active().(*tools.ConnectorTool); ok {
		hint = "drag between dots, sh+click edge adds a point, d style, s router, a arrows, esc cancel"
		if t.IsDrawing() {
			hint = "release on a connection point to finish, esc cancels"
		}
	}
	if s := m.text.Shape(m.doc); s != nil {
		extra += fmt.Sprintf(" | text %dx%d align:%s", s.Width, s.Height, s.TextAlign)
		hint = "type to edit, enter newline, esc done, ctrl+l align, ctrl+c quit"
	}
	if conn := m.sel.GetConnector(m.doc); conn != nil {
		hint = "connector: drag end to re-attach, drag corner to reshape, dbl-click line to add waypoint, a arrows, del deletes"
		if m.sel.IsConnectorDragging() {
			hint = "release on a connection point to re-attach"
		}
		extra += fmt.Sprintf(" | conn %d waypoints", len(conn.Waypoints))
		// A lasso collects several lines at once: say how many, so the
		// selection is visible in the status bar and not only on screen.
		if n := len(m.sel.SelectedConnectorIDs()); n > 1 {
			extra += fmt.Sprintf(" | %s selected", connectorCount(n))
		}
	}
	if m.insp != nil {
		hint = "inspector: up/down row, left/right adjust, enter pick/close, esc close"
		if m.insp.connID != "" {
			hint = "inspector: up/down row, left/right adjust, enter edit label/delete/close, esc close"
		}
		if m.insp.moving {
			hint = "inspector: move mode — arrows slide the panel, m resumes editing"
		}
	}
	mode := "ext"
	if model.ASCIIOnly() {
		mode = "ascii"
	}
	dirty := ""
	if m.doc.Dirty {
		dirty = "*"
	}
	hintPart := ""
	if hint != "" {
		hintPart = " | " + hint
	}
	line := fmt.Sprintf(" %s%s | %s | %d,%d | shapes:%d%s%s ",
		tool, dirty, mode, m.mouseX, m.mouseY, len(m.doc.Shapes), extra, hintPart)
	if m.err != "" {
		line = m.err
	}
	// An open filename prompt is a modal dialog (see modalBlock), not status
	// text; a message from a failed attempt (e.g. a save error) still surfaces
	// here through m.err above so the name can be corrected.
	if pad := cw - lipgloss.Width(line); pad > 0 {
		line += strings.Repeat(" ", pad)
	}
	return statusStyle.Render(line)
}

// version is the current release. It is shown by --version and by the help
// overlay (which reads it from the app model).
const version = "0.4.5"

// usageText is the usage message printed for --help and for a bad command line.
const usageText = `tdraw ` + version + ` - ASCII drawing TUI

usage:
  tdraw [file]           start with a new or existing drawing
  tdraw --export <file>  render <file> to plain text and exit, without
                         starting the TUI (accepts .tdraw and .mmd files;
                         the file may also be given as the positional arg)
  tdraw --ascii          flatten the drawing to pure ASCII, with no box
                         or unicode glyphs (companion of --export; also
                         sets the drawing mode when starting the TUI)
  tdraw -o <path>        with --export: write the export to <path>
                         instead of stdout
  tdraw --help, -h       show this help
  tdraw --version, -v    print version and exit

file formats:
  .tdraw                 native format (shapes, connectors, groups)
  .mmd, .mermaid         mermaid diagram (flowchart, sequence, architecture)

examples:
  tdraw                        start a new empty drawing
  tdraw mywork.tdraw           load an existing drawing
  tdraw diagram.mmd            import a mermaid diagram
  tdraw --export diagram.mmd   export a mermaid diagram as plain text
  tdraw --export --ascii mywork.tdraw -o mywork.txt
                               ASCII-only export of a drawing to a file

`

// cliFlags holds the command-line flags parsed out of os.Args[1:]; the
// positional file argument is returned separately by parseArgs.
type cliFlags struct {
	usage       bool // --help / -h: print usageText and exit
	versionFlag bool // --version / -v: print version and exit
	export      bool // --export: render the drawing to plain text and exit
	exportPath  string
	// file passed to --export itself; it may also arrive as the positional
	// argument, which parseArgs folds into this field.
	ascii   bool   // --ascii: flatten glyphs to pure ASCII
	outPath string // -o: write the export to this file instead of stdout
}

// parseArgs interprets tdraw's command-line arguments (os.Args[1:]):
//
//   - no positional argument: path is "" and the app starts with an empty
//     document;
//   - --help or -h: flags.usage is true (print usageText to stdout, exit 0);
//   - --version or -v: flags.versionFlag is true (print version, exit 0);
//   - --export [file]: flags.export is true; the file may follow the flag
//     directly or be the sole positional argument (render it and exit);
//   - --ascii: flags.ascii is true (pure-ASCII drawing mode);
//   - -o <path>: flags.outPath is set; it requires --export;
//   - exactly one positional argument: path is that file;
//   - more than one positional argument, a missing flag value, --export
//     without a file, or an unknown flag: err is set (print it plus
//     usageText to stderr, exit 1).
func parseArgs(args []string) (string, cliFlags, error) {
	var f cliFlags
	var path string
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch a {
		case "--help", "-h":
			return "", cliFlags{usage: true}, nil
		case "--version", "-v":
			return "", cliFlags{versionFlag: true}, nil
		case "--ascii":
			f.ascii = true
		case "--export":
			if f.export {
				return "", f, fmt.Errorf("tdraw: duplicate --export")
			}
			f.export = true
			// The file may follow the flag directly; a following flag or a
			// missing value is handled after the loop (the positional path).
			if i+1 < len(args) && (args[i+1] == "-" || !strings.HasPrefix(args[i+1], "-")) {
				f.exportPath = args[i+1]
				i++
			}
		case "-o":
			if i+1 >= len(args) || strings.HasPrefix(args[i+1], "-") {
				return "", f, fmt.Errorf("tdraw: -o requires a path")
			}
			f.outPath = args[i+1]
			i++
		case "-":
			// A bare dash is a positional argument, not a flag.
		default:
			if strings.HasPrefix(a, "-") {
				return "", f, fmt.Errorf("tdraw: unknown flag %q", a)
			}
			if path != "" {
				return "", f, fmt.Errorf("tdraw: too many arguments")
			}
			path = a
		}
	}
	if f.outPath != "" && !f.export {
		return path, f, fmt.Errorf("tdraw: -o requires --export")
	}
	if f.export {
		if f.exportPath == "" {
			// The file may be given as the positional argument instead.
			f.exportPath = path
			path = ""
		} else if path != "" && path != f.exportPath {
			return path, f, fmt.Errorf("tdraw: too many arguments")
		}
		if f.exportPath == "" {
			return "", f, fmt.Errorf("tdraw: --export requires a file")
		}
	}
	return path, f, nil
}

// openStartupFile applies a command-line file argument to a freshly built
// model: a readable file is loaded and becomes the working document (its
// Filename is set so ctrl+s saves back to it without prompting); a missing or
// unreadable file arms the create-new-file confirmation instead of failing at
// startup.
//
// Mermaid files (.mmd, .mermaid) are parsed with the mermaid parser rather than
// loaded as .tdraw JSON; the diagram becomes the initial document content. The
// imported document stays untitled — the source is mermaid text, not .tdraw
// JSON, so adopting its path would make ctrl+s overwrite it — and the source
// path is kept on m.importedFrom for the save-prompt pre-fill and the status
// bar instead.
func openStartupFile(m *appModel, path string) {
	// Try .tdraw JSON first (the native format).
	doc, err := fileio.Load(path)
	if err == nil && doc != nil {
		doc.Dirty = false
		if doc.Filename == "" {
			doc.Filename = path
		}
		m.doc = doc
		m.cv = canvas.NewCanvas(doc, doc.Width, doc.Height)
		// Old undo snapshots hold pointers to the replaced document; drop the
		// stacks, exactly like opening a file from the open prompt.
		m.history.Clear()
		return
	}

	// If that failed, try mermaid (the file may be .mmd or .mermaid, or the
	// JSON load may have failed on a mermaid file with no extension).
	data, readErr := os.ReadFile(path)
	if readErr != nil {
		// The file truly does not exist or cannot be read; arm the new-file
		// confirmation.
		m.newFilePrompt = path
		return
	}

	imported, parseErr := mermaid.Parse(string(data))
	if parseErr != nil || len(imported.Shapes) == 0 {
		// Not valid mermaid either; arm the new-file prompt.
		m.newFilePrompt = path
		return
	}

	// Mermaid parsed successfully: load the parsed diagram, leaving the
	// document untitled so ctrl+s prompts for a save name (pre-filled with
	// the source's base name, plus the .tdraw extension) rather than writing
	// JSON over the mermaid source.
	imported.Filename = ""
	imported.Dirty = false
	m.importedFrom = path
	m.doc = imported
	m.cv = canvas.NewCanvas(imported, imported.Width, imported.Height)
	m.history.Clear()
	m.err = fmt.Sprintf("Imported mermaid from %s (%d shapes, %d connectors); ctrl+s saves a new file, source untouched", path, len(imported.Shapes), len(imported.Connectors))
}

// runExport renders the file at path to plain text without starting the TUI.
// The file is loaded exactly the way a startup file argument is (see
// openStartupFile): first as .tdraw JSON, then as mermaid. The rendering
// reuses the same path ctrl+e exports through (fileio.RenderCanvasToText), so
// the output matches the in-app export: the drawing is cropped to its content,
// freehand cells composite under the shapes, and connectors are routed over
// them. When asciiOnly is set, glyphs are flattened to pure ASCII for the
// duration of the render (the mode is restored afterwards). If outPath is not
// "", the text is also written there. The rendered text is returned.
func runExport(path string, asciiOnly bool, outPath string) (string, error) {
	if path == "" {
		return "", fmt.Errorf("tdraw: --export requires a file")
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("tdraw: read %s: %w", path, err)
	}

	// Try the native format first, then mermaid — the same dual-format
	// detection openStartupFile performs.
	doc, err := fileio.Load(path)
	if err != nil || doc == nil {
		imported, merr := mermaid.Parse(string(data))
		if merr != nil || len(imported.Shapes) == 0 {
			return "", fmt.Errorf("tdraw: %s is neither a .tdraw file nor valid mermaid", path)
		}
		doc = imported
	}

	// Render under the requested drawing mode, then restore the previous one
	// so a caller (a test) that flips the mode is not left holding it.
	prev := model.ASCIIOnly()
	model.SetASCIIOnly(asciiOnly)
	defer model.SetASCIIOnly(prev)

	cv := canvas.NewCanvas(doc, doc.Width, doc.Height)
	text := fileio.RenderCanvasToText(cv, doc)

	if outPath != "" {
		if err := os.WriteFile(outPath, []byte(text), 0o644); err != nil {
			return "", fmt.Errorf("tdraw: write %s: %w", outPath, err)
		}
	}
	return text, nil
}

func main() {
	path, flags, err := parseArgs(os.Args[1:])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		fmt.Fprint(os.Stderr, usageText)
		os.Exit(1)
	}
	if flags.usage {
		fmt.Print(usageText)
		return
	}
	if flags.versionFlag {
		fmt.Printf("tdraw %s\n", version)
		return
	}
	if flags.export {
		// Export and exit: no TUI is started on this path.
		text, err := runExport(flags.exportPath, flags.ascii, flags.outPath)
		if err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		if flags.outPath != "" {
			fmt.Printf("Exported to %s\n", flags.outPath)
			return
		}
		fmt.Print(text)
		return
	}
	if flags.ascii {
		// Start the TUI in the same pure-ASCII drawing mode the 'm' key
		// toggles at runtime.
		model.SetASCIIOnly(true)
	}
	m := initialModel()
	if path != "" {
		openStartupFile(m, path)
	}
	p := tea.NewProgram(m, tea.WithAltScreen(), tea.WithMouseCellMotion())
	if _, err := p.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}
