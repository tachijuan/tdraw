package mermaid

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/juan/tdraw/internal/model"
	"github.com/juan/tdraw/internal/render"
)

// dump renders a document to ASCII and returns it, for eyeballing the layout.
func dump(t *testing.T, doc *model.Document) string {
	t.Helper()
	buf := render.NewCellBuffer(doc.Width, doc.Height)
	r := render.NewRenderer()
	r.RenderDocument(buf, doc, nil)
	r.RenderConnectors(buf, doc)
	var b strings.Builder
	for _, line := range buf.ToLines() {
		b.WriteString(strings.TrimRight(line, " "))
		b.WriteString("\n")
	}
	return b.String()
}

func TestDumpExamples(t *testing.T) {
	if os.Getenv("TDRAW_DUMP") == "" {
		t.Skip("set TDRAW_DUMP=1")
	}
	for _, name := range []string{"mermaid-advanced", "mermaid-shapes", "mermaid-shapes-rl",
		"sequence", "architecture"} {
		src, err := os.ReadFile(filepath.Join("..", "..", "examples", name+".mmd"))
		if err != nil {
			t.Fatal(err)
		}
		doc, err := Parse(string(src))
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		t.Logf("===== %s =====\n%s", name, dump(t, doc))
	}
}
