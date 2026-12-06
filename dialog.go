package termforge

import (
	"unicode/utf8"

	"github.com/gdamore/tcell/v2"
)

// Confirm opens a modal message box in the middle of the screen with OK and
// Cancel buttons. OK runs onOK; Cancel and Esc only close the box. It replaces
// whatever popups were open.
func (p *PopupLayout) Confirm(text string, onOK func()) {
	b := &confirmBox{popups: p, text: text, onOK: onOK}
	w, _ := b.Size()
	msg := NewLabel(text)
	msg.Style = menuStyle
	b.AddChild(msg, (w-utf8.RuneCountInString(text))/2, 2)

	const gap = 2
	buttons := []string{"[ OK ]", "[ Cancel ]"}
	total := gap * (len(buttons) - 1)
	for _, title := range buttons {
		total += utf8.RuneCountInString(title)
	}
	x := (w - total) / 2
	for i, title := range buttons {
		l := NewLabel(title)
		l.Style, l.Active = menuStyle, menuSelected
		l.OnClick = func() { b.choose(i) }
		b.AddChild(l, x, 4)
		x += utf8.RuneCountInString(title) + gap
	}
	b.SetFocusIndex(1) // OK is the default button

	p.Close()
	p.Push(b, p.area.X()+(p.area.W()-w)/2, p.area.Y()+(p.area.H()-7)/2)
}

type confirmBox struct {
	WidgetList // the message and the OK / Cancel buttons; focus is the button Enter chooses
	popups     *PopupLayout
	text       string
	onOK       func()
}

// Size is what the box needs: the message with a margin, at least 26 wide, 7 high.
func (b *confirmBox) Size() (int, int) { return max(utf8.RuneCountInString(b.text)+6, 26), 7 }

// modal: a press outside neither closes the box nor reaches what is underneath.
func (b *confirmBox) modal() {}

func (b *confirmBox) Draw(c Canvas) {
	c.Fill(' ', menuStyle)
	c.DrawFrame(LineDouble, menuStyle)
	c.Print(2, 0, menuStyle.Bold(true), " Confirm ")
	b.DrawChildren(c)
}

// HandleEvent takes every key: nothing reaches the app while the box is open.
func (b *confirmBox) HandleEvent(ev tcell.Event) {
	e, isKey := ev.(*tcell.EventKey)
	if !isKey {
		b.ChildEvent(ev)
		return
	}
	switch e.Key() {
	case tcell.KeyLeft, tcell.KeyBacktab:
		b.FocusNext(-1)
	case tcell.KeyRight, tcell.KeyTab:
		b.FocusNext(1)
	case tcell.KeyEnter:
		if l, ok := b.Focused().(*Label); ok {
			l.Click()
		}
	case tcell.KeyEscape:
		b.choose(1)
	}
}

func (b *confirmBox) choose(i int) {
	b.popups.Close()
	if i == 0 && b.onOK != nil {
		b.onOK()
	}
}
