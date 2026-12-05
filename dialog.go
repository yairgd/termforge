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
	for i, title := range []string{"[ OK ]", "[ Cancel ]"} {
		l := NewLabel(title)
		l.Style, l.Active = menuStyle, menuSelected
		l.OnClick = func() { b.choose(i) }
		b.buttons = append(b.buttons, l)
		b.clicks.Add(l)
	}
	w, h := max(utf8.RuneCountInString(text)+6, 26), 7
	p.Close()
	p.Push(b, NewRect(p.area.X()+(p.area.W()-w)/2, p.area.Y()+(p.area.H()-h)/2, w, h))
}

type confirmBox struct {
	popups  *PopupLayout
	text    string
	onOK    func()
	buttons []*Label // OK, Cancel
	clicks  WidgetList
	sel     int // button Enter chooses
}

// modal: a press outside neither closes the box nor reaches what is underneath.
func (b *confirmBox) modal() {}

func (b *confirmBox) Draw(c Canvas) {
	c.Fill(' ', menuStyle)
	drawFrame(c, BoxDouble, menuStyle, 2, "Confirm")
	c.Print((c.W()-utf8.RuneCountInString(b.text))/2, 2, menuStyle, b.text)
	const ok, cancel, gap = 6, 10, 2 // button widths
	x := (c.W() - ok - gap - cancel) / 2
	for i, l := range b.buttons {
		l.Selected = i == b.sel
		l.Draw(c.WithRect(c.ChildRect(x, 4, utf8.RuneCountInString(l.Text), 1)))
		x += ok + gap
	}
}

// HandleEvent takes every key: nothing reaches the app while the box is open.
func (b *confirmBox) HandleEvent(ev tcell.Event) {
	e, isKey := ev.(*tcell.EventKey)
	if !isKey {
		b.clicks.HandleEvent(ev)
		return
	}
	switch e.Key() {
	case tcell.KeyLeft, tcell.KeyRight, tcell.KeyTab, tcell.KeyBacktab:
		b.sel = 1 - b.sel
	case tcell.KeyEnter:
		b.choose(b.sel)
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
