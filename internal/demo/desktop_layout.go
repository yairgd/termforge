package demo

import (
	"time"

	tcell "github.com/gdamore/tcell/v2"

	"github.com/yairgd/termforge"
)

// DesktopLayout is a Turbo Vision-style Layout: overlapping, movable windows over a
// backdrop. It is the third arrangement next to TileLayout (tiling) and
// RowLayout (stacked rows): the same BuildLayout/Draw/HandleEvent contract,
// but window rects are stored state and the z-order is the slice order.
type DesktopLayout struct {
	bg   termforge.Widget
	wins []*Window // bottom to top; the last one is focused
	area termforge.Rect
	drag dragState
	// A second press on the same title within doubleClick zooms the window;
	// the terminal reports no double-click, so the desktop times it.
	lastTitle   *Window
	lastTitleAt time.Time
	now         func() time.Time
}

const doubleClick = 400 * time.Millisecond

var _ termforge.Layout = (*DesktopLayout)(nil)

// Window is one framed rectangle on the desktop.
type Window struct {
	Title   string
	Rect    termforge.Rect // screen coordinates, kept inside the desktop area
	Content termforge.Widget

	zoomed   bool
	restore  termforge.Rect   // Rect before zooming
	closeBox *termforge.Label // the [x] in the title bar; Add creates it, Draw places it
}

type dragKind int

const (
	dragNone dragKind = iota
	dragMove
	dragResize
	dragContent // button held inside a window: motion and release go to its content
)

type dragState struct {
	kind dragKind
	win  *Window
	dx   int // grab offset inside the window (move)
}

const (
	minWinW = 12
	minWinH = 4
)

var (
	desktopStyle  = tcell.StyleDefault.Foreground(tcell.ColorTeal)
	frameActive   = tcell.StyleDefault.Foreground(tcell.ColorWhite).Bold(true)
	frameInactive = tcell.StyleDefault.Foreground(tcell.ColorGray)
)

// NewDesktopLayout builds an empty desktop painted over a ░ backdrop.
func NewDesktopLayout() *DesktopLayout {
	return &DesktopLayout{bg: Backdrop{}, now: time.Now}
}

// Add puts a window on top and focuses it.
func (d *DesktopLayout) Add(w *Window) {
	w.closeBox = termforge.NewLabel("[x]")
	w.closeBox.OnClick = func() { d.remove(w) }
	d.wins = append(d.wins, w)
	d.clamp(w)
}

// Windows returns the windows bottom to top.
func (d *DesktopLayout) Windows() []*Window { return d.wins }

// Top is the focused window, or nil on an empty desktop.
func (d *DesktopLayout) Top() *Window {
	if len(d.wins) == 0 {
		return nil
	}
	return d.wins[len(d.wins)-1]
}

// BuildLayout is the window manager: it decides where every window may be.
// Rects are kept as state, so all it does on resize is pull them back inside.
func (d *DesktopLayout) BuildLayout(c termforge.Canvas) {
	d.area = c.Rect()
	for _, w := range d.wins {
		if w.zoomed {
			w.Rect = d.area // a zoomed window follows the screen size
			continue
		}
		d.clamp(w)
	}
}

// Draw is the compositor: backdrop first, then windows bottom to top, so paint
// order is the stacking order.
func (d *DesktopLayout) Draw(c termforge.Canvas) {
	d.BuildLayout(c) // a plain widget slot never calls BuildLayout, so the desktop does it itself
	d.bg.Draw(c)
	for i, w := range d.wins {
		active := i == len(d.wins)-1
		wc := c.WithRect(w.Rect)
		wc.Fill(' ', tcell.StyleDefault) // opaque: hides what is underneath
		drawWindowFrame(wc, w.Title, active)
		w.closeBox.Style = frameInactive
		if active {
			w.closeBox.Style = frameActive
		}
		w.closeBox.Draw(wc.WithRect(wc.ChildRect(2, 0, 3, 1)))
		if w.Content == nil || wc.W() < 3 || wc.H() < 3 {
			continue
		}
		if f, ok := w.Content.(interface{ SetFocused(bool) }); ok {
			f.SetFocused(active)
		}
		body := c.WithRect(wc.ChildRect(1, 1, wc.W()-2, wc.H()-2))
		// A Layout (e.g. TileLayout) must fit the body before drawing; the window may have moved or resized.
		if l, ok := w.Content.(termforge.Layout); ok {
			l.BuildLayout(body)
		}
		w.Content.Draw(body)
	}
}

func drawWindowFrame(c termforge.Canvas, title string, active bool) {
	style, h, v := frameInactive, '─', '│'
	tl, tr, bl, br := '┌', '┐', '└', '┘'
	if active {
		style, h, v = frameActive, '═', '║'
		tl, tr, bl, br = '╔', '╗', '╚', '╝'
	}
	w, ht := c.W(), c.H()
	for x := 1; x < w-1; x++ {
		c.SetContent(x, 0, h, style)
		c.SetContent(x, ht-1, h, style)
	}
	for y := 1; y < ht-1; y++ {
		c.SetContent(0, y, v, style)
		c.SetContent(w-1, y, v, style)
	}
	c.SetContent(0, 0, tl, style)
	c.SetContent(w-1, 0, tr, style)
	c.SetContent(0, ht-1, bl, style)
	c.SetContent(w-1, ht-1, br, style)
	c.Print(6, 0, style.Bold(true), " "+title+" ")
	c.SetContent(w-1, ht-1, '◢', style)
}

// HandleEvent routes input; unlike RowLayout it never broadcasts. Keys go to
// the focused window, the mouse to the window under the pointer.
func (d *DesktopLayout) HandleEvent(ev tcell.Event) {
	switch e := ev.(type) {
	case *tcell.EventKey:
		if e.Key() == tcell.KeyF6 {
			d.cycle()
			return
		}
		if t := d.Top(); t != nil && t.Content != nil {
			t.Content.HandleEvent(ev)
		}
	case *tcell.EventMouse:
		d.mouse(e)
	}
}

func (d *DesktopLayout) mouse(e *tcell.EventMouse) {
	x, y := e.Position()
	btn := e.Buttons()
	switch {
	case btn&tcell.ButtonPrimary != 0 && d.drag.kind == dragNone:
		d.press(e, x, y)
	case btn&tcell.ButtonPrimary != 0:
		d.motion(e, x, y)
	case d.drag.kind != dragNone:
		// Release ends whichever drag was running.
		if d.drag.kind == dragContent && d.drag.win.Content != nil {
			d.drag.win.Content.HandleEvent(e)
		}
		d.drag = dragState{}
	default:
		// Wheel and hover go to the window under the pointer without raising it.
		if w := d.hit(x, y); w != nil && w.Content != nil && btn != tcell.ButtonNone {
			w.Content.HandleEvent(e)
		}
	}
}

func (d *DesktopLayout) press(e *tcell.EventMouse, x, y int) {
	w := d.hit(x, y)
	if w == nil {
		return // click on the backdrop
	}
	d.raise(w)
	r := w.Rect
	switch {
	case w.closeBox.Rect().Contains(x, y):
		w.closeBox.HandleEvent(e) // OnClick removes the window
	case y == r.Y() && d.doubleClicked(w):
		d.toggleZoom(w)
	case y == r.Y():
		d.drag = dragState{kind: dragMove, win: w, dx: x - r.X()}
	case y == r.Bottom()-1 && x == r.Right()-1:
		d.drag = dragState{kind: dragResize, win: w}
	case x > r.X() && x < r.Right()-1 && y > r.Y() && y < r.Bottom()-1:
		d.drag = dragState{kind: dragContent, win: w}
		if w.Content != nil {
			w.Content.HandleEvent(e)
		}
	}
}

func (d *DesktopLayout) motion(e *tcell.EventMouse, x, y int) {
	w := d.drag.win
	switch d.drag.kind {
	case dragMove:
		w.Rect = termforge.NewRect(x-d.drag.dx, y, w.Rect.W(), w.Rect.H())
		d.clamp(w)
	case dragResize:
		nw := min(max(x-w.Rect.X()+1, minWinW), d.area.Right()-w.Rect.X())
		nh := min(max(y-w.Rect.Y()+1, minWinH), d.area.Bottom()-w.Rect.Y())
		w.Rect = termforge.NewRect(w.Rect.X(), w.Rect.Y(), nw, nh)
	case dragContent:
		if w.Content != nil {
			w.Content.HandleEvent(e)
		}
	}
}

// doubleClicked records a title press and reports whether it is the second
// one on w within doubleClick.
func (d *DesktopLayout) doubleClicked(w *Window) bool {
	t := d.now()
	double := d.lastTitle == w && t.Sub(d.lastTitleAt) < doubleClick
	d.lastTitle, d.lastTitleAt = w, t
	if double {
		d.lastTitle = nil // a third press starts a new pair
	}
	return double
}

// toggleZoom fills the desktop area with w, or puts it back.
func (d *DesktopLayout) toggleZoom(w *Window) {
	if w.zoomed {
		w.Rect, w.zoomed = w.restore, false
		d.clamp(w)
		return
	}
	w.restore, w.zoomed = w.Rect, true
	w.Rect = d.area
}

// hit returns the topmost window containing the point.
func (d *DesktopLayout) hit(x, y int) *Window {
	for i := len(d.wins) - 1; i >= 0; i-- {
		if d.wins[i].Rect.Contains(x, y) {
			return d.wins[i]
		}
	}
	return nil
}

// raise moves w to the top of the z-order.
func (d *DesktopLayout) raise(w *Window) {
	for i, o := range d.wins {
		if o == w {
			d.wins = append(append(d.wins[:i:i], d.wins[i+1:]...), w)
			return
		}
	}
}

func (d *DesktopLayout) remove(w *Window) {
	for i, o := range d.wins {
		if o == w {
			d.wins = append(d.wins[:i:i], d.wins[i+1:]...)
			return
		}
	}
}

// cycle sends the top window to the bottom, so the next one comes forward.
func (d *DesktopLayout) cycle() {
	if len(d.wins) > 1 {
		t := d.wins[len(d.wins)-1]
		d.wins = append([]*Window{t}, d.wins[:len(d.wins)-1]...)
	}
}

// clamp keeps w inside the desktop area at no less than the minimum size.
func (d *DesktopLayout) clamp(w *Window) {
	a := d.area
	if a.W() == 0 || a.H() == 0 {
		return // no BuildLayout yet
	}
	ww := min(max(w.Rect.W(), minWinW), a.W())
	wh := min(max(w.Rect.H(), minWinH), a.H())
	x := min(max(w.Rect.X(), a.X()), a.Right()-ww)
	y := min(max(w.Rect.Y(), a.Y()), a.Bottom()-wh)
	w.Rect = termforge.NewRect(x, y, ww, wh)
}

// Backdrop paints the desktop pattern.
type Backdrop struct{}

func (Backdrop) HandleEvent(tcell.Event) {}
func (Backdrop) Draw(c termforge.Canvas) { c.Fill('░', desktopStyle) }

// Bar is a one-row static text widget (menu row, status row).
type Bar struct {
	Text  string
	Style tcell.Style
}

func (Bar) HandleEvent(tcell.Event) {}
func (b Bar) Draw(c termforge.Canvas) {
	c.Fill(' ', b.Style)
	c.Print(1, 0, b.Style, b.Text)
}
