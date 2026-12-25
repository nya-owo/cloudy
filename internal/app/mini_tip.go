package app

import (
	"math"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// miniTipDelay is how long the pointer rests on a button of the mini window
// before its tip shows, as ui.Tooltip waits.
const miniTipDelay = 600 * time.Millisecond

// The size of the window a tip of the mini window shows in: its text's font,
// the pill's padding around it, and room around the pill for its shadow.
const (
	miniTipFont  float32 = 13
	miniTipPadX  float32 = 9
	miniTipPadY  float32 = 6
	miniTipSlack float32 = 10
	miniTipGap   int     = 6
)

// miniTip is the tip of the mini window's buttons: shown in a flyout of the
// mini window's own, over it, and so never cut off at the mini window's edge
// as a tip drawn in the mini window was.
type miniTip struct {
	win      *mygo.Window
	text     string // what the tip shows, while it shows
	at       ui.Rect
	shown    bool
	want     string  // the button the pointer is over this frame
	wantText string  // and its tip
	atBox    ui.Rect // and its box
	over     string  // the button the pointer has been over
	since    time.Time
	dismiss  bool // a press put the tip out until the pointer leaves
}

// miniTipOf notes text as the tip of b, one of the mini window's buttons,
// while the pointer is over it. Button id is what stays the same as its tip
// changes, as the lock's does when it locks.
func (a *app) miniTipOf(b ui.Element, id, text string) {
	if b.Hovered() {
		a.more.miniTip.want = id
		a.more.miniTip.wantText = text
		a.more.miniTip.atBox = b.Bounds()
	}
}

// showMiniTip shows the tip of the button the pointer rests on, in a flyout
// of the mini window, once it has rested long enough, or puts it out when
// the pointer leaves it. It is called at the end of every miniView frame.
func (a *app) showMiniTip(c *ui.Context) {
	t := &a.more.miniTip
	want, text, box := t.want, t.wantText, t.atBox
	t.want, t.wantText, t.atBox = "", "", ui.Rect{}
	if want == "" {
		t.over, t.since, t.dismiss = "", time.Time{}, false
		a.hideMiniTip()
		return
	}
	if t.over != want {
		t.over, t.since, t.dismiss = want, c.Now(), false
		a.hideMiniTip()
	}
	if t.dismiss {
		return
	}
	if wait := miniTipDelay - c.Now().Sub(t.since); wait > 0 {
		c.After(wait)
		return
	}
	a.showMiniTipAt(c, box, text)
}

// dismissMiniTip puts out the tip showing, and keeps it out until the pointer
// moves to another button: the press was on the button, not reading its tip.
func (a *app) dismissMiniTip() {
	t := &a.more.miniTip
	if t.over == "" {
		return
	}
	t.dismiss, t.since = true, time.Time{}
	a.hideMiniTip()
}

// hideMiniTip puts out the tip showing, keeping its window for the next.
func (a *app) hideMiniTip() {
	t := &a.more.miniTip
	t.shown = false
	if t.win != nil {
		t.win.Hide()
	}
}

// closeMiniTip puts out the tip showing and lets go of its window, as the
// mini window closes.
func (a *app) closeMiniTip() {
	t := &a.more.miniTip
	if t.win != nil {
		win := t.win
		t.win = nil
		win.Hide()
		a.post(win.Destroy)
	}
	*t = miniTip{}
}

// showMiniTipAt shows text over the box in its flyout: a flyout of the mini
// window's, taking no keyboard and no pointer, of the size of the tip.
func (a *app) showMiniTipAt(c *ui.Context, box ui.Rect, text string) {
	t := &a.more.miniTip
	if t.shown && t.text == text && t.at == box {
		return
	}
	t.text, t.at, t.shown = text, box, true
	if a.miniWin == nil || !mygo.App.IsReady() {
		return // headless: the state above is all a test sees
	}
	if t.win == nil {
		w, h := a.miniTipSize(c, text)
		win := mygo.NewFlyout(mygo.FlyoutOptions{
			Parent: a.miniWin, Anchor: miniTipAnchor(box), Placement: mygo.PlacementTop, Gap: miniTipGap,
			Width: w, Height: h, Hidden: true, Content: ui.View(a.miniTipView),
		})
		win.SetIgnoreMouseEvents(true)
		t.win = win
	}
	t.win.SetAnchor(miniTipAnchor(box))
	t.win.Invalidate()
	t.win.Show()
}

// miniTipAnchor is the box in the parent's coordinates a flyout is placed
// against.
func miniTipAnchor(b ui.Rect) mygo.Rectangle {
	return mygo.Rectangle{
		X: int(math.Round(float64(b.X))), Y: int(math.Round(float64(b.Y))),
		Width: int(math.Round(float64(b.W))), Height: int(math.Round(float64(b.H))),
	}
}

// miniTipSize is the size of the window for a tip of text, measured with the
// window's font, with the pill's padding and room for its shadow.
func (a *app) miniTipSize(c *ui.Context, text string) (int, int) {
	w, h := c.MeasureText(0, ui.Span{Text: text, Size: miniTipFont})
	return int(w+2*miniTipPadX+2*miniTipSlack) + 1, int(h+2*miniTipPadY+2*miniTipSlack) + 1
}

// miniTipView is the tip itself: the app's tooltip colors on a small pill,
// with a shadow in the room the window leaves around it.
func (a *app) miniTipView(c *ui.Context) {
	a.floatTheme(c)
	t := c.Theme()
	fill, ink := t.Inverse, t.InverseText
	if fill == ui.Transparent {
		fill = t.Text
	}
	if ink == ui.Transparent {
		ink = t.Background
	}
	ui.Box(c.Key("mini-tip")).Fill().Padding(miniTipSlack).PassThrough().Children(func() {
		ui.Box(c.Key("mini-tip-pill")).Fill().Radius(8).Padding(miniTipPadY, miniTipPadX).Center().
			Background(fill).Shadow(0, 2, 8, 0, ui.RGBA(0, 0, 0, 0.2)).Children(func() {
			ui.Text(c, a.more.miniTip.text).FontSize(miniTipFont).TextColor(ink).SingleLine()
		})
	})
}
