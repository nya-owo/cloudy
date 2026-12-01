package app

import (
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// Lying lyrics go up to the screen's top, their tools under them there, and
// stay just where they were left; elsewhere the tools stay over them (#109).
func TestDeskLyricsReachTheScreensTop(t *testing.T) {
	areas := []mygo.Rectangle{{X: 0, Y: 0, Width: 1920, Height: 1040}}
	w, h := deskW, deskH+36
	body := ui.Rect{X: 300, Y: deskToolsRoom, W: 320, H: 70}
	tools := ui.Rect{X: 310, Y: deskToolsRoom - 35, W: 300, H: 30}
	for _, c := range []struct {
		name     string
		y        int
		vertical bool
		wantY    int
		below    bool
	}{
		{"in the middle", 500, false, 500, false},
		{"tools just on the screen", 0, false, 0, false},
		// The lyrics 10 px under the top: the tools over them would be off it.
		{"lyrics by the top", 10 - deskToolsRoom, false, 10 - deskToolsRoom, true},
		// The lyrics 20 px over the top: brought down to it, no further.
		{"lyrics past the top", -20 - deskToolsRoom, false, -deskToolsRoom, true},
		{"standing", 10 - deskToolsRoom, true, -(deskToolsRoom - 35), false},
		{"by the foot", 1000, false, 1040 - int(body.Y+body.H), false},
	} {
		x, y, below, ok := deskFit(areas, 400, c.y, w, h, body, tools, c.vertical)
		if !ok || x != 400 || y != c.wantY || below != c.below {
			t.Errorf("%s: at %d, %d, tools under %v (ok %v); want 400, %d, under %v", c.name, x, y, below, ok, c.wantY, c.below)
		}
		if below {
			// The window goes lower by as much as the lyrics go up in it:
			// they are where deskFit says, the tools under them on the screen.
			top := y + deskShift(true) + deskBelowPad
			if top != y+deskToolsRoom || top < 0 {
				t.Errorf("%s: the lyrics' top at %d, want %d", c.name, top, y+deskToolsRoom)
			}
			if foot := y + deskShift(true) + h - deskToolsRoom + 5 + 30; foot > 1040 {
				t.Errorf("%s: the tools under the lyrics end at %d, off the screen", c.name, foot)
			}
		}
	}
}

// With their tools under them, lying lyrics hang from the top of their
// window, and the tools show under them, whole, in it.
func TestDeskToolsUnderTheLyrics(t *testing.T) {
	for _, under := range []bool{false, true} {
		a := newTestApp()
		a.settings.DeskLyrics = true
		a.desk.toolsBelow = under
		h := deskH + a.deskExtraH()
		tt := ui.NewTester(func(c *ui.Context) {
			a.deskTools(c, a.deskLookOf(a.settings.DeskStyle), true)
			ui.Column(c).Fill().Padding(a.deskBodyTop(), 24, 0, 24).Children(func() {
				ui.Box(c.Key("body")).Size(320, 60)
			})
		}, deskW, h)
		tt.Frame()
		tt.Frame()
		tools := a.desk.toolsAt
		if tools.W == 0 {
			t.Fatal("no tools laid out")
		}
		switch {
		case under && (tools.Y < deskBelowPad+60 || tools.Y+tools.H > float32(h)):
			t.Errorf("tools under the lyrics at %v, in a window %d tall", tools, h)
		case !under && tools.Y+tools.H > deskToolsRoom:
			t.Errorf("tools over the lyrics at %v", tools)
		}
	}
}
