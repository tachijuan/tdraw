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

	return format.Doc, nil
}

// ExportText renders the document as plain ASCII art and writes it to a file.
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
	r.RenderDocument(buf, doc, "")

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
