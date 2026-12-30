package tools

import (
	"strings"
	"testing"

	"github.com/juan/tdraw/internal/figlet"
	"github.com/mattn/go-runewidth"
)

// TestFigletToolBannerShapeSizesToContent checks the banner shape is sized to
// the widest row of the rendered banner, measured in display cells.
func TestFigletToolBannerShapeSizesToContent(t *testing.T) {
	tool := NewFigletTool()
	doc := newDoc()

	shape := tool.GenerateAt("HI", 3, 4, doc)
	if len(doc.Shapes) != 1 {
		t.Fatalf("doc has %d shapes, want 1", len(doc.Shapes))
	}

	widest := 0
	for _, line := range shape.Content {
		if w := runewidth.StringWidth(line); w > widest {
			widest = w
		}
	}
	if shape.Width != widest {
		t.Errorf("shape width = %d, want %d (widest banner row)", shape.Width, widest)
	}
	if shape.Height != len(shape.Content) {
		t.Errorf("shape height = %d, want %d", shape.Height, len(shape.Content))
	}
	if shape.Source != "HI" {
		t.Errorf("shape source = %q, want HI", shape.Source)
	}
}

// TestFigletToolBannerWithSpacesIsLeftAligned is the regression test for a
// space corrupting a committed banner. A banner is a block of art: if the shape
// centres its text, each row is pushed right by a different amount (the rows
// are trimmed to different widths) and the whole banner comes out sheared. It
// must be left-aligned so every row keeps the column pitch Render produced.
func TestFigletToolBannerWithSpacesIsLeftAligned(t *testing.T) {
	tool := NewFigletTool()
	doc := newDoc()

	shape := tool.GenerateAt("H I", 0, 0, doc)
	if shape.TextAlign.String() != "left" {
		t.Errorf("banner text align = %q, want left", shape.TextAlign.String())
	}

	// The shape must be at least as wide as the widest row, or the renderer
	// truncates the banner.
	for i, line := range shape.Content {
		if w := runewidth.StringWidth(line); w > shape.InnerWidth() {
			t.Errorf("banner row %d is %d wide, interior is only %d: %q",
				i, w, shape.InnerWidth(), line)
		}
	}
}

// TestFigletToolBannerSpacesAreRendered checks that a space survives into the
// banner: the banner with a space must be wider than the same text without it.
func TestFigletToolBannerSpacesAreRendered(t *testing.T) {
	tool := NewFigletTool()
	doc := newDoc()

	spaced := tool.GenerateAt("A B", 0, 0, doc)
	tight := tool.GenerateAt("AB", 0, 0, doc)

	if spaced.Width <= tight.Width {
		t.Errorf("banner \"A B\" is %d wide, \"AB\" is %d wide: the space did not widen it",
			spaced.Width, tight.Width)
	}
	// The built-in font's space is drawn with hardblanks, which smushing
	// cannot eat, so the word gap must survive as at least the space cell's
	// worth of blank columns between the two letters' art.
	if got := strings.Join(spaced.Content, "\n"); strings.Count(got, "  ") == 0 {
		t.Errorf("banner \"A B\" rows carry no two-column blank run, want a visible word gap:\n%s", got)
	}
}

// TestFigletToolSpacesOnlyBannerStillHasExtent covers the degenerate case: a
// banner made only of spaces renders as blanks, but the shape must still have a
// real extent so it can be selected and moved.
func TestFigletToolSpacesOnlyBannerStillHasExtent(t *testing.T) {
	tool := NewFigletTool()
	doc := newDoc()

	shape := tool.GenerateAt(" ", 0, 0, doc)
	if shape.Width < 1 {
		t.Errorf("spaces-only banner width = %d, want at least 1 so it stays selectable", shape.Width)
	}
	if shape.Height != tool.Font().Rows() {
		t.Errorf("spaces-only banner height = %d, want %d", shape.Height, tool.Font().Rows())
	}
}

// TestFigletToolClickPlacesBanner checks the mouse path places a banner of the
// same shape as the keyboard path.
func TestFigletToolClickPlacesBanner(t *testing.T) {
	tool := NewFigletTool()
	doc := newDoc()

	tool.HandleMouse(MouseEvent{Type: MousePress, Button: 0, X: 5, Y: 6}, doc)
	if len(doc.Shapes) != 1 {
		t.Fatalf("doc has %d shapes, want 1", len(doc.Shapes))
	}
	s := doc.Shapes[0]
	if s.X != 5 || s.Y != 6 {
		t.Errorf("banner at (%d,%d), want (5,6)", s.X, s.Y)
	}
	if s.TextAlign.String() != "left" {
		t.Errorf("banner text align = %q, want left", s.TextAlign.String())
	}
	if s.Source != "FIG" {
		t.Errorf("banner source = %q, want FIG", s.Source)
	}
}

// fontHasLatinArt reports whether the font draws any of the characters the
// cycling test renders. Some installed fonts (mshebrew210 and friends) carry
// no Latin glyphs at all, so "A B" comes out blank and one column wide —
// legitimately narrow, not a layout bug.
func fontHasLatinArt(f *figlet.Font) bool {
	for _, ch := range "AB " {
		for _, row := range f.Letters[ch] {
			if strings.TrimSpace(row) != "" {
				return true
			}
		}
	}
	return false
}

// TestFigletToolFontCycling covers the banner shape across every font, so a
// font whose glyph rows are out of step with its declared height is caught.
func TestFigletToolFontCycling(t *testing.T) {
	for _, font := range figlet.AvailableFonts() {
		tool := NewFigletTool()
		tool.SetFont(font.Name)
		doc := newDoc()

		shape := tool.GenerateAt("A B", 0, 0, doc)
		if shape.Height != font.Rows() {
			t.Errorf("font %s: banner height = %d, want %d", font.Name, shape.Height, font.Rows())
		}
		// Glyphs are laid out at their own widths and kerned together, so the
		// banner can be narrower than one uniform cell — what it must never
		// be is empty: a banner with Latin art still has extent to select.
		if fontHasLatinArt(font) && shape.Width < 1 {
			t.Errorf("font %s: banner width = %d, want at least one column",
				font.Name, shape.Width)
		}
	}
}
