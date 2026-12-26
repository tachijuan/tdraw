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

// truncateRunes shortens r to at most w display columns, dropping whatever does
// not fit.
func truncateRunes(r []rune, w int) []rune {
	if w <= 0 {
		return nil
	}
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
	return out
}

// truncateModal shortens s to at most w display columns, so a very long
// filename cannot push the caret past the right edge of the dialog.
func truncateModal(s string, w int) string {
	return string(truncateRunes([]rune(s), w))
}

// clampCaret keeps a caret index inside [0, n], where n is the length of the
// text in runes.
func clampCaret(caret, n int) int {
	if caret < 0 {
		return 0
	}
	if caret > n {
		return n
	}
	return caret
}

// caretWindow returns the first rune index of the window that keeps the text
// before the caret within maxHead display columns, so the caret always sits on
// a column the dialog can show. Short lines return 0 (nothing to scroll).
func caretWindow(r []rune, caret, maxHead int) int {
	used := 0
	for i := caret - 1; i >= 0; i-- {
		used += lipgloss.Width(string(r[i]))
		if used > maxHead {
			return i + 1
		}
	}
	return 0
}

// modalRowTextWidth is how many columns a dialog text row gives to its text and
// caret: the interior width less the one-column indent and the caret's own
// column.
const modalRowTextWidth = modalInnerWidth - 3

// modalTextRow lays out one dialog text row: a one-column indent, the text, and
// the block caret when withCaret is set. The text is windowed horizontally so
// the caret stays on screen — text scrolled out at the front is dropped, and
// what follows the caret is shown as far as the row allows. The result is
// padded to the interior width so every dialog row lines up on the same
// columns.
func modalTextRow(text string, caret int, withCaret bool) string {
	r := []rune(text)
	if !withCaret {
		return padModalRight(modalBodySty.Render(" "+string(truncateRunes(r, modalRowTextWidth))), modalInnerWidth)
	}
	caret = clampCaret(caret, len(r))
	start := caretWindow(r, caret, modalRowTextWidth-1)
	head := string(r[start:caret])
	// The caret occupies one column; the rest of the row shows the text after
	// it, truncated to whatever is left.
	tail := truncateRunes(r[caret:], modalRowTextWidth-1-lipgloss.Width(head))
	return padModalRight(
		modalBodySty.Render(" "+head)+
			modalCursorSty.Render(modalCursorGlyph)+
			modalBodySty.Render(string(tail)),
		modalInnerWidth)
}

// renderModal draws a modal dialog: a rounded-border box with a title, an
// optional body line, an optional editable input line with a block caret at
// rune index caret, and a hint line naming the confirming and cancelling keys.
//
// The result is a plain multi-line block ready to be composited over the
// canvas with overlayBlock; it carries no absolute positioning of its own.
func renderModal(title, body, input string, showInput bool, caret int, hint string) string {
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
		// The caret sits at the editing position, not necessarily at the end of
		// the text; modalTextRow scrolls the row to keep it visible.
		lines = append(lines, modalTextRow(input, caret, true))
	}

	lines = append(lines, modalRow(hint, modalHintSty))

	return modalStyle.Render(lipgloss.JoinVertical(lipgloss.Center, lines...))
}

// modalBlock renders the dialog the user has to answer, or "" when none is up.
// An open filename prompt wins over every other dialog: every keystroke
// belongs to the prompt, so it is the dialog blocking the user. The import
// dialog and the quit confirmation come next, and the create-new-file
// confirmation is last.
func (m *appModel) modalBlock() string {
	switch m.promptKind {
	case "save":
		return renderModal("Save as", "", m.promptBuf, true, m.promptCursor, "arrows move · enter confirm · esc cancel")
	case "open":
		return renderModal("Open", "", m.promptBuf, true, m.promptCursor, "arrows move · enter confirm · esc cancel")
	case "export":
		return renderModal("Export as", "", m.promptBuf, true, m.promptCursor, "arrows move · enter confirm · esc cancel")
	}
	if m.importingMermaid {
		return renderMermaidModal(m.mermaidLines, m.mermaidCursorLine, m.mermaidCursorCol, m.err)
	}
	if m.confirmQuit {
		return renderModal("tdraw", "Unsaved changes — quit?", "", false, 0,
			"y or enter: quit · n or esc: keep drawing")
	}
	// The create-new-file confirmation for a command-line path that could not
	// be loaded is the lowest-precedence dialog: filename prompts and the quit
	// confirmation are answered first.
	if m.newFilePrompt != "" {
		return renderModal("tdraw", newFileModalBody(m.newFilePrompt), "", false, 0,
			"y or enter: create · n: cancel")
	}
	return ""
}

// mermaidModalMaxLines is how many source rows the import dialog shows. A
// longer source is scrolled so the caret's line stays visible, with a row
// counting the lines hidden above it.
const mermaidModalMaxLines = 6

// renderMermaidModal draws the Import Mermaid dialog: the mermaid source being
// composed with the caret on line caretLine at column caretCol, the error of a
// failed import when there is one, and the keys that confirm and cancel.
func renderMermaidModal(lines []string, caretLine, caretCol int, errMsg string) string {
	if len(lines) == 0 {
		lines = []string{""}
	}
	caretLine = clampCaret(caretLine, len(lines)-1)

	// Show the mermaidModalMaxLines rows around the caret: the caret's own line
	// is always one of them, so an arrow key never moves the caret off screen.
	first := 0
	if caretLine >= mermaidModalMaxLines {
		first = caretLine - mermaidModalMaxLines + 1
	}
	last := first + mermaidModalMaxLines
	if last > len(lines) {
		last = len(lines)
		first = last - mermaidModalMaxLines
		if first < 0 {
			first = 0
		}
	}
	shown := lines[first:last]

	rows := []string{modalTitleSty.Render(padModalRight(" Import Mermaid", modalInnerWidth))}
	rows = append(rows,
		modalBodySty.Render(padModalRight(" path to a .mmd file, or paste mermaid source", modalInnerWidth)),
		modalBodySty.Render(padModalRight("", modalInnerWidth)),
	)
	if first > 0 {
		rows = append(rows, modalHintSty.Render(padModalRight(
			fmt.Sprintf(" ↑ %d more lines", first), modalInnerWidth)))
	}
	for i, l := range shown {
		rows = append(rows, modalTextRow(l, caretCol, first+i == caretLine))
	}
	if last < len(lines) {
		rows = append(rows, modalHintSty.Render(padModalRight(
			fmt.Sprintf(" ↓ %d more lines", len(lines)-last), modalInnerWidth)))
	}
	if errMsg != "" {
		rows = append(rows, errStyle.Render(padModalRight(
			" "+truncateModal(errMsg, modalInnerWidth-2), modalInnerWidth)))
	}
	rows = append(rows, modalHintSty.Render(padModalRight(
		" arrows move · enter import · ctrl+j newline · esc cancel", modalInnerWidth)))

	return modalStyle.Render(lipgloss.JoinVertical(lipgloss.Left, rows...))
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
