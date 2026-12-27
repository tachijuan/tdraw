package mermaid

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestParseShippedExamples parses every diagram in the examples directory.
//
// The examples are what a user copies, so a diagram that ships unparseable is a
// bug even when the parser handles its syntax in isolation.
func TestParseShippedExamples(t *testing.T) {
	matches, err := filepath.Glob(filepath.Join("..", "..", "examples", "*.mmd"))
	if err != nil {
		t.Fatal(err)
	}
	if len(matches) == 0 {
		t.Skip("no example diagrams")
	}
	for _, path := range matches {
		t.Run(filepath.Base(path), func(t *testing.T) {
			src, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			doc, err := Parse(string(src))
			if err != nil {
				t.Fatalf("Parse failed: %v", err)
			}
			if len(doc.Shapes) == 0 {
				t.Fatal("the diagram produced no shapes")
			}
			// Every shape has to land inside the canvas the parser sized for it,
			// or the drawing is clipped when the file is opened.
			for i := range doc.Shapes {
				s := &doc.Shapes[i]
				if s.X < 0 || s.Y < 0 || s.X+s.Width > doc.Width || s.Y+s.Height > doc.Height {
					t.Errorf("%q at (%d,%d) %dx%d escapes the %dx%d canvas",
						strings.Join(s.Content, "|"), s.X, s.Y, s.Width, s.Height, doc.Width, doc.Height)
				}
			}
		})
	}
}
