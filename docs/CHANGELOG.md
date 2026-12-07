---
title: Changelog
description: Release history for termforge — what changed in each tagged version, and what to watch for when upgrading.
---

# Changelog

Release history for termforge. Each version is a Go module release, resolvable with
`go get github.com/yairgd/termforge@vX.Y.Z`; tags are listed on the
[GitHub releases page](https://github.com/yairgd/termforge/releases).

## Unreleased

One mechanism for a widget's children, and one frame function. Breaking changes to the popup and frame API, listed below.

### Breaking

- `Widget` has a new method, `Size() (w, h int)`: the shape a widget wants when a parent places it by x,y (a `Label` is its text wide and one row high). `0, 0` means no preference; embedding `BaseWidget` gives that for free, any other widget adds `func (w *T) Size() (int, int) { return 0, 0 }`.
- `PopupLayout.Push(w, rect)` is now `Push(w Widget, x, y)`: a popup says how big it is through `Widget.Size()` (0, 0 means the whole area), the caller only says where. A popup larger than the screen is moved to the corner and cut, not shrunk.
- `Canvas.DrawBox`, `BoxRunes`, `BoxSingle` and `BoxDouble` are removed; use `Canvas.DrawFrame(line, style)` (`LineSingle`, `LineBold`, `LineDouble`), which joins lines drawn into the frame, such as menu separators.
- `Label.Rect()` is removed; the list that holds the label owns its hit rect.

### Added

- `WidgetList`: children placed by `AddChild(widget, x, y)`; a child sizes itself (`Widget.Size()`, e.g. a `Label` is its text wide and one row high). Negative x or y counts from the right or bottom edge. It also routes presses and drags to the child under the pointer and moves focus between children (`FocusNext`).
- Window chrome (`[x]`, title, `◢`), tab bar labels, the confirm box and menu rows are all children in such a list.
- Double-line frames for the active desktop window, and double tile separators inside it.

## v0.16.0

Menus and popups; see the [release notes](https://github.com/yairgd/termforge/releases/tag/v0.16.0). No breaking changes to the published API.

### Menu bar and popups

- `MenuBar`: a Turbo Vision-style menu bar declared with a small DSL (`Menu`, `MenuAction`, `MenuSep`); actions are the application's own closures. A label runs its action or opens a vertical submenu, and submenus nest.
- `MenuBar` draws its entries with `TabBarWidget`. Both now wrap labels that do not fit onto the next row when the bar is given more than one.
- `PopupLayout`: a stack of popups. A new one opens in front, closing it brings the previous one forward, and a press outside closes them all. The App owns one (`App.Popups()`), paints it over the widgets and offers it mouse and keys first, so hosts wire nothing.
- `PopupLayout.Confirm(text, onOK)`: a modal OK / Cancel message box.
- `MenuPane`: window content with its own menu bar over a content widget; its submenus open over the whole screen.
- See [Menu bar and popups](WINDOW_MANAGEMENT.md#menu-bar-and-popups).

### Overlapping windows are part of the library

- `DesktopLayout`, `Window`, `Backdrop` and `Bar` moved from `internal/demo` into the root `termforge` package, with exported `Raise`, `Remove`, `Cycle` and `Zoom`.

### Windows demo

- `cmd/windemo` has a menu bar: **File** (new window, close window, quit), **Window** (next, zoom, and an **Open** submenu that raises or reopens a window; with `-tags lua` it lists the Lua windows too) and **About**. Windows made with **File → New window** carry the same menu on their first row.
- `F10` now opens the menu; `Ctrl-Q` is the only quit key (`F10` and `Ctrl-D` no longer quit). Quitting asks for confirmation.

### Docs

- [Input](INPUT.md), [UI Architecture](UI_ARCHITECTURE.md), [Rendering](RENDERING.md) and [Window Management](WINDOW_MANAGEMENT.md) describe the current event loop (event batches, a paint tick), input routing (popups first, one receiver per mouse event), the application event bus (`platform.EventBus`) and the app lifecycle. They had still described the removed `HandleCoreEvents` loop.

## v0.15.0

- Added `Canvas.DrawBox(runes, style)` with the `BoxSingle` and `BoxDouble` rune sets (`BoxRunes`). It paints a frame around the canvas cell by cell, without joining the pane separators underneath. The completion popup, the help overlay and the demo desktop windows use it instead of their own copies.

## v0.14.0

### Layout types renamed (breaking)

The three `Layout` implementations now share one naming scheme: `WidgetTree` → `TileLayout` (`NewWidgetTree` → `NewTileLayout`), `WidgetsList` → `RowLayout`, and the demo's `Desktop` → `DesktopLayout`. Behavior is unchanged; update the identifiers.

### Chrome rows get their clicks from the layout (breaking)

- `RowLayout.HandleRowMouse` routes a press on a fixed row (`AddRowWidget`) and the drag and release after it to that row. The App calls it before the host's `HandleMouse`, so hosts no longer hit-test the tab bar.
- `Label` is a `Widget`: `HandleEvent` runs `OnClick` once per press inside its visible rect. `Label.Click` is removed.
- `TabBarWidget` is built from labels; `TabBarWidget.TabAt` is removed. Delete the host block that called it.
- Added `TabWidget.OnSwitch` (runs after any tab switch) and `WidgetList` (a widget's children, with event forwarding).
- Added `TableWidget.OnRowClick`: runs once per press on a data row, after the row is selected (a drag does not run it again). Hosts no longer hit-test rows with `HitDataRow` and their own press flag.
- Design rule for new widgets: a widget handles its own mouse input and reports through an `On<Thing>` callback (`Label.OnClick`, `TableWidget.OnRowClick`, `TabWidget.OnSwitch`); see [UI Architecture](UI_ARCHITECTURE.md). The windemo close box `[x]` is now a `Label`.
- Files renamed after their types: `widgets_list.go` → `row_layout.go`, `widget_tree.go` → `tile_layout.go`, demo `desktop.go` → `desktop_layout.go`.

### Overlapping-windows demo

`cmd/windemo` (`task run:windemo`) is a Turbo Vision-style desktop: overlapping windows over a backdrop, with raise, drag, resize and close. It is a third `Layout` next to `TileLayout` and `RowLayout`, built in `internal/demo` with no library change. See [Window Management](WINDOW_MANAGEMENT.md#a-layout-is-a-window-manager).

With `-tags lua` (`task run:windemo:lua`) it also opens a Lua window (LED matrix over the Lua console in a two-tile split) and an About Lua window.

### `ptyx.FromMaster`

`ptyx.FromMaster(master *os.File)` builds a `TTY` around a PTY master this process did not
open, for example one received from another process over a unix socket (`SCM_RIGHTS`). It
uses the same reader as `Start` and `Open`, so `Subscribe`, `SendRaw` and `SetSize` work on
it. There is no child process: `Pid` is 0 and `Close` only closes the file.

### Services: local by default, token, loopback listener

- `service.Service.Remote` — only services marked `Remote` are served over REST and MCP; the rest stay callable from Lua and in-process code. **Behavior change:** a service is no longer served remotely unless it sets `Remote: true`.
- `service.WithToken` (bearer check) and `service.ListenLoopback` (loopback-only listener); `service.Args.Int`.

### Ctrl-C hook (`CompositeTerminal.SetInterruptHandler`)

A host whose program cannot be signalled (an embedded interpreter, not a child process) can
make Ctrl-C call a function instead of sending `^C`: `term.SetInterruptHandler(lua.Interrupt)`.
A selection is still copied first. The Lua pane in the demo uses it.

### Detachable sessions (`termforge/detach`)

A program can keep running when its terminal goes away and be attached again from another
terminal, without tmux: `myapp --session NAME`, `Ctrl-]` to detach, `--attach NAME`,
`--sessions`. The app opts in with one call, `detach.Handle("myapp")`, at the top of `main`;
the demo does. See [Detachable sessions](DETACH.md).

### Embedded Lua (`termforge/lua`)

A C Lua 5.4 interpreter built into the module through cgo, with Lua's own REPL running on
a PTY so a `CompositeTerminal` shows it like any other program, and a plugin API to call Go
from Lua. See [Embedded Lua](LUA.md). The demo gains a third tab with a pixel matrix driven
from the console (`mat.plot`, `mat.line`). It is opt-in: `go build -tags lua` (needs a C
compiler; Lua and the linenoise line editor are vendored, no system library); the default
build stays pure Go.

### App chrome is a layout

The App held a flat widget slice and handed the application a `HandleResize` hook to
assign rects into it by index. Both consumers wrote the same three lines against `w[0]`,
`w[1]`, `w[2]`, behind a `len(w) < 3` guard that silently skipped layout whenever the
registration order changed. Chrome is now a `WidgetsList` — the flat `Layout`
implementation, the counterpart of `WidgetTree` one level up — and placement is stated
where the widget is registered:

```go
app.AddWidget(tabWidget)               // fills the rows the fixed ones leave over
app.AddRowWidget(completionBar, 1)     // full-width band, in registration order
app.AddRowWidget(cmdWidget, 1)
app.AddFloatingWidget(help, helpRect)  // rect recomputed per frame, owns no rows
```

`BuildLayout` stacks the rows top to bottom and gives the fill widget what is left, so the
usual banding — workspace `H-2`, wildmenu on row `H-2`, cmdline on row `H-1` — falls out of
the registration order instead of being arithmetic in every app. Geometry is rebuilt on
every frame and on every `UpdateCanvas`, which also fixes the negative rect the old code
handed the workspace on a canvas shorter than the bands.

### Upgrading

- **`AppApi.HandleResize` is gone.** Delete the method. `UpdateCanvas` reallocates the grid
  and the layouts recompute from the new canvas, so there is nothing left for an app to do
  on a resize.
- **`App.Widgets()`, `WidgetNode` and `WidgetNode.SetRect` are gone.** Rect assignment
  becomes the `Add*` call that matches the placement, and widget hit-testing becomes
  `App.WidgetRect`:

  ```go
  // before — in HandleResize
  w := app.Widgets()
  w[2].SetRect(c.ChildRect(0, c.H()-1, c.W(), 1))
  // before — hit test
  for _, n := range app.Widgets() {
      if n.Widget() == cmdWidget {
          r = n.Rect()
      }
  }

  // after — in setup
  app.AddRowWidget(cmdWidget, 1)
  // after — hit test
  r := app.WidgetRect(cmdWidget)
  ```

- **`NewApp` allocates the canvas.** It calls `UpdateCanvas` itself, so the startup
  `HandleResize()` an app made after `Init` can be dropped.
- **Rows always reserve their height**, painted or not — the same as the hand-written
  bands, but there is no "collapse when inactive" placement yet.

## v0.1.0

First tagged release: a Vim-inspired terminal application framework for Go on top of
[tcell](https://github.com/gdamore/tcell), extracted from
[gdbforge](https://yairgd.github.io/gdbforge/), where this code grew in-tree as
`internal/termui` and its supporting packages.

### Highlights

    20|- **Windowing** — recursive binary split tree, drag-to-resize separators, `equalalways` rebalancing, named leaf marks, tabs; `Tab.Content` is a `Layout` interface with `WidgetTree` as the tiling implementation.
- **Chrome** — `CmdWidget` command line, wildmenu completion bar, per-pane status lines — all ordinary widgets, no popup compositor.
- **Commands** — hierarchical command tree, incremental parser, builder DSL, prefix completion, rest-args leaves, dynamic completion callbacks.
- **Input** — interaction modes, multi-key sequence trie (`<C-w>h`), mouse focus / selection / resize, CLIPBOARD and PRIMARY integration.
- **Panes** — `DocumentView` and `ScrollDocument` over a line buffer, `TableWidget` for columnar lists, `CompositeTerminal` for PTY-backed child processes, `LoggerWidget`.
- **Rendering** — widgets draw in local coordinates through `Canvas` → `Grid` → tcell, against an off-screen grid with a single front buffer.
- **Plumbing** — `ptyx` PTY sessions and TTY allocation, `execcli` to run a command on a PTY, `devport` serial helper, `CoalesceRunner` burst scheduler, `ChildProcCtl` process-group supervision.
- **Domain-free by construction** — nothing about GDB, Delve or MCP came along, and `scripts/check_imports.sh` enforces that `platform` stays the dependency-free base and that no termforge package imports a consuming application.
- **Example application** — [`cmd/demo`](DEMO.md): four panes in a nested split tree, a `:` command line with Tab completion, a floating help window, and mouse-driven focus, resize, scrolling and selection — with no debugger in it.
- **Docs and CI** — this documentation site, a Taskfile, and GitHub Actions for build / vet / test / import guardrails plus docs publishing.
    30|
### The one API change made during extraction

The framework used to hardcode debugger prompt strings, and branched its own scroll logic
on them. A terminal pane now takes that vocabulary from the application, so Home/End
versus scrollback navigation is application policy rather than framework knowledge:

```go
term.SetPromptPrefixes(termforge.PromptPrefixes{
    Console: []string{"(gdb) ", "(dlv) "},  // rows where Home/End edit the line
    Strip:   []string{"(gdb) ", "(dlv) ", "> "},
    40|})
```

termforge ships no default prompt vocabulary. See [Input](INPUT.md) for where this sits in
the dispatch order.

### Adopting v0.1.0

- **Six direct dependencies**: `tcell/v2`, `creack/pty`, `gitpod-io/xterm-go`,
  `golang.design/x/clipboard`, `golang.org/x/sys`, `go.bug.st/serial`. No debugger, no
  syntax highlighter, no Lua interpreter.
    50|- **Pre-1.0, so the API can still move.** This surface was shaped by a single consumer;
  it will be revised against the second one rather than frozen now.
- **tcell appears in the public API** — `Widget.HandleEvent(ev tcell.Event)` and
  `KeyHandler func(ev *tcell.EventKey) bool` expose it deliberately. Abstracting over one
  implementation would produce the wrong abstraction, so this is documented as a
  limitation rather than presented as a design goal. See
  [UI Architecture](UI_ARCHITECTURE.md#design-goals).
- **No history before the extraction.** termforge starts at its initial commit, so
  `git blame` does not reach back into gdbforge.
