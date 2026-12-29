// Package fileio implements saving, loading, and exporting tdraw documents.
//
// The native format is JSON with a .tdraw extension. Text export flattens the
// document to plain ASCII art.
package fileio

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/juan/tdraw/internal/canvas"
	"github.com/juan/tdraw/internal/model"
	"github.com/juan/tdraw/internal/render"
)

// FileFormat identifies the file format version.
type FileFormat struct {
	Version int             `json:"version"`
	Doc     *model.Document `json:"document"`
}

const currentVersion = 1

// Save writes the document to a .tdraw file.
func Save(path string, doc *model.Document) error {
	format := FileFormat{
		Version: currentVersion,
		Doc:     doc,
	}

	data, err := json.MarshalIndent(format, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal document: %w", err)
	}

	if err := os.WriteFile(path, data, 0644); err != nil {
		return fmt.Errorf("write file: %w", err)
	}

	return nil
}

// Load reads a .tdraw file and returns the document.
func Load(path string) (*model.Document, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("read file: %w", err)
	}

	var format FileFormat
	if err := json.Unmarshal(data, &format); err != nil {
		return nil, fmt.Errorf("unmarshal document: %w", err)
	}

	if format.Version > currentVersion {
		return nil, fmt.Errorf("unsupported file version %d (max %d)", format.Version, currentVersion)
	}

	// A file without a "groups" field (or with it null) unmarshals to a nil
	// map; normalise it so the loaded document has the same shape a document
	// built with NewDocument has, and grouping works on it immediately.
	if format.Doc != nil && format.Doc.Groups == nil {
		format.Doc.Groups = make(map[string][]string)
	}

	return format.Doc, nil
}

// ExportCanvas renders the whole drawing as plain text and writes it to a
// file, cropped to its content.
//
// Unlike ExportText there is no fixed size: the output covers everything the
// drawing contains, including the freehand layer that lives on cv rather than
// in the document, so a drawing wider or taller than the screen is exported in
// full. cv may be nil, in which case only the document is rendered.
func ExportCanvas(path string, cv *canvas.Canvas, doc *model.Document) error {
	text := RenderCanvasToText(cv, doc)
	if err := os.WriteFile(path, []byte(text), 0644); err != nil {
		return fmt.Errorf("write file: %w", err)
	}
	return nil
}

// RenderCanvasToText renders the drawing as a string, sized to fit all of its
// content. A drawing with nothing in it renders as an empty string.
func RenderCanvasToText(cv *canvas.Canvas, doc *model.Document) string {
	b := drawingBounds(cv, doc)
	if b.empty {
		return ""
	}

	buf := render.NewCellBuffer(b.maxX-b.minX+1, b.maxY-b.minY+1)
	r := render.NewRenderer()

	// The freehand layer goes down first so that shapes composite on top of
	// it, matching how the TUI draws it.
	if cv != nil {
		render.RenderFreehand(buf, cv.Cells, b.minX, b.minY)
	}

	if doc != nil {
		// Shapes and connectors are drawn from a translated copy so the
		// buffer's (0,0) is the top-left corner of the drawing. Cloning keeps
		// the caller's document at its own coordinates.
		//
		// The connector waypoints translate too: they are absolute world
		// coordinates, a verbatim (mermaid-imported) route is drawn through
		// them unchanged, and a user-rerouted one is forced through them. Shift
		// only the shapes and every such route shears away from the boxes it
		// links, by however far the crop moves the drawing.
		shifted := doc.Clone()
		for i := range shifted.Shapes {
			shifted.Shapes[i].X -= b.minX
			shifted.Shapes[i].Y -= b.minY
		}
		for i := range shifted.Connectors {
			for j := range shifted.Connectors[i].Waypoints {
				shifted.Connectors[i].Waypoints[j].X -= b.minX
				shifted.Connectors[i].Waypoints[j].Y -= b.minY
			}
		}
		r.RenderDocument(buf, shifted, nil)
		// Connectors reference shapes by ID and are re-routed from the
		// shapes' current positions, so the shifted copy routes correctly.
		r.RenderConnectors(buf, shifted)
	}

	return buf.ToText()
}

// contentBox is a bounding rectangle in world coordinates.
type contentBox struct {
	minX, minY, maxX, maxY int
	empty                  bool
}

// expand grows the box so that it contains the rectangle
// (x0,y0)-(x1,y1), with both corners inclusive.
func (b *contentBox) expand(x0, y0, x1, y1 int) {
	if b.empty {
		*b = contentBox{minX: x0, minY: y0, maxX: x1, maxY: y1}
		return
	}
	if x0 < b.minX {
		b.minX = x0
	}
	if y0 < b.minY {
		b.minY = y0
	}
	if x1 > b.maxX {
		b.maxX = x1
	}
	if y1 > b.maxY {
		b.maxY = y1
	}
}

// drawingBounds returns the smallest rectangle that contains every drawn cell:
// the bounds of all visible shapes, the freehand layer, and the routes of all
// connectors. An empty box means there is nothing to render.
func drawingBounds(cv *canvas.Canvas, doc *model.Document) contentBox {
	// Start marked empty. `var b contentBox` would leave empty false with every
	// bound at zero, so the first expand would compare against a phantom (0,0)
	// corner and the box would keep minX/minY at 0: an export of a drawing that
	// sits entirely in positive coordinates would then not be cropped at all.
	b := contentBox{empty: true}

	if doc != nil {
		for i := range doc.Shapes {
			s := &doc.Shapes[i]
			if s.Hidden || s.Width <= 0 || s.Height <= 0 {
				// Nothing is drawn for these.
				continue
			}
			// A drop shadow is blitted one cell down and right of the shape,
			// so it sticks out of the shape's own bounds by a cell.
			sh := 0
			if s.Shadow {
				sh = 1
			}
			b.expand(s.X, s.Y, s.X+s.Width+sh, s.Y+s.Height+sh)
		}

		// A connector route can detour around shapes and pass through
		// user-dragged waypoints, so it is not covered by the shapes' bounds.
		for i := range doc.Connectors {
			for _, p := range render.ConnectorPath(&doc.Connectors[i], doc) {
				b.expand(p.X, p.Y, p.X, p.Y)
			}
		}
	}

	if cv != nil {
		for p := range cv.Cells {
			b.expand(p.X, p.Y, p.X, p.Y)
		}
	}

	return b
}

// ExportText renders the document as plain ASCII art and writes it to a file.
//
// The output is limited to width*height cells starting at the document origin,
// so content outside that area is clipped; see ExportCanvas for an export that
// always covers the full drawing.
func ExportText(path string, doc *model.Document, width, height int) error {
	text := RenderToText(doc, width, height)
	if err := os.WriteFile(path, []byte(text), 0644); err != nil {
		return fmt.Errorf("write file: %w", err)
	}
	return nil
}

// RenderToText renders the document as a string of plain ASCII art.
func RenderToText(doc *model.Document, width, height int) string {
	if width <= 0 {
		width = 80
	}
	if height <= 0 {
		height = 24
	}

	buf := render.NewCellBuffer(width, height)
	r := render.NewRenderer()

	// Render the freehand layer first so shapes composite on top of it. The
	// layer lives on the canvas, not on the document, so a document loaded
	// from disk starts out with an empty layer.
	r.RenderCanvasFreehand(buf, canvas.NewCanvas(doc, width, height))

	// Render shapes
	r.RenderDocument(buf, doc, nil)

	// Render connectors
	r.RenderConnectors(buf, doc)

	return buf.ToText()
}

// ToClipboardText returns the document as plain text suitable for clipboard.
func ToClipboardText(doc *model.Document) string {
	return RenderToText(doc, 80, 24)
}

// IsValidTdrawFile checks if a file has a .tdraw extension.
func IsValidTdrawFile(path string) bool {
	return strings.HasSuffix(path, ".tdraw")
}

// EnsureTdrawExtension adds .tdraw extension if not present.
func EnsureTdrawExtension(path string) string {
	if !strings.HasSuffix(path, ".tdraw") {
		return path + ".tdraw"
	}
	return path
}
