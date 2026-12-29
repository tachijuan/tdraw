package tools

import (
	"github.com/juan/tdraw/internal/figlet"
	"github.com/juan/tdraw/internal/model"
	"github.com/mattn/go-runewidth"
)

// FigletTool generates FIGlet banner text and inserts it as a text shape.
type FigletTool struct {
	font      *figlet.Font
	fontNames []string
	fontIndex int
}

// NewFigletTool creates a new FIGlet tool with the Standard font. The font
// list it caches is every font in figlet.AvailableFonts — the built-ins plus
// any figlet fonts installed on the system (see internal/figlet's external
// font scan), so Tab can reach all of them.
func NewFigletTool() *FigletTool {
	fonts := figlet.AvailableFonts()
	names := make([]string, len(fonts))
	for i, f := range fonts {
		names[i] = f.Name
	}
	return &FigletTool{
		font:      figlet.Standard,
		fontNames: names,
		fontIndex: 0,
	}
}

// Name returns the display name of the tool.
func (t *FigletTool) Name() string { return "Figlet" }

// Key returns the single-key shortcut for this tool.
func (t *FigletTool) Key() string { return "g" }

// CursorShape returns the cursor character for this tool.
func (t *FigletTool) CursorShape() rune { return 'G' }

// Activate makes the tool active.
func (t *FigletTool) Activate(doc *model.Document) {}

// Deactivate is called when the tool is replaced by another.
func (t *FigletTool) Deactivate(doc *model.Document) {}

// HandleKey processes a key press.
// Pressing Enter or Return generates a FIGlet banner from the current text input.
// Pressing Tab cycles through fonts.
func (t *FigletTool) HandleKey(key string, doc *model.Document) Tool {
	switch key {
	case "tab":
		t.CycleFont()
	case "enter":
		// Generate FIGlet banner - this would typically be handled by the UI
		// collecting text input first
	}
	return nil
}

// HandleMouse processes a mouse event.
func (t *FigletTool) HandleMouse(evt MouseEvent, doc *model.Document) Tool {
	if evt.Type == MousePress && evt.Button == 0 {
		// Create a text shape at the click position with FIGlet text
		return t.generateAt(doc, evt.X, evt.Y)
	}
	return nil
}

// Generate renders text using the current font.
func (t *FigletTool) Generate(text string) string {
	return figlet.Render(text, t.font)
}

// GenerateAt renders text and inserts it as a text shape at the specified position.
func (t *FigletTool) GenerateAt(text string, x, y int, doc *model.Document) *model.Shape {
	shape := t.bannerShape(text, x, y)
	doc.AddShape(shape)
	return shape
}

// bannerShape builds the text shape that carries a FIGlet banner at (x, y).
//
// The shape is sized to the banner's widest row measured in display cells, and
// its text is left-aligned: a banner is a block of art whose rows must keep the
// same column pitch, so centring it would push each row right by a different
// amount (the rows are not all the same width once the blank trailing columns
// are trimmed) and shear the whole banner.
func (t *FigletTool) bannerShape(text string, x, y int) *model.Shape {
	lines := splitLines(t.Generate(text))

	shape := model.NewShape(model.ShapeText, x, y, 0, 0)
	shape.Content = lines
	shape.BorderStyle = model.BorderNone
	shape.TextAlign = model.AlignLeft
	shape.FGColor = "205" // Pink color for FIGlet
	// Remember the source text so the banner can be re-edited by double-click
	// in select mode.
	shape.Source = text

	// Auto-size the shape to fit the content. A banner that is nothing but
	// spaces still gets a real extent so it stays selectable.
	shape.Width = 1
	shape.Height = len(lines)
	for _, line := range lines {
		if w := runewidth.StringWidth(line); w > shape.Width {
			shape.Width = w
		}
	}

	return shape
}

// Font returns the current font.
func (t *FigletTool) Font() *figlet.Font {
	return t.font
}

// SetFont sets the font by name.
func (t *FigletTool) SetFont(name string) {
	t.font = figlet.GetFont(name)
	for i, n := range t.fontNames {
		if n == name {
			t.fontIndex = i
			break
		}
	}
}

// CycleFont advances to the next font, wrapping around at the end. The list
// wraps rather than caps: with hundreds of installed fonts a cap would hide
// the tail behind the first page, and the wrap keeps every font reachable
// with enough Tab presses.
func (t *FigletTool) CycleFont() {
	t.fontIndex = (t.fontIndex + 1) % len(t.fontNames)
	t.font = figlet.GetFont(t.fontNames[t.fontIndex])
}

// FontName returns the current font name.
func (t *FigletTool) FontName() string {
	return t.font.Name
}

// generateAt creates a FIGlet banner at the specified position.
func (t *FigletTool) generateAt(doc *model.Document, x, y int) Tool {
	doc.AddShape(t.bannerShape("FIG", x, y))
	return t
}

// splitLines splits a string into lines.
func splitLines(s string) []string {
	if s == "" {
		return []string{""}
	}
	var lines []string
	start := 0
	for i := 0; i < len(s); i++ {
		if s[i] == '\n' {
			lines = append(lines, s[start:i])
			start = i + 1
		}
	}
	lines = append(lines, s[start:])
	return lines
}
