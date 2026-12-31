---
title: tdraw
style: dark-lead
size: 120x52
---

<!-- tpres layout=title transition=fade dur=1500 -->
# tdraw

Diagrams. In ASCII. In your terminal.

---

<!-- tpres transition=black dur=700 -->
## One file in.

<!-- tpres anim=typewriter dur=4000 delay=500 -->
```
$ cat examples/mermaid-complex-system.mmd

flowchart TB
  User((User)) --> LB[Load Balancer]

  LB --> WebApp1[Web Server 1]
  LB --> WebApp2[Web Server 2]
  LB --> WebApp3[Web Server 3]

  WebApp1 --> Gateway[API Gateway]
  WebApp2 --> Gateway
  WebApp3 --> Gateway

  Gateway --> Auth[[Auth Service]]
  Gateway --> RateLimiter{{Rate Limiter}}

  RateLimiter --> Check{Under Limit?}
  ...
```

---

<!-- tpres transition=cut notes=Let it land for a beat. This is the whole pitch. -->
## A diagram out.

```
                                                    ─────────
                                                    /       \
                                                  /           \
                                                 /             \
                                                 |    User     |
                                                 |             |
                                                 |             |
                                                  \           /
                                                    \       /
                                                    ─────────
                                                        │
                                                        │
                                                        │
                                                        ▼
                                                ┌───────┴───────┐
                                                │               │
                                                │ Load Balancer │
                                                │               │
                                                └───────────────┘
                                                      │ │ │
                                                      │ │ │
                                      ┌───────────────┘ │ │
                                      │                 │ └───────────────┐
                                      ▼                 ▼                 ▼
                              ┌───────┴──────┐  ┌───────┴──────┐  ┌───────┴──────┐
                              │              │  │              │  │              │
                              │ Web Server 1 │  │ Web Server 2 │  │ Web Server 3 │
                              │              │  │              │  │              │
                              └──────────────┘  └──────────────┘  └──────────────┘
                                      │                 │                 │
                                      │                 │                 │
                                      └───────────────┐ │                 │
                                                      │ │ ┌───────────────┘
                                                      ▼ ▼ ▼
                                                 ┌────┴─┴─┴────┐
                                                 │             │
                                                 │ API Gateway │
                                                 │             │
                                                 └─────────────┘
                                                       │ │
                                              ┌────────┘ │
                                              │          │
                                              │          ▼
                                              │   ┌──────┴─────┐
                                              │  /              \
                                              │ /  Rate Limiter  \
                                              │  \              /
                                              │   └────────────┘
```

---

<!-- tpres transition=slide-left dur=350 -->
## Flowchart. Sequence. Architecture.

- every node shape — [[subroutine]], {{hexagon}}, ((circle)), [(cylinder)], [/parallelogram/]
- TD / TB / LR / RL layouts follow mermaid's own ranking and routing
- sequence lifelines, architecture clusters — every imported route stays an editable object

```
╭────────────────────────────────────────────╮
│  Cloud Edge                                │
│                                            │
│                                            │
│                          ╭─────────────╮   │
│                          ├─────────────┤   │
│                          │  KV Cache   │   │
│                          │             │   │
│                          ╰─────────────╯   │
│                                 ▲          │
│                                 │          │
│                                 │          │
│                                 │          │
│  ─────────────────       ╔══════╩══════╗   │
│  /               \       ║             ║   │
│ /     Gateway     \─────▶╣   Worker    ║   │
│  \               /       ║             ║   │
│  ─────────────────       ╚═════════════╝   │
│                                 │          │
│                                 │          │
│                                 │          │
│                                 ▼          │
│                          ╭──────┴──────╮   │
│                          ├─────────────┤   │
│                          │ Primary DB  │   │
│                          │             │   │
│                          ╰─────────────╯   │
│                                            │
╰────────────────────────────────────────────╯
```

---

<!-- tpres transition=wipe dur=300 notes=Real headless export — tdraw --export examples/sequence.mmd, byte for byte. -->
## Sequence, too.

```
╭─────────────╮                   ┌─────────────┐                   ┌─────────────┐
│             │                   │             │                   │             │
│    User     │                   │   Web App   │                   │ Billing API │
│             │                   │             │                   │             │
╰─────────────╯                   └─────────────┘                   └─────────────┘
       │                                 │                                 │

       │                                 │                                 │
       ────────── Confirm order ─────────▶
       │                                 │                                 │
                                         ────────── POST /charges ─────────▶
       │                                 │                                 │
                                         ◀ ─ ─ ─ ─ ─  201 Paid ─ ─ ─ ─ ─ ─ ─
       │                                 │                                 │
       ◀ ─ ─ ─ ─  Receipt ready  ─ ─ ─ ─ ─
       │                                 │                                 │

       │                                 │                                 │
```

<!-- tpres anim=slide-in dur=300 -->
`tdraw --export examples/sequence.mmd` — lifelines, dashed returns, labels on the arrows. One command, no TUI.

---

<!-- tpres transition=wipe dur=300 -->
## Every shape is an object.

<!-- tpres anim=slide-in dur=250 -->
FILL characters · BORDER styles · FG / BG colors

<!-- tpres anim=slide-in dur=250 delay=200 -->
SHADOWS · stacking order · text alignment

<!-- tpres anim=slide-in dur=250 delay=400 -->
CONNECTION POINTS, per side — the counts live in the panel

<!-- tpres anim=slide-in dur=250 delay=600 -->
figlet banners list every system font — pick one, it regenerates

<!-- tpres anim=fade-in dur=400 delay=900 -->
**Press s beside any shape — the inspector opens next to it, Monodraw-style.**

<!-- tpres anim=fade-in dur=500 delay=1300 -->
```
 ┌─────────────────────┐  ╭──────────────────────────────────────────────────────────╮
 │                     │  │  Inspector — rect shape 23x8 at (8,5)                    │
 │                     │  │ ─────────────────────────────────────────────────────────│
 │         API         │  │ ▸ fill            " "                                    │
 │                     │  │   border          single                                 │
 │                     │  │   fg colour       default                                │
 │                     │  │   bg colour       default                                │
 └─────────────────────◆  │   shadow          off                                    │
                          │   align           center                                 │
                          │  connection points (connector tool attaches here)        │
                          │     top           1                                      │
                          │     right         1                                      │
                          │     bottom        1                                      │
                          │     left          1                                      │
                          │  ↑↓ row · pgup/pgdn page · ←→ adjust · enter pick/close  │
                          │  m move panel · esc close                                │
                          ╰──────────────────────────────────────────────────────────╯
```

---

<!-- tpres transition=morph dur=500 -->
## Connectors.

<!-- tpres id=hero anim=fade-in dur=400 x=10 y=75 w=60 -->
**Grab anything. Move everything.**

<!-- tpres anim=slide-in dur=300 delay=300 -->
- drag ANY CORNER of a selected connector — router-computed bends become waypoints on grab
- double-click the bare line to add a waypoint; every drag is one undo step
- orthogonal and staircase routing, pathfinding around obstacles

<!-- tpres anim=fade-in dur=400 delay=700 -->
```
    ┌───────────────┐
    │               │
    │               │
    │               │o─────────────────────+
    │               │                      │
    │               │                      │
    └───────────────┘                      │
                                           │
                                           │
                                           │
                                           │┌───────────────┐
                                           ││               │
                                           ││               │
                                           +o               │
                                            │               │
                                            │               │
                                            └───────────────┘
 Select* | ext | 43,7 | shapes:2 | conn 1 waypoints |
```

---

<!-- tpres transition=morph dur=500 -->
## Lasso everything.

<!-- tpres id=hero x=40 y=55 w=50 -->
**Grab anything. Move everything.**

<!-- tpres anim=slide-in dur=300 -->
- the marquee grabs the connectors inside it — labels and all
- Ctrl+C / Ctrl+V — a pasted connector re-anchors to the pasted shapes
- Shift+G / Shift+U to group; a lassoed group moves as one

---

<!-- tpres transition=slide-left dur=350 notes=Two real frames, one 150 ms tick apart. The dashes crawl. -->
## Watch it march.

```
   +──  ──  ──  ──  ──  ──  ──  ──  ──  ──  ──  ─+
   │┌───────────────┐                            │
   ││               │                            │
    │               │
    │               │o─────────+
   ││               │          │                 │
   ││               │          │                 │
    └───────────────◆          │
                               │
   │                           │┌───────────────┐│
   │                           ││               ││
                               ││               │
                               +o               │
   │                            │               ││
   │                            │               ││
                                └───────────────┘
   +──  ──  ──  ──  ──  ──  ──  ──  ──  ──  ──  ─+
 Select* | ext | 52,22 | shapes:2 | sel rect @(4,4) 17x7 |
```

<!-- tpres anim=fade-in dur=300 delay=700 -->
```
   +─  ──  ──  ──  ──  ──  ──  ──  ──  ──  ──  ──+
   │┌───────────────┐                            │
    │               │
    │               │
   ││               │o─────────+                 │
   ││               │          │                 │
    │               │          │
    └───────────────◆          │
   │                           │                 │
   │                           │┌───────────────┐│
                               ││               │
                               ││               │
   │                           +o               ││
   │                            │               ││
                                │               │
                                └───────────────┘
   +─  ──  ──  ──  ──  ──  ──  ──  ──  ──  ──  ──+
 Select* | ext | 52,22 | shapes:2 | sel rect @(4,4) 17x7 |
```

---

<!-- tpres transition=tte:matrix dur=800 -->
## Banners. 160+ system fonts.

<!-- tpres anim=fade-in dur=400 -->
```
   · · · · · · · · · · · · · · · · · · · · · · · · · · · · · · ··
    ########### ########    #########        #      #         #
   ·     #      #       #   #        #      # #     #    #    # ·
         #      #        #  #        #     #   #    #    #    #
   ·     #      #        #  #########     #     #   #  #   #  # ·
         #      #        #  #       #    #       #  ##       ##
   ·     #      #       #   #        #  ########### #         # ·
         #      ########    #         #          #  #         #█
   · · · · · · · · · · · · · · · · · · · · · · · · · · · · · · ··
Figlet font: Big (type text, Enter to generate)
```

- press g — type with a live preview; Enter stamps the banner
- Tab cycles fonts — five built-ins plus every system .flf (218 on this machine)
- pure-Go font parser — real kerning, real smushing, matches figlet(1)

---

<!-- tpres transition=wipe dur=300 notes=Builtin Big above, system .flf below — Tab reaches every one of them. -->
## Tab. Tab. Tab.

**Built-in — `Big`:**

```
    ########### ########    #########        #      #         #
         #      #       #   #        #      # #     #    #    #
         #      #        #  #        #     #   #    #    #    #
         #      #        #  #########     #     #   #  #   #  #
         #      #        #  #       #    #       #  ##       ##
         #      #       #   #        #  ########### #         #
         #      ########    #         #          #  #         ◆
Generated "TDRAW" banner (font: Big)
```

**Homebrew — `poison`, one of 218 system fonts:**

```
    @@@@@@@  @@@@@@@   @@@@@@@    @@@@@@   @@@  @@@  @@@
    @@@@@@@  @@@@@@@@  @@@@@@@@  @@@@@@@@  @@@  @@@  @@@
      @@!    @@!  @@@  @@!  @@@  @@!  @@@  @@!  @@!  @@!
      !@!    !@!  @!@  !@!  @!@  !@!  @!@  !@!  !@!  !@!
      @!!    @!@  !@!  @!@!!@!   @!@!@!@!  @!!  !!@  @!@
      !!!    !@!  !!!  !!@!@!    !!!@!!!!  !@!  !!!  !@!
      !!:    !!:  !!!  !!: :!!   !!:  !!!  !!:  !!:  !!:
      :!:    :!:  !:!  :!:  !:!  :!:  !:!  :!:  :!:  :!:
       ::     :::: ::  ::   :::  ::   :::   :::: :: :::
       :     :: :  :    :   : :   :   : :    :: :  : :
                                                       ◆
Generated "TDRAW" banner (font: poison)
```

---

<!-- tpres transition=slide-up dur=400 -->
# SHADOWS

<!-- tpres anim=fade-in dur=500 delay=200 -->
A dim offset copy that follows the shape's silhouette — painted over whatever is beneath it, in stacking order.

<!-- tpres anim=fade-in dur=500 delay=600 -->
Toggle with h. Depth, in 32 columns.

<!-- tpres anim=fade-in dur=500 delay=1000 -->
```
         ┌───────────────────────────┐
         │▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓│┐
         │▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓││
         │▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓││
 ┌───────│▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓││
 │███████│▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓││
 │███████│▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓▓││
 │███████└───────────────────────────◆│
 │████████└───────────────────────────┘
 │███████████████████████████│
 │███████████████████████████│
 └───────────────────────────┘
```

---

<!-- tpres transition=tte:vhstape dur=900 notes=Same diagram, same renderer — the m key flips glyph mode. -->
## Pure ASCII. Same diagram.

```
                                                    ---------
                                                    /       \
                                                  /           \
                                                 /             \
                                                 |    User     |
                                                 |             |
                                                 |             |
                                                  \           /
                                                    \       /
                                                    ---------
                                                        |
                                                        |
                                                        |
                                                        v
                                                +-------+-------+
                                                |               |
                                                | Load Balancer |
                                                |               |
                                                +---------------+
                                                      | | |
                                                      | | |
                                      +---------------+ | |
                                      |                 | +---------------+
                                      v                 v                 v
                              +-------+------+  +-------+------+  +-------+------+
                              |              |  |              |  |              |
                              | Web Server 1 |  | Web Server 2 |  | Web Server 3 |
                              |              |  |              |  |              |
                              +--------------+  +--------------+  +--------------+
                                      |                 |                 |
                                      |                 |                 |
                                      +---------------+ |                 |
                                                      | | +---------------+
                                                      v v v
                                                 +----+-+-+----+
                                                 |             |
                                                 | API Gateway |
                                                 |             |
                                                 +-------------+
                                                       | |
                                              +--------+ |
                                              |          |
                                              |          v
                                              |   +------+-----+
                                              |  /              \
                                              | /  Rate Limiter  \
                                              |  \              /
                                              |   +------------+
```

---

<!-- tpres transition=slide-left dur=350 -->
## No TUI required.

```bash
tdraw --export diagram.mmd          # any .mmd or .tdraw to plain text
tdraw --export --ascii work.tdraw   # flatten to pure ASCII
tdraw --export work.tdraw -o out.txt
```

<!-- tpres anim=slide-in dur=300 -->
The same pipeline as the in-app Ctrl+E export — byte-for-byte identical.

<!-- tpres anim=slide-in dur=300 delay=250 -->
**Measured on this machine: 10 ms per headless export.**

---

<!-- tpres layout=title transition=black dur=1200 -->
# tdraw

version 0.4.5 · Go + Bubble Tea · Monodraw-inspired

http://umbrel.local:8085/juan/tdraw

---

<!-- tpres layout=blank transition=fade dur=800 notes=Press q to quit. That's the whole app. That's the whole deck. -->
q