package app

import (
	"math"
	"slices"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/lyrics"
	"netease-music-mygo/internal/netease"
	"netease-music-mygo/internal/player"
)

// The mini window in the taskbar: one capsule the height of the bar, the song's
// colors in it, holding the cover, the line sung, the levels and the controls.
// Its measures are Melos's (github.com/Yourkaikai/Melos,
// Components/TaskBarMediaControl), whose capsule it is, at the 36 DIP it draws
// them for: every one below is scaled by the capsule's height over that.
//
// Melos draws the shell as a radial gradient of the cover's tone; MyGo has no
// radial gradient, so a diagonal one stands in for it, and the shell's rim,
// a three-stop gradient there, is a hairline under a sheen.

const (
	capsuleBase     = 36   // DIPs: the height the measures below are for
	capsuleArt      = 30   // the cover, round, with its ring
	capsuleArtIn    = 5    // its inset from the capsule's left
	capsuleArtGap   = 9    // from the cover to the line sung: its 5 and the text's 4
	capsuleTextIn   = 4    // the words' own inset after the gap before them
	capsuleText     = 168  // the room the line sung has, which sets the width
	capsuleLyric    = 15   // the line sung, its 12 at 125%
	capsuleBarGap   = 5    // between the words, the levels and the controls
	capsuleBarCount = 5    // 5 symmetric spectrum bars, as Melos draws them
	capsuleBars     = 18   // the levels: 5 bars 2 wide, 2 apart
	capsuleBarW     = 2    // one of them
	capsuleBarGapIn = 2    // between two of them
	capsuleCtrl     = 74   // the three buttons: 3 at 24, 1 apart
	capsuleButton   = 24   // one of them
	capsuleGlyph    = 12   // the mark on the buttons before and after
	capsulePlay     = 17   // and on the one that plays
	capsuleCtrlGap  = 1    // between two of them
	capsuleTrail    = 14   // from the controls to the capsule's right
	capsuleRail     = 1.5  // the line of how far it has played
	capsuleRailFoot = 2.25 // its foot's distance from the capsule's
	capsuleEdge     = 6    // how far the capsule keeps from the bar's end
)

// capsuleFit is the capsule's measures for a capsule h tall.
type capsuleFit struct {
	s                    float32 // the scale of all of them: h over capsuleBase
	art, artIn           float32
	artGap, text         float32
	lyric, barGap        float32
	bars, barW, barGapIn float32
	ctrl, button         float32
	glyph, play          float32
	ctrlGap, trail       float32
	rail, railFoot       float32
}

// capsuleFitOf is the capsule's measures at h.
func capsuleFitOf(h float32) capsuleFit {
	s := h / capsuleBase
	return capsuleFit{
		s: s, art: capsuleArt * s, artIn: capsuleArtIn * s,
		artGap: capsuleArtGap * s, text: capsuleText * s,
		lyric: capsuleLyric * s, barGap: capsuleBarGap * s,
		bars: capsuleBars * s, barW: capsuleBarW * s, barGapIn: capsuleBarGapIn * s,
		ctrl: capsuleCtrl * s, button: capsuleButton * s,
		glyph: capsuleGlyph * s, play: capsulePlay * s,
		ctrlGap: capsuleCtrlGap * s, trail: capsuleTrail * s,
		rail: capsuleRail * s, railFoot: capsuleRailFoot * s,
	}
}

// capsuleWidth is how wide the capsule is at height h: what it holds, and the
// room the line sung is given.
func capsuleWidth(h float32) float32 {
	f := capsuleFitOf(h)
	return f.artIn + f.art + f.artGap + f.text + f.barGap + f.bars + f.barGap + f.ctrl + f.trail
}

// capsuleSize is the capsule's size in a bar band tall: as tall as Melos's
// capsule is at the setting it draws it by default, which is three quarters of
// the bar, and as wide as that allows.
func capsuleSize(band float32) (int, int) {
	h := min(max(int(band*0.75+0.5), 26), capsuleBase+12)
	h = min(h, max(int(band)-2, 26))
	w := int(capsuleWidth(float32(h)) + 0.5)
	return w, h
}

// capsuleSpot is where the capsule w by h goes in a taskbar band, given the
// free stretches of the bar's length: at the start of the widest one that holds
// it, a little in from it, else in the middle of the widest one that nearly
// does, else centred in the band.
func capsuleSpot(band mygo.Rectangle, free [][2]int, w, h int) (int, int) {
	y := band.Y + (band.Height-h)/2
	x := band.X + (band.Width-w)/2
	best, bestW := -1, 0
	for i, r := range free {
		if width := r[1] - r[0]; width > bestW {
			best, bestW = i, width
		}
	}
	if best >= 0 {
		if bestW >= w {
			x = free[best][0] + capsuleEdge
			x = min(x, free[best][1]-w)
		} else if bestW > w/2 {
			x = free[best][0] + (bestW-w)/2
		}
	}
	x = min(max(x, band.X), band.X+max(band.Width-w, 0))
	y = min(max(y, band.Y), band.Y+max(band.Height-h, 0))
	return x, y
}

// capsuleState is what the capsule keeps between frames: its levels, smooth
// lyric clock, liquid volume overlay, floating lyric card, the band it was
// docked in, and what keeps it over the bar.
type capsuleState struct {
	bars      barState
	clock     lyricClock
	water     capsuleWaterState
	card      capsuleCardState
	band      mygo.Rectangle // the taskbar band it was docked in
	dockedBar uintptr        // taskbar HWND when embedded as WS_CHILD
	stop      chan struct{}  // stops watchCapsule
	ticks     int
}

// capsuleToggleCard is what a click on the capsule's cover or lyric opens:
// its floating lyric card; tests swap it out.
var capsuleToggleCard = (*app).toggleCapsuleCard

// drawCapsuleShell paints the capsule: the cover's color over a dark ground,
// brightest at its top left, a hairline rim and a light along its top, and what
// 视觉设计 lays over them. hoverK is smoothly animated via motionHover so hover
// changes never pop or flash.
func (a *app) drawCapsuleShell(p *ui.Painter, r ui.Rect, tint ui.Color, hoverK float32) {
	radius := min(26, r.H/2)
	if a.settings.MiniSoft {
		tint = softColors(tint)
	}
	ground := ui.RGB(20, 23, 30)
	p.Fill(r, ground, radius)
	// What Melos draws as a radial gradient from 10% in from the left, 30% down:
	// the cover's color mixed into a deep obsidian base, richest behind the cover.
	lit := tint.Mix(ui.RGB(38, 42, 52), 0.52)
	p.FillGradient(r, ui.LinearGradient{Angle: 128, Oklab: true, Stops: []ui.GradientStop{
		{Color: lit.Alpha(0.95), At: 0},
		{Color: tint.Mix(ground, 0.72).Alpha(0.75), At: 0.36},
		{Color: ui.RGBA(16, 19, 26, 0.45), At: 1},
	}}, radius)
	if hoverK > 0.005 {
		p.Fill(r, white.Alpha(0.06*hoverK), radius)
	}
	// What 视觉设计 lays over the colors, and the light along the top rim.
	a.capsuleLook(p, r, tint, radius)
	p.FillGradient(r, ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
		{Color: white.Alpha(0.16 + 0.04*hoverK), At: 0},
		{Color: white.Alpha(0), At: 0.18},
	}}, radius)
	p.Stroke(r, white.Alpha(0.22+0.08*hoverK), radius, 1)
}

// capsuleBarEnvelope weights the 5 spectrum bars symmetrically so the center
// bars rise tallest, matching Melos's 5-bar capsule waveform.
var (
	capsuleBarEnvelope = [capsuleBarCount]float32{0.64, 0.90, 1.0, 0.88, 0.60}
	capsuleBarRest     = [capsuleBarCount]float32{0.24, 0.42, 0.56, 0.42, 0.24}
)

// drawCapsuleBars draws the levels: 5 symmetric pill bars dancing with audio.
func drawCapsuleBars(p *ui.Painter, r ui.Rect, st *barState, f capsuleFit, color ui.Color) {
	step := f.barW + f.barGapIn
	// Map 5 bars across the frequency bands, keeping energy balanced.
	ranges := [capsuleBarCount][2]int{
		{0, player.Bands / 5},
		{player.Bands / 5, player.Bands * 2 / 5},
		{player.Bands * 2 / 5, player.Bands * 3 / 5},
		{player.Bands * 3 / 5, player.Bands * 4 / 5},
		{player.Bands * 4 / 5, player.Bands},
	}
	for i := range capsuleBarCount {
		v := st.group(ranges[i][0], ranges[i][1])
		v = v * v * 1.25 * capsuleBarEnvelope[i]
		floor := max(f.barW, r.H*capsuleBarRest[i])
		h := max(floor, min(r.H, r.H*v))
		p.Fill(ui.Rect{X: r.X + float32(i)*step, Y: r.Y + (r.H-h)/2, W: f.barW, H: h}, color, f.barW/2)
	}
}

// capsuleRailRect is where the line of how far the song has played goes in the
// capsule w by h, from f.
func capsuleRailRect(w, h float32, f capsuleFit) ui.Rect {
	left := f.artIn + f.art + f.artGap
	right := f.trail + f.ctrl + f.barGap + f.bars + f.barGap
	return ui.Rect{X: left, Y: h - f.railFoot - f.rail, W: max(w-right-left, 0), H: f.rail}
}

// miniCapsuleView is the capsule, in the taskbar: the cover, the line sung
// (with word-by-word karaoke sweep), the 5-bar levels, the controls, and the
// liquid-glass volume overlay when scrolling the wheel.
func (a *app) miniCapsuleView(c *ui.Context, tr *netease.Track, w, h float32) {
	f := capsuleFitOf(h)
	pl := a.pl
	tint := a.capsuleTint()

	// Advance liquid-glass volume physics & choreography.
	st := &a.more.caps.water
	if st.active {
		st.step(c.Now())
	}
	mediaA := st.mediaPresence()

	// Normal media stage (fades smoothly out when water volume overlay enters).
	if mediaA > 0.01 {
		stage := ui.Box(c.Key("cap-media")).Absolute().Top(0).Left(0).Right(0).Bottom(0).Opacity(mediaA)
		stage.Children(func() {
			ui.Row(c.Key("cap-row")).Fill().Padding(0, f.trail, 0, f.artIn).Gap(f.barGap).AlignItems(ui.Center).Children(func() {
				a.capsuleCover(c, tr, f)
				// Clicking the lyric or spectrum opens/closes the floating lyric card.
				mid := ui.ButtonBase(c.Key("cap-mid")).Grow(1).Shrink(1).MinWidth(0).Height(h).
					Gap(f.barGap).AlignItems(ui.Center).FocusRing(false).Cursor(ui.CursorPointer).Label("展开歌词卡片")
				if mid.Clicked() {
					capsuleToggleCard(a)
				}
				mid.Children(func() {
					ui.Column(c.Key("cap-words")).Grow(1).Shrink(1).MinWidth(0).Margin(0, 0, 0, capsuleTextIn*f.s).PassThrough().Children(func() {
						a.capsuleLyric(c, tr, f)
					})
					a.capsuleLevels(c, f, tint)
				})
				ui.Row(c.Key("cap-controls")).Gap(f.ctrlGap).AlignItems(ui.Center).Shrink(0).Children(func() {
					if iconButton(c.Key("cap-prev"), iconPrev, f.glyph, white.Alpha(0.68), "上一首").Size(f.button, f.button).Clicked() {
						pl.Prev()
					}
					if playButton(c.Key("cap-play"), pl.Playing(), f.play, white).Size(f.button, f.button).Clicked() {
						pl.TogglePlay()
					}
					if iconButton(c.Key("cap-next"), iconNext, f.glyph, white.Alpha(0.68), "下一首").Size(f.button, f.button).Clicked() {
						pl.Next()
					}
				})
			})
			r := capsuleRailRect(w, h, f)
			if r.W > 0 {
				a.capsuleRail(c, r, tint)
			}
		})
	}

	// Liquid crystal water volume overlay (Melos 00:06-00:08).
	a.capsuleVolumeOverlay(c, f)
}

// capsuleTint is the color the capsule takes: the cover's, as the mini window's.
func (a *app) capsuleTint() ui.Color {
	if art := a.npArt; art != nil && !art.failed {
		return art.tint
	}
	return ui.RGB(70, 70, 78)
}

// capsuleCover is the cover, round, with its ring and glass sheen, spinning
// gently while playing (respecting 唱片转动); clicking it toggles the floating
// lyric card.
func (a *app) capsuleCover(c *ui.Context, tr *netease.Track, f capsuleFit) {
	b := ui.ButtonBase(c.Key("cap-art")).Size(f.art, f.art).Radius(f.art / 2).Shrink(0).FocusRing(false).
		Cursor(ui.CursorPointer).Label("迷你窗口封面")
	a.more.miniCoverAt = b.LayoutBounds()
	a.more.miniCoverRound = f.art / 2
	if b.Clicked() {
		capsuleToggleCard(a)
	}
	b.Children(func() {
		switch {
		case tr == nil:
			ui.Box(c).Size(f.art, f.art).Radius(f.art / 2).Background(white.Alpha(0.08)).Center().Children(func() {
				markView(c, f.art*0.72, white.Alpha(0.4))
			})
		case a.miniSpins():
			a.barDisc(c, tr, f.art, discFrame)
		default:
			a.coverFill(c, tr.Album.PicURL, miniArtPx(f.art, f.art), f.art/2)
		}
		// Subtle glass shine across top left, as Melos lays over the cover.
		ui.Box(c).Absolute().Top(0).Left(0).Size(f.art, f.art).PassThrough().
			Draw(func(p *ui.Painter, r ui.Rect) {
				p.FillGradient(r, ui.LinearGradient{Angle: 135, Stops: []ui.GradientStop{
					{Color: white.Alpha(0.32), At: 0},
					{Color: white.Alpha(0), At: 0.48},
				}}, min(r.W, r.H)/2)
			})
		// Crisp circular ring around the cover.
		ui.Box(c).Absolute().Top(0).Left(0).Size(f.art, f.art).PassThrough().
			Draw(func(p *ui.Painter, r ui.Rect) { p.Stroke(r, white.Alpha(0.28), min(r.W, r.H)/2, max(1, f.s)) })
	})
}

// capsuleLyric is the line sung, on one line, with word-by-word karaoke sweep
// when word timestamps are available (matching Melos's capsule lyric sweep).
func (a *app) capsuleLyric(c *ui.Context, tr *netease.Track, f capsuleFit) {
	main := "未在播放"
	var words []lyrics.Word
	var lines []lyrics.Line
	pos := a.lyricNowOn(&a.more.caps.clock, c.Now(), a.pl)
	if tr != nil {
		lines, _ = a.shownLyrics()
		cur := lyrics.Index(lines, pos)
		if cur >= 0 && cur < len(lines) && lines[cur].Text != "" {
			main = lines[cur].Text
			words = lines[cur].Words
		} else {
			main = tr.Name
		}
	}

	// Word-by-word karaoke sweep when word timing exists.
	if len(words) > 0 {
		font := ui.Font{Family: a.lyricFamily(), Size: f.lyric, Weight: 700}
		at, edge := a.deskSweepX(words, font, pos)
		totalW, _ := ui.ShapeText(main, font, 0).Size()
		room := max(40, f.text-capsuleTextIn*f.s)
		shift := float32(0)
		if totalW > room && at > room*0.62 {
			shift = min(totalW-room, at-room*0.62)
		}
		lay := func(key any, lit float32) ui.Element {
			col := white.Alpha(0.44).Mix(white.Alpha(0.96), lit)
			return a.lyricFace(ui.Text(c.Key(key), main).FontSize(f.lyric).FontWeight(700).TextColor(col).SingleLine())
		}
		holder := ui.Box(c.Key("cap-karaoke-" + main)).Height(f.lyric * 1.35).ClipX().PassThrough().
			Transition(ui.ElementTransition{Animation: &motionPane, Enter: &ui.Motion{X: 6}, Exit: &ui.Motion{X: -6}})
		holder.Children(func() {
			inner := ui.Box(c.Key("track")).Absolute().Left(-shift).Top(0).Bottom(0).Width(max(totalW+12, room)).PassThrough()
			inner.Children(func() {
				deskSwept(c, at, edge, f.lyric, lay)
			})
		})
		if a.pl.Playing() && len(lines) > 0 {
			c.After(a.deskNextChange(lines, pos))
		}
		return
	}

	a.lyricFace(ui.Text(c.Key(main), main).FontSize(f.lyric).FontWeight(700).TextColor(white.Alpha(0.95)).
		SingleLine().Ellipsis("…").
		Transition(ui.ElementTransition{Animation: &motionPane, Enter: &ui.Motion{X: 6}, Exit: &ui.Motion{X: -6}}))
	if a.pl.Playing() && len(lines) > 0 {
		c.After(a.deskNextChange(lines, pos))
	}
}

// capsuleLevels are the 5 symmetric levels, dancing as the song plays.
func (a *app) capsuleLevels(c *ui.Context, f capsuleFit, tint ui.Color) {
	if a.settings.MiniSoft {
		tint = softColors(tint)
	}
	ui.Box(c.Key("cap-bars")).Size(f.bars, f.bars*0.82).Shrink(0).PassThrough().
		Draw(func(p *ui.Painter, r ui.Rect) {
			lv, live := a.pl.Levels()
			st := &a.more.caps.bars
			st.step(p.Now(), lv, live)
			drawCapsuleBars(p, r, st, f, tint.Mix(white, 0.72).Alpha(0.92))
			if live || st.group(0, player.Bands) > 0.01 {
				p.AnimationFrame()
			}
		})
}

// capsuleRail is how far the song has played: a thin line under the words,
// filled smoothly in the capsule's colors.
func (a *app) capsuleRail(c *ui.Context, r ui.Rect, tint ui.Color) {
	pl := a.pl
	if a.settings.MiniSoft {
		tint = softColors(tint)
	}
	ui.Box(c.Key("cap-rail")).Absolute().Left(r.X).Top(r.Y).Width(r.W).Height(r.H).PassThrough().
		Draw(func(p *ui.Painter, box ui.Rect) {
			radius := box.H / 2
			p.FillGradient(box, ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
				{Color: white.Alpha(0.14), At: 0},
				{Color: white.Alpha(0.06), At: 1},
			}}, radius)
			if d := pl.Duration(); d > 0 {
				k := float32(pl.Position()) / float32(d)
				k = max(0, min(1, k))
				if k > 0 {
					fw := max(box.H, box.W*k)
					fillCol := tint.Mix(white, 0.62)
					p.Fill(ui.Rect{X: box.X, Y: box.Y, W: fw, H: box.H}, fillCol, radius)
				}
			}
			if pl.Playing() {
				p.After(200 * time.Millisecond)
			}
		})
}

// miniBar keeps the mini window in the taskbar: the capsule it is there, and
// where in the bar it goes.
func (a *app) miniBar() bool { return a.settings.MiniBar }

// capsuleBandDisplay returns the taskbar's band in DIPs, its display, and the
// free stretches along it, for the display the mini window is on.
func (a *app) capsuleBandDisplay() (mygo.Rectangle, mygo.Display, [][2]int, bool) {
	if !mygo.App.IsReady() {
		return mygo.Rectangle{}, mygo.Display{}, nil, false
	}
	var ref mygo.Point
	if a.miniWin != nil && a.miniWin.IsVisible() {
		b := a.miniWin.Bounds()
		if b.Width > 0 && b.Height > 0 {
			ref = mygo.Point{X: b.X + b.Width/2, Y: b.Y + b.Height/2}
		}
	}
	if ref == (mygo.Point{}) {
		wa := a.mainWorkArea()
		ref = mygo.Point{X: wa.X + wa.Width/2, Y: wa.Y + wa.Height/2}
	}
	d := mygo.Screen.DisplayNearestPoint(ref)
	band := taskbarBand(d)
	if band.Width <= 0 || band.Height <= 0 {
		return mygo.Rectangle{}, mygo.Display{}, nil, false
	}
	return band, d, taskbarFree(band, d), true
}

// capsuleBand returns the taskbar's band in DIPs, and the free stretches along
// it, for the display the mini window is on.
func (a *app) capsuleBand() (mygo.Rectangle, [][2]int, bool) {
	band, _, free, ok := a.capsuleBandDisplay()
	return band, free, ok
}

// keepCapsuleVisible keeps the capsule visible over the taskbar (as HWND_TOP
// child when docked, or via Z-order lift in the floating fallback).
func (a *app) keepCapsuleVisible() {
	if a.miniWin == nil || !a.settings.MiniBar || !a.miniWin.IsVisible() {
		return
	}
	hwnd := a.miniWin.NativeHandle()
	if bar := a.more.caps.dockedBar; bar != 0 {
		keepTopInTaskbar(hwnd, bar)
		return
	}
	keepOverTaskbar(hwnd)
}

// undockCapsule detaches the mini window from its taskbar parent if docked.
func (a *app) undockCapsule() {
	if a.miniWin != nil {
		undockFromTaskbar(a.miniWin.NativeHandle())
	}
	a.more.caps.dockedBar = 0
}

// cleanupCapsuleOnQuit detaches the taskbar child and closes its popups cleanly
// before process exit so Explorer never holds a stale child window.
func (a *app) cleanupCapsuleOnQuit() {
	a.stopCapsuleWatch()
	a.closeCapsuleCard()
	a.closeMiniMore()
	a.undockCapsule()
}

// placeCapsule puts the mini window in the taskbar (embedding it as a WS_CHILD
// of Shell_TrayWnd so taskbar clicks never flash or cover it), and keeps its
// floating card and settings panel aligned.
func (a *app) placeCapsule() {
	if a.miniWin == nil {
		return
	}
	band, d, free, ok := a.capsuleBandDisplay()
	if !ok {
		return
	}
	w, h := capsuleSize(float32(band.Height))
	x, y := capsuleSpot(band, free, w, h)
	hwnd := a.miniWin.NativeHandle()
	if bar, _, _, found := taskbarFor(band, d); found && dockInTaskbar(hwnd, bar) {
		a.more.caps.dockedBar = bar
		placeDockedInTaskbar(hwnd, bar, band, x, y, w, h, d)
		if !a.miniWin.IsVisible() {
			// ShowInactive triggers MyGo's onShow / render start without
			// activating or altering WS_CHILD placement.
			a.miniWin.ShowInactive()
		}
		keepTopInTaskbar(hwnd, bar)
		a.miniWin.Invalidate()
		a.placeCapsuleCard()
		a.placeMiniMore()
		a.more.caps.band = band
		return
	}
	// Fallback when taskbar docking is unavailable (non-Windows or Explorer busy).
	if a.more.caps.dockedBar != 0 {
		a.undockCapsule()
	}
	nb := mygo.Rectangle{X: x, Y: y, Width: w, Height: h}
	if cur := a.miniWin.Bounds(); cur != nb {
		a.miniWin.SetBounds(nb)
		a.placeCapsuleCard()
		a.placeMiniMore()
	}
	if !a.miniWin.IsVisible() {
		a.miniWin.ShowInactive()
	}
	a.miniWin.SetAlwaysOnTop(true)
	keepOverTaskbar(hwnd)
	a.more.caps.band = band
}

// startCapsuleWatch follows the taskbar under the capsule: maintains HWND_TOP
// inside the taskbar (for Windhawk / XAML refreshes), recovers if Explorer
// restarts, and repositions when the taskbar band changes.
func (a *app) startCapsuleWatch() {
	c := &a.more.caps
	if c.stop != nil {
		return
	}
	stop := make(chan struct{})
	c.stop = stop
	c.ticks = 0
	go func() {
		t := time.NewTicker(250 * time.Millisecond)
		defer t.Stop()
		for {
			select {
			case <-stop:
				return
			case <-t.C:
				mygo.RunOnMain(a.capsuleTick)
			}
		}
	}()
}

// stopCapsuleWatch stops startCapsuleWatch, as the capsule leaves the bar.
func (a *app) stopCapsuleWatch() {
	c := &a.more.caps
	if c.stop != nil {
		close(c.stop)
		c.stop = nil
	}
}

// capsuleTick is a tick of startCapsuleWatch, on the main thread.
func (a *app) capsuleTick() {
	w := a.miniWin
	if w == nil || !a.miniBar() || a.deskFly.win != nil {
		a.stopCapsuleWatch()
		return
	}
	hwnd := w.NativeHandle()
	if bar := a.more.caps.dockedBar; bar != 0 {
		if isDockedInTaskbar(hwnd, bar) {
			keepTopInTaskbar(hwnd, bar)
		} else {
			// Explorer restarted or taskbar HWND changed: re-dock.
			a.more.caps.dockedBar = 0
			a.placeCapsule()
		}
	} else {
		if !w.IsVisible() {
			a.stopCapsuleWatch()
			return
		}
		// Retry docking if Explorer became available, else stay above taskbar.
		if band, d, _, ok := a.capsuleBandDisplay(); ok {
			if bar, _, _, found := taskbarFor(band, d); found && dockInTaskbar(hwnd, bar) {
				a.placeCapsule()
			} else {
				keepOverTaskbar(hwnd)
			}
		} else {
			keepOverTaskbar(hwnd)
		}
	}
	if cw := a.more.caps.card.win; cw != nil && cw.IsVisible() {
		keepOverTaskbar(cw.NativeHandle())
		if a.more.caps.dockedBar == 0 {
			keepAboveWindow(cw.NativeHandle(), hwnd)
		}
	}
	if mw := a.more.miniMore.win; mw != nil && mw.IsVisible() {
		keepOverTaskbar(mw.NativeHandle())
		if a.more.caps.dockedBar == 0 {
			keepAboveWindow(mw.NativeHandle(), hwnd)
		}
		if cw := a.more.caps.card.win; cw != nil && cw.IsVisible() {
			keepAboveWindow(mw.NativeHandle(), cw.NativeHandle())
		}
	}
	a.more.caps.ticks++
	if a.more.caps.ticks%4 != 0 {
		return
	}
	band, _, ok := a.capsuleBand()
	if !ok || band == a.more.caps.band {
		return
	}
	a.placeCapsule()
}

// taskbarBand returns the band of display d that its taskbar takes, in DIPs: the
// side of it the work area leaves out. A display whose taskbar stands up has
// none: the capsule lies down, and so does not go in one.
func taskbarBand(d mygo.Display) mygo.Rectangle {
	b, wa := d.Bounds, d.WorkArea
	band := mygo.Rectangle{}
	switch {
	case wa.Y > b.Y: // at the top
		band = mygo.Rectangle{X: b.X, Y: b.Y, Width: b.Width, Height: wa.Y - b.Y}
	case wa.Y+wa.Height < b.Y+b.Height: // at the foot
		band = mygo.Rectangle{X: b.X, Y: wa.Y + wa.Height, Width: b.Width, Height: b.Y + b.Height - (wa.Y + wa.Height)}
	case wa.X > b.X: // on the left
		band = mygo.Rectangle{X: b.X, Y: b.Y, Width: wa.X - b.X, Height: b.Height}
	case wa.X+wa.Width < b.X+b.Width: // on the right
		band = mygo.Rectangle{X: wa.X + wa.Width, Y: b.Y, Width: b.X + b.Width - (wa.X + wa.Width), Height: b.Height}
	}
	if band.Width <= band.Height {
		return mygo.Rectangle{} // standing up, or none
	}
	return band
}

// taskbarFree returns the stretches of band, a taskbar, that nothing on it
// covers, as pairs of DIPs along it.
func taskbarFree(band mygo.Rectangle, d mygo.Display) [][2]int {
	x0, x1 := int(band.X), int(band.X+band.Width)
	busy := taskbarOccupied(band, d)
	if len(busy) == 0 {
		return [][2]int{{x0, x1}}
	}
	slices.SortFunc(busy, func(a, b [2]int) int { return a[0] - b[0] })
	var out [][2]int
	at := x0
	for _, o := range busy {
		lo, hi := max(o[0], x0), min(o[1], x1)
		if lo > at {
			out = append(out, [2]int{at, lo})
		}
		at = max(at, hi)
	}
	if at < x1 {
		out = append(out, [2]int{at, x1})
	}
	return out
}

// fitMiniBar puts the mini window in the taskbar, or back where it was left, as
// the capsule is taken into the bar or out of it.
func (a *app) fitMiniBar() {
	if a.miniWin == nil {
		return
	}
	if a.miniBar() {
		a.placeCapsule()
		a.startCapsuleWatch()
		return
	}
	a.stopCapsuleWatch()
	a.closeCapsuleCard()
	wasDocked := a.more.caps.dockedBar != 0
	if wasDocked {
		a.undockCapsule()
	}
	s := &a.settings
	w, h := a.miniSize()
	x, y := a.miniSpot(s.MiniX, s.MiniY)
	nb := mygo.Rectangle{X: x, Y: y, Width: w, Height: h}
	if cur := a.miniWin.Bounds(); cur != nb || wasDocked {
		a.miniWin.SetBounds(nb)
	}
	if wasDocked {
		a.miniWin.SetAlwaysOnTop(!s.MiniDesk)
		a.miniWin.ShowInactive()
		a.sinkMini()
	}
	a.miniWin.Invalidate()
}

// miniLooks are what 视觉设计 puts over the capsule's colors: the cover's own,
// or light playing on them.
var miniLooks = []struct{ id, label string }{
	{"", "默认"},
	{"caustics", "水纹"},
	{"aurora", "极光"},
}

// softColors tones c down, as 柔和配色 asks: nearer a grey, less of its own.
func softColors(c ui.Color) ui.Color { return c.Mix(ui.RGB(150, 152, 158), 0.45) }

// capsuleLook draws what 视觉设计 lays over the capsule or lyric card, strictly
// clipped to radius so caustic ripples and aurora curtains never bleed outside
// rounded corners.
func (a *app) capsuleLook(p *ui.Painter, r ui.Rect, tint ui.Color, radius float32) {
	if a.settings.MiniLook == "" {
		return
	}
	if a.settings.MiniSoft {
		tint = softColors(tint)
	}
	p.Clip(r, radius, func() {
		switch a.settings.MiniLook {
		case "caustics":
			a.capsuleCaustics(p, r, tint, radius)
		case "aurora":
			a.capsuleAurora(p, r, tint, radius)
		}
	})
}

// lookPhase is how far through a look's turn of period seconds it is, frozen
// as motion is off. It keeps the window drawing while it moves.
func (a *app) lookPhase(p *ui.Painter, period float64) float32 {
	if a.motion == motionOff {
		return 0
	}
	p.AnimationFrame()
	sec := float64(p.Now().UnixNano()%int64(period*1e9)) / 1e9
	return float32(sec / period)
}

// drawCausticRipples paints smooth, silky water-caustic light washes and slender
// undulating light filaments inside the active rounded clip. Used by both the
// capsule/card (animated) and the 面板设置 水纹 preview swatch (static).
func drawCausticRipples(p *ui.Painter, r ui.Rect, tint ui.Color, radius, phase float32) {
	light := tint.Mix(ui.RGB(186, 246, 255), 0.62)
	deep := tint.Mix(ui.RGB(90, 210, 245), 0.50)

	// Two broad, seamless Oklab caustic light washes drifting gently across r.
	for i := range 2 {
		at := phase + 0.48*float32(i)
		at -= float32(math.Floor(float64(at)))
		mid := 0.14 + 0.72*at
		lo, hi := max(0, mid-0.30), min(1, mid+0.30)
		col := light
		if i == 1 {
			col = deep
		}
		p.FillGradient(r, ui.LinearGradient{Angle: 112 + 34*float32(i), Oklab: true, Stops: []ui.GradientStop{
			{Color: col.Alpha(0), At: lo},
			{Color: col.Alpha(0.11), At: (lo + mid) / 2},
			{Color: col.Alpha(0.18), At: mid},
			{Color: col.Alpha(0.08), At: (mid + hi) / 2},
			{Color: col.Alpha(0), At: hi},
		}}, radius)
	}

	// Slender, anti-aliased curved caustic shimmer ribbons drawn via
	// StrokePolyline (true smooth vector strokes with no axis-aligned stair-steps,
	// scaling cleanly from a 36px capsule to a 300px lyric card).
	const segments = 48
	var pts [segments + 1][2]float32
	coreW := min(max(1.3, r.H*0.022), 2.5)
	haloW := coreW * 4.0
	amp := min(r.H*0.095, 18)
	twoPi := 2 * math.Pi
	for band := range 3 {
		baseY := r.Y + r.H*(0.24+0.26*float32(band))
		phaseShift := float64(phase)*twoPi + float64(band)*2.05
		freq := 1.0 + 0.25*float64(band)
		coreA := 0.20 - 0.035*float32(band)
		haloA := 0.075 - 0.015*float32(band)
		for i := 0; i <= segments; i++ {
			frac := float32(i) / segments
			u := float64(frac)*twoPi*freq + phaseShift
			v := math.Sin(u) + 0.34*math.Sin(2*u-float64(phase)*twoPi*1.5+float64(band))
			pts[i] = [2]float32{r.X + r.W*frac, baseY + float32(v)*amp}
		}
		p.StrokePolyline(pts[:], haloW, light.Alpha(haloA))
		p.StrokePolyline(pts[:], coreW, light.Alpha(coreA))
	}
}

// capsuleCaustics runs ripples of light across the capsule or lyric card: 水纹.
func (a *app) capsuleCaustics(p *ui.Painter, r ui.Rect, tint ui.Color, radius float32) {
	phase := a.lookPhase(p, 7)
	drawCausticRipples(p, r, tint, radius, phase)
}

// capsuleAurora lays curtains of light over the capsule or lyric card: 极光.
func (a *app) capsuleAurora(p *ui.Painter, r ui.Rect, tint ui.Color, radius float32) {
	phase := a.lookPhase(p, 11)
	colors := []ui.Color{tint.Mix(ui.RGB(120, 255, 206), 0.62), tint.Mix(ui.RGB(150, 156, 255), 0.62)}
	for i, c := range colors {
		at := phase + 0.42*float32(i)
		at -= float32(math.Floor(float64(at)))
		mid := 0.1 + 0.8*at
		lo, hi := max(0, mid-0.34), min(1, mid+0.34)
		p.FillGradient(r, ui.LinearGradient{Angle: 100 + 24*float32(i), Oklab: true,
			Stops: []ui.GradientStop{
				{Color: c.Alpha(0), At: lo},
				{Color: c.Alpha(0.3), At: (lo + mid) / 2},
				{Color: c.Alpha(0.34), At: mid},
				{Color: c.Alpha(0.12), At: (mid + hi) / 2},
				{Color: c.Alpha(0), At: hi},
			}}, radius)
	}
}

// miniBarChanged saves what the settings' 任务栏 page chose and puts the mini
// window where they say: in the bar, or back on the desktop.
func (a *app) miniBarChanged() {
	a.changed()
	a.applyMiniLayer()
	if a.more.caps.card.win != nil {
		if a.settings.MiniBar {
			a.fitCapsuleCard()
		} else {
			a.closeCapsuleCard()
		}
	}
}

// miniBarToggled is 贴到任务栏's switch, flipped from was. On, the capsule goes
// into the bar at once, the main window staying as it is: a switch that shows
// nothing until the mini window is opened some other way reads as one that does
// nothing at all.
func (a *app) miniBarToggled(was bool) {
	a.miniBarChanged()
	if a.win != nil && a.settings.MiniBar && !was && (a.miniWin == nil || !a.miniWin.IsVisible()) {
		a.placeMini()
	}
}
