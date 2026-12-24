package main

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/lipgloss"
)

// modalInnerWidth is the display width of a modal's interior. The rounded
// border adds one column on each side, so the dialog occupies 60 columns.
const modalInnerWidth = 58

// modalCursorGlyph is the block drawn as the input caret. The cell buffer used
// for the canvas has no reverse-video flag, and the overlay is composited from
// plain text, so the caret is a filled block in the accent colour rather than
// an inverted cell.
const modalCursorGlyph = "█"

var (
	modalStyle = lipgloss.NewStyle().
			Border(lipgloss.RoundedBorder()).
			BorderForeground(lipgloss.Color("63")).
			Width(modalInnerWidth)
	modalTitleSty  = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("205"))
	modalBodySty   = lipgloss.NewStyle().Foreground(lipgloss.Color("252"))
	modalHintSty   = lipgloss.NewStyle().Foreground(lipgloss.Color("241"))
	modalCursorSty = lipgloss.NewStyle().Foreground(lipgloss.Color("205"))
)

// padModalRight pads s with spaces until it occupies w display columns. Every
// dialog row is padded to the same width so the composited block lines up on
// the same columns (overlayBlock centres on the widest row).
func padModalRight(s string, w int) string {
	if n := w - lipgloss.Width(s); n > 0 {
		return s + strings.Repeat(" ", n)
	}
	return s
}

// truncateModal shortens s to at most w display columns, so a very long
// filename cannot push the caret past the right edge of the dialog.
func truncateModal(s string, w int) string {
	if lipgloss.Width(s) <= w {
		return s
	}
	r := []rune(s)
	out := make([]rune, 0, len(r))
	used := 0
	for _, ch := range r {
		cw := lipgloss.Width(string(ch))
		if used+cw > w {
			break
		}
		out = append(out, ch)
		used += cw
	}
	return string(out)
}

// renderModal draws a modal dialog: a rounded-border box with a title, an
// optional body line, an optional editable input line with a block caret, and
// a hint line naming the confirming and cancelling keys.
//
// The result is a plain multi-line block ready to be composited over the
// canvas with overlayBlock; it carries no absolute positioning of its own.
func renderModal(title, body, input string, showInput bool, hint string) string {
	// modalRow lays text out one column in from the border, padded to the
	// interior width.
	modalRow := func(s string, st lipgloss.Style) string {
		return st.Render(padModalRight(" "+s, modalInnerWidth))
	}

	lines := []string{modalRow(title, modalTitleSty)}

	if body != "" {
		lines = append(lines,
			modalRow("", modalBodySty),
			modalRow(body, modalBodySty),
		)
	}

	if showInput {
		// The caret trails the typed text; the row is padded back to the
		// interior width afterwards so every dialog row still lines up.
		line := modalBodySty.Render(" "+truncateModal(input, modalInnerWidth-3)) +
			modalCursorSty.Render(modalCursorGlyph)
		lines = append(lines, padModalRight(line, modalInnerWidth))
	}

	lines = append(lines, modalRow(hint, modalHintSty))

	return modalStyle.Render(lipgloss.JoinVertical(lipgloss.Center, lines...))
}

// modalBlock renders the dialog the user has to answer, or "" when none is up.
// An open filename prompt wins over the quit confirmation: every keystroke
// belongs to the prompt, so it is the dialog blocking the user.
func (m *appModel) modalBlock() string {
	switch m.promptKind {
	case "save":
		return renderModal("Save as", "", m.promptBuf, true, "enter confirm · esc cancel")
	case "open":
		return renderModal("Open", "", m.promptBuf, true, "enter confirm · esc cancel")
	case "export":
		return renderModal("Export as", "", m.promptBuf, true, "enter confirm · esc cancel")
	}
	if m.confirmQuit {
		return renderModal("tdraw", "Unsaved changes — quit?", "", false,
			"y or enter: quit · n or esc: keep drawing")
	}
	// The create-new-file confirmation for a command-line path that could not
	// be loaded is the lowest-precedence dialog: filename prompts and the quit
	// confirmation are answered first.
	if m.newFilePrompt != "" {
		return renderModal("tdraw", newFileModalBody(m.newFilePrompt), "", false,
			"y or enter: create · n: cancel")
	}
	return ""
}

// newFileModalBody renders the create-new-file confirmation body: the quoted
// path plus the question. A path too long for the dialog is elided at its
// front — the file name at the end is the informative part — so the sentence
// always fits on one row.
func newFileModalBody(path string) string {
	const suffix = " does not exist. Create a new file?"
	// The body row carries a one-column indent; leave room for it and for an
	// ellipsis inside the quotes.
	maxPath := modalInnerWidth - 1 - lipgloss.Width(suffix)
	if lipgloss.Width(path) <= maxPath-2 {
		return fmt.Sprintf("%q"+suffix, path)
	}
	r := []rune(path)
	for len(r) > 0 && lipgloss.Width("…"+string(r)) > maxPath-2 {
		r = r[1:]
	}
	return fmt.Sprintf("%q"+suffix, "…"+string(r))
}
