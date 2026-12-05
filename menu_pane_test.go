package termforge

import (
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
)

// A window's own bar opens in the screen's stack, outside the window, and the
// release of the opening click still reaches the desktop.
func TestMenuPaneBarInsideWindow(t *testing.T) {
	ran := 0
	bar := NewMenuBar(Menu("File", MenuAction("One", func() {}), MenuAction("Two", func() {}),
		MenuAction("Three", func() {}), MenuAction("Four", func() { ran++ })))
	body := &keyProbe{}
	d := NewDesktopLayout()
	g, c := newTestCanvas(60, 20)
	popups := g.popups
	d.BuildLayout(c)
	d.Add(&Window{Title: "w", Rect: NewRect(2, 2, 20, 4), Content: NewMenuPane(bar, body)})
	draw := func() { d.Draw(c); popups.Draw(c) }
	draw()
	if !strings.Contains(rowText(g, 3, 60), "File") || !strings.Contains(rowText(g, 4, 60), "....") {
		t.Fatalf("pane rows: %q %q", rowText(g, 3, 60), rowText(g, 4, 60))
	}
	send := func(x, y int, b tcell.ButtonMask) {
		e := tcell.NewEventMouse(x, y, b, 0)
		if !popups.HandleMouse(e) {
			d.HandleEvent(e)
		}
		draw()
	}
	send(5, 3, tcell.ButtonPrimary)
	send(5, 3, tcell.ButtonNone)
	if !popups.Open() || d.drag.kind != dragNone {
		t.Fatalf("open %v, desktop drag %v", popups.Open(), d.drag.kind)
	}
	send(7, 8, tcell.ButtonPrimary) // "Four", below the window
	send(7, 8, tcell.ButtonNone)
	if ran != 1 || popups.Open() {
		t.Fatalf("ran %d, open %v", ran, popups.Open())
	}
	d.HandleEvent(tcell.NewEventKey(tcell.KeyRune, 'x', 0))
	if body.keys != 1 {
		t.Fatalf("content keys = %d, want 1", body.keys)
	}
}
