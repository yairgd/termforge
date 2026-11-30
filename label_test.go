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

func TestLabelFiresOncePerPress(t *testing.T) {
	g := NewGrid(20, 5)
	pane := NewCanvas(g).WithRect(NewRect(2, 1, 10, 3))
	l := NewLabel("hello")
	clicked := 0
	l.OnClick = func() { clicked++ }
	l.Draw(pane.WithRect(pane.ChildRect(0, 1, 10, 1)))

	l.HandleEvent(press(2, 1)) // above the label
	l.HandleEvent(release(2, 1))
	if clicked != 0 {
		t.Fatal("press above the label hit")
	}
	l.HandleEvent(press(11, 2)) // the padded row counts
	l.HandleEvent(press(11, 2)) // drag with the button held
	l.HandleEvent(press(4, 2))
	if clicked != 1 {
		t.Fatalf("held press fired %d times, want 1", clicked)
	}
	l.HandleEvent(release(4, 2))
	l.HandleEvent(press(4, 2))
	if clicked != 2 {
		t.Fatalf("second press: %d clicks, want 2", clicked)
	}
}

// A button held down outside the label and dragged onto it is a drag, not a click.
func TestLabelIgnoresDragOntoIt(t *testing.T) {
	g := NewGrid(20, 5)
	pane := NewCanvas(g).WithRect(NewRect(0, 0, 10, 3))
	l := NewLabel("x")
	clicked := 0
	l.OnClick = func() { clicked++ }
	l.Draw(pane.WithRect(pane.ChildRect(0, 1, 10, 1)))
	l.HandleEvent(press(5, 0))
	l.HandleEvent(press(5, 1))
	if clicked != 0 {
		t.Fatal("drag onto the label fired")
	}
}

func TestLabelFollowsPan(t *testing.T) {
	g := NewGrid(20, 5)
	pane := NewCanvas(g).WithRect(NewRect(0, 0, 10, 3)).WithOrigin(Point{Y: 2})
	l := NewLabel("x")
	l.Draw(pane.WithRect(pane.ChildRect(0, 2, 10, 1))) // content row 2 is at pane row 0
	if r := l.Rect(); r.Y() != 0 {
		t.Fatalf("label screen y = %d, want 0", r.Y())
	}
}

// A label scrolled out of the pane keeps no hit area.
func TestLabelClippedAwayCannotBeClicked(t *testing.T) {
	g := NewGrid(20, 10)
	pane := NewCanvas(g).WithRect(NewRect(0, 0, 10, 3))
	l := NewLabel("x")
	clicked := 0
	l.OnClick = func() { clicked++ }
	cv := pane.WithRect(pane.Rect())               // pane is the clip
	l.Draw(cv.WithRect(cv.ChildRect(0, 5, 10, 1))) // below the pane
	l.HandleEvent(press(3, 5))
	if clicked != 0 {
		t.Fatal("clipped label fired")
	}
}
