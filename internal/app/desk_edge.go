package app

import (
	"math"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// The lyrics on the desktop go right up to any edge of the screen (#109):
// their tools go on the side of them toward the middle of the screen, so
// that they never keep the lyrics off an edge. Lying in the screen's top
// half, the tools are under the lyrics, in its bottom half over them;
// standing in its left half, they are on the lyrics' right, in its right
// half on their left. Only the lyrics and that side of them are kept on the
// screen; along it, the tools slide back onto the screen as far as they would
// leave it (deskPlace.nudge).
//
// Where the lyrics are left (settings DeskX, DeskY) is where their window
// would be with the lyrics deskToolsRoom under its top, as lying lyrics with
// their tools over them always were: the lyrics' top is that far under DeskY,
// whichever side their tools are on, and settings from before still put them
// where they were.

// A deskSide is the side of the lyrics their tools are on.
type deskSide uint8

const (
	deskToolsOver deskSide = iota
	deskToolsUnder
	deskToolsLeft
	deskToolsRight
)

// deskPlace is where the tools are: their side, and how far they slide along
// it to stay on the screen.
type deskPlace struct {
	side  deskSide
	nudge float32
}

// deskBodyPad is how far under the window's top the lyrics hang when their
// tools are not over them.
const deskBodyPad = 6

// deskToolsGap is the room between the lyrics and tools beside them, and
// deskToolsThick how thick the tools' capsule is.
const (
	deskToolsGap   = 6
	deskToolsThick = 30
)

// deskBodyTop is how far under its window's top lyrics hang, standing or
// lying, their tools on side.
func deskBodyTop(vertical bool, side deskSide) float32 {
	if !vertical && side == deskToolsOver {
		return deskToolsRoom
	}
	return deskBodyPad
}

// deskShift is how much lower than where the lyrics were left (DeskY) their
// window is, standing or lying, their tools on side.
func deskShift(vertical bool, side deskSide) int {
	return int(deskToolsRoom - deskBodyTop(vertical, side))
}

// deskShiftNow is deskShift for the lyrics' window as it is.
func (a *app) deskShiftNow() int {
	return deskShift(a.desk.vertical, a.desk.place.side)
}

// deskBodyTop is how far under the window's top the lyrics hang now.
func (a *app) deskBodyTop() float32 {
	return deskBodyTop(a.desk.vertical, a.desk.place.side)
}

// setDeskPlace puts the tools where p says, and draws the window again for it.
func (a *app) setDeskPlace(p deskPlace) {
	if a.desk.place == p {
		return
	}
	a.desk.place = p
	if a.deskWin != nil {
		a.deskWin.Invalidate()
	}
}

// deskToolsRect is where the tools' capsule is in a window w×h of lyrics
// lying or standing at body, on side, before it slides (deskPlace.nudge):
// tw×th is how large the capsule is.
func deskToolsRect(w, h int, body ui.Rect, side deskSide, tw, th float32) ui.Rect {
	switch side {
	case deskToolsUnder:
		return ui.Rect{X: float32(w)/2 - tw/2, Y: float32(h) - deskToolsRoom + 5, W: tw, H: th}
	case deskToolsLeft:
		return ui.Rect{X: body.X - deskToolsGap - tw, Y: body.Y, W: tw, H: th}
	case deskToolsRight:
		return ui.Rect{X: body.X + body.W + deskToolsGap, Y: body.Y, W: tw, H: th}
	}
	return ui.Rect{X: float32(w)/2 - tw/2, Y: deskToolsRoom - 35, W: tw, H: th}
}

// deskSideFor is the side for lyrics lying or standing at body, a rectangle on
// the screen, in area: toward the screen's middle.
func deskSideFor(area mygo.Rectangle, body ui.Rect, vertical bool) deskSide {
	if vertical {
		if body.X+body.W/2 < float32(area.X)+float32(area.Width)/2 {
			return deskToolsRight
		}
		return deskToolsLeft
	}
	if body.Y+body.H/2 < float32(area.Y)+float32(area.Height)/2 {
		return deskToolsUnder
	}
	return deskToolsOver
}

// areaOf is the area r is in: the one its middle is in, or the one it has
// the most of; -1 if none.
func areaOf(areas []mygo.Rectangle, r ui.Rect) int {
	cx, cy := int(r.X+r.W/2), int(r.Y+r.H/2)
	best, most := -1, 0
	for i, a := range areas {
		if cx >= a.X && cy >= a.Y && cx < a.X+a.Width && cy < a.Y+a.Height {
			return i
		}
		ow := min(int(r.X+r.W), a.X+a.Width) - max(int(r.X), a.X)
		oh := min(int(r.Y+r.H), a.Y+a.Height) - max(int(r.Y), a.Y)
		if ow > 0 && oh > 0 && ow*oh > most {
			best, most = i, ow*oh
		}
	}
	return best
}

func clampF(v, lo, hi float32) float32 { return max(lo, min(v, hi)) }

// deskFit places lyrics left at x, y (DeskX, DeskY), in a window w×h, lying
// or standing: body is where they are in their window across (its X and W)
// and how tall, tw×th how large their tools are. Their tools go toward the
// middle of the screen they are on, and the lyrics with that side of them
// are brought onto it as little as it takes; the tools slide along to stay
// on it. It returns where the lyrics go, again as DeskX, DeskY, and where
// their tools are; ok is false if no area has them.
func deskFit(areas []mygo.Rectangle, x, y, w, h int, body ui.Rect, tw, th float32, vertical bool) (nx, ny int, p deskPlace, ok bool) {
	on := ui.Rect{X: float32(x) + body.X, Y: float32(y + deskToolsRoom), W: body.W, H: body.H}
	i := areaOf(areas, on)
	if i < 0 {
		return x, y, deskPlace{}, false
	}
	area := areas[i]
	p.side = deskSideFor(area, on, vertical)
	top := deskBodyTop(vertical, p.side)
	b := body
	b.Y = top
	tools := deskToolsRect(w, h, b, p.side, tw, th)
	// What is kept on the screen: the lyrics, and their tools across from
	// them, not along.
	keep := b
	if vertical {
		x0, x1 := min(b.X, tools.X), max(b.X+b.W, tools.X+tools.W)
		keep.X, keep.W = x0, x1-x0
	} else {
		y0, y1 := min(b.Y, tools.Y), max(b.Y+b.H, tools.Y+tools.H)
		keep.Y, keep.H = y0, y1-y0
	}
	wx, wy := float32(x), float32(y+deskToolsRoom)-top
	ax0, ay0 := float32(area.X), float32(area.Y)
	ax1, ay1 := float32(area.X+area.Width), float32(area.Y+area.Height)
	kx := clampF(wx+keep.X, ax0, ax1-float32(math.Ceil(float64(keep.W))))
	ky := clampF(wy+keep.Y, ay0, ay1-float32(math.Ceil(float64(keep.H))))
	wx, wy = kx-keep.X, ky-keep.Y
	if vertical {
		ty := wy + tools.Y
		p.nudge = clampF(ty, ay0, ay1-tools.H) - ty
	} else {
		tx := wx + tools.X
		p.nudge = clampF(tx, ax0, ax1-tools.W) - tx
	}
	nx = int(math.Round(float64(wx)))
	ny = int(math.Round(float64(wy+top))) - deskToolsRoom
	return nx, ny, p, true
}

// deskToolsSize is how large the tools' capsule is, lying or standing: as
// laid out last, or as it first is.
func (a *app) deskToolsSize(vertical bool) (float32, float32) {
	if t := a.desk.toolsAt; t.W > 0 && a.deskWin != nil && a.desk.vertical == vertical {
		return t.W, t.H
	}
	if vertical {
		return deskToolsThick, 230
	}
	return 300, deskToolsThick
}

// deskToolsNow is where the tools' capsule is in the lyrics' window now,
// slid as far as it slides.
func (a *app) deskToolsNow() ui.Rect {
	w, h := deskW, deskH+a.deskExtraH()
	if a.desk.vertical {
		w, h = deskVW, deskVH
	}
	body := a.deskBodyRect(a.desk.vertical, w)
	body.Y = a.deskBodyTop()
	tw, th := a.deskToolsSize(a.desk.vertical)
	r := deskToolsRect(w, h, body, a.desk.place.side, tw, th)
	if a.desk.vertical {
		r.Y += a.desk.place.nudge
	} else {
		r.X += a.desk.place.nudge
	}
	return r
}

// deskBodyRect is where the lyrics are in their window, w wide, lying or
// standing: as laid out last, or as they show at first.
func (a *app) deskBodyRect(vertical bool, w int) ui.Rect {
	if b := a.desk.bodyAt; b.W > 0 && a.deskWin != nil && a.desk.vertical == vertical {
		return b
	}
	if vertical {
		return ui.Rect{X: float32(w)/2 - 40, Y: deskBodyPad, W: 80, H: 300}
	}
	return ui.Rect{X: float32(w)/2 - 160, Y: deskToolsRoom, W: 320, H: 70}
}
