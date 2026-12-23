package main

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

var (
	helpStyle    = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(lipgloss.Color("63")).Padding(0, 1)
	helpTitle    = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("205"))
	helpKey      = lipgloss.NewStyle().Foreground(lipgloss.Color("78")).Bold(true)
	helpDesc     = lipgloss.NewStyle().Foreground(lipgloss.Color("252"))
	helpCategory = lipgloss.NewStyle().Foreground(lipgloss.Color("241")).Italic(true)
)

// entry is one key/description pair in the help overlay.
type entry struct {
	key  string
	desc string
}

// entryKeyWidth is the fixed column width of the key column, so descriptions
// line up in a clean grid.
const entryKeyWidth = 12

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

// formatEntry renders one aligned "key  description" line.
func formatEntry(e entry) string {
	return helpKey.Render(fmt.Sprintf("%-*s", entryKeyWidth, e.key)) + helpDesc.Render(e.desc)
}

// column renders a list of entries under a category heading.
func column(title string, entries []entry) string {
	var sb strings.Builder
	sb.WriteString(helpCategory.Render(title) + "\n")
	for _, e := range entries {
		sb.WriteString(formatEntry(e))
		sb.WriteString("\n")
	}
	return sb.String()
}

// Render draws the help overlay as a compact two-column grid.
func (h *HelpOverlay) Render() string {
	if !h.visible {
		return ""
	}

	left := strings.Join([]string{
		column("Tools", []entry{
			{"v", "select/move/resize"},
			{"r", "rectangle"},
			{"t", "text box"},
			{"w", "diamond"},
			{"o", "circle"},
			{"l", "parallelogram"},
			{"p", "pencil"},
			{"e", "eraser"},
			{"f", "fill"},
			{"c", "connector"},
			{"g", "figlet banner"},
		}),
		column("Select mode", []entry{
			{"drag shape", "move it"},
			{"drag +", "resize (corner)"},
			{"arrows", "nudge shape"},
			{"drag empty", "box-select"},
			{"shift+click", "add to selection"},
			{"shift+G/U", "group/ungroup"},
			{"shift+F", "focus mode"},
			{"dbl-click", "edit figlet"},
			{"del/bksp", "delete selected"},
		}),
	}, "\n")

	right := strings.Join([]string{
		column("Files & edit", []entry{
			{"ctrl+s", "save (.tdraw)"},
			{"ctrl+o", "open"},
			{"ctrl+e", "export text"},
			{"ctrl+z", "undo"},
			{"ctrl+y", "redo"},
			{"esc", "cancel/deselect"},
			{"q", "quit (asks if dirty)"},
		}),
		column("Tool keys", []entry{
			{"[/]", "pencil: char"},
			{"b", "rect: border style"},
			{"h", "rect: shadow"},
			{"ctrl+l", "text: alignment"},
			{"d", "connector: style"},
			{"s", "connector: router"},
			{"a", "connector: arrows"},
			{"tab", "figlet: font"},
		}),
		column("View & mode", []entry{
			{"arrows/pg", "scroll viewport"},
			{"home", "reset viewport"},
			{"m", "ascii/extended mode"},
			{"?", "this help"},
		}),
	}, "\n")

	body := lipgloss.JoinHorizontal(lipgloss.Top,
		lipgloss.NewStyle().Width(34).Render(left),
		lipgloss.NewStyle().Width(34).Render(right),
	)

	return helpStyle.Render(helpTitle.Render(" tdraw help  (press ? to close) ") + "\n\n" + body)
}
