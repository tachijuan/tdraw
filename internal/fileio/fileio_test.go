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

// TestExportCanvasCropsToContent pins the export's promise that it is
// "cropped to its content". drawingBounds starts from a zero-valued
// contentBox, whose empty flag defaults to false; treating that as "already
// has content" makes every comparison against the phantom (0,0) corner fail, so
// a drawing that sits entirely in positive coordinates is exported unpadded
// from the origin instead of from its own top-left corner.
func TestExportCanvasCropsToContent(t *testing.T) {
	doc := model.NewDocument()
	doc.Width, doc.Height = 200, 150
	// A drawing well inside the positive quadrant, far from the origin.
	doc.AddShape(model.NewShape(model.ShapeRect, 40, 30, 6, 4))

	out := RenderCanvasToText(canvas.NewCanvas(doc, 200, 150), doc)
	lines := strings.Split(strings.TrimRight(out, "\n"), "\n")

	if len(lines) != 4 {
		t.Errorf("export has %d lines, want exactly the 4 rows of the shape:\n%s", len(lines), out)
	}
	for i, l := range lines {
		if n := len([]rune(l)); n != 6 {
			t.Errorf("export row %d is %d columns wide, want 6 (the crop did not happen):\n%s", i, n, out)
		}
	}
	if strings.TrimSpace(lines[0]) == "" {
		t.Errorf("export starts with a blank row:\n%s", out)
	}
}

// TestExportCanvasShiftsConnectorWaypoints checks that the crop translates the
// connectors along with the shapes. A mermaid import's routes are drawn through
// their waypoints verbatim and a user-rerouted line is forced through them, so
// shifting only the shapes shears every such route away from the boxes it
// links — by exactly however far the crop moves the drawing.
func TestExportCanvasShiftsConnectorWaypoints(t *testing.T) {
	doc := model.NewDocument()
	doc.Width, doc.Height = 200, 150
	a := model.NewShape(model.ShapeRect, 40, 30, 6, 4)
	b := model.NewShape(model.ShapeRect, 40, 60, 6, 4)
	doc.AddShape(a)
	doc.AddShape(b)

	conn := model.NewConnector(a.ID, 2, b.ID, 0)
	// A verbatim route with a wide detour to the right: its waypoints are the
	// route, so they are the part that must travel with the crop.
	conn.Verbatim = true
	conn.Waypoints = []model.Point{{X: 70, Y: 34}, {X: 70, Y: 62}}
	doc.AddConnector(conn)

	cv := canvas.NewCanvas(doc, 200, 150)
	out := RenderCanvasToText(cv, doc)
	lines := strings.Split(strings.TrimRight(out, "\n"), "\n")

	// Cropped to the drawing's bounds, the detour must still be inside the
	// export: the export has to be at least as wide as the widest thing drawn.
	widest := 0
	for _, l := range lines {
		if n := len([]rune(l)); n > widest {
			widest = n
		}
	}
	if widest < 31 {
		t.Errorf("export is %d columns wide; the waypoint detour at column 30 was cut off:\n%s", widest, out)
	}
	// The route has to reach both boxes, i.e. it has to touch their columns.
	if !strings.Contains(out, "│") {
		t.Errorf("the connector's vertical run is missing from the export:\n%s", out)
	}
	// And the document itself must not have been moved.
	if doc.Shapes[0].X != 40 || doc.Shapes[0].Y != 30 {
		t.Errorf("the crop moved the document's shapes to (%d,%d)", doc.Shapes[0].X, doc.Shapes[0].Y)
	}
	if wp := doc.Connectors[0].Waypoints; wp[0].X != 70 || wp[0].Y != 34 {
		t.Errorf("the crop moved the waypoints to %+v", wp)
	}
}

// TestSaveLoadPreservesAdHocConnectionPoint verifies that a connection point
// placed ad-hoc on a shape (connector tool, shift+click) survives a save and
// load exactly: the side and offsets are part of the shape's serialized
// connection list.
func TestSaveLoadPreservesAdHocConnectionPoint(t *testing.T) {
	doc := model.NewDocument()
	shape := model.NewShape(model.ShapeRect, 5, 5, 10, 5)
	doc.AddShape(shape)
	// AddShape stores a copy, so the ad-hoc point has to be appended through
	// the document: the four defaults plus one point on the top edge.
	stored := doc.GetShape(shape.ID)
	stored.Connections = append(stored.Connections, model.ConnectionPoint{
		Side: model.SideTop, OffsetX: 3, OffsetY: 0,
	})

	tmpDir := t.TempDir()
	path := filepath.Join(tmpDir, "adhoc.tdraw")
	if err := Save(path, doc); err != nil {
		t.Fatalf("Save: %v", err)
	}
	loaded, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	if len(loaded.Shapes) != 1 {
		t.Fatalf("loaded %d shapes, want 1", len(loaded.Shapes))
	}
	got := loaded.Shapes[0].Connections
	if len(got) != 5 {
		t.Fatalf("loaded %d connection points, want 5", len(got))
	}
	last := got[len(got)-1]
	if last.Side != model.SideTop || last.OffsetX != 3 || last.OffsetY != 0 {
		t.Errorf("ad-hoc point = %+v, want top at offset (3,0)", last)
	}
	if x, y := loaded.Shapes[0].ConnectionPointWorldPos(len(got) - 1); x != 8 || y != 5 {
		t.Errorf("ad-hoc point world position = (%d,%d), want (8,5)", x, y)
	}
}
