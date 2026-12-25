// Package textrender renders text inside shape boxes.
//
// It lives in its own package so that the canvas/shape renderer can call into
// it for the text parts of a shape without owning shape rendering itself.
package textrender

import (
	"strconv"
	"strings"

	"github.com/juan/tdraw/internal/model"
	"github.com/mattn/go-runewidth"
)

// Align positions text within width cells according to the alignment mode.
// Text wider than width is truncated.
func Align(text string, width int, a model.TextAlign) string {
	if width <= 0 {
		return ""
	}
	text = Truncate(text, width)
	tw := runewidth.StringWidth(text)
	pad := width - tw
	if pad <= 0 {
		return text
	}
	switch a {
	case model.AlignCenter:
		left := pad / 2
		return strings.Repeat(" ", left) + text + strings.Repeat(" ", pad-left)
	case model.AlignRight:
		return strings.Repeat(" ", pad) + text
	default:
		return text + strings.Repeat(" ", pad)
	}
}

// Truncate cuts text down to at most width cells, appending "~" when anything
// was removed so truncation stays visible.
func Truncate(text string, width int) string {
	if width <= 0 {
		return ""
	}
	if runewidth.StringWidth(text) <= width {
		return text
	}
	if width == 1 {
		return "~"
	}
	var b strings.Builder
	w := 0
	for _, r := range text {
		rw := runewidth.RuneWidth(r)
		if w+rw > width-1 {
			break
		}
		b.WriteRune(r)
		w += rw
	}
	return b.String() + "~"
}

// Wrap breaks text into lines of at most width cells, preferring word
// boundaries. Words longer than width are hard-split.
func Wrap(text string, width int) []string {
	if width <= 0 {
		return []string{text}
	}
	text = strings.ReplaceAll(text, "\t", "    ")
	words := strings.Fields(text)
	if len(words) == 0 {
		return []string{""}
	}

	var lines []string
	cur := ""
	flush := func() {
		lines = append(lines, cur)
		cur = ""
	}

	for _, word := range words {
		// Hard-split words that cannot fit on a line of their own.
		for runewidth.StringWidth(word) > width {
			head, tail := splitAt(word, width)
			word = tail
			if cur != "" {
				if runewidth.StringWidth(cur)+1+runewidth.StringWidth(head) <= width {
					cur += " " + head
					flush()
					continue
				}
				flush()
			}
			cur = head
			flush()
		}
		if word == "" {
			continue
		}
		if cur == "" {
			cur = word
			continue
		}
		if runewidth.StringWidth(cur)+1+runewidth.StringWidth(word) <= width {
			cur += " " + word
		} else {
			flush()
			cur = word
		}
	}
	if cur != "" || len(lines) == 0 {
		lines = append(lines, cur)
	}
	return lines
}

// splitAt splits s so the first part is at most width cells wide.
func splitAt(s string, width int) (head, tail string) {
	w := 0
	for i, r := range s {
		rw := runewidth.RuneWidth(r)
		if w+rw > width {
			return s[:i], s[i:]
		}
		w += rw
	}
	return s, ""
}

// InteriorLines returns the shape's content lines as they appear inside the
// shape: aligned to the interior width and truncated to fit.
func InteriorLines(s *model.Shape) []string {
	return interiorLines(s, s.InnerWidth())
}

// InteriorLinesInset is InteriorLines for a shape whose text area is inset by n
// columns on each side, as the slanted mermaid shapes do: the lines are
// truncated and aligned to the narrower width, so the text stays inside the
// outline instead of running into its slanted edges.
func InteriorLinesInset(s *model.Shape, n int) []string {
	w := s.InnerWidth() - 2*n
	if n <= 0 || w < 0 {
		w = s.InnerWidth()
	}
	return interiorLines(s, w)
}

func interiorLines(s *model.Shape, inner int) []string {
	out := make([]string, 0, len(s.Content))
	for _, line := range s.Content {
		if inner > 0 && runewidth.StringWidth(line) > inner {
			line = Truncate(line, inner)
		}
		out = append(out, Align(line, inner, s.TextAlign))
	}
	return out
}

// Render draws the shape as one string per row, each exactly the shape's width
// in cells (plus colour escapes). Border style, fill character, alignment and
// content are all honoured.
func Render(s *model.Shape) []string {
	return RenderWithCursor(s, nil)
}

// RenderWithCursor is Render with an optional text caret. The cell under the
// caret is drawn in reverse video so the editing position is visible.
func RenderWithCursor(s *model.Shape, cur *model.TextCursor) []string {
	if s == nil || s.Width <= 0 || s.Height <= 0 {
		return nil
	}
	bc := model.BorderChars(s.BorderStyle)
	hasBorder := s.BorderStyle != model.BorderNone
	th := s.BorderStyle.BorderThickness()

	interior := InteriorLines(s)
	fill := s.FillChar
	if fill == 0 {
		fill = ' '
	}

	rows := make([]string, 0, s.Height)
	for row := 0; row < s.Height; row++ {
		var b strings.Builder
		run := strings.Repeat(string(bc[4]), max(s.Width-2, 0))
		switch {
		case !hasBorder:
			b.WriteString(textRow(s, interior, row, cur, fill))
		case row == 0:
			b.WriteRune(bc[0])
			b.WriteString(run)
			b.WriteRune(bc[1])
		case row == s.Height-1:
			b.WriteRune(bc[2])
			b.WriteString(run)
			b.WriteRune(bc[3])
		default:
			b.WriteRune(bc[5])
			b.WriteString(textRow(s, interior, row-th, cur, fill))
			b.WriteRune(bc[5])
		}
		rows = append(rows, applyColor(b.String(), s))
	}
	return rows
}

// textRow renders one interior row. row indexes the interior (borders already
// excluded); rows past the last content line are filled with the fill rune.
func textRow(s *model.Shape, interior []string, row int, cur *model.TextCursor, fill rune) string {
	inner := s.InnerWidth()
	if inner <= 0 {
		return ""
	}

	cells := make([]rune, inner)
	for i := range cells {
		cells[i] = fill
	}
	cursorCol := -1
	if cur != nil && cur.Line == row && cur.Col >= 0 && cur.Col < inner {
		cursorCol = cur.Col
	}
	if row >= 0 && row < len(interior) {
		col := 0
		for _, r := range interior[row] {
			if col >= inner {
				break
			}
			cells[col] = r
			col += runewidth.RuneWidth(r)
		}
	}

	var b strings.Builder
	for col, r := range cells {
		if col == cursorCol {
			b.WriteString(reverse(string(r)))
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

func reverse(s string) string {
	return "\x1b[7m" + s + "\x1b[0m"
}

// applyColor wraps a rendered row in the shape's foreground/background colours.
// Colors may be an ANSI 256 index ("9", "205") or a #rgb / #rrggbb hex code.
func applyColor(line string, s *model.Shape) string {
	var codes []string
	if s.FGColor != "" {
		codes = append(codes, sgr(s.FGColor, 38))
	}
	if s.BGColor != "" {
		codes = append(codes, sgr(s.BGColor, 48))
	}
	if len(codes) == 0 {
		return line
	}
	return "\x1b[" + strings.Join(codes, ";") + "m" + line + "\x1b[0m"
}

// sgr builds the SGR parameter group for a colour; base is 38 for foreground
// and 48 for background in the extended-colour forms.
func sgr(color string, base int) string {
	if strings.HasPrefix(color, "#") {
		if n, ok := hexColorIndex(color); ok {
			return strconv.Itoa(base) + ";5;" + strconv.Itoa(n)
		}
	}
	if n, err := strconv.Atoi(strings.TrimSpace(color)); err == nil && n >= 0 && n <= 255 {
		if n < 16 {
			fg := [16]int{30, 31, 32, 33, 34, 35, 36, 37, 90, 91, 92, 93, 94, 95, 96, 97}
			bg := [16]int{40, 41, 42, 43, 44, 45, 46, 47, 100, 101, 102, 103, 104, 105, 106, 107}
			if base == 38 {
				return strconv.Itoa(fg[n])
			}
			return strconv.Itoa(bg[n])
		}
		return strconv.Itoa(base) + ";5;" + strconv.Itoa(n)
	}
	// Unknown color name: fall back to a stable 256-color slot.
	return strconv.Itoa(base) + ";5;" + strconv.Itoa(16+colorIndex(color)%239)
}

// hexColorIndex approximates a hex color with the nearest 256-color index.
func hexColorIndex(color string) (int, bool) {
	hex := color[1:]
	if len(hex) == 3 {
		hex = string([]byte{hex[0], hex[0], hex[1], hex[1], hex[2], hex[2]})
	}
	if len(hex) != 6 {
		return 0, false
	}
	v, err := strconv.ParseUint(hex, 16, 32)
	if err != nil {
		return 0, false
	}
	r, g, b := int(v>>16)&0xff, int(v>>8)&0xff, int(v)&0xff

	// Near-grey colors map onto the 24-step greyscale ramp.
	lo, hi := min(r, g, b), max(r, g, b)
	if hi-lo < 16 {
		gray := (r + g + b) / 3
		if gray < 8 {
			return 16, true
		}
		return 232 + (gray-8)*25/238, true
	}

	// Otherwise use the 6x6x6 color cube.
	q := func(c int) int {
		if c < 48 {
			return 0
		}
		if v := (c - 35) / 40; v < 5 {
			return v + 1
		}
		return 5
	}
	return 16 + 36*q(r) + 6*q(g) + q(b), true
}

// colorIndex maps a named color onto a stable index in the 256-color space.
func colorIndex(name string) int {
	h := 0
	for _, r := range name {
		h = h*31 + int(r)
	}
	if h < 0 {
		h = -h
	}
	return h % 239
}
