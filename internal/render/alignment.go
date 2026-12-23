package render

import (
	"github.com/juan/tdraw/internal/model"
)

// ColorGuide is the color used for alignment guide lines.
const ColorGuide = "51" // cyan

// RenderAlignmentGuides draws alignment guide lines for the selected shape,
// showing where it snaps to edges and centers of other shapes.
func (r *Renderer) RenderAlignmentGuides(buf *CellBuffer, selectedID string, doc *model.Document) {
	if r == nil || buf == nil || doc == nil || selectedID == "" {
		return
	}
	sel := doc.GetShape(selectedID)
	if sel == nil {
		return
	}

	// Collect guide positions from all other shapes
	type guide struct {
		axis  rune // 'h' or 'v'
		pos   int
		start int
		end   int
	}
	var guides []guide

	for i := range doc.Shapes {
		other := &doc.Shapes[i]
		if other.ID == selectedID || other.Hidden {
			continue
		}

		// Vertical guides (x positions)
		for _, ox := range []int{other.X, other.X + other.Width/2, other.X + other.Width - 1} {
			if abs(ox-sel.X) <= 3 || abs(ox-(sel.X+sel.Width-1)) <= 3 || abs(ox-(sel.X+sel.Width/2)) <= 3 {
				guides = append(guides, guide{'v', ox,
					min(sel.Y-5, other.Y-5), max(sel.Y+sel.Height+5, other.Y+other.Height+5)})
			}
		}

		// Horizontal guides (y positions)
		for _, oy := range []int{other.Y, other.Y + other.Height/2, other.Y + other.Height - 1} {
			if abs(oy-sel.Y) <= 3 || abs(oy-(sel.Y+sel.Height-1)) <= 3 || abs(oy-(sel.Y+sel.Height/2)) <= 3 {
				guides = append(guides, guide{'h', oy,
					min(sel.X-5, other.X-5), max(sel.X+sel.Width+5, other.X+other.Width+5)})
			}
		}
	}

	// Draw guides as dashed lines
	for _, g := range guides {
		if g.axis == 'v' {
			for y := g.start; y <= g.end; y++ {
				if (y % 2) == 0 { // dashed pattern
					buf.Set(g.pos, y, Cell{Rune: '┊', FGColor: ColorGuide})
				}
			}
		} else {
			for x := g.start; x <= g.end; x++ {
				if (x % 2) == 0 {
					buf.Set(x, g.pos, Cell{Rune: '┈', FGColor: ColorGuide})
				}
			}
		}
	}
}

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}
