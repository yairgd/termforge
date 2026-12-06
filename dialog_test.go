package termforge

import (
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
)

func TestConfirm(t *testing.T) {
	g, c := newTestCanvas(40, 12)
	p := g.popups
	ok := 0
	open := func() {
		p.Draw(c)
		p.Confirm("Are you sure?", func() { ok++ })
		p.Draw(c)
	}
	key := func(k tcell.Key) { p.HandleKey(tcell.NewEventKey(k, 0, 0)) }
	click := func(x, y int) {
		p.HandleMouse(tcell.NewEventMouse(x, y, tcell.ButtonPrimary, 0))
		p.HandleMouse(tcell.NewEventMouse(x, y, tcell.ButtonNone, 0))
	}

	open()
	r := p.pops[0].rect
	if !strings.Contains(rowText(g, r.Y()+2, 40), "Are you sure?") {
		t.Fatalf("text row: %q", rowText(g, r.Y()+2, 40))
	}
	click(0, 0) // modal: outside does nothing
	key(tcell.KeyCtrlQ)
	if !p.Open() || ok != 0 {
		t.Fatalf("open %v, ok %d", p.Open(), ok)
	}
	key(tcell.KeyEscape)
	open()
	key(tcell.KeyRight) // to Cancel
	key(tcell.KeyEnter)
	if p.Open() || ok != 0 {
		t.Fatalf("after cancel: open %v, ok %d", p.Open(), ok)
	}
	open()
	key(tcell.KeyEnter) // OK is the default
	open()
	b := p.pops[0].w.(*confirmBox)
	ok0 := b.Children[1].Rect() // the OK button
	click(ok0.X(), ok0.Y())
	if p.Open() || ok != 2 {
		t.Fatalf("after ok: open %v, ok %d", p.Open(), ok)
	}
}
