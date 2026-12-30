package render

import (
	"testing"

	"github.com/juan/tdraw/internal/model"
)

// bannerArt is a tiny figlet-style banner: the rows a committed banner shape
// carries as its Content, art-sized exactly like the figlet tool creates it.
var bannerArt = []string{"###", "# #", "###"}

// newBannerShape builds a figlet banner shape the way the figlet tool does:
// sized exactly to the art, left-aligned, no border, with the source text
// recorded so the shape is recognisable as a banner.
func newBannerShape() *model.Shape {
	s := model.NewShape(model.ShapeText, 0, 0, 3, 3)
	s.Content = bannerArt
	s.Source = "X"
	s.TextAlign = model.AlignLeft
	s.BorderStyle = model.BorderNone
	return s
}

// bannerWithBorderGolden is the banner once its border is on: the border ring
// around the art, every art row intact inside it, and nothing overwritten.
const bannerWithBorderGolden = "┌───┐\n" +
	"│###│\n" +
	"│# #│\n" +
	"│###│\n" +
	"└───┘\n"

// TestFigletBannerBorderFitsAroundArt is the regression test for the border
// overwriting the figlet text. A banner shape is created art-sized and the
// border is then switched on without anything resizing it; rendering must grow
// the shape to art + border on each side so the border ring lands around the
// art and every art row survives inside it.
func TestFigletBannerBorderFitsAroundArt(t *testing.T) {
	s := newBannerShape()
	s.BorderStyle = model.BorderSingle // toggled on, shape still art-sized

	got := renderToString(t, 5, 5, s, false)
	if got != bannerWithBorderGolden {
		t.Fatalf("bordered banner =\n%s\nwant:\n%s", got, bannerWithBorderGolden)
	}
	if s.Width != 5 || s.Height != 5 {
		t.Errorf("banner shape = %dx%d, want 5x5 (art plus the border on each side)",
			s.Width, s.Height)
	}
}

// TestFigletBannerBorderToggleResizes checks the toggle flow end to end: the
// borderless banner renders at its art size, switching the border on and
// rendering again must resize the shape and keep the art intact — the border
// must never paint over it.
func TestFigletBannerBorderToggleResizes(t *testing.T) {
	s := newBannerShape()

	// Borderless: the shape stays exactly art-sized and shows the bare art.
	got := renderToString(t, 3, 3, s, false)
	if want := "###\n# #\n###\n"; got != want {
		t.Fatalf("borderless banner =\n%s\nwant:\n%s", got, want)
	}
	if s.Width != 3 || s.Height != 3 {
		t.Fatalf("borderless banner = %dx%d, want 3x3", s.Width, s.Height)
	}

	// The inspector flips the border on without resizing: the next render must
	// grow the shape around the art.
	s.BorderStyle = model.BorderSingle
	got = renderToString(t, 5, 5, s, false)
	if got != bannerWithBorderGolden {
		t.Fatalf("toggled banner =\n%s\nwant:\n%s", got, bannerWithBorderGolden)
	}
	if s.Width != 5 || s.Height != 5 {
		t.Errorf("toggled banner = %dx%d, want 5x5 (art plus the border on each side)",
			s.Width, s.Height)
	}

	// And it stays put: rendering again must not keep growing the shape.
	renderToString(t, 5, 5, s, false)
	if s.Width != 5 || s.Height != 5 {
		t.Errorf("re-rendered banner = %dx%d, want a stable 5x5", s.Width, s.Height)
	}
}

// TestNonBannerTextShapeNotResizedForBorder checks the fit is banner-only: an
// ordinary text shape keeps its size when a border is on, art and all clipped
// to the interior exactly as before.
func TestNonBannerTextShapeNotResizedForBorder(t *testing.T) {
	s := model.NewShape(model.ShapeText, 0, 0, 5, 3)
	s.Content = []string{"ab", "cd", "ef"}
	s.TextAlign = model.AlignLeft
	s.BorderStyle = model.BorderSingle // no Source: not a banner

	renderToString(t, 5, 3, s, false)
	if s.Width != 5 || s.Height != 3 {
		t.Errorf("text shape = %dx%d, want the original 5x3", s.Width, s.Height)
	}
}
