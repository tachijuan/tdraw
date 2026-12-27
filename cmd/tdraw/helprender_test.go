package main

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// trimmedBase builds a newline-terminated canvas block whose rows are plain
// "#" runs of the given lengths, mimicking the right-trimmed output of
// CellBuffer.Render.
func trimmedBase(lengths ...int) string {
	var sb strings.Builder
	for _, n := range lengths {
		sb.WriteString(strings.Repeat("#", n))
		sb.WriteByte('\n')
	}
	return sb.String()
}

// widestBlockLine recomputes the width overlayBlock centres an overlay on.
func widestBlockLine(blockLines []string) int {
	w := 0
	for _, l := range blockLines {
		if lw := lipgloss.Width(l); lw > w {
			w = lw
		}
	}
	return w
}

// TestOverlayBlockAlignsOnTrimmedLines verifies an overlay spliced over
// right-trimmed canvas rows lands at the same start column on every row: the
// rows are far shorter than the start column, so each one has to be padded
// rather than appended to.
func TestOverlayBlockAlignsOnTrimmedLines(t *testing.T) {
	const canvasW = 60
	blockLines := []string{"@" + strings.Repeat("a", 11), "@bb", "@"}
	block := strings.Join(blockLines, "\n")

	blockW := widestBlockLine(blockLines)
	startX := (canvasW - blockW) / 2
	if startX <= 11 {
		t.Fatalf("test setup: startX = %d is not past the base rows", startX)
	}

	// Five rows, none of them as wide as startX (24).
	lengths := []int{4, 9, 0, 2, 11}
	base := trimmedBase(lengths...)
	out := overlayBlock(base, block, canvasW)

	// Splicing must not add or drop rows: the frame keeps its height.
	if got, want := strings.Count(out, "\n"), strings.Count(base, "\n"); got != want {
		t.Errorf("overlay changed the frame height: %d newlines, want %d\n%q", got, want, out)
	}

	// The overlay is vertically centred on the canvas (the trailing newline of
	// the trimmed base counts as a row, matching the real canvas output).
	baseLines := strings.Split(base, "\n")
	topY := 0
	if len(blockLines) <= len(baseLines) {
		topY = (len(baseLines) - len(blockLines)) / 2
	}

	rows := strings.Split(out, "\n")
	for i, want := range blockLines {
		y := topY + i
		if y >= len(rows) {
			t.Fatalf("row %d missing (overlay clipped short)", y)
		}
		// The canvas row keeps its own content; the padding fills the gap up to
		// startX and the overlay lands exactly there.
		n := 0
		if y < len(lengths) {
			n = lengths[y]
		}
		wl := strings.Repeat("#", n) + strings.Repeat(" ", startX-n) + want
		if plain := stripANSI(rows[y]); plain != wl {
			t.Errorf("row %d = %q (width %d), want %q (width %d)\n"+
				"the overlay must start at column %d on every row",
				y, plain, len(plain), wl, len(wl), startX)
		}
	}

	// Rows above the overlay are untouched.
	for i := 0; i < topY && i < len(lengths); i++ {
		if got, want := stripANSI(rows[i]), strings.Repeat("#", lengths[i]); got != want {
			t.Errorf("row %d = %q, want the untouched %q", i, got, want)
		}
	}
}

// TestOverlayBlockAlignsWithANSIBase covers canvas rows that carry per-cell SGR
// codes: the byte offsets used for the splice must land on display columns.
func TestOverlayBlockAlignsWithANSIBase(t *testing.T) {
	const canvasW = 60
	blockLines := []string{"@" + strings.Repeat("a", 11), "@bb"}
	block := strings.Join(blockLines, "\n")
	blockW := widestBlockLine(blockLines)
	startX := (canvasW - blockW) / 2

	// Three display columns spread over far more bytes, ending on a reset.
	colored := "\x1b[38;5;9m##\x1b[0m#\x1b[0m"
	// A row wide enough that the splice cuts into it and leaves a tail.
	wide := strings.Repeat("-", 40)

	if got := displayWidth(colored); got != 3 {
		t.Fatalf("test setup: displayWidth = %d, want 3", got)
	}

	// Five split rows (the trailing newline counts), two block rows: the
	// overlay is centred, covering rows 1 and 2; row 0 comes through unchanged.
	base := colored + "\n" + colored + "\n" + wide + "\n" + colored + "\n"
	out := overlayBlock(base, block, canvasW)
	rows := strings.Split(out, "\n")

	baseLines := strings.Split(base, "\n")
	topY := 0
	if len(blockLines) <= len(baseLines) {
		topY = (len(baseLines) - len(blockLines)) / 2
	}
	if topY != 1 {
		t.Fatalf("test setup: topY = %d, want 1", topY)
	}

	if rows[0] != colored {
		t.Errorf("row above the overlay changed: %q", rows[0])
	}

	// The overlaid short row is padded out to startX first.
	want := "###" + strings.Repeat(" ", startX-3) + blockLines[0]
	if got := stripANSI(rows[topY]); got != want {
		t.Errorf("row %d = %q (width %d), want %q (width %d)", topY, got, len(got), want, len(want))
	}

	// The wide row keeps the canvas content before startX and after the
	// replaced region.
	want = strings.Repeat("-", startX) + blockLines[1] + strings.Repeat("-", 40-(startX+blockW))
	if got := stripANSI(rows[topY+1]); got != want {
		t.Errorf("row %d = %q, want %q", topY+1, got, want)
	}
}

// TestSpliceLinePadsShortLines checks the padding rule directly, including the
// case where the row ends inside the replaced region.
func TestSpliceLinePadsShortLines(t *testing.T) {
	tests := []struct {
		name        string
		line        string
		start       int
		width       int
		replacement string
		want        string
	}{
		{"short line is padded", "ab", 5, 3, "XYZ", "ab   XYZ"},
		{"line exactly at start", "abcde", 5, 3, "XYZ", "abcdeXYZ"},
		{"line ends inside region", "abcdefg", 4, 10, "XYZ", "abcdXYZ"},
		{"long line keeps its tail", "aaaaaaaaaa", 2, 3, "XYZ", "aaXYZaaaaa"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := spliceLine(tc.line, tc.start, tc.width, tc.replacement); got != tc.want {
				t.Errorf("spliceLine(%q, %d, %d, %q) = %q, want %q",
					tc.line, tc.start, tc.width, tc.replacement, got, tc.want)
			}
		})
	}

	// Byte offsets land on display columns even when escapes precede them.
	escaped := "\x1b[38;5;9mab\x1b[0mcd"
	if off := displayOffset(escaped, 2); off != 15 {
		t.Errorf("displayOffset = %d, want 15 (byte index of column 2)", off)
	}
	if off := displayOffset(escaped, 99); off != -1 {
		t.Errorf("displayOffset past the end = %d, want -1", off)
	}
}

// TestHelpCloseKeys verifies that q, Esc and ? all close the help dialog and
// that none of them quits or reaches the tool underneath.
func TestHelpCloseKeys(t *testing.T) {
	m := newApp(t)
	drawRectAt(t, m, 5, 3, 14, 9)
	if !m.doc.Dirty {
		t.Fatal("test setup: drawing left the document clean, q would quit at once")
	}

	m = sendKey(t, m, "?")
	if !m.help.Visible() {
		t.Fatal("? did not open the help dialog")
	}
	plain := stripANSI(m.View())
	if !strings.Contains(plain, "tdraw "+version+" help") {
		t.Fatal("help title missing from the view")
	}
	if !strings.Contains(plain, "press ? or esc to close") {
		t.Errorf("help title does not advertise the close keys:\n%s", plain)
	}

	// Esc closes the dialog; it must not quit or arm the quit confirmation.
	m = sendSpecial(t, m, tea.KeyEscape)
	if m.help.Visible() {
		t.Error("Esc did not close the help dialog")
	}
	if m.quitting {
		t.Error("Esc quit the app instead of closing the help dialog")
	}
	if m.confirmQuit {
		t.Error("Esc armed the quit confirmation instead of closing the help dialog")
	}

	// q closes the dialog even though the document is dirty.
	m = sendKey(t, m, "?")
	if !m.help.Visible() {
		t.Fatal("help dialog did not reopen")
	}
	m = sendKey(t, m, "q")
	if m.help.Visible() {
		t.Error("q did not close the help dialog")
	}
	if m.quitting {
		t.Error("q quit the app while the help dialog was up")
	}
	if m.confirmQuit {
		t.Error("q asked to confirm quitting while the help dialog was up")
	}

	// ? toggles the dialog off again.
	m = sendKey(t, m, "?")
	if !m.help.Visible() {
		t.Fatal("help dialog did not reopen")
	}
	m = sendKey(t, m, "?")
	if m.help.Visible() {
		t.Error("? did not toggle the help dialog closed")
	}
	if m.quitting {
		t.Error("? quit the app")
	}

	// Once the dialog is gone the normal quit path is back.
	m = sendKey(t, m, "q")
	if !m.confirmQuit || m.quitting {
		t.Errorf("q with a dirty document = confirmQuit %v quitting %v, want true/false",
			m.confirmQuit, m.quitting)
	}
	m = sendKey(t, m, "q")
	if !m.quitting {
		t.Error("a second q did not quit")
	}
}

// TestHelpOverlayStaysAlignedInView composites the real help dialog over a real
// canvas and checks every dialog row lands on the dialog's own columns. Before
// the padding fix the right-trimmed canvas rows made each dialog row start at a
// ragged column just past whatever canvas content that row held.
func TestHelpOverlayStaysAlignedInView(t *testing.T) {
	m := newApp(t)
	drawRectAt(t, m, 5, 3, 14, 9)

	bare := m.View()
	m = sendKey(t, m, "?")
	if !m.help.Visible() {
		t.Fatal("help dialog did not open")
	}
	view := m.View()

	// The dialog is centred on the canvas region.
	blockW := 0
	blockLines := strings.Split(stripANSI(m.help.Render()), "\n")
	for _, l := range blockLines {
		if w := lipgloss.Width(l); w > blockW {
			blockW = w
		}
	}
	cw, _ := m.canvasSize()
	startX := (cw - blockW) / 2
	if startX <= 0 {
		t.Fatalf("test setup: startX = %d", startX)
	}

	rows := strings.Split(stripANSI(view), "\n")
	bareRows := strings.Split(stripANSI(bare), "\n")
	if len(rows) != len(bareRows) {
		t.Fatalf("compositing the overlay changed the frame: %d rows, want %d", len(rows), len(bareRows))
	}
	// The overlay is vertically centred on the canvas region (toolbar row +
	// canvas rows; the canvas render ends with a newline so it has one more
	// split row than its height).
	_, ch := m.canvasSize()
	canvasRows := ch + 1
	topY := 0
	if len(blockLines) <= canvasRows {
		topY = (canvasRows - len(blockLines)) / 2
	}
	checked := 0
	for i, bl := range blockLines {
		frameRow := 1 + topY + i
		if frameRow >= len(bareRows)-1 {
			break // clipped by the bottom of the canvas
		}
		row := rows[frameRow]
		// Canvas rows hold multi-byte box-drawing glyphs, so the dialog's column
		// has to be translated to a byte offset before comparing.
		off := displayOffset(row, startX)
		if off < 0 {
			t.Errorf("canvas row %d is %d columns, the dialog needs column %d",
				frameRow-1, displayWidth(row), startX)
			continue
		}
		if row[off] == ' ' {
			t.Errorf("canvas row %d: the dialog does not start at column %d:\n%q",
				frameRow-1, startX, row)
			continue
		}
		if !strings.HasPrefix(row[off:], bl) {
			t.Errorf("canvas row %d starts with %q, want the dialog row %q",
				frameRow-1, row[off:], bl)
		}
		checked++
	}
	if checked < 3 {
		t.Fatalf("only %d dialog rows were composited", checked)
	}
}
