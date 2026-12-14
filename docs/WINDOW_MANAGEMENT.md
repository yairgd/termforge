---
description: Understand termforge workspaces, split trees, tabs, command lines, pane status, and window operations.
---

# Window Management

termforge organizes panes through a **Workspace** containing a recursive **split tree**, managed at the top level by **tabs** and a global **command line**. Each workspace pane shows a **per-pane status line** at its bottom edge when focused.

**Companion docs:** [UI_ARCHITECTURE.md](UI_ARCHITECTURE.md) · [INPUT.md](INPUT.md) · [RENDERING.md](RENDERING.md)

---

## Table of contents

- [Top-level layout](#top-level-layout)
- [Workspace concept](#workspace-concept)
- [Split tree architecture](#split-tree-architecture)
- [Horizontal and vertical splits](#horizontal-and-vertical-splits)
- [Splitting at runtime](#splitting-at-runtime)
- [Tab is a generic Layout container](#tab-is-a-generic-layout-container)
- [A Layout is a window manager](#a-layout-is-a-window-manager)
  - [The three window managers](#the-three-window-managers)
  - [Menu bar and popups](#menu-bar-and-popups)
- [Tab management](#tab-management)
- [Command line](#command-line)
- [Per-pane status line](#per-pane-status-line)
- [Global application state](#global-application-state)
- [Planned window operations](#planned-window-operations)

---

## Top-level layout

The root UI is a workspace that fills the screen, with the command line pinned
to its bottom edge inside the split tree:

```text
Root
├── TabBar      (fixed height)
└── Workspace   (split tree)
    ├── panes   (ratio sized)
    └── CmdLine (pinned leaf, exactly 1 row)
```

```text
+--------------------------------------------------+
| Tab1 | Tab2 | Tab3                               |
+--------------------------------------------------+
|                                                  |
|                 Workspace                        |
|                                                  |
+--------------------------------------------------+
| : command line                                   |
+--------------------------------------------------+
```

```mermaid
graph TB
    Root["Root"]
    TabBar["TabBar<br/>(fixed height)"]
    Workspace["Workspace<br/>(split tree, fills the screen)"]
    Panes["panes<br/>(ratio sized)"]
    CmdLine["CmdLine<br/>(pinned leaf, 1 row)"]

    Root --> TabBar
    Root --> Workspace
    Workspace --> Panes
    Workspace --> CmdLine
```

*Source: [`diagrams/top_level_ui.mermaid`](diagrams/top_level_ui.mermaid)*

**Design decision:** the command line is a **pinned leaf** at the bottom of the tree (`TileLayout.PinBottom(cmdWidget, 1)`), not a chrome band:

- The line above it is that split's own separator, so no layout draws a border outside its own rect.
- It is still a stable anchor: `FixedSecond` holds it to exactly one row at the bottom edge, whatever the pane ratios do, and `CollectLeaves` hides it so focus movement, `:close`, `:only` and separator drags behave as if it were not in the tree.
- Transient chrome (wildmenu, help, future message bars) is **not** in the tree. It goes in the App's floating tier, which reserves no space — **no popup compositor**.

**Note:** the command line is global, but it lives in a per-tab layout, so every tree has to be given it (`PinBottom` at setup, again after a `:layout` remount, and once per tab). Sharing one `CmdWidget` across tabs works because only the active tab is laid out and painted, so the widget is drawn once per frame wherever the user is. If that ever stops holding, the alternative is an App-level root compositor owning a fixed-height bottom region for every tab at once.

**App chrome** is a `RowLayout` — the flat `Layout` at App level, the counterpart of `TileLayout` inside the workspace. Apps declare the placement once at setup time and never compute rects on resize:

```go
a.AddRowWidget(a.tabBar, 1)                          // TabBarWidget: fixed row, top of the screen
a.AddWidget(a.tab)                                   // TabWidget: fills what the rows leave
a.SetCmdline(a.cmdWidget)                            // paste target in command mode
tree.PinBottom(a.cmdWidget, 1)                       // CmdWidget (: line), bottom of each tab's tree
a.AddFloatingWidget(a.completionPopup, popupRect)    // rect recomputed per frame
a.AddFloatingWidget(a.help, helpRect)
```

`RowLayout.BuildLayout` stacks any rows top to bottom in registration order and gives the fill widget everything left over; floating widgets are placed by their callback and contribute nothing to the row math. `TabWidget.Draw` uses its full assigned rect, so with a tab bar on row `0` the workspace spans rows `1..H-1`, with the cmdline on `H-1` and its separator on `H-2`. `App.Draw` paints in registration order, so anything floating registered after the tab covers it.

Geometry is rebuilt on every frame and on every `UpdateCanvas`, so a resize needs no application hook at all — `AppApi` has none. `App.WidgetRect(w)` returns the rect a widget was given, for mouse routing; the cmdline is the exception, since it lives in the tree — use `TileLayout.PinnedBottomRect()`.

### Extending chrome (no popup layer)

Three placements, and the choice is about lifetime, not looks:

| Chrome | Placement | Example |
|--------|-----------|---------|
| Transient window | `AddFloatingWidget` at App level | wildmenu (`CompletionPopupWidget`), help overlay |
| Permanent full-width edge | pinned tree leaf via `PinBottom` | the `:` command line |
| Permanent band outside the workspace | `AddRowWidget` | the tab bar (`TabBarWidget`) |

For an overlay:

1. Register it with `AddFloatingWidget`, last, so it paints over the workspace.
2. Gate on your own visibility flag in **both** `Draw` and `HandleEvent` — `RowLayout.HandleEvent` broadcasts to every registered widget.
3. Own keys with a `platform.Mode` (like `ModeCompletion`), not with tree position.
4. Paint the frame with `SetContent`, never `DrawHorizontalLocal` / `DrawVerticalLocal`: those run border composition and would fuse the window frame into the pane separators underneath.

A single overlay needs nothing more: registration order is its z-order, and a floating widget costs no layout space. Windows that stack among themselves, such as nested submenus, go in the App's [popup stack](#menu-bar-and-popups).

---

## Workspace concept

The **Workspace** is everything below the TabBar, cmdline row included. It is the **only** place where recursive splits exist. Applications commonly add their own shell type above the layout to own pane policy (which pane may host which view, placement rules, marks); termforge deliberately has no opinion there.

Workspace panes are **widgets** — views bound to application **models** owned by the application's controllers. A typical mapping:

| Model | Widget (view) | Purpose |
|-------|---------------|---------|
| Text buffer (per document) | `Viewport` pane | Scrollable text, gutters, row markers |
| Row/column collection | `TableWidget` pane | Sortable, selectable list |
| Child process on a PTY | `CompositeTerminal` pane | Live process output + input |
| Line-based REPL | `ConsolePane` | Scrollback + walking prompt |
| Logger sink | `LoggerWidget` | Application log |

```text
Application (composition root)
├── domain services          →  own models
├── controllers              →  model lifetime, not pane lifetime
├── view registry            →  widgets created on demand
└── Workspace                →  TabWidget (geometry + focus)
```

Each pane is a **leaf widget** in the split tree. The Workspace band does not draw content itself — it delegates geometry to `TileLayout.BuildLayout`. Models exist whether or not a widget is currently displaying them.

---

## Split tree architecture

The split tree is a **full binary tree** where internal nodes are splits and leaves are widgets.

```mermaid
graph TB
    WS["Workspace"]
    VS["VerticalSplit"]
    MAIN["Main pane"]
    HS["HorizontalSplit"]
    LIST["List pane"]
    CON["Console"]

    WS --> VS
    VS --> MAIN
    VS --> HS
    HS --> LIST
    HS --> CON
```

*Source: [`diagrams/split_tree.mermaid`](diagrams/split_tree.mermaid)*

Example ASCII layout matching the diagram above:

```text
Workspace
└── VerticalSplit
    ├── Main pane
    └── HorizontalSplit
        ├── List pane
        └── Console
```

### Node types

```text
Node
├── Leaf (Widget)
└── Split
    ├── Horizontal  (top / bottom)
    └── Vertical    (left / right)
```

**Design decision:** binary splits (not n-way splits) simplify ratio math and border drawing. An n-way toolbar layout can be built by composing binary nodes — the same approach used by Emacs window management and many IDE dock systems.

### A separator *is* a node

The most important property of this tree, and the easiest one to miss: **it is not a tree of panes.** Internal nodes and leaves mean two completely different things.

> **Every visible separator on screen originates from an internal split node.
> Every actual pane/widget is a leaf node.**

| Node kind | Marked as | What it is | Holds a widget? |
|-----------|-----------|------------|-----------------|
| **Split** | `\|` vertical — divides into **left / right**<br>`-` horizontal — divides into **top / bottom** | the division itself, i.e. the separator line you see | No — `Split` sets `node.Widget = nil` |
| **Leaf** | the widget name (`MAIN`, `LOG`, `LIST`, …) | one pane | Yes |

A split node owns a direction, a `Ratio`, and two children. It takes the rectangle handed to it, keeps **1 cell for the separator it draws**, and gives what remains to `First` and `Second`. So counting the split nodes in a tree tells you exactly how many separator lines appear on screen.

The two cases below build this up: one separator, then a nested separator. For a
six-pane tree built from five splits, see how gdbforge composes its
[shipped `default` layout](https://yairgd.github.io/gdbforge/WINDOW_MANAGEMENT/#the-shipped-default-layout).

#### Case 1 — simple split

One split node, two leaves. The split node *is* the vertical line between the panes.

```text
TREE                                   SCREEN

        |   <- SPLIT NODE              +----------+----------+
       / \     (vertical separator)    |          |          |
      /   \                            |   MAIN   |   LOG    |
  MAIN     LOG         ==>             |          |          |
    ^       ^                          +----------+----------+
  LEAF    LEAF                                    ^
                                         this separator *is*
                                         the "|" split node
```

Hexagons are split nodes (the separators); rectangles are leaf panes.

```mermaid
graph TB
    S1{{"SPLIT (vertical)<br/>ratio 1/2<br/>draws the separator"}}
    L1["LEAF: MAIN"]
    L2["LEAF: LOG"]
    S1 -->|First / left| L1
    S1 -->|Second / right| L2
```

#### Case 2 — nested split

Replacing a leaf with a split node is what creates nesting. Here the root's `Second` child is no longer a pane but another separator, so the right half of the screen gets divided again — this time top/bottom.

```text
              |  <- SPLIT NODE / separator  (vertical: left / right)
             / \
            /   \
        MAIN     -  <- SPLIT NODE / separator  (horizontal: top / bottom)
                / \
              LOG  STATS
               ^     ^
             LEAF   LEAF
```

```text
TREE                         SCREEN

       |                    +---------+--------+
      / \                   |         |  LOG   |
   MAIN   -       ==>       |  MAIN   |--------|  <- the "-" split node
         / \                |         | STATS  |
       LOG STATS            +---------+--------+
                                      ^
                              the "|" split node
```

Two split nodes, so two separators. Note the `-` separator spans only the right column: a split node divides *the rectangle it was given*, not the whole screen.

```mermaid
graph TB
    S1{{"SPLIT (vertical)<br/>ratio 1/2"}}
    C["LEAF: MAIN"]
    S2{{"SPLIT (horizontal)<br/>ratio 1/2"}}
    G["LEAF: LOG"]
    K["LEAF: STATS"]
    S1 -->|First / left| C
    S1 -->|Second / right| S2
    S2 -->|First / top| G
    S2 -->|Second / bottom| K
```

---

## Horizontal and vertical splits

| `SplitDir` | Orientation | First child position | Separator |
|------------|-------------|----------------------|-----------|
| `Vertical` | Left \| Right | Left | Vertical line (`│`) |
| `Horizontal` | Top / Bottom | Top | Horizontal line (`─`) |

Layout algorithm (`tile_layout.go`):

1. Compute first-child size from the split node's **`Ratio`**, clamped to `minPaneCells`.
2. Reserve 1 cell for the separator.
3. Assign remaining space to second child.
4. Recurse into both children with child `Canvas` values (`WithRect`).

**Ratio is input only.** `BuildLayout` reads `Ratio` (in `verticalSplitRects` / `horizontalSplitRects`) and never writes it back, so geometry is a pure function of the ratios and the canvas: resizing the console scales panes and a shrink-then-grow restores them exactly. `Ratio` changes only on `Split` / `DeleteFocus` (via `Units()`-weighted `ComputeRatios`, when `equalalways` is on), on a separator drag, and when a named layout is applied.

**Border drawing:** separators are written into the shared `Grid` during `BuildLayout`, not by individual widgets. This ensures corners align when splits nest.

---

## Splitting at runtime

```go
tree := NewTileLayout(initialWidget)
tree.Split(Vertical, newWidget)  // splits focused pane
```

What happens:

1. The focused leaf becomes a split node.
2. `First` retains the original widget; `Second` gets the new widget.
3. Focus moves to `First` (original pane).
4. `Ratio` is set to `0.5`.

**Design rationale:** splitting at focus matches Vim and Emacs user expectations. Alternative designs (split always right, pick target pane first) may be added as commands later.

`NewTabTwoHozSplitWins` builds a tree with an initial horizontal split of two widgets. Applications define **named layouts** — builder functions that assemble a whole tree — and apply them with a command such as `:layout <name>`:

A builder returns a `*TileLayout`; the application mounts it with `TabWidget.SetLayout` and then re-applies any startup wiring (status clipboard, resize hook, `equalalways`, leaf marks) that a freshly built tree does not carry.

Register layout names through `AppState.RegisterLayout` so completion and `:layout` validation see them. Per-layout key policy is application state, not something `Tab` tracks.

---

## Tab is a generic Layout container

A `Tab` hosts any **`termforge.Layout`** — the split tree today, and any future layout (a form, a text viewer, a different window arrangement, a whole embedded app):

```go
type Layout interface {
    Widget // HandleEvent, Draw
    BuildLayout(c Canvas)
}
```

A `Layout` draws no status line of its own — in the tiling tree each pane paints its own status row — which is why `Widget` carries only `HandleEvent` and `Draw`, and `DrawStatusLine` lives on the separate `NodeWidget` interface that leaves implement.

Two consumers reach the same `TileLayout`, by two deliberately separate routes:

- **Rendering and lifecycle — the top path.** `App → TabWidget → Tab → Layout interface → TileLayout`. Everything on this path is generic: `TabWidget` and `Tab` see only the interface methods above, so neither can acquire a dependency on split-tree behaviour and a tab can host a completely different `Layout` with no changes.
- **Application logic — the left path.** Code that genuinely needs split-specific operations (focus navigation, pane placement, splitting, leaf marks) takes the concrete `*TileLayout` from the application's own accessor. Those operations are intentionally absent from the interface.

Splitting the routes this way is what let the 28 forwarding methods `Tab` used to carry disappear: application code no longer hops through the container to reach the tree, while `Tab` stays small enough to host a future layout that has no panes at all. The application's accessor is the single place the interface is narrowed to a concrete type.

```mermaid
flowchart TD
    App["App frame loop"]
    TabW["TabWidget"]
    Tab["Tab<br/>Title + Content Layout"]
    Iface(["Layout interface<br/>Widget + BuildLayout"])
    WT["TileLayout<br/>topology, geometry, focus, marks"]
    FutureA["future layout"]
    FutureB["future layout"]
    Shell["application shell .Layout()<br/>the one type assertion"]
    AppCode[["many application call sites<br/>focus, placement, splits, marks<br/>(not a type)"]]

    App -->|"calls Draw"| TabW
    TabW -->|"active tab"| Tab
    Tab -->|"Content field"| Iface
    Iface -.->|"implemented by"| WT
    Iface -.->|"implemented by"| FutureA
    Iface -.->|"implemented by"| FutureB
    AppCode -->|"calls"| Shell
    Shell -->|"returns concrete type"| WT
```

Solid arrows are runtime use (a call, a field); dotted arrows are the `implements` relationship. Every box is a Go type except the double-barred one, whose shape marks it as a set of scattered call sites — `lay := a.Layout()` appears in about a dozen files such as `workspace_policy.go`, `workspace_place.go` and `actions.go`.

*Source: [`diagrams/tab_layout.mermaid`](diagrams/tab_layout.mermaid)*

**`TileLayout` is the tiling implementation** and is handed to the tab as its content directly. There is no wrapper type between the interface and the tree, so every pane, focus and mark operation is reachable on the layout with no forwarding code:

```go
lay := app.Layout() // *termforge.TileLayout
lay.FocusLeft()
lay.Split(termforge.Vertical, pane)
lay.SetLeafMark("code", leaf)
```

**Do not add `Tab` or `TabWidget` methods that forward into a `Layout`.** Code needing arrangement-specific behaviour takes the layout and drives it directly. The accessor returns nil when the tab hosts a non-split layout, which is the signal that mark and slot APIs do not apply.

A layout can also sit **inside a leaf**, giving two independent trees in one tab — it must implement `StatusLineDrawer` as well, since a leaf holds a `NodeWidget`. `TileLayout.buildLayout` hands a nested layout its canvas. Focus arbitration between two trees is separate policy and is not implemented.

## A Layout is a window manager

A `Layout` does for its region of the screen what a window manager does for a display:
it decides where every window goes, what it looks like, what covers what, and which window
gets the keyboard and mouse. termforge has no separate "window manager" type. The `Layout`
interface *is* that role, and each arrangement is one kind of window manager.

| Display / window manager | termforge |
|--------------------------|-----------|
| the display | the `Canvas` a layout is handed (a screen region, not necessarily the whole screen) |
| a window | a child `Widget` plus the rect the layout gave it |
| a window's surface | the child's own canvas, cut with `c.WithRect(rect)`; it cannot paint outside it |
| window manager | the `Layout`: `BuildLayout`, `Draw` and `HandleEvent` |
| placing and sizing windows | `BuildLayout(c)`: computes or clamps one rect per child and stores it; paints no content (a `TileLayout` also writes its separators into the grid) |
| compositing, stacking order | the loop in `Draw(c)`: children are painted in order, so paint order is z-order |
| a client painting its window | the child's own `Draw(canvas)` |
| focus, hit-testing, drag | `HandleEvent(ev)`: keys go to the focused window, the mouse to the window under the pointer |

The frame loop runs these in a fixed order, so a layout can rely on it: `BuildLayout` with
the assigned canvas, then `Draw`. `BuildLayout` also runs on a resize, so the stored rects
are valid for mouse hit-testing between frames.

### The three window managers

termforge ships three layouts. They share the contract above and differ in where the rects
come from and how events are routed.

```text
 TileLayout             RowLayout              DesktopLayout
 tiling                 rows + floats            overlapping windows

 +-----+-----------+    +------------------+     +------------------+
 |     |           |    | tab bar          |     |░░┌─[x]─ A ──┐░░░░|
 |  A  |     B     |    +------------------+     |░░│     ┌─[x]─ B ──┐
 |     +-----------+    |                  |     |░░│     │        │
 |     |     C     |    | workspace        |     |░░└─────┤        │
 +-----+-----------+    |                  |     |░░░░░░░░░└────────┘
                        +------------------+     +------------------+
```

**`TileLayout`: a tiling window manager** (like i3 or dwm, or Vim's splits).
- *Placement:* `BuildLayout` walks the split tree and derives every rect from the split ratios. The rects are rebuilt from the ratios on every pass and never written back, so shrinking the terminal and growing it again restores the layout.
- *Stacking:* none. Windows never overlap, so paint order does not matter.
- *Input:* it owns focus (`FocusLeft`, click to focus), separator dragging, and delivers the wheel to the pane under the pointer.
- *Nesting:* a leaf can itself be a `Layout`, and `buildLayout` hands it its canvas.

**`RowLayout`: a panel / dock manager.** This is the `App`'s own layout for its chrome.
- *Placement:* the rect comes from how a widget was registered. `AddRowWidget(w, n)` is a fixed band of `n` rows, `AddWidget(w)` fills what the bands leave, and `AddFloatingWidget(w, rectFn)` is placed by a callback on every pass.
- *Stacking:* registration order. A floating widget registered last paints over the rows (the help window).
- *Input:* it forwards events to every child. That suits chrome rows that each ignore what is not theirs, and it is the one place broadcasting is acceptable.

**`DesktopLayout`: a floating (stacking) window manager**, the Turbo Vision style. It lives in
`desktop_layout.go` and runs in `cmd/windemo`.
- *Placement:* the rects are stored state that the user changes by dragging. `BuildLayout` only pulls them back inside the area after a resize.
- *Stacking:* the slice order, last is on top. Clicking a window raises it.
- *Input:* it hit-tests from the top window down. The title row starts a move (a double-click zooms the window to the full area and back), the `◢` corner a resize, `[x]` closes. A click inside the frame, and every key, goes to **one** window's content only.

| | `TileLayout` | `RowLayout` | `DesktopLayout` |
|---|---|---|---|
| Window manager type | tiling | panel / dock | floating, stacking |
| Rects come from | split ratios | registration (`AddRowWidget`, ...) | stored state, changed by drag |
| Windows overlap | no | floats only | yes |
| Z-order | not applicable | registration order | slice order, raised on click |
| Focus | one focused leaf | none | top window |
| Events go to | focused leaf, or the leaf under the pointer for wheel | every child | top window, or the window hit |
| On resize | rebuilt from ratios | rebuilt from registration | clamped inside the area |
| Used for | `cmd/demo` workspace | `App` chrome | `cmd/windemo` |

`PopupLayout` is a `Layout` too, but not a way to arrange a workspace: it is the stack of
transient windows over it, see [Menu bar and popups](#menu-bar-and-popups).

### How they nest

Layouts are widgets, so they stack. In `cmd/demo` the frame is
`App → RowLayout → TabWidget → TileLayout`, and in `cmd/windemo` it is
`App → RowLayout → DesktopLayout`. The `App`'s `RowLayout` is the outer window
manager (tab bar, workspace, status bands), and the tab's layout is the inner one for the
workspace. A leaf of a `TileLayout` can hold another layout in turn.

### Writing a fourth one

A new arrangement needs only the `Layout` interface (`HandleEvent`, `Draw`,
`BuildLayout`). The jobs split the same way:

1. `BuildLayout`: decide the rects and store them. No painting.
2. `Draw`: paint the children in stacking order, each into `c.WithRect(its rect)`.
3. `HandleEvent`: route. Do not broadcast unless the children cannot overlap and each ignores foreign events.

The overlapping-windows layout uses only the exported
`Layout` interface, `Canvas.WithRect`, `Canvas.ChildRect` and `NewRect`:

```go
// BuildLayout: placement. Rects are state, so on resize only pull them back inside.
func (d *DesktopLayout) BuildLayout(c termforge.Canvas) {
    d.area = c.Rect()
    for _, w := range d.wins {
        d.clamp(w)
    }
}

// Draw: compositing. Backdrop first, then windows bottom to top.
func (d *DesktopLayout) Draw(c termforge.Canvas) {
    d.bg.Draw(c)
    for _, w := range d.wins {
        wc := c.WithRect(w.Rect)
        wc.Fill(' ', style)            // opaque: hides what is underneath
        drawFrame(wc, w.Title)
        w.Content.Draw(c.WithRect(wc.ChildRect(1, 1, wc.W()-2, wc.H()-2)))
    }
}
```

It is hosted like any other widget, alone or as the content of a tab:

```go
app.AddWidget(termforge.NewTabWidget("desktop", desktop))
```

Run it with `task run:windemo`; see [DEMO.md](DEMO.md#second-demo-overlapping-windows).

### Menu bar and popups

`MenuBar` is declared with a small DSL. The actions are ordinary closures, so they see the
application's state:

```go
menu := termforge.NewMenuBar(
    termforge.Menu("File",
        termforge.MenuAction("New window", app.newWindow),
        termforge.MenuSep(),
        termforge.MenuAction("Quit", app.Exit)),
    termforge.MenuAction("About", func() { app.showAbout() }), // no submenu
)

app.AddRowWidget(menu, 1) // with more rows, labels that do not fit wrap onto them
app.AddWidget(desktop)
```

Submenus open in the App's popup stack (`app.Popups()`, a `PopupLayout`): each new submenu is
pushed in front, closing it brings the previous one forward, and a press outside closes them
all. There is nothing to wire: the App paints the stack over the widgets and offers it every
mouse event and key first.

- While a menu is open it takes the arrows, `Enter`, `Esc` and typed runes. Any other key,
  such as `Ctrl-Q`, closes it and reaches the application.
- A press on a menu label, of this bar or another, switches menus in one click.

`menu.Open(0)` opens an entry from a key such as `F10`.

The same stack holds a modal message box. `Enter` chooses the highlighted button (OK first),
the arrows or `Tab` switch, `Esc` cancels, and clicks outside it are ignored:

```go
app.Popups().Confirm("Are you sure you want to quit?", app.Exit)
```

A window can have a menu of its own. `MenuPane` is window content with a bar on the top row
and any widget below it; its submenus open over the whole screen:

```go
bar := termforge.NewMenuBar(items...)
desktop.Add(&termforge.Window{Title: "doc", Rect: r, Content: termforge.NewMenuPane(bar, body)})
```

```text
Window
└── MenuPane (a RowLayout)
    ├── row 0    MenuBar
    └── the rest content widget
```

## Tab management

**Tab** is chrome: a title plus a `Layout`. For the tiling layout, focus and named leaf marks live on the **`TileLayout`** itself. Mark **names** and focus policy are **application-private**; termforge stays free of application roles so unrelated apps can reuse it.

```mermaid
flowchart LR
    TabBar["TabBar"]
    T1["Tab 1 · content"]
    T2["Tab 2 · content"]
    T3["Tab 3 · content"]

    TabBar --> T1
    TabBar --> T2
    TabBar --> T3
```

Current `TabWidget` implementation:

```go
type Tab struct {
    Title   string
    Content Layout
}

type TabWidget struct {
    tabs   []Tab
    active int
}
```

Its surface is the two constructors, `AddTab`, the selection calls (`Count`, `ActiveIndex`, `Titles`, `SetActive`, `NextTab`, `PrevTab`), `Layout()` / `SetLayout()`, and `Draw` / `HandleEvent`. Nothing on it reaches into a `Layout`.

Only the active tab is laid out and painted, so an inactive tab costs nothing per frame and keeps the focus, ratios and drags it had when it was last on screen. Switching is therefore just an index move — `SetActive` reports whether the index actually changed, so a host can skip the repaint when it did not.

| Feature | Status |
|---------|--------|
| Several tabs in one container | Implemented (`AddTab`) |
| Hand events/draw to active tab's Layout | Implemented |
| Tab switching | Implemented (`SetActive` / `NextTab` / `PrevTab`) |
| Tab header rendering | Implemented (`TabBarWidget`, a chrome row) |
| Named leaf marks on TileLayout | Implemented |
| Generic non-tree tab content | Implemented (`Layout` interface); no second implementation yet |
| Nested layout inside a leaf | Structurally supported; focus arbitration not implemented |
| Tab close | Not implemented |
| Persist layout per tab | Not implemented |

**Design decision:** a tab is a **workspace preset**, not a separate session. One tab might hold "document + console" while another holds "charts + log". Binding a distinct session per tab is left to the application.

### The tab bar

`TabBarWidget` paints the titles on one full-width chrome row, registered with `AddRowWidget` **before** the workspace widget so it takes the top line:

```go
a.tab.AddTab("columns", secondTree)  // built at startup, active tab unchanged
a.tabBar = termforge.NewTabBarWidget(a.tab)
a.AddRowWidget(a.tabBar, 1)
a.AddWidget(a.tab)
```

It reads the titles and the active index off the `TabWidget` on every paint, so adding a tab or switching one in needs nothing kept in sync. Each title is a `Label`, and the App routes a press on a fixed chrome row (`AddRowWidget`) to that row before the host's `HandleMouse` sees it (`RowLayout.HandleRowMouse`), so the host has no tab-bar code. The bar forwards the event to its labels, and the label under the pointer switches the tab. A click on the bare part of the bar does nothing. Registered with more than one row (`AddRowWidget(bar, 2)`), the bar wraps labels that do not fit onto the next one. `MenuBar` draws its entries with the same widget.

`TabWidget.OnSwitch` runs after any switch (bar click, `gt` / `gT`, `:b`), so a host that must react, for example to re-sync its mode, sets one hook instead of calling its sync code after each path. It may run before the caller moves focus inside the new tab.

To find where a click went: `RowLayout.HandleRowMouse` (did a chrome row take it), then `Label.HandleEvent` (which label fired), then `TabWidget.SetActive` (the switch and `OnSwitch`).

Since the split tree is per tab, an application holding a `*TileLayout` in a field would go stale the moment a tab is switched in. Take the active tree from the one accessor that narrows the interface instead:

```go
func (a *App) Layout() *termforge.TileLayout {
    tree, _ := a.tab.Layout().(*termforge.TileLayout)
    return tree
}
```

Anything a host wants to reach across tabs — "focus the pane named `log`" — needs its own map from the name to the tab that holds it, because a tree only knows its own leaves. `cmd/demo` does this for `:b`.

---

## Command line

The **CmdLine** is a top-level band for **Vim-style `:` commands**, distinct from any prompt belonging to a process running inside a console pane.

```text
+--------------------------------------------------+
| : break main                                     |
+--------------------------------------------------+
```

`CmdWidget` (`cmd_widget.go`) provides:

- Vim-style `:` activation and drawing on the bottom line (row `H-1` of the terminal).
- Command history (`termforge.History`) — Up/Down navigation.
- Tab completion from the command tree (`CommandParser`).
- Enter runs the parsed command's leaf `Action`. `Esc` and a line the tree does not know reach the
  app as `SubmitMsg` (`CmdExitMode`, `CmdUnknown`) through `PostInterrupt` and its event bus.

Command mode is entered by the **application** (`:` → `ModeCommand`, `CmdWidget.Activate()`), not by `CmdWidget` alone. `Esc` returns to normal mode at the app layer.

**In the demo:** `:quit` closes the focused pane and exits on the last one; `:q!` and `Ctrl-D` exit at once. `:close` removes the focused pane, and `:vs` / `:split` add one. Unknown commands reach the app as `SubmitMsg{CmdID: CmdUnknown}`.

**Design decision:** keep the CmdLine separate from any in-pane console because:

- A console pane speaks whatever dialect its child process speaks; the CmdLine speaks **UI commands** (`:split`, `:focus`, `:close`, `:quit`).
- Users can run UI operations without sending spurious input to the child process.
- The two have different completion vocabularies.

Planned flow details: see [INPUT.md](INPUT.md#vim-like-command-system) and [COMMAND_SYSTEM.md](COMMAND_SYSTEM.md).

---

## Per-pane status line

Each leaf pane in the split tree has a one-row **status band** at local `y = c.H()` — immediately below the widget content area (`0..H-1`). This row is owned by the layout system, not by individual widget `Draw` methods.

| State | Appearance |
|-------|------------|
| Focused | Styled bar: `▎ {PaneName}` (green insert / blue normal) |
| Unfocused | Grid row unchanged; gray `{PaneName}` starting at the **4th** character |

**Draw order** (after `BuildLayout`):

1. Widget content (`Draw`)
2. Clear all pane status rows (`ClearStatusLine`) — keeps separator cells, since the row doubles as the split separator
3. Paint status on **every** leaf (`DrawStatusLine`) — focused bar vs inactive name overlay (no dash fill)

Panes set a display name via `BaseWidget.PaneName` (e.g. `"Code"`, `"Log"`) or override `DrawStatusLine`. Chrome that never occupies a pane (`TabWidget`, overlays) implements no status method at all — it is a plain `Widget`, not a `NodeWidget`. The pinned cmdline leaf is a `NodeWidget` via `BaseWidget`, but leaves `PaneName` empty, so its status paint is a no-op. Prefer `StatusLabel()` when the copyable text differs from `PaneName` (Code uses the full source path).

**Mouse on the status band** (row at `Bottom()` of the leaf, outside content):

| Gesture | Action |
|---------|--------|
| Double-click on the **name text** | Copy the full status label (path for Code); brief white highlight |
| Click or drag anywhere on the status row | Unchanged: split resize / focus — same as before status-copy |

Implementation: `status_line.go`, `status_sel.go`, `base_widget.go`, `tile_layout.go` (`drawWidgets`, `clearStatusRows`, `drawStatusLines`).

---

## Global application state

`App.State()` returns `*platform.AppState` — process-global UI state for the running session:

| Field | Purpose |
|-------|---------|
| `Mode` | Input mode: Normal / Insert / Command / Search / Completion |
| `EqualAlways` | Vim-like: when true, split ratios rebalance to equal after **Split** / close (not on every paint). `:set equalalways` also rebalances immediately. |
| `Layouts` / `RegisterLayout` / `HasLayout` | Names of layouts the application has registered, for `:layout` completion and validation |
| `CurrentLayout` | Name of the layout currently mounted |
| `MarkColor` | Focused list selection background (`:set markcolor`; default blue) |
| `MarkDimColor` | Unfocused list selection background (`:set markdimcolor`; default gray) |
| `SearchColor` | `/search` match highlight |
| `MutedColor` | Empty-list / dim text (`:set mutedcolor`; default gray) |

```go
st := app.State()
st.SetEqualAlways(true)        // :set equalalways
st.RegisterLayout("default")   // so :layout default completes and validates
st.Mode()                      // routing decisions in HandleKey
```

Application state — the domain model, selections, and colors specific to what the
application displays — belongs in the application's own session type, not here.

!!! note "Members pending relocation"
    `AppState` still carries a few members that describe a *consuming* application
    rather than the framework: `PTYOwner` (with `SetPTYOwnerHook` / `WithPTYOwner`),
    `DefaultLayoutRatios`, `LayoutLeftRatio`, and `CodeSelColor` and `EscToCode`.
    `platform/theme.go` likewise still defines breakpoint and program-counter default
    colors. These are carry-over from the extraction and are expected to move out to
    the application; do not build new framework features on them.

---

## Planned window operations

| Command | Action | Status |
|---------|--------|--------|
| `:split` / `:vsplit` | Split focused pane horizontally / vertically | **Done** (`:vs` / `:split`) |
| `:close` | Close focused pane (collapse split) | Partial |
| `:focus left/right/up/down` | Move focus | **Done** (`:window` / Ctrl-W) |
| `:tabn` / `:tabp` | Switch tabs | **Done** (`TabWidget.NextTab` / `PrevTab`; `:tab next\|prev` in the demo) |
| `:tabnew` / `:tabclose` | Create / close a tab at runtime | Planned (`AddTab` exists; there is no close) |
| `:only` | Collapse to single pane | **Done** (`:only` / Ctrl-W o) |
| `:resize +N/-N` | Adjust split ratio | Planned |

Remaining items call into `TileLayout` / `TabWidget` APIs from the command router ([INPUT.md](INPUT.md)).

---

## Related documentation

- [UI_ARCHITECTURE.md](UI_ARCHITECTURE.md) — layout engine internals
- [INPUT.md](INPUT.md) — focus and command mode
- [RENDERING.md](RENDERING.md) — split border drawing
