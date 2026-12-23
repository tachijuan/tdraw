package main

import (
	"fmt"
	"os"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/juan/tdraw/internal/model"
)

var (
	titleStyle = lipgloss.NewStyle().
			Bold(true).
			Foreground(lipgloss.Color("205")).
			MarginBottom(1)

	statusStyle = lipgloss.NewStyle().
			Foreground(lipgloss.Color("241")).
			MarginTop(1)
)

type appModel struct {
	doc      *model.Document
	quitting bool
}

func initialModel() appModel {
	return appModel{
		doc: model.NewDocument(),
	}
}

func (m appModel) Init() tea.Cmd {
	return nil
}

func (m appModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		switch msg.String() {
		case "q", "ctrl+c":
			m.quitting = true
			return m, tea.Quit
		}
	case tea.WindowSizeMsg:
		// Handle terminal resize
	}
	return m, nil
}

func (m appModel) View() string {
	if m.quitting {
		return "Goodbye!\n"
	}

	canvasW := 80
	canvasH := 24

	// Render empty canvas with border
	border := lipgloss.NewStyle().
		Border(lipgloss.RoundedBorder()).
		BorderForeground(lipgloss.Color("240")).
		Width(canvasW).
		Height(canvasH)

	content := ""
	for i := 0; i < canvasH-2; i++ {
		for j := 0; j < canvasW-2; j++ {
			content += " "
		}
		content += "\n"
	}

	_, _, w, h := m.doc.ContentBounds()

	s := fmt.Sprintf("\n  %s\n\n", titleStyle.Render("tdraw — ASCII Drawing Tool"))
	s += border.Render(content)
	s += statusStyle.Render(fmt.Sprintf("  Shapes: %d | Connectors: %d | Canvas: %dx%d | Press 'q' to quit",
		len(m.doc.Shapes), len(m.doc.Connectors), w, h))
	s += "\n"

	return s
}

func main() {
	p := tea.NewProgram(initialModel(), tea.WithAltScreen())
	if _, err := p.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "Error: %v\n", err)
		os.Exit(1)
	}
}