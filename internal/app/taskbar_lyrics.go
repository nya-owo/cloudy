package app

import (
	"fmt"
	"math"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/lyrics"
	"github.com/nya-owo/cloudy/internal/music"
)

// The lyrics in the Windows taskbar (#377): the line sung over its
// translation, or over the line that follows, by the song's cover, in the
// taskbar's free room (taskbar_host_windows.go puts the window there). Over
// the pointer, the song's buttons come in over the words; a click on the
// cover opens the app, a right click its menu, the wheel sets the volume.

// tbState is the taskbar lyrics' window and what places it.
type tbState struct {
	win    *mygo.Window
	scan   *tbScanner
	layout tbLayout // what the scanner last found
	want   float32  // how wide the content would be, in DIPs
	// winW is how wide the window is, in DIPs: as wide as the content at
	// once as it grows, as it shrinks only once it has (tbView).
	winW   float32
	placed tbRect // where the window was put, in the taskbar's pixels
	over   bool   // the pointer is over it
	// pausedAt is when the song was paused: the lyrics leave the taskbar
	// tbPauseHide later, as nothing is sung, unless the pointer is there.
	pausedAt time.Time
	// widthOf is the song and lyrics want was measured for.
	widthOf tbWidthKey
	swap    tbSwap
	cover   tbCoverSwap
}

// tbSwap is the lines changing: the ones before going up and out as the
// new ones rise in, as the desk lyrics' do.
type tbSwap struct {
	key, main, sub string // what shows
	at             time.Time
	oldMain        string // what showed before, going
	oldSub         string
}

// tbCoverSwap is the cover changing with the song: the new one fading in
// over the one before, growing to its size.
type tbCoverSwap struct {
	url, old string
	at       time.Time
}

// How the cover and the width change with the song.
const tbCoverFade = 450 * time.Millisecond

var tbGlide = ui.Animation{Spring: ui.SpringOptions{Duration: 450 * time.Millisecond}}

type tbWidthKey struct {
	id    string
	lines int
}

const tbPauseHide = 10 * time.Second

// How wide the taskbar lyrics may be, in DIPs: the shortest that still
// holds the cover, the buttons and a few words; the longest before a line
// is better cut short than taking the taskbar.
const tbMinW, tbMaxW = 180, 440

// applyTaskbarLyrics shows the taskbar lyrics or takes them away, as the
// settings say.
func (a *app) applyTaskbarLyrics() {
	if !tbSupported || a.win == nil {
		return
	}
	t := &a.tb
	if !a.settings.TaskbarLyrics {
		t.scan.stop()
		t.scan, t.layout = nil, tbLayout{}
		t.placed = tbRect{}
		a.dropFloat(&t.win)
		return
	}
	if t.scan == nil {
		t.scan = startTaskbarScan(func(l tbLayout) {
			a.post(func() {
				a.tb.layout = l
				a.placeTaskbarLyrics()
			})
		})
	}
	a.placeTaskbarLyrics()
}

// toggleTaskbarLyrics turns them on or off, from wherever that is offered.
func (a *app) toggleTaskbarLyrics() {
	a.settings.TaskbarLyrics = !a.settings.TaskbarLyrics
	a.applyTaskbarLyrics()
	a.changed()
}

// placeTaskbarLyrics puts the window in the taskbar's room, as wide as its
// content, or hides it where there is no room or nothing plays.
func (a *app) placeTaskbarLyrics() {
	t := &a.tb
	l := t.layout
	if !a.settings.TaskbarLyrics || a.quitting {
		return
	}
	room, left := l.roomFor(a.settings.TaskbarLyricsSide)
	idle := false
	if a.pl.Playing() {
		t.pausedAt = time.Time{}
	} else if t.pausedAt.IsZero() {
		t.pausedAt = time.Now()
		time.AfterFunc(tbPauseHide+100*time.Millisecond, func() { a.post(a.placeTaskbarLyrics) })
	} else {
		idle = time.Since(t.pausedAt) >= tbPauseHide && !t.over
	}
	if !l.ok || a.pl.Current() == nil || idle || room.w() < tbPx(tbMinW, l.dpi) {
		if t.win != nil && t.win.IsVisible() {
			t.win.Hide()
		}
		return
	}
	if t.win == nil {
		a.openTaskbarLyrics()
		if t.win == nil {
			return
		}
	}
	hwnd := t.win.NativeHandle()
	if tbParent(hwnd) != l.taskbar {
		if !tbAttach(hwnd, l.taskbar) {
			a.dropFloat(&t.win)
			return
		}
		t.placed = tbRect{}
	}
	want := t.winW
	if want == 0 {
		want = tbMinW
	}
	if !left {
		// By the tray, as wide as the room, never resized: its right end
		// stays put, and a window resized shows what it drew before by its
		// left end for a frame, the buttons a little off. The lyrics glide
		// in it (tbView).
		want = tbMaxW
	}
	w := min(tbPx(want, l.dpi), room.w())
	x := room.L
	if !left {
		x = room.R - w // by the tray
	}
	r := tbRect{L: x - l.bar.L, R: x - l.bar.L + w, B: l.bar.h()}
	if r != t.placed {
		t.placed = r
		tbMove(hwnd, r.L, r.T, r.w(), r.h())
		tbSetOwn(tbRect{L: x, T: l.bar.T, R: x + w, B: l.bar.B})
	}
	if !t.win.IsVisible() {
		t.win.ShowInactive()
	}
}

// openTaskbarLyrics makes the window: a flyout, which alone shows what is
// behind where it draws nothing, of the tray's icon or else of the main
// window, which never takes the keyboard. Being a child of the taskbar
// once placed, its owner places it again only as it is resized or moves.
func (a *app) openTaskbarLyrics() {
	opts := mygo.FlyoutOptions{Hidden: true, Width: tbMinW, Height: 48, Content: ui.View(a.tbView)}
	if a.tray != nil {
		opts.Tray = a.tray
	} else {
		opts.Parent = a.win
	}
	win := mygo.NewFlyout(opts)
	win.OnClose(func(e *mygo.CloseEvent) {
		if !a.quitting {
			e.PreventDefault() // an Escape: it stays
		}
	})
	// The taskbar went, explorer restarting, and took its children with
	// it: a new window goes in the new taskbar, as the scanner finds it.
	win.OnClosed(func() {
		if a.tb.win == win {
			a.tb.win, a.tb.placed = nil, tbRect{}
		}
	})
	if opts.Parent != nil {
		// Placed again by its owner as that moves: back in the taskbar.
		off := a.win.OnMove(func() { a.tb.placed = tbRect{}; a.placeTaskbarLyrics() })
		win.OnClosed(off)
	}
	a.tb.win = win
}

// tbLines returns what the taskbar lyrics show: the line sung and its
// translation, or the line after it; the song and its artists before the
// first line, between lines, while paused, or with no lyrics. key changes
// as what shows does, also for a line sung again in the same words.
func (a *app) tbLines() (main, sub, key string) {
	tr := a.pl.Current()
	if tr == nil {
		return mygo.App.Name(), "", ""
	}
	id := tr.Source + ":" + tr.ID
	song := func() (string, string, string) { return tr.Name, tr.ArtistNames(), id }
	if !a.pl.Playing() {
		return song()
	}
	lines, _ := a.shownLyrics()
	cur := lyrics.Index(lines, a.lyricPos())
	if cur < 0 || lines[cur].Text == "" {
		return song()
	}
	l := &lines[cur]
	key = fmt.Sprintf("%s:%d", id, cur)
	switch {
	case l.Translation != "":
		return l.Text, l.Translation, key
	case cur+1 < len(lines):
		return l.Text, lines[cur+1].Text, key
	}
	return l.Text, "", key
}

// tbInk is the color of the taskbar lyrics' words: the taskbar's own, light
// on a dark taskbar.
func (a *app) tbInk() ui.Color {
	if a.thumbDark {
		return white
	}
	return ui.RGB(0, 0, 0)
}

const (
	tbCover     = 32 // the cover's size, in DIPs
	tbGap       = 10 // between the cover and the words
	tbPad       = 6  // at either end
	tbMainSize  = 14
	tbSubSize   = 12
	tbButton    = 28 // the song's buttons, over the pointer
	tbButtonGap = 2
)

// tbView is the taskbar lyrics: the cover, the two lines, and over the
// pointer the song's buttons. They keep to the side of the room they
// start from, by the widgets or by the tray: as the song changes and the
// lyrics grow or shrink to it, the cover there and the buttons stay put,
// to be pressed again and again.
func (a *app) tbView(c *ui.Context) {
	a.floatTheme(c)
	c.Root().Font(a.deskFamily())
	a.followCover()
	pl := a.pl
	tr := pl.Current()
	ink := a.tbInk()
	main, sub, key := a.tbLines()
	l := a.tb.layout
	room, left := l.roomFor(a.settings.TaskbarLyricsSide)

	root := ui.Row(c.Key("tb")).Fill().AlignItems(ui.Center)
	if !left {
		root.Justify(ui.End) // by the tray
	}

	// As wide as the song's longest line, between the shortest and the
	// longest, gliding there as the song changes; the window, by the
	// widgets, as wide at once as the lyrics grow, and narrower only once
	// they have shrunk (by the tray it holds the room: placeTaskbarLyrics).
	want := a.tbWidth()
	a.tb.want = want
	if l.ok && l.dpi > 0 {
		// No wider than the room: the buttons at its end stay in it.
		want = min(want, float32(room.w())*96/float32(l.dpi))
	}
	wide := want
	if a.motion != motionOff {
		wide = root.AnimateTo("w", want, tbGlide)
	} else {
		root.Jump("w", want)
	}
	gliding := math.Abs(float64(wide-want)) > 0.5
	if gliding {
		c.AnimationFrame()
	}
	if want > a.tb.winW+0.5 || (!gliding && math.Abs(float64(a.tb.winW-want)) > 0.5) {
		a.tb.winW = want
		a.post(a.placeTaskbarLyrics)
	}

	in, out := a.tbSwapping(c, main, sub, key)
	inAlpha, inY, outAlpha, outY := a.deskSwapPose(in, out)

	root.Children(func() {
		body := ui.Row(c.Key("body")).Width(wide).Shrink(0).FillHeight().AlignItems(ui.Center).Padding(0, tbPad).Gap(tbGap)
		// On the lyrics alone: by the tray, the window holds more than them.
		body.HandleInput(func(ev ui.InputEvent) bool {
			if ev.Kind == ui.InputPointerDown && ev.Button == 1 {
				// The app's menu, where the click is: the tray's own, or with
				// no tray icon the system's.
				if a.tray != nil {
					a.toggleTrayPopup()
				} else if win := a.tb.win; win != nil {
					a.post(func() { a.trayMenu().Popup(win) })
				}
				return true
			}
			return a.scrollVolume(ev)
		})
		over := body.Hovered()
		if over != a.tb.over {
			a.tb.over = over
			if !over {
				a.post(a.placeTaskbarLyrics) // paused long since: it goes now
			}
		}
		shown := body.AnimateTo("over", b2f(over), motionHover)
		if shown > 0 && shown < 1 {
			c.AnimationFrame()
		}
		body.Children(func() {
			cover := ui.ButtonBase(c.Key("cover")).Size(tbCover, tbCover).Shrink(0).FocusRing(false).
				Cursor(ui.CursorPointer).Label("打开 Cloudy")
			if cover.Clicked() {
				a.showMain()
			}
			cover.Children(func() { a.tbCoverArt(c, tr, ink) })
			words := ui.Box(c.Key("words")).Grow(1).Shrink(1).MinWidth(0).PassThrough()
			if shown > 0 {
				words.Opacity(1 - 0.85*shown)
			}
			words.Children(func() {
				now := a.tbWords(c, "now", main, sub, ink)
				if in < 1 {
					now.Opacity(inAlpha).Translate(0, inY)
				}
				if out < 1 {
					s := &a.tb.swap
					a.tbWords(c, "was", s.oldMain, s.oldSub, ink).Absolute().Left(0).Right(0).Top(0).
						Opacity(outAlpha).Translate(0, outY)
				}
			})
			if shown > 0 {
				a.tbButtons(c, ink, shown, left)
			}
		})
	})

	// Drawn again as the line changes, not on a clock.
	if pl.Playing() {
		lines, _ := a.shownLyrics()
		pos := a.lyricPos()
		next := time.Second
		if i := lyrics.Index(lines, pos); i+1 < len(lines) {
			next = max(lines[i+1].At-pos, 30*time.Millisecond)
		}
		c.After(next)
	}
}

// tbWords are the two lines, main over sub.
func (a *app) tbWords(c *ui.Context, key, main, sub string, ink ui.Color) ui.Element {
	col := ui.Column(c.Key(key)).Gap(1).MinWidth(0).PassThrough()
	col.Children(func() {
		ui.Text(c.Key("main"), main).FontSize(tbMainSize).FontWeight(600).TextColor(ink).SingleLine().Ellipsis("…")
		if sub != "" {
			ui.Text(c.Key("sub"), sub).FontSize(tbSubSize).FontWeight(500).TextColor(ink.Alpha(0.7)).SingleLine().Ellipsis("…")
		}
	})
	return col
}

// tbSwapping notes what shows, by key, and returns how far in the new lines
// are and how far out the ones before, 1 for none changing: on the desk
// lyrics' clock (deskSwapping), the song changing as a line does.
func (a *app) tbSwapping(c *ui.Context, main, sub, key string) (in, out float32) {
	s := &a.tb.swap
	now := c.Now()
	if key != s.key {
		if s.key != "" && a.motion != motionOff && s.main != "" {
			s.oldMain, s.oldSub, s.at = s.main, s.sub, now
		} else {
			s.at = time.Time{}
		}
		s.key = key
	}
	s.main, s.sub = main, sub
	if s.at.IsZero() {
		return 1, 1
	}
	dur, outDur := deskSwapIn, deskSwapOut
	if a.motion != motionFull {
		dur, outDur = deskSwapLiteIn, deskSwapLiteIn
	}
	gone := now.Sub(s.at)
	if gone >= max(dur, outDur) {
		s.at = time.Time{}
		return 1, 1
	}
	c.AnimationFrame()
	return clamp01(float32(gone) / float32(dur)), clamp01(float32(gone) / float32(outDur))
}

// tbCoverArt is the song's cover, the new one fading in over the one
// before and growing to its size as the song changes.
func (a *app) tbCoverArt(c *ui.Context, tr *music.Track, ink ui.Color) {
	cv := &a.tb.cover
	url := ""
	if tr != nil {
		url = tr.Album.ImageURL
	}
	now := c.Now()
	if url != cv.url {
		if a.motion != motionOff && a.tb.swap.key != "" {
			cv.old, cv.at = cv.url, now
		}
		cv.url = url
	}
	in := float32(1)
	if !cv.at.IsZero() {
		if in = clamp01(float32(now.Sub(cv.at)) / float32(tbCoverFade)); in >= 1 {
			cv.at = time.Time{}
		} else {
			c.AnimationFrame()
		}
	}
	art := func(key, url string) ui.Element {
		box := ui.Box(c.Key(key)).Absolute().Top(0).Left(0).Right(0).Bottom(0)
		box.Children(func() {
			if url != "" {
				a.coverFill(c, url, int(math.Ceil(tbCover*3)), 8)
			} else {
				ui.Box(c).Size(tbCover, tbCover).Radius(8).Background(ink.Alpha(0.12))
			}
		})
		return box
	}
	if in < 1 {
		// Under the new one, whole: never a gap as that one loads.
		art("was", cv.old)
	}
	now1 := art("now", url)
	if in < 1 {
		e := easeOutCubic(in)
		s := 0.86 + 0.14*e
		now1.Opacity(e).TransformOrigin(0.5, 0.5).Scale(s, s)
	}
}

// tbButtons are the song's buttons, over the words, coming in as the
// pointer does: its heart, as the mini player's, then the previous song,
// play or pause, the next. They keep to the side that stays put: by the
// cover on the left, at the end by the tray.
func (a *app) tbButtons(c *ui.Context, ink ui.Color, shown float32, left bool) {
	row := ui.Row(c.Key("buttons")).Absolute().Top(0).Bottom(0).AlignItems(ui.Center).Gap(tbButtonGap).Opacity(shown)
	if left {
		row.Left(tbPad + tbCover + tbGap - (tbButton-16)/2)
	} else {
		row.Right(tbPad)
	}
	row.Children(func() {
		if tr := a.pl.Current(); tr != nil && !heartless(tr) {
			a.heartButton(c.Key("like"), tr, 16, ink, ui.Hex("#ff3b43"), iconHeart, iconHeartFill).Size(tbButton, tbButton)
		} else {
			ui.Box(c.Key("like")).Size(tbButton, tbButton) // the others where they always are
		}
		if iconButton(c.Key("prev"), iconPrev, 16, ink, "上一首").Size(tbButton, tbButton).Clicked() {
			a.pl.Prev()
		}
		if playButton(c.Key("play"), a.pl.Playing(), 18, ink).Size(tbButton, tbButton).Clicked() {
			a.pl.TogglePlay()
		}
		if iconButton(c.Key("next"), iconNext, 16, ink, "下一首").Size(tbButton, tbButton).Clicked() {
			a.pl.Next()
		}
	})
}

// tbWidth is how wide the taskbar lyrics are for the song playing: as its
// longest line and translation, or its name and artists.
func (a *app) tbWidth() float32 {
	tr := a.pl.Current()
	lines, _ := a.shownLyrics()
	key := tbWidthKey{lines: len(lines)}
	if tr != nil {
		key.id = tr.Source + ":" + tr.ID
	}
	if key == a.tb.widthOf && a.tb.want != 0 {
		return a.tb.want
	}
	a.tb.widthOf = key
	family := a.deskFamily()
	width := func(text string, size float32, weight int) float32 {
		if text == "" {
			return 0
		}
		w, _ := ui.ShapeText(text, ui.Font{Family: family, Size: size, Weight: weight}, 0).Size()
		return w
	}
	var words float32
	if tr != nil {
		words = max(width(tr.Name, tbMainSize, 600), width(tr.ArtistNames(), tbSubSize, 500))
	}
	for i := range lines {
		words = max(words, width(lines[i].Text, tbMainSize, 600), width(lines[i].Translation, tbSubSize, 500))
		if words >= tbMaxW {
			break
		}
	}
	return min(max(tbPad*2+tbCover+tbGap+words+2, tbMinW), tbMaxW)
}
