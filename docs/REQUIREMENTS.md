# tdraw Requirements

## Functional Requirements

### FR-DRAW: Drawing Tools
- FR-DRAW-01: Pencil tool — freehand cell drawing with mouse drag
- FR-DRAW-02: Eraser tool — erase cells back to space
- FR-DRAW-03: Bucket fill — flood-fill contiguous region with character/color
- FR-DRAW-04: Color picker — select foreground/background color
- FR-DRAW-05: Line tool — orthogonal and staircase lines between points

### FR-SHAPE: Shape Objects
- FR-SHAPE-01: Rectangle tool — click-drag to create rect shapes
- FR-SHAPE-02: Shapes are objects with position, size, border style, colors
- FR-SHAPE-03: Border styles: None, Single, Double, Rounded, ASCII, Heavy
- FR-SHAPE-04: Shape properties: fill character, foreground/background color, shadow
- FR-SHAPE-05: Shapes can be selected, moved, resized, deleted
- FR-SHAPE-06: Additional shape types: diamond, circle, parallelogram

### FR-TEXT: Text Features
- FR-TEXT-01: Text box shapes with editable content
- FR-TEXT-02: Text alignment: left, center, right
- FR-TEXT-03: Border toggle on/off for text shapes
- FR-TEXT-04: Auto-resize shape to fit text content
- FR-TEXT-05: FIGlet banner generation (at least 5 fonts)

### FR-CONNECT: Connectors
- FR-CONNECT-01: Connection points on shapes (auto: Top/Right/Bottom/Left)
- FR-CONNECT-02: Custom connection points with offsets
- FR-CONNECT-03: Connector tool — click source point, drag to target
- FR-CONNECT-04: Orthogonal pathfinding between connection points
- FR-CONNECT-05: Connectors follow shapes when moved
- FR-CONNECT-06: Arrow heads (start/end)
- FR-CONNECT-07: Line styles: solid, dashed, dotted
- FR-CONNECT-08: Labels on connectors

### FR-GROUP: Groups and Organization
- FR-GROUP-01: Multi-select shapes (shift-click or drag-select)
- FR-GROUP-02: Group selected shapes — move as unit
- FR-GROUP-03: Ungroup
- FR-GROUP-04: Alignment guides (snap to edges/centers)
- FR-GROUP-05: Focus mode — hide non-selected shapes

### FR-FILE: File Operations
- FR-FILE-01: Save in native .tdraw format (JSON, full object properties)
- FR-FILE-02: Load .tdraw format
- FR-FILE-03: Export as plain text (flatten all layers)
- FR-FILE-04: Auto-save prompt on exit if dirty

### FR-UNDO: Undo/Redo
- FR-UNDO-01: Full undo/redo support (Ctrl+Z / Ctrl+Y)
- FR-UNDO-02: One undo entry per gesture (not per keypress)
- FR-UNDO-03: Stack depth limit (1000 commands)

### FR-UI: User Interface
- FR-UI-01: Tool palette sidebar
- FR-UI-02: Status bar with coordinates, tool name, hints
- FR-UI-03: Keybinding help overlay (?)
- FR-UI-04: Single-key tool switching (like Monodraw)
- FR-UI-05: Mouse support (click, drag, scroll, double-click)
- FR-UI-06: Terminal resize handling
- FR-UI-07: Dark mode detection

### FR-CLIP: Clipboard
- FR-CLIP-01: Copy selected shapes (Ctrl+C)
- FR-CLIP-02: Paste shapes with offset (Ctrl+V)
- FR-CLIP-03: Copy text export to clipboard

## Non-Functional Requirements

- NFR-01: Single binary, no runtime dependencies
- NFR-02: Works in any terminal (no special protocols required)
- NFR-03: Smooth rendering at 30+ FPS during drags
- NFR-04: Support 100+ shapes without lag
- NFR-05: Canvas supports negative coordinates (infinite in all directions)