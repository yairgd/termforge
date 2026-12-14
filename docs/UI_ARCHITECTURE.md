---
description: Architecture of the termforge terminal UI, including widgets, layouts, canvas, grid, rendering, focus, and event handling.
---

# UI Architecture

This document covers the termforge presentation layer: the widget system, split-tree layout, canvas and grid abstractions, rendering pipeline, focus management, and event handling.

**Companion docs:** [WINDOW_MANAGEMENT.md](WINDOW_MANAGEMENT.md) · [RENDERING.md](RENDERING.md) · [INPUT.md](INPUT.md) · [COMMAND_SYSTEM.md](COMMAND_SYSTEM.md)

For the same widget system carrying a real domain, see how
[gdbforge](https://yairgd.github.io/gdbforge/) — the terminal debugger termforge was
extracted from — arranges source, console, threads and breakpoints panes in its
[UI architecture document](https://yairgd.github.io/gdbforge/UI_ARCHITECTURE/).

---

## Table of contents

- [Design goals](#design-goals)
- [Widget system](#widget-system)
- [Widget tree and nodes](#widget-tree-and-nodes)
- [Layout engine](#layout-engine)
- [Canvas abstraction](#canvas-abstraction)
- [Grid abstraction](#grid-abstraction)
- [Rendering pipeline](#rendering-pipeline)
- [Focus management](#focus-management)
- [Key-sequence bindings](#key-sequence-bindings)
- [Event handling](#event-handling)
- [App lifecycle](#app-lifecycle)
- [Existing widgets](#existing-widgets)

---

## Design goals

termforge exists to answer one question: **how do application models compose, draw, and receive input in a terminal?**

Design goals:

1. **Local coordinates** — widgets never compute global screen positions.
2. **Single draw path** — Widget → Canvas → Grid → tcell.
3. **Composable layout** — binary split tree, not hard-coded pane IDs.
4. **Thin widgets** — widgets are views; domain state lives in application models.
5. **Contained backend** — tcell is confined to `Grid` and the event types. Aspiration, not yet reached: `tcell.Event` and `tcell.Style` still appear in the `Widget` interface.
6. **On-demand views** — widgets are created when the user displays a model; model lifetime is independent of widget lifetime.

---

## Widget system

Widgets are **views**. They display application models and handle local input; they do not own business logic and never communicate directly with services.

Reusable widgets (`LoggerWidget`, **`TableWidget`**, `TextWidget`) depend on **generic model interfaces** where applicable; application list panes adapt their own models through **`SetFill`**.

A widget is created only when the user asks to display a model (for example via `:buffer code` or `:split`). Multiple widgets may display the same model simultaneously. Closing a pane destroys the widget, not the model.

Everything drawable implements the `Widget` interface:

```go
type Widget interface {
    HandleEvent(ev tcell.Event)
    Draw(c Canvas)
}
```

A pane in the split tree additionally paints its own status row, which is a
separate interface so that chrome and containers — a `Layout`, an overlay —
are `Widget`s without carrying a status method they never use:

```go
type StatusLineDrawer interface {
    DrawStatusLine(c Canvas, active bool)
}

// NodeWidget is what a leaf of the split tree holds.
type NodeWidget interface {
    Widget
    StatusLineDrawer
}
```

`Node.Widget`, `NewTileLayout`, `TileLayout.Split` and `ReplaceFocusedWidget` all
take a `NodeWidget`, so a pane that forgot its status row is a compile error
rather than a blank band at the bottom of the pane.

```mermaid
classDiagram
    direction TB

    class Widget {
        <<interface>>
        +HandleEvent(ev)
        +Draw(c Canvas)
    }

    class NodeWidget {
        <<interface>>
        +DrawStatusLine(c, active)
    }

    class BaseWidget {
        +PaneName string
        +DrawStatusLine(c, active)
    }

    class TableWidget {
        +Table columns
        +RectViewport
        +SetRowStyleFunc
    }

    class CompositeTerminal {
        +xterm emulator
        +AttachTTY / WireTTY
    }

    class CmdWidget {
        +history History
        +parser for Tab sync
        +SetOnExecute
        +active bool
    }

    class TabWidget {
        +tabs []Tab
        +active int
    }

    Widget <|-- NodeWidget
    NodeWidget <|.. TableWidget
    NodeWidget <|.. CompositeTerminal
    Widget <|.. CmdWidget
    Widget <|.. TabWidget
    BaseWidget <|-- TableWidget
```

**`BaseWidget`** (`base_widget.go`) provides shared helpers for app panes: event channels, `PaneName`, and a default `DrawStatusLine` that paints a styled bar (`▎ {name}`) when `active` is true. Embedding it is what makes a widget a `NodeWidget`; set `PaneName` in the constructor, or override `DrawStatusLine` for custom behavior. An empty `PaneName` paints nothing, which is how the pinned cmdline leaf sits in the tree without a status row. Chrome that never occupies a pane (`TabWidget`, overlays) needs no status method at all.

**Terminal building blocks:**

| Type | Role |
|------|------|
| `CompositeTerminal` | xterm emulator + key trie; `AttachTTY` / `WireTTY` |
| `WireTTY` | PTY bytes ↔ xterm; one wiring per process-backed pane |
| `InputLine` | Single-line editor + readline history |
| `ConsolePane` | Line-based REPL — scrollback + walking prompt + `InputLine` |
| `Viewport` | Scrollable line view over a `platform.Buffer` |
| `TableWidget` | Columnar list: `RectViewport`, selection, `/search`, copy; `OnRowClick` runs once per press on a row |
| `LoggerWidget` | Log pane over a `platform.Sink` |
| `CmdWidget` | Vim-style `:` / `/` command line |
| `TabWidget` | Tab container, one `TileLayout` per tab |
| `TabBarWidget` | Tab titles on one chrome row, active one highlighted |
| `DesktopLayout` | Overlapping, movable windows over a backdrop |
| `MenuBar`, `PopupLayout` | [Menu bar](WINDOW_MANAGEMENT.md#menu-bar-and-popups) and the stack for its submenus and the OK / Cancel box (`Confirm`) |

**Showing a view** swaps the widget on the focused leaf — an O(1) pointer swap, with no split, no new window, and no reload. The tree never learns the concrete widget type, so an application is free to keep singleton views, create panes on demand, or mix both. Applications typically keep a registry of named views and a jump list so the outgoing view can be restored.

**Pinning a leaf** is an application policy, not a framework feature: if a particular pane must never be overwritten, the application's placement code refuses foreign widgets on that leaf.

**Host interfaces:** widgets that need to call back into the application take a host interface at construction time. termforge defines the widget; the application supplies the host.

**Why an interface, not a base struct?** Go embedding supplies defaults via `BaseWidget`, but the `Widget` interface keeps containers and prototypes independent. Not every widget embeds `BaseWidget`.

**Design decision:** a clickable widget handles its own mouse events and reports the result through a callback set at construction (`Label.OnClick`, `TableWidget.OnRowClick`, `TabWidget.OnSwitch`, a `MenuItem`'s `Action`). The host does not hit-test the widget or track the press itself, so a click has one path from the terminal to the callback.

**Design decision:** widgets receive `Canvas`, not `tcell.Screen`. This prevents accidental full-screen draws and enforces layout boundaries.

**Design decision:** widgets bind to models at creation time. The window manager (`TileLayout`, `TabWidget`) plus the application's own view dispatch own widget lifecycle; models are owned by the application and outlive any single pane.

---

## Widget tree and nodes

Inside the **Workspace**, panes are arranged as a **binary split tree**. Each node is either a **leaf** (widget) or a **split** (two children).

```mermaid
classDiagram
    direction TB

    class Node {
        +Type NodeType
        +Widget Widget
        +canvas Canvas
        +First *Node
        +Second *Node
        +Dir SplitDir
        +Ratio float64
    }

    class NodeType {
        <<enumeration>>
        NodeLeaf
        NodeSplit
    }

    class SplitDir {
        <<enumeration>>
        Horizontal
        Vertical
    }

    Node --> NodeType
    Node --> SplitDir
    Node *-- Node : First / Second
    Node --> Widget : Leaf only
```

| Field | Leaf | Split |
|-------|------|-------|
| `Widget` | The pane content | `nil` |
| `First`, `Second` | — | Child nodes |
| `Dir` | — | `Horizontal` (top/bottom) or `Vertical` (left/right) |
| `Ratio` | — | Fraction of space for `First` (0.0–1.0) |
| `canvas` | Assigned during layout | — |

`TileLayout` wraps the root node and tracks **focus**:

```go
type TileLayout struct {
    root  *Node
    focus *Node
}
```

Splitting converts the focused leaf into a split node:

```go
func (w *TileLayout) Split(dir SplitDir, newWidget Widget)
```

**Design decision:** splits always occur at the **focused** pane. This matches user expectation (split the pane I'm looking at) and avoids a separate "target pane" selection step in the common case.

Implementation: `node.go`, `tile_layout.go`.

---

## Layout engine

Layout runs in two phases each frame, and the split between them is the core of how termforge
(like most GUI and TUI toolkits) works:

1. **`BuildLayout(c)`: decide where.** Given the area it was assigned, the layout works out one
   rectangle per child and stores it. For a `TileLayout` it walks the split tree, divides the
   `Rect` at each split, writes the separator lines into the `Grid`, and records a `Canvas` for
   every leaf. It never calls a child's `Draw`.
2. **`Draw(c)`: paint what.** Each child's `Draw` receives the canvas stored in step 1 and paints
   its own content into it. A widget never asks where it is on screen or how big the window is.
   - **Draw widgets**: each leaf calls `Widget.Draw(canvas)` for rows `0..H-1`.
   - **Clear status rows**: `ClearStatusLine` on every leaf. The status row is also the
     separator row, so separator cells are left alone.
   - **Draw status lines**: every leaf calls `DrawStatusLine`; focused uses bar style, inactive
     overlays the name at column 4 on the grid.

### Why placement and painting are separate

A widget draws in **local coordinates**: `c.SetContent(0, 0, ...)` is the top-left cell of *its*
rectangle, wherever that is on screen, and `c.W()` / `c.H()` are its own size. The canvas adds
the offset and clips anything outside the rect. So:

- **A widget is reusable.** The same `CodeWidget` can fill the whole screen, half of it, or sit
  in a nested split, with no code change. Only the rect it is handed differs.
- **A widget cannot damage its neighbours.** It can only paint inside its canvas, so a bug or an
  over-long line stays in its own pane. This is also why separators survive without being
  redrawn after the widgets.
- **Placement is a pure function.** The rects depend only on the split ratios and the assigned
  canvas, never on what was painted. On a resize the layout recomputes them from the ratios, so
  shrinking and growing the terminal restores the original arrangement.
- **Geometry is available between frames.** The rects are stored, so mouse hit-testing
  ("which pane is under the pointer?", "is this on a separator?") works without drawing. That is
  why `App.UpdateCanvas` runs `BuildLayout` on every resize, before the next paint.
- **One owner per concern.** The layout owns geometry and separators; the widget owns content.
  Policy such as "this pane is too small, collapse the split" lives in the layout, so no widget
  needs to know about it.

This is the same model most GUI and TUI toolkits use: a parent assigns each child a rectangle,
and the child paints only inside it. Android calls the phases `layout()` and `onDraw()`, Qt
`setGeometry()` and `paintEvent()`, ratatui `Layout::split` and widget `render`. termforge is
closest to ratatui. It has no measure pass in which a child asks for a size (`Size()` is mostly
"no preference"), because panes are tiled by ratio, like tmux or vim windows, and it repaints the
whole `Grid` each frame instead of tracking dirty regions.

Frame order is fixed, so a layout can rely on it: `BuildLayout` with the assigned canvas, then
`Draw`. Nested layouts follow the same rule: a leaf that is itself a `Layout` gets its canvas
from the parent's `BuildLayout` and runs its own two phases inside it.

```text
 BuildLayout(c)                          Draw(c)
 ┌──────────────────────────┐            ┌──────────────────────────┐
 │ split the rect, store    │            │ for each leaf:           │
 │ one Canvas per leaf,     │  ───────►  │   leaf.Draw(its canvas)  │
 │ draw separators          │            │ status rows              │
 └──────────────────────────┘            └──────────────────────────┘
   "where does each pane go"               "what does each pane show"
```

```mermaid
flowchart TB
    subgraph BuildLayout["BuildLayout (recursive)"]
        R["Root Canvas rect"]
        Split["Split node: compute child rects"]
        Border["Draw separator into Grid"]
        Assign["Assign leaf canvas"]
        R --> Split --> Border --> Assign
    end

    subgraph DrawPhase["Draw (TileLayout)"]
        Leaf["Leaf: Widget.Draw(canvas)"]
        Clear["ClearStatusLine on each leaf"]
        Status["DrawStatusLine on focused leaf"]
        Assign --> Leaf --> Clear --> Status
    end
```

**Per-pane status line:** each leaf pane has a one-row band at local `y = c.H()` (immediately below the content area). Focused panes use `PaintStatusBar` (`▎ name`); unfocused panes keep the grid and overlay a gray name at column 4 (`PaintInactiveStatusBar`). Helpers live in `status_line.go`.

### Split geometry

| Direction | First child | Second child | Gutter |
|-----------|-------------|--------------|--------|
| `Vertical` | Left (proportional via `Units()`) | Right (remainder) | 1 column separator |
| `Horizontal` | Top (proportional via `Units()`) | Bottom (remainder) | 1 row separator |
| `Horizontal` + `FixedSecond` | Top (everything left over) | Bottom (exactly `FixedSecond` rows) | 1 row separator |

The gutter column/row is where `DrawVerticalLocal` / `DrawHorizontalLocal` write border cells into the shared `Grid`.

**`FixedSecond` is for pinned chrome, not panes.** It ignores `Ratio` and skips the `minPaneCells` clamp, which is the only way to express a 1-row leaf; `CollectLeaves` hides such a leaf so focus, `:close`, `:only` and separator drags never reach it. The cmdline is its one user. A transient window (wildmenu, help) must not get a node here — it belongs in the App's floating tier, which costs no layout space.

**Design decision:** `BuildLayout` sizes children using **`Units()`** (leaf-count weighting along the split axis). The `Ratio` field is set at split time (`0.5` default) and updated by `ComputeRatios` / `Rebalance`, but the current build path uses unit counts rather than `Ratio` directly.

Each tab owns its content as a `Layout`, which is a `TileLayout` in practice. `TabWidget.Draw` calls `BuildLayout` then `Draw` on the active tab only, so an inactive tab costs nothing per frame and keeps the geometry it had when it was last on screen.

Implementation: `tile_layout.go` (`buildLayout`), `tab.go`.

---

## Canvas abstraction

`Canvas` is a **drawing context** bound to a rectangular region of the shared `Grid`. Widgets draw in local coordinates; `Canvas` maps to absolute grid positions via `rect`.

```go
type Canvas struct {
    rect Rect
    grid *Grid
}
```

Key methods:

| Method | Purpose |
|--------|---------|
| `W()`, `H()` | Local width/height |
| `ScreenX/Y(local)` | Translate local → absolute grid coords |
| `ChildRect(localX, localY, w, h)` | Create sub-rect in screen space |
| `WithRect(r)` | New canvas sharing the same grid |
| `SetContent(localX, localY, ch, style)` | Draw a rune into the grid |
| `Fill(ch, style)` | Fill rect with a character and style |
| `Print` / `Printf` | Draw text into the grid |
| `DrawVerticalLocal` / `DrawHorizontalLocal` | Write border segments into Grid |
| `DrawANSIText` | PTY path: UTF-8 + SGR parse → `SetContent` (when `Viewport.ANSI`) |
| `SetContent` | Native path: one rune + `tcell.Style` (default for app-built UI) |

**Viewport** (scroll window over `platform.Buffer`) chooses the paint path via `ANSI`:

- `ANSI=false` — plain buffer + optional `RowStyle` / `CellStyle` hooks (Assembly, Code, lists).
- `ANSI=true` — buffer may contain PTY escapes; `Draw` delegates to `DrawANSIText`.

See [RENDERING.md — Viewport: two paint paths](RENDERING.md#viewport-two-paint-paths-pty-ansi-vs-native-canvas).
| `ClearLine` | Clear one local row |

**Design decision:** `Canvas` does not hold `tcell.Screen`. All widget drawing goes through the shared `Grid`; `App` owns the screen and flushes after all widgets draw. Border drawing and widget content use the same grid path.

Implementation: `canvas.go`, `rect.go`, `utf.go`.

---

## Grid abstraction

`Grid` is an off-screen **cell framebuffer**:

```go
type Grid struct {
    W, H int
    Cells     [][]Cell
    BackCells [][]Cell
}
```

Each `Cell` stores border edge flags, a composed rune, and a `tcell.Style`. See [RENDERING.md](RENDERING.md) for the cell model.

`App` maintains one screen-sized grid:

| Buffer | Purpose |
|--------|---------|
| `frontBuffer` | Shared draw target; flushed to tcell each frame |

`BackCells` records the last flushed state so `Grid.Draw` can skip unchanged cells. A separate `backBuffer` for full double-buffered compositing is planned.

Implementation: `grid.go`, `app.go`.

---

## Rendering pipeline

```text
Widgets
    ↓
Canvas        (drawing abstraction limited to a Rect)
    ↓
Grid          (off-screen framebuffer of Cells)
    ↓
tcell Screen  (final terminal backend)
```

```mermaid
flowchart LR
    W["Widgets"]
    C["Canvas<br/>(local Rect)"]
    G["Grid<br/>(Cell framebuffer)"]
    T["tcell Screen"]

    W -->|"Draw(c Canvas)"| C
    C -->|"writes Cells"| G
    G -->|"Draw / diff"| T
```

*Source: [`diagrams/rendering_pipeline.mermaid`](diagrams/rendering_pipeline.mermaid)*

Current `App.Run` loop:

1. Poll a batch of tcell events.
2. `HandleEvent` — popups first, then the mode handler (keys), chrome rows and `AppApi.HandleMouse` (mouse), resize, interrupts.
3. `Draw(Canvas)` — the chrome widgets, then the popup stack on top (into the shared `frontBuffer`).
4. `frontBuffer.Draw(screen)` — diff flush.
5. `screen.Show()`.

Input paints at once; other events wait for the next paint tick. `App` gives keys only to the popups and the mode handler: the application's handler routes them on to its widgets.

---

## Focus management

Focus determines which widget receives keyboard events inside the Workspace.

```mermaid
flowchart LR
    Tree["TileLayout"]
    FocusNode["focus *Node"]
    LeafWidget["focus.Widget"]
    Tree --> FocusNode --> LeafWidget
```

Current behavior:

- `TileLayout.HandleEvent` forwards to the focused leaf's `Widget` only.
- New tree starts with focus on the root leaf.
- `Split` moves focus to the **first** (original) child.
- The **application** calls `tab.FocusLeft/Right/Up/Down()` from trie-bound callbacks (`<C-w>h/j/k/l`).
- **Visual focus:** the focused leaf's `DrawStatusLine` paints `▎ {PaneName}` on the pane's bottom status row (see [Layout engine](#layout-engine)).

**Mode-aware routing** is implemented by the application; a typical arrangement is:

| Mode | Terminal keys routed to |
|------|-------------------------|
| `ModeNormal` | Key bindings (partial match) + `TabWidget` → focused leaf |
| `ModeInsert` | Focused leaf widget (e.g. a terminal pane) |
| `ModeCommand` | `CmdWidget` (`CmdKindCommand`) only |
| `ModeSearch` | `CmdWidget` (`CmdKindSearch`) + live highlight on focused `SearchHost` |
| `ModeCompletion` | `CompletionView` wildmenu (Esc → `ModeCommand`) |

**Planned behavior** (see [INPUT.md](INPUT.md)):

- Focus mode: all keys routed to focused widget; normal-mode navigation keys suppressed.
- Bold border highlight on the focused pane's split edges (status line provides pane-name feedback today).

**Gap:** no dedicated focus mode; tab still receives keys in normal mode after trie processing.

---

## Key-sequence bindings

`commands.KeyBindingRegistry` matches **multi-key sequences** incrementally (`SearchPartial`). The application owns its bindings:

```go
a.keyBindings.Bind(
    commands.NewCommand("move-left", func(args ...any) { a.OnFocusLeft() }),
    "<C-w>l", "<C-w><Left>",
)
```

| API | Purpose |
|-----|---------|
| `Bind(cmd, seqs...)` | Register key sequence(s) → `CommandNode` |
| `SearchPartial(key)` | Feed one key; return command on exact match |

Sequences use angle-bracket tokens (`<C-w>`, `<Up>`, …) from `platform` key parsing.

**Design decision:** binding state is per-application, not global — multiple apps or tests can bind independently.

Implementation: `collections/trie.go` via `commands.KeyBindingRegistry`. The application wires bindings and normal-mode dispatch.

---

## Event handling

termforge separates **terminal events** from **domain events**.

| Plane | Type | Handler |
|-------|------|---------|
| Terminal | `tcell.Event` | `App.HandleEvent` → popups, then mode handlers / `AppApi.HandleMouse` / `App.UpdateCanvas` |
| Application | any Go value | `platform.EventBus`: typed `Subscribe` / `Publish`, on the UI thread |

### Terminal dispatch (current)

```mermaid
flowchart TB
    Run["App.Run · UI thread"]
    Poll["pollEventBatch · PollEvent"]
    Batch["handleUIEventBatch<br/>keys, mouse, resize, then interrupts"]
    TermHandler["App.HandleEvent"]
    Popups["App.popups · PopupLayout<br/>menus, Confirm box"]
    Rows["RowLayout.HandleRowMouse<br/>fixed chrome rows"]
    HostMouse["AppApi.HandleMouse"]
    Modes["mode handler · RegisterModeHandler"]
    Resize["App.UpdateCanvas"]
    Int["AppApi.HandleInterrupt"]
    Draw["App.Draw<br/>widgets, then popups on top"]
    Flush["Grid → Screen"]

    Run --> Poll --> Batch
    Batch --> TermHandler
    TermHandler -->|"EventKey / EventMouse"| Popups
    Popups -->|"no popup, or key not used"| Modes
    Popups -->|"mouse not taken"| Rows
    Rows -->|"not on a fixed row"| HostMouse
    TermHandler -->|"EventResize"| Resize
    TermHandler -->|"EventInterrupt · PostInterrupt"| Int
    Batch -->|"input: now · otherwise paint tick"| Draw --> Flush
```

`Run` polls a batch of tcell events and handles keys, mouse and resize before interrupts, so
input is never stuck behind a flood of worker output. Input paints at once; anything else is
painted on the next tick of the paint ticker. Workers never touch widgets: they call
`PostInterrupt(payload)`, which reaches `AppApi.HandleInterrupt` on the UI thread.

Handled by `App` itself:

| Key / event | Action |
|-------------|--------|
| Any key or mouse event while a popup is open | Offered to the [popup stack](WINDOW_MANAGEMENT.md#menu-bar-and-popups) first |
| `EventResize` | `UpdateCanvas()` — reallocates the grid and rebuilds the chrome rects |
| `EventInterrupt` | Redraw and frame requests (`RequestRedraw`, `RequestFrame`); any other payload goes to `HandleInterrupt` |

Application keys go to the handler the application registered for the current mode (`RegisterModeHandler`). A Vim-style application typically binds:

| Key / context | Action |
|---------------|--------|
| `:` (normal mode) | Enter command mode, activate `CmdWidget` |
| `/` (normal mode) | Enter search mode (`ActivateSearch`); target = focused pane |
| `*` / `#` (normal mode) | Search word under cursor forward / back |
| `n` / `N` (normal mode) | Search next / previous in the focused pane |
| `<C-w>…` (normal mode) | Focus movement / `:only` via trie |
| Other keys (normal mode) | Trie partial match, then `TabWidget.HandleEvent` |
| All keys (command / search mode) | `CmdWidget.HandleEvent` |

### Application event bus

`platform.EventBus` carries the application's own messages. It is typed: a handler subscribes to
one Go type and gets every value of that type. It is **not** broadcast to widgets; only code
that subscribed sees an event. It runs on the UI thread only.

```go
ctx := platform.NewAppContext()            // Bus + Log, handed to widgets
platform.Subscribe(ctx.Bus, func(m termforge.SubmitMsg) { ... })
platform.Publish(ctx.Bus, termforge.SubmitMsg{Text: line})
```

A widget built on `BaseWidget` publishes with `Publish(ev)`, which dispatches on its
`Ctx.Bus`.

**Producers in termforge:**

| Producer | Message | How it arrives |
|----------|---------|----------------|
| `CmdWidget` | `SubmitMsg` (a line the command tree does not know) | `postInterrupt` → `HandleInterrupt` → the app dispatches it |
| `CmdWidget` | `CompletionMsg` (Tab) | same path |
| `CmdWidget` | `SearchTextChangedMsg` (live `/` search) | same path |
| Widgets on `BaseWidget` | the application's own types | `BaseWidget.Publish`, directly on the UI thread |

A line the command tree does know does not use the bus: Enter runs the leaf `Action` through
the handler set with `CmdWidget.SetOnExecute`. See
[COMMAND_SYSTEM.md](COMMAND_SYSTEM.md#cmdwidget-integration).

### From other goroutines

Workers (PTY readers, background jobs) never touch widgets or the bus. They call
`App.PostInterrupt(payload)`, which queues a tcell `EventInterrupt`; the payload reaches
`AppApi.HandleInterrupt` on the UI thread, where the application updates its state or
dispatches the payload on the bus:

```go
func (a *DemoApp) HandleInterrupt(ev *tcell.EventInterrupt) {
    switch ev.Data().(type) {
    case termforge.SubmitMsg:
        a.ctx.Bus.Dispatch(ev.Data())
    }
}
```

Raw pane bytes take a separate path: `WireTTY` → `CompositeTerminal`, coalesced and painted
on the next frame.

**Design decision:** one way onto the UI thread (`PostInterrupt`), and the bus only on that
thread, so no widget needs a lock.

---

## App lifecycle

```mermaid
sequenceDiagram
    participant Main
    participant App as App
    participant Screen as tcell.Screen

    Main->>App: NewApp()
    App->>Screen: Init, EnableMouse, EnablePaste
    Main->>App: Api = host · AddRowWidget / AddWidget · RegisterModeHandler
    Main->>App: Run()
    loop until Exit
        App->>Screen: poll a batch of events
        App->>App: HandleEvent: keys, mouse, resize, then interrupts
        App->>App: Draw: widgets, then popups
        App->>Screen: flush the grid, Show
    end
    Main->>App: Close: DisableMouse, Fini
```

The application implements `AppApi`:

- `HandleMouse` — every mouse event the popups and fixed chrome rows did not take.
- `HandleInterrupt` — payloads from `PostInterrupt`.
- `HandleTTYResume` — after `Suspend` / `Resume` or `RunForeground`, to reset in-pane terminals.

Keys do not go through `AppApi`: the application registers one handler per mode with
`RegisterModeHandler`. Resize needs no hook either: `App` reallocates the grid and the layouts
recompute their geometry from the new canvas.

---

## Existing widgets

These ship with termforge. Application panes are built by embedding them or `BaseWidget`.

| Widget | File | Role |
|--------|------|--------|
| `Viewport` | `viewport.go` | Scrollable line view over `platform.Buffer`; native and ANSI paint paths |
| `TableWidget` | `table_widget.go` | Columnar list: `RectViewport`, selection, `/search`, copy |
| `CompositeTerminal` | `composite_terminal.go` | xterm emulator + key trie + `WireTTY` attach |
| `ConsolePane` | `console_pane.go` | Line-based REPL shell (scrollback + walking prompt + `InputLine`) |
| `InputLine` | `input_line.go` | Shared readline editor + history |
| `LoggerWidget` | `logger_widget.go` | Log pane — `platform.Sink`, scroll/clear, shared Viewport clipboard |
| `CmdWidget` | `cmd_widget.go` | Vim-style `:` / `/` cmdline mux (`CmdKindCommand` / `CmdKindSearch`), Tab completion, execute / search callbacks |
| `TabWidget` | `tab.go` | Tab container forwarding to the active tab's `Layout` |
| `TabBarWidget` | `tab_bar.go` | Tab titles as a chrome row, one `Label` per tab; a click switches the tab |
| `BaseWidget` | `base_widget.go` | Shared pane helpers: `PaneName`, event channel, default status line |

Widget hierarchy target:

*Source: [`diagrams/widget_hierarchy.mermaid`](diagrams/widget_hierarchy.mermaid)*

---

## Related documentation

- [WINDOW_MANAGEMENT.md](WINDOW_MANAGEMENT.md) — splits, tabs, workspace
- [RENDERING.md](RENDERING.md) — cells, borders, Unicode
- [INPUT.md](INPUT.md) — modes and key routing
- [COMMAND_SYSTEM.md](COMMAND_SYSTEM.md) — command tree, parser, completion
