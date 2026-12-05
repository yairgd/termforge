package termforge

import (
	"strconv"
	"unicode/utf8"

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
	labels WidgetList // one Label per title; Draw places them, HandleEvent forwards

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

func (w *TabBarWidget) HandleEvent(ev tcell.Event) { w.labels.HandleEvent(ev) }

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
	for len(w.labels.Items) < len(titles) {
		i := len(w.labels.Items)
		l := NewLabel("")
		l.Style, l.Active = w.style, w.active
		l.OnClick = func() { w.src.SetActive(i) }
		w.labels.Add(l)
	}
	w.labels.Items = w.labels.Items[:len(titles)]
	for i, title := range titles {
		l := w.labels.Items[i].(*Label)
		l.Text = w.text(i, title)
		l.Selected = i == w.src.ActiveIndex()
	}
}

// labelRect is where label i was last drawn (zero if it was not).
func (w *TabBarWidget) labelRect(i int) Rect {
	if i < 0 || i >= len(w.labels.Items) {
		return Rect{}
	}
	return w.labels.Items[i].(*Label).Rect()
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
	// trimmed away has an empty rect, so it cannot be clicked.
	x, y := w.indent, 0
	for i, title := range titles {
		width := utf8.RuneCountInString(w.text(i, title))
		if x+width > c.W() && x > w.indent && y+1 < c.H() {
			x, y = w.indent, y+1
		}
		w.labels.Items[i].Draw(c.WithRect(c.ChildRect(x, y, width, 1)))
		x += width
	}
}
