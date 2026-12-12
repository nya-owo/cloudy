package app

import (
	"image"
	"image/color"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// mostOf is the color showing most of all in the box.
func mostOf(img *image.RGBA, box ui.Rect) color.RGBA {
	counts := map[color.RGBA]int{}
	for y := int(box.Y); y < int(box.Y+box.H); y += 2 {
		for x := int(box.X); x < int(box.X+box.W); x += 2 {
			counts[img.RGBAAt(x, y)]++
		}
	}
	var best color.RGBA
	most := 0
	for c, n := range counts {
		if n > most {
			best, most = c, n
		}
	}
	return best
}

// The comments' drawer is a pane of the app, so it takes the color the
// listener chose for the theme rather than a grey of its own: the color
// shows on it, in the dark and in the light (the user, 2026-12-08: its
// background did not follow the theme's color).
func TestTheCommentsDrawerTakesTheChosenColor(t *testing.T) {
	a, tt, _ := coverApp(t)
	// The panes plain, as the owner has them: the drawer's own grey shows
	// rather than glass.
	a.settings.GlassPanels, a.settings.LiquidGlass = false, false
	a.settings.SidebarGlass, a.settings.MainGlass = false, false
	a.comments = commentState{track: 2, loaded: true, total: 3}
	a.npComments, a.npPane = true, paneLyrics
	box := ui.Rect{X: 600, Y: 90, W: 230, H: 420} // in the drawer, past its head
	plate := func() color.RGBA {
		tt.Advance(400 * time.Millisecond)
		tt.Frame()
		return mostOf(tt.Image(), box)
	}

	tt.SetDark(true)
	// The app's own color, as the panes were: the plain grey.
	if c := plate(); c.R != 0x23 || c.G != 0x23 || c.B != 0x27 {
		t.Fatalf("the drawer is %v, want the panes' 35,35,39", c)
	}
	a.settings.Accent = "#3D7BD9"
	if c := plate(); int(c.B)-int(c.R) < 15 {
		t.Errorf("with the blue chosen the drawer is %v: it kept its grey", c)
	}
	a.settings.Accent = "#E0A526"
	if c := plate(); int(c.R)-int(c.B) < 12 {
		t.Errorf("with the rose chosen the drawer is %v: it kept its grey", c)
	}

	tt.SetDark(false)
	a.settings.Accent = "#3D7BD9"
	if c := plate(); int(c.B)-int(c.R) < 12 || c.R < 0xa0 {
		t.Errorf("in the light, with the blue chosen, the drawer is %v", c)
	}
}

// Following the cover, the interface takes its color rather than the one
// chosen under it: the drawer and the pages kept the desktop's blue while
// the songs played (the user, 2026-12-09: the color stayed blue rather than
// changing with the cover, as Now Playing's does).
func TestFollowingTheCoverTakesItsColorThroughout(t *testing.T) {
	a, tt, _ := coverApp(t)
	a.settings.GlassPanels, a.settings.LiquidGlass = false, false
	a.settings.SidebarGlass, a.settings.MainGlass = false, false
	// The cover playing of a warm color, and the blue of the desktop still
	// the color chosen under the one that follows the cover.
	url := "http://cover/2.jpg"
	a.pl.Cue([]netease.Track{
		{ID: 1, Name: "一"},
		{ID: 2, Name: "二", Album: netease.Album{PicURL: url}},
	})
	a.pl.Next()
	a.art.add(netease.Sized(url, 600)+"#backdrop", &artwork{tint: ui.Hex("#E0A526")})
	a.settings.Accent, a.settings.AccentCover = "#3D7BD9", true
	a.comments = commentState{track: 2, loaded: true, total: 3}
	a.npComments, a.npPane = true, paneLyrics
	tt.SetDark(true)
	box := ui.Rect{X: 600, Y: 90, W: 230, H: 420} // in the drawer, past its head
	plate := func() color.RGBA {
		tt.Advance(400 * time.Millisecond)
		tt.Frame()
		return mostOf(tt.Image(), box)
	}

	if c := plate(); int(c.R)-int(c.B) < 12 {
		t.Errorf("following the cover, the drawer is %v: it kept the blue chosen", c)
	}
	// And the window and the panes took a breath of the same color, which
	// is what the pages' own ground shows.
	if bg := a.pal.bg; int(bg.R) <= int(bg.B) {
		t.Errorf("following the cover, the window is %v: it kept the blue chosen", bg)
	}
	if pane := a.pal.pane; int(pane.R) <= int(pane.B) {
		t.Errorf("following the cover, the panes are %v: they kept the blue chosen", pane)
	}

	// The color chosen again: the blue covers where the cover's did.
	a.settings.AccentCover = false
	if c := plate(); int(c.B)-int(c.R) < 15 {
		t.Errorf("chosen again, the drawer is %v: it kept the cover's color", c)
	}
}
