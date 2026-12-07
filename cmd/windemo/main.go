// windemo is the second demo: overlapping, movable windows in the Turbo Vision
// style: a menu bar over a termforge.DesktopLayout, both added straight to the
// app, no tab.
package main

import (
	"fmt"
	"slices"

	tcell "github.com/gdamore/tcell/v2"

	"github.com/yairgd/termforge"
	"github.com/yairgd/termforge/internal/demo"
	"github.com/yairgd/termforge/platform"
)

type windemo struct {
	*termforge.App
	desktop *termforge.DesktopLayout
	menu    *termforge.MenuBar

	about, keys, layouts, mail *termforge.Window
	newCount                   int
	openItems                  []*termforge.MenuItem // extra Window > Open entries (Lua build)
}

func (w *windemo) HandleMouse(ev *tcell.EventMouse) {
	w.desktop.HandleEvent(ev)
	w.RequestFrame()
}
func (w *windemo) HandleInterrupt(*tcell.EventInterrupt) {}
func (w *windemo) HandleTTYResume()                      {}

func (w *windemo) handleKey(ev *tcell.EventKey) bool {
	switch ev.Key() {
	case tcell.KeyCtrlQ:
		w.confirmQuit()
	case tcell.KeyF10:
		w.menu.Open(0)
	default:
		w.desktop.HandleEvent(ev)
	}
	return true
}

// show raises win, adding it back first if it was closed.
func (w *windemo) show(win *termforge.Window) {
	if !slices.Contains(w.desktop.Windows(), win) {
		w.desktop.Add(win)
	}
	w.desktop.Raise(win)
}

func (w *windemo) newWindow() {
	w.newCount++
	title := fmt.Sprintf("Window %d", w.newCount)
	step := w.newCount % 8
	// The window gets the same menu as the app, on its own first row.
	bar := w.buildMenu()
	body := demo.NewScrollPane(title, "opened from File > New window")
	body.SetClipboard(w.ClipboardIO())
	w.desktop.Add(&termforge.Window{
		Title:   title,
		Rect:    termforge.NewRect(4+3*step, 2+step, 40, 9),
		Content: termforge.NewMenuPane(bar, body),
	})
}

func (w *windemo) confirmQuit() {
	w.Popups().Confirm("Are you sure you want to quit?", w.Exit)
}

// buildMenu declares the menu bar; the actions are closures over the app.
func (w *windemo) buildMenu() *termforge.MenuBar {
	return termforge.NewMenuBar(
		termforge.Menu("File",
			termforge.MenuAction("New window", w.newWindow),
			termforge.MenuAction("Close window", func() { w.desktop.Remove(w.desktop.Top()) }),
			termforge.MenuSep(),
			termforge.MenuAction("Quit  Ctrl-Q", w.confirmQuit),
		),
		termforge.Menu("Window",
			termforge.MenuAction("Next  F6", w.desktop.Cycle),
			termforge.MenuAction("Zoom", func() { w.desktop.Zoom(w.desktop.Top()) }),
			termforge.MenuSep(),
			termforge.Menu("Open", append([]*termforge.MenuItem{
				termforge.MenuAction("About", func() { w.show(w.about) }),
				termforge.MenuAction("Keys", func() { w.show(w.keys) }),
				termforge.MenuAction("Layouts", func() { w.show(w.layouts) }),
				termforge.MenuAction("Mail", func() { w.show(w.mail) }),
			}, w.openItems...)...),
		),
		termforge.MenuAction("About", func() { w.show(w.about) }),
	)
}

func main() {
	bar := tcell.StyleDefault.Foreground(tcell.ColorBlack).Background(tcell.ColorSilver)

	w := &windemo{App: termforge.NewApp(), desktop: termforge.NewDesktopLayout()}
	defer w.Close()
	w.App.Api = w

	about := demo.NewScrollPane("about",
		"A Layout is a window manager.",
		"",
		"BuildLayout decides where each window is",
		"and how big (here: keeps rects on screen).",
		"Draw paints the backdrop, then the windows",
		"bottom to top: paint order is z-order.",
		"HandleEvent sends keys to the top window",
		"and the mouse to the window under it.",
	)
	keys := demo.NewScrollPane("keys",
		"click      raise a window",
		"drag title move it",
		"2x title   zoom / restore",
		"drag ◢    resize it",
		"[x]        close it",
		"F6         next window",
		"F10        menu",
		"wheel      scroll under the pointer",
		"Ctrl-Q     quit",
	)
	files := demo.NewScrollPane("files",
		"layout.go",
		"tile_layout.go   tiling",
		"row_layout.go  rows + floats",
		"desktop_layout.go  overlapping windows",
		"menu.go, popup_layout.go  menus",
	)
	w.about = &termforge.Window{Title: "About", Rect: termforge.NewRect(3, 2, 46, 11), Content: about}
	w.keys = &termforge.Window{Title: "Keys", Rect: termforge.NewRect(30, 7, 42, 12), Content: keys}
	w.layouts = &termforge.Window{Title: "Layouts", Rect: termforge.NewRect(12, 12, 44, 8), Content: files}
	w.mail = &termforge.Window{Title: "Mail", Rect: termforge.NewRect(8, 4, 56, 12), Content: demo.NewMailForm()}
	for _, win := range []*termforge.Window{w.about, w.keys, w.layouts, w.mail} {
		w.desktop.Add(win)
	}

	if err := w.addLuaWindows(); err != nil {
		panic(err)
	}
	w.menu = w.buildMenu() // after the Lua windows, which add menu entries

	// Registration order is the geometry: menu row, desktop, status row.
	w.AddRowWidget(w.menu, 1)
	w.AddWidget(w.desktop)
	w.AddRowWidget(termforge.Bar{Text: " F10 menu │ F6 next │ drag title/◢ │ [x] close │ Ctrl-Q quit", Style: bar}, 1)

	w.RegisterModeHandler(platform.ModeNormal, w.handleKey)
	w.Run()
}
