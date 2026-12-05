package termforge

import (
	"testing"

	"github.com/gdamore/tcell/v2"
	"github.com/yairgd/termforge/platform"
)

// The App alone wires the popups: no host code for painting, mouse or keys.
func TestAppRoutesPopups(t *testing.T) {
	app := &App{appState: platform.NewAppState(), modeHandlers: ModeKeyHandlers{}}
	var keys []tcell.Key
	app.RegisterModeHandler(platform.ModeNormal, func(e *tcell.EventKey) bool {
		keys = append(keys, e.Key())
		return true
	})
	items := func() []*MenuItem { return []*MenuItem{Menu("File", MenuAction("x", func() {}))} }
	global, local := NewMenuBar(items()...), NewMenuBar(items()...)
	app.AddRowWidget(global, 1)
	app.AddRowWidget(local, 1) // stands for a bar inside a window
	app.AddWidget(&keyProbe{})
	app.AddRowWidget(Bar{Text: "status"}, 1)
	g := NewGrid(30, 12)
	g.popups = app.Popups()
	c := NewCanvas(g).WithRect(NewRect(0, 0, 30, 12))
	click := func(x, y int) {
		app.Draw(c)
		app.HandleEvent(press(x, y))
		app.Draw(c)
		app.HandleEvent(release(x, y))
		app.Draw(c)
	}

	click(2, 1)
	if local.ActiveIndex() != 0 {
		t.Fatal("local menu did not open")
	}
	click(2, 0) // one click switches to the other bar
	if global.ActiveIndex() != 0 || local.ActiveIndex() != -1 {
		t.Fatalf("global %d, local %d", global.ActiveIndex(), local.ActiveIndex())
	}
	click(2, 11) // status row
	if app.Popups().Open() {
		t.Fatal("a click on a fixed row left the menu open")
	}

	click(2, 0)
	key := func(k tcell.Key) { app.HandleEvent(tcell.NewEventKey(k, 0, 0)) }
	key(tcell.KeyDown)
	if len(keys) != 0 || !app.Popups().Open() {
		t.Fatalf("menu key leaked: %v", keys)
	}
	key(tcell.KeyCtrlQ)
	if len(keys) != 1 || app.Popups().Open() {
		t.Fatalf("shortcut: keys %v, open %v", keys, app.Popups().Open())
	}
}
