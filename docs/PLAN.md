# tdraw Build Plan

Single source of truth for milestone status.

## Milestones

| ID | Name | Status | Agent | Dependencies |
|----|------|--------|-------|-------------|
| M0 | Project Skeleton + Core Types | DONE | Coordinator | — |
| M1 | Canvas + Viewport + Scrolling | DONE | Worker A | M0 |
| M2 | Shape Rendering + Rectangle Tool | DONE | Worker B | M0, M1 |
| M3 | Text Boxes + Text Editing | DONE | Worker C | M0, M2 |
| M4 | Connectors + Connection Points | DONE | Worker A | M2 |
| M5 | Pencil + Eraser + Fill | DONE | Worker B | M1 |
| M6 | Groups + Alignment + Focus Mode | DONE | Worker C | M2, M3 |
| M7 | File I/O + Text Export | DONE | Worker A | M2, M4 |
| M8 | Undo/Redo + Clipboard | DONE | Worker B | M2, M5 |
| M9 | UI Polish + Keybindings + Help | DONE | Worker C | M2-M8 |
| M10 | FIGlet + Advanced Shapes | DONE | Worker A | M2 |
| M11 | Integration + Verification | IN_PROGRESS | Verifier | M0-M10 |

## Status Legend
- PENDING: Not started
- IN_PROGRESS: Being worked on
- REVIEW: Awaiting verification
- DONE: Verified and committed

## Current Status (2026-12-23)

**Completed:**
- M0: Project skeleton with Go module, dependencies, directory structure
- M1: Canvas with viewport, scrolling, coordinate transforms (44 tests, 87.4% coverage)
- M2: Shape rendering with CellBuffer, Renderer, RectTool, SelectTool (77 tests)
- M3: Text boxes with TextTool, text editing, alignment (55 tests)
- M4: Connectors with orthogonal/staircase routing, ConnectorTool
- M5: Pencil, Eraser, Fill tools with freehand drawing
- M6: Groups, alignment guides, focus mode, multi-select
- M7: File I/O with save/load (.tdraw JSON), text export, Ctrl+S/O/E keybindings
- M8: Undo/Redo history system with command pattern, Ctrl+Z/Y keybindings
- M9: UI Polish with help overlay (? key), comprehensive keybindings
- M10: FIGlet with 5 fonts, advanced shapes (diamond, circle, parallelogram)

**In Progress:**
- M11: Integration + Verification

**Test Status:** All tests passing (130+ tests across 10 packages)

**Code Stats:** ~12,000 lines of Go code across 14 packages