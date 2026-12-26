package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/music"
)

// The taskbar lyrics show the song, over the pointer its buttons, and
// follow the songs changing.
func TestTaskbarLyricsView(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.pl.Cue([]music.Track{
		fixtureTrack(7, music.Track{Name: "宝船", Duration: 200000}), fixtureTrack(8, music.Track{Name: "别回头", Duration: 200000}),
	})
	tt := ui.NewTester(a.tbView, tbMaxW, 48)
	defer tt.Close()
	tt.Advance(time.Second)
	if !tt.HasText("宝船") {
		t.Fatalf("does not show the song: %q", tt.Texts())
	}
	if _, ok := tt.AccessByRole(ui.RoleButton, "下一首"); ok {
		t.Error("the buttons show with the pointer elsewhere")
	}
	if err := tt.Hover("打开 Cloudy"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if err := tt.Click("下一首"); err != nil {
		t.Fatal(err)
	}
	a.tb.live.changed()
	a.redraw()
	tt.Advance(time.Second)
	if !tt.HasText("别回头") || tt.HasText("宝船") {
		t.Errorf("after the next song it shows %q", tt.Texts())
	}
	// A right click opens the app's menu, on a button too.
	opened := 0
	tbRightClick = func(*app) { opened++ }
	t.Cleanup(func() { tbRightClick = (*app).tbMenu })
	for i, on := range []string{"别回头", "下一首"} {
		at, ok := tt.Find(on)
		if !ok {
			t.Fatalf("no %s", on)
		}
		tt.RightClickAt(at.Center())
		if opened != i+1 {
			t.Errorf("a right click on %s did not open the menu", on)
		}
	}
}

// Dragged by the cover, the taskbar lyrics stay where they are let go, and the
// drag clicks nothing; a press that hardly moves opens Cloudy as before.
func TestTaskbarLyricsDrag(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings() // the lyrics off: no window is made
	a.pl.Cue([]music.Track{fixtureTrack(7, music.Track{Name: "宝船", Duration: 200000})})
	a.tb.layout = tbLayout{ok: true, dpi: 96, bar: tbRect{0, 1032, 1920, 1080}, gaps: []tbRect{{8, 1032, 700, 1080}, {1200, 1032, 1600, 1080}}}
	a.tb.layout.left, a.tb.layout.right = a.tb.layout.gaps[0], a.tb.layout.gaps[1]
	opened, pointer, real := 0, int32(20), tbPointer
	tbOpen, tbPointer = func(*app) { opened++ }, func() int32 { return pointer }
	t.Cleanup(func() { tbOpen, tbPointer = (*app).showMain, real })
	tt := ui.NewTester(a.tbView, tbMaxW, 48)
	defer tt.Close()
	tt.Advance(time.Second)
	cover, ok := tt.AccessByRole(ui.RoleButton, "打开 Cloudy")
	if !ok {
		t.Fatal("no cover")
	}
	at := cover.Bounds.Center()
	drag := func(by int32) {
		pointer = 20
		tt.Press(at, 0)
		pointer += by
		tt.MoveTo(ui.Point{X: at.X + 1, Y: at.Y}) // the window goes with the pointer
		tt.Release(at)
		tt.Advance(time.Second)
	}
	drag(3)
	if opened != 1 || a.settings.TaskbarLyricsSide != "" {
		t.Errorf("a press moving 3 opened %d times, side %q", opened, a.settings.TaskbarLyricsSide)
	}
	drag(200)
	if opened != 1 {
		t.Error("letting go of a drag clicked the cover")
	}
	if room, left := a.tbRoom(); a.settings.TaskbarLyricsSide != "custom" || !left || room.L != 208 {
		t.Errorf("dragged 200 right of 8: side %q, room %v (left %v)", a.settings.TaskbarLyricsSide, room, left)
	}
	// All of the taskbar taken while they are held: where they were stays.
	was := a.settings.TaskbarLyricsSpot
	gaps := a.tb.layout.gaps
	pointer = 220
	tt.Press(at, 0)
	pointer += 9
	tt.MoveTo(ui.Point{X: at.X + 1, Y: at.Y})
	a.tb.layout.gaps = nil
	pointer += 300
	tt.MoveTo(ui.Point{X: at.X + 2, Y: at.Y})
	tt.Release(at)
	a.tb.layout.gaps = gaps
	if got := a.settings.TaskbarLyricsSpot; got.Stick != "" || got.At < was.At || got.At > was.At+0.01 {
		t.Errorf("dragged with no room left, their spot went from %+v to %+v", was, got)
	}
}
