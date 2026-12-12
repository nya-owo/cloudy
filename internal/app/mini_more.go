package app

import (
	"fmt"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// The mini window's panel: a window of its own beside it, as the desktop
// lyrics' more panel is, opened by the gear at its top right (or a right
// click on it). It holds what the mini window is (kept on the desktop,
// its record turning) and the queue, to play another song of it (#204,
// #205): the mini window itself has no room for them.

const (
	miniMoreW, miniMoreH = 396, 364 // 面板设置 as it stands, 更多设置 shut
	miniMoreMoreH        = 270      // what 更多设置 adds under it
	miniMoreGap          = 10       // between it and the mini window
	miniQueueH           = 140      // the room the queue is given
)

// miniMoreBox is the panel's size, with room for its shadow: as tall as what it
// holds, no taller than the screen it is on.
func (a *app) miniMoreBox() (int, int) {
	h := miniMoreH
	if a.more.miniMore.more {
		h += miniMoreMoreH
	}
	if mygo.App.IsReady() {
		h = min(h, a.mainWorkArea().Height-24)
	}
	return miniMoreW + 2*deskMoreEdge, h + 2*deskMoreEdge
}
// miniMore is the panel's own state.
type miniMore struct {
	win    *mygo.Window
	done   chan struct{} // stops watchFloatDismiss for non-activating docked panel
	shut   time.Time     // when it last closed
	frames int
	list   ui.ListState
	at     int  // the queue's row brought into view, -1 as it opens
	more   bool // 更多设置 is open
}

// toggleMiniMore opens the panel, or closes it.
func (a *app) toggleMiniMore() {
	m := &a.more.miniMore
	if m.win != nil {
		a.closeMiniMore()
		return
	}
	// The press on the gear closed it, as one outside it: not opened
	// again by the click it ends in.
	if time.Since(m.shut) < 400*time.Millisecond {
		return
	}
	a.openMiniMore()
}

// openMiniMore opens the panel beside the mini window (or beside the capsule's
// floating lyric card when open): a flyout of the tray's icon where there is
// one, which closes as a menu does, on a press outside it or Escape.
func (a *app) openMiniMore() {
	if a.miniWin == nil {
		return
	}
	w, h := a.miniMoreBox()
	m := &a.more.miniMore
	// When docked in the taskbar, activating a window (SetForegroundWindow)
	// makes Windows lift Shell_TrayWnd above the capsule until the next watch
	// tick puts it back, causing a visible flash on every right-click. Use a
	// non-activating DirectComposition flyout (Focusable: false) — just like
	// the tray overflow menu — placed before Show so neither the capsule nor
	// the panel ever flashes or steals focus.
	docked := a.settings.MiniBar && a.miniWin.IsVisible()
	var win *mygo.Window
	if a.tray != nil {
		win = mygo.NewFlyout(mygo.FlyoutOptions{
			Tray: a.tray, Hidden: true, Focusable: !docked,
			Width: w, Height: h, Content: ui.View(a.miniMoreView),
		})
	} else {
		win = mygo.NewWindow(mygo.WindowOptions{
			Title: mygo.App.Name() + " 迷你窗口设置", Panel: true, Hidden: true, Frameless: true, Transparent: true,
			DisableShadow: true, DisableResize: true, AlwaysOnTop: true, SkipTaskbar: true,
			Width: w, Height: h, Content: ui.View(a.miniMoreView),
		})
	}
	showAtOnce(win.NativeHandle())
	win.OnClose(func(e *mygo.CloseEvent) {
		if !a.quitting {
			e.PreventDefault()
			a.closeMiniMore()
		}
	})
	m.win, m.frames, m.at = win, 0, -1
	if !docked {
		// A focusable flyout can re-anchor to the tray when app windows move.
		win.OnMove(func() {
			if m.win == win {
				a.post(a.placeMiniMore)
			}
		})
	}
	// Place before showing so the panel appears directly in its final spot
	// instead of flashing at the tray anchor or (0,0) first.
	a.placeMiniMore()
	win.Show()
	if docked {
		// Keep the capsule visible inside/above the taskbar and the panel above
		// the taskbar (and lyric card, when open) without activating either.
		a.keepCapsuleVisible()
		keepOverTaskbar(win.NativeHandle())
		if a.more.caps.dockedBar == 0 {
			keepAboveWindow(win.NativeHandle(), a.miniWin.NativeHandle())
		}
		if a.more.caps.card.win != nil {
			keepAboveWindow(win.NativeHandle(), a.more.caps.card.win.NativeHandle())
		}
		done := make(chan struct{})
		m.done = done
		watchFloatDismiss(func() []uintptr {
			out := []uintptr{win.NativeHandle()}
			if a.miniWin != nil {
				out = append(out, a.miniWin.NativeHandle())
			}
			if a.more.caps.card.win != nil {
				out = append(out, a.more.caps.card.win.NativeHandle())
			}
			return out
		}, done, func() {
			win.Update(func() {
				if m.win == win {
					a.closeMiniMore()
				}
			})
		})
	} else {
		win.SetAlwaysOnTop(true)
	}
}

// placeMiniMore puts the panel beside the floating lyric card (when open) or
// beside the mini window: under it, over it, to its right or its left, the
// first where it is on the screen whole.
func (a *app) placeMiniMore() {
	win := a.more.miniMore.win
	if win == nil || a.miniWin == nil {
		return
	}
	w, h := a.miniMoreBox()
	var x, y int
	if cw := a.more.caps.card.win; cw != nil && cw.IsVisible() {
		cb := cw.Bounds()
		// Inner card rectangle (excluding its shadow margin).
		card := mygo.Rectangle{
			X: cb.X + deskMoreEdge, Y: cb.Y + deskMoreEdge,
			Width: cb.Width - 2*deskMoreEdge, Height: cb.Height - 2*deskMoreEdge,
		}
		wa := mygo.Screen.DisplayNearestPoint(mygo.Point{X: card.X + card.Width/2, Y: card.Y + card.Height/2}).WorkArea
		x, y = miniMoreBesideCard(card, wa, w, h)
	} else {
		b := a.miniWin.Bounds()
		wa := mygo.Screen.DisplayNearestPoint(mygo.Point{X: b.X + b.Width/2, Y: b.Y + b.Height/2}).WorkArea
		x, y = miniMoreSpot(b, wa, w, h)
	}
	if cur := win.Bounds(); cur.X != x || cur.Y != y || cur.Width != w || cur.Height != h {
		win.SetBounds(mygo.Rectangle{X: x, Y: y, Width: w, Height: h})
	}
}

// miniMoreBesideCard places the preferences panel w by h right beside the
// floating lyric card (to its right, or to its left when near the right edge),
// clamped cleanly inside work area wa.
func miniMoreBesideCard(card, wa mygo.Rectangle, w, h int) (int, int) {
	e, gap := deskMoreEdge, miniMoreGap
	// Align tops of the visible cards (accounting for transparent shadow margin e).
	alignY := card.Y - e
	spots := [][2]int{
		{card.X + card.Width + gap - e, alignY},
		{card.X - gap - w + e, alignY},
		{card.X + card.Width - w + e, card.Y - gap - h + e},
	}
	clampX := func(x int) int { return max(wa.X, min(x, wa.X+wa.Width-w)) }
	clampY := func(y int) int { return max(wa.Y, min(y, wa.Y+wa.Height-h)) }
	for _, s := range spots {
		x, y := s[0], clampY(s[1])
		if x >= wa.X && x+w <= wa.X+wa.Width {
			return x, y
		}
	}
	return clampX(spots[0][0]), clampY(alignY)
}

// miniMoreSpot is where a panel w by h goes beside the mini window b, on a
// screen whose work area is wa: its own edge, for its shadow, overlapping.
func miniMoreSpot(b, wa mygo.Rectangle, w, h int) (int, int) {
	e, gap := deskMoreEdge, miniMoreGap
	// Lined up with the window's right edge, under it or over it; beside
	// it, with its top.
	alignX := b.X + b.Width - w + e
	spots := [][2]int{
		{alignX, b.Y + b.Height + gap - e},
		{alignX, b.Y - gap - h + e},
		{b.X + b.Width + gap - e, b.Y - e},
		{b.X - gap - w + e, b.Y - e},
	}
	clampX := func(x int) int { return max(wa.X, min(x, wa.X+wa.Width-w)) }
	clampY := func(y int) int { return max(wa.Y, min(y, wa.Y+wa.Height-h)) }
	best, bestIn := spots[0], -1
	for _, s := range spots {
		in := max(0, min(s[0]+w, wa.X+wa.Width)-max(s[0], wa.X)) * max(0, min(s[1]+h, wa.Y+wa.Height)-max(s[1], wa.Y))
		if in == w*h {
			return s[0], s[1]
		}
		if in > bestIn {
			best, bestIn = s, in
		}
	}
	return clampX(best[0]), clampY(best[1])
}

// closeMiniMore closes the panel, if open.
func (a *app) closeMiniMore() {
	m := &a.more.miniMore
	if m.done != nil {
		close(m.done)
		m.done = nil
	}
	if m.win == nil {
		return
	}
	m.shut = time.Now()
	a.dropFloat(&m.win)
	if a.miniWin != nil {
		a.keepCapsuleVisible()
		a.miniWin.Invalidate()
	}
	if cw := a.more.caps.card.win; cw != nil {
		cw.Invalidate()
	}
}

// miniMoreSet saves a change from the panel and shows it on the mini window
// and floating lyric card without churning the taskbar capsule's Z-order.
func (a *app) miniMoreSet() {
	a.settings.save()
	needLayer := !a.settings.MiniBar || a.settings.MiniDesk || a.more.caps.stop == nil
	if needLayer {
		a.applyMiniLayer()
	}
	if !a.settings.MiniBar {
		a.closeCapsuleCard()
	} else if a.more.caps.card.win != nil {
		a.fitCapsuleCard()
		a.placeMiniMore()
	}
	if a.miniWin != nil {
		a.miniWin.Invalidate()
	}
	if a.more.miniMore.win != nil {
		a.more.miniMore.win.Invalidate()
	}
}

// miniMoreView is 面板设置 (mini_panel.go), coming in from a little lower and
// smaller, once.
func (a *app) miniMoreView(c *ui.Context) {
	a.floatTheme(c)
	m := &a.more.miniMore
	m.frames++
	pose := ui.Pose{}
	if m.frames <= 1 && a.motion != motionOff {
		pose = ui.Pose{Y: 10, Scale: 0.97, Fade: 1}
		if a.motion == motionLite {
			pose = ui.Pose{Fade: 1}
		}
		c.AnimationFrame()
	}
	edge := ui.Box(c.Key("edge")).Fill().Padding(deskMoreEdge)
	edge.AnimatePose(pose, ui.Animation{Spring: ui.SpringOptions{Duration: 320 * time.Millisecond, Bounce: 0.14}})
	edge.Children(func() {
		a.miniPanelView(c)
	})
}

// miniToggle is a row of the panel that turns a setting on or off: on
// shows it on, or, inverted, off.
func (a *app) miniToggle(c *ui.Context, key, label string, on *bool, inverted bool, lamp ui.Color) {
	fade := ui.Animation{Duration: 140 * time.Millisecond}
	b := ui.ButtonBase(c.Key(key)).Height(44).PaddingX(10).Gap(12).Radius(14).AlignItems(ui.Center).FocusRing(false).Label(label)
	bg := ui.Transparent
	if b.Hovered() {
		bg = white.Alpha(0.05)
	}
	b.Background(b.AnimateColor("bg", bg, fade)).Children(func() {
		ui.Text(c, label).FontSize(13).FontWeight(600).TextColor(white.Alpha(0.94)).Grow(1).PassThrough()
		a.deskSwitch(c, *on != inverted, lamp)
	})
	if b.Clicked() {
		*on = !*on
		a.miniMoreSet()
	}
}

// miniMoreRowH is how tall a song of the panel's queue is.
const miniMoreRowH = 48

// miniQueue is the queue, in the order it plays, the song playing lit and
// in view as it opens: a click plays another.
func (a *app) miniQueue(c *ui.Context, lamp ui.Color) {
	pl, m := a.pl, &a.more.miniMore
	order, cur := pl.PlayOrder()
	queue := pl.Queue()
	ui.Column(c.Key("queue")).Grow(1).MinHeight(0).Gap(7).Margin(14, 0, 0, 0).Children(func() {
		head := "待播清单"
		if len(order) > 0 {
			head = fmt.Sprintf("待播清单 · %d 首", len(order))
		}
		ui.Text(c, head).FontSize(11.5).FontWeight(700).TextColor(white.Alpha(0.5)).Margin(0, 4, 0, 4)
		card := ui.Column(c.Key("card")).Grow(1).MinHeight(0).Radius(14).Background(white.Alpha(0.045)).Border(1, white.Alpha(0.07)).Clip()
		card.Children(func() {
			if len(order) == 0 {
				ui.Column(c).Grow(1).Center().Children(func() {
					ui.Text(c, "待播清单是空的").FontSize(12.5).TextColor(white.Alpha(0.45))
				})
				return
			}
			if cur >= 0 && cur != m.at {
				if m.at < 0 {
					m.list.ScrollTo(max(cur-1, 0), ui.Start)
				} else {
					m.list.ScrollIntoView(cur)
				}
				m.at = cur
			}
			m.list.Key = func(row int) any { return queue[order[row]].ID }
			ui.List(c.Key("list"), &m.list, len(order), func(r int) {
				i := order[r]
				a.miniQueueRow(c, &queue[i], i, r == cur, lamp)
			}).Grow(1).Padding(4).Gap(2)
		})
	})
}

// miniQueueRow is a song of the panel's queue, the i-th of the queue.
func (a *app) miniQueueRow(c *ui.Context, tr *netease.Track, i int, playing bool, lamp ui.Color) {
	row := ui.ButtonBase(c.Key(tr.ID)).Height(miniMoreRowH).PaddingX(8).Gap(10).Radius(14).AlignItems(ui.Center).FocusRing(false).Label(tr.Name)
	bg := white.Alpha(0)
	switch {
	case playing:
		bg = white.Alpha(0.1)
	case row.Hovered():
		bg = white.Alpha(0.05)
	}
	row.Background(row.AnimateColor("bg", bg, motionHover))
	a.pressPose(row, 0.99)
	if !tr.Playable() {
		row.Opacity(0.4)
	}
	row.Children(func() {
		a.cover(c, tr.Album.PicURL, 96, 32, 8).Shrink(0)
		ui.Column(c).Grow(1).Shrink(1).MinWidth(0).Gap(2).PassThrough().Children(func() {
			name := white.Alpha(0.86)
			if playing {
				name = white
			}
			ui.Text(c, tr.Name).FontSize(13).FontWeight(600).TextColor(name).SingleLine()
			ui.Text(c, tr.ArtistNames()).FontSize(11.5).TextColor(white.Alpha(0.5)).SingleLine()
		})
		if playing {
			a.nowPlayingBars(c)
		}
	})
	if row.Clicked() && !playing {
		if tr.Playable() {
			a.pl.Jump(i)
		} else {
			a.playGrey([]netease.Track{*tr}, 0, func() { a.pl.Jump(i) })
		}
	}
}

// miniBarToggle is the row that keeps the mini window in the taskbar, as the
// capsule. It goes over the bar, so it is not kept on the desktop along with it:
// that would put it under the bar, where it does not show.
func (a *app) miniBarToggle(c *ui.Context, lamp ui.Color) {
	s := &a.settings
	was := s.MiniBar
	a.miniToggle(c, "bar", "贴到任务栏", &s.MiniBar, false, lamp)
	if s.MiniBar && !was {
		s.MiniDesk = false
		a.miniMoreSet()
	}
}
