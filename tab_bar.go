package termforge

import (
	"strconv"

	tcell "github.com/gdamore/tcell/v2"
)

// TabBarWidget paints the tab titles on a full-width chrome band, one Label per
// tab, and switches tabs when a label is clicked. It is a band, not a pane:
// register it with AddRowWidget before the workspace widget so it takes the top
// row, and it draws no status line. The App routes presses on that band to it
// (RowLayout.HandleRowMouse), so hosts do not hit-test the bar. Given more than
// one row, labels that do not fit wrap onto the next one.
//
// The bar reads the titles and the active index off the TabWidget on every
// paint, so adding a tab or switching one in needs nothing kept in sync here.
// MenuBar is the same bar over its menu entries.
type TabBarWidget struct {
	src    barSource
	labels WidgetList // one Label per title; the focused one is the active tab

	text          func(i int, title string) string // label text of title i
	style, active tcell.Style
	indent        int // blank cells left of each row
}

// barSource is what a bar shows: TabWidget, or MenuBar's entries.
type barSource interface {
	Titles() []string
	ActiveIndex() int     // -1 for none
	SetActive(i int) bool // runs on a click
}

var _ Widget = (*TabBarWidget)(nil)

// NewTabBarWidget builds the header for tabs.
func NewTabBarWidget(tabs *TabWidget) *TabBarWidget {
	return &TabBarWidget{src: tabs, text: tabLabel, style: tabBarStyle(), active: tabBarActiveStyle()}
}

func (w *TabBarWidget) HandleEvent(ev tcell.Event) { w.labels.ChildEvent(ev) }

// tabLabel is the cells one tab occupies: " 2 columns ".
func tabLabel(index int, title string) string {
	if title == "" {
		title = "tab"
	}
	return " " + strconv.Itoa(index+1) + " " + title + " "
}

// syncLabels makes one label per title, keeping existing labels (and their click
// state) in place. OnClick is set once, when the label is created.
func (w *TabBarWidget) syncLabels(titles []string) {
	for len(w.labels.Children) < len(titles) {
		i := len(w.labels.Children)
		l := NewLabel("")
		l.Style, l.Active = w.style, w.active
		l.OnClick = func() { w.src.SetActive(i) }
		w.labels.AddChild(l, 0, 0)
	}
	w.labels.Children = w.labels.Children[:len(titles)]
	for i, title := range titles {
		w.labels.Children[i].Widget.(*Label).Text = w.text(i, title)
	}
	w.labels.SetFocusIndex(w.src.ActiveIndex()) // the active tab shows as selected
}

// labelRect is where label i was last drawn (zero if it was not).
func (w *TabBarWidget) labelRect(i int) Rect {
	if i < 0 || i >= len(w.labels.Children) {
		return Rect{}
	}
	return w.labels.Children[i].Rect()
}

func tabBarStyle() tcell.Style {
	return tcell.StyleDefault.
		Foreground(tcell.ColorSilver).
		Background(tcell.ColorBlack)
}

func tabBarActiveStyle() tcell.Style {
	return tcell.StyleDefault.
		Foreground(tcell.ColorWhite).
		Background(tcell.ColorNavy).
		Bold(true)
}

func (w *TabBarWidget) Draw(c Canvas) {
	if w == nil || w.src == nil || c.W() <= 0 || c.H() <= 0 {
		return
	}
	c.Fill(' ', w.style)
	titles := w.src.Titles()
	w.syncLabels(titles)

	// A label that does not fit wraps while there is a row left; on the last row
	// it is placed past the right edge, where the clip trims it. A label that is
	// trimmed away has an empty rect, so it cannot be clicked. Unlike a fixed child
	// the labels flow, so the bar sets each x,y again on every frame.
	x, y := w.indent, 0
	for _, p := range w.labels.Children {
		width, _ := p.Widget.Size()
		if x+width > c.W() && x > w.indent && y+1 < c.H() {
			x, y = w.indent, y+1
		}
		p.X, p.Y = x, y
		x += width
	}
	w.labels.DrawChildren(c)
}

// Size: no preference, the pane takes what its layout gives it.
func (w *TabBarWidget) Size() (int, int) { return 0, 0 }
