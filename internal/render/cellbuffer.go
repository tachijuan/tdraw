// Package render draws document shapes into a terminal cell buffer.
//
// The package deliberately has no dependency on bubbletea or lipgloss so it can
// be used from tests, exporters and the TUI alike. Colors are carried around as
// plain strings holding an ANSI 256-color index (e.g. "226"); an empty string
// means "terminal default".
package render

import (
	"fmt"
	"strconv"
	"strings"
)

// BlankRune is the rune written into an empty cell.
const BlankRune = ' '

// ANSI escape sequences used when rendering to a string.
const (
	ansiReset = "\x1b[0m"
	ansiFGFmt = "\x1b[38;5;%dm"
	ansiBGFmt = "\x1b[48;5;%dm"
)

// Cell represents a single terminal cell.
type Cell struct {
	Rune    rune
	FGColor string
	BGColor string
}

// Blank reports whether the cell would draw as an empty, uncolored space.
func (c Cell) Blank() bool {
	return (c.Rune == BlankRune || c.Rune == 0) && c.FGColor == "" && c.BGColor == ""
}

// CellBuffer is a 2D grid of cells for rendering.
type CellBuffer struct {
	Width  int
	Height int
	Cells  []Cell
}

// NewCellBuffer creates a new blank cell buffer of the given size.
func NewCellBuffer(w, h int) *CellBuffer {
	if w < 0 {
		w = 0
	}
	if h < 0 {
		h = 0
	}
	b := &CellBuffer{
		Width:  w,
		Height: h,
		Cells:  make([]Cell, w*h),
	}
	b.Clear()
	return b
}

// index returns the slice offset for (x, y), or -1 if out of bounds.
func (b *CellBuffer) index(x, y int) int {
	if x < 0 || y < 0 || x >= b.Width || y >= b.Height {
		return -1
	}
	return y*b.Width + x
}

// Set writes a cell. Coordinates outside the buffer are ignored, which lets
// callers draw shapes that hang off the edge of the screen without clipping
// themselves.
func (b *CellBuffer) Set(x, y int, c Cell) {
	if i := b.index(x, y); i >= 0 {
		if c.Rune == 0 {
			c.Rune = BlankRune
		}
		b.Cells[i] = c
	}
}

// Get reads a cell. The second result is false when (x, y) is out of bounds.
func (b *CellBuffer) Get(x, y int) (Cell, bool) {
	i := b.index(x, y)
	if i < 0 {
		return Cell{}, false
	}
	c := b.Cells[i]
	if c.Rune == 0 {
		c.Rune = BlankRune
	}
	return c, true
}

// At writes a rune with no color.
func (b *CellBuffer) At(x, y int, r rune) {
	b.Set(x, y, Cell{Rune: r})
}

// IsBlank reports whether (x, y) is inside the buffer and draws as nothing.
// Out-of-bounds coordinates count as blank.
func (b *CellBuffer) IsBlank(x, y int) bool {
	c, ok := b.Get(x, y)
	return !ok || c.Blank()
}

// Clear resets every cell to a blank space.
func (b *CellBuffer) Clear() {
	for i := range b.Cells {
		b.Cells[i] = Cell{Rune: BlankRune}
	}
}

// ToLines renders the buffer to one string per row using plain runes only.
// Trailing whitespace is trimmed so the result is easy to compare in tests.
func (b *CellBuffer) ToLines() []string {
	lines := make([]string, b.Height)
	for y := 0; y < b.Height; y++ {
		var sb strings.Builder
		for x := 0; x < b.Width; x++ {
			c, _ := b.Get(x, y)
			if c.Rune == BlankRune {
				sb.WriteRune(' ')
				continue
			}
			sb.WriteRune(c.Rune)
		}
		lines[y] = strings.TrimRight(sb.String(), " ")
	}
	return lines
}

// ToText renders the buffer to a single newline-terminated block of text using
// plain runes. Trailing empty lines are omitted.
func (b *CellBuffer) ToText() string {
	lines := b.ToLines()
	// Trim trailing empty lines.
	for len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	if len(lines) == 0 {
		return ""
	}
	return strings.Join(lines, "\n") + "\n"
}

// ToStyledLines renders the buffer to ANSI-colored lines. Cells keep the full
// buffer width so background fills extend to the right edge; trailing runs of
// uncolored spaces are trimmed.
func (b *CellBuffer) ToStyledLines() []string {
	lines := make([]string, b.Height)
	for y := 0; y < b.Height; y++ {
		var sb strings.Builder
		styled := false
		for x := 0; x < b.Width; x++ {
			c, _ := b.Get(x, y)
			fgSeq, bgSeq := colorSeq(c)
			if fgSeq != "" || bgSeq != "" {
				sb.WriteString(fgSeq)
				sb.WriteString(bgSeq)
				styled = true
			} else if styled {
				sb.WriteString(ansiReset)
				styled = false
			}
			if c.Rune == BlankRune {
				sb.WriteRune(' ')
				continue
			}
			sb.WriteRune(c.Rune)
		}
		if styled {
			sb.WriteString(ansiReset)
		}
		lines[y] = sb.String()
	}
	return lines
}

// Render returns the buffer as a newline-terminated, ANSI-colored block.
func (b *CellBuffer) Render() string {
	lines := b.ToStyledLines()
	if len(lines) == 0 {
		return ""
	}
	var sb strings.Builder
	for _, l := range lines {
		sb.WriteString(strings.TrimRight(l, " "))
		sb.WriteByte('\n')
	}
	return sb.String()
}

// colorSeq builds the escape sequences for a cell's foreground and background
// colors. Returns empty strings for invalid/unset colors.
func colorSeq(c Cell) (fg, bg string) {
	if n, ok := colorIndex(c.FGColor); ok {
		fg = fmt.Sprintf(ansiFGFmt, n)
	}
	if n, ok := colorIndex(c.BGColor); ok {
		bg = fmt.Sprintf(ansiBGFmt, n)
	}
	return
}

// colorIndex accepts an ANSI 256-color index written as a decimal string.
func colorIndex(s string) (int, bool) {
	if s == "" {
		return 0, false
	}
	n, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil || n < 0 || n > 255 {
		return 0, false
	}
	return n, true
}
