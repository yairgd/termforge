package termforge

import "github.com/gdamore/tcell/v2"

// Window is one framed rectangle on the desktop, the slot a DesktopLayout keeps for
// each of its windows: where it is and how big (Rect, set by the user's move and
// resize), and what it shows (Content).
type Window struct {
	Title   string
	Rect    Rect   // screen coordinates, kept inside the desktop area
	Content Widget // the body inside the frame

	zoomed  bool
	restore Rect // Rect before zooming
	// parts is the chrome: close box, title and resize grip, each placed by x,y in the
	// frame and sized by its own text. Add builds it, because its clicks act on the
	// desktop; the indexes below name them.
	parts WidgetList
}

const (
	partClose = iota
	partTitle
	partGrip
)

// draw paints the window on desktop canvas c: opaque fill, frame, chrome, then the
// content in the body.
func (w *Window) draw(c Canvas, active bool) {
	wc := c.WithRect(w.Rect)
	wc.Fill(' ', tcell.StyleDefault) // opaque: hides what is underneath
	line := LineSingle
	if active {
		line = LineDouble
	}
	wc.DrawFrame(line, frameStyle(active))
	w.styleParts(active)
	w.parts.DrawChildren(wc)
	if w.Content == nil || wc.W() < 3 || wc.H() < 3 {
		return
	}
	if f, ok := w.Content.(interface{ SetFocused(bool) }); ok {
		f.SetFocused(active)
	}
	body := c.WithRect(wc.ChildRect(1, 1, wc.W()-2, wc.H()-2))
	// A Layout (e.g. TileLayout) must fit the body before drawing; the window may have moved or resized.
	if l, ok := w.Content.(Layout); ok {
		l.BuildLayout(body)
	}
	w.Content.Draw(body)
}

// styleParts gives the chrome the frame's colour, and the title its text.
func (w *Window) styleParts(active bool) {
	style := frameStyle(active)
	for i, p := range w.parts.Children {
		l := p.Widget.(*Label)
		l.Style = style
		if i == partTitle {
			l.Style = style.Bold(true)
			l.Text = " " + w.Title + " "
		}
	}
}

func frameStyle(active bool) tcell.Style {
	if active {
		return frameActive
	}
	return frameInactive
}

// resize sets the window's size, no smaller than the minimum.
func (w *Window) resize(cw, ch int) {
	w.Rect = NewRect(w.Rect.X(), w.Rect.Y(), max(cw, minWinW), max(ch, minWinH))
}
