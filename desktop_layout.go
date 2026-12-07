package termforge

import (
	"time"

	tcell "github.com/gdamore/tcell/v2"
)

// DesktopLayout is a Turbo Vision-style Layout: overlapping, movable windows over a
// backdrop. It is the third arrangement next to TileLayout (tiling) and
// RowLayout (stacked rows): the same BuildLayout/Draw/HandleEvent contract,
// but window rects are stored state and the z-order is the slice order.
type DesktopLayout struct {
	bg   Widget
	wins []*Window // bottom to top; the last one is focused
	area Rect
	drag dragState // a move or resize in progress
	// gesture is the window part or body a press landed in; it keeps the drag and
	// the release, the same capture RowLayout and PopupLayout use.
	gesture pressOwner
	pressX  int // x of the press being handled, for the grab offset of a move
	// A second press on the same title within doubleClick zooms the window;
	// the terminal reports no double-click, so the desktop times it.
	lastTitle   *Window
	lastTitleAt time.Time
	now         func() time.Time
}

const doubleClick = 400 * time.Millisecond

var _ Layout = (*DesktopLayout)(nil)

type dragKind int

const (
	dragNone dragKind = iota
	dragMove
	dragResize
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

// Add puts a window on top and focuses it. Its chrome (close box, title, resize grip)
// is built here because the parts' clicks act on the desktop.
func (d *DesktopLayout) Add(w *Window) {
	w.parts = WidgetList{}
	closeBox, title, grip := NewLabel("[x]"), NewLabel(""), NewLabel("◢")
	closeBox.OnClick = func() { d.Remove(w) }
	title.OnClick = func() { d.titlePress(w) } // the text is part of the title row
	grip.OnClick = func() { d.drag = dragState{kind: dragResize, win: w} }
	w.parts.AddChild(closeBox, 2, 0)
	w.parts.AddChild(title, 6, 0) // right of the [x]
	w.parts.AddChild(grip, -1, -1)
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
func (d *DesktopLayout) BuildLayout(c Canvas) {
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
func (d *DesktopLayout) Draw(c Canvas) {
	d.BuildLayout(c) // a plain widget slot never calls BuildLayout, so the desktop does it itself
	d.bg.Draw(c)
	for i, w := range d.wins {
		w.draw(c, i == len(d.wins)-1)
	}
}

// HandleEvent routes input; unlike RowLayout it never broadcasts. Keys go to
// the focused window, the mouse to the window under the pointer.
func (d *DesktopLayout) HandleEvent(ev tcell.Event) {
	switch e := ev.(type) {
	case *tcell.EventKey:
		if e.Key() == tcell.KeyF6 {
			d.Cycle()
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
	primary := btn&tcell.ButtonPrimary != 0
	switch {
	case primary && d.drag.kind == dragNone && !d.gesture.owned:
		d.press(e, x, y)
	case primary && d.drag.kind != dragNone:
		d.motion(x, y)
	case d.gesture.owned || d.drag.kind != dragNone:
		// The part or body that got the press keeps the drag and the release; the
		// release also ends a move or resize.
		d.gesture.forward(e)
		if !primary {
			d.drag = dragState{}
		}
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
	d.Raise(w)
	r := w.Rect
	d.pressX = x
	switch {
	case w.parts.Hit(x, y) != nil:
		// [x], the title text or the grip: its OnClick closes, moves/zooms or resizes.
		d.gesture.capture(w.parts.Hit(x, y))
		d.gesture.forward(e)
	case y == r.Y():
		d.titlePress(w)
	case x > r.X() && x < r.Right()-1 && y > r.Y() && y < r.Bottom()-1:
		d.gesture.capture(w.Content)
		d.gesture.forward(e)
	}
}

// titlePress is a press on the title row: a second one within doubleClick zooms the
// window, otherwise it grabs the window to move it.
func (d *DesktopLayout) titlePress(w *Window) {
	if d.doubleClicked(w) {
		d.Zoom(w)
		return
	}
	d.drag = dragState{kind: dragMove, win: w, dx: d.pressX - w.Rect.X()}
}

func (d *DesktopLayout) motion(x, y int) {
	w := d.drag.win
	switch d.drag.kind {
	case dragMove:
		w.Rect = NewRect(x-d.drag.dx, y, w.Rect.W(), w.Rect.H())
		d.clamp(w)
	case dragResize:
		w.resize(min(x-w.Rect.X()+1, d.area.Right()-w.Rect.X()), min(y-w.Rect.Y()+1, d.area.Bottom()-w.Rect.Y()))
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

// Zoom fills the desktop area with w, or puts it back. A nil w is ignored.
func (d *DesktopLayout) Zoom(w *Window) {
	if w == nil {
		return
	}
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

// Raise moves w to the top of the z-order.
func (d *DesktopLayout) Raise(w *Window) {
	for i, o := range d.wins {
		if o == w {
			d.wins = append(append(d.wins[:i:i], d.wins[i+1:]...), w)
			return
		}
	}
}

// Remove takes w off the desktop.
func (d *DesktopLayout) Remove(w *Window) {
	for i, o := range d.wins {
		if o == w {
			d.wins = append(d.wins[:i:i], d.wins[i+1:]...)
			return
		}
	}
}

// Cycle sends the top window to the bottom, so the next one comes forward.
func (d *DesktopLayout) Cycle() {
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
	w.Rect = NewRect(x, y, ww, wh)
}

// Backdrop paints the desktop pattern.
type Backdrop struct{}

func (Backdrop) HandleEvent(tcell.Event) {}
func (Backdrop) Draw(c Canvas)           { c.Fill('░', desktopStyle) }

// Bar is a one-row static text widget (menu row, status row).
type Bar struct {
	Text  string
	Style tcell.Style
}

func (Bar) HandleEvent(tcell.Event) {}
func (b Bar) Draw(c Canvas) {
	c.Fill(' ', b.Style)
	c.Print(1, 0, b.Style, b.Text)
}

// Size: no preference, the pane takes what its layout gives it.
func (d *DesktopLayout) Size() (int, int) { return 0, 0 }

// Size: no preference, the pane takes what its layout gives it.
func (Backdrop) Size() (int, int) { return 0, 0 }

// Size: no preference, the pane takes what its layout gives it.
func (Bar) Size() (int, int) { return 0, 0 }
