// Package figlet implements FIGlet banner text generation.
package figlet

import (
	"strings"
	"unicode/utf8"
)

// letterSpacing is the blank column inserted between two adjacent characters.
// It keeps neighbouring glyphs from touching; the character cell itself already
// carries whatever side bearing the font gives it.
const letterSpacing = 1

// Font represents a FIGlet font.
type Font struct {
	Name     string
	Letters  map[rune][]string // character to lines mapping
	Height   int
	Comments string
}

// Standard fonts (simplified representations)
var (
	// Standard font - the classic FIGlet font
	Standard = &Font{
		Name:     "Standard",
		Height:   6,
		Comments: "Standard FIGlet font",
		Letters: map[rune][]string{
			'A': {"    #    ", "   # #   ", "  #   #  ", " #     # ", "#######", "       "},
			'B': {"####### ", "#      #", "####### ", "#      #", "####### ", "       "},
			'C': {" ###### ", "#      #", "#      ", "#      #", " ###### ", "       "},
			'D': {"######  ", "#     # ", "#     # ", "#     # ", "######  ", "       "},
			'E': {"#######", "#      ", "#####  ", "#      ", "#######", "       "},
			'F': {"#######", "#      ", "#####  ", "#      ", "#      ", "       "},
			'G': {" ###### ", "#      #", "#      ", "#     ##", " ###### ", "       "},
			'H': {"#     #", "#     #", "#######", "#     #", "#     #", "       "},
			'I': {"#######", "   #   ", "   #   ", "   #   ", "#######", "       "},
			'J': {"     ####", "      # ", "      # ", "#     # ", " #####  ", "       "},
			'K': {"#     #", "#    # ", "#####  ", "#    # ", "#     #", "       "},
			'L': {"#      ", "#      ", "#      ", "#      ", "#######", "       "},
			'M': {"#     #", "##   ##", "# # # #", "#     #", "#     #", "       "},
			'N': {"#     #", "##    #", "# #   #", "#  #  #", "#   # #", "       "},
			'O': {" ###### ", "#      #", "#      #", "#      #", " ###### ", "       "},
			'P': {"####### ", "#      #", "####### ", "#      ", "#      ", "       "},
			'Q': {" ###### ", "#      #", "#      #", "#     ##", " ######%", "       "},
			'R': {"####### ", "#      #", "####### ", "#    #  ", "#     # ", "       "},
			'S': {" ###### ", "#      ", " ###### ", "      # ", " ###### ", "       "},
			'T': {"#######", "   #   ", "   #   ", "   #   ", "   #   ", "       "},
			'U': {"#     #", "#     #", "#     #", "#     #", " ##### ", "       "},
			'V': {"#     #", "#     #", "#     #", "  # #  ", "   #   ", "       "},
			'W': {"#     #", "#     #", "# # # #", "##   ##", "#     #", "       "},
			'X': {"#     #", "  # #  ", "   #   ", "  # #  ", "#     #", "       "},
			'Y': {"#     #", "  # #  ", "   #   ", "   #   ", "   #   ", "       "},
			'Z': {"#######", "     # ", "   #   ", " #     ", "#######", "       "},
			'0': {" ###### ", "#      #", "#    # #", "#   #  #", " ###### ", "       "},
			'1': {"   #   ", "  ##   ", "   #   ", "   #   ", "#######", "       "},
			'2': {" ###### ", "       #", "  ##### ", " #      ", "#######", "       "},
			'3': {" ###### ", "       #", "   #### ", "       #", " ###### ", "       "},
			'4': {"#      #", "#     ##", "#######", "      # ", "      # ", "       "},
			'5': {"#######", "#      ", "#######", "       #", "#######", "       "},
			'6': {" ###### ", "#      ", "#######", "#      #", " ###### ", "       "},
			'7': {"#######", "     # ", "    #  ", "   #   ", "  #    ", "       "},
			'8': {" ###### ", "#      #", " ###### ", "#      #", " ###### ", "       "},
			'9': {" ###### ", "#      #", " #######", "       #", " ###### ", "       "},
			' ': {"  ", "  ", "  ", "  ", "  ", "  "},
		},
	}

	// Small font - smaller version
	Small = &Font{
		Name:     "Small",
		Height:   5,
		Comments: "Small FIGlet font",
		Letters: map[rune][]string{
			'A': {" ## ", "#  #", "####", "#  #", "    "},
			'B': {"### ", "#  #", "### ", "#  #", "####"},
			'C': {" ###", "#   ", "#   ", "#   ", " ###"},
			'D': {"### ", "#  #", "#  #", "#  #", "### "},
			'E': {"####", "#   ", "### ", "#   ", "####"},
			'F': {"####", "#   ", "### ", "#   ", "#   "},
			'G': {" ###", "#   ", "#  ##", "#  #", " ###"},
			'H': {"#  #", "#  #", "####", "#  #", "#  #"},
			'I': {"###", " # ", " # ", " # ", "###"},
			'J': {"  ##", "   #", "   #", "#  #", " ## "},
			'K': {"#  #", "# # ", "##  ", "# # ", "#  #"},
			'L': {"#   ", "#   ", "#   ", "#   ", "####"},
			'M': {"#   #", "## ##", "# # #", "#   #", "#   #"},
			'N': {"#   #", "##  #", "# # #", "#  ##", "#   #"},
			'O': {" ###", "#   #", "#   #", "#   #", " ###"},
			'P': {"### ", "#  #", "### ", "#   ", "#   "},
			'Q': {" ###", "#   #", "#   #", "#  ##", " ####"},
			'R': {"### ", "#  #", "### ", "# # ", "#  #"},
			'S': {" ###", "#   ", " ###", "   #", "### "},
			'T': {"####", " # ", " # ", " # ", " # "},
			'U': {"#  #", "#  #", "#  #", "#  #", " ## "},
			'V': {"#   #", "#   #", " # # ", " # # ", "  #  "},
			'W': {"#   #", "#   #", "# # #", "## ##", "#   #"},
			'X': {"#   #", " # # ", "  #  ", " # # ", "#   #"},
			'Y': {"#   #", " # # ", "  #  ", "  #  ", "  #  "},
			'Z': {"####", "  # ", " #  ", "#   ", "####"},
			'0': {" ###", "#  #", "#  #", "#  #", " ###"},
			'1': {" # ", "## ", " # ", " # ", "###"},
			'2': {"###", "  #", " # ", "#  ", "####"},
			'3': {"###", "  #", " ##", "  #", "###"},
			'4': {"#  #", "#  #", "####", "   #", "   #"},
			'5': {"####", "#   ", "### ", "   #", "### "},
			'6': {" ###", "#   ", "### ", "#  #", " ###"},
			'7': {"####", "   #", "  # ", " #  ", " #  "},
			'8': {" ###", "#  #", " ###", "#  #", " ###"},
			'9': {" ###", "#  #", " ####", "   #", " ###"},
			' ': {"   ", "   ", "   ", "   ", "   "},
		},
	}

	// Big font
	Big = &Font{
		Name:     "Big",
		Height:   7,
		Comments: "Big FIGlet font",
		Letters: map[rune][]string{
			'A': {"     #     ", "    # #    ", "   #   #   ", "  #     #  ", " #       # ", "###########", "         # "},
			'B': {"########  ", "#       # ", "########  ", "#       # ", "########  ", "#       # ", "########  "},
			'C': {"  #######  ", " #       # ", "#         ", "#         ", "#         ", " #       # ", "  #######  "},
			'D': {"########   ", "#       #  ", "#        # ", "#        # ", "#        # ", "#       #  ", "########   "},
			'E': {"##########", "#         ", "########  ", "#         ", "#         ", "#         ", "##########"},
			'F': {"##########", "#         ", "########  ", "#         ", "#         ", "#         ", "#         "},
			'G': {"  #######  ", " #       # ", "#         ", "#         ", "#       ###", " #       # ", "  #######  "},
			'H': {"#         #", "#         #", "###########", "#         #", "#         #", "#         #", "#         #"},
			'I': {"##########", "    #     ", "    #     ", "    #     ", "    #     ", "    #     ", "##########"},
			'J': {"     ######", "       #  ", "       #  ", "       #  ", "#      #  ", " #    #   ", "  ####    "},
			'K': {"#        #", "#       # ", "######   ", "#       # ", "#        #", "#        #", "#        #"},
			'L': {"#         ", "#         ", "#         ", "#         ", "#         ", "#         ", "##########"},
			'M': {"#         #", "##       ##", "# #     # #", "#  #   #  #", "#   # #   #", "#    #    #", "#         #"},
			'N': {"#         #", "##        #", "# #       #", "#  #      #", "#   #     #", "#    #    #", "#     #   #"},
			'O': {"  #######  ", " #       # ", "#         #", "#         #", "#         #", " #       # ", "  #######  "},
			'P': {"#########  ", "#        # ", "#        # ", "#########  ", "#          ", "#          ", "#          "},
			'Q': {"  #######  ", " #       # ", "#         #", "#         #", "#       ###", " #       # ", "  ####### #"},
			'R': {"#########  ", "#        # ", "#        # ", "#########  ", "#       #  ", "#        # ", "#         #"},
			'S': {"  ######## ", " #        ", "  #######  ", "         # ", "         # ", " #       # ", "  #######  "},
			'T': {"###########", "     #     ", "     #     ", "     #     ", "     #     ", "     #     ", "     #     "},
			'U': {"#         #", "#         #", "#         #", "#         #", "#         #", " #       # ", "  #######  "},
			'V': {"#         #", "#         #", " #       # ", "  #     #  ", "   #   #   ", "    # #    ", "     #     "},
			'W': {"#         #", "#    #    #", "#    #    #", "#  #   #  #", "##       ##", "#         #", "#         #"},
			'X': {"#         #", " #       # ", "  #     #  ", "   #   #   ", "  #     #  ", " #       # ", "#         #"},
			'Y': {"#         #", " #       # ", "  #     #  ", "   #   #   ", "    # #    ", "     #     ", "     #     "},
			'Z': {"###########", "        # ", "      #   ", "    #     ", "  #       ", " #        ", "###########"},
			'0': {"  #######  ", " #       # ", "#    #   # ", "#   # #  # ", "#  #   # # ", " #       # ", "  #######  "},
			'1': {"    #     ", "   ##     ", "    #     ", "    #     ", "    #     ", "    #     ", "##########"},
			'2': {"  #######  ", " #       # ", "        #  ", "      #    ", "    #      ", "  #        ", "###########"},
			'3': {"  #######  ", " #       # ", "        #  ", "   ######  ", "        #  ", " #       # ", "  #######  "},
			'4': {"#        #", "#       # ", "#      #  ", "#######   ", "       #  ", "       #  ", "       #  "},
			'5': {"##########", "#         ", "########  ", "         # ", "         # ", " #       # ", "  #######  "},
			'6': {"  #######  ", " #        ", "########  ", "#       # ", "#       # ", " #       # ", "  #######  "},
			'7': {"##########", "        # ", "       #  ", "      #   ", "     #    ", "    #     ", "   #      "},
			'8': {"  #######  ", " #       # ", " #       # ", "  #######  ", " #       # ", " #       # ", "  #######  "},
			'9': {"  #######  ", " #       # ", " #       # ", "  #########", "         # ", "        #  ", "  #######  "},
			' ': {"           ", "           ", "           ", "           ", "           ", "           ", "           "},
		},
	}

	// Shadow font
	Shadow = &Font{
		Name:     "Shadow",
		Height:   6,
		Comments: "Shadow FIGlet font",
		Letters: map[rune][]string{
			'A': {"    #    ", "   # #   ", "  #   #  ", " #     # ", "#######", "       "},
			'B': {"####### ", "#      #", "####### ", "#      #", "####### ", "       "},
			'C': {" ###### ", "#      #", "#      ", "#      #", " ###### ", "       "},
			'D': {"######  ", "#     # ", "#     # ", "#     # ", "######  ", "       "},
			'E': {"#######", "#      ", "#####  ", "#      ", "#######", "       "},
			'F': {"#######", "#      ", "#####  ", "#      ", "#      ", "       "},
			'G': {" ###### ", "#      #", "#      ", "#     ##", " ###### ", "       "},
			'H': {"#     #", "#     #", "#######", "#     #", "#     #", "       "},
			'I': {"#######", "   #   ", "   #   ", "   #   ", "#######", "       "},
			'J': {"     ####", "      # ", "      # ", "#     # ", " #####  ", "       "},
			'K': {"#     #", "#    # ", "#####  ", "#    # ", "#     #", "       "},
			'L': {"#      ", "#      ", "#      ", "#      ", "#######", "       "},
			'M': {"#     #", "##   ##", "# # # #", "#     #", "#     #", "       "},
			'N': {"#     #", "##    #", "# #   #", "#  #  #", "#   # #", "       "},
			'O': {" ###### ", "#      #", "#      #", "#      #", " ###### ", "       "},
			'P': {"####### ", "#      #", "####### ", "#      ", "#      ", "       "},
			'Q': {" ###### ", "#      #", "#      #", "#     ##", " ######%", "       "},
			'R': {"####### ", "#      #", "####### ", "#    #  ", "#     # ", "       "},
			'S': {" ###### ", "#      ", " ###### ", "      # ", " ###### ", "       "},
			'T': {"#######", "   #   ", "   #   ", "   #   ", "   #   ", "       "},
			'U': {"#     #", "#     #", "#     #", "#     #", " ##### ", "       "},
			'V': {"#     #", "#     #", "#     #", "  # #  ", "   #   ", "       "},
			'W': {"#     #", "#     #", "# # # #", "##   ##", "#     #", "       "},
			'X': {"#     #", "  # #  ", "   #   ", "  # #  ", "#     #", "       "},
			'Y': {"#     #", "  # #  ", "   #   ", "   #   ", "   #   ", "       "},
			'Z': {"#######", "     # ", "   #   ", " #     ", "#######", "       "},
			'0': {" ###### ", "#      #", "#    # #", "#   #  #", " ###### ", "       "},
			'1': {"   #   ", "  ##   ", "   #   ", "   #   ", "#######", "       "},
			'2': {" ###### ", "       #", "  ##### ", " #      ", "#######", "       "},
			'3': {" ###### ", "       #", "   #### ", "       #", " ###### ", "       "},
			'4': {"#      #", "#     ##", "#######", "      # ", "      # ", "       "},
			'5': {"#######", "#      ", "#######", "       #", "#######", "       "},
			'6': {" ###### ", "#      ", "#######", "#      #", " ###### ", "       "},
			'7': {"#######", "     # ", "    #  ", "   #   ", "  #    ", "       "},
			'8': {" ###### ", "#      #", " ###### ", "#      #", " ###### ", "       "},
			'9': {" ###### ", "#      #", " #######", "       #", " ###### ", "       "},
			' ': {"  ", "  ", "  ", "  ", "  ", "  "},
		},
	}

	// Banner3 font
	Banner3 = &Font{
		Name:     "Banner3",
		Height:   7,
		Comments: "Banner3 FIGlet font",
		Letters: map[rune][]string{
			'A': {"   AA   ", "  AAAA  ", " AA  AA ", "AAAAAAA", "AA   AA", "AA   AA", "       "},
			'B': {"BBBBBB ", "BB   BB", "BBBBBB ", "BB   BB", "BB   BB", "BBBBBB ", "       "},
			'C': {"  CCCC  ", " CC   CC", "CC     ", "CC     ", " CC   CC", "  CCCC  ", "       "},
			'D': {"DDDDD  ", "DD   DD", "DD    DD", "DD    DD", "DD   DD", "DDDDD  ", "       "},
			'E': {"EEEEEEE", "EE     ", "EEEEEE ", "EE     ", "EE     ", "EEEEEEE", "       "},
			'F': {"FFFFFFF", "FF     ", "FFFFF  ", "FF     ", "FF     ", "FF     ", "       "},
			'G': {"  GGGGG  ", " GG   GG ", "GG      ", "GG   GGG", " GG   GG ", "  GGGGG  ", "       "},
			'H': {"HH   HH", "HH   HH", "HHHHHHH", "HH   HH", "HH   HH", "HH   HH", "       "},
			'I': {"IIIIIII", "   II  ", "   II  ", "   II  ", "   II  ", "IIIIIII", "       "},
			'J': {"    JJJJJ", "      JJ ", "      JJ ", " JJ   JJ ", "  JJJJJ  ", "       ", "       "},
			'K': {"HH   HH", "HH  HH ", "HHHH   ", "HH  HH ", "HH   HH", "HH   HH", "       "},
			'L': {"LL     ", "LL     ", "LL     ", "LL     ", "LL     ", "LLLLLLL", "       "},
			'M': {"HH   HH", "HHH HHH", "HH H HH", "HH   HH", "HH   HH", "HH   HH", "       "},
			'N': {"HH   HH", "HHH  HH", "HH H HH", "HH  HHH", "HH   HH", "HH   HH", "       "},
			'O': {"  OOOOO  ", " OO   OO ", "OO     OO", "OO     OO", " OO   OO ", "  OOOOO  ", "       "},
			'P': {"PPPPPP ", "PP   PP", "PPPPPP ", "PP     ", "PP     ", "PP     ", "       "},
			'Q': {"  QQQQQ  ", " QQ   QQ ", "QQ     QQ", "QQ   QQQQ", " QQ   QQ ", "  QQQQQ Q", "       "},
			'R': {"RRRRRR ", "RR   RR", "RRRRRR ", "RR  RR  ", "RR   RR", "RR   RR", "       "},
			'S': {"  SSSSS  ", " SS    ", "  SSSSS  ", "      SS ", " SS    ", "  SSSSS  ", "       "},
			'T': {"TTTTTTT", "   TT  ", "   TT  ", "   TT  ", "   TT  ", "   TT  ", "       "},
			'U': {"UU   UU", "UU   UU", "UU   UU", "UU   UU", "UU   UU", " UUUUU ", "       "},
			'V': {"UU   UU", "UU   UU", "UU   UU", " UU UU ", "  UUU  ", "   U   ", "       "},
			'W': {"UU   UU", "UU   UU", "UU H UU", "UU H UU", "HH   HH", "UU   UU", "       "},
			'X': {"UU   UU", " UU UU ", "  UUU  ", "  UUU  ", " UU UU ", "UU   UU", "       "},
			'Y': {"UU   UU", " UU UU ", "  UUU  ", "   U   ", "   U   ", "   U   ", "       "},
			'Z': {"ZZZZZZZ", "     ZZ", "   ZZ  ", " ZZ    ", "ZZ     ", "ZZZZZZZ", "       "},
			'0': {"  00000  ", " 00   00 ", "00  0  00", "00  0  00", " 00   00 ", "  00000  ", "       "},
			'1': {"   11   ", "  111   ", "   11   ", "   11   ", "   11   ", "1111111 ", "       "},
			'2': {"  22222  ", " 22   22 ", "     22  ", "   22    ", " 22      ", "2222222 ", "       "},
			'3': {"  33333  ", " 33   33 ", "    333  ", "    333  ", " 33   33 ", "  33333  ", "       "},
			'4': {"44   44", "44   44", "4444444", "    44 ", "    44 ", "    44 ", "       "},
			'5': {"5555555", "55     ", "55555  ", "     55", "55   55", " 55555 ", "       "},
			'6': {"  66666  ", " 66     ", "6666666 ", "66    66", " 66   66 ", "  66666  ", "       "},
			'7': {"7777777", "     77", "    77 ", "   77  ", "  77   ", " 77    ", "       "},
			'8': {"  88888  ", " 88   88 ", " 88   88 ", "  88888  ", " 88   88 ", "  88888  ", "       "},
			'9': {"  99999  ", " 99   99 ", " 99   99 ", "  999999 ", "      99 ", "  99999  ", "       "},
			' ': {"       ", "       ", "       ", "       ", "       ", "       ", "       "},
		},
	}
)

// AvailableFonts returns all available fonts: the built-in fonts first, then
// the fonts discovered in the system's figlet directories (see external.go).
// The scan happens on the first call and is cached from then on. On a name
// collision the built-in wins — an installed "Standard.flf" does not replace
// the built-in Standard — and external fonts are otherwise ordinary entries
// that GetFont finds case-insensitively just like the built-ins.
func AvailableFonts() []*Font {
	builtins := []*Font{Standard, Small, Big, Shadow, Banner3}
	externalOnce.Do(func() { externalFonts = loadExternalFonts() })

	taken := make(map[string]bool, len(builtins))
	for _, f := range builtins {
		taken[strings.ToLower(f.Name)] = true
	}
	out := make([]*Font, 0, len(builtins)+len(externalFonts))
	out = append(out, builtins...)
	for _, f := range externalFonts {
		if !taken[strings.ToLower(f.Name)] {
			out = append(out, f)
		}
	}
	return out
}

// GetFont returns a font by name (case-insensitive).
func GetFont(name string) *Font {
	for _, f := range AvailableFonts() {
		if strings.EqualFold(f.Name, name) {
			return f
		}
	}
	return Standard
}

// CellWidth returns how many columns one character occupies in the font.
//
// Every glyph is padded out to this width before it is laid down, so a
// character always covers a rectangle and the rows of a banner stay in the
// same columns from top to bottom. The space character gets this width too,
// which is what makes a space in the input read as a word gap: without it the
// narrow stub glyphs the fonts carry for ' ' would squeeze the text together
// and throw every character after the space out of column.
func (f *Font) CellWidth() int {
	w := 0
	for _, glyph := range f.Letters {
		for _, row := range glyph {
			if n := utf8.RuneCountInString(row); n > w {
				w = n
			}
		}
	}
	if w < 1 {
		w = 1
	}
	return w
}

// Rows returns the number of artwork rows in the font.
func (f *Font) Rows() int {
	if f.Height > 0 {
		return f.Height
	}
	w := 0
	for _, glyph := range f.Letters {
		if len(glyph) > w {
			w = len(glyph)
		}
	}
	if w < 1 {
		w = 1
	}
	return w
}

// glyph returns ch's artwork normalised to a rectangular cell: exactly
// Rows() rows, each exactly CellWidth() columns wide. Glyphs shorter than the
// cell are padded with blanks on the right and glyphs with fewer rows than the
// font is tall are padded with blank rows, so every character contributes the
// same amount of width and height to the banner. Characters the font does not
// know about — and the space itself — become a blank cell.
func (f *Font) glyph(ch rune, cell, height int) []string {
	rows, ok := f.Letters[ch]
	if !ok {
		// Unknown characters fall back to the font's blank glyph.
		rows = f.Letters[' ']
	}

	out := make([]string, height)
	for j := range out {
		row := ""
		if j < len(rows) {
			row = rows[j]
		}
		if n := utf8.RuneCountInString(row); n < cell {
			row += strings.Repeat(" ", cell-n)
		}
		out[j] = row
	}
	return out
}

// Width returns how many columns RenderGrid lays text across, and therefore how
// wide the banner is before its trailing blanks are trimmed. It counts runes
// rather than bytes so multi-byte input does not skew the measurement, and it
// charges every character — spaces included — the font's cell width, so the
// result matches the grid RenderGrid produces.
func (f *Font) Width(text string) int {
	if f == nil {
		f = Standard
	}
	runes := []rune(strings.ToUpper(text))
	if len(runes) == 0 {
		return 0
	}
	return len(runes)*f.CellWidth() + (len(runes)-1)*letterSpacing
}

// RenderGrid lays text out as a fixed-width grid: exactly font.Rows() lines,
// each exactly font.Width(text) columns wide, with every character sitting in
// its own cell. Spaces are ordinary blank cells, which is what keeps "A B"
// aligned with "AB" instead of collapsing the gap between the words and sliding
// everything after the space out of column.
//
// Render right-trims these lines; use RenderGrid when the caller needs the rows
// to stay the same width, for example when it will be measured column by
// column.
func RenderGrid(text string, font *Font) string {
	if font == nil {
		font = Standard
	}

	runes := []rune(strings.ToUpper(text))
	cell := font.CellWidth()
	lines := make([]string, font.Rows())
	sep := strings.Repeat(" ", letterSpacing)

	for i, ch := range runes {
		glyph := font.glyph(ch, cell, len(lines))
		for j := range lines {
			lines[j] += glyph[j]
			// Add spacing between letters
			if i < len(runes)-1 {
				lines[j] += sep
			}
		}
	}

	return strings.Join(lines, "\n")
}

// Render renders text using the specified font, with the trailing blank columns
// of each row trimmed off.
func Render(text string, font *Font) string {
	grid := RenderGrid(text, font)

	lines := strings.Split(grid, "\n")
	for i := range lines {
		lines[i] = strings.TrimRight(lines[i], " ")
	}
	return strings.Join(lines, "\n")
}
