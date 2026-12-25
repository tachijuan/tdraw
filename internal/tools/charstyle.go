package tools

import "fmt"

// DrawChars is the character cycle that the "," and "." keys step through for
// every tool that paints a character: the pencil and the fill tool.
//
// The order is deliberate. It runs from the densest texture to the lightest, so
// "," always moves toward a solid fill and "." toward a sparse one, and the
// cycle wraps around at both ends. The four block shades come first and the
// ASCII hatches after them because the cycle answers one question — how much
// ink does a cell carry — and mixing the two families would make the order
// impossible to predict.
//
// It is exported so the status bar and the help overlay can describe the cycle
// from the one list instead of repeating it.
var DrawChars = []rune{'█', '▓', '▒', '░', '#', '*', '=', '~', '.'}

// drawCharNames names each entry of DrawChars, so the status line can say what
// the selected character looks like and not only show the glyph.
var drawCharNames = [...]string{
	"solid block",
	"dark shade",
	"medium shade",
	"light shade",
	"hash",
	"asterisk",
	"equals",
	"tilde",
	"dot",
}

// DrawCharCount returns how many characters the "," / "." cycle holds.
func DrawCharCount() int { return len(DrawChars) }

// drawCharIndex returns cur's position in DrawChars, or -1 when cur is not part
// of the cycle.
func drawCharIndex(cur rune) int {
	for i, r := range DrawChars {
		if r == cur {
			return i
		}
	}
	return -1
}

// nextDrawChar returns the character dir steps away from cur in DrawChars.
// dir is +1 to move toward the lighter end of the cycle and -1 to move toward
// the denser one; the walk wraps around at both ends.
//
// A character outside the cycle (one set through SetStyle, or loaded from a
// document) has no position to step away from, so the press enters the cycle at
// the end it points at: forward lands on DrawChars[0] and backward on the last
// entry. Entering at the pointed-at end keeps the first press predictable
// instead of snapping to the densest block whatever the tool happened to be
// drawing with.
func nextDrawChar(cur rune, dir int) rune {
	if dir < 0 {
		dir = -1
	} else {
		dir = 1
	}
	if i := drawCharIndex(cur); i >= 0 {
		n := (i + dir) % len(DrawChars)
		if n < 0 {
			n += len(DrawChars)
		}
		return DrawChars[n]
	}
	if dir < 0 {
		return DrawChars[len(DrawChars)-1]
	}
	return DrawChars[0]
}

// drawCharName returns a short description of char for the status line, or the
// empty string when char is not part of the documented cycle.
func drawCharName(char rune) string {
	if i := drawCharIndex(char); i >= 0 {
		return drawCharNames[i]
	}
	return ""
}

// DrawCharStatus renders the status-bar fragment describing a drawing
// character: the glyph, what it looks like, where it sits in the cycle and the
// keys that change it. label names the tool's role in the message ("draw" or
// "fill").
//
// A character outside the cycle simply carries no name and no position, so an
// unexpected glyph renders as a bare character rather than as a misleading
// "1/9".
func DrawCharStatus(label string, char rune) string {
	s := fmt.Sprintf("%s %s", label, string(char))
	if name := drawCharName(char); name != "" {
		s += " " + name
		if i := drawCharIndex(char); i >= 0 {
			s += fmt.Sprintf(" %d/%d", i+1, len(DrawChars))
		}
	}
	return s + " [,.]"
}
