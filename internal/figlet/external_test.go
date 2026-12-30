package figlet

import (
	"bytes"
	"compress/zlib"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fixtureFontLines builds the character data of a synthetic 2-line-tall test
// font: every required FIGcharacter in order (codes 32..126, then the seven
// German letters), each glyph's two rows tagged with its code so the test can
// assert exact artwork. The space is drawn with hardblanks ("$$") to prove
// they come out as spaces, 'B' carries a hardblank mid-glyph, and a
// code-tagged character (233, 'é') exercises the tagged-character tail.
func fixtureFontLines() []string {
	var codes []int
	for c := 32; c <= 126; c++ {
		codes = append(codes, c)
	}
	codes = append(codes, 196, 214, 220, 228, 246, 252, 223)
	rows := []string{}
	for _, code := range codes {
		switch code {
		case 32: // space: hardblanks only
			rows = append(rows, "$$@", "$$@@")
		case 66: // 'B' with a hardblank between its halves
			rows = append(rows, "B$1@", "B$2@@")
		default:
			rows = append(rows, fmt.Sprintf("%c1@", code), fmt.Sprintf("%c2@@", code))
		}
	}
	// A code-tagged character: the tag line, then its glyph.
	rows = append(rows, "233", "x1@", "x2@@")
	return rows
}

// writeFixtureFontDir writes a directory holding one .flf font, one compressed
// .flc font, and one .flc that is really a control file (no "flc2a" magic, as
// the homebrew 646-*.flc files are), and points FIGLET_FONTDIR at it. The
// cache is reset before and after so other tests see their own environment.
func writeFixtureFontDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()

	header := "flf2a$ 2 2 12 -1 1"
	body := strings.Join(fixtureFontLines(), "\n")
	flf := header + "\n# tdraw test font\n" + body + "\n"
	if err := os.WriteFile(filepath.Join(dir, "testfixture.flf"), []byte(flf), 0o644); err != nil {
		t.Fatal(err)
	}

	// The compressed variant: same header ("flc2a") and comments, with the
	// glyph rows zlib-compressed into the body.
	var compressed bytes.Buffer
	zw := zlib.NewWriter(&compressed)
	if _, err := zw.Write([]byte(body + "\n")); err != nil {
		t.Fatal(err)
	}
	zw.Close()
	flc := "flc2a$ 2 2 12 -1 1\n# tdraw compressed test font\n" + compressed.String()
	if err := os.WriteFile(filepath.Join(dir, "testfixturec.flc"), []byte(flc), 0o644); err != nil {
		t.Fatal(err)
	}

	// A control-file-style .flc (mapping table, no artwork): the scan must
	// skip it silently rather than fail or crash.
	control := "#\n#\tName: test control file\n0x00\t0x0000\t# NULL (NUL)\n"
	if err := os.WriteFile(filepath.Join(dir, "notafont.flc"), []byte(control), 0o644); err != nil {
		t.Fatal(err)
	}

	t.Setenv("FIGLET_FONTDIR", dir)
	ResetExternalFonts()
	t.Cleanup(ResetExternalFonts)
	return dir
}

// TestExternalFontDiscovery covers the FIGLET_FONTDIR seam end to end: the
// .flf and .flc fixtures are found and named after their file stems, the
// control-file .flc is skipped, and GetFont resolves both fixture names
// case-insensitively.
func TestExternalFontDiscovery(t *testing.T) {
	writeFixtureFontDir(t)

	var names []string
	for _, f := range AvailableFonts() {
		names = append(names, f.Name)
	}
	for _, want := range []string{"testfixture", "testfixturec"} {
		found := false
		for _, n := range names {
			if n == want {
				found = true
			}
		}
		if !found {
			t.Errorf("AvailableFonts() = %v, want it to include %q", names, want)
		}
	}
	for _, n := range names {
		if n == "notafont" {
			t.Errorf("AvailableFonts() includes the control-file .flc %q; control files carry no artwork", n)
		}
	}

	for _, query := range []string{"testfixture", "TESTFIXTURE", "TestFixture"} {
		if got := GetFont(query); got.Name != "testfixture" {
			t.Errorf("GetFont(%q) = %q, want testfixture", query, got.Name)
		}
	}
	if got := GetFont("testfixturec"); got.Name != "testfixturec" {
		t.Errorf("GetFont(%q) = %q, want testfixturec", "testfixturec", got.Name)
	}
}

// TestExternalFontRender checks that a discovered font renders through the
// ordinary pipeline: the fixture's 'A' glyph comes out exactly as written
// (endmarks stripped), its hardblanks are kept for the layout and printed as
// spaces, and its code-tagged character is registered.
func TestExternalFontRender(t *testing.T) {
	writeFixtureFontDir(t)

	font := GetFont("testfixture")
	if font.Name != "testfixture" {
		t.Fatalf("GetFont returned %q, want the fixture", font.Name)
	}
	if font.Height != 2 {
		t.Fatalf("fixture height = %d, want 2", font.Height)
	}
	if got := font.Letters['A']; len(got) != 2 || got[0] != "A1" || got[1] != "A2" {
		t.Errorf("fixture 'A' glyph = %q, want [A1 A2]", got)
	}
	// Hardblanks stay in the glyph data — they are what keeps a space in the
	// input readable as a word gap — and only printing turns them into spaces.
	if got := font.Letters[' ']; len(got) != 2 || got[0] != "$$" || got[1] != "$$" {
		t.Errorf("fixture space glyph = %q, want the hardblanks kept as-is", got)
	}
	if got := font.Letters['B']; got[0] != "B$1" {
		t.Errorf("fixture 'B' glyph row = %q, want the hardblank kept as-is", got[0])
	}
	if _, ok := font.Letters[233]; !ok {
		t.Error("fixture code-tagged character 233 was not registered")
	}

	out := strings.Split(Render("A", font), "\n")
	if len(out) != 2 || out[0] != "A1" || out[1] != "A2" {
		t.Errorf("Render(\"A\") = %q, want [A1 A2]", out)
	}

	// Printing replaces hardblanks with spaces: a space-only banner prints no
	// hardblank character at all.
	if got := Render(" ", font); strings.ContainsRune(got, '$') {
		t.Errorf("Render(\" \") = %q, want the hardblanks printed as spaces", got)
	}

	// The compressed fixture renders through the same path.
	cfont := GetFont("testfixturec")
	if cfont.Name != "testfixturec" {
		t.Fatalf("GetFont(testfixturec) = %q", cfont.Name)
	}
	if got := cfont.Letters['A']; len(got) != 2 || got[0] != "A1" {
		t.Errorf("compressed fixture 'A' glyph = %q, want [A1 A2]", got)
	}
}

// writeKernFixtureDir writes a tiny kerning-enabled fixture font: the header
// declares Old_Layout 15, so the reader decodes the full smush rule set, the
// space glyph is a lone hardblank, and the two letters are two-column art —
// narrow enough to state the exact expected layout in the test below.
func writeKernFixtureDir(t *testing.T) {
	t.Helper()
	dir := t.TempDir()

	var codes []int
	for c := 32; c <= 126; c++ {
		codes = append(codes, c)
	}
	codes = append(codes, 196, 214, 220, 228, 246, 252, 223)
	rows := []string{}
	for _, code := range codes {
		switch code {
		case 32: // space: a lone hardblank, the way real fonts encode it
			rows = append(rows, "$@", "$@@")
		case 65: // 'A'
			rows = append(rows, "A1@", "A2@")
		case 66: // 'B'
			rows = append(rows, "B1@", "B2@")
		default:
			rows = append(rows, fmt.Sprintf("%c1@", code), fmt.Sprintf("%c2@", code))
		}
	}
	flf := "flf2a$ 2 2 12 15 0\n" + strings.Join(rows, "\n") + "\n"
	if err := os.WriteFile(filepath.Join(dir, "testkern.flf"), []byte(flf), 0o644); err != nil {
		t.Fatal(err)
	}

	t.Setenv("FIGLET_FONTDIR", dir)
	ResetExternalFonts()
	t.Cleanup(ResetExternalFonts)
}

// TestExternalFontKerning checks the spacing on a synthetic kerning font: the
// letters abut with no padding — the regression this pins is the old layout,
// which charged every character a uniform cell plus a separator and left the
// banner with a wide gap around every narrow letter — and the hardblank space
// keeps a one-column word gap that smushing cannot eat.
func TestExternalFontKerning(t *testing.T) {
	writeKernFixtureDir(t)

	font := GetFont("testkern")
	if font.Name != "testkern" {
		t.Fatalf("GetFont returned %q, want the fixture", font.Name)
	}
	if font.HardBlank != '$' {
		t.Errorf("fixture hardblank = %q, want $", string(font.HardBlank))
	}
	if font.SmushMode&smSmush == 0 {
		t.Errorf("fixture smushmode = %d, want the decoded Old_Layout 15 rules", font.SmushMode)
	}
	if got := Render("AB", font); got != "A1B1\nA2B2" {
		t.Errorf("Render(\"AB\") = %q, want the letters abutted with no padding", got)
	}
	if got := Render("A B", font); got != "A1 B1\nA2 B2" {
		t.Errorf("Render(\"A B\") = %q, want the hardblank space as one blank column", got)
	}
	if w := font.Width("A B"); w != 5 {
		t.Errorf("Width(\"A B\") = %d, want 5 (two letters and the space column)", w)
	}
}

// TestExternalFontDirMissing checks the no-figlet machine: a FIGLET_FONTDIR
// that points nowhere (like every standard directory on such a machine)
// leaves the built-ins untouched and GetFont on its Standard fallback.
func TestExternalFontDirMissing(t *testing.T) {
	t.Setenv("FIGLET_FONTDIR", filepath.Join(t.TempDir(), "does-not-exist"))
	ResetExternalFonts()
	t.Cleanup(ResetExternalFonts)

	fonts := AvailableFonts()
	if len(fonts) != 5 {
		t.Fatalf("AvailableFonts() = %d fonts, want just the 5 built-ins", len(fonts))
	}
	if got := GetFont("nosuchfont"); got != Standard {
		t.Errorf("GetFont(nosuchfont) = %q, want the Standard fallback", got.Name)
	}
	if Render("A", GetFont("Standard")) == "" {
		t.Error("built-in rendering broke with no external fonts")
	}
}

// TestBuiltinFontWinsNameCollision checks that an installed font sharing a
// built-in's name does not displace it: exactly one Standard stays in the
// list and GetFont hands back the built-in.
func TestBuiltinFontWinsNameCollision(t *testing.T) {
	dir := t.TempDir()
	flf := "flf2a$ 2 2 12 -1 1\n# colliding standard\n" + strings.Join(fixtureFontLines(), "\n") + "\n"
	if err := os.WriteFile(filepath.Join(dir, "standard.flf"), []byte(flf), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("FIGLET_FONTDIR", dir)
	ResetExternalFonts()
	t.Cleanup(ResetExternalFonts)

	count := 0
	for _, f := range AvailableFonts() {
		if strings.EqualFold(f.Name, "Standard") {
			count++
			if f != Standard {
				t.Errorf("GetFont(standard) returned the external font, want the built-in")
			}
		}
	}
	if count != 1 {
		t.Errorf("%d fonts named Standard, want exactly 1", count)
	}
	if GetFont("Standard") != Standard {
		t.Error("GetFont(Standard) did not return the built-in Standard")
	}
}

// TestExternalSystemFonts scans the real font directories of this machine
// when it has any. It is environment-dependent and skips elsewhere.
func TestExternalSystemFonts(t *testing.T) {
	t.Setenv("FIGLET_FONTDIR", "") // exercise the standard locations
	ResetExternalFonts()
	t.Cleanup(ResetExternalFonts)

	present := false
	for _, dir := range []string{"/opt/homebrew/share/figlet", "/usr/share/figlet"} {
		if entries, err := os.ReadDir(dir); err == nil && len(entries) > 0 {
			present = true
			break
		}
	}
	if !present {
		t.Skip("no system figlet font directories on this machine")
	}

	fonts := AvailableFonts()
	external := 0
	for _, f := range fonts {
		if f == Standard || f == Small || f == Big || f == Shadow || f == Banner3 {
			continue
		}
		external++
		if f.Height < 1 || len(f.Letters) == 0 {
			t.Errorf("external font %q is degenerate: height %d, %d glyphs", f.Name, f.Height, len(f.Letters))
			continue
		}
		for ch, glyph := range f.Letters {
			if len(glyph) != f.Height {
				t.Fatalf("external font %q: glyph %q has %d rows, font height is %d",
					f.Name, string(ch), len(glyph), f.Height)
			}
		}
		if out := Render("A", f); len(strings.Split(out, "\n")) != f.Height {
			t.Errorf("external font %q: Render produced %d rows, want %d",
				f.Name, len(strings.Split(out, "\n")), f.Height)
		}
	}
	if external == 0 {
		t.Errorf("system figlet directories exist but no external font loaded; AvailableFonts() = %d", len(fonts))
	}
	t.Logf("loaded %d external fonts (%d total)", external, len(fonts))
}
