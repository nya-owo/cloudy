package app

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// 面板设置: the mini window's panel, as Melos's is (github.com/Yourkaikai/Melos,
// FullPanelPreferencesWindow). It holds what the window is made as rather than
// the queue, which 更多设置 opens, and it wears that panel's dark colors, a step
// further down than the app's glass. 全屏专注 is not here: Melos opens that panel
// over the whole screen, and the mini window has no screen of its own.

var (
	panelSurface = ui.Hex("#09090b")
	panelRim     = ui.Hex("#25252d")
	panelWell    = ui.Hex("#111114")
	panelHair    = ui.Hex("#1f1f26")
	panelDivider = ui.Hex("#1d1d24")
	panelHover   = ui.Hex("#19191f")
	panelInk     = ui.Hex("#e4e4ea")
	panelMuted   = ui.Hex("#93939a")
	panelPicked  = ui.Hex("#fafafc")
	panelPill    = ui.Hex("#f4f4f6")
	panelPillInk = ui.Hex("#09090b")
	panelCardOn  = ui.Hex("#1e1e25")
	panelCardRim = ui.Hex("#d4d4de")
	panelKnobOff = ui.Hex("#7c7c88")
	panelTrackOn = ui.Hex("#0d0d10")
)

// miniShapes are 面板布局's choices: what the mini window is laid out as.
var miniShapes = []struct{ id, label string }{
	{"card", "歌词卡片"},
	{"wide", "宽幅封面"},
	{"square", "方形唱片"},
}

// miniPanelView is 面板设置: its head, 面板布局, 视觉设计, the two switches,
// 更多设置, and its foot.
func (a *app) miniPanelView(c *ui.Context) {
	s := &a.settings
	fade := ui.Animation{Duration: 140 * time.Millisecond}
	ui.Column(c.Key("panel")).Fill().Radius(20).Background(panelSurface).
		Border(1, panelRim).Shadow(0, 6, 22, 0, ui.RGBA(0, 0, 0, 0.46)).Clip().Children(func() {
		a.miniPanelHead(c, fade)
		ui.Box(c.Key("head-rule")).Height(1).Margin(0, 16, 0, 16).Background(panelDivider)
		ui.Column(c.Key("panel-body")).Grow(1).MinHeight(0).Padding(6, 16, 7, 16).Children(func() {
			a.miniPanelShape(c)
			ui.Text(c, "视觉设计").FontSize(11.5).FontWeight(600).TextColor(panelMuted).Margin(0, 0, 5, 2)
			a.miniPanelLooks(c, fade)
			ui.Box(c.Key("gap-switches")).Height(8)
			ui.Row(c.Key("switches")).Gap(8).Children(func() {
				a.miniPanelSwitchRow(c, "soft", "柔和配色", &s.MiniSoft, fade)
				a.miniPanelSwitchRow(c, "pin", "固定卡片", &s.MiniLocked, fade)
			})
			ui.Box(c.Key("gap-more")).Height(8)
			a.miniPanelMore(c, fade)
			ui.Spacer(c)
		})
		ui.Box(c.Key("foot-rule")).Height(1).Background(panelDivider)
		a.miniPanelFoot(c, fade)
	})
}

// miniPanelHead is the panel's name, and the button that closes it.
func (a *app) miniPanelHead(c *ui.Context, fade ui.Animation) {
	ui.Row(c.Key("head")).Padding(10, 10, 8, 16).Gap(11).AlignItems(ui.Center).Children(func() {
		ui.Text(c, "面板设置").FontSize(15).FontWeight(700).TextColor(panelInk).Grow(1)
		b := ui.ButtonBase(c.Key("close")).Size(26, 26).Radius(8).Center().FocusRing(false).Label("关闭")
		bg, fg := ui.Transparent, panelMuted
		if b.Hovered() {
			bg, fg = panelHover, panelPicked
		}
		b.Background(b.AnimateColor("bg", bg, fade)).TextColor(b.AnimateColor("fg", fg, fade)).Children(func() {
			ui.Icon(c, iconX).Size(12, 12)
		})
		if b.Clicked() {
			a.post(a.closeMiniMore)
		}
	})
}

// panelShapeNow is 面板布局 as it stands: the one chosen, or, for none chosen,
// the one the mini window's own size has laid it out as.
func (a *app) panelShapeNow() string {
	if id := a.settings.MiniShape; id != "" {
		return id
	}
	w, h := float32(miniW), float32(miniH)
	if a.miniWin != nil {
		if b := a.miniWin.Bounds(); b.Width > 0 && b.Height > 0 {
			w, h = float32(b.Width), float32(b.Height)
		}
	}
	switch miniLayoutOf(w, h) {
	case miniWide:
		return "wide"
	case miniSquare:
		return "square"
	}
	return "card"
}

// miniPanelShape is 面板布局: its name, and the three layouts in one track, the
// one chosen raised on a white capsule.
func (a *app) miniPanelShape(c *ui.Context) {
	s := &a.settings
	fade := ui.Animation{Duration: 150 * time.Millisecond}
	now := a.panelShapeNow()
	ui.Text(c, "面板布局").FontSize(11.5).FontWeight(600).TextColor(panelMuted).Margin(0, 0, 5, 2)
	track := ui.Row(c.Key("shape-track")).Height(39).Padding(3).Gap(0).Radius(14).
		Background(panelWell).Border(1, panelHair)
	track.Children(func() {
		for _, shape := range miniShapes {
			shape := shape
			chosen := now == shape.id
			b := ui.ButtonBase(c.Key("shape-" + shape.id)).Grow(1).Height(31).Radius(8).Center().
				FocusRing(false).Label(shape.label)
			bg, ink, weight := ui.Transparent, panelMuted, 500
			if chosen {
				bg, ink, weight = panelPill, panelPillInk, 600
			}
			b.Background(b.AnimateColor("bg", bg, fade))
			b.Children(func() {
				ui.Text(c, shape.label).FontSize(12.5).FontWeight(weight).TextColor(ink)
			})
			if b.Clicked() && !chosen {
				s.MiniShape = shape.id
				a.miniMoreSet()
			}
		}
	})
	ui.Box(c.Key("gap-shape")).Height(9)
}

// miniPanelLooks is 视觉设计: a card for each look, the one chosen ringed, with a
// dot beside its name.
func (a *app) miniPanelLooks(c *ui.Context, fade ui.Animation) {
	s := &a.settings
	track := ui.Row(c.Key("look-track")).Padding(3.5).Gap(4).Radius(14).
		Background(panelWell).Border(1, panelHair)
	track.Children(func() {
		for _, look := range miniLooks {
			look := look
			chosen := s.MiniLook == look.id
			cell := ui.Column(c.Key("look-" + look.id)).Grow(1).Padding(3.5).Gap(5).Radius(8)
			bg, edge := ui.Transparent, ui.Transparent
			if chosen {
				bg, edge = panelCardOn, panelCardRim
			}
			cell.Background(cell.AnimateColor("bg", bg, fade)).Border(1, cell.AnimateColor("edge", edge, fade))
			cell.Children(func() {
				ui.Box(c.Key("thumb")).Height(34).Radius(8).Clip().
					Draw(func(p *ui.Painter, r ui.Rect) { a.drawLookSwatch(p, r, look.id) })
				ui.Row(c).Height(14).Gap(4).AlignItems(ui.Center).Children(func() {
					ui.Text(c, look.label).FontSize(11.5).FontWeight(500).TextColor(panelMuted).Grow(1)
					if chosen {
						ui.Box(c.Key("dot")).Size(5, 5).Radius(999).Shrink(0).Background(a.pal.accent)
					}
				})
			})
			if cell.Clicked() && !chosen {
				s.MiniLook = look.id
				a.miniMoreSet()
			}
		}
	})
	ui.Box(c.Key("gap-looks")).Height(8)
}

// drawLookSwatch paints a look's card: the capsule's own colors for 默认, the
// water of 水纹, or the light of 极光.
func (a *app) drawLookSwatch(p *ui.Painter, r ui.Rect, look string) {
	tint := a.capsuleTint()
	if a.settings.MiniSoft {
		tint = softColors(tint)
	}
	p.Fill(r, ui.RGB(24, 27, 35), 0)
	lit := tint.Mix(ui.RGB(40, 44, 54), 0.56)
	p.FillGradient(r, ui.LinearGradient{Angle: 135, Oklab: true, Stops: []ui.GradientStop{
		{Color: lit.Alpha(0.96), At: 0},
		{Color: ui.RGBA(24, 27, 35, 0.6), At: 0.5},
		{Color: ui.RGBA(17, 20, 27, 0.3), At: 1},
	}}, 0)
	switch look {
	case "caustics":
		p.Clip(r, 8, func() {
			drawCausticRipples(p, r, tint, 8, 0.22)
		})
	case "aurora":
		colors := []ui.Color{tint.Mix(ui.RGB(120, 255, 206), 0.62), tint.Mix(ui.RGB(150, 156, 255), 0.62)}
		for i, col := range colors {
			mid := 0.34 + 0.3*float32(i)
			p.FillGradient(r, ui.LinearGradient{Angle: 105 + 26*float32(i), Oklab: true,
				Stops: []ui.GradientStop{
					{Color: col.Alpha(0), At: max(0, mid-0.3)},
					{Color: col.Alpha(0.42), At: mid},
					{Color: col.Alpha(0), At: min(1, mid+0.3)},
				}}, 0)
		}
	default:
		// A record, as the panel's own card has one.
		cx, cy := r.X+r.W/2, r.Y+r.H/2
		disc := min(r.W, r.H) * 0.72
		p.Fill(ui.Rect{X: cx - disc/2, Y: cy - disc/2, W: disc, H: disc}, ui.Hex("#0b0b0e"), disc/2)
		p.Fill(ui.Rect{X: cx - disc*0.24, Y: cy - disc*0.24, W: disc*0.48, H: disc*0.48}, ui.Hex("#1e1e25"), disc)
		p.Fill(ui.Rect{X: cx - disc*0.1, Y: cy - disc*0.1, W: disc*0.2, H: disc*0.2}, ui.Hex("#d8d8e0"), disc)
		p.Fill(ui.Rect{X: cx - disc*0.03, Y: cy - disc*0.03, W: disc*0.06, H: disc*0.06}, ui.Hex("#09090b"), disc)
	}
}

// miniPanelSwitchRow is one of the two switches in the row: its name, and the
// switch.
func (a *app) miniPanelSwitchRow(c *ui.Context, key, label string, on *bool, fade ui.Animation) {
	b := ui.ButtonBase(c.Key(key)).Grow(1).Height(33).Padding(5, 10, 5, 10).Gap(10).Radius(8).
		AlignItems(ui.Center).FocusRing(false).Label(label).Background(panelWell).Border(1, panelHair)
	if b.Hovered() {
		b.Background(b.AnimateColor("bg", panelHover, fade))
	}
	b.Children(func() {
		ui.Text(c, label).FontSize(12.5).FontWeight(500).TextColor(panelInk).Grow(1).PassThrough()
		a.panelSwitch(c, *on, fade)
	})
	if b.Clicked() {
		*on = !*on
		a.miniMoreSet()
	}
}

// panelSwitch is the panel's switch: a white track with a dark knob when on.
func (a *app) panelSwitch(c *ui.Context, on bool, fade ui.Animation) {
	track := ui.Box(c.Key("switch")).Size(36, 20).Radius(999).Shrink(0).PassThrough()
	bg, edge, at := panelTrackOn, ui.Hex("#32323c"), float32(0)
	knob := panelKnobOff
	if on {
		bg, edge, at, knob = panelPill, panelPill, 16, panelPillInk
	}
	track.Background(track.AnimateColor("bg", bg, fade)).Border(1, track.AnimateColor("edge", edge, fade)).Children(func() {
		b := ui.Box(c.Key("knob")).Size(14, 14).Radius(999).Absolute().Top(2).Left(2).PassThrough()
		b.Background(b.AnimateColor("knob", knob, fade)).
			AnimatePose(ui.Pose{X: at}, ui.Animation{Spring: ui.SpringOptions{Duration: 155 * time.Millisecond, Bounce: 0.2}})
	})
}

// miniPanelMore is 更多设置: its frame, and what opens under it — what the
// panel's own rows do not hold, and the queue, which takes the room left.
func (a *app) miniPanelMore(c *ui.Context, fade ui.Animation) {
	m := &a.more.miniMore
	frame := ui.Column(c.Key("more")).Radius(14).Background(panelWell).Border(1, panelHair).Clip()
	frame.Children(func() {
		head := ui.ButtonBase(c.Key("more-head")).Height(34).Padding(6, 11, 6, 11).Gap(10).
			AlignItems(ui.Center).FocusRing(false).Label("更多设置")
		if head.Hovered() {
			head.Background(head.AnimateColor("bg", panelHover, fade))
		}
		head.Children(func() {
			ui.Text(c, "更多设置").FontSize(12.5).FontWeight(600).TextColor(panelInk).Grow(1).PassThrough()
			icon := iconDown
			if m.more {
				icon = iconUp
			}
			ui.Icon(c.Key(icon), icon).Size(12, 12).Shrink(0).TextColor(panelMuted).
				Transition(ui.ElementTransition{Animation: &motionPress, Enter: &ui.Motion{Scale: 0.8}, Exit: &ui.Motion{Scale: 0.8}})
		})
		if head.Clicked() {
			m.more = !m.more
			// It is as tall as what it holds: the window grows, or shrinks,
			// with 更多设置.
			a.post(a.fitMiniMore)
			c.AnimationFrame()
		}
		if !m.more {
			return
		}
		ui.Column(c.Key("more-body")).Padding(4).Gap(2).Children(func() {
			a.miniBarToggle(c, a.pal.accent)
			a.miniToggle(c, "desk", "固定在桌面", &a.settings.MiniDesk, false, a.pal.accent)
			a.miniToggle(c, "spin", "唱片转动", &a.settings.MiniStill, true, a.pal.accent)
			// The queue takes a room of its own, which it scrolls in.
			ui.Box(c.Key("queue-box")).Height(miniQueueH).Children(func() { a.miniQueue(c, a.pal.accent) })
		})
	})
}

// miniPanelFoot is the panel's foot: that it saves as it goes, and the button
// that puts it back to what it was.
func (a *app) miniPanelFoot(c *ui.Context, fade ui.Animation) {
	ui.Row(c.Key("foot")).Padding(6, 10, 7, 10).Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Text(c, "更改自动保存").FontSize(12).TextColor(panelMuted).Grow(1)
		b := ui.ButtonBase(c.Key("reset")).Height(26).PaddingX(8).Radius(8).Center().FocusRing(false).Label("恢复默认")
		bg, fg := ui.Transparent, panelMuted
		if b.Hovered() {
			bg, fg = panelHover, panelPicked
		}
		b.Background(b.AnimateColor("bg", bg, fade)).Children(func() {
			ui.Text(c, "恢复默认").FontSize(12).TextColor(fg)
		})
		if b.Clicked() {
			a.panelReset()
		}
	})
}

// panelReset puts 面板设置 back as it was as the app came: the layout its size
// gives the window, the cover's own colors, and nothing held.
func (a *app) panelReset() {
	s := &a.settings
	s.MiniShape, s.MiniLook, s.MiniSoft, s.MiniLocked = "", "", false, false
	a.say("panel-reset", "面板设置已恢复默认")
	a.miniMoreSet()
}

// fitMiniMore is what 更多设置 does to the panel's window: it is as tall as what
// it holds, so the window changes size with it.
func (a *app) fitMiniMore() {
	win := a.more.miniMore.win
	if win == nil {
		return
	}
	a.placeMiniMore()
	win.Invalidate()
}