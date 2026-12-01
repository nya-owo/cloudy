package app

import (
	"math"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// Lying lyrics keep their tools over them, which kept them off the top of the
// screen: brought on it whole, tools and all, lyrics dragged to its top edge
// came back down by the tools' room (#109). There, the tools go under them
// instead, at the foot of their window, and the lyrics hang from its top.
//
// Where the lyrics are left (settings DeskX, DeskY) is where their window is
// with the tools over them, either way: the lyrics are deskToolsRoom under
// it. With the tools under them, the window is deskShift(true) lower, the
// lyrics deskBelowPad under its top, on the screen just where they were.

// deskBelowPad is how far under its window's top the lyrics hang, their tools
// under them.
const deskBelowPad = 6

// deskShift is how much lower the window is, for the same lyrics, with their
// tools under them.
func deskShift(below bool) int {
	if below {
		return deskToolsRoom - deskBelowPad
	}
	return 0
}

// deskToolsUnder reports whether the lying lyrics have their tools under them.
func (a *app) deskToolsUnder() bool {
	return a.desk.toolsBelow && !a.desk.vertical
}

// deskBodyTop is how far under the window's top the lyrics hang.
func (a *app) deskBodyTop() float32 {
	if a.deskToolsUnder() {
		return deskBelowPad
	}
	return deskToolsRoom
}

// deskToolsTop is where the tools' capsule is in the window: over the lyrics,
// or at the window's foot.
func (a *app) deskToolsTop() float32 {
	if a.deskToolsUnder() {
		return float32(deskH+a.deskExtraH()) - deskToolsRoom + 5
	}
	return deskToolsRoom - 35
}

// setDeskToolsUnder puts the tools of lying lyrics under them, or over them,
// and draws the window again for it.
func (a *app) setDeskToolsUnder(below bool) {
	if a.desk.toolsBelow == below {
		return
	}
	a.desk.toolsBelow = below
	if a.deskWin != nil {
		a.deskWin.Invalidate()
	}
}

// deskFit places lyrics left at x, y (their window with the tools over them),
// w×h, in areas: body is where the lyrics are in that window and tools where
// their tools are. What of them shows is brought on a screen, as little as it
// takes; lying lyrics that would come down from the screen's top for their
// tools have them under them instead, if that keeps them nearer. It returns
// where they go, again with the tools over them, and whether the tools go
// under; ok is false if no area has them.
func deskFit(areas []mygo.Rectangle, x, y, w, h int, body, tools ui.Rect, vertical bool) (nx, ny int, below, ok bool) {
	fit := func(k ui.Rect, wx, wy int) (int, int, int, bool) {
		kx, ky := wx+int(k.X), wy+int(k.Y)
		fx, fy, ok := fitIn(areas, kx, ky, int(math.Ceil(float64(k.W))), int(math.Ceil(float64(k.H))))
		return wx + fx - kx, wy + fy - ky, fy - ky, ok
	}
	ax, ay, down, ok := fit(unionRect(body, tools), x, y)
	if !ok || vertical || down <= 0 {
		return ax, ay, false, ok
	}
	// Brought down from the top: the tools under the lyrics, at the foot
	// of a window as much lower as the lyrics are nearer its top.
	s := deskShift(true)
	under := tools
	under.Y = float32(h) - deskToolsRoom + 5
	b := body
	b.Y -= float32(s)
	bx, by, bdown, bok := fit(unionRect(b, under), x, y+s)
	if bok && deskAbs(bdown) < down {
		return bx, by - s, true, true
	}
	return ax, ay, false, true
}

func deskAbs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}
