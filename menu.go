package termforge

import (
	"strings"
	"unicode/utf8"

	"github.com/gdamore/tcell/v2"
)

// MenuItem is one entry of a menu: it either runs Action or opens the submenu
// Items. An item with neither is a separator line. Build items with Menu,
// MenuAction and MenuSep; actions are the app's own closures.
type MenuItem struct {
	Label  string
	Action func()
	Items  []*MenuItem
}

// Menu is an entry that opens a submenu.
func Menu(label string, items ...*MenuItem) *MenuItem {
	return &MenuItem{Label: label, Items: items}
}

// MenuAction is an entry that runs fn.
func MenuAction(label string, fn func()) *MenuItem {
	return &MenuItem{Label: label, Action: fn}
}

// MenuSep is a separator line in a submenu.
func MenuSep() *MenuItem { return &MenuItem{} }

func (m *MenuItem) separator() bool { return m.Action == nil && len(m.Items) == 0 }

var (
	menuStyle    = tcell.StyleDefault.Foreground(tcell.ColorBlack).Background(tcell.ColorSilver)
	menuSelected = tcell.StyleDefault.Foreground(tcell.ColorBlack).Background(tcell.ColorGreen)
)

// MenuBar is a Turbo Vision-style menu bar: a TabBarWidget over the top-level
// entries, so its labels wrap the same way. Submenus open in the App's popup
// stack (App.Popups), whether the bar is an app row or inside a window.
type MenuBar struct {
	items  []*MenuItem
	bar    TabBarWidget // draws the labels and reports clicks through SetActive
	popups *PopupLayout // the stack of the canvas last drawn on; nil before that
	open   *menuList    // submenu under the bar, to highlight its label
	opened int          // index of that label
}

var _ Widget = (*MenuBar)(nil)

// NewMenuBar builds a bar from its top-level entries.
func NewMenuBar(items ...*MenuItem) *MenuBar {
	b := &MenuBar{items: items}
	b.bar = TabBarWidget{
		src:    b,
		text:   func(_ int, title string) string { return " " + title + " " },
		style:  menuStyle,
		active: menuSelected,
		indent: 1,
	}
	return b
}

// Titles, ActiveIndex and SetActive are what the bar shows and does (barSource).
func (b *MenuBar) Titles() []string {
	t := make([]string, len(b.items))
	for i, it := range b.items {
		t[i] = it.Label
	}
	return t
}

// ActiveIndex is the entry whose submenu is open, or -1.
func (b *MenuBar) ActiveIndex() int {
	if b.open == nil || !b.popups.has(b.open) {
		return -1
	}
	return b.opened
}

// SetActive opens entry i, as Open does.
func (b *MenuBar) SetActive(i int) bool {
	b.Open(i)
	return i >= 0 && i < len(b.items)
}

// Open activates top-level entry i, as a click on its label does: it runs the
// action or opens the submenu under the label. A submenu needs the bar to have
// been drawn once.
func (b *MenuBar) Open(i int) {
	if i < 0 || i >= len(b.items) {
		return
	}
	if b.popups != nil {
		b.popups.Close()
	}
	it := b.items[i]
	if it.Action != nil {
		it.Action()
		return
	}
	if b.popups == nil {
		return
	}
	r := b.bar.labelRect(i) // zero before the first Draw
	b.opened = i
	b.open = b.push(it.Items, r.X(), r.Bottom())
}

// push opens items as a submenu with its top left corner at (x, y).
func (b *MenuBar) push(items []*MenuItem, x, y int) *menuList {
	l := &menuList{bar: b, items: items}
	width := l.labelWidth()
	for i, it := range items {
		if it.separator() {
			continue // drawn as a line, not a child, so focus skips it
		}
		text := " " + it.Label
		pad := width + 2 - utf8.RuneCountInString(it.Label)
		text += strings.Repeat(" ", pad)
		if len(it.Items) > 0 {
			text += "►"
		} else {
			text += " "
		}
		lb := NewLabel(text)
		lb.Style, lb.Active = menuStyle, menuSelected
		lb.OnClick = func() { l.activate(i) }
		l.AddChild(lb, 1, i+1)
		l.itemOf = append(l.itemOf, i)
	}
	l.FocusNext(1)
	b.popups.Push(l, x, y)
	return l
}

func (b *MenuBar) Draw(c Canvas) {
	b.popups = c.grid.popups
	b.bar.Draw(c)
	if b.popups != nil {
		for i := range b.items {
			b.popups.anchor(b.bar.labelRect(i))
		}
	}
}

func (b *MenuBar) HandleEvent(ev tcell.Event) { b.bar.HandleEvent(ev) }

// menuList is one open submenu: a framed vertical list with a Label per item.
type menuList struct {
	WidgetList // one Label per item except separators; focus is the highlighted one
	bar        *MenuBar
	items      []*MenuItem
	itemOf     []int // child index → index in items
	rect       Rect  // visible screen rect from the last Draw
}

// labelWidth is the longest item label.
func (l *menuList) labelWidth() int {
	w := 0
	for _, it := range l.items {
		w = max(w, utf8.RuneCountInString(it.Label))
	}
	return w
}

// Size is the labels plus the frame and margins, one row per item.
func (l *menuList) Size() (int, int) { return l.labelWidth() + 6, len(l.items) + 2 }

func (l *menuList) Draw(c Canvas) {
	l.rect = c.visibleRect()
	c.Fill(' ', menuStyle)
	c.DrawFrame(LineSingle, menuStyle)
	for i, it := range l.items {
		if it.separator() && i+1 < c.H()-1 {
			c.DrawHorizontalLocal(i+1, 0, c.W(), LineSingle, menuStyle) // joins the frame as ├──┤
		}
	}
	l.DrawChildren(c)
}

func (l *menuList) HandleEvent(ev tcell.Event) {
	switch e := ev.(type) {
	case *tcell.EventKey:
		l.key(e)
	case *tcell.EventMouse:
		l.mouse(e)
	}
}

// HandleFocusKey uses the menu keys and typed runes. Any other key (a shortcut
// such as Ctrl-Q) closes the menu and goes on to the app.
func (l *menuList) HandleFocusKey(e *tcell.EventKey) bool {
	switch e.Key() {
	case tcell.KeyUp, tcell.KeyDown, tcell.KeyLeft, tcell.KeyRight, tcell.KeyEnter, tcell.KeyEscape:
		l.key(e)
	case tcell.KeyRune:
	default:
		l.bar.popups.Close()
		return false
	}
	return true
}

// selected is the highlighted item's index in items, or -1.
func (l *menuList) selected() int {
	if i := l.index(); i >= 0 {
		return l.itemOf[i]
	}
	return -1
}

func (l *menuList) key(e *tcell.EventKey) {
	sel := l.selected()
	switch e.Key() {
	case tcell.KeyUp:
		l.FocusNext(-1)
	case tcell.KeyDown:
		l.FocusNext(1)
	case tcell.KeyEnter:
		l.activate(sel)
	case tcell.KeyRight:
		if sel >= 0 && len(l.items[sel].Items) > 0 {
			l.activate(sel)
		}
	case tcell.KeyLeft, tcell.KeyEscape:
		l.bar.popups.Pop()
	}
}

// mouse highlights the item under the pointer; a press on it activates it (the
// label's OnClick, once per press).
func (l *menuList) mouse(e *tcell.EventMouse) {
	x, y := e.Position()
	for i, p := range l.Children {
		if p.Rect().Contains(x, y) {
			l.SetFocusIndex(i)
		}
	}
	l.ChildEvent(e)
}

func (l *menuList) activate(i int) {
	if i < 0 || i >= len(l.items) {
		return
	}
	it := l.items[i]
	l.bar.popups.PopTo(l) // a choice in a parent replaces its open submenu
	if len(it.Items) > 0 {
		l.bar.push(it.Items, l.rect.Right(), l.rect.Y()+i)
		return
	}
	if it.Action != nil {
		l.bar.popups.Close() // first, so the action may open its own popup
		it.Action()
	}
}

// Size: no preference, the pane takes what its layout gives it.
func (b *MenuBar) Size() (int, int) { return 0, 0 }
