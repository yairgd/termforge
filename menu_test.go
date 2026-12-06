package termforge

import (
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
)

// testMenu is a drawn bar over its popups on a 40x12 screen; ran records actions.
func testMenu() (b *MenuBar, draw func(), g *Grid, ran *[]string) {
	ran = new([]string)
	act := func(n string) func() { return func() { *ran = append(*ran, n) } }
	b = NewMenuBar(
		Menu("File",
			MenuAction("New", act("new")),
			MenuSep(),
			Menu("Recent", MenuAction("a.txt", act("a")))),
		MenuAction("About", act("about")),
	)
	g, c := newTestCanvas(40, 12)
	draw = func() {
		b.Draw(c.WithRect(NewRect(0, 0, c.W(), 1)))
		b.popups.Draw(c)
	}
	draw()
	return b, draw, g, ran
}

func click(h func(*tcell.EventMouse), x, y int) {
	h(tcell.NewEventMouse(x, y, tcell.ButtonPrimary, 0))
	h(tcell.NewEventMouse(x, y, tcell.ButtonNone, 0))
}

func barClick(b *MenuBar, x int) { click(func(e *tcell.EventMouse) { b.HandleEvent(e) }, x, 0) }

func popClick(b *MenuBar, x, y int) {
	click(func(e *tcell.EventMouse) { b.popups.HandleMouse(e) }, x, y)
}

func TestMenuBarWrapsLabels(t *testing.T) {
	b := NewMenuBar(Menu("File"), Menu("Window"), Menu("Help"))
	g, c := newTestCanvas(12, 3)
	b.Draw(c)
	if !strings.Contains(rowText(g, 0, 12), "File") || !strings.Contains(rowText(g, 1, 12), "Window") ||
		!strings.Contains(rowText(g, 2, 12), "Help") {
		t.Fatalf("rows: %q %q %q", rowText(g, 0, 12), rowText(g, 1, 12), rowText(g, 2, 12))
	}
}

func TestMenuBarTopLevelAction(t *testing.T) {
	b, _, _, ran := testMenu()
	barClick(b, 9)
	if len(*ran) != 1 || (*ran)[0] != "about" || b.popups.Open() {
		t.Fatalf("ran %v, open %v", *ran, b.popups.Open())
	}
}

func TestMenuNestedSubmenuAndAction(t *testing.T) {
	b, draw, g, ran := testMenu()
	barClick(b, 2)
	draw()
	if !strings.Contains(rowText(g, 2, 40), "New") {
		t.Fatalf("submenu not drawn: %q", rowText(g, 2, 40))
	}
	popClick(b, 4, 4) // Recent
	draw()
	if n := len(b.popups.pops); n != 2 {
		t.Fatalf("popups = %d, want 2", n)
	}
	r := b.popups.pops[1].rect
	popClick(b, r.X()+2, r.Y()+1)
	if len(*ran) != 1 || (*ran)[0] != "a" || b.popups.Open() {
		t.Fatalf("ran %v, open %v", *ran, b.popups.Open())
	}
}

func TestMenuKeys(t *testing.T) {
	b, draw, _, ran := testMenu()
	key := func(k tcell.Key) {
		b.popups.HandleEvent(tcell.NewEventKey(k, 0, 0))
		draw()
	}
	b.Open(0)
	draw()
	key(tcell.KeyDown) // skips the separator
	key(tcell.KeyRight)
	key(tcell.KeyEscape)
	if n := len(b.popups.pops); n != 1 {
		t.Fatalf("after Esc popups = %d, want 1", n)
	}
	key(tcell.KeyUp)
	key(tcell.KeyEnter)
	if len(*ran) != 1 || (*ran)[0] != "new" || b.popups.Open() {
		t.Fatalf("ran %v, open %v", *ran, b.popups.Open())
	}
}

// A press outside closes everything, and its drag and release stay with the popups.
func TestPopupPressOutsideClosesAndKeepsGesture(t *testing.T) {
	b, draw, _, _ := testMenu()
	b.Open(0)
	draw()
	p := b.popups
	for _, e := range []struct {
		x   int
		btn tcell.ButtonMask
	}{{30, tcell.ButtonPrimary}, {31, tcell.ButtonPrimary}, {31, tcell.ButtonNone}} {
		if !p.HandleMouse(tcell.NewEventMouse(e.x, 9, e.btn, 0)) {
			t.Fatalf("event %+v leaked through", e)
		}
	}
	if p.Open() || p.HandleMouse(tcell.NewEventMouse(30, 9, tcell.ButtonPrimary, 0)) {
		t.Fatal("closed popups must not take the next press")
	}
}

func TestMenuItemOncePerPress(t *testing.T) {
	b, draw, _, ran := testMenu()
	n := 0
	b.items[0].Items[0].Action = func() { n++; b.Open(0) } // reopens under the held button
	b.Open(0)
	draw()
	p := b.popups
	for range 3 {
		p.HandleMouse(tcell.NewEventMouse(3, 2, tcell.ButtonPrimary, 0))
		draw()
	}
	if n != 1 || len(*ran) != 0 {
		t.Fatalf("fired %d times, want 1", n)
	}
	p.HandleMouse(tcell.NewEventMouse(3, 2, tcell.ButtonNone, 0))
	popClick(b, 3, 2)
	if n != 2 {
		t.Fatalf("after release fired %d times, want 2", n)
	}
}

func TestPopupFrontPaintsOverAndPopRestores(t *testing.T) {
	p := &PopupLayout{}
	g, c := newTestCanvas(20, 6)
	p.Push(NewLabel("under"), 0, 0)
	p.Push(NewLabel("over"), 0, 0)
	p.Draw(c)
	if !strings.Contains(rowText(g, 0, 20), "over") {
		t.Fatalf("front = %q", rowText(g, 0, 20))
	}
	p.Pop()
	p.Draw(c)
	if !strings.Contains(rowText(g, 0, 20), "under") {
		t.Fatalf("after Pop = %q", rowText(g, 0, 20))
	}
}

func TestMenuOpensUnderWrappedLabel(t *testing.T) {
	b := NewMenuBar(Menu("File", MenuAction("a", func() {})), Menu("Window", MenuAction("b", func() {})))
	_, c := newTestCanvas(12, 6)
	b.Draw(c.WithRect(NewRect(0, 0, 12, 2)))
	barClick := press(3, 1)
	b.HandleEvent(barClick)
	if !b.popups.Open() || b.ActiveIndex() != 1 || b.popups.pops[0].rect.Y() != 2 {
		t.Fatalf("open %v, active %d", b.popups.Open(), b.ActiveIndex())
	}
}

// A popup bigger than the screen is moved to the corner, and keeps its own size.
func TestPopupLargerThanAreaIsMovedNotResized(t *testing.T) {
	p := &PopupLayout{}
	_, c := newTestCanvas(10, 3)
	p.Draw(c)
	p.Push(NewLabel("a very long popup label"), 5, 2)
	p.Draw(c)
	if r := p.pops[0].rect; r.X() != 0 || r.Y() != 2 || r.W() != 23 {
		t.Fatalf("rect %+v, want x=0 y=2 w=23", r)
	}
}

func TestMenuKeysSkipSeparators(t *testing.T) {
	b := NewMenuBar(Menu("File", MenuAction("a", func() {}), MenuSep(), MenuAction("b", func() {})))
	_, c := newTestCanvas(20, 6)
	b.Draw(c.WithRect(NewRect(0, 0, 20, 1)))
	b.Open(0)
	l := b.popups.pops[0].w.(*menuList)
	if l.selected() != 0 {
		t.Fatalf("selected %d, want 0", l.selected())
	}
	l.HandleEvent(tcell.NewEventKey(tcell.KeyDown, 0, 0))
	if l.selected() != 2 {
		t.Fatalf("selected %d, want 2 (separator skipped)", l.selected())
	}
}
