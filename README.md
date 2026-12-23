# tdraw - ASCII Drawing TUI

A powerful terminal-based ASCII drawing application inspired by Monodraw, built in Go with Bubble Tea.

## Features

### Drawing Tools (11 total)
- **Select** (v) - Select, move, and manipulate shapes
- **Rectangle** (r) - Draw rectangles with borders and colors
- **Text** (t) - Add and edit text boxes
- **Pencil** (p) - Freehand drawing
- **Eraser** (e) - Erase freehand drawings
- **Fill** (f) - Fill enclosed regions
- **Connector** (c) - Draw connectors between shapes with orthogonal or staircase routing
- **Diamond** (w) - Create diamond shapes
- **Circle** (o) - Create circle shapes
- **Parallelogram** (l) - Create parallelogram shapes
- **Figlet** (g) - Generate ASCII art banners

### Shape Properties
- Multiple border styles (single, double, rounded, ASCII, heavy)
- Foreground and background colors
- Fill characters
- Drop shadows
- Custom connection points

### Connectors
- Orthogonal routing (right-angle paths)
- Staircase routing (diagonal paths)
- Arrow heads (start and/or end)
- Line styles (solid, dashed, dotted)
- Automatic pathfinding around obstacles
- Connectors follow shapes when moved

### Freehand Drawing
- Pencil with multiple characters (cycle with [ and ])
- Eraser tool
- Fill tool for enclosed regions
- Color support

### Text Editing
- Multi-line text boxes
- Left, center, and right alignment
- Auto-resize to fit content
- Border toggle

### Organization
- Groups - combine shapes for unified movement (Shift+G / Shift+U)
- Alignment guides - snap to edges and centers
- Focus mode - hide non-selected shapes (Shift+F)
- Multi-select with shift-click or drag

### Resizing
- Select a shape with the Select tool (v)
- A ◆ resize handle appears at the shape's bottom-right corner
- Drag the handle to resize (minimum 2x2)
- Arrow keys nudge the selected shape

### File Operations
- Save/Load in .tdraw JSON format (preserves all object properties)
- Export to plain text
- Keyboard shortcuts: Ctrl+S (save), Ctrl+O (load), Ctrl+E (export)

### Undo/Redo
- Full undo/redo support (Ctrl+Z / Ctrl+Y)
- Command pattern implementation
- 100-command history depth

### Navigation
- Arrow keys for scrolling
- Page Up/Down for fast scrolling
- Shift+Arrow for horizontal scrolling
- Home to reset viewport
- Mouse wheel support

### Help System
- Press ? to toggle help overlay
- Comprehensive keyboard shortcut reference
- Tool-specific hints

## Architecture

```
tdraw/
├── cmd/tdraw/           # Main application
│   ├── main.go         # Bubble Tea app
│   ├── help.go         # Help overlay
│   └── *_test.go       # Integration tests
├── internal/
│   ├── canvas/         # Viewport and scrolling
│   ├── model/          # Core data types (shapes, connectors, documents)
│   ├── render/         # ASCII rendering engine
│   ├── tools/          # All 11 drawing tools
│   ├── connector/      # Pathfinding algorithms
│   ├── textrender/     # Text layout and alignment
│   ├── fileio/         # Save/load/export
│   ├── history/        # Undo/redo system
│   └── figlet/         # FIGlet banner generation
└── docs/
    ├── PLAN.md         # Milestone tracker
    └── REQUIREMENTS.md # Feature requirements
```

## Building

```bash
go build ./cmd/tdraw
```

## Running

```bash
./tdraw
```

## Testing

```bash
go test ./...
```

## Keyboard Shortcuts

### Tools
- `v` - Select tool
- `r` - Rectangle tool
- `t` - Text tool
- `p` - Pencil tool
- `e` - Eraser tool
- `f` - Fill tool
- `c` - Connector tool
- `w` - Diamond tool
- `o` - Circle tool
- `l` - Parallelogram tool
- `g` - Figlet tool

### Navigation
- Arrow keys - Scroll viewport
- `PgUp`/`PgDn` - Page scroll
- `Shift+Arrow` - Fast scroll
- `Home` - Reset viewport

### File Operations
- `Ctrl+S` - Save drawing
- `Ctrl+O` - Load drawing
- `Ctrl+E` - Export to text

### Edit Operations
- `Ctrl+Z` - Undo
- `Ctrl+Y` - Redo
- `Delete` - Delete selected
- `Escape` - Cancel/Deselect
- `Shift+G` - Group selected shapes
- `Shift+U` - Ungroup
- `Shift+F` - Focus mode (hide non-selected shapes)

### Tool-Specific
- `[` / `]` - Cycle pencil character
- `Ctrl+L` - Cycle text alignment
- `d` - Cycle connector style (when connector tool active)
- `s` - Switch connector router (when connector tool active)
- `a` - Toggle arrow heads (when connector tool active)
- `b` - Cycle rectangle border style
- `h` - Toggle rectangle shadow
- `Tab` - Cycle figlet font

### Figlet Tool
1. Press `g` to activate
2. Click where you want the banner
3. Type your text (status bar shows what you've typed)
4. Press Enter to generate the banner, Escape to cancel

### General
- `?` - Toggle help overlay
- `q` - Quit

## Statistics

- **Lines of Code:** ~12,500 lines of Go
- **Packages:** 14 internal packages
- **Tests:** 150+ tests across all packages
- **Test Coverage:** High coverage on core packages
- **Build Time:** < 2 seconds
- **Binary Size:** ~5MB

## Dependencies

- `github.com/charmbracelet/bubbletea` - TUI framework
- `github.com/charmbracelet/lipgloss` - Styling
- `github.com/charmbracelet/bubbles` - TUI components
- `github.com/google/uuid` - UUID generation
- `github.com/mattn/go-runewidth` - Unicode width calculation

## License

MIT License

## Acknowledgments

Inspired by [Monodraw](https://monodraw.helftone.com) for macOS.