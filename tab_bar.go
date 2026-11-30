package termforge

import (
	"strconv"

	tcell "github.com/gdamore/tcell/v2"
)

// TabBarWidget paints the tab titles on one full-width chrome row, one Label per
// tab, and switches tabs when a label is clicked. It is a band, not a pane:
// register it with AddRowWidget before the workspace widget so it takes the top
// row, and it draws no status line. The App routes presses on that row to it
// (RowLayout.HandleRowMouse), so hosts do not hit-test the bar.
//
// The bar reads the titles and the active index off the TabWidget on every
// paint, so adding a tab or switching one in needs nothing kept in sync here.
type TabBarWidget struct {
	tabs   *TabWidget
	labels WidgetList // one Label per tab; Draw places them, HandleEvent forwards
}

var _ Widget = (*TabBarWidget)(nil)

// NewTabBarWidget builds the header for tabs.
func NewTabBarWidget(tabs *TabWidget) *TabBarWidget {
	return &TabBarWidget{tabs: tabs}
}

func (w *TabBarWidget) HandleEvent(ev tcell.Event) { w.labels.HandleEvent(ev) }

// tabLabel is the cells one tab occupies: " 2 columns ".
func tabLabel(index int, title string) string {
	if title == "" {
		title = "tab"
	}
	return " " + strconv.Itoa(index+1) + " " + title + " "
}

// syncLabels makes one label per tab, keeping existing labels (and their click
// state) in place. OnClick is set once, when the label is created.
func (w *TabBarWidget) syncLabels(titles []string) {
	for len(w.labels.Items) < len(titles) {
		i := len(w.labels.Items)
		l := NewLabel("")
		l.Style = tabBarStyle()
		l.Active = tabBarActiveStyle()
		l.OnClick = func() { w.tabs.SetActive(i) }
		w.labels.Add(l)
	}
	w.labels.Items = w.labels.Items[:len(titles)]
	for i, title := range titles {
		l := w.labels.Items[i].(*Label)
		l.Text = tabLabel(i, title)
		l.Selected = i == w.tabs.ActiveIndex()
	}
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
	if w == nil || w.tabs == nil || c.W() <= 0 || c.H() <= 0 {
		return
	}
	c.ClearLine(0, tabBarStyle())
	titles := w.tabs.Titles()
	w.syncLabels(titles)

	// Every label is placed, even past the right edge: the clip trims what is off
	// screen, and a trimmed label has an empty rect so it cannot be clicked.
	col := 0
	for i, title := range titles {
		width := len([]rune(tabLabel(i, title)))
		w.labels.Items[i].Draw(c.WithRect(c.ChildRect(col, 0, width, 1)))
		col += width
	}
}
