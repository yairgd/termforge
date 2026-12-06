## termforge v0.16.0

Menus and popups. A Turbo Vision-style menu bar declared in Go, a popup stack the `App` owns
and routes for you, a modal OK / Cancel box, and the overlapping-windows layout promoted from
the demo into the library.

### Highlights

- **`MenuBar`** — declared with a small DSL; the actions are the application's own closures,
  so they see its state. A top-level label runs an action or opens a submenu, and submenus nest.

  ```go
  menu := termforge.NewMenuBar(
      termforge.Menu("File",
          termforge.MenuAction("New window", app.newWindow),
          termforge.MenuSep(),
          termforge.MenuAction("Quit", app.confirmQuit)),
      termforge.MenuAction("About", app.showAbout),
  )
  app.AddRowWidget(menu, 1)   // that is all the wiring
  ```

- **`App.Popups()`** — one `PopupLayout` per app, painted over every widget and offered every
  key and mouse event first. New popups open in front, closing one brings the previous one
  forward, and a press outside closes them all. Menu bars find it themselves, wherever they are.
- **`PopupLayout.Confirm(text, onOK)`** — a modal OK / Cancel box on the same stack:

  ```go
  app.Popups().Confirm("Are you sure you want to quit?", app.Exit)
  ```

- **`MenuPane`** — window content with its own menu bar on the top row; its submenus open over
  the whole screen, not clipped to the window.
- **`DesktopLayout`** — overlapping, movable, resizable windows (`Window`, `Backdrop`, `Bar`)
  are now part of the library, with `Raise`, `Remove`, `Cycle` and `Zoom`.
- **`TabBarWidget` wraps** — registered with more than one row, labels that do not fit move to
  the next one. `MenuBar` is drawn with the same widget.

### Try it

```bash
go run github.com/yairgd/termforge/cmd/windemo@v0.16.0
```

`F10` opens the menu, **File → New window** makes a window with its own menu, and `Ctrl-Q`
asks before quitting.

### Upgrading

No breaking changes to the published API. `NewTabBarWidget` and a one-row tab bar behave
as before.

### Notes

- **Docs** now describe the current event loop, input routing (popups first, one receiver per
  mouse event), the application event bus and the app lifecycle; older pages still described
  the removed `HandleCoreEvents` loop.
- **Not yet:** a key to open a window's own menu, Left / Right between top-level menus, and a
  public way for a dialog written outside termforge to be modal.

See the [changelog](https://yairgd.github.io/termforge/CHANGELOG/) for the full list.
