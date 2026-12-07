package termforge

import (
	"strings"
	"testing"
	"time"

	tcell "github.com/gdamore/tcell/v2"
)

func newTestCanvas(w, h int) (*Grid, Canvas) {
	g := NewGrid(w, h)
	g.popups = &PopupLayout{} // what an App gives its grid
	return g, NewCanvas(g).WithRect(NewRect(0, 0, w, h))
}

func rowText(g *Grid, y, w int) string {
	var b strings.Builder
	for x := 0; x < w; x++ {
		if g.Cells[x][y].IsBorder() { // frame cells resolve their glyph lazily, as Grid.Draw does
			g.Cells[x][y].EdgesToRune()
		}
		b.WriteRune(g.Cells[x][y].Rune)
	}
	return b.String()
}

// keyProbe records the keys it receives.
type keyProbe struct{ keys int }

func (p *keyProbe) HandleEvent(ev tcell.Event) {
	if _, ok := ev.(*tcell.EventKey); ok {
		p.keys++
	}
}
func (p *keyProbe) Draw(c Canvas) { c.Fill('.', tcell.StyleDefault) }

func mouse(d *DesktopLayout, x, y int, b tcell.ButtonMask) {
	d.HandleEvent(tcell.NewEventMouse(x, y, b, 0))
}

// testDesktop is two overlapping windows on a 60x20 area; "b" is on top.
func testDesktop() (*DesktopLayout, *keyProbe, *keyProbe, Canvas, *Grid) {
	g, c := newTestCanvas(60, 20)
	a, b := &keyProbe{}, &keyProbe{}
	d := NewDesktopLayout()
	d.BuildLayout(c)
	d.Add(&Window{Title: "a", Rect: NewRect(2, 2, 20, 8), Content: a})
	d.Add(&Window{Title: "b", Rect: NewRect(10, 5, 20, 8), Content: b})
	return d, a, b, c, g
}

func TestDesktopLayoutTopWindowPaintsOverLower(t *testing.T) {
	d, _, _, c, g := testDesktop()
	d.Draw(c)
	// (12,6) is inside both windows; the top one has the double frame corner at (10,5).
	// Frame corners are edges until Grid.Draw resolves them to glyphs.
	g.Cells[10][5].EdgesToRune()
	g.Cells[2][2].EdgesToRune()
	if r := g.Cells[10][5].Rune; r != '╔' {
		t.Fatalf("top window corner = %q, want ╔", r)
	}
	if r := g.Cells[2][2].Rune; r != '┌' {
		t.Fatalf("lower window corner = %q, want ┌", r)
	}
	// Backdrop shows where no window is.
	if r := g.Cells[50][15].Rune; r != '░' {
		t.Fatalf("backdrop = %q, want ░", r)
	}
	if got := rowText(g, 5, 60); !strings.Contains(got, " b ") {
		t.Fatalf("title missing: %q", got)
	}
}

func TestDesktopLayoutClickRaisesLowerWindow(t *testing.T) {
	d, _, _, c, _ := testDesktop()
	d.Draw(c)
	mouse(d, 4, 3, tcell.ButtonPrimary) // inside "a" only
	mouse(d, 4, 3, tcell.ButtonNone)
	if d.Top().Title != "a" {
		t.Fatalf("top = %q, want a", d.Top().Title)
	}
}

func TestDesktopLayoutDragTitleMovesAndClamps(t *testing.T) {
	d, _, _, c, _ := testDesktop()
	d.Draw(c)
	mouse(d, 15, 5, tcell.ButtonPrimary) // title row of "b", grab offset 5
	mouse(d, 25, 8, tcell.ButtonPrimary)
	if r := d.Top().Rect; r.X() != 20 || r.Y() != 8 {
		t.Fatalf("moved to (%d,%d), want (20,8)", r.X(), r.Y())
	}
	mouse(d, 200, 8, tcell.ButtonPrimary) // far right: stays inside the area
	mouse(d, 200, 8, tcell.ButtonNone)
	if r := d.Top().Rect; r.Right() != 60 {
		t.Fatalf("right edge = %d, want clamped to 60", r.Right())
	}
}

func TestDesktopLayoutResizeCorner(t *testing.T) {
	d, _, _, c, _ := testDesktop()
	d.Draw(c)
	mouse(d, 29, 12, tcell.ButtonPrimary) // ◢ of "b"
	mouse(d, 39, 15, tcell.ButtonPrimary)
	mouse(d, 39, 15, tcell.ButtonNone)
	if r := d.Top().Rect; r.W() != 30 || r.H() != 11 {
		t.Fatalf("size = %dx%d, want 30x11", r.W(), r.H())
	}
}

func TestDesktopLayoutCloseBox(t *testing.T) {
	d, _, _, c, _ := testDesktop()
	d.Draw(c)
	mouse(d, 12, 5, tcell.ButtonPrimary) // [x] of "b"
	mouse(d, 12, 5, tcell.ButtonNone)
	if len(d.Windows()) != 1 || d.Top().Title != "a" {
		t.Fatalf("windows = %d, top %q; want only a", len(d.Windows()), d.Top().Title)
	}
}

func TestDesktopLayoutKeysReachOnlyTopWindow(t *testing.T) {
	d, a, b, c, _ := testDesktop()
	d.Draw(c)
	d.HandleEvent(tcell.NewEventKey(tcell.KeyRune, 'x', 0))
	if a.keys != 0 || b.keys != 1 {
		t.Fatalf("keys a=%d b=%d, want 0 and 1", a.keys, b.keys)
	}
	d.HandleEvent(tcell.NewEventKey(tcell.KeyF6, 0, 0)) // cycle: a comes forward
	d.HandleEvent(tcell.NewEventKey(tcell.KeyRune, 'x', 0))
	if a.keys != 1 || b.keys != 1 {
		t.Fatalf("after F6 keys a=%d b=%d, want 1 and 1", a.keys, b.keys)
	}
}

func TestDesktopLayoutResizeKeepsWindowsInside(t *testing.T) {
	d, _, _, _, _ := testDesktop()
	_, small := newTestCanvas(30, 10)
	d.BuildLayout(small)
	for _, w := range d.Windows() {
		if w.Rect.Right() > 30 || w.Rect.Bottom() > 10 {
			t.Fatalf("%q at %+v escapes a 30x10 area", w.Title, w.Rect)
		}
	}
}

func TestDesktopLayoutDoubleClickTitleZoomsAndRestores(t *testing.T) {
	d, _, _, c, _ := testDesktop()
	now := time.Unix(100, 0)
	d.now = func() time.Time { return now }
	d.Draw(c)
	orig := d.Top().Rect

	click := func() {
		mouse(d, 20, 5, tcell.ButtonPrimary) // title row of "b"
		mouse(d, 20, 5, tcell.ButtonNone)
		now = now.Add(100 * time.Millisecond)
	}
	click()
	click()
	if r := d.Top().Rect; r != d.area {
		t.Fatalf("zoomed rect = %+v, want the whole area %+v", r, d.area)
	}
	// A zoomed window follows a resize of the screen.
	_, small := newTestCanvas(40, 12)
	d.BuildLayout(small)
	if r := d.Top().Rect; r != d.area || r.W() != 40 {
		t.Fatalf("zoomed rect after resize = %+v, want %+v", r, d.area)
	}
	d.BuildLayout(c)
	// Zoomed, the title row is y=0 of the area.
	mouse(d, 20, 0, tcell.ButtonPrimary)
	mouse(d, 20, 0, tcell.ButtonNone)
	mouse(d, 20, 0, tcell.ButtonPrimary)
	mouse(d, 20, 0, tcell.ButtonNone)
	if r := d.Top().Rect; r != orig {
		t.Fatalf("restored rect = %+v, want %+v", r, orig)
	}
}

func TestDesktopLayoutSlowSecondClickDoesNotZoom(t *testing.T) {
	d, _, _, c, _ := testDesktop()
	now := time.Unix(100, 0)
	d.now = func() time.Time { return now }
	d.Draw(c)
	orig := d.Top().Rect
	mouse(d, 20, 5, tcell.ButtonPrimary)
	mouse(d, 20, 5, tcell.ButtonNone)
	now = now.Add(2 * time.Second)
	mouse(d, 20, 5, tcell.ButtonPrimary)
	mouse(d, 20, 5, tcell.ButtonNone)
	if r := d.Top().Rect; r != orig {
		t.Fatalf("rect = %+v, want unchanged %+v", r, orig)
	}
}

// The title text is a chrome part of its own, but a press on it still moves the window.
func TestDesktopLayoutDragTitleTextMovesWindow(t *testing.T) {
	d, _, _, c, _ := testDesktop()
	now := time.Now()
	d.now = func() time.Time { return now }
	d.Draw(c)
	mouse(d, 17, 5, tcell.ButtonPrimary) // on " b " of window "b" (x=10): grab offset 7
	mouse(d, 27, 8, tcell.ButtonPrimary)
	mouse(d, 27, 8, tcell.ButtonNone)
	if r := d.Top().Rect; r.X() != 20 || r.Y() != 8 {
		t.Fatalf("moved to (%d,%d), want (20,8)", r.X(), r.Y())
	}
	// The label saw its release, so the next press on it counts again.
	d.Draw(c)                  // a frame later the chrome is where the window now is
	now = now.Add(time.Second) // and the second press is no double-click
	mouse(d, 27, 8, tcell.ButtonPrimary)
	mouse(d, 30, 9, tcell.ButtonPrimary)
	mouse(d, 30, 9, tcell.ButtonNone)
	if r := d.Top().Rect; r.X() != 23 || r.Y() != 9 {
		t.Fatalf("second drag moved to (%d,%d), want (23,9)", r.X(), r.Y())
	}
}

// The chrome is placed by x,y in the frame: [x] at (2,0), the grip on the last cell.
func TestDesktopLayoutChromeSitsInTheFrame(t *testing.T) {
	d, _, _, c, g := testDesktop()
	d.Draw(c)
	if r := d.Top().Rect; cellRune(g, r.X()+2, r.Y()) != '[' || cellRune(g, r.Right()-1, r.Bottom()-1) != '◢' {
		t.Fatal("[x] or the grip is not where the frame places them")
	}
	mouse(d, 29, 12, tcell.ButtonPrimary)
	mouse(d, 39, 15, tcell.ButtonPrimary)
	mouse(d, 39, 15, tcell.ButtonNone)
	d.Draw(c)
	if r := d.Top().Rect; cellRune(g, r.Right()-1, r.Bottom()-1) != '◢' {
		t.Fatalf("grip did not follow the resize to %v", r)
	}
}

func TestDesktopLayoutDoubleClickTitleTextZooms(t *testing.T) {
	d, _, _, c, _ := testDesktop()
	now := time.Now()
	d.now = func() time.Time { return now }
	d.Draw(c)
	for range 2 {
		mouse(d, 17, 5, tcell.ButtonPrimary)
		mouse(d, 17, 5, tcell.ButtonNone)
	}
	if r := d.Top().Rect; r.W() != 60 || r.H() != 20 {
		t.Fatalf("size = %dx%d, want the desktop 60x20", r.W(), r.H())
	}
}

// Size: no preference, the pane takes what its layout gives it.
func (p *keyProbe) Size() (int, int) { return 0, 0 }
