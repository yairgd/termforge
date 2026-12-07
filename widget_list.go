package termforge

import "github.com/gdamore/tcell/v2"

// sizeOf is the shape a child asks for; one that has no preference (0, 0) gets all the
// room that is left.
func sizeOf(w Widget, availW, availH int) (int, int) {
	if cw, ch := w.Size(); cw != 0 || ch != 0 {
		return cw, ch
	}
	return availW, availH
}

// Placed is a child and its x,y in the parent's canvas; negative counts from the
// right/bottom edge (-1 is the last cell).
type Placed struct {
	Widget Widget
	X, Y   int
	rect   Rect // screen rect of the last DrawChildren; empty when clipped away
}

// Rect is where the child was last drawn on screen, empty if it was not (or is
// clipped away), so a hidden child cannot be hit.
func (p *Placed) Rect() Rect { return p.rect }

// WidgetList is the children of a widget, bottom to top. It is the one way a widget
// holds children: AddChild(widget, x, y), then DrawChildren and ChildEvent from the
// owner's Draw and HandleEvent. A private widget embeds it; a public type keeps it in a
// private field so its API does not grow AddChild.
type WidgetList struct {
	Children []*Placed
	pressed  *Placed // child that got the press; it keeps the drag and the release
	held     bool    // primary was down at the previous event, to tell a press from a drag
	focused  *Placed // nil for none; a child that left Children no longer counts
}

// AddChild appends w at (x, y) in front of the others and returns its wrapper.
func (l *WidgetList) AddChild(w Widget, x, y int) *Placed {
	p := &Placed{Widget: w, X: x, Y: y}
	l.Children = append(l.Children, p)
	return p
}

// DrawChildren paints every child on the canvas cell it asks for.
func (l *WidgetList) DrawChildren(c Canvas) {
	for _, p := range l.Children {
		x, y := p.X, p.Y
		w, h := sizeOf(p.Widget, max(c.W()-max(x, 0), 0), max(c.H()-max(y, 0), 0))
		if x < 0 {
			x += c.W() - w + 1
		}
		if y < 0 {
			y += c.H() - h + 1
		}
		cc := c.WithRect(c.ChildRect(x, y, w, h))
		p.rect = cc.visibleRect()
		p.Widget.Draw(cc)
	}
}

// Hit is the front-most child under a screen point, or nil.
func (l *WidgetList) Hit(sx, sy int) Widget {
	if p := l.hitPlaced(sx, sy); p != nil {
		return p.Widget
	}
	return nil
}

func (l *WidgetList) hitPlaced(sx, sy int) *Placed {
	for i := len(l.Children) - 1; i >= 0; i-- {
		if l.Children[i].rect.Contains(sx, sy) {
			return l.Children[i]
		}
	}
	return nil
}

// ChildEvent gives a press to the child under the pointer, and that child keeps the
// drag and the release. Hover and wheel go to the child under the pointer; anything
// else (keys) goes to every child.
func (l *WidgetList) ChildEvent(ev tcell.Event) {
	e, ok := ev.(*tcell.EventMouse)
	if !ok {
		for _, p := range l.Children {
			p.Widget.HandleEvent(ev)
		}
		return
	}
	primary := e.Buttons()&tcell.ButtonPrimary != 0
	if primary && !l.held && l.pressed == nil {
		l.pressed = l.hitPlaced(e.Position())
	}
	l.held = primary
	switch {
	case l.pressed != nil:
		l.pressed.Widget.HandleEvent(e)
		if !primary {
			l.pressed = nil // any non-primary event ends it, even a lost release
		}
	case !primary: // a held button that began elsewhere is a drag, not for us
		if w := l.Hit(e.Position()); w != nil {
			w.HandleEvent(e)
		}
	}
}

// FocusNext moves focus by d children (wrapping) to the next one that can take it.
// Children that cannot (a plain text Label) are skipped.
func (l *WidgetList) FocusNext(d int) {
	n := len(l.Children)
	if n == 0 || d == 0 {
		return
	}
	i := l.index()
	if i < 0 && d < 0 {
		i = n
	}
	for range n {
		i = ((i+d)%n + n) % n
		if c, ok := l.Children[i].Widget.(interface{ CanFocus() bool }); ok && c.CanFocus() { // plain text opts out
			l.SetFocusIndex(i)
			return
		}
	}
}

// SetFocusIndex focuses child i and unfocuses the rest; -1 focuses none.
func (l *WidgetList) SetFocusIndex(i int) {
	if i < 0 || i >= len(l.Children) {
		i = -1
	}
	l.focused = nil
	if i >= 0 {
		l.focused = l.Children[i]
	}
	for j, p := range l.Children {
		if f, ok := p.Widget.(Focusable); ok {
			f.SetFocused(j == i)
		}
	}
}

// index is the position of the focused child, or -1.
func (l *WidgetList) index() int {
	for i, p := range l.Children {
		if p == l.focused {
			return i
		}
	}
	return -1
}

// Focused is the focused child, or nil.
func (l *WidgetList) Focused() Widget {
	if l.index() < 0 {
		return nil
	}
	return l.focused.Widget
}

// pressOwner is the one place that routes a mouse gesture: whoever got the press keeps the
// drag and the release. A layout asks route for the press, or capture(nil) to swallow a
// gesture nobody owns.
type pressOwner struct {
	owner Widget
	owned bool // a press was captured (owner may be nil: swallow the gesture)
	held  bool // primary down at the previous event, to tell a new press from a drag
}

// capture takes the current gesture for w; nil swallows it.
func (p *pressOwner) capture(w Widget) { p.owner, p.owned = w, true }

// forward sends e to the owner and reports whether a gesture is owned. Any non-primary
// event ends it, even a lost release.
func (p *pressOwner) forward(e *tcell.EventMouse) bool {
	if !p.owned {
		return false
	}
	if p.owner != nil {
		p.owner.HandleEvent(e)
	}
	if e.Buttons()&tcell.ButtonPrimary == 0 {
		p.owner, p.owned = nil, false
	}
	return true
}

// route captures a new press for whatever hit finds under it, then forwards. It reports
// whether the event was taken; presses on nothing, moves and the wheel are not.
func (p *pressOwner) route(e *tcell.EventMouse, hit func(x, y int) Widget) bool {
	primary := e.Buttons()&tcell.ButtonPrimary != 0
	if primary && !p.held && !p.owned {
		if w := hit(e.Position()); w != nil {
			p.capture(w)
		}
	}
	p.held = primary
	return p.forward(e)
}
