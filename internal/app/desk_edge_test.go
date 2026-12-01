package app

import (
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// The lyrics go right up to any edge of the screen, their tools on the side of
// them toward its middle, kept on it whole (#109).
func TestDeskLyricsReachEveryEdge(t *testing.T) {
	areas := []mygo.Rectangle{{X: 0, Y: 0, Width: 1920, Height: 1040}}
	type want struct {
		x, y  int // where the lyrics' body goes on the screen
		side  deskSide
		nudge float32
	}
	check := func(name string, vertical bool, body ui.Rect, x, y int, w want) {
		t.Helper()
		ww, wh := deskW, deskH+36
		tw, th := float32(300), float32(deskToolsThick)
		if vertical {
			ww, wh = deskVW, deskVH
			tw, th = deskToolsThick, 230
		}
		nx, ny, p, ok := deskFit(areas, x, y, ww, wh, body, tw, th, vertical)
		if !ok {
			t.Fatalf("%s: no area", name)
		}
		bx, by := nx+int(body.X), ny+deskToolsRoom
		if bx != w.x || by != w.y || p.side != w.side || p.nudge != w.nudge {
			t.Errorf("%s: lyrics at %d, %d, tools %v nudged %v; want %d, %d, %v nudged %v", name, bx, by, p.side, p.nudge, w.x, w.y, w.side, w.nudge)
		}
		// The window as it is laid out: the body where it was said, and the
		// tools whole on the screen.
		b := body
		b.Y = deskBodyTop(vertical, p.side)
		wy := ny + deskShift(vertical, p.side)
		if got := wy + int(b.Y); got != by {
			t.Errorf("%s: the body hangs at %d in its window, at %d on the screen", name, got, by)
		}
		tr := deskToolsRect(ww, wh, b, p.side, tw, th)
		tx, ty := float32(nx)+tr.X, float32(wy)+tr.Y
		if vertical {
			ty += p.nudge
		} else {
			tx += p.nudge
		}
		if tx < 0 || ty < 0 || tx+tr.W > 1920 || ty+tr.H > 1040 {
			t.Errorf("%s: tools at %v, %v off the screen", name, tx, ty)
		}
	}
	line := ui.Rect{X: 300, W: 320, H: 70}
	// Lying: the tools under the lyrics in the screen's top half, over them in
	// its bottom half; the lyrics up against the top and the foot.
	check("lying by the top", false, line, 400, 10-deskToolsRoom, want{700, 10, deskToolsUnder, 0})
	check("lying past the top", false, line, 400, -20-deskToolsRoom, want{700, 0, deskToolsUnder, 0})
	check("lying in the upper half", false, line, 400, 300-deskToolsRoom, want{700, 300, deskToolsUnder, 0})
	check("lying in the lower half", false, line, 400, 700-deskToolsRoom, want{700, 700, deskToolsOver, 0})
	check("lying past the foot", false, line, 400, 1000-deskToolsRoom, want{700, 1040 - 70, deskToolsOver, 0})
	// Against the left or right edge, a line narrower than the tools: they
	// slide along onto the screen.
	short := ui.Rect{X: 400, W: 120, H: 70}
	check("short line by the left", false, short, -400, 700-deskToolsRoom, want{0, 700, deskToolsOver, 90})
	check("short line by the right", false, short, 1920-520, 700-deskToolsRoom, want{1800, 700, deskToolsOver, -90})

	// Standing: the tools on their right in the screen's left half, on their
	// left in its right half; the lyrics up against either side, the top and
	// the foot.
	column := ui.Rect{X: 100, W: 80, H: 300}
	check("standing by the left", true, column, -100, 300-deskToolsRoom, want{0, 300, deskToolsRight, 0})
	check("standing past the left", true, column, -130, 300-deskToolsRoom, want{0, 300, deskToolsRight, 0})
	check("standing by the right", true, column, 1920-180, 300-deskToolsRoom, want{1840, 300, deskToolsLeft, 0})
	check("standing past the top", true, column, -100, -30-deskToolsRoom, want{0, 0, deskToolsRight, 0})
	// A short column at the foot: the tools, taller than it, slide up.
	low := ui.Rect{X: 100, W: 80, H: 100}
	check("short column by the foot", true, low, -100, 1000-deskToolsRoom, want{0, 940, deskToolsRight, -130})
}

// The tools are drawn on the side of the lyrics deskPlace says.
func TestDeskToolsOnEverySide(t *testing.T) {
	for _, c := range []struct {
		vertical bool
		side     deskSide
	}{{false, deskToolsOver}, {false, deskToolsUnder}, {true, deskToolsLeft}, {true, deskToolsRight}} {
		a := newTestApp()
		a.settings.DeskLyrics = true
		a.desk.vertical, a.desk.place = c.vertical, deskPlace{side: c.side}
		w, h := deskW, deskH+a.deskExtraH()
		body := ui.Rect{X: float32(w)/2 - 160, W: 320, H: 70}
		if c.vertical {
			w, h = deskVW, deskVH
			body = ui.Rect{X: float32(w)/2 - 40, W: 80, H: 300}
		}
		body.Y = a.deskBodyTop()
		a.desk.bodyAt = body
		tt := ui.NewTester(func(ctx *ui.Context) {
			a.deskTools(ctx, a.deskLookOf(a.settings.DeskStyle), true)
		}, w, h)
		tt.Frame()
		tt.Frame()
		got := a.desk.toolsAt
		if got.W == 0 {
			t.Fatalf("%v: no tools laid out", c.side)
		}
		ok := true
		switch c.side {
		case deskToolsOver:
			ok = got.Y+got.H <= body.Y
		case deskToolsUnder:
			ok = got.Y >= body.Y+body.H && got.Y+got.H <= float32(h)
		case deskToolsLeft:
			ok = got.X+got.W <= body.X && got.H > got.W
		case deskToolsRight:
			ok = got.X >= body.X+body.W && got.X+got.W <= float32(w) && got.H > got.W
		}
		if !ok {
			t.Errorf("%v: tools at %v, the lyrics at %v, in a window %dx%d", c.side, got, body, w, h)
		}
	}
}
