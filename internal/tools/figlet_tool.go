package tools

import (
	"github.com/juan/tdraw/internal/figlet"
	"github.com/juan/tdraw/internal/model"
)

// FigletTool generates FIGlet banner text and inserts it as a text shape.
type FigletTool struct {
	font      *figlet.Font
	fontNames []string
	fontIndex int
}

// NewFigletTool creates a new FIGlet tool with the Standard font.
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
	banner := t.Generate(text)
	lines := splitLines(banner)

	shape := model.NewShape(model.ShapeText, x, y, 0, 0)
	shape.Content = lines
	shape.BorderStyle = model.BorderNone
	shape.FGColor = "205" // Pink color for FIGlet
	// Remember the source text so the banner can be re-edited by double-click
	// in select mode.
	shape.Source = text

	// Auto-size the shape to fit the content
	if len(lines) > 0 {
		maxWidth := 0
		for _, line := range lines {
			if len(line) > maxWidth {
				maxWidth = len(line)
			}
		}
		shape.Width = maxWidth
		shape.Height = len(lines)
	}

	doc.AddShape(shape)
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

// CycleFont advances to the next font.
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
	// Generate a sample banner
	banner := t.Generate("FIG")
	lines := splitLines(banner)

	shape := model.NewShape(model.ShapeText, x, y, 0, 0)
	shape.Content = lines
	shape.BorderStyle = model.BorderNone
	shape.FGColor = "205"

	// Auto-size the shape
	if len(lines) > 0 {
		maxWidth := 0
		for _, line := range lines {
			if len(line) > maxWidth {
				maxWidth = len(line)
			}
		}
		shape.Width = maxWidth
		shape.Height = len(lines)
	}

	doc.AddShape(shape)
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
