package termforge

import (
	"testing"

	"github.com/gdamore/tcell/v2"
)

// listAt draws a list on a 20x5 grid whose canvas starts at screen (2,1).
func listAt(l *WidgetList) (*Grid, Canvas) {
	g := NewGrid(30, 8)
	c := NewCanvas(g).WithRect(NewRect(2, 1, 20, 5))
	l.DrawChildren(c)
	return g, c
}

func clickLabel(text string, n *int) *Label {
	l := NewLabel(text)
	l.OnClick = func() { *n++ }
	return l
}

func TestWidgetListPlacesChildAtXY(t *testing.T) {
	var l WidgetList
	l.AddChild(NewLabel("hello"), 3, 2)
	g, _ := listAt(&l)
	if cellRune(g, 5, 3) != 'h' || cellRune(g, 9, 3) != 'o' {
		t.Fatal("label not at parent (3,2)")
	}
	if r := l.Children[0].Rect(); r.W() != 5 || r.H() != 1 {
		t.Fatalf("rect %v, want 5x1", r)
	}
}

func TestWidgetListSizeFollowsChild(t *testing.T) {
	var l WidgetList
	lb := NewLabel("ab")
	l.AddChild(lb, 0, 0)
	listAt(&l)
	if l.Children[0].Rect().W() != 2 {
		t.Fatal("width not 2")
	}
	lb.Text = "abcdef"
	listAt(&l)
	if l.Children[0].Rect().W() != 6 {
		t.Fatal("width did not follow the text")
	}
}

func TestWidgetListNegativeAnchorsToEdge(t *testing.T) {
	var l WidgetList
	l.AddChild(NewLabel("x"), -1, -1)
	g, _ := listAt(&l)
	if cellRune(g, 2+19, 1+4) != 'x' {
		t.Fatal("(-1,-1) is not the last cell")
	}
	l.AddChild(NewLabel("abc"), -1, 0) // right edge of the child on the last column
	g, _ = listAt(&l)
	if cellRune(g, 2+17, 1) != 'a' || cellRune(g, 2+19, 1) != 'c' {
		t.Fatal("a 3-wide child at -1 does not end on the last column")
	}
}

func TestWidgetListHitIsTopmost(t *testing.T) {
	var l WidgetList
	a, b := NewLabel("aaaa"), NewLabel("bb")
	l.AddChild(a, 0, 0)
	l.AddChild(b, 1, 0)
	listAt(&l)
	if l.Hit(3, 1) != Widget(b) || l.Hit(2, 1) != Widget(a) || l.Hit(2, 3) != nil {
		t.Fatal("Hit did not return the topmost child under the point")
	}
}

func TestWidgetListPressGoesToChildUnderPointer(t *testing.T) {
	var l WidgetList
	var n1, n2 int
	l.AddChild(clickLabel("one", &n1), 0, 0)
	l.AddChild(clickLabel("two", &n2), 0, 1)
	listAt(&l)
	l.ChildEvent(press(3, 2)) // second row: "two"
	l.ChildEvent(release(3, 2))
	if n1 != 0 || n2 != 1 {
		t.Fatalf("clicks %d, %d, want 0, 1", n1, n2)
	}
}

func TestWidgetListLabelFiresOncePerPress(t *testing.T) {
	var l WidgetList
	var n int
	l.AddChild(clickLabel("hello", &n), 0, 0)
	listAt(&l)
	l.ChildEvent(press(2, 1))
	l.ChildEvent(press(3, 1)) // drag with the button held
	if n != 1 {
		t.Fatalf("held press fired %d times, want 1", n)
	}
	l.ChildEvent(release(3, 1))
	l.ChildEvent(press(3, 1))
	if n != 2 {
		t.Fatalf("second press: %d clicks, want 2", n)
	}
}

// A button held down outside a child and dragged onto it is a drag, not a click.
func TestWidgetListDragOntoChildIsNotAClick(t *testing.T) {
	var l WidgetList
	var n int
	l.AddChild(clickLabel("x", &n), 0, 2)
	listAt(&l)
	l.ChildEvent(press(2, 1)) // empty cell
	l.ChildEvent(press(2, 3)) // dragged onto the label
	if n != 0 {
		t.Fatal("drag onto the child fired")
	}
}

// The child that got the press keeps the drag and the release, wherever they go.
func TestWidgetListPressOwnerKeepsTheGesture(t *testing.T) {
	var l WidgetList
	rec := &countingWidget{}
	l.AddChild(rec, 0, 0)
	listAt(&l)
	l.ChildEvent(press(2, 1))
	l.ChildEvent(press(25, 6)) // drag far outside
	l.ChildEvent(release(25, 6))
	if rec.events != 3 {
		t.Fatalf("owner saw %d events, want 3", rec.events)
	}
	l.ChildEvent(release(25, 6)) // gesture over: a stray release goes nowhere
	if rec.events != 3 {
		t.Fatal("owner kept the gesture after the release")
	}
}

func TestPressOwnerCaptureNilSwallowsGesture(t *testing.T) {
	var p pressOwner
	p.capture(nil)
	if !p.forward(tcell.NewEventMouse(1, 1, tcell.ButtonPrimary, 0)) {
		t.Fatal("captured gesture not swallowed")
	}
	if !p.forward(tcell.NewEventMouse(1, 1, tcell.ButtonNone, 0)) {
		t.Fatal("release not swallowed")
	}
	if p.forward(tcell.NewEventMouse(1, 1, tcell.ButtonNone, 0)) {
		t.Fatal("gesture still owned after the release")
	}
}

func TestWidgetListClippedChildGetsNothing(t *testing.T) {
	var l WidgetList
	var n int
	l.AddChild(clickLabel("x", &n), 0, 9) // below the 5-row canvas
	listAt(&l)
	l.ChildEvent(press(2, 6))
	if n != 0 || l.Children[0].Rect().H() != 0 {
		t.Fatal("clipped child was hit")
	}
}

func TestWidgetListFocus(t *testing.T) {
	var l WidgetList
	var n int
	text := NewLabel("text") // no OnClick: cannot take focus
	a, b := clickLabel("a", &n), clickLabel("b", &n)
	l.AddChild(text, 0, 0)
	l.AddChild(a, 0, 1)
	l.AddChild(b, 0, 2)
	if l.Focused() != nil {
		t.Fatal("zero list has a focus")
	}
	l.FocusNext(1)
	if l.Focused() != Widget(a) || !a.Selected {
		t.Fatal("first FocusNext should land on the first focusable child")
	}
	l.FocusNext(1)
	l.FocusNext(1) // wraps past the end and over the text label
	if l.Focused() != Widget(a) || b.Selected {
		t.Fatal("FocusNext did not wrap and skip the text label")
	}
	l.FocusNext(-1)
	if l.Focused() != Widget(b) || a.Selected {
		t.Fatal("FocusNext(-1) did not wrap back")
	}
	l.SetFocusIndex(-1)
	if l.Focused() != nil || b.Selected {
		t.Fatal("SetFocusIndex(-1) did not clear focus")
	}
}

type countingWidget struct{ events int }

func (w *countingWidget) HandleEvent(tcell.Event) { w.events++ }
func (w *countingWidget) Draw(Canvas)             {}
func (w *countingWidget) Size() (int, int)        { return 5, 1 }

func TestWidgetListKeysGoToEveryChild(t *testing.T) {
	var l WidgetList
	a, b := &countingWidget{}, &countingWidget{}
	l.AddChild(a, 0, 0)
	l.AddChild(b, 0, 1)
	l.ChildEvent(tcell.NewEventKey(tcell.KeyEnter, 0, 0))
	if a.events != 1 || b.events != 1 {
		t.Fatalf("events = %d, %d, want 1, 1", a.events, b.events)
	}
}
