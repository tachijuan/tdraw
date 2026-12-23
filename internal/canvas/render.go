package canvas

import (
	"strconv"
	"strings"
)

const ansiReset = "\x1b[0m"

// RenderGrid returns the visible viewport area as a row-major grid of cells
// (one slice per row, ViewportW entries per row). Cells with no content are
// reported as spaces, so the grid can be drawn directly.
//
// Shapes are not included yet; the render package composites them on top of
// this grid in a later milestone.
func (c *Canvas) RenderGrid() [][]CellData {
	w, h := c.viewportW(), c.viewportH()
	grid := make([][]CellData, h)
	for y := 0; y < h; y++ {
		row := make([]CellData, w)
		for x := 0; x < w; x++ {
			cd, ok := c.GetCell(c.ViewportX+x, c.ViewportY+y)
			if !ok || cd.Rune == 0 {
				cd = CellData{Rune: ' '}
			}
			row[x] = cd
		}
		grid[y] = row
	}
	return grid
}

// Render returns the visible viewport area as a string: one line per viewport
// row, joined by "\n" with no trailing newline. Trailing empty cells are
// trimmed from each line, so use RenderPadded or RenderLines when a fixed
// width is required.
func (c *Canvas) Render() string {
	grid := c.RenderGrid()
	var b strings.Builder
	for i, row := range grid {
		if i > 0 {
			b.WriteByte('\n')
		}
		b.WriteString(RenderRow(row))
	}
	return b.String()
}

// RenderLines returns the visible viewport area as one string per viewport
// row, with trailing empty cells trimmed. It returns exactly ViewportH lines.
func (c *Canvas) RenderLines() []string {
	grid := c.RenderGrid()
	lines := make([]string, len(grid))
	for i, row := range grid {
		lines[i] = RenderRow(row)
	}
	return lines
}

// RenderPadded renders the visible viewport area with every line padded to
// exactly width display cells (lines longer than width are truncated). This is
// what a bordered UI region needs.
func (c *Canvas) RenderPadded(width int) string {
	if width < 0 {
		width = 0
	}
	grid := c.RenderGrid()
	var b strings.Builder
	for i, row := range grid {
		if i > 0 {
			b.WriteByte('\n')
		}
		b.WriteString(PadRow(row, width))
	}
	return b.String()
}

// RenderRow renders a single row of cells. Trailing blank cells are trimmed.
func RenderRow(row []CellData) string {
	n := len(row)
	for n > 0 && isBlank(row[n-1]) {
		n--
	}
	var b strings.Builder
	for _, cd := range row[:n] {
		b.WriteString(renderCell(cd))
	}
	return b.String()
}

// PadRow renders a row and pads or truncates it to exactly width cells.
func PadRow(row []CellData, width int) string {
	s := RenderRow(row)
	w := DisplayWidth(s)
	switch {
	case w > width:
		return Truncate(s, width)
	case w < width:
		return s + strings.Repeat(" ", width-w)
	}
	return s
}

func renderCell(cd CellData) string {
	r := cd.Rune
	if r == 0 {
		r = ' '
	}
	fg := colorSGR("fg", cd.FGColor)
	bg := colorSGR("bg", cd.BGColor)
	if fg == "" && bg == "" {
		return string(r)
	}
	var b strings.Builder
	b.WriteString("\x1b[0")
	if bg != "" {
		b.WriteByte(';')
		b.WriteString(bg)
	}
	if fg != "" {
		b.WriteByte(';')
		b.WriteString(fg)
	}
	b.WriteByte('m')
	b.WriteRune(r)
	b.WriteString(ansiReset)
	return b.String()
}

func isBlank(cd CellData) bool {
	return (cd.Rune == ' ' || cd.Rune == 0) && cd.FGColor == "" && cd.BGColor == ""
}

// basicANSIColors maps simple color names to their 30-37/40-47 SGR offsets.
var basicANSIColors = map[string]string{
	"black": "0", "red": "1", "green": "2", "yellow": "3",
	"blue": "4", "magenta": "5", "cyan": "6", "white": "7",
}

// colorSGR builds an SGR parameter for a foreground ("fg") or background
// ("bg") color. It accepts an ANSI 256-color index ("205"), a "#rrggbb"
// triplet, or a basic color name (optionally prefixed with "bright"/"bold",
// e.g. "brightRed"). Unsupported or empty values yield "", meaning the
// terminal default.
func colorSGR(kind, color string) string {
	if color == "" {
		return ""
	}
	// 38;5;n for a 256-color foreground, 48;5;n for a background; the basic
	// color codes are 30-37 / 90-97 and 40-47 / 100-107.
	base := "38;5;"
	offset := 30
	if kind == "bg" {
		base = "48;5;"
		offset = 40
	}
	if isDigits(color) {
		n, err := strconv.Atoi(color)
		if err != nil || n < 0 || n > 255 {
			return ""
		}
		return base + color
	}
	if len(color) == 7 && color[0] == '#' {
		r, err1 := strconv.ParseUint(color[1:3], 16, 8)
		g, err2 := strconv.ParseUint(color[3:5], 16, 8)
		b, err3 := strconv.ParseUint(color[5:7], 16, 8)
		if err1 != nil || err2 != nil || err3 != nil {
			return ""
		}
		prefix := "38;2"
		if kind == "bg" {
			prefix = "48;2"
		}
		return prefix + ";" + strconv.FormatUint(r, 10) + ";" +
			strconv.FormatUint(g, 10) + ";" + strconv.FormatUint(b, 10)
	}
	lower := strings.ToLower(color)
	bright := strings.HasPrefix(lower, "bright") || strings.HasPrefix(lower, "bold")
	if bright {
		lower = strings.TrimPrefix(strings.TrimPrefix(lower, "bright"), "bold")
	}
	if v, ok := basicANSIColors[lower]; ok {
		n, _ := strconv.Atoi(v)
		if bright {
			n += 60 // 90-97 foreground, 100-107 background
		}
		return strconv.Itoa(offset + n)
	}
	return ""
}

func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

// DisplayWidth returns the number of terminal columns s occupies. ANSI escape
// sequences are not counted.
func DisplayWidth(s string) int {
	w := 0
	for i := 0; i < len(s); {
		if s[i] == 0x1b {
			i = skipANSI(s, i)
			continue
		}
		r, size := decodeRune(s[i:])
		w += runeWidth(r)
		i += size
	}
	return w
}

// skipANSI returns the index just past the escape sequence starting at i.
func skipANSI(s string, i int) int {
	j := i + 1
	for j < len(s) && !isASCIILetter(s[j]) {
		j++
	}
	if j < len(s) {
		j++ // the sequence's final byte
	}
	return j
}

func isASCIILetter(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z')
}

func decodeRune(s string) (rune, int) {
	for i := 0; i < len(s); i++ {
		b := s[i]
		switch {
		case b&0x80 == 0:
			return rune(b), 1
		case b&0xE0 == 0xC0:
			if i+1 < len(s) {
				return rune(b&0x1F)<<6 | rune(s[i+1]&0x3F), 2
			}
		case b&0xF0 == 0xE0:
			if i+2 < len(s) {
				return rune(b&0x0F)<<12 | rune(s[i+1]&0x3F)<<6 | rune(s[i+2]&0x3F), 3
			}
		case b&0xF8 == 0xF0:
			if i+3 < len(s) {
				return rune(b&0x07)<<18 | rune(s[i+1]&0x3F)<<12 |
					rune(s[i+2]&0x3F)<<6 | rune(s[i+3]&0x3F), 4
			}
		}
		return rune(0xFFFD), 1
	}
	return rune(0xFFFD), 1
}

// runeWidth returns 2 for wide (CJK) runes, 1 otherwise.
func runeWidth(r rune) int {
	switch {
	case r == 0:
		return 0
	case r < 0x20:
		return 0
	case r < 0x7F:
		return 1
	case isWide(r):
		return 2
	}
	return 1
}

// isWide reports whether r is a full-width (East Asian Wide/Fullwidth) rune.
func isWide(r rune) bool {
	switch {
	case r >= 0x1100 && r <= 0x115F, // Hangul Jamo init. consonants
		r >= 0x2E80 && r <= 0x303E, // CJK radicals, Kangxi, CJK symbols
		r >= 0x3041 && r <= 0x33FF, // Hiragana .. CJK compatibility
		r >= 0x3400 && r <= 0x4DBF, // CJK unified ideographs ext A
		r >= 0x4E00 && r <= 0x9FFF, // CJK unified ideographs
		r >= 0xA000 && r <= 0xA4CF, // Yi
		r >= 0xAC00 && r <= 0xD7A3, // Hangul syllables
		r >= 0xF900 && r <= 0xFAFF, // CJK compatibility ideographs
		r >= 0xFE30 && r <= 0xFE6F, // CJK compatibility forms
		r >= 0xFF00 && r <= 0xFF60, // Fullwidth forms
		r >= 0xFFE0 && r <= 0xFFE6,
		r >= 0x1F300 && r <= 0x1F64F, // emoji
		r >= 0x1F900 && r <= 0x1F9FF,
		r >= 0x20000 && r <= 0x3FFFD:
		return true
	}
	return false
}

// Truncate shortens s to at most width terminal columns, keeping any trailing
// ANSI reset so the terminal is left in a clean state.
func Truncate(s string, width int) string {
	if width <= 0 {
		return ""
	}
	w := 0
	for i := 0; i < len(s); {
		if s[i] == 0x1b {
			i = skipANSI(s, i)
			continue
		}
		r, size := decodeRune(s[i:])
		rw := runeWidth(r)
		if w+rw > width {
			return s[:i] + ansiReset
		}
		w += rw
		i += size
	}
	return s
}
