package termforge

import "github.com/gdamore/tcell/v2"

// MenuPane is window content with its own menu: the bar on the top row and the
// content widget in the rect below.
type MenuPane struct {
	rows    RowLayout
	content Widget
}

var _ Layout = (*MenuPane)(nil)

// NewMenuPane stacks bar over content. The bar's submenus open over the whole
// screen, like any MenuBar's.
func NewMenuPane(bar *MenuBar, content Widget) *MenuPane {
	p := &MenuPane{content: content}
	p.rows.AddRowWidget(bar, 1)
	p.rows.AddWidget(content)
	return p
}

func (p *MenuPane) BuildLayout(c Canvas) {
	p.rows.BuildLayout(c)
	if l, ok := p.content.(Layout); ok {
		l.BuildLayout(c.WithRect(p.rows.Rect(p.content)))
	}
}

func (p *MenuPane) Draw(c Canvas) {
	p.BuildLayout(c)
	p.rows.Draw(c)
}

// HandleEvent gives clicks on the top row to the bar and everything else to the
// content (not RowLayout.HandleEvent, which broadcasts).
func (p *MenuPane) HandleEvent(ev tcell.Event) {
	if m, ok := ev.(*tcell.EventMouse); ok && p.rows.HandleRowMouse(m) {
		return
	}
	p.content.HandleEvent(ev)
}

// SetFocused passes the window's focus on to the content.
func (p *MenuPane) SetFocused(focused bool) {
	if f, ok := p.content.(Focusable); ok {
		f.SetFocused(focused)
	}
}

// Size: no preference, the pane takes what its layout gives it.
func (p *MenuPane) Size() (int, int) { return 0, 0 }
