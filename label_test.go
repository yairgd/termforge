package termforge

import "testing"

func TestLabelDraws(t *testing.T) {
	g := NewGrid(20, 5)
	pane := NewCanvas(g).WithRect(NewRect(2, 1, 10, 3))
	l := NewLabel("hello")
	l.Draw(pane.WithRect(pane.ChildRect(0, 1, 10, 1)))
	if cellRune(g, 2, 2) != 'h' || cellRune(g, 6, 2) != 'o' {
		t.Fatal("text not at the label row")
	}
}

func TestLabelSizeIsItsText(t *testing.T) {
	l := NewLabel("héllo")
	if w, h := l.Size(); w != 5 || h != 1 {
		t.Fatalf("size %dx%d, want 5x1", w, h)
	}
}

func TestLabelFiresOncePerPress(t *testing.T) {
	l := NewLabel("x")
	clicked := 0
	l.OnClick = func() { clicked++ }
	l.HandleEvent(press(0, 0))
	l.HandleEvent(press(0, 0)) // drag with the button held
	if clicked != 1 {
		t.Fatalf("held press fired %d times, want 1", clicked)
	}
	l.HandleEvent(release(0, 0))
	l.HandleEvent(press(0, 0))
	if clicked != 2 {
		t.Fatalf("second press: %d clicks, want 2", clicked)
	}
}

func TestLabelFocus(t *testing.T) {
	l := NewLabel("x")
	if l.CanFocus() {
		t.Fatal("a label without OnClick took focus")
	}
	l.OnClick = func() {}
	l.SetFocused(true)
	if !l.CanFocus() || !l.Selected {
		t.Fatal("clickable label should take focus and show selected")
	}
}
