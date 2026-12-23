package main

import (
	"strings"

	"github.com/charmbracelet/lipgloss"
)

var (
	helpStyle    = lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).BorderForeground(lipgloss.Color("63")).Padding(1, 2)
	helpTitle    = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("205"))
	helpKey      = lipgloss.NewStyle().Foreground(lipgloss.Color("78")).Bold(true)
	helpDesc     = lipgloss.NewStyle().Foreground(lipgloss.Color("252"))
	helpCategory = lipgloss.NewStyle().Foreground(lipgloss.Color("241")).Italic(true)
)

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

// Render draws the help overlay.
func (h *HelpOverlay) Render() string {
	if !h.visible {
		return ""
	}

	var sb strings.Builder
	sb.WriteString(helpTitle.Render("tdraw - ASCII Drawing Tool\n\n"))

	sb.WriteString(helpCategory.Render("Tools:\n"))
	sb.WriteString(helpKey.Render("  v") + helpDesc.Render(" Select tool\n"))
	sb.WriteString(helpKey.Render("  r") + helpDesc.Render(" Rectangle tool\n"))
	sb.WriteString(helpKey.Render("  t") + helpDesc.Render(" Text tool\n"))
	sb.WriteString(helpKey.Render("  p") + helpDesc.Render(" Pencil tool\n"))
	sb.WriteString(helpKey.Render("  e") + helpDesc.Render(" Eraser tool\n"))
	sb.WriteString(helpKey.Render("  f") + helpDesc.Render(" Fill tool\n"))
	sb.WriteString(helpKey.Render("  c") + helpDesc.Render(" Connector tool\n"))
	sb.WriteString("\n")

	sb.WriteString(helpCategory.Render("Navigation:\n"))
	sb.WriteString(helpKey.Render("  Arrows") + helpDesc.Render(" Scroll viewport\n"))
	sb.WriteString(helpKey.Render("  PgUp/PgDn") + helpDesc.Render(" Page scroll\n"))
	sb.WriteString(helpKey.Render("  Shift+Arrows") + helpDesc.Render(" Fast scroll\n"))
	sb.WriteString(helpKey.Render("  Home") + helpDesc.Render(" Reset viewport\n"))
	sb.WriteString("\n")

	sb.WriteString(helpCategory.Render("File Operations:\n"))
	sb.WriteString(helpKey.Render("  Ctrl+S") + helpDesc.Render(" Save drawing\n"))
	sb.WriteString(helpKey.Render("  Ctrl+O") + helpDesc.Render(" Open drawing\n"))
	sb.WriteString(helpKey.Render("  Ctrl+E") + helpDesc.Render(" Export to text\n"))
	sb.WriteString("\n")

	sb.WriteString(helpCategory.Render("Edit:\n"))
	sb.WriteString(helpKey.Render("  Ctrl+Z") + helpDesc.Render(" Undo\n"))
	sb.WriteString(helpKey.Render("  Ctrl+Y") + helpDesc.Render(" Redo\n"))
	sb.WriteString(helpKey.Render("  Delete") + helpDesc.Render(" Delete selected\n"))
	sb.WriteString(helpKey.Render("  Escape") + helpDesc.Render(" Cancel/Deselect\n"))
	sb.WriteString("\n")

	sb.WriteString(helpCategory.Render("Drawing Tools:\n"))
	sb.WriteString(helpKey.Render("  [ ]") + helpDesc.Render(" Cycle draw character\n"))
	sb.WriteString(helpKey.Render("  Ctrl+L") + helpDesc.Render(" Cycle text alignment\n"))
	sb.WriteString(helpKey.Render("  d") + helpDesc.Render(" Cycle connector style\n"))
	sb.WriteString(helpKey.Render("  s") + helpDesc.Render(" Switch connector router\n"))
	sb.WriteString(helpKey.Render("  a") + helpDesc.Render(" Toggle arrow heads\n"))
	sb.WriteString("\n")

	sb.WriteString(helpKey.Render("  ?") + helpDesc.Render(" Toggle this help\n"))
	sb.WriteString(helpKey.Render("  q") + helpDesc.Render(" Quit\n"))

	return helpStyle.Render(sb.String())
}