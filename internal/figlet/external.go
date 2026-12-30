package figlet

// This file teaches tdraw to use the FIGlet fonts installed on the system —
// the same ones the figlet(1) binary reads — on top of the built-in fonts in
// figlet.go. Everything discovered here becomes an ordinary *Font in the same
// registry, so AvailableFonts and GetFont surface external fonts everywhere
// the built-ins are used. The figlet binary is never shelled out to: the
// .flf/.flc files are parsed directly, and a machine with no figlet
// installation simply finds nothing.

import (
	"bytes"
	"compress/zlib"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"unicode/utf8"
)

// externalOnce guards the one-time scan of the font directories, and
// externalFonts caches its result. The scan does filesystem IO, so it is
// deferred until the first AvailableFonts call and cached from then on —
// never run at package init, where it would slow down (and leak state into)
// tests.
var (
	externalOnce  sync.Once
	externalFonts []*Font
)

// ResetExternalFonts drops the cached scan so the next AvailableFonts call
// rescans the directories. Tests use it after pointing FIGLET_FONTDIR at a
// fixture directory; normal code never needs it.
func ResetExternalFonts() {
	externalOnce = sync.Once{}
	externalFonts = nil
}

// ExternalFontDirs returns the directories tdraw scans for external figlet
// fonts, in priority order. FIGLET_FONTDIR replaces the whole list when set,
// exactly like the figlet(1) binary's own FIGLET_FONTDIR handling; otherwise
// the standard installation locations are probed. The scan skips directories
// that are missing or unreadable, so an empty result here is normal.
func ExternalFontDirs() []string {
	if dir := os.Getenv("FIGLET_FONTDIR"); dir != "" {
		return []string{dir}
	}
	return []string{
		"/opt/homebrew/share/figlet/fonts",
		"/opt/homebrew/share/figlet",
		"/usr/local/share/figlet/fonts",
		"/usr/local/share/figlet",
		"/usr/share/figlet",
	}
}

// loadExternalFonts scans every external font directory once and returns the
// fonts it could parse, in directory and filename order. A font name is
// claimed by the first directory that offers it (names are compared
// case-insensitively), and any file that fails to parse is skipped silently:
// an unreadable or unexpected font must never stop the others from loading.
func loadExternalFonts() []*Font {
	var fonts []*Font
	seen := map[string]bool{}
	for _, dir := range ExternalFontDirs() {
		entries, err := os.ReadDir(dir)
		if err != nil {
			continue // missing or unreadable directory: nothing to find here
		}
		for _, e := range entries {
			if e.IsDir() {
				continue
			}
			name := e.Name()
			data, err := os.ReadFile(filepath.Join(dir, name))
			if err != nil {
				continue
			}
			var f *Font
			switch {
			case strings.HasSuffix(name, ".flf"):
				f, _ = parseFLF(data, strings.TrimSuffix(name, ".flf"))
			case strings.HasSuffix(name, ".flc"):
				f, _ = parseFLC(data, strings.TrimSuffix(name, ".flc"))
			default:
				continue
			}
			if f == nil {
				continue
			}
			key := strings.ToLower(f.Name)
			if seen[key] {
				continue
			}
			seen[key] = true
			fonts = append(fonts, f)
		}
	}
	return fonts
}

// flfHeader carries the header fields the glyph data needs. The remaining
// header numbers (Baseline, Max_Length, Old_Layout, ...) only steer smushing
// and layout details tdraw does not model.
type flfHeader struct {
	hardblank    string
	height       int
	commentLines int
	smushMode    int
}

// headerSmushMode derives the font's smushmode from the header numbers the
// way figlet(1)'s reader does: a header carrying the full-layout number
// (seven or more numbers after the hardblank) states its smushmode directly;
// an older header's Old_Layout number is decoded into one — 0 means kerning
// only, a negative number means no smushing at all, and anything else is a
// set of rule bits plus the master smush enable.
func headerSmushMode(nums []int) int {
	if len(nums) >= 7 {
		return nums[6]
	}
	smush := 0
	if len(nums) >= 4 {
		smush = nums[3] // Old_Layout
	}
	switch {
	case smush == 0:
		return smKern
	case smush < 0:
		return 0
	default:
		return (smush & 31) | smSmush
	}
}

// hardblankRune returns the header's hardblank as a rune, or 0 when the font
// uses an ordinary space as its hardblank — there is then no character to
// tell apart from the blanks glyphs carry as side bearings.
func (h *flfHeader) hardblankRune() rune {
	if h.hardblank == "" || h.hardblank == " " {
		return 0
	}
	r, _ := utf8.DecodeRuneInString(h.hardblank)
	return r
}

// parseFLFHeader parses a font file's header line: the "flf2a" or "flc2a"
// signature, the hardblank character that follows it, then five numbers —
// Height Baseline Max_Length Old_Layout Comment_Lines — with up to three
// optional numbers after those (see the figfont standard).
func parseFLFHeader(line, magic string) (*flfHeader, error) {
	if !strings.HasPrefix(line, magic) {
		return nil, fmt.Errorf("not a %s file", magic)
	}
	if len(line) < len(magic)+1 {
		return nil, errors.New("header line is too short")
	}
	h := &flfHeader{hardblank: line[len(magic) : len(magic)+1]}
	fields := strings.Fields(line[len(magic)+1:])
	if len(fields) < 5 {
		return nil, errors.New("header line has fewer than five numbers")
	}
	nums := make([]int, len(fields))
	for i := range nums {
		n, err := strconv.Atoi(fields[i])
		if err != nil {
			return nil, fmt.Errorf("header number %q is not a number", fields[i])
		}
		nums[i] = n
	}
	h.height = nums[0]
	h.commentLines = nums[4]
	if h.height < 1 {
		h.height = 1
	}
	if h.commentLines < 0 {
		h.commentLines = 0
	}
	h.smushMode = headerSmushMode(nums)
	return h, nil
}

// splitFontLines splits font file content into lines, tolerating the CRLF
// endings a few fonts in the wild carry.
func splitFontLines(data string) []string {
	lines := strings.Split(data, "\n")
	for i := range lines {
		lines[i] = strings.TrimSuffix(lines[i], "\r")
	}
	return lines
}

// readGlyphs reads the character data that follows the header and comments.
// The figfont standard fixes the order: every FIGcharacter from code 32
// (space) to 126 ('~'), then the seven German letters (196, 214, 220, 228,
// 246, 252, 223), then any code-tagged characters — a line of decimal digits
// naming a character code, followed by its glyph. Reading stops at the first
// line that does not start with a number, like the figlet(1) reader.
//
// Each glyph is exactly h.height lines. Every line loses its endmarks the way
// the figlet(1) reader does — trailing whitespace is dropped, then the last
// run of identical characters. Hardblanks are kept as they are in the font
// file: the layout smashes them like the figlet(1) binary smashes its own
// hardblanks (they resist being overwritten, which is what keeps word gaps),
// and rendering prints them as ordinary spaces.
func readGlyphs(lines []string, h *flfHeader) (map[rune][]string, error) {
	codes := make([]int, 0, 102)
	for c := 32; c <= 126; c++ {
		codes = append(codes, c)
	}
	codes = append(codes, 196, 214, 220, 228, 246, 252, 223)

	// The figlet(1) reader tolerates a font file that stops early: it fills
	// the missing glyphs with blanks. Require only that the space and 'A'
	// glyphs are present, so a header-only fragment is still rejected while
	// truncated-but-real fonts (dwhistled.flf in the homebrew collection)
	// still load.
	if len(lines) < ('A'-32+1)*h.height {
		return nil, errors.New("font data ends before character 'A'")
	}

	letters := map[rune][]string{}
	idx := 0
	read := func(code int) {
		rows := make([]string, h.height)
		for j := range rows {
			if idx < len(lines) {
				rows[j] = stripEndmarks(lines[idx])
				idx++
			}
		}
		if _, dup := letters[rune(code)]; !dup {
			letters[rune(code)] = rows
		}
	}
	for _, c := range codes {
		read(c)
	}
	for idx < len(lines) {
		code, ok := leadingInt(lines[idx])
		if !ok {
			break
		}
		idx++
		read(code)
	}

	return letters, nil
}

// stripEndmarks removes a glyph line's endmarks: trailing whitespace is
// dropped, then the final run of identical characters. This recovers the
// artwork from lines like " ***@@" the way the figlet(1) reader does.
func stripEndmarks(line string) string {
	i := len(line)
	for i > 0 && isFIGSpace(line[i-1]) {
		i--
	}
	line = line[:i]
	if i > 0 {
		c := line[i-1]
		j := i - 1
		for j > 0 && line[j-1] == c {
			j--
		}
		line = line[:j]
	}
	return line
}

// isFIGSpace reports whether c is whitespace to the figlet(1) reader.
func isFIGSpace(c byte) bool {
	switch c {
	case ' ', '\t', '\n', '\v', '\f', '\r':
		return true
	}
	return false
}

// leadingInt returns the decimal number a code-tag line starts with.
func leadingInt(line string) (int, bool) {
	i := 0
	for i < len(line) && line[i] >= '0' && line[i] <= '9' {
		i++
	}
	if i == 0 {
		return 0, false
	}
	n, err := strconv.Atoi(line[:i])
	if err != nil {
		return 0, false
	}
	return n, true
}

// parseFLF parses an uncompressed .flf font file.
//
// The font's name is the file stem, verbatim ("3-d.flf" is named "3-d").
// That is the name figlet(1) itself selects on — `figlet -f 3-D` finds
// 3-d.flf, matching stems case-insensitively — and GetFont compares names
// case-insensitively the same way, so the stem stays faithful to what the
// user would type for the figlet binary while remaining discoverable here.
func parseFLF(data []byte, name string) (*Font, error) {
	lines := splitFontLines(string(data))
	if len(lines) == 0 {
		return nil, errors.New("empty font file")
	}
	h, err := parseFLFHeader(lines[0], "flf2a")
	if err != nil {
		return nil, err
	}
	if 1+h.commentLines > len(lines) {
		return nil, errors.New("font file ends inside its comments")
	}
	letters, err := readGlyphs(lines[1+h.commentLines:], h)
	if err != nil {
		return nil, err
	}
	return &Font{
		Name:      name,
		Letters:   letters,
		Height:    h.height,
		Comments:  strings.Join(lines[1:1+h.commentLines], "\n"),
		HardBlank: h.hardblankRune(),
		SmushMode: h.smushMode,
	}, nil
}

// parseFLC parses a compressed .flc font file: the same header line and
// comments as .flf (signature "flc2a"), but the character data that follows
// is one zlib stream expanding to the glyph lines.
//
// Note that figlet 2.x also uses the .flc suffix for character-set *control*
// files — mapping tables with no artwork at all, like the 646-*.flc and
// 8859-*.flc files the homebrew figlet package ships. Those carry no
// "flc2a" signature and fail here; the scan skips them, which is why none of
// them surface as fonts.
func parseFLC(data []byte, name string) (*Font, error) {
	lines := splitFontLines(string(data))
	if len(lines) == 0 {
		return nil, errors.New("empty font file")
	}
	h, err := parseFLFHeader(lines[0], "flc2a")
	if err != nil {
		return nil, err
	}
	// The compressed stream starts at the first byte after the header and
	// comment lines.
	off := 0
	for i := 0; i < 1+h.commentLines && i < len(lines); i++ {
		off += len(lines[i]) + 1
	}
	if off > len(data) {
		return nil, errors.New("font file ends inside its comments")
	}
	zr, err := zlib.NewReader(bytes.NewReader(data[off:]))
	if err != nil {
		return nil, fmt.Errorf("compressed data does not start with a zlib stream: %w", err)
	}
	defer zr.Close()
	plain, err := io.ReadAll(zr)
	if err != nil {
		return nil, fmt.Errorf("compressed data is corrupt: %w", err)
	}
	letters, err := readGlyphs(splitFontLines(string(plain)), h)
	if err != nil {
		return nil, err
	}
	return &Font{
		Name:      name,
		Letters:   letters,
		Height:    h.height,
		Comments:  strings.Join(lines[1:1+h.commentLines], "\n"),
		HardBlank: h.hardblankRune(),
		SmushMode: h.smushMode,
	}, nil
}
