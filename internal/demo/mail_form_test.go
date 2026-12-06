package demo

import (
	"strings"
	"testing"

	"github.com/gdamore/tcell/v2"
	"github.com/yairgd/termforge"
)

func TestMailFormTypesTabsAndSends(t *testing.T) {
	g := termforge.NewGrid(50, 10)
	c := termforge.NewCanvas(g).WithRect(termforge.NewRect(0, 0, 50, 10))
	f := NewMailForm()
	f.Draw(c)
	for _, r := range "bob" {
		f.HandleEvent(tcell.NewEventKey(tcell.KeyRune, r, 0))
	}
	f.HandleEvent(tcell.NewEventKey(tcell.KeyTab, 0, 0))
	f.HandleEvent(tcell.NewEventKey(tcell.KeyRune, 'x', 0))
	if f.fields[0].in.Text() != "bob" || f.fields[1].in.Text() != "x" {
		t.Fatalf("to %q subject %q", f.fields[0].in.Text(), f.fields[1].in.Text())
	}
	f.Draw(c)
	last := f.Children[len(f.Children)-2].Rect() // the Send button
	f.HandleEvent(tcell.NewEventMouse(last.X(), last.Y(), tcell.ButtonPrimary, 0))
	f.HandleEvent(tcell.NewEventMouse(last.X(), last.Y(), tcell.ButtonNone, 0))
	if !strings.Contains(f.status.Text, "bob") {
		t.Fatalf("status %q", f.status.Text)
	}
}
