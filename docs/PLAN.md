# tdraw Build Plan

Single source of truth for milestone status.

## Milestones

| ID | Name | Status | Agent | Dependencies |
|----|------|--------|-------|-------------|
| M0 | Project Skeleton + Core Types | IN_PROGRESS | Coordinator | — |
| M1 | Canvas + Viewport + Scrolling | PENDING | Worker A | M0 |
| M2 | Shape Rendering + Rectangle Tool | PENDING | Worker B | M0, M1 |
| M3 | Text Boxes + Text Editing | PENDING | Worker C | M0, M2 |
| M4 | Connectors + Connection Points | PENDING | Worker A | M2 |
| M5 | Pencil + Eraser + Fill | PENDING | Worker B | M1 |
| M6 | Groups + Alignment + Focus Mode | PENDING | Worker C | M2, M3 |
| M7 | File I/O + Text Export | PENDING | Worker A | M2, M4 |
| M8 | Undo/Redo + Clipboard | PENDING | Worker B | M2, M5 |
| M9 | UI Polish + Keybindings + Help | PENDING | Worker C | M2-M8 |
| M10 | FIGlet + Advanced Shapes | PENDING | Worker A | M2 |
| M11 | Integration + Verification | PENDING | Verifier | M0-M10 |

## Status Legend
- PENDING: Not started
- IN_PROGRESS: Being worked on
- REVIEW: Awaiting verification
- DONE: Verified and committed