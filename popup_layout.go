package termforge

import "github.com/gdamore/tcell/v2"

// PopupLayout is a stack of popups over the rest of the screen: Push opens one in
// front, Pop closes it and the one below is in front again. The App owns one
// (App.Popups): it paints it over the widgets and offers it every mouse event and,
// while Open, every key, so hosts wire nothing.
type PopupLayout struct {
	pops []popup // bottom to top; the last one is in front
	area Rect

	buttonDown bool // primary button at the previous mouse event
	// ownsGesture: the stack took the current press, so it keeps the drag and the
	// release too, even if that press closed every popup.
	ownsGesture   bool
	gestureTarget Widget // popup the press landed in; nil for a press outside

	// anchors are the menu labels of the last frame; drawn collects this frame's.
	anchors, drawn []Rect
}

type popup struct {
	w    Widget
	rect Rect // screen coordinates
}

var _ Layout = (*PopupLayout)(nil)

// Push opens w in front at r (screen coordinates; moved to stay on screen).
func (p *PopupLayout) Push(w Widget, r Rect) {
	p.pops = append(p.pops, popup{w: w, rect: p.clamp(r)})
}

// Pop closes the front popup.
func (p *PopupLayout) Pop() {
	if n := len(p.pops); n > 0 {
		p.pops = p.pops[:n-1]
	}
}

// PopTo closes the popups in front of w.
func (p *PopupLayout) PopTo(w Widget) {
	for i, o := range p.pops {
		if o.w == w {
			p.pops = p.pops[:i+1]
			return
		}
	}
}

// Close closes every popup.
func (p *PopupLayout) Close() { p.pops = nil }

// Open reports whether any popup is shown.
func (p *PopupLayout) Open() bool { return len(p.pops) > 0 }

// Top is the front popup's widget, or nil.
func (p *PopupLayout) Top() Widget {
	if !p.Open() {
		return nil
	}
	return p.pops[len(p.pops)-1].w
}

func (p *PopupLayout) has(w Widget) bool {
	for _, o := range p.pops {
		if o.w == w {
			return true
		}
	}
	return false
}

// anchor marks r as a menu label: a press there closes the popups but is not
// swallowed, so one click switches menus. Bars call it on every Draw.
func (p *PopupLayout) anchor(r Rect) { p.drawn = append(p.drawn, r) }

func (p *PopupLayout) onAnchor(x, y int) bool {
	for _, r := range p.anchors {
		if r.Contains(x, y) {
			return true
		}
	}
	return false
}

// BuildLayout pulls every popup back inside the canvas.
func (p *PopupLayout) BuildLayout(c Canvas) {
	p.area = c.Rect()
	for i := range p.pops {
		p.pops[i].rect = p.clamp(p.pops[i].rect)
	}
}

func (p *PopupLayout) clamp(r Rect) Rect {
	a := p.area
	if a.W() == 0 || a.H() == 0 {
		return r // no BuildLayout yet
	}
	w, h := min(r.W(), a.W()), min(r.H(), a.H())
	x := min(max(r.X(), a.X()), a.Right()-w)
	y := min(max(r.Y(), a.Y()), a.Bottom()-h)
	return NewRect(x, y, w, h)
}

// Draw paints the popups bottom to top: paint order is z-order.
func (p *PopupLayout) Draw(c Canvas) {
	p.BuildLayout(c) // the App only calls Draw
	p.anchors, p.drawn = p.drawn, p.anchors[:0]
	for _, o := range p.pops {
		pc := c.WithRect(o.rect)
		pc.Fill(' ', tcell.StyleDefault)
		o.w.Draw(pc)
	}
}

// HandleEvent routes mouse events as HandleMouse does; everything else goes to
// the front popup.
func (p *PopupLayout) HandleEvent(ev tcell.Event) {
	if m, ok := ev.(*tcell.EventMouse); ok {
		p.HandleMouse(m)
		return
	}
	if t := p.Top(); t != nil {
		t.HandleEvent(ev)
	}
}

// modalPopup marks a popup, such as a message box, that a press outside does
// not dismiss.
type modalPopup interface{ modal() }

// HandleKey gives a key to the front popup and reports whether it was used. A
// popup that is a FocusKeyHandler may decline it; any other takes every key.
func (p *PopupLayout) HandleKey(ev *tcell.EventKey) bool {
	t := p.Top()
	if t == nil {
		return false
	}
	if h, ok := t.(FocusKeyHandler); ok {
		return h.HandleFocusKey(ev)
	}
	t.HandleEvent(ev)
	return true
}

// HandleMouse reports whether the popups took the event; if not, it belongs to
// what is underneath. Whoever gets a press also gets its drag and release.
func (p *PopupLayout) HandleMouse(e *tcell.EventMouse) bool {
	down := e.Buttons()&tcell.ButtonPrimary != 0
	wasDown := p.buttonDown
	p.buttonDown = down
	press := down && !wasDown

	switch {
	case p.ownsGesture:
		p.continueGesture(e, down)
		return true
	case !p.Open():
		return false
	case press:
		return p.pressAt(e)
	case wasDown:
		// Drag or release of a press that went underneath (a menu bar inside a
		// window then opened the popup): whoever got the press must see its end.
		return false
	default:
		p.sendUnderPointer(e) // wheel, motion
		return true
	}
}

// continueGesture passes the drag or release of our press to its popup.
func (p *PopupLayout) continueGesture(e *tcell.EventMouse, down bool) {
	if p.gestureTarget != nil {
		p.gestureTarget.HandleEvent(e)
	}
	if !down {
		p.ownsGesture, p.gestureTarget = false, nil
	}
}

// pressAt handles a new press while popups are open:
//
//	inside a popup      the front-most one under the pointer gets it
//	outside, modal      ignored
//	on a menu label     close all, and let the bar underneath have the press
//	elsewhere outside   close all
func (p *PopupLayout) pressAt(e *tcell.EventMouse) bool {
	x, y := e.Position()
	target := p.hit(x, y)
	_, modal := p.Top().(modalPopup)
	if target == nil && !modal {
		onLabel := p.onAnchor(x, y)
		p.Close()
		if onLabel {
			return false
		}
	}
	p.ownsGesture, p.gestureTarget = true, target
	if target != nil {
		target.HandleEvent(e)
	}
	return true
}

func (p *PopupLayout) sendUnderPointer(e *tcell.EventMouse) {
	if w := p.hit(e.Position()); w != nil {
		w.HandleEvent(e)
	}
}

// hit returns the front-most popup containing the point.
func (p *PopupLayout) hit(x, y int) Widget {
	for i := len(p.pops) - 1; i >= 0; i-- {
		if p.pops[i].rect.Contains(x, y) {
			return p.pops[i].w
		}
	}
	return nil
}
