package app

import (
	"encoding/json"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/lyrics"
	"github.com/nya-owo/cloudy/internal/music"
)

// deskSplitApp plays one line with a translation, then next at 100 s.
func deskSplitApp(text, translation, next string) *app {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.DeskLyrics, a.settings.DeskTrans, a.settings.DeskNext = true, true, true
	a.pl.Cue([]music.Track{fixtureTrack(7, music.Track{Name: "x", Duration: 200000})})
	a.pl.SetLyrics([]lyrics.Line{
		{Text: text, Translation: translation, End: 90 * time.Second},
		{At: 100 * time.Second, Text: next},
	})
	return a
}

// Without 左右分离, the translation stays under the line, as it was (#783).
func TestDeskTranslationStaysUnderByDefault(t *testing.T) {
	a := deskSplitApp("夜空中最亮的星", "The brightest star", "b")
	a.settings.DeskSplit = false
	a.settings.DeskStill = true
	tt := ui.NewTester(a.deskView, deskW, float32(a.deskLieH()))
	defer tt.Close()
	tt.Frame()
	tt.Frame()
	line := &a.desk.scene.now
	if len(line.by) != 1 {
		t.Fatalf("%d lines beside the line, want its translation", len(line.by))
	}
	if tr := line.by[0]; tr.y < line.at.Y+line.at.H-0.5 {
		t.Errorf("translation at %v is not under the line at %v", tr.y, line.at.Y+line.at.H)
	}
}

// With 左右分离, the translation lies to the right of the line, not under it
// (#783).
func TestDeskSplitPutsTranslationOnTheRight(t *testing.T) {
	a := deskSplitApp("夜空中最亮的星", "The brightest star in the night sky", "b")
	a.settings.DeskSplit, a.settings.DeskNext = true, false
	a.settings.DeskStill = true
	tt := ui.NewTester(a.deskView, deskW, float32(a.deskLieH()))
	defer tt.Close()
	tt.Frame()
	tt.Frame()
	line := &a.desk.scene.now
	if len(line.by) != 1 {
		t.Fatalf("%d lines beside the line, want only its translation", len(line.by))
	}
	tr := line.by[0]
	if tr.x < line.at.X+line.at.W-0.5 {
		t.Errorf("translation at %v, line ends at %v: not to its right", tr.x, line.at.X+line.at.W)
	}
	if cy, my := tr.y+tr.ink.Height/2, line.at.Y+line.at.H/2; math.Abs(float64(cy-my)) > 2 {
		t.Errorf("translation centre at %v, line centre at %v: not side by side", cy, my)
	}
	rows := []ui.Rect{line.at}
	for _, l := range line.by {
		rows = append(rows, ui.Rect{X: l.x, Y: l.y, W: l.ink.Width, H: l.ink.Height})
	}
	for _, r := range rows {
		if r.X < 0 || r.X+r.W > deskW {
			t.Errorf("%v leaves the window", r)
		}
	}
}

// A long line and a long translation side by side stay inside the window at
// every size: the line slides, and the translation ends in an ellipsis.
func TestDeskSplitLongLinesStayInside(t *testing.T) {
	for _, scale := range []float64{0.5, 1, 1.5} {
		text := strings.Repeat("我曾经跨过山和大海也穿过人山人海", 4)
		translation := strings.Repeat("I once crossed mountains and seas and crowds", 4)
		a := deskSplitApp(text, translation, "")
		a.settings.DeskSplit, a.settings.DeskScale = true, scale
		a.settings.DeskNext = false
		tt := ui.NewTester(a.deskView, deskW, float32(a.deskLieH()))
		tt.Frame()
		tt.Frame()
		line := &a.desk.scene.now
		body := a.desk.scene.body
		if body.X < 0 || body.X+body.W > deskW || body.Y < 0 || body.Y+body.H > float32(a.deskLieH()) {
			tt.Close()
			t.Fatalf("at %v the body is %v in %dx%d", scale, body, deskW, a.deskLieH())
		}
		if !line.main.scroll {
			tt.Close()
			t.Errorf("at %v the long line does not slide", scale)
		}
		if line.at.X < 0 || line.at.X+line.at.W > deskW {
			tt.Close()
			t.Errorf("at %v the line is %v", scale, line.at)
		}
		if len(line.by) != 1 {
			tt.Close()
			t.Fatalf("at %v: %d lines beside the line, want its translation", scale, len(line.by))
		}
		if tr := line.by[0]; tr.x < 0 || tr.x+tr.ink.Width > deskW || tr.ink.Width > deskSplitTransRoom+0.5 {
			tt.Close()
			t.Errorf("at %v the translation is %v wide from %v", scale, tr.ink.Width, tr.x)
		}
		tt.Close()
	}
}

// Three long lines (the line, its translation and the next) still fit the
// window at every size, stacked as they are by default (#783).
func TestDeskNextLongLinesStayInside(t *testing.T) {
	for _, scale := range []float64{0.5, 1, 1.5} {
		text := strings.Repeat("我曾经跨过山和大海也穿过人山人海", 4)
		translation := strings.Repeat("I once crossed mountains and seas", 4)
		next := strings.Repeat("And I wake up kind of tired", 4)
		a := deskSplitApp(text, translation, next)
		a.settings.DeskNextTrans, a.settings.DeskScale = true, scale
		tt := ui.NewTester(a.deskView, deskW, float32(a.deskLieH()))
		tt.Frame()
		tt.Frame()
		line := &a.desk.scene.now
		body := a.desk.scene.body
		if body.X < 0 || body.X+body.W > deskW || body.Y < 0 || body.Y+body.H > float32(a.deskLieH()) {
			tt.Close()
			t.Fatalf("at %v the body is %v in %dx%d", scale, body, deskW, a.deskLieH())
		}
		if len(line.by) != 2 {
			tt.Close()
			t.Fatalf("at %v: %d lines beside the line, want its translation and next", scale, len(line.by))
		}
		for _, l := range line.by {
			if l.x < 0 || l.x+l.ink.Width > deskW {
				tt.Close()
				t.Errorf("at %v a line beside is %v wide from %v", scale, l.ink.Width, l.x)
			}
		}
		tt.Close()
	}
}

// With 有译文时也预告下一句, the next line lies under the translation, and
// without it the translation is the only line beside the sung one (#783).
func TestDeskNextUnderTranslation(t *testing.T) {
	for _, show := range []bool{false, true} {
		a := deskSplitApp("夜空中最亮的星", "The brightest star", "能否听清")
		a.settings.DeskNextTrans = show
		a.settings.DeskStill = true
		tt := ui.NewTester(a.deskView, deskW, float32(a.deskLieH()))
		tt.Frame()
		tt.Frame()
		line := &a.desk.scene.now
		want := 1
		if show {
			want = 2
		}
		if len(line.by) != want {
			tt.Close()
			t.Fatalf("show %v: %d lines beside the line, want %d", show, len(line.by), want)
		}
		if show && line.by[1].y < line.by[0].y+line.by[0].ink.Height-0.5 {
			tt.Close()
			t.Errorf("the next line at %v is not under the translation at %v", line.by[1].y, line.by[0].y)
		}
		tt.Close()
	}
}

// Turning on 左右分离 previews the next line under the translation by
// default, since the translation no longer takes that room (#783).
func TestDeskSplitPreviewsNext(t *testing.T) {
	a := deskSplitApp("夜空中最亮的星", "The brightest star", "能否听清")
	a.settings.DeskSplit, a.settings.DeskNextTrans = true, false
	a.settings.DeskStill = true
	tt := ui.NewTester(a.deskView, deskW, float32(a.deskLieH()))
	defer tt.Close()
	tt.Frame()
	tt.Frame()
	line := &a.desk.scene.now
	if len(line.by) != 2 {
		t.Fatalf("%d lines beside the line, want its translation and next", len(line.by))
	}
	if line.by[1].y < line.by[0].y+line.by[0].ink.Height-0.5 {
		t.Errorf("the next line at %v is not under the translation at %v", line.by[1].y, line.by[0].y)
	}
}

// Without a translation, 左右分离 leaves the line exactly as the default
// layout has it (#783).
func TestDeskSplitWithoutTranslationKeepsTheLayout(t *testing.T) {
	a := deskSplitApp("夜空中最亮的星", "", "b")
	a.settings.DeskSplit = true
	main, trans, next := a.deskLines()
	if trans != "" || main.room != 0 || main.scroll {
		t.Errorf("no translation: %q, room %v, sliding %v", trans, main.room, main.scroll)
	}
	if next != "b" {
		t.Errorf("next %q, want b", next)
	}
	a.settings.DeskNextTrans = true
	if _, trans, next := a.deskLines(); trans != "" || next != "b" {
		t.Errorf("no translation with its next line: %q %q", trans, next)
	}
}

// A song with no lyrics shows its name, and 左右分离 has nothing to split:
// pure music draws, and stays inside the window.
func TestDeskSplitPureMusic(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.DeskLyrics, a.settings.DeskSplit = true, true
	a.pl.Cue([]music.Track{fixtureTrack(7, music.Track{Name: "纯音乐", Duration: 200000})})
	a.pl.SetLyrics(nil)
	main, trans, next := a.deskLines()
	if main.text != "纯音乐" || trans != "" || next != "" {
		t.Fatalf("pure music shows %q, %q, %q", main.text, trans, next)
	}
	tt := ui.NewTester(a.deskView, deskW, float32(a.deskLieH()))
	defer tt.Close()
	tt.Frame()
	tt.Frame()
	if b := a.desk.scene.body; b.X < 0 || b.X+b.W > deskW {
		t.Errorf("pure music's body is %v", b)
	}
}

// The two new switches are in the more panel, and the settings keep them.
func TestDeskSplitOptionsAndPersistence(t *testing.T) {
	a := deskSplitApp("夜空中最亮的星", "The brightest star", "b")
	tt := ui.NewTester(a.deskMoreView, deskMoreW+2*deskMoreEdge, 1500)
	defer tt.Close()
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	if err := tt.Click("有译文时也预告下一句"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.settings.DeskNextTrans {
		t.Error("clicked 有译文时也预告下一句: not set")
	}
	if err := tt.Click("左右分离"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !a.settings.DeskSplit {
		t.Error("clicked 左右分离: not set")
	}
	b, err := json.Marshal(a.settings)
	if err != nil {
		t.Fatal(err)
	}
	var again settings
	if err := json.Unmarshal(b, &again); err != nil {
		t.Fatal(err)
	}
	if !again.DeskSplit || !again.DeskNextTrans {
		t.Errorf("saved settings lost the switches: %+v", again)
	}
}
