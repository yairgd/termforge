package termforge

import "github.com/gdamore/tcell/v2"

// RowLayout is the flat Layout an App uses for its chrome, the counterpart of
// TileLayout one level up: full-width rows stacked top to bottom, plus floating
// widgets that get their rect from a callback.
//
// Geometry comes from how a widget was registered, so an app declares its
// banding once in setup and never assigns rects on resize:
//
//	AddWidget(tab)                 // fills the rows the fixed ones leave over
//	AddRowWidget(completionBar, 1) // fixed-height band, in registration order
//	AddRowWidget(cmdWidget, 1)
//	AddFloatingWidget(help, helpRect)
//
// Widgets are drawn in registration order, so a floating widget registered last
// paints over the rows.
//
// Mouse routing: fixed rows (AddRowWidget) get their clicks from HandleRowMouse,
// which the App calls before the host. The fill widget and floating widgets are
// routed by the host.
type RowLayout struct {
	widgets []row
	// gesture is the fixed row a press started in; it gets the drag and the
	// release too (routing, not click detection: that is Label.down).
	gesture pressOwner
}

var _ Layout = (*RowLayout)(nil)

// row is one entry: the widget, how it is placed, and the rect the last
// BuildLayout gave it.
type row struct {
	Widget Widget
	rect   Rect
	rows   int               // fixed height in rows; 0 means "fill"
	rectFn func(Canvas) Rect // floating widgets only
}

// AddWidget appends a widget that fills the rows the fixed-height ones leave
// over. With several of them the free rows are split evenly.
func (l *RowLayout) AddWidget(w Widget) {
	l.widgets = append(l.widgets, row{Widget: w})
}

// AddRowWidget appends a full-width band of exactly rows rows (cmdline, wildmenu).
func (l *RowLayout) AddRowWidget(w Widget, rows int) {
	if rows < 1 {
		rows = 1
	}
	l.widgets = append(l.widgets, row{Widget: w, rows: rows})
}

// AddFloatingWidget appends a widget placed by rect on every layout pass, over
// the row stack and outside it (help window, popups). A zero Rect hides it.
func (l *RowLayout) AddFloatingWidget(w Widget, rect func(Canvas) Rect) {
	l.widgets = append(l.widgets, row{Widget: w, rectFn: rect})
}

// BuildLayout assigns every widget its rect for this canvas.
func (l *RowLayout) BuildLayout(c Canvas) {
	fixed, fills := 0, 0
	for _, n := range l.widgets {
		switch {
		case n.rectFn != nil:
		case n.rows > 0:
			fixed += n.rows
		default:
			fills++
		}
	}

	free := c.H() - fixed
	if free < 0 {
		free = 0
	}

	y := 0
	for i := range l.widgets {
		n := &l.widgets[i]
		if n.rectFn != nil {
			n.rect = n.rectFn(c)
			continue
		}
		h := n.rows
		if h == 0 {
			h = free / fills
			free -= h
			fills--
		}
		if y+h > c.H() {
			h = c.H() - y
		}
		if h < 0 {
			h = 0
		}
		n.rect = c.ChildRect(0, y, c.W(), h)
		y += h
	}
}

func (l *RowLayout) Draw(c Canvas) {
	for _, n := range l.widgets {
		n.Widget.Draw(c.WithRect(n.rect))
	}
}

func (l *RowLayout) HandleEvent(ev tcell.Event) {
	for _, n := range l.widgets {
		n.Widget.HandleEvent(ev)
	}
}

// HandleRowMouse gives a press inside a fixed row to that row, and the drag and
// release after it, so the row sees whole clicks. It reports whether a row took
// the event; presses elsewhere, moves and wheel go back to the caller.
func (l *RowLayout) HandleRowMouse(e *tcell.EventMouse) bool {
	return l.gesture.route(e, func(x, y int) Widget {
		for _, n := range l.widgets {
			if n.rows > 0 && n.rect.Contains(x, y) {
				return n.Widget
			}
		}
		return nil
	})
}

// Rect returns the rect the last BuildLayout gave w, or the zero Rect when w is
// not registered. A zero Rect contains no point, so hit tests fail closed.
func (l *RowLayout) Rect(w Widget) Rect {
	for _, n := range l.widgets {
		if n.Widget == w {
			return n.rect
		}
	}
	return Rect{}
}

// ForEach calls fn for every registered widget in registration order.
func (l *RowLayout) ForEach(fn func(w Widget)) {
	for _, n := range l.widgets {
		fn(n.Widget)
	}
}

// Size: no preference, the pane takes what its layout gives it.
func (l *RowLayout) Size() (int, int) { return 0, 0 }
