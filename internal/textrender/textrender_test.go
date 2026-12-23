package textrender

import (
	"strings"
	"testing"

	"github.com/juan/tdraw/internal/model"
)

func TestAlignLeftCenterRight(t *testing.T) {
	tests := []struct {
		name  string
		align model.TextAlign
		want  string
	}{
		{"left", model.AlignLeft, "abc    "},
		{"center", model.AlignCenter, "  abc  "},
		{"right", model.AlignRight, "    abc"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Align("abc", 7, tt.align)
			if got != tt.want {
				t.Errorf("Align(%q, 7, %v) = %q, want %q", "abc", tt.align, got, tt.want)
			}
			if w := len([]rune(got)); w != 7 {
				t.Errorf("aligned width = %d, want 7", w)
			}
		})
	}
}

func TestAlignEmptyAndZeroWidth(t *testing.T) {
	if got := Align("abc", 0, model.AlignLeft); got != "" {
		t.Errorf("Align with zero width = %q, want empty", got)
	}
	if got := Align("", 3, model.AlignRight); got != "   " {
		t.Errorf("Align empty = %q, want 3 spaces", got)
	}
}

func TestAlignTruncatesOverlongText(t *testing.T) {
	got := Align("abcdefgh", 4, model.AlignLeft)
	if len([]rune(got)) != 4 {
		t.Fatalf("width = %d, want 4", len([]rune(got)))
	}
	if !strings.HasSuffix(got, "~") {
		t.Errorf("truncated text %q should be marked with ~", got)
	}
}

func TestTruncate(t *testing.T) {
	if got := Truncate("hello", 10); got != "hello" {
		t.Errorf("Truncate shorter text = %q, want unchanged", got)
	}
	if got := Truncate("hello", 5); got != "hello" {
		t.Errorf("Truncate exact fit = %q, want unchanged", got)
	}
	if got := Truncate("hello", 4); got != "hel~" {
		t.Errorf("Truncate = %q, want %q", got, "hel~")
	}
	if got := Truncate("hello", 1); got != "~" {
		t.Errorf("Truncate to 1 = %q, want ~", got)
	}
	if got := Truncate("hello", 0); got != "" {
		t.Errorf("Truncate to 0 = %q, want empty", got)
	}
}

func TestWrap(t *testing.T) {
	got := Wrap("the quick brown fox", 10)
	want := []string{"the quick", "brown fox"}
	if len(got) != len(want) {
		t.Fatalf("Wrap = %q, want %q", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("line %d = %q, want %q", i, got[i], want[i])
		}
	}

	// A word longer than the line is hard-split.
	got = Wrap("abcdefghij", 4)
	if len(got) != 3 || strings.Join(got, "") != "abcdefghij" {
		t.Errorf("Wrap long word = %q", got)
	}
	for _, line := range got {
		if len([]rune(line)) > 4 {
			t.Errorf("line %q exceeds the wrap width", line)
		}
	}

	// Empty text yields a single empty line.
	if got := Wrap("", 10); len(got) != 1 || got[0] != "" {
		t.Errorf("Wrap(\"\") = %q", got)
	}
}

func TestInteriorLinesHonorsAlignment(t *testing.T) {
	s := model.NewTextBox(0, 0, []string{"ab"})
	s.Width, s.Height = 8, 3 // interior is 6 cells wide
	s.TextAlign = model.AlignRight

	lines := InteriorLines(s)
	if len(lines) != 1 {
		t.Fatalf("got %d lines, want 1", len(lines))
	}
	if want := "    ab"; lines[0] != want {
		t.Errorf("InteriorLines = %q, want %q", lines[0], want)
	}
}

func TestRenderBoxWithBorder(t *testing.T) {
	s := model.NewTextBox(0, 0, []string{"hi"})
	s.Width, s.Height = 6, 3
	rows := Render(s)

	if len(rows) != s.Height {
		t.Fatalf("got %d rows, want %d", len(rows), s.Height)
	}
	joined := strings.Join(rows, "\n")
	if !strings.Contains(joined, "┌") || !strings.Contains(joined, "┘") {
		t.Errorf("missing corners in:\n%s", joined)
	}
	if !strings.Contains(rows[0], "─") {
		t.Errorf("top border missing horizontal chars: %q", rows[0])
	}
	if !strings.Contains(joined, "hi") {
		t.Errorf("text missing from:\n%s", joined)
	}
	// The text sits on the first interior row.
	if !strings.Contains(rows[1], "hi") {
		t.Errorf("text not on the first interior row: %q", rows[1])
	}
}

func TestRenderRowWidths(t *testing.T) {
	s := model.NewTextBox(0, 0, []string{"one", "two", "three"})
	rows := Render(s)
	if len(rows) != s.Height {
		t.Fatalf("got %d rows, want %d", len(rows), s.Height)
	}
	for i, row := range rows {
		if w := len([]rune(stripESC(row))); w != s.Width {
			t.Errorf("row %d width = %d, want %d (%q)", i, w, s.Width, row)
		}
	}
}

func TestRenderNoBorder(t *testing.T) {
	s := model.NewTextBox(0, 0, []string{"hi"})
	s.BorderStyle = model.BorderNone
	s.Width, s.Height = 4, 2

	rows := Render(s)
	if len(rows) != 2 {
		t.Fatalf("got %d rows, want 2", len(rows))
	}
	for _, row := range rows {
		if strings.ContainsAny(row, "┌┐└┘─│") {
			t.Errorf("borderless box drew border chars: %q", row)
		}
	}
	if !strings.Contains(rows[0], "hi") {
		t.Errorf("text missing: %q", rows[0])
	}
}

func TestRenderFillsEmptyInteriorRows(t *testing.T) {
	s := model.NewTextBox(0, 0, []string{"ab"})
	s.Width, s.Height = 8, 4 // interior 6x2, one row is empty
	s.FillChar = '.'

	rows := Render(s)
	if !strings.Contains(rows[2], "......") {
		t.Errorf("empty interior row not filled: %q", rows[2])
	}
}

func TestRenderTruncatesTextWiderThanShape(t *testing.T) {
	s := model.NewTextBox(0, 0, []string{"abcdefghij"})
	s.Width, s.Height = 5, 3 // interior is 3 cells

	rows := Render(s)
	if want := "│ab~│"; rows[1] != want {
		t.Errorf("row = %q, want %q (interior clipped to 3 cells)", rows[1], want)
	}
}

func TestRenderCursorHighlightsCell(t *testing.T) {
	s := model.NewTextBox(0, 0, []string{"ab"})
	s.Width, s.Height = 6, 3

	plain := Render(s)
	withCursor := RenderWithCursor(s, &model.TextCursor{Line: 0, Col: 1})

	if len(withCursor) != len(plain) {
		t.Fatalf("row count differs: %d vs %d", len(withCursor), len(plain))
	}
	if strings.Contains(plain[1], "\x1b[7m") {
		t.Fatal("plain render should not contain a reverse-video cell")
	}
	if !strings.Contains(withCursor[1], "\x1b[7m") {
		t.Fatalf("cursor not drawn in row %q", withCursor[1])
	}
	// Only the highlighted cell changes; the row keeps its width.
	if w := len([]rune(stripESC(withCursor[1]))); w != s.Width {
		t.Errorf("row width with cursor = %d, want %d", w, s.Width)
	}
	if !strings.Contains(stripESC(withCursor[1]), "ab") {
		t.Errorf("text lost under the cursor: %q", stripESC(withCursor[1]))
	}
}

func TestRenderCursorOutsideInteriorIsIgnored(t *testing.T) {
	s := model.NewTextBox(0, 0, []string{"ab"})
	s.Width, s.Height = 6, 3

	rows := RenderWithCursor(s, &model.TextCursor{Line: 9, Col: 99})
	for i, row := range rows {
		if strings.Contains(row, "\x1b[7m") {
			t.Errorf("row %d has a cursor although it is out of range: %q", i, row)
		}
	}
}

func TestRenderColors(t *testing.T) {
	s := model.NewTextBox(0, 0, []string{"x"})
	s.Width, s.Height = 5, 3
	s.FGColor = "205"
	s.BGColor = "21"

	rows := Render(s)
	if !strings.HasPrefix(rows[0], "\x1b[38;5;205;48;5;21m") {
		t.Errorf("row 0 = %q, want the fg/bg SGR prefix", rows[0])
	}
	if !strings.HasSuffix(rows[0], "\x1b[0m") {
		t.Errorf("row 0 = %q, want a reset suffix", rows[0])
	}
}

func TestRenderNilAndEmptyShape(t *testing.T) {
	if got := Render(nil); got != nil {
		t.Errorf("Render(nil) = %v, want nil", got)
	}
	s := &model.Shape{Type: model.ShapeText, Width: 0, Height: 0}
	if got := Render(s); got != nil {
		t.Errorf("Render(empty) = %v, want nil", got)
	}
}

func TestSGRBasicColors(t *testing.T) {
	if got := sgr("1", 38); got != "31" {
		t.Errorf("sgr(1, fg) = %q, want 31", got)
	}
	if got := sgr("1", 48); got != "41" {
		t.Errorf("sgr(1, bg) = %q, want 41", got)
	}
	if got := sgr("205", 38); got != "38;5;205" {
		t.Errorf("sgr(205, fg) = %q, want 38;5;205", got)
	}
	if got := sgr("#ff0000", 38); got != "38;2;196" && !strings.HasPrefix(got, "38;5;") {
		t.Errorf("sgr(#ff0000) = %q, want a 38;5;n sequence", got)
	}
	if got := sgr("rebeccapurple", 48); !strings.HasPrefix(got, "48;5;") {
		t.Errorf("sgr(named) = %q, want a 48;5;n sequence", got)
	}
}

// stripESC removes ANSI escape sequences so cell widths can be measured.
func stripESC(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == 0x1b {
			for i < len(s) && s[i] != 'm' {
				i++
			}
			continue
		}
		b.WriteByte(s[i])
	}
	return b.String()
}
