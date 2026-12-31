package main

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

var (
	helpStyle    = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(lipgloss.Color("63"))
	helpTitle    = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("205"))
	helpKey      = lipgloss.NewStyle().Foreground(lipgloss.Color("78"))
	helpDesc     = lipgloss.NewStyle().Foreground(lipgloss.Color("252"))
	helpCategory = lipgloss.NewStyle().Foreground(lipgloss.Color("241")).Italic(true)
)

// entry is one key/description pair in the help overlay.
type entry struct {
	key  string
	desc string
}

// helpKeyWidth is the fixed width of the key column so descriptions align.
const helpKeyWidth = 11

// helpColWidth is the display width of one help column.
const helpColWidth = 24

// HelpOverlay displays keyboard shortcuts and tool information.
type HelpOverlay struct {
	visible bool
}

// NewHelpOverlay creates a new help overlay.
func NewHelpOverlay() *HelpOverlay {
	return &HelpOverlay{}
}

// Toggle shows or hides the help overlay.
func (h *HelpOverlay) Toggle() {
	h.visible = !h.visible
}

// Visible reports whether the help overlay is shown.
func (h *HelpOverlay) Visible() bool {
	return h.visible
}

// formatEntry renders one aligned "key desc" line padded to the column width.
func formatEntry(e entry) string {
	line := helpKey.Render(fmt.Sprintf("%-*s", helpKeyWidth, e.key)) +
		helpDesc.Render(e.desc)
	pad := helpColWidth - lipgloss.Width(line)
	if pad > 0 {
		line += strings.Repeat(" ", pad)
	}
	return line
}

// helpColumn renders a titled list of entries padded to the column width.
func helpColumn(title string, entries []entry) string {
	var sb strings.Builder
	head := helpCategory.Render(title)
	pad := helpColWidth - lipgloss.Width(head)
	if pad > 0 {
		head += strings.Repeat(" ", pad)
	}
	sb.WriteString(head)
	sb.WriteByte('\n')
	for _, e := range entries {
		sb.WriteString(formatEntry(e))
		sb.WriteByte('\n')
	}
	return sb.String()
}

// Render draws the help overlay as a compact three-column grid sized to fit
// over a typical canvas.
func (h *HelpOverlay) Render() string {
	if !h.visible {
		return ""
	}

	left := strings.Join([]string{
		helpColumn("Tools", []entry{
			{"v", "select"},
			{"r", "rectangle"},
			{"t", "text"},
			{"w", "diamond"},
			{"o", "circle"},
			{"l", "parallelogram"},
			{"u", "subroutine"},
			{"k", "cylinder"},
			{"x", "hexagon"},
			{"z", "trapezoid"},
			{"p", "pencil"},
			{"e", "eraser"},
			{"f", "fill"},
			{"c", "connector"},
			{"g", "figlet"},
		}),
	}, "\n")

	middle := helpColumn("Select / connectors", []entry{
		{"drag shape", "move"},
		{"drag +", "resize"},
		{"dbl-click", "edit text"},
		{"sh+click", "toggle in sel."},
		{"sh+click dot", "remove point"},
		{"click line", "select line"},
		{"drag end", "re-attach"},
		{"dbl-click ln", "add waypoint"},
		{"a", "cycle arrows"},
		{"s", "inspector"},
		{"s→lbl→ent", "label line"},
		{"m in insp", "move panel"},
		{"del", "delete"},
		{"ctrl+c/v", "copy/paste"},
		{"sh+G/sh+U", "group"},
		{"sh+F", "hide the rest"},
		{"[ / ]", "back/front"},
	}) + helpColumn("Files", []entry{
		{"ctrl+s", "save"},
		{"ctrl+sh+s", "save as"},
		{"ctrl+o", "open"},
		{"ctrl+e", "export"},
		{"i", "import mermaid"},
		{"arrows", "move caret"},
		{"ctrl+z/y", "undo/redo"},
		{"q", "quit"},
	})

	right := helpColumn("Tool keys", []entry{
		{", .", "char dense/light"},
		{"b / h sel", "border/shadow"},
		{"ctrl+l", "align text"},
		{"sh+click", "add conn. pt"},
		{"d", "conn. style"},
		{"s", "conn. router"},
		{"a", "arrows"},
		{"tab", "figlet font"},
		{"arrows", "figlet caret"},
	}) + helpColumn("View", []entry{
		{"arrows/pg", "scroll"},
		{"home", "reset view"},
		{"ctrl+l", "redraw screen"},
		{"m", "ascii mode"},
	})

	col := lipgloss.NewStyle().Width(helpColWidth)
	// helpColumn ends with a trailing newline; drop it so the joined block
	// does not carry a blank final row.
	body := lipgloss.JoinHorizontal(lipgloss.Top,
		col.Render(strings.TrimRight(left, "\n")), "  ",
		col.Render(strings.TrimRight(middle, "\n")), "  ",
		col.Render(strings.TrimRight(right, "\n")),
	)

	title := helpTitle.Render(fmt.Sprintf(" tdraw %s help - press ? or esc to close ", version))
	pad := 3*helpColWidth + 4 - lipgloss.Width(title)
	if pad > 0 {
		title += strings.Repeat(" ", pad)
	}

	// The title sits directly above the columns: the dialog is one row taller
	// than it used to be, and dropping the blank row keeps all of it on screen
	// over a 24-row terminal.
	return helpStyle.Render(title + "\n" + body)
}
