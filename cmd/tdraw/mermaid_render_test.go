package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/juan/tdraw/internal/fileio"
	"github.com/juan/tdraw/internal/mermaid"
	"github.com/juan/tdraw/internal/model"
	"github.com/juan/tdraw/internal/render"
)

// mermaidDump renders a diagram exactly the way the reference dump does:
// parse, draw the document into a cell buffer covering the whole document,
// then draw the connectors on top. Every test in this file compares the
// application's own output against this, so the app and the dump cannot drift
// apart again.
func mermaidDump(t *testing.T, doc *model.Document) []string {
	t.Helper()
	buf := render.NewCellBuffer(doc.Width, doc.Height)
	r := render.NewRenderer()
	r.RenderDocument(buf, doc, nil)
	r.RenderConnectors(buf, doc)
	return trimRightLines(buf.ToLines())
}

func trimRightLines(lines []string) []string {
	out := make([]string, len(lines))
	for i, l := range lines {
		out[i] = strings.TrimRight(l, " ")
	}
	return out
}

// padTo pads s to width cells with trailing spaces so two rows of differing
// length can be compared cell by cell.
func padTo(s string, width int) string {
	if n := width - len([]rune(s)); n > 0 {
		return s + strings.Repeat(" ", n)
	}
	return s
}

func parseExample(t *testing.T, name string) (*model.Document, string) {
	t.Helper()
	path := filepath.Join("..", "..", "examples", name+".mmd")
	src, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	doc, err := mermaid.Parse(string(src))
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return doc, path
}

// appViewAt builds the application the way the CLI does — the diagram is
// handed to openStartupFile — sized so the whole document fits on screen, and
// returns the View() lines together with the row the canvas starts on.
func appViewAt(t *testing.T, path string, winW, winH int) (m *appModel, view []string, canvasTop, canvasW, canvasH int) {
	t.Helper()
	m = newApp(t)
	m.winW, m.winH = winW, winH
	// One render first so headerH reflects the tool bar's real wrapped height;
	// canvasSize derives the canvas area from it.
	m.View()
	w, h := m.canvasSize()
	m.cv.SetViewportSize(w, h)
	openStartupFile(m, path)
	w, h = m.canvasSize()
	m.cv.SetViewportSize(w, h)

	view = trimRightLines(strings.Split(stripANSI(m.View()), "\n"))
	return m, view, m.headerH, w, h
}

// TestAppMermaidViewMatchesDump checks that the screen the application paints
// for a mermaid diagram is the same picture the reference dump produces, row
// for row, and that the diagram's structure survived the trip through the app.
func TestAppMermaidViewMatchesDump(t *testing.T) {
	doc, path := parseExample(t, "mermaid-advanced")
	want := mermaidDump(t, doc)

	// Wide and tall enough that the whole 200x144 document is on screen and
	// the viewport stays at the origin.
	m, view, top, cw, ch := appViewAt(t, path, 220, 160)
	if m.cv.ViewportX != 0 || m.cv.ViewportY != 0 {
		t.Fatalf("viewport = (%d,%d), want the origin", m.cv.ViewportX, m.cv.ViewportY)
	}

	for y := 0; y < ch && top+y < len(view); y++ {
		got := padTo(view[top+y], cw)
		if top+y >= len(want) {
			break
		}
		exp := padTo(want[y], cw)
		if got != exp {
			t.Errorf("canvas row %d (world %d) differs from the dump\n  dump: %q\n  view: %q",
				y, m.cv.ViewportY+y, exp, got)
			if y > 12 {
				break
			}
		}
	}

	joined := strings.Join(view, "\n")
	for _, want := range []string{"Request", "Authenticated?", "Validate Input",
		"Business Logic", "Audit Log", "Response Sent"} {
		if !strings.Contains(joined, want) {
			t.Errorf("the rendered diagram does not contain %q", want)
		}
	}
	// The subroutine box's top edge carries the merged tees of the two
	// connectors that feed it: a clean ╩ rather than a line run through the
	// border.
	if !strings.Contains(joined, "╩") {
		t.Errorf("the subroutine border has no merged tee (╩):\n%s", joined)
	}
}

// TestAppMermaidViewScrollsWithShapes is the regression test for the bug where
// View() shifted the shapes into screen space but left the connectors'
// waypoints in world space: a mermaid diagram's routes are drawn through those
// waypoints verbatim, so scrolling sheared every line away from the boxes it
// links, and the further down the document the user scrolled the worse it got.
func TestAppMermaidViewScrollsWithShapes(t *testing.T) {
	for _, name := range []string{"mermaid-advanced", "mermaid-complex-system"} {
		doc, path := parseExample(t, name)
		want := mermaidDump(t, doc)

		for _, dy := range []int{7, 23, 60} {
			m, _, _, cw, _ := appViewAt(t, path, 140, 60)
			m.cv.SetViewport(0, dy)
			// Re-render at the new viewport.
			m.View()
			w, h := m.canvasSize()
			m.cv.SetViewport(0, dy)
			m.cv.SetViewportSize(w, h)
			view := trimRightLines(strings.Split(stripANSI(m.View()), "\n"))
			top, vp := m.headerH, m.cv.ViewportY

			diffs := 0
			compared := 0
			for y := 0; y < h && top+y < len(view); y++ {
				if vp+y >= len(want) {
					break
				}
				compared++
				got := padTo(view[top+y], cw)
				exp := padTo(want[vp+y], cw)
				if got != exp {
					diffs++
					if diffs <= 3 {
						t.Errorf("%s viewport y=%d, canvas row %d (world %d) differs from the dump\n  dump: %q\n  view: %q",
							name, vp, y, vp+y, exp, got)
					}
				}
			}
			if compared == 0 {
				t.Fatalf("%s: viewport y=%d shows nothing to compare", name, vp)
			}
			if diffs > 0 {
				t.Errorf("%s: %d of %d canvas rows differ from the dump at viewport y=%d",
					name, diffs, compared, vp)
			}
		}
	}
}

// TestAppMermaidExportMatchesDump checks the Ctrl+E export: it is the same
// picture as the dump, cropped to the drawing's own bounds rather than padded
// out to the document's width.
func TestAppMermaidExportMatchesDump(t *testing.T) {
	doc, path := parseExample(t, "mermaid-advanced")
	want := mermaidDump(t, doc)

	m, _, _, _, _ := appViewAt(t, path, 220, 160)
	got := trimRightLines(strings.Split(fileio.RenderCanvasToText(m.cv, m.doc), "\n"))

	// The export is the same picture as the dump, cropped to the drawing's
	// bounds, so it has to appear in the dump at some uniform (dx, dy) offset.
	// Search for that offset rather than assuming one: the bounds are computed
	// from the shapes' rectangles and the connectors' corner points, which do
	// not have to coincide exactly with the leftmost drawn cell.
	dx, dy := 0, 0
	if !matchesAtOffset(got, want, &dx, &dy) {
		t.Errorf("the export is not the dump cropped to its content\n"+
			"  export (%d rows):\n%s\n  dump row 0: %q",
			len(got), strings.Join(got[:min(6, len(got))], "\n"), want[0])
	}

	// The export is cropped, not the whole document: it must be far narrower
	// than the 200-column document it was rendered from.
	for _, l := range got {
		if w := len([]rune(l)); w > doc.Width/2 {
			t.Errorf("an export line is %d cells wide; the crop did not happen (doc is %d wide)", w, doc.Width)
			break
		}
	}

	joined := strings.Join(got, "\n")
	for _, s := range []string{"Request", "Validate Input", "Audit Log"} {
		if !strings.Contains(joined, s) {
			t.Errorf("the export does not contain %q", s)
		}
	}
}

// TestReferenceDumpIsCurrent guards examples/mermaid-advanced.txt: it is the
// picture every other test in this file compares against, so it has to be the
// output of the documented dump path (mermaid.Parse, then a cell buffer the
// size of the document, RenderDocument followed by RenderConnectors) and
// nothing else. It used to be captured from `go test -v` output and so carried
// the log's eight-space continuation indent on every line, which made the
// application's own output look a fixed eight columns out of place.
func TestReferenceDumpIsCurrent(t *testing.T) {
	doc, _ := parseExample(t, "mermaid-advanced")
	want := strings.Join(mermaidDump(t, doc), "\n") + "\n"

	data, err := os.ReadFile(filepath.Join("..", "..", "examples", "mermaid-advanced.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if string(data) == want {
		return
	}
	t.Errorf("examples/mermaid-advanced.txt is not the dump; regenerate it with "+
		"the dump path in internal/mermaid/dump_test.go (%d bytes on disk, %d from the renderer)",
		len(data), len(want))
}

// matchesAtOffset reports whether crop is picture sub found in full at the
// (dx, dy) cell offset of base, returning the offset it matched at. base is the
// whole-document render and crop is the same picture cropped to its content, so
// crop's row i is base's row dy+i with its first dx cells cut away.
func matchesAtOffset(crop, base []string, dx, dy *int) bool {
	for oy := 0; oy <= 16; oy++ {
		for ox := 0; ox <= 16; ox++ {
			if oy+len(crop) > len(base) {
				continue
			}
			ok := true
			for i, line := range crop {
				src := []rune(base[oy+i])
				rest := ""
				if ox < len(src) {
					rest = strings.TrimRight(string(src[ox:]), " ")
				}
				if rest != line {
					ok = false
					break
				}
			}
			if ok {
				*dx, *dy = ox, oy
				return true
			}
		}
	}
	return false
}
