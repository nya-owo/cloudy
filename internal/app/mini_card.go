package app

import (
	"fmt"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/lyrics"
	"netease-music-mygo/internal/netease"
	"netease-music-mygo/internal/player"
)

// The floating lyric card that blooms above the taskbar capsule when clicked,
// matching Melos's TaskbarFullPanelWindow (github.com/Yourkaikai/Melos):
//   - 歌词卡片 (default, 636×224): full-bleed 224×224 album art on the left
//     with song title & artist over a bottom scrim, rich cover-tinted color
//     field on the right with multi-line karaoke lyrics, top-right gear &
//     restore buttons, bottom transport/time/lyrics/volume bar, and a flush
//     bottom interactive progress bar;
//   - 宽幅封面 (460×300): wide top cover fading into lyrics and controls;
//   - 方形唱片 (300×300): full-bleed square cover with lyrics and controls.
//
// Opened as a non-activating DirectComposition flyout (Focusable: false) placed
// before Show, so expanding or closing it never steals focus or lifts the
// taskbar over the capsule.

const (
	capsuleCardW, capsuleCardH     = 636, 224 // Melos HeroDeck exact dimensions
	capsuleCardWideW, capsuleCardWideH = 460, 300
	capsuleCardSqW, capsuleCardSqH     = 300, 300
	capsuleCardGap                 = 10
)

type capsuleCardState struct {
	win      *mygo.Window
	done     chan struct{}
	shut     time.Time
	enter    bool
	clock    lyricClock
	scrub    scrubState
	volAt    time.Time
	seeking  bool
	seekFrac float32
	progBar  ui.Handle
}

// capsuleCardShape returns the active layout of the floating card ("card",
// "wide", or "square"), defaulting to Melos's 歌词卡片.
func (a *app) capsuleCardShape() string {
	switch a.settings.MiniShape {
	case "wide", "square", "card":
		return a.settings.MiniShape
	}
	return "card"
}

// capsuleCardInnerSize returns the visible card dimensions (excluding shadow
// margin deskMoreEdge) for the selected 面板布局.
func (a *app) capsuleCardInnerSize() (int, int) {
	switch a.capsuleCardShape() {
	case "wide":
		return capsuleCardWideW, capsuleCardWideH
	case "square":
		return capsuleCardSqW, capsuleCardSqH
	default:
		return capsuleCardW, capsuleCardH
	}
}

// capsuleCardBox returns the outer window size including transparent shadow room.
func (a *app) capsuleCardBox() (int, int) {
	w, h := a.capsuleCardInnerSize()
	if mygo.App.IsReady() {
		wa := a.mainWorkArea()
		if wa.Width > 0 && wa.Height > 0 {
			w = min(w, max(260, wa.Width-2*deskMoreEdge-24))
			h = min(h, max(180, wa.Height-2*deskMoreEdge-24))
		}
	}
	return w + 2*deskMoreEdge, h + 2*deskMoreEdge
}

// toggleCapsuleCard opens or closes the floating lyric card above the capsule.
func (a *app) toggleCapsuleCard() {
	st := &a.more.caps.card
	if st.win != nil {
		a.closeCapsuleCard()
		return
	}
	if time.Since(st.shut) < 220*time.Millisecond {
		return
	}
	a.openCapsuleCard()
}

// openCapsuleCard creates and displays the floating lyric card above the
// taskbar capsule without activating it or disturbing the taskbar's Z-order.
func (a *app) openCapsuleCard() {
	if a.miniWin == nil || !a.settings.MiniBar {
		return
	}
	st := &a.more.caps.card
	if st.win != nil {
		return
	}
	w, h := a.capsuleCardBox()
	var win *mygo.Window
	if a.tray != nil {
		win = mygo.NewFlyout(mygo.FlyoutOptions{
			Tray: a.tray, Hidden: true, Focusable: false,
			Width: w, Height: h, Content: ui.View(a.capsuleCardView),
		})
	} else {
		win = mygo.NewWindow(mygo.WindowOptions{
			Title: mygo.App.Name() + " 歌词卡片", Panel: true, Hidden: true, Frameless: true, Transparent: true,
			DisableShadow: true, DisableResize: true, AlwaysOnTop: true, SkipTaskbar: true,
			Width: w, Height: h, Content: ui.View(a.capsuleCardView),
		})
	}
	showAtOnce(win.NativeHandle())
	win.OnClose(func(e *mygo.CloseEvent) {
		if !a.quitting {
			e.PreventDefault()
			a.closeCapsuleCard()
		}
	})
	st.win = win
	st.enter = true
	a.placeCapsuleCard()
	win.Show()
	a.keepCapsuleVisible()
	keepOverTaskbar(win.NativeHandle())
	if a.more.caps.dockedBar == 0 {
		keepAboveWindow(win.NativeHandle(), a.miniWin.NativeHandle())
	}
	// If 面板设置 was already open above the capsule, reposition it cleanly
	// beside the newly opened lyric card.
	if a.more.miniMore.win != nil {
		a.placeMiniMore()
		keepAboveWindow(a.more.miniMore.win.NativeHandle(), win.NativeHandle())
	}
	done := make(chan struct{})
	st.done = done
	watchFloatDismiss(func() []uintptr {
		out := []uintptr{win.NativeHandle()}
		if a.miniWin != nil {
			out = append(out, a.miniWin.NativeHandle())
		}
		if a.more.miniMore.win != nil {
			out = append(out, a.more.miniMore.win.NativeHandle())
		}
		return out
	}, done, func() {
		win.Update(func() {
			if st.win != win {
				return
			}
			// 固定卡片 keeps the lyric card pinned when clicking elsewhere;
			// restart the watcher so toggling it off later still works.
			if a.settings.MiniLocked {
				if st.done == done {
					st.done = nil
				}
				a.armCapsuleCardDismiss(win)
				return
			}
			a.closeCapsuleCard()
		})
	})
}

// armCapsuleCardDismiss restarts outside-click watching while the card stays
// pinned, so turning off 固定卡片 immediately resumes auto-dismissal.
func (a *app) armCapsuleCardDismiss(win *mygo.Window) {
	st := &a.more.caps.card
	if st.win != win || st.done != nil {
		return
	}
	done := make(chan struct{})
	st.done = done
	watchFloatDismiss(func() []uintptr {
		out := []uintptr{win.NativeHandle()}
		if a.miniWin != nil {
			out = append(out, a.miniWin.NativeHandle())
		}
		if a.more.miniMore.win != nil {
			out = append(out, a.more.miniMore.win.NativeHandle())
		}
		return out
	}, done, func() {
		win.Update(func() {
			if st.win != win {
				return
			}
			if a.settings.MiniLocked {
				if st.done == done {
					st.done = nil
				}
				a.armCapsuleCardDismiss(win)
				return
			}
			a.closeCapsuleCard()
		})
	})
}

// closeCapsuleCard dismisses the floating lyric card (and 面板设置 beside it).
func (a *app) closeCapsuleCard() {
	st := &a.more.caps.card
	if st.done != nil {
		close(st.done)
		st.done = nil
	}
	if st.win == nil {
		return
	}
	st.shut = time.Now()
	st.seeking = false
	a.dropFloat(&st.win)
	if a.more.miniMore.win != nil {
		a.closeMiniMore()
	}
	if a.miniWin != nil {
		a.keepCapsuleVisible()
		a.miniWin.Invalidate()
	}
}

// fitCapsuleCard resizes and repositions the floating lyric card when 面板布局
// changes while it is open.
func (a *app) fitCapsuleCard() {
	if a.more.caps.card.win == nil {
		return
	}
	a.placeCapsuleCard()
	a.more.caps.card.win.Invalidate()
}

// placeCapsuleCard positions the floating lyric card directly above the taskbar
// capsule (or below if the taskbar is at the top of the screen), aligned with
// the capsule's left edge and clamped inside the monitor's work area.
func (a *app) placeCapsuleCard() {
	win := a.more.caps.card.win
	if win == nil || a.miniWin == nil {
		return
	}
	b := a.miniWin.Bounds()
	w, h := a.capsuleCardBox()
	wa := mygo.Screen.DisplayNearestPoint(mygo.Point{X: b.X + b.Width/2, Y: b.Y + b.Height/2}).WorkArea
	x, y := capsuleCardSpot(b, wa, w, h)
	if cur := win.Bounds(); cur.X != x || cur.Y != y || cur.Width != w || cur.Height != h {
		win.SetBounds(mygo.Rectangle{X: x, Y: y, Width: w, Height: h})
	}
}

// capsuleCardSpot computes the outer window origin (including deskMoreEdge
// shadow margin) for a floating lyric card w by h anchored to capsule b within
// work area wa: above the capsule aligned to its left edge (matching Melos),
// flipping below when the taskbar sits at the top.
func capsuleCardSpot(b, wa mygo.Rectangle, w, h int) (int, int) {
	e, gap := deskMoreEdge, capsuleCardGap
	// Align visible left edges (b.X == x + e).
	x := b.X - e
	// Prefer above the capsule (visible bottom at b.Y - gap).
	aboveY := b.Y - gap - (h - e)
	belowY := b.Y + b.Height + gap - e
	y := aboveY
	if aboveY+e < wa.Y && belowY+(h-e) <= wa.Y+wa.Height {
		y = belowY
	}
	x = max(wa.X-e+8, min(x, wa.X+wa.Width-w+e-8))
	y = max(wa.Y-e+4, min(y, wa.Y+wa.Height-h+e-4))
	return x, y
}

// capsuleCardView renders the floating lyric card window with spring bloom
// entrance from the taskbar capsule.
func (a *app) capsuleCardView(c *ui.Context) {
	a.floatTheme(c)
	a.followCover()
	st := &a.more.caps.card
	tr := a.pl.Current()

	sheet := ui.Box(c.Key("card-sheet")).Fill().Padding(deskMoreEdge)
	if level := a.motionLevel(c); level != motionOff {
		if st.enter {
			st.enter = false
			sheet.Jump("enter", 0)
		}
		k := clamp01(sheet.AnimateTo("enter", 1, motionPane))
		if k < 1 {
			sheet.Opacity(k)
			if level == motionFull {
				s := lerp(0.95, 1, k)
				sheet.TransformOrigin(0.5, 1).Translate(0, 12*(1-k)).Scale(s, s)
			}
		}
	} else {
		st.enter = false
	}

	sheet.HandleInput(func(ev ui.InputEvent) bool {
		if ev.Kind == ui.InputPointerDown && ev.Button == 1 {
			miniRightClick(a)
			return true
		}
		if a.scrollVolume(ev) {
			st.volAt = c.Now()
			return true
		}
		return false
	})

	sheet.Children(func() {
		a.capsuleCardBody(c, tr)
	})
}

// drawCardColorField paints the unified Melos color-field surface tinted by
// the album artwork, plus 柔和配色 & 水纹/极光 visual effects.
func (a *app) drawCardColorField(p *ui.Painter, r ui.Rect) {
	tint := a.capsuleTint()
	if a.settings.MiniSoft {
		tint = softColors(tint)
	}
	deep := tint.Mix(ui.RGB(14, 16, 22), 0.78)
	mid := tint.Mix(ui.RGB(24, 28, 38), 0.62)
	lit := tint.Mix(ui.RGB(44, 50, 66), 0.45)
	p.Fill(r, deep, 20)
	p.FillGradient(r, ui.LinearGradient{Angle: 122, Oklab: true, Stops: []ui.GradientStop{
		{Color: lit.Alpha(0.92), At: 0},
		{Color: mid.Alpha(0.86), At: 0.46},
		{Color: deep.Alpha(0.98), At: 1},
	}}, 20)
	// Subtle living visual design (水纹 / 极光) over the color field.
	a.capsuleLook(p, r, tint, 20)
	// Upper-right soft glass sheen, matching Melos CardTopSheenStop.
	p.FillGradient(r, ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
		{Color: white.Alpha(0.11), At: 0},
		{Color: white.Alpha(0), At: 0.24},
	}}, 20)
}

// coverFillCorners fills its parent with a cover rounded independently at each
// corner (top-left, top-right, bottom-right, bottom-left). Because MyGo's GPU
// shader rounds only the innermost clip, explicit corner radii on the jacket
// and cover image keep the card's outer 20px rounded corners crisp.
func (a *app) coverFillCorners(c *ui.Context, url string, px int, rad [4]float32) {
	box := ui.Box(c).Absolute().Top(0).Left(0).Right(0).Bottom(0).Radius(rad[0], rad[1], rad[2], rad[3])
	bmp := a.coverBitmap(box, false, url, px, 0)
	in := artIn(box, bmp)
	if in < 1 {
		box.Background(a.pal.hover)
	}
	box.Children(func() {
		if bmp == nil || in <= 0 {
			return
		}
		img := ui.Image(c, bmp).Absolute().Top(0).Left(0).Right(0).Bottom(0).Fit(ui.Cover).
			Radius(rad[0], rad[1], rad[2], rad[3])
		if in < 1 {
			img.Opacity(in)
		}
	})
}

// capsuleCardBody builds the rounded 20px card in the chosen 面板布局.
func (a *app) capsuleCardBody(c *ui.Context, tr *netease.Track) {
	card := ui.Box(c.Key("card-vessel")).Fill().Radius(20).TextColor(white).
		Shadow(0, 14, 34, -8, ui.RGBA(0, 0, 0, 0.50)).Clip().
		Draw(func(p *ui.Painter, r ui.Rect) { a.drawCardColorField(p, r) })

	card.Children(func() {
		switch a.capsuleCardShape() {
		case "wide":
			a.capsuleCardWideBody(c, tr)
		case "square":
			a.capsuleCardSquareBody(c, tr)
		default:
			a.capsuleCardLyricsBody(c, tr)
		}
		a.capsuleCardTopActions(c)
		a.capsuleCardBottomProgress(c)
		// Crisp outer glass hairline painted over both artwork and color field.
		ui.Box(c.Key("card-rim")).Absolute().Top(0).Left(0).Right(0).Bottom(0).PassThrough().
			Draw(func(p *ui.Painter, r ui.Rect) { p.Stroke(r, white.Alpha(0.18), 20, 1) })
	})
}

// cardRestoreMain brings back the main window from the floating lyric card
// while keeping the taskbar capsule docked; tests swap it out.
var cardRestoreMain = (*app).restoreMainFromCard

func (a *app) restoreMainFromCard() {
	a.closeCapsuleCard()
	if a.win != nil {
		a.showMain()
	}
}

// capsuleCardTopActions renders the top-right 回到主窗口 and 面板设置 (gear)
// buttons floating cleanly above the card's right edge.
func (a *app) capsuleCardTopActions(c *ui.Context) {
	ui.Row(c.Key("card-top-acts")).Absolute().Top(12).Right(14).Gap(4).AlignItems(ui.Center).Children(func() {
		back := iconButton(c.Key("card-main"), iconExpand, 13.5, white.Alpha(0.48), "回到主窗口").
			Size(28, 28).Tooltip("回到主窗口")
		if back.Clicked() {
			cardRestoreMain(a)
		}
		gearInk := white.Alpha(0.66)
		if a.more.miniMore.win != nil {
			gearInk = miniOnInk
		}
		gear := iconButton(c.Key("card-gear"), iconSettings, 15, gearInk, "面板设置").
			Size(28, 28).Tooltip("面板设置")
		if gear.Clicked() {
			a.toggleMiniMore()
		}
	})
}

// capsuleCardLyricsBody is Melos's signature 636×224 歌词卡片 layout:
// 224×224 full-bleed album art on the left with title/artist over a soft
// bottom scrim, and multi-line karaoke lyrics + transport bar on the right.
func (a *app) capsuleCardLyricsBody(c *ui.Context, tr *netease.Track) {
	const artW = float32(224)
	ui.Row(c.Key("card-split")).Fill().Children(func() {
		// Left 1:1 full-bleed album jacket with explicit 20px left corners so
		// MyGo's innermost-clip GPU shader rounds both top-left and bottom-left.
		leftRad := [4]float32{20, 0, 0, 20}
		jacket := ui.ButtonBase(c.Key("card-jacket")).Width(artW).FillHeight().Shrink(0).
			Radius(leftRad[0], leftRad[1], leftRad[2], leftRad[3]).
			FocusRing(false).Cursor(ui.CursorPointer).Label("播放或暂停").Clip()
		if jacket.Clicked() && tr != nil {
			a.pl.TogglePlay()
		}
		jacketOver := jacket.AnimateTo("over", b2f(jacket.Hovered()), motionHover)
		jacket.Children(func() {
			if tr != nil {
				a.coverFillCorners(c, tr.Album.PicURL, miniArtPx(artW, artW), leftRad)
			} else {
				ui.Box(c).Fill().Radius(leftRad[0], leftRad[1], leftRad[2], leftRad[3]).Background(white.Alpha(0.06)).Center().Children(func() {
					markView(c, 56, white.Alpha(0.28))
				})
			}
			// Bottom readability scrim for title & artist.
			ui.Box(c.Key("card-scrim")).Absolute().Left(0).Right(0).Bottom(0).Height(114).PassThrough().
				Draw(func(p *ui.Painter, r ui.Rect) {
					p.Clip(ui.Rect{X: r.X, Y: r.Y - 40, W: r.W + 40, H: r.H + 40}, 20, func() {
						p.FillGradient(r, ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
							{Color: ui.RGBA(0, 0, 0, 0), At: 0},
							{Color: ui.RGBA(0, 0, 0, 0.38), At: 0.48},
							{Color: ui.RGBA(0, 0, 0, 0.78), At: 1},
						}}, 0)
					})
				})
			// Subtle center play/pause badge on hover.
			if jacketOver > 0.01 && tr != nil {
				ui.Box(c.Key("card-jacket-play")).Absolute().Top(0).Left(0).Right(0).Bottom(0).
					Center().PassThrough().Opacity(jacketOver).Children(func() {
					ui.Box(c).Size(42, 42).Radius(999).Center().Background(ui.RGBA(0, 0, 0, 0.45)).
						Border(1, white.Alpha(0.26)).Children(func() {
						ic := iconPlay
						if a.pl.Playing() {
							ic = iconPause
						}
						ui.Icon(c, ic).Size(16, 16).TextColor(white)
					})
				})
			}
			// Song title & artist anchored bottom-left, 1:1 with Melos.
			name, artist := "未在播放", ""
			if tr != nil {
				name, artist = tr.Name, tr.ArtistNames()
			}
			ui.Column(c.Key("card-meta")).Absolute().Left(16).Right(14).Bottom(16).Gap(2).PassThrough().Children(func() {
				ui.Text(c, name).FontSize(15).FontWeight(700).TextColor(white.Alpha(0.96)).SingleLine().Ellipsis("…")
				if artist != "" {
					ui.Text(c, artist).FontSize(12).TextColor(white.Alpha(0.76)).SingleLine().Ellipsis("…")
				}
			})
		})

		// Right lyric stage + transport bar.
		ui.Column(c.Key("card-right")).Grow(1).Shrink(1).MinWidth(0).FillHeight().Children(func() {
			ui.Column(c.Key("card-lyric-box")).Grow(1).MinHeight(0).Padding(22, 48, 4, 24).
				Justify(ui.Center).Children(func() {
				a.capsuleCardLyrics(c, tr, 340)
			})
			a.capsuleCardControls(c, tr, true)
		})
	})
}

// capsuleCardWideBody is 宽幅封面: wide cover across the top fading softly into
// the cover-tinted deck below with lyrics and controls.
func (a *app) capsuleCardWideBody(c *ui.Context, tr *netease.Track) {
	topRad := [4]float32{20, 20, 0, 0}
	ui.Column(c.Key("card-wide")).Fill().Children(func() {
		ui.Box(c.Key("card-wide-art")).Height(138).Shrink(0).
			Radius(topRad[0], topRad[1], topRad[2], topRad[3]).Clip().Children(func() {
			if tr != nil {
				a.coverFillCorners(c, tr.Album.PicURL, miniArtPx(capsuleCardWideW, 138), topRad)
			} else {
				ui.Box(c).Fill().Radius(topRad[0], topRad[1], topRad[2], topRad[3]).Background(white.Alpha(0.06))
			}
			ui.Box(c.Key("card-wide-fade")).Absolute().Top(0).Left(0).Right(0).Bottom(0).PassThrough().
				Draw(func(p *ui.Painter, r ui.Rect) {
					tint := a.capsuleTint()
					if a.settings.MiniSoft {
						tint = softColors(tint)
					}
					deep := tint.Mix(ui.RGB(20, 24, 33), 0.72)
					p.Clip(ui.Rect{X: r.X, Y: r.Y, W: r.W, H: r.H + 40}, 20, func() {
						p.FillGradient(r, ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
							{Color: ui.RGBA(0, 0, 0, 0.08), At: 0},
							{Color: deep.Alpha(0.35), At: 0.55},
							{Color: deep.Alpha(0.95), At: 1},
						}}, 0)
					})
				})
			name, artist := "未在播放", ""
			if tr != nil {
				name, artist = tr.Name, tr.ArtistNames()
			}
			ui.Column(c.Key("card-wide-meta")).Absolute().Left(18).Right(80).Bottom(10).Gap(2).PassThrough().Children(func() {
				ui.Text(c, name).FontSize(15).FontWeight(700).TextColor(white.Alpha(0.96)).SingleLine().Ellipsis("…")
				if artist != "" {
					ui.Text(c, artist).FontSize(12).TextColor(white.Alpha(0.72)).SingleLine().Ellipsis("…")
				}
			})
		})
		ui.Column(c.Key("card-wide-lyric")).Grow(1).MinHeight(0).Padding(6, 20, 2, 20).Justify(ui.Center).Children(func() {
			a.capsuleCardLyrics(c, tr, capsuleCardWideW-40)
		})
		a.capsuleCardControls(c, tr, true)
	})
}

// capsuleCardSquareBody is 方形唱片: full-bleed square cover with lyrics and
// transport controls overlaid on a smooth bottom scrim.
func (a *app) capsuleCardSquareBody(c *ui.Context, tr *netease.Track) {
	if tr != nil {
		ui.Box(c.Key("card-sq-art")).Absolute().Top(0).Left(0).Right(0).Bottom(0).Radius(20).PassThrough().Children(func() {
			a.coverFill(c, tr.Album.PicURL, miniArtPx(capsuleCardSqW, capsuleCardSqH), 20)
		})
	}
	ui.Box(c.Key("card-sq-shade")).Absolute().Top(0).Left(0).Right(0).Bottom(0).PassThrough().
		Draw(func(p *ui.Painter, r ui.Rect) {
			p.FillGradient(r, ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
				{Color: ui.RGBA(0, 0, 0, 0.22), At: 0},
				{Color: ui.RGBA(0, 0, 0, 0.12), At: 0.30},
				{Color: ui.RGBA(0, 0, 0, 0.58), At: 0.62},
				{Color: ui.RGBA(0, 0, 0, 0.86), At: 1},
			}}, 20)
		})
	// Positioned after the art and shade so the text and controls paint above
	// the scrim and receive pointer clicks cleanly.
	ui.Column(c.Key("card-sq-content")).Absolute().Top(0).Left(0).Right(0).Bottom(0).Justify(ui.End).Children(func() {
		name, artist := "未在播放", ""
		if tr != nil {
			name, artist = tr.Name, tr.ArtistNames()
		}
		ui.Column(c.Key("card-sq-meta")).Padding(0, 18, 8, 18).Gap(2).Children(func() {
			ui.Text(c, name).FontSize(16).FontWeight(700).TextColor(white.Alpha(0.96)).SingleLine().Ellipsis("…")
			if artist != "" {
				ui.Text(c, artist).FontSize(12).TextColor(white.Alpha(0.72)).SingleLine().Ellipsis("…")
			}
		})
		ui.Column(c.Key("card-sq-lyric")).Padding(0, 18, 6, 18).Children(func() {
			a.capsuleCardLyricsCompact(c, tr)
		})
		a.capsuleCardControls(c, tr, false)
	})
}

// capsuleCardLyrics renders the 4-line Melos vertical lyric drum: previous line
// (muted), active line (20px bold with word-by-word karaoke sweep), and the two
// lines that follow (or translation + next).
func (a *app) capsuleCardLyrics(c *ui.Context, tr *netease.Track, maxW float32) {
	if tr == nil {
		ui.Text(c, "暂无正在播放的歌曲").FontSize(15).FontWeight(600).TextColor(white.Alpha(0.48))
		return
	}
	lines, _ := a.shownLyrics()
	pos := a.lyricNowOn(&a.more.caps.clock, c.Now(), a.pl)
	if len(lines) == 0 {
		ui.Column(c.Key("card-nolyric")).Gap(4).Children(func() {
			ui.Text(c, tr.Name).FontSize(19).FontWeight(700).TextColor(white.Alpha(0.92)).SingleLine().Ellipsis("…")
			sub := tr.ArtistNames()
			if sub == "" {
				sub = "暂无歌词"
			}
			ui.Text(c, sub).FontSize(13).TextColor(white.Alpha(0.48)).SingleLine().Ellipsis("…")
		})
		return
	}

	cur := lyrics.Index(lines, pos)
	prevText, curText, next1, next2 := "", "", "", ""
	var curWords []lyrics.Word
	if cur > 0 {
		for i := cur - 1; i >= 0; i-- {
			if lines[i].Text != "" {
				prevText = lines[i].Text
				break
			}
		}
	}
	if cur >= 0 && cur < len(lines) {
		curText = lines[cur].Text
		curWords = lines[cur].Words
		if lines[cur].Translation != "" && a.settings.LyricTrans {
			next1 = lines[cur].Translation
		} else if lines[cur].Roman != "" && a.settings.LyricRoman {
			next1 = lines[cur].Roman
		}
	}
	// Fill remaining upcoming lyric lines.
	for i := max(0, cur+1); i < len(lines); i++ {
		if lines[i].Text == "" {
			continue
		}
		if curText == "" {
			curText = lines[i].Text
			curWords = lines[i].Words
			continue
		}
		if next1 == "" {
			next1 = lines[i].Text
			continue
		}
		if next2 == "" {
			next2 = lines[i].Text
			break
		}
	}

	col := ui.Column(c.Key("card-drum")).Gap(7).MinWidth(0).AlignItems(ui.Stretch)
	a.lyricFace(col)
	col.Children(func() {
		if prevText != "" {
			ui.Text(c.Key("p-"+prevText), prevText).FontSize(13).FontWeight(500).
				TextColor(white.Alpha(0.40)).SingleLine().Ellipsis("…")
		}
		a.capsuleCardCurrentLine(c, curText, curWords, pos, 20, maxW)
		if next1 != "" {
			ui.Text(c.Key("n1-"+next1), next1).FontSize(13.5).FontWeight(500).
				TextColor(white.Alpha(0.54)).SingleLine().Ellipsis("…")
		}
		if next2 != "" {
			ui.Text(c.Key("n2-"+next2), next2).FontSize(12.5).FontWeight(400).
				TextColor(white.Alpha(0.32)).SingleLine().Ellipsis("…")
		}
	})

	if a.pl.Playing() {
		c.After(a.deskNextChange(lines, pos))
	}
}

// capsuleCardLyricsCompact shows current + next line for the compact square card.
func (a *app) capsuleCardLyricsCompact(c *ui.Context, tr *netease.Track) {
	if tr == nil {
		return
	}
	lines, _ := a.shownLyrics()
	pos := a.lyricNowOn(&a.more.caps.clock, c.Now(), a.pl)
	main, next, cur := a.lyricPair(lines)
	if main == "" {
		main = tr.Album.Name
	}
	var words []lyrics.Word
	if cur >= 0 && cur < len(lines) {
		words = lines[cur].Words
	}
	col := ui.Column(c.Key("card-sq-drum")).Gap(4).MinWidth(0).AlignItems(ui.Stretch)
	a.lyricFace(col)
	col.Children(func() {
		a.capsuleCardCurrentLine(c, main, words, pos, 16, capsuleCardSqW-36)
		if next != "" {
			ui.Text(c.Key("sq-n-"+next), next).FontSize(12).TextColor(white.Alpha(0.52)).SingleLine().Ellipsis("…")
		}
	})
	if a.pl.Playing() && len(lines) > 0 {
		c.After(a.deskNextChange(lines, pos))
	}
}

// capsuleCardCurrentLine draws the active lyric line with karaoke word sweep
// when word timestamps exist, and smooth vertical glide on line changes.
func (a *app) capsuleCardCurrentLine(c *ui.Context, text string, words []lyrics.Word, pos time.Duration, size, maxW float32) {
	if text == "" {
		ui.Text(c.Key("cur-empty"), "···").FontSize(size).FontWeight(700).TextColor(white.Alpha(0.45))
		return
	}
	trAnim := ui.ElementTransition{Animation: &motionPane, Enter: &ui.Motion{Y: 7}, Exit: &ui.Motion{Y: -7}}
	if len(words) > 0 {
		font := ui.Font{Family: a.lyricFamily(), Size: size, Weight: 700}
		at, edge := a.deskSweepX(words, font, pos)
		totalW, _ := ui.ShapeText(text, font, 0).Size()
		room := max(60, maxW)
		shift := float32(0)
		if totalW > room && at > room*0.64 {
			shift = min(totalW-room, at-room*0.64)
		}
		lay := func(key any, lit float32) ui.Element {
			col := white.Alpha(0.46).Mix(white.Alpha(0.98), lit)
			return a.lyricFace(ui.Text(c.Key(key), text).FontSize(size).FontWeight(700).TextColor(col).SingleLine())
		}
		holder := ui.Box(c.Key("cur-k-" + text)).Height(size * 1.38).ClipX().PassThrough().Transition(trAnim)
		holder.Children(func() {
			ui.Box(c.Key("track")).Absolute().Left(-shift).Top(0).Bottom(0).Width(max(totalW+16, room)).PassThrough().Children(func() {
				deskSwept(c, at, edge, size, lay)
			})
		})
		return
	}
	a.lyricFace(ui.Text(c.Key("cur-"+text), text).FontSize(size).FontWeight(700).TextColor(white.Alpha(0.96)).
		SingleLine().Ellipsis("…").Transition(trAnim))
}

// capsuleCardControls renders the bottom transport bar matching Melos:
// play mode, prev, circular play/pause, next, like heart, time readout,
// desktop lyrics toggle with indicator dot, and volume/mute button.
func (a *app) capsuleCardControls(c *ui.Context, tr *netease.Track, full bool) {
	pl := a.pl
	st := &a.more.caps.card
	padX := float32(18)
	if full {
		padX = 20
	}
	ui.Row(c.Key("card-ctrl-bar")).Height(46).Padding(0, padX, 10, padX).Gap(6).AlignItems(ui.Center).Children(func() {
		// Left transport cluster.
		ui.Row(c.Key("card-transport")).Gap(4).AlignItems(ui.Center).Shrink(0).Children(func() {
			if full {
				mode := pl.Mode()
				mInk := white.Alpha(0.84)
				if mode == player.ModeOrder {
					mInk = white.Alpha(0.46)
				}
				if iconButton(c.Key("card-mode"), modeIcon(mode), 14, mInk, mode.Name()).Size(28, 28).Tooltip(mode.Name()).Clicked() {
					a.say("mode", pl.CycleMode().Name())
				}
			}
			if iconButton(c.Key("card-prev"), iconPrev, 15, white.Alpha(0.84), "上一首").Size(30, 30).Clicked() {
				pl.Prev()
			}
			// Circular hero play/pause button, 1:1 with Melos.
			play := ui.ButtonBase(c.Key("card-play")).Size(38, 38).Radius(999).Center().FocusRing(false).
				Cursor(ui.CursorPointer).Label("播放或暂停")
			pBg := white.Alpha(0.14)
			if play.Hovered() {
				pBg = white.Alpha(0.24)
			}
			play.Background(play.AnimateColor("bg", pBg, motionHover)).Border(1, white.Alpha(0.12))
			a.pressPose(play, 0.92)
			play.Children(func() {
				playPause(c, play, pl.Playing(), 18)
			})
			if play.Clicked() {
				pl.TogglePlay()
			}
			if iconButton(c.Key("card-next"), iconNext, 15, white.Alpha(0.84), "下一首").Size(30, 30).Clicked() {
				pl.Next()
			}
			if tr != nil && tr.LocalPath == "" {
				a.heartButton(c.Key("card-like"), tr, 15, white.Alpha(0.72), ui.Hex("#ff3b43"), iconHeart, iconHeartFill).Size(30, 30)
			}
		})

		ui.Spacer(c)

		// Right info & utility cluster.
		ui.Row(c.Key("card-util")).Gap(6).AlignItems(ui.Center).Shrink(0).Children(func() {
			// Show live volume % briefly after wheel scroll, otherwise time readout.
			showVol := !st.volAt.IsZero() && c.Now().Sub(st.volAt) < volumeShown
			if showVol {
				c.After(volumeShown - c.Now().Sub(st.volAt))
				ui.Text(c, fmt.Sprintf("音量 %d%%", int(a.volume*100+0.5))).FontSize(12).FontWeight(600).
					TextColor(white.Alpha(0.86)).SingleLine()
			} else if full {
				pos, dur := pl.Position(), pl.Duration()
				if st.seeking && dur > 0 {
					pos = time.Duration(float64(dur) * float64(st.seekFrac))
				}
				ui.Row(c.Key("card-time")).Gap(2).AlignItems(ui.Baseline).Children(func() {
					ui.Text(c, clock(pos)).FontSize(12).FontWeight(500).TextColor(white.Alpha(0.86)).SingleLine()
					ui.Text(c, "/ "+clock(dur)).FontSize(11.5).TextColor(white.Alpha(0.44)).SingleLine()
				})
			}

			// Desktop lyrics toggle with subtle active indicator dot underneath.
			deskInk, deskTip := white.Alpha(0.50), "打开桌面歌词"
			if a.settings.DeskLyrics {
				deskInk, deskTip = white.Alpha(0.92), "关闭桌面歌词"
			}
			deskBox := ui.Box(c.Key("card-desk-wrap")).Size(28, 28).Center()
			deskBox.Children(func() {
				if iconButton(c.Key("card-desk"), iconSubtitles, 14, deskInk, deskTip).Size(28, 28).Tooltip(deskTip).Clicked() {
					a.toggleDeskLyrics()
				}
				if a.settings.DeskLyrics {
					ui.Box(c.Key("card-desk-dot")).Absolute().Bottom(1).Left(12.5).Size(3, 3).Radius(999).
						Background(white.Alpha(0.9)).PassThrough()
				}
			})

			// Volume / mute toggle button.
			if iconButton(c.Key("card-vol"), volumeIcon(a.volume), 15, white.Alpha(0.76), "静音").Size(28, 28).Tooltip("点击静音，滚轮调节音量").Clicked() {
				a.toggleMute()
				st.volAt = c.Now()
			}
		})
	})
}

// capsuleCardBottomProgress draws the flush full-width interactive progress bar
// along the bottom edge of the floating lyric card (1:1 with Melos).
func (a *app) capsuleCardBottomProgress(c *ui.Context) {
	pl := a.pl
	st := &a.more.caps.card
	bar := ui.Box(c.Key("card-prog")).Bind(&st.progBar).Absolute().Left(0).Right(0).Bottom(0).Height(8).Cursor(ui.CursorPointer)
	hot := bar.AnimateTo("hot", b2f(bar.Hovered() || st.seeking), motionHover)
	bar.HandleInput(func(ev ui.InputEvent) bool {
		dur := pl.Duration()
		if dur <= 0 {
			return false
		}
		bounds := st.progBar.Bounds(c)
		if bounds.W <= 0 {
			return false
		}
		frac := clamp01((ev.X - bounds.X) / bounds.W)
		switch ev.Kind {
		case ui.InputPointerDown:
			if ev.Button == 0 {
				st.seeking = true
				st.seekFrac = frac
				return true
			}
		case ui.InputPointerMove:
			if st.seeking {
				st.seekFrac = frac
				return true
			}
		case ui.InputPointerUp:
			if st.seeking && ev.Button == 0 {
				st.seeking = false
				pl.Seek(time.Duration(float64(dur) * float64(frac)))
				return true
			}
		}
		return false
	})
	bar.Draw(func(p *ui.Painter, r ui.Rect) {
		thick := lerp(3, 5, hot)
		y := r.Y + r.H - thick
		// Clip against a 20px-rounded bottom shape matching card-vessel so the
		// flush progress bar curves cleanly into both bottom corners.
		p.Clip(ui.Rect{X: r.X, Y: r.Y - 32, W: r.W, H: r.H + 32}, 20, func() {
			track := ui.Rect{X: r.X, Y: y, W: r.W, H: thick}
			p.Fill(track, white.Alpha(0.14+0.08*hot), 0)
			frac := float32(0)
			if st.seeking {
				frac = st.seekFrac
			} else if d := pl.Duration(); d > 0 {
				frac = clamp01(float32(pl.Position()) / float32(d))
			}
			if frac > 0 {
				p.Fill(ui.Rect{X: r.X, Y: y, W: r.W * frac, H: thick}, white.Alpha(0.86+0.12*hot), 0)
			}
		})
		if pl.Playing() {
			p.After(200 * time.Millisecond)
		}
	})
}
