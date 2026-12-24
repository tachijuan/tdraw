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
			{"p", "pencil"},
			{"e", "eraser"},
			{"f", "fill"},
			{"c", "connector"},
			{"g", "figlet"},
		}),
	}, "\n")

	middle := strings.Join([]string{
		helpColumn("Select / connectors", []entry{
			{"drag shape", "move"},
			{"drag +", "resize"},
			{"arrows", "nudge"},
			{"dbl-click", "edit text"},
			{"click line", "select line"},
			{"drag end", "re-attach"},
			{"drag line", "re-route"},
			{"del", "delete"},
			{"sh+G/sh+U", "group"},
			{"sh+F", "focus mode"},
			{"[ / ]", "back/front"},
		}),
		helpColumn("Files", []entry{
			{"ctrl+s", "save"},
			{"ctrl+o", "open"},
			{"ctrl+e", "export"},
			{"ctrl+z", "undo"},
			{"ctrl+y", "redo"},
			{"q", "quit"},
		}),
	}, "\n")

	right := strings.Join([]string{
		helpColumn("Tool keys", []entry{
			{"[ ]", "pencil char"},
			{"b / h", "border/shadow"},
			{"ctrl+l", "align text"},
			{"d", "conn. style"},
			{"s", "conn. router"},
			{"a", "arrows"},
			{"tab", "figlet font"},
		}),
		helpColumn("View", []entry{
			{"arrows/pg", "scroll"},
			{"home", "reset view"},
			{"m", "ascii mode"},
			{"?", "this help"},
			{"esc", "cancel"},
		}),
	}, "\n")

	col := lipgloss.NewStyle().Width(helpColWidth)
	body := lipgloss.JoinHorizontal(lipgloss.Top,
		col.Render(left), "  ", col.Render(middle), "  ", col.Render(right),
	)

	title := helpTitle.Render(" tdraw help - press ? or esc to close ")
	pad := 3*helpColWidth + 4 - lipgloss.Width(title)
	if pad > 0 {
		title += strings.Repeat(" ", pad)
	}

	return helpStyle.Render(title + "\n\n" + body)
}
