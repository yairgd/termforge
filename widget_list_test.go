package termforge

import (
	"testing"

	tcell "github.com/gdamore/tcell/v2"
)

type countingWidget struct{ events int }

func (w *countingWidget) HandleEvent(tcell.Event) { w.events++ }
func (w *countingWidget) Draw(Canvas)             {}

func TestWidgetListForwardsToEveryChild(t *testing.T) {
	var l WidgetList
	a, b := &countingWidget{}, &countingWidget{}
	l.Add(a)
	l.Add(b)
	l.HandleEvent(tcell.NewEventMouse(0, 0, tcell.ButtonNone, 0))
	if a.events != 1 || b.events != 1 {
		t.Fatalf("events = %d, %d, want 1, 1", a.events, b.events)
	}
}
