// Package figlet implements FIGlet banner text generation.
package figlet

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// The smushmode bit field, exactly as figlet(1)'s smush.c defines it. The
// bits say which character pairs may overlap when two glyphs are laid on top
// of each other; spaces always smush regardless of the mode.
const (
	smEqual     = 1   // overlapping equal characters merge into themselves
	smLowline   = 2   // '_' yields to any character in the hierarchy below
	smHierarchy = 4   // "|", "/\", "[]", "{}", "()", "<>" — later beats earlier
	smPair      = 8   // "[+]", "{+}", "(+)" smush into "|"
	smBigX      = 16  // "/+\" becomes "|", ">+<" becomes "X"
	smHardblank = 32  // hardblank + hardblank becomes a hardblank
	smKern      = 64  // kern only: blanks smush, nothing else does
	smSmush     = 128 // master smush enable
)

// defaultSmushMode is the smushmode applied to fonts that carry no header to
// read it from — the built-in fonts. It is the mode figlet(1) settles on for
// the fonts whose headers do not specify one (SM_SMUSH plus the equal,
// lowline, hierarchy and pair rules), i.e. ordinary kerning.
const defaultSmushMode = smSmush | smEqual | smLowline | smHierarchy | smPair

// Font represents a FIGlet font.
type Font struct {
	Name     string
	Letters  map[rune][]string // character to lines mapping
	Height   int
	Comments string
	// HardBlank is the font's hardblank character, or 0 when the font has
	// none (the built-in fonts do not). Glyph rows keep the hardblank as it
	// appears in the font file: unlike an ordinary space it resists smushing,
	// which is what keeps a space in the input reading as a word gap. Render
	// prints hardblanks as spaces, the way the figlet(1) binary does.
	HardBlank rune
	// SmushMode is the font's smushmode: the bit field that says which
	// smushing rules figlet(1) applies to this font's glyphs. Fonts read from
	// a .flf/.flc header carry their own; the built-in fonts get
	// defaultSmushMode. See the SM_ constants below.
	SmushMode int
}

// Standard fonts (simplified representations).
//
// Every built-in font draws its space glyph out of the '$' hardblank, the way
// the real .flf fonts encode it: hardblanks resist smushing, so a space in the
// input keeps its word gap instead of being eaten by the letters around it.
// Rendering prints hardblanks as spaces, and '$' appears in no glyph art.
//
// The glyphs below are full-cell block art: each one fills its rows with no
// side bearings, the way they were drawn for a layout that gave every character
// its own cell. The layout engine smushes glyphs at their natural widths, so
// init pads every glyph row out to a uniform cell width with hardblanks (see
// padBuiltinGlyphs) — the hardblank padding is what keeps the block art from
// running into itself under smushing.
var (
	// Standard font - the classic FIGlet font
	Standard = &Font{
		Name:      "Standard",
		Height:    6,
		Comments:  "Standard FIGlet font",
		HardBlank: '$',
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
			'3': {"###### ", "      #", "  #### ", "      #", "###### ", "      "},
			'4': {"#      #", "#     ##", "#######", "      # ", "      # ", "       "},
			'5': {"#######", "#      ", "#######", "       #", "#######", "       "},
			'6': {" ###### ", "#      ", "#######", "#      #", " ###### ", "       "},
			'7': {"#######", "     # ", "    #  ", "   #   ", "  #    ", "       "},
			'8': {" ###### ", "#      #", " ###### ", "#      #", " ###### ", "       "},
			'9': {" ###### ", "#      #", " #######", "       #", " ###### ", "       "},
			' ': {"$$", "$$", "$$", "$$", "$$", "$$"},
		},
	}

	// Small font - smaller version
	Small = &Font{
		Name:      "Small",
		Height:    5,
		Comments:  "Small FIGlet font",
		HardBlank: '$',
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
			' ': {"$$$", "$$$", "$$$", "$$$", "$$$"},
		},
	}

	// Big font
	Big = &Font{
		Name:      "Big",
		Height:    7,
		Comments:  "Big FIGlet font",
		HardBlank: '$',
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
			'S': {" ######## ", "#        ", " #######  ", "        # ", "        # ", "#       # ", " #######  "},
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
			'3': {" #######  ", "#       # ", "       #  ", "  ######  ", "       #  ", "#       # ", " #######  "},
			'4': {"#        #", "#       # ", "#      #  ", "#######   ", "       #  ", "       #  ", "       #  "},
			'5': {"##########", "#         ", "########  ", "         # ", "         # ", " #       # ", "  #######  "},
			'6': {"  #######  ", " #        ", "########  ", "#       # ", "#       # ", " #       # ", "  #######  "},
			'7': {"##########", "        # ", "       #  ", "      #   ", "     #    ", "    #     ", "   #      "},
			'8': {" #######  ", "#       # ", "#       # ", " #######  ", "#       # ", "#       # ", " #######  "},
			'9': {" #######  ", "#       # ", "#       # ", " #########", "        # ", "       #  ", " #######  "},
			' ': {"$$$$$$$$$$$", "$$$$$$$$$$$", "$$$$$$$$$$$", "$$$$$$$$$$$", "$$$$$$$$$$$", "$$$$$$$$$$$", "$$$$$$$$$$$"},
		},
	}

	// Shadow font
	Shadow = &Font{
		Name:      "Shadow",
		Height:    6,
		Comments:  "Shadow FIGlet font",
		HardBlank: '$',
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
			'3': {"###### ", "      #", "  #### ", "      #", "###### ", "      "},
			'4': {"#      #", "#     ##", "#######", "      # ", "      # ", "       "},
			'5': {"#######", "#      ", "#######", "       #", "#######", "       "},
			'6': {" ###### ", "#      ", "#######", "#      #", " ###### ", "       "},
			'7': {"#######", "     # ", "    #  ", "   #   ", "  #    ", "       "},
			'8': {" ###### ", "#      #", " ###### ", "#      #", " ###### ", "       "},
			'9': {" ###### ", "#      #", " #######", "       #", " ###### ", "       "},
			' ': {"$$", "$$", "$$", "$$", "$$", "$$"},
		},
	}

	// Banner3 font
	Banner3 = &Font{
		Name:      "Banner3",
		Height:    7,
		Comments:  "Banner3 FIGlet font",
		HardBlank: '$',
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
			'J': {"   JJJJJ", "     JJ ", "     JJ ", "JJ   JJ ", "  JJJJJ ", "      ", "      "},
			'K': {"HH   HH", "HH  HH ", "HHHH   ", "HH  HH ", "HH   HH", "HH   HH", "       "},
			'L': {"LL     ", "LL     ", "LL     ", "LL     ", "LL     ", "LLLLLLL", "       "},
			'M': {"HH   HH", "HHH HHH", "HH H HH", "HH   HH", "HH   HH", "HH   HH", "       "},
			'N': {"HH   HH", "HHH  HH", "HH H HH", "HH  HHH", "HH   HH", "HH   HH", "       "},
			'O': {"  OOOOO  ", " OO   OO ", "OO     OO", "OO     OO", " OO   OO ", "  OOOOO  ", "       "},
			'P': {"PPPPPP ", "PP   PP", "PPPPPP ", "PP     ", "PP     ", "PP     ", "       "},
			'Q': {"  QQQQQ  ", " QQ   QQ ", "QQ     QQ", "QQ   QQQQ", " QQ   QQ ", "  QQQQQ Q", "       "},
			'R': {"RRRRRR ", "RR   RR", "RRRRRR ", "RR  RR  ", "RR   RR", "RR   RR", "       "},
			'S': {" SSSSS  ", "SS    ", " SSSSS  ", "     SS ", "SS    ", " SSSSS  ", "      "},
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
			'3': {" 33333  ", "33   33 ", "   333  ", "   333  ", "33   33 ", " 33333  ", "      "},
			'4': {"44   44", "44   44", "4444444", "    44 ", "    44 ", "    44 ", "       "},
			'5': {"5555555", "55     ", "55555  ", "     55", "55   55", " 55555 ", "       "},
			'6': {"  66666  ", " 66     ", "6666666 ", "66    66", " 66   66 ", "  66666  ", "       "},
			'7': {"7777777", "     77", "    77 ", "   77  ", "  77   ", " 77    ", "       "},
			'8': {" 88888  ", "88   88 ", "88   88 ", " 88888  ", "88   88 ", " 88888  ", "      "},
			'9': {" 99999  ", "99   99 ", "99   99 ", " 999999 ", "     99 ", " 99999  ", "      "},
			' ': {"$$$$$$$", "$$$$$$$", "$$$$$$$", "$$$$$$$", "$$$$$$$", "$$$$$$$", "$$$$$$$"},
		},
	}
)

// The built-in fonts are drawn by hand in this file and carry no .flf header,
// so they have no smushmode of their own; give them the same default kerning
// rules figlet(1) applies to a font whose header does not specify one, and pad
// their glyphs out to uniform cells so the smushing rules cannot bite into the
// block art (see padBuiltinGlyphs).
func init() {
	for _, f := range []*Font{Standard, Small, Big, Shadow, Banner3} {
		f.SmushMode = defaultSmushMode
		padBuiltinGlyphs(f)
	}
}

// padBuiltinGlyphs pads every row of every glyph of a built-in font out to the
// font's uniform cell width — one column wider than its widest artwork row —
// with the font's hardblank.
//
// The built-in glyphs are full-cell block art with no side bearings: they were
// drawn for a layout that gave every character its own cell, and laid out at
// their natural widths the full-width runs of neighbouring letters fuse into
// one and the diagonals run into each other. The hardblank padding restores
// the cell each glyph was drawn for: every row ends in a hardblank, and a
// hardblank resists smushing, so the overlap between any two built-in glyphs
// computes to zero and the banner is the cells laid side by side — the extra
// column being the separator between them. It is also what the space glyph
// already relied on: a space reads as a full cell of hardblanks, a word gap
// smushing cannot eat. '$' appears in no glyph art, so the padding cannot
// collide with it.
func padBuiltinGlyphs(f *Font) {
	w := 0
	for _, glyph := range f.Letters {
		for _, row := range glyph {
			if n := utf8.RuneCountInString(row); n > w {
				w = n
			}
		}
	}
	w++ // the separator column between two cells
	for ch, glyph := range f.Letters {
		padded := make([]string, len(glyph))
		for j, row := range glyph {
			if n := utf8.RuneCountInString(row); n < w {
				row += strings.Repeat(string(f.HardBlank), w-n)
			}
			padded[j] = row
		}
		f.Letters[ch] = padded
	}
}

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

// CellWidth returns the width of the font's widest glyph row.
//
// It is a rough per-character measure rather than the layout pitch: glyphs are
// laid out at their own natural widths and smushed together (see layout), so a
// narrow character occupies fewer columns than this. The built-in fonts pad
// every glyph out to a uniform cell (see padBuiltinGlyphs), so for them this is
// exactly the pitch; for external fonts it stays the conservative upper bound
// it always was. Callers that need the real column of a character use Width or
// CaretColumn, which measure the laid-out banner.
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

// glyphRows returns ch's artwork normalised to the font's height: exactly
// Rows() rows, each padded with blanks to the glyph's own natural width — the
// widest of its rows. Padding to the glyph and not to the font's widest glyph
// is what keeps the spacing right: real FIGlet fonts carry their side bearings
// in the glyph art, and every character laid out at one uniform cell width
// (plus a separator) would leave the banner with a wide gap around every narrow
// letter. A character the font does not know about falls back to its uppercase
// when the font carries one (the built-in fonts are uppercase-only), and
// otherwise to the font's blank glyph, the way the figlet(1) binary prints a
// character it does not know.
func (f *Font) glyphRows(ch rune) []string {
	rows, ok := f.Letters[ch]
	if !ok {
		// The built-in fonts carry uppercase art only, so a lowercase letter
		// would fall through to the blank glyph and vanish from the banner.
		// Fall back to the character's uppercase when the font has it — the
		// case-folding a user typing "Hello" into a built-in font expects —
		// and only then to the font's blank glyph, the way the figlet(1)
		// binary prints a character it does not know.
		if up := unicode.ToUpper(ch); up != ch {
			if rows2, ok2 := f.Letters[up]; ok2 {
				rows, ok = rows2, true
			}
		}
	}
	if !ok {
		rows = f.Letters[' ']
	}

	w := 0
	for _, row := range rows {
		if n := utf8.RuneCountInString(row); n > w {
			w = n
		}
	}

	out := make([]string, f.Rows())
	for j := range out {
		row := ""
		if j < len(rows) {
			row = rows[j]
		}
		if n := utf8.RuneCountInString(row); n < w {
			row += strings.Repeat(" ", w-n)
		}
		out[j] = row
	}
	return out
}

// glyphAt returns the rune at index i of a glyph row, or 0 past the end — the
// NUL a C string yields at and beyond its terminator, which the smushing rules
// below treat as "nothing here".
func glyphAt(row []rune, i int) rune {
	if i < 0 || i >= len(row) {
		return 0
	}
	return row[i]
}

// smushem is the port of figlet(1)'s smushem(): given two overlapping
// characters it returns the character their overlap produces, or false when
// the pair cannot overlap at all. The rules are figlet's own, in figlet's own
// order:
//
//   - a blank yields to whatever it overlaps with;
//   - a glyph narrower than two columns never overlaps (its art is too coarse
//     to share a column);
//   - with smushing off (pure kerning) only blanks smush;
//   - hardblanks resist: a hardblank overlapping anything but a blank or
//     another hardblank is a clash — this is what keeps a space in the input
//     readable as a word gap;
//   - the remaining SM_ rules say which pairs of art characters may merge and
//     which character wins the merge.
//
// prevWidth and currWidth are the widths of the glyph on the left and the one
// on the right, for the narrow-glyph rule.
func smushem(lch, rch rune, hardblank rune, prevWidth, currWidth, mode int) (rune, bool) {
	if lch == ' ' {
		return rch, true
	}
	if rch == ' ' {
		return lch, true
	}
	if prevWidth < 2 || currWidth < 2 {
		return 0, false
	}
	if mode&smSmush == 0 {
		return 0, false // kerning: blanks only
	}

	if mode&63 == 0 {
		// Universal overlapping: visible characters beat hardblanks, and
		// otherwise the character on the right wins.
		if lch == hardblank {
			return rch, true
		}
		if rch == hardblank {
			return lch, true
		}
		return rch, true
	}

	if mode&smHardblank != 0 && lch == hardblank && rch == hardblank {
		return hardblank, true
	}
	if lch == hardblank || rch == hardblank {
		return 0, false
	}

	if mode&smEqual != 0 && lch == rch {
		return lch, true
	}

	in := func(set string, r rune) bool { return strings.ContainsRune(set, r) }
	if mode&smLowline != 0 {
		if lch == '_' && in("|/\\[]{}()<>", rch) {
			return rch, true
		}
		if rch == '_' && in("|/\\[]{}()<>", lch) {
			return lch, true
		}
	}
	if mode&smHierarchy != 0 {
		if lch == '|' && in("/\\[]{}()<>", rch) {
			return rch, true
		}
		if rch == '|' && in("/\\[]{}()<>", lch) {
			return lch, true
		}
		if in("/\\", lch) && in("[]{}()<>", rch) {
			return rch, true
		}
		if in("/\\", rch) && in("[]{}()<>", lch) {
			return lch, true
		}
		if in("[]", lch) && in("{}()<>", rch) {
			return rch, true
		}
		if in("[]", rch) && in("{}()<>", lch) {
			return lch, true
		}
		if in("{}", lch) && in("()<>", rch) {
			return rch, true
		}
		if in("{}", rch) && in("()<>", lch) {
			return lch, true
		}
		if in("()", lch) && in("<>", rch) {
			return rch, true
		}
		if in("()", rch) && in("<>", lch) {
			return lch, true
		}
	}
	if mode&smPair != 0 {
		if (lch == '[' && rch == ']') || (rch == '[' && lch == ']') {
			return '|', true
		}
		if (lch == '{' && rch == '}') || (rch == '{' && lch == '}') {
			return '|', true
		}
		if (lch == '(' && rch == ')') || (rch == '(' && lch == ')') {
			return '|', true
		}
	}
	if mode&smBigX != 0 {
		if lch == '/' && rch == '\\' {
			return '|', true
		}
		if rch == '/' && lch == '\\' {
			return 'Y', true
		}
		if lch == '>' && rch == '<' {
			return 'X', true
		}
	}

	return 0, false
}

// smushamt is the port of figlet(1)'s smushamt(): the greatest overlap the
// two glyphs may take. Per row it measures how far the new glyph's leading
// blanks reach into the accumulated line's trailing blanks, plus one more
// column when the two boundary characters can smush (or the line's boundary is
// blank), and keeps the smallest of those measurements — the overlap has to
// work on every row, not just the easiest one.
//
// out is the accumulated banner (row by row, ragged lengths allowed exactly as
// in figlet's C strings), glyph the character being placed, and outlen the
// length of row 0 — figlet's global outlinelen.
func smushamt(out, glyph [][]rune, outlen, prevWidth, currWidth, mode int, hardblank rune) int {
	if mode&(smSmush|smKern) == 0 {
		return 0
	}
	maxsmush := currWidth
	for row := range glyph {
		outRow := out[row]

		// linebd: the last column of the accumulated row that is not blank
		// (figlet scans down from the row's terminator, so an all-blank or
		// empty row leaves ch1 blank or NUL at column 0).
		linebd := len(outRow)
		ch1 := glyphAt(outRow, linebd)
		for linebd > 0 && (ch1 == 0 || ch1 == ' ') {
			linebd--
			ch1 = glyphAt(outRow, linebd)
		}
		// charbd: the first column of the new glyph's row that is not blank.
		charbd := 0
		ch2 := glyphAt(glyph[row], charbd)
		for ch2 == ' ' {
			charbd++
			ch2 = glyphAt(glyph[row], charbd)
		}

		amt := charbd + outlen - 1 - linebd
		switch {
		case ch1 == 0 || ch1 == ' ':
			amt++
		case ch2 != 0:
			if _, ok := smushem(ch1, ch2, hardblank, prevWidth, currWidth, mode); ok {
				amt++
			}
		}
		if amt < maxsmush {
			maxsmush = amt
		}
	}
	if maxsmush < 0 {
		maxsmush = 0
	}
	return maxsmush
}

// addGlyph lays one glyph onto the accumulated banner rows, the port of
// figlet(1)'s addchar(): the last smushamt columns of the banner are combined
// with the glyph's first smushamt columns by smushem, and the glyph's rest is
// appended. A column whose pair clashes writes figlet's NUL, which truncates
// that row there — everything past the clash is dropped and the glyph's tail
// is appended after the truncation, exactly as the C string semantics do.
func addGlyph(out, glyph [][]rune, prevWidth, currWidth, mode int, hardblank rune) [][]rune {
	outlen := 0
	if len(out) > 0 {
		outlen = len(out[0])
	}
	amt := smushamt(out, glyph, outlen, prevWidth, currWidth, mode, hardblank)

	next := make([][]rune, len(glyph))
	for row := range glyph {
		var res []rune
		if row < len(out) {
			res = append(res, out[row]...)
		}
		for k := 0; k < amt; k++ {
			col := outlen - amt + k
			if col < 0 {
				col = 0
			}
			r, _ := smushem(glyphAt(res, col), glyph[row][k], hardblank, prevWidth, currWidth, mode)
			if col < len(res) {
				res[col] = r
			}
		}
		// Truncate at the first NUL any clash wrote, then append the glyph's
		// tail past the overlap.
		n := len(res)
		for i, r := range res {
			if r == 0 {
				n = i
				break
			}
		}
		res = append(res[:n], glyph[row][amt:]...)
		next[row] = res
	}
	return next
}

// layout joins the text's glyphs into banner rows the way the figlet(1)
// binary does: every glyph at its own width, placed onto the banner with
// figlet's smushing rules (see smushem and smushamt). The rows come out of
// figlet ragged — a row truncated by a clash is shorter than the rest — so
// they are padded back to a uniform width here, which is what keeps a banner
// a rectangle on the canvas. Hardblanks are replaced by spaces on the way
// out, the way figlet prints them.
func layout(text string, font *Font) []string {
	// The figlet(1) binary lays the text out exactly as typed — it does not
	// fold the case — so neither does the layout here.
	runes := []rune(text)
	rows := font.Rows()
	out := make([][]rune, rows)

	prevWidth := 0
	for _, ch := range runes {
		glyph := font.glyphRows(ch)
		g := make([][]rune, rows)
		width := 0
		for j := range glyph {
			g[j] = []rune(glyph[j])
			if n := len(g[j]); n > width {
				width = n
			}
		}
		out = addGlyph(out, g, prevWidth, width, font.SmushMode, font.HardBlank)
		prevWidth = width
	}

	// Pad the rows to a uniform width and print hardblanks as spaces.
	w := 0
	for _, row := range out {
		if len(row) > w {
			w = len(row)
		}
	}
	lines := make([]string, rows)
	for j := range out {
		row := string(out[j])
		if n := utf8.RuneCountInString(row); n < w {
			row += strings.Repeat(" ", w-n)
		}
		if font.HardBlank != 0 {
			row = strings.ReplaceAll(row, string(font.HardBlank), " ")
		}
		lines[j] = row
	}
	return lines
}

// Width returns how many columns the text's banner is, before Render's trailing
// blanks are trimmed: it is the width of the grid RenderGrid lays out. It
// counts runes rather than bytes so multi-byte input does not skew the
// measurement.
func (f *Font) Width(text string) int {
	if f == nil {
		f = Standard
	}
	w := 0
	for _, row := range layout(text, f) {
		if n := utf8.RuneCountInString(row); n > w {
			w = n
		}
	}
	return w
}

// CaretColumn returns the banner column a caret after text[:at] sits in: the
// width the prefix already occupies, measured with the very layout the banner
// is rendered with. It is the honest column for a kerned font, where characters
// advance by their own widths rather than a uniform pitch — a per-character
// estimate drifts further from the banner the more the font kerns and leaves
// blank columns to the right of the text. A live banner preview uses it to
// place its caret and size its box to the real banner.
func (f *Font) CaretColumn(text string, at int) int {
	if f == nil {
		f = Standard
	}
	r := []rune(text)
	if at < 0 {
		at = 0
	}
	if at > len(r) {
		at = len(r)
	}
	return f.Width(string(r[:at]))
}

// RenderGrid lays text out as a fixed-width grid: exactly font.Rows() lines,
// each exactly font.Width(text) columns wide. Every glyph keeps its natural
// width and neighbouring glyphs are smushed together as tightly as the smushing
// rules allow (see layout), which is what makes the output match the figlet(1)
// binary instead of padding every character out to the font's widest glyph.
//
// Render right-trims these lines; use RenderGrid when the caller needs the rows
// to stay the same width, for example when it will be measured column by
// column.
func RenderGrid(text string, font *Font) string {
	if font == nil {
		font = Standard
	}
	return strings.Join(layout(text, font), "\n")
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
