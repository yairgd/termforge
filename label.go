package termforge

import (
	"unicode/utf8"

	"github.com/gdamore/tcell/v2"
)

// Label is one line of text that can be clicked: a child of a WidgetList, which
// places it by x,y, takes its size from the text, and gives it a mouse event only
// when the pointer is on it (so the label keeps no rect of its own). It runs
// OnClick on a press.
type Label struct {
	Text     string
	Style    tcell.Style
	Active   tcell.Style // used while Selected
	Selected bool
	OnClick  func()

	// down is click detection: fire once per press, not once per drag event.
	down bool
}

var (
	_ Widget    = (*Label)(nil)
	_ Focusable = (*Label)(nil)
)

func NewLabel(text string) *Label {
	return &Label{
		Text:   text,
		Style:  tcell.StyleDefault,
		Active: tcell.StyleDefault.Reverse(true),
	}
}

// Size is the label's own shape: its text wide, one row high.
func (l *Label) Size() (int, int) { return utf8.RuneCountInString(l.Text), 1 }

// SetFocused shows the label as selected; a WidgetList calls it on its focused child.
func (l *Label) SetFocused(focused bool) { l.Selected = focused }

// CanFocus is true for a label that does something when clicked, so Tab skips plain text.
func (l *Label) CanFocus() bool { return l.OnClick != nil }

// Click runs OnClick, as a press on the label does (Enter on a focused button).
func (l *Label) Click() {
	if l.OnClick != nil {
		l.OnClick()
	}
}

// Draw fills c with the label's style, so the whole row shows and hits, then prints
// the text from its left edge.
func (l *Label) Draw(c Canvas) {
	st := l.Style
	if l.Selected {
		st = l.Active
	}
	c.Fill(' ', st)
	c.Print(0, 0, st, l.Text)
}

// HandleEvent runs OnClick when the primary button goes down, once per press. Any
// event without the primary button re-arms it.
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
	l.Click()
}
