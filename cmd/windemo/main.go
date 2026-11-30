// windemo is the second demo: overlapping, movable windows in the Turbo Vision
// style. The window arrangement is a termforge.Layout (demo.DesktopLayout) hosted in
// a tab, the same slot the split tree uses in cmd/demo.
package main

import (
	tcell "github.com/gdamore/tcell/v2"

	"github.com/yairgd/termforge"
	"github.com/yairgd/termforge/internal/demo"
	"github.com/yairgd/termforge/platform"
)

type windemo struct {
	*termforge.App
	desktop *demo.DesktopLayout
}

func (w *windemo) HandleMouse(ev *tcell.EventMouse) {
	w.desktop.HandleEvent(ev)
	w.RequestFrame()
}
func (w *windemo) HandleInterrupt(*tcell.EventInterrupt) {}
func (w *windemo) HandleTTYResume()                      {}

func (w *windemo) handleKey(ev *tcell.EventKey) bool {
	switch ev.Key() {
	case tcell.KeyCtrlQ, tcell.KeyCtrlD, tcell.KeyF10:
		w.Exit()
	default:
		w.desktop.HandleEvent(ev)
	}
	return true
}

func main() {
	bar := tcell.StyleDefault.Foreground(tcell.ColorBlack).Background(tcell.ColorSilver)

	w := &windemo{App: termforge.NewApp(), desktop: demo.NewDesktopLayout()}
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
		"wheel      scroll under the pointer",
		"Ctrl-Q     quit",
	)
	files := demo.NewScrollPane("files",
		"layout.go",
		"tile_layout.go   tiling",
		"row_layout.go  rows + floats",
		"desktop_layout.go       overlapping windows",
	)
	w.desktop.Add(&demo.Window{Title: "About", Rect: termforge.NewRect(3, 2, 46, 11), Content: about})
	w.desktop.Add(&demo.Window{Title: "Keys", Rect: termforge.NewRect(30, 7, 42, 11), Content: keys})
	w.desktop.Add(&demo.Window{Title: "Layouts", Rect: termforge.NewRect(12, 12, 44, 8), Content: files})

	if err := w.addLuaWindows(); err != nil {
		panic(err)
	}

	// A tab calls BuildLayout then Draw on its content, so the desktop is hosted
	// like any Layout; registration order is the geometry: menu row, desktop, status row.
	w.AddRowWidget(demo.Bar{Text: " termforge │ windows demo", Style: bar}, 1)
	w.AddWidget(termforge.NewTabWidget("desktop", w.desktop))
	w.AddRowWidget(demo.Bar{Text: " F6 next │ drag title/◢ │ [x] close │ Ctrl-Q quit", Style: bar}, 1)

	w.RegisterModeHandler(platform.ModeNormal, w.handleKey)
	w.Run()
}
