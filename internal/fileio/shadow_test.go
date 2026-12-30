package fileio

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/juan/tdraw/internal/model"
)

// The text export renders through the same pipeline as the TUI, so a shape's
// drop shadow must show up in the exported text too.
func TestRenderToTextIncludesShadow(t *testing.T) {
	doc := model.NewDocument()
	s := model.NewShape(model.ShapeRect, 2, 2, 5, 3)
	s.Shadow = true
	doc.AddShape(s)

	text := RenderToText(doc, 20, 10)
	if !strings.Contains(text, "└───┘") {
		t.Fatalf("export missing the shape's bottom border:\n%s", text)
	}
	// The shadow's bottom row sits one row below the shape, shifted one column
	// right; a shape without a shadow has no such row.
	if !strings.Contains(text, "   └───┘") {
		t.Errorf("export missing the shadow's bottom row:\n%s", text)
	}

	plain := model.NewDocument()
	ps := model.NewShape(model.ShapeRect, 2, 2, 5, 3)
	plain.AddShape(ps)
	plainText := RenderToText(plain, 20, 10)
	if strings.Contains(plainText, "   └───┘") {
		t.Errorf("shadowless export has a stray shadow row:\n%s", plainText)
	}
}

// The shadow flag survives a save/load round trip.
func TestSaveLoadRoundTripShadow(t *testing.T) {
	doc := model.NewDocument()
	s := model.NewShape(model.ShapeRect, 1, 1, 4, 3)
	s.Shadow = true
	doc.AddShape(s)

	path := filepath.Join(t.TempDir(), "shadow.tdraw")
	if err := Save(path, doc); err != nil {
		t.Fatalf("Save: %v", err)
	}
	loaded, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if !loaded.GetShape(s.ID).Shadow {
		t.Error("shadow flag lost in save/load round trip")
	}
}
