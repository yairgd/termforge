package termforge

import "github.com/gdamore/tcell/v2"

// WidgetList holds a widget's children (labels, ...) and passes every event to
// each of them. The owner places and draws them.
type WidgetList struct{ Items []Widget }

func (l *WidgetList) Add(w Widget) { l.Items = append(l.Items, w) }

func (l *WidgetList) HandleEvent(ev tcell.Event) {
	for _, w := range l.Items {
		w.HandleEvent(ev)
	}
}
