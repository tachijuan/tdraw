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
	sb.WriteString(helpKey.Render("  v") + helpDesc.Render(" Select tool (move, resize, delete)\n"))
	sb.WriteString(helpKey.Render("  r") + helpDesc.Render(" Rectangle tool\n"))
	sb.WriteString(helpKey.Render("  t") + helpDesc.Render(" Text tool\n"))
	sb.WriteString(helpKey.Render("  p") + helpDesc.Render(" Pencil tool\n"))
	sb.WriteString(helpKey.Render("  e") + helpDesc.Render(" Eraser tool\n"))
	sb.WriteString(helpKey.Render("  f") + helpDesc.Render(" Fill tool\n"))
	sb.WriteString(helpKey.Render("  c") + helpDesc.Render(" Connector tool\n"))
	sb.WriteString(helpKey.Render("  w") + helpDesc.Render(" Diamond tool\n"))
	sb.WriteString(helpKey.Render("  o") + helpDesc.Render(" Circle tool\n"))
	sb.WriteString(helpKey.Render("  l") + helpDesc.Render(" Parallelogram tool\n"))
	sb.WriteString(helpKey.Render("  g") + helpDesc.Render(" Figlet banner tool\n"))
	sb.WriteString("\n")

	sb.WriteString(helpCategory.Render("Select Tool:\n"))
	sb.WriteString(helpKey.Render("  Drag shape") + helpDesc.Render(" Move it\n"))
	sb.WriteString(helpKey.Render("  Drag ◆") + helpDesc.Render(" Resize from bottom-right corner\n"))
	sb.WriteString(helpKey.Render("  Drag empty") + helpDesc.Render(" Box-select shapes\n"))
	sb.WriteString(helpKey.Render("  Arrows") + helpDesc.Render(" Nudge selected shape\n"))
	sb.WriteString(helpKey.Render("  Shift+G") + helpDesc.Render(" Group selected shapes\n"))
	sb.WriteString(helpKey.Render("  Shift+U") + helpDesc.Render(" Ungroup\n"))
	sb.WriteString(helpKey.Render("  Shift+F") + helpDesc.Render(" Focus mode (hide others)\n"))
	sb.WriteString(helpKey.Render("  Delete") + helpDesc.Render(" Delete selected\n"))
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
	sb.WriteString(helpKey.Render("  Escape") + helpDesc.Render(" Cancel/Deselect\n"))
	sb.WriteString("\n")

	sb.WriteString(helpCategory.Render("Tool Keys (when that tool is active):\n"))
	sb.WriteString(helpKey.Render("  [ ]") + helpDesc.Render(" Pencil: cycle draw character\n"))
	sb.WriteString(helpKey.Render("  Ctrl+L") + helpDesc.Render(" Text: cycle alignment\n"))
	sb.WriteString(helpKey.Render("  d") + helpDesc.Render(" Connector: cycle line style\n"))
	sb.WriteString(helpKey.Render("  s") + helpDesc.Render(" Connector: switch router\n"))
	sb.WriteString(helpKey.Render("  a") + helpDesc.Render(" Connector: toggle arrows\n"))
	sb.WriteString(helpKey.Render("  b") + helpDesc.Render(" Rectangle: cycle border style\n"))
	sb.WriteString(helpKey.Render("  h") + helpDesc.Render(" Rectangle: toggle shadow\n"))
	sb.WriteString(helpKey.Render("  Tab") + helpDesc.Render(" Figlet: cycle font\n"))
	sb.WriteString("\n")

	sb.WriteString(helpKey.Render("  ?") + helpDesc.Render(" Toggle this help\n"))
	sb.WriteString(helpKey.Render("  q") + helpDesc.Render(" Quit\n"))

	return helpStyle.Render(sb.String())
}