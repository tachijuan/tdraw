# tdraw — ASCII Drawing TUI

**Version 0.4.5**

[![tdraw sizzle reel](sizzle.gif)](sizzle.md)

A terminal-based ASCII drawing application inspired by [Monodraw](https://monodraw.helftone.com), built in Go with Bubble Tea. Shapes are real objects that can be moved, resized, and grouped, with connectors that automatically follow them — like Visio, in ASCII.

See the [sizzle reel](sizzle.md) (`tpres present sizzle.md`) for a guided tour of the features below.

## Features

### Drawing Tools (15 total)
- **Select** (`v`) - Select, move, resize, and manipulate shapes and connectors
- **Rectangle** (`r`) - Draw rectangles with borders, fills, and colors
- **Text** (`t`) - Add and edit text boxes
- **Pencil** (`p`) - Freehand drawing; lasso strokes to turn them into drawing objects
- **Eraser** (`e`) - Erase freehand drawings
- **Fill** (`f`) - Flood-fill regions or fill shape interiors
- **Connector** (`c`) - Connect shapes with orthogonal or staircase routing
- **Diamond** (`w`), **Circle** (`o`), **Parallelogram** (`l`), **Subroutine** (`u`),
  **Cylinder** (`k`), **Hexagon** (`x`), **Trapezoid** (`z`) - Drag to create
- **Figlet** (`g`) - Generate ASCII art banners with live preview

Every creation tool returns to the select tool when its gesture completes, so
the next action is always a selection action. Tool bar items at the top of the
screen are clickable — click a label to activate that tool (including on
wrapped tool bars on narrow terminals).

### Shapes as Objects
- Multiple border styles (single, double, rounded, ASCII, heavy)
- Foreground/background colors and fill characters
- Drop shadows — a dim offset copy that follows the shape's silhouette and
  paints over shapes beneath it in stacking order (toggle with `h` or in the
  object inspector)
- Four default connection points per shape (see Connection points below)
- Stacking order (bring to front / send to back with `[` / `]`)
- Groups for unified movement (`Shift+G` / `Shift+U`); moving a lassoed group
  carries its connectors and labels along
- Resize by dragging the corner handle (`◆`, or `+` in ASCII mode)
- Pencil strokes become objects when lassoed (see Freehand Tools)

### Connectors
- Orthogonal and staircase routing with automatic pathfinding around obstacles
- Arrow heads (start and/or end) and line styles (solid, dashed, dotted)
- Connectors follow their shapes when moved, including mermaid-imported
  diagrams with pre-computed routes
- In select mode: click a line to select it, drag endpoints (`o`) to
  re-attach, or **drag any corner to reshape the route**. Every corner of a
  selected connector is a grabbable handle (marked `+`): stored waypoints
  move directly, and router-computed bends are captured as waypoints on
  grab — so even auto-routed connectors can be reshaped by hand. Double-click
  the bare line to add a waypoint. Each drag is one undo step, and moved
  corners persist in saved files.

### Object Inspector

With a shape (or connector) selected, press `s` to open the object
inspector — a Monodraw-style panel placed beside the inspected object so it
doesn't cover it. Click a row to move the cursor to it, `↑`/`↓` to navigate,
`←`/`→` to adjust, Enter on a row the panel doesn't act on to close, `m` for
move mode (or drag the title row) to reposition the panel, and a click
outside to dismiss. Every adjustment is a single undo step.

The shape panel edits: **fill character**, **border style**, **foreground /
background colour**, **shadow**, **text alignment**, and the **per-side
connection point counts** (see Connection points). For figlet banners it also
lists the **available figlet fonts** — picking one regenerates the banner
from its source text and resizes the shape to fit.

The connector panel edits: **line style**, **arrow start / end**, **router**
(orthogonal ↔ staircase), the inline **label** (Enter starts typing; Esc
confirms), and a **delete** row.

### Connector labels

Connectors can carry an inline label — text that renders on the connector
route itself (the way mermaid-ascii labels its edges). Labels are edited in
the connector panel of the object inspector:

1. **Draw the connector** with the connector tool (`c`): drag between two
   connection points (the dots on a shape edge).
2. **Select the line**: switch to the select tool (`v` is already active
   after a drag ends) and click the connector's route. The selected line is
   redrawn in the selection colour with `o` markers at its endpoints.
3. **Open the connector panel**: press `s`. A panel opens beside the line
   listing its line style, arrow heads, router and **label** (row 4), plus a
   delete row.
4. **Type the label**: move to the label row (↓, or click it with the mouse
   — a click inside the panel moves the cursor to the row under it) and
   press Enter. The row becomes an inline text field with a block caret;
   type the label (arrows move the caret, backspace deletes). Enter or Esc
   applies it — Esc confirms the edit rather than cancelling, so the panel
   stays open and the label renders on the route immediately.
5. **Edit or clear later**: select the line again, press `s`, re-enter the
   label row; an empty buffer applies as no label. Every applied label is a
   single undo step (`Ctrl+Z` walks it back).

Labels persist in `.tdraw` saves and in exports. A single-line label sits
inline on the longest straight run of the route; a label that cannot fit
there stacks above the middle of the route instead.

### Connection points
Connectors attach to per-shape connection points, drawn as grabbable dots
while the connector tool is active. There are four ways to create them:

- **Defaults** — every shape starts with four points, one at the middle of
  each side (`EnsureDefaultConnections`)
- **Object inspector** — with a shape selected, press `s` and adjust the
  per-side point counts (←/→ on a side row): points are spread evenly along
  that side, and connectors on removed points are dropped
- **Mermaid import** — imported diagrams spread extra points per side where
  the source diagram needs them
- **Ad-hoc (anywhere you want)** — with the connector tool (`c`),
  **Shift+click** (Alt+click works too) on or near a shape places a new
  point snapped onto its outline — the nearest edge, following slanted edges
  like a hexagon's or trapezoid's — and starts a connector from it
  immediately, so one gesture adds the point and draws the line. A plain
  click on the point grabs it like any other

Removing a point: in select mode, **Shift+click (or Alt+click) directly on a
point marker** removes it, along with the connectors attached to it. The four
default side-centre points can be removed this way too; they come back by
resetting the side's count in the object inspector. Ad-hoc points are part of
the shape and persist in `.tdraw` saves.

### Mermaid Import

tdraw imports [mermaid](https://mermaid.js.org) diagrams as editable shape
and connector objects:

- Press `i` to open the Import Mermaid dialog (a multi-line source editor),
  or pass a `.mmd` / `.mermaid` file on the command line
- Supported diagram types: **flowchart** (TD/TB/LR/RL and friends, including
  the `[[subroutine]]`, `{{hexagon}}`, `((circle))`, `[/parallelogram/]`
  node shapes), **sequence**, and **architecture** diagrams
- Layout follows mermaid's own algorithms (layered ranking, port spreading,
  orthogonal track routing), and imported connectors keep their computed
  routes verbatim — but they remain fully editable objects afterwards
- After importing, the document is untitled: `Ctrl+S` prompts for a save-as
  name pre-filled from the source's base name (`diagram.mmd` →
  `diagram.tdraw`), so the mermaid source is never overwritten. The status
  bar shows the import source until you save.

### Export Without the TUI

```
tdraw --export <file>     render a .tdraw or .mmd file to plain text and exit
tdraw --export --ascii    flatten the export to pure ASCII (no unicode glyphs)
tdraw --export mywork.tdraw -o mywork.txt
```

The command-line export uses the same rendering pipeline as the in-app
`Ctrl+E` export, so output matches byte-for-byte.

### Text Editing
- Double-click any shape to type text inside it, with a visible block cursor
- Text is centered dynamically while you type (left/center/right via `Ctrl+L`)
- FIGlet banners can be re-edited by double-clicking them
- All text input (shapes, figlet, filename dialogs) shows a cursor

### Drawing Modes
- Press `m` to toggle between **extended** (Unicode box-drawing) and
  **pure ASCII** (32–127 only) glyph modes, like Monodraw
- The status bar shows the current mode (`ascii` / `ext`)

### Undo/Redo
- Every gesture (draw, fill, move, resize, connector edit, delete, figlet,
  text editing) is a single undo step
- `Ctrl+Z` / `Ctrl+Y`, up to 100 levels deep

### Dialogs
- Save, open, and export prompts appear as centered modal pop-ups with an
  inline text cursor; the arrow keys (and `Home` / `End`) move it, `Backspace`
  and `Del` cut at the caret
- The Import Mermaid dialog is a multi-line editor: arrow keys move the caret
  across lines, `Ctrl+J` breaks the line at the caret
- Quitting with unsaved changes raises a confirmation modal

## Usage

```
usage:
  tdraw [file]           start with a new or existing drawing
  tdraw --export <file>  render <file> to plain text and exit, without
                         starting the TUI (.tdraw and .mmd files)
  tdraw --ascii          flatten the drawing to pure ASCII (companion of
                         --export; also sets the drawing mode in the TUI)
  tdraw -o <path>        with --export: write the export to <path>
  tdraw --help, -h       show usage
  tdraw --version, -v    print version and exit
```

- `tdraw` — start with a new, empty drawing
- `tdraw mywork.tdraw` — load that file on startup; `Ctrl+S` saves back to it
- `tdraw diagram.mmd` — import a mermaid diagram (the document starts
  untitled; `Ctrl+S` prompts for a new name, the `.mmd` stays untouched)
- If the given file does not exist (or can't be read), tdraw asks whether to
  create a new file with that name
- See [Export Without the TUI](#export-without-the-tui) for headless use

## Building

```bash
go build ./cmd/tdraw
# or
make build
```

## Testing

```bash
go test ./...
```

## Keyboard Shortcuts

### Tools
| Key | Tool | Key | Tool |
|-----|------|-----|------|
| `v` | Select | `f` | Fill |
| `r` | Rectangle | `c` | Connector |
| `t` | Text | `w` | Diamond |
| `p` | Pencil | `o` | Circle |
| `e` | Eraser | `l` | Parallelogram |
| `g` | Figlet | `u` | Subroutine |
| `k` | Cylinder | `x` | Hexagon |
| `z` | Trapezoid | `?` | Help overlay |

### Select Mode
- **Drag** — move shape(s); **drag corner handle** — resize
- **Double-click** — edit text (or figlet source)
- **Shift+click** — toggle a shape in/out of the selection (Alt+click works too; drag on empty canvas rubber-bands)
- **Shift+click on a connection-point dot** — remove the point and its
  connectors (see Connection points above)
- **Click a line** — select connector; **drag endpoint/line** — re-attach / re-route
- **Lasso a drawing** — the marquee also selects the connectors inside it, so
  copying, deleting and moving the selection carries the lines with it. A line
  the marquee only crosses keeps its own selection. Lasso selections get an
  animated marching-ants bounding box (`+` corners) that spans the whole
  selection — lassoing a single member of a group selects and boxes the whole
  group. A plain click highlights the selection (and expands to its group)
  without the animation; pastes land highlighted, not animated.
- **`[` / `]`** — send to back / bring to front
- **`b` / `h`** — cycle border style / toggle shadow on the selection
- **`Del`** — delete selection
- **`Shift+G` / `Shift+U`** — group / ungroup
- **`Ctrl+C` / `Ctrl+V`** — copy / paste the selection. The paste lands two
  cells from the original as **one group**: every object gets a fresh ID and
  keeps its attributes (content, colors, border, freehand cells, connection
  points), and a copied connector is re-anchored to the pasted shapes. The
  paste is selected, so it can be dragged straight away, and `Shift+U`
  dissolves that group alone. Copying with nothing selected clears the
  clipboard. The clipboard lives in the process: it is not the system
  clipboard and does not survive quitting tdraw. (`Ctrl+C` used to quit as
  well — `q` still does.)
- **`Shift+F`** — focus mode: hides every shape outside the selection (group
  members of a selected shape stay visible), along with the connectors and
  labels that touch a hidden shape; press again to restore everything
- **Object inspector (`s`)** — click a row to move the cursor to it, drag its
  title row to move the panel (or `m` for move mode); Enter on a row it does
  not act on, or a click outside the panel, closes it

### Files & Editing
- `Ctrl+S` / `Ctrl+O` / `Ctrl+E` — save / open / export (modal prompts; arrow
  keys move the caret in the name field)
- `Ctrl+Shift+S` — save as (prompts for a name even when the document
  already has one)
- `Ctrl+Z` / `Ctrl+Y` — undo / redo
- `Ctrl+L` — redraw the screen (clears garbled terminal output and repaints
  the whole frame; while a text box is being edited it cycles the alignment
  instead); `Esc` — exit any mode to select

### Freehand Tools
- `,` / `.` — step the drawing character toward the denser / lighter end of the
  cycle `█ ▓ ▒ ░ # * = ~ .` (it wraps at both ends); the status bar names the
  selected character and its place in the cycle. The keys work from any tool,
  not just the pencil and fill: both freehand tools step together
- Lasso (or click) pencil marks with the select tool and they become a
  **drawing object**: it moves, groups, deletes and casts a shadow like any
  other shape, and the object inspector (`s`) edits the character its cells
  are drawn with
- Click a shape with fill to paint its interior; click empty canvas to flood the
  area around the pointer, which stops at shape outlines

### Navigation & View
- Arrow keys / `PgUp` / `PgDn` — scroll; **Home** — reset viewport
- Mouse wheel and click support
- `Ctrl+L` — force a full repaint, for when the terminal output is garbled
- `m` — toggle pure-ASCII / extended glyph mode
- `q` — quit (confirmation modal if the document is dirty); while a text box
  is being edited `Ctrl+C` still quits

### Figlet Tool
1. Press `g`, click where the banner goes — a dashed placeholder appears
2. Type; the banner previews live and re-renders on `Tab` (font cycle)
3. `Enter` places it and returns to the select tool, `Esc` cancels;
   double-click it later to re-edit its text

The composer is an ordinary text field: the arrow keys and `Home`/`End` move
the caret, `Backspace`/`Del` cut at it, and pasted or quickly typed text is
inserted whole, so a banner's spaces can be edited like any other character.
While composing, **clicking anywhere accepts the text** — the banner is
generated at its anchor, the app returns to the select tool, and the click
selects whatever it landed on. Re-editing a banner (double-click) cuts and
types with the same live preview: the original banner hides while you edit,
so the preview shows exactly what `Enter` will produce.

**Fonts.** tdraw ships five built-in fonts (Standard, Small, Big, Shadow,
Banner3) and also discovers the fonts installed on your system: homebrew's
figlet (`/opt/homebrew/share/figlet`), `/usr/local/share/figlet`,
`/usr/share/figlet`, or whatever `$FIGLET_FONTDIR` points at. `.flf` font
files are parsed in pure Go (no figlet binary needed) with real kerning and
smushing — output matches the `figlet` tool closely. Cycle fonts with `Tab`
in the composer, or pick one from the object inspector for an existing
banner (the font list pages with `PgUp`/`PgDn`).

## Architecture

```
tdraw/
├── cmd/tdraw/           # Bubble Tea app, modals, help overlay
├── internal/
│   ├── model/           # Core data types (shapes, connectors, documents)
│   ├── canvas/          # Cell grid and viewport
│   ├── render/          # ASCII rendering engine
│   ├── tools/           # All 15 drawing tools
│   ├── connector/       # Pathfinding algorithms
│   ├── mermaid/         # Mermaid parser and layout engine
│   ├── textrender/      # Text layout and alignment
│   ├── fileio/          # Save/load/export (.tdraw JSON, plain text)
│   ├── history/         # Snapshot-based undo/redo
│   └── figlet/          # FIGlet banner generation (+ system font loading)
└── docs/
    ├── PLAN.md          # Milestone tracker
    └── REQUIREMENTS.md  # Feature requirements
```

The native `.tdraw` format is JSON that preserves every object property
(position, size, border, colors, connection points, connectors, waypoints,
groups), so a saved drawing round-trips losslessly. Export flattens the
whole canvas — shapes, connectors, and freehand drawing — to plain text.

## Dependencies

- `github.com/charmbracelet/bubbletea` — TUI framework
- `github.com/charmbracelet/lipgloss` — styling
- `github.com/charmbracelet/bubbles` — TUI components
- `github.com/google/uuid` — UUID generation
- `github.com/mattn/go-runewidth` — Unicode width calculation

## License

MIT License

## Acknowledgments

Inspired by [Monodraw](https://monodraw.helftone.com) for macOS.