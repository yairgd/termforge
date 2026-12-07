package demo

import (
	"github.com/gdamore/tcell/v2"

	"github.com/yairgd/termforge"
)

// MailForm is window content: To / Subject / Message fields and a Send button, held
// as placed children of one WidgetList. The window gives it only the body inside its
// frame, so the form knows nothing about the close box or the resize grip.
type MailForm struct {
	termforge.WidgetList
	fields []*textField
	status *termforge.Label
}

var _ termforge.Widget = (*MailForm)(nil)

func NewMailForm() *MailForm {
	f := &MailForm{}
	row := 1
	for _, name := range []string{"To:", "Subject:", "Message:"} {
		f.AddChild(termforge.NewLabel(name), 1, row) // plain text: Tab skips it
		field := newTextField()
		i := len(f.Children) // index the field gets
		field.onClick = func() { f.SetFocusIndex(i) }
		f.AddChild(field, 11, row)
		f.fields = append(f.fields, field)
		row += 2
	}
	send := termforge.NewLabel("[ Send ]")
	send.Active = tcell.StyleDefault.Reverse(true)
	f.status = termforge.NewLabel("")
	send.OnClick = func() { f.status.Text = "sent to " + f.fields[0].in.Text() }
	f.AddChild(send, 1, row)
	f.AddChild(f.status, 11, row)
	f.SetFocusIndex(1) // the To field
	return f
}

func (f *MailForm) Draw(c termforge.Canvas) {
	c.Fill(' ', tcell.StyleDefault)
	for _, fl := range f.fields {
		fl.width = max(c.W()-12, 4) // fields take the width that is left
	}
	f.DrawChildren(c)
}

func (f *MailForm) HandleEvent(ev tcell.Event) {
	k, ok := ev.(*tcell.EventKey)
	if !ok {
		f.ChildEvent(ev)
		return
	}
	switch k.Key() {
	case tcell.KeyTab:
		f.FocusNext(1)
	case tcell.KeyBacktab:
		f.FocusNext(-1)
	default:
		if t := f.Focused(); t != nil {
			t.HandleEvent(ev)
		}
	}
}

// textField is one editable line; it takes the width its form gives it.
type textField struct {
	in      *termforge.InputLine
	width   int
	focused bool
	onClick func() // a press on the field focuses it
}

func newTextField() *textField { return &textField{in: termforge.NewInputLine(), width: 20} }

func (t *textField) Size() (int, int)   { return t.width, 1 }
func (t *textField) CanFocus() bool     { return true }
func (t *textField) SetFocused(on bool) { t.focused = on }

func (t *textField) Draw(c termforge.Canvas) {
	st := tcell.StyleDefault.Underline(true)
	if t.focused {
		st = st.Background(tcell.ColorNavy).Foreground(tcell.ColorWhite)
	}
	c.Fill(' ', st)
	c.Print(0, 0, st, t.in.Text())
	if t.focused {
		c.ShowNativeCursor(t.in.CursorCol(), 0)
	}
}

func (t *textField) HandleEvent(ev tcell.Event) {
	switch e := ev.(type) {
	case *tcell.EventMouse:
		if e.Buttons()&tcell.ButtonPrimary != 0 && t.onClick != nil {
			t.onClick()
		}
	case *tcell.EventKey:
		switch e.Key() {
		case tcell.KeyRune:
			t.in.InsertRune(e.Rune())
		case tcell.KeyBackspace, tcell.KeyBackspace2:
			t.in.Backspace()
		case tcell.KeyDelete:
			t.in.DeleteForward()
		case tcell.KeyLeft:
			t.in.MoveLeft()
		case tcell.KeyRight:
			t.in.MoveRight()
		case tcell.KeyHome:
			t.in.MoveHome()
		case tcell.KeyEnd:
			t.in.MoveEnd()
		}
	}
}

// Size: no preference, the pane takes what its layout gives it.
func (f *MailForm) Size() (int, int) { return 0, 0 }
