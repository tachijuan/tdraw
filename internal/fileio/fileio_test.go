package fileio

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/juan/tdraw/internal/canvas"
	"github.com/juan/tdraw/internal/model"
)

func TestSaveAndLoad(t *testing.T) {
	doc := model.NewDocument()

	// Add a shape
	shape := model.NewShape(model.ShapeRect, 5, 5, 10, 5)
	shape.Content = []string{"Test Shape"}
	doc.AddShape(shape)

	// Add a connector
	conn := model.NewConnector(shape.ID, 0, shape.ID, 2)
	doc.AddConnector(conn)

	// Save to temp file
	tmpDir := t.TempDir()
	path := filepath.Join(tmpDir, "test.tdraw")

	if err := Save(path, doc); err != nil {
		t.Fatalf("Save: %v", err)
	}

	// Load it back
	loaded, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	// Verify
	if len(loaded.Shapes) != 1 {
		t.Errorf("loaded %d shapes, want 1", len(loaded.Shapes))
	}
	if len(loaded.Connectors) != 1 {
		t.Errorf("loaded %d connectors, want 1", len(loaded.Connectors))
	}
	if loaded.Shapes[0].Content[0] != "Test Shape" {
		t.Errorf("shape content = %q, want %q", loaded.Shapes[0].Content[0], "Test Shape")
	}
}

func TestLoadNonexistent(t *testing.T) {
	_, err := Load("/nonexistent/path.tdraw")
	if err == nil {
		t.Error("Load should fail for nonexistent file")
	}
}

func TestExportText(t *testing.T) {
	doc := model.NewDocument()

	shape := model.NewShape(model.ShapeRect, 2, 2, 10, 5)
	shape.Content = []string{"Hello"}
	doc.AddShape(shape)

	tmpDir := t.TempDir()
	path := filepath.Join(tmpDir, "export.txt")

	if err := ExportText(path, doc, 40, 20); err != nil {
		t.Fatalf("ExportText: %v", err)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}

	text := string(data)
	if len(text) == 0 {
		t.Error("exported text is empty")
	}
	if !strings.Contains(text, "Hello") {
		t.Errorf("exported text missing 'Hello': %q", text)
	}
}

func TestRenderToText(t *testing.T) {
	doc := model.NewDocument()

	shape := model.NewShape(model.ShapeRect, 1, 1, 8, 3)
	shape.Content = []string{"Test"}
	doc.AddShape(shape)

	text := RenderToText(doc, 20, 10)
	if len(text) == 0 {
		t.Error("RenderToText returned empty string")
	}
	if !strings.Contains(text, "Test") {
		t.Errorf("RenderToText missing 'Test': %q", text)
	}
}

func TestToClipboardText(t *testing.T) {
	doc := model.NewDocument()

	shape := model.NewShape(model.ShapeText, 0, 0, 5, 3)
	shape.Content = []string{"Clip"}
	doc.AddShape(shape)

	text := ToClipboardText(doc)
	if len(text) == 0 {
		t.Error("ToClipboardText returned empty string")
	}
}

func TestIsValidTdrawFile(t *testing.T) {
	tests := []struct {
		path string
		want bool
	}{
		{"test.tdraw", true},
		{"test.txt", false},
		{"test.TDRAW", false},
		{"path/to/file.tdraw", true},
		{".tdraw", true},
	}

	for _, tt := range tests {
		if got := IsValidTdrawFile(tt.path); got != tt.want {
			t.Errorf("IsValidTdrawFile(%q) = %v, want %v", tt.path, got, tt.want)
		}
	}
}

func TestEnsureTdrawExtension(t *testing.T) {
	tests := []struct {
		path string
		want string
	}{
		{"test", "test.tdraw"},
		{"test.tdraw", "test.tdraw"},
		{"path/to/file", "path/to/file.tdraw"},
		{"path/to/file.tdraw", "path/to/file.tdraw"},
	}

	for _, tt := range tests {
		if got := EnsureTdrawExtension(tt.path); got != tt.want {
			t.Errorf("EnsureTdrawExtension(%q) = %q, want %q", tt.path, got, tt.want)
		}
	}
}

func TestExportCanvasCoversFullExtent(t *testing.T) {
	doc := model.NewDocument()
	// A shape whose bottom-right corner is at (15,8), past the 80x24 default
	// viewport's content but well beyond a naive small export.
	doc.AddShape(model.NewShape(model.ShapeRect, 10, 5, 6, 4))

	cv := canvas.NewCanvas(doc, 200, 100)
	cv.SetCell(2, 2, '*', "", "")
	// Below and to the right of the shape, so it stretches the drawn extent.
	cv.SetCell(16, 9, '#', "", "")

	tmpDir := t.TempDir()
	path := filepath.Join(tmpDir, "canvas.txt")
	if err := ExportCanvas(path, cv, doc); err != nil {
		t.Fatalf("ExportCanvas: %v", err)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	lines := strings.Split(strings.TrimRight(string(data), "\n"), "\n")

	// The freehand cell at (16,9) is below and right of the shape, so the
	// export must span at least 15 columns and 7 rows.
	if len(lines) < 7 {
		t.Errorf("export has %d lines, want at least 7:\n%s", len(lines), data)
	}
	widest := 0
	for _, l := range lines {
		if n := len([]rune(l)); n > widest {
			widest = n
		}
	}
	if widest < 15 {
		t.Errorf("export is %d columns wide, want at least 15:\n%s", widest, data)
	}

	if !strings.Contains(string(data), "┌") {
		t.Errorf("export missing top-left border:\n%s", data)
	}
	if !strings.Contains(string(data), "└") {
		t.Errorf("export missing bottom-left border:\n%s", data)
	}
	if !strings.Contains(string(data), "*") {
		t.Errorf("export missing freehand cell:\n%s", data)
	}
	if !strings.Contains(string(data), "#") {
		t.Errorf("export missing far freehand cell:\n%s", data)
	}
}

func TestExportCanvasLeavesDocumentUnmodified(t *testing.T) {
	doc := model.NewDocument()
	shape := model.NewShape(model.ShapeRect, -3, -2, 6, 4)
	doc.AddShape(shape)

	cv := canvas.NewCanvas(doc, 200, 100)
	cv.SetCell(-1, 9, '.', "", "")

	path := filepath.Join(t.TempDir(), "canvas.txt")
	if err := ExportCanvas(path, cv, doc); err != nil {
		t.Fatalf("ExportCanvas: %v", err)
	}

	if len(doc.Shapes) != 1 {
		t.Fatalf("export changed the shape count: %d", len(doc.Shapes))
	}
	if got := doc.Shapes[0]; got.X != -3 || got.Y != -2 {
		t.Errorf("shape moved to (%d,%d), want (-3,-2)", got.X, got.Y)
	}
	if !cv.HasCell(-1, 9) {
		t.Error("export removed the freehand cell")
	}
}

func TestExportCanvasEmpty(t *testing.T) {
	doc := model.NewDocument()
	cv := canvas.NewCanvas(doc, 200, 100)

	path := filepath.Join(t.TempDir(), "empty.txt")
	if err := ExportCanvas(path, cv, doc); err != nil {
		t.Fatalf("ExportCanvas: %v", err)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	if strings.TrimSpace(string(data)) != "" {
		t.Errorf("empty drawing exported %q", data)
	}
}

func TestExportCanvasNegativeCoordinates(t *testing.T) {
	doc := model.NewDocument()
	doc.AddShape(model.NewShape(model.ShapeRect, -3, -2, 6, 4))

	tmpDir := t.TempDir()
	path := filepath.Join(tmpDir, "negative.txt")
	if err := ExportCanvas(path, nil, doc); err != nil {
		t.Fatalf("ExportCanvas: %v", err)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	if len(data) == 0 {
		t.Fatal("negative-coordinate drawing exported nothing")
	}
	if !strings.Contains(string(data), "┌") {
		t.Errorf("export missing the shape's top-left corner:\n%s", data)
	}
	lines := strings.Split(strings.TrimRight(string(data), "\n"), "\n")
	if len(lines) < 4 || len([]rune(lines[0])) < 6 {
		t.Errorf("export too small for a 6x4 shape:\n%s", data)
	}
}

func TestSaveEmptyDocument(t *testing.T) {
	doc := model.NewDocument()

	tmpDir := t.TempDir()
	path := filepath.Join(tmpDir, "empty.tdraw")

	if err := Save(path, doc); err != nil {
		t.Fatalf("Save: %v", err)
	}

	loaded, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	if len(loaded.Shapes) != 0 {
		t.Errorf("loaded %d shapes, want 0", len(loaded.Shapes))
	}
}
