package termforge

import "github.com/gdamore/tcell/v2"

// Label is one line of text that can be clicked. It is a Widget painted into a
// child canvas by its owner (a tab bar, a list pane that stacks and pans labels);
// the owner passes it mouse events and the label runs OnClick on a press inside
// its visible rect. A press reaches a widget through its layout: TileLayout gives
// it to the leaf it just focused, RowLayout to the fixed row under the pointer.
type Label struct {
	Text     string
	Style    tcell.Style
	Active   tcell.Style // used while Selected
	Selected bool
	OnClick  func()

	rect Rect // visible screen rect from the last Draw (empty when clipped away)
	// down is click detection: fire once per press, not once per drag event.
	down bool
}

var _ Widget = (*Label)(nil)

func NewLabel(text string) *Label {
	return &Label{
		Text:   text,
		Style:  tcell.StyleDefault,
		Active: tcell.StyleDefault.Reverse(true),
	}
}

// Rect is the visible screen rect the label was last drawn at (zero before the
// first Draw).
func (l *Label) Rect() Rect { return l.rect }

// Draw fills c with the label's style, so the whole row shows and hits, then prints
// the text from its left edge.
func (l *Label) Draw(c Canvas) {
	l.rect = c.visibleRect()
	st := l.Style
	if l.Selected {
		st = l.Active
	}
	c.Fill(' ', st)
	c.Print(0, 0, st, l.Text)
}

// HandleEvent runs OnClick when the primary button goes down inside the label as
// last drawn. Any event without the primary button re-arms it.
func (l *Label) HandleEvent(ev tcell.Event) {
	m, ok := ev.(*tcell.EventMouse)
	if !ok {
		return
	}
	if m.Buttons()&tcell.ButtonPrimary == 0 {
		l.down = false
		return
	}
	if l.down {
		return
	}
	l.down = true
	if x, y := m.Position(); l.rect.Contains(x, y) && l.OnClick != nil {
		l.OnClick()
	}
}
