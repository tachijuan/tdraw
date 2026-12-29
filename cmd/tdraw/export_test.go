package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/juan/tdraw/internal/fileio"
	"github.com/juan/tdraw/internal/model"
)

// TestParseArgsExportFlags covers the --export / --ascii / -o command-line
// surface: the file may follow --export directly or arrive as the positional
// argument, --ascii is a standalone switch, and -o requires --export.
func TestParseArgsExportFlags(t *testing.T) {
	tests := []struct {
		name       string
		args       []string
		path       string
		export     bool
		exportPath string
		ascii      bool
		outPath    string
		isErr      bool
	}{
		{name: "export with file", args: []string{"--export", "a.tdraw"}, export: true, exportPath: "a.tdraw"},
		{name: "export with positional file", args: []string{"a.tdraw", "--export"}, export: true, exportPath: "a.tdraw"},
		{name: "export with file then ascii", args: []string{"--export", "a.tdraw", "--ascii"}, export: true, exportPath: "a.tdraw", ascii: true},
		{name: "export ascii and out", args: []string{"--export", "a.mmd", "--ascii", "-o", "out.txt"}, export: true, exportPath: "a.mmd", ascii: true, outPath: "out.txt"},
		{name: "export without file", args: []string{"--export"}, isErr: true},
		{name: "export with only -o", args: []string{"--export", "-o", "out.txt"}, isErr: true},
		{name: "export with two files", args: []string{"--export", "a.tdraw", "b.tdraw"}, isErr: true},
		{name: "duplicate export", args: []string{"--export", "a.tdraw", "--export"}, isErr: true},
		{name: "ascii alone", args: []string{"--ascii"}, ascii: true},
		{name: "out without export", args: []string{"-o", "out.txt"}, isErr: true},
		{name: "out without value", args: []string{"--export", "a.tdraw", "-o"}, isErr: true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			path, flags, err := parseArgs(tc.args)
			if (err != nil) != tc.isErr {
				t.Fatalf("err = %v, want an error: %v", err, tc.isErr)
			}
			if tc.isErr {
				return
			}
			if path != tc.path {
				t.Errorf("path = %q, want %q", path, tc.path)
			}
			if flags.export != tc.export || flags.exportPath != tc.exportPath {
				t.Errorf("export = %v %q, want %v %q", flags.export, flags.exportPath, tc.export, tc.exportPath)
			}
			if flags.ascii != tc.ascii {
				t.Errorf("ascii = %v, want %v", flags.ascii, tc.ascii)
			}
			if flags.outPath != tc.outPath {
				t.Errorf("outPath = %q, want %q", flags.outPath, tc.outPath)
			}
		})
	}
}

// writeTestTdrawFile saves a small drawing (one labelled rectangle) to a
// .tdraw file in a temp directory and returns its path.
func writeTestTdrawFile(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "small.tdraw")
	doc := model.NewDocument()
	s := model.NewShape(model.ShapeRect, 3, 2, 14, 5)
	s.Content = []string{"Hello"}
	doc.AddShape(s)
	if err := fileio.Save(path, doc); err != nil {
		t.Fatal(err)
	}
	return path
}

// TestRunExportTdrawFile verifies --export on a .tdraw fixture renders the
// drawing through the same path ctrl+e exports (cropped to the content, with
// the shape's label intact) and that the default mode keeps unicode glyphs.
func TestRunExportTdrawFile(t *testing.T) {
	path := writeTestTdrawFile(t)
	model.SetASCIIOnly(false)
	defer model.SetASCIIOnly(false)

	text, err := runExport(path, false, "")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(text, "Hello") {
		t.Errorf("exported drawing is missing the shape label:\n%s", text)
	}
	if !strings.HasSuffix(text, "\n") {
		t.Error("exported text does not end with a newline")
	}
	// The default (non-ASCII) mode draws box-drawing glyphs; their presence is
	// what the --ascii switch below strips away.
	if !strings.ContainsFunc(text, func(r rune) bool { return r > 0x7e }) {
		t.Errorf("extended-mode export has no unicode box glyphs:\n%q", text)
	}
}

// TestRunExportMermaidFile verifies --export on a .mmd file parses the
// mermaid source and renders the diagram text.
func TestRunExportMermaidFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "diagram.mmd")
	source := "graph TD\n  A[Start] --> B{Decision}\n"
	if err := os.WriteFile(path, []byte(source), 0o644); err != nil {
		t.Fatal(err)
	}
	model.SetASCIIOnly(false)
	defer model.SetASCIIOnly(false)

	text, err := runExport(path, false, "")
	if err != nil {
		t.Fatal(err)
	}
	for _, label := range []string{"Start", "Decision"} {
		if !strings.Contains(text, label) {
			t.Errorf("exported diagram is missing %q:\n%s", label, text)
		}
	}
}

// TestRunExportASCII verifies the --ascii switch flattens the output to
// printable ASCII (plus newlines) while keeping the drawing readable.
func TestRunExportASCII(t *testing.T) {
	path := writeTestTdrawFile(t)
	model.SetASCIIOnly(false)
	defer model.SetASCIIOnly(false)

	text, err := runExport(path, true, "")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(text, "Hello") {
		t.Errorf("ASCII export is missing the shape label:\n%s", text)
	}
	for i, r := range text {
		if r == '\n' || (r >= 0x20 && r <= 0x7e) {
			continue
		}
		t.Fatalf("ASCII export has non-ASCII rune %q (U+%04X) at byte %d:\n%s", r, r, i, text)
	}
}

// TestRunExportRestoresMode verifies runExport puts the global ASCII-only
// mode back the way it found it, so a caller that set it is not affected.
func TestRunExportRestoresMode(t *testing.T) {
	path := writeTestTdrawFile(t)
	model.SetASCIIOnly(true)
	defer model.SetASCIIOnly(false)

	if _, err := runExport(path, false, ""); err != nil {
		t.Fatal(err)
	}
	if !model.ASCIIOnly() {
		t.Error("runExport did not restore the previous ASCII-only mode")
	}
}

// TestRunExportOutFile verifies -o writes the rendered text to the given path.
func TestRunExportOutFile(t *testing.T) {
	path := writeTestTdrawFile(t)
	out := filepath.Join(t.TempDir(), "export.txt")
	model.SetASCIIOnly(false)
	defer model.SetASCIIOnly(false)

	text, err := runExport(path, false, out)
	if err != nil {
		t.Fatal(err)
	}
	written, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if string(written) != text {
		t.Errorf("file content = %q, want the rendered text %q", written, text)
	}
}

// TestRunExportMissingFile verifies a path that cannot be read or parsed is
// reported as an error rather than rendering an empty drawing.
func TestRunExportMissingFile(t *testing.T) {
	if _, err := runExport(filepath.Join(t.TempDir(), "nope.tdraw"), false, ""); err == nil {
		t.Error("runExport on a missing file returned no error")
	}
	bad := filepath.Join(t.TempDir(), "bad.tdraw")
	if err := os.WriteFile(bad, []byte("{not json and not mermaid"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := runExport(bad, false, ""); err == nil {
		t.Error("runExport on an unparseable file returned no error")
	}
}
