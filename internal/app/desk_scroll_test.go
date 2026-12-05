package app

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/lyrics"
	"netease-music-mygo/internal/netease"
)

// deskScrollApp plays text as a line too long for the room, sung from 0 to
// 90 s, the next line at 100 s.
func deskScrollApp(text string) *app {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.DeskLyrics = true
	a.pl.Cue([]netease.Track{{ID: 7, Name: "x", Duration: 200000}})
	a.pl.SetLyrics([]lyrics.Line{{Text: text, End: 90 * time.Second}, {At: 100 * time.Second, Text: "And I wake up kind of tired"}})
	return a
}

// A character fading out at the edge of the room a long line slides past
// is clear there, not drawn solid: faded to nothing, its color had no
// alpha, and text in rich text whose color is clear takes the text's own
// color, opaque, so the characters at both edges flashed white as the line
// slid (#357).
func TestDeskScrollEdgesFade(t *testing.T) {
	text := strings.Repeat("I wake up kind of wired and I wake up kind of cold ", 2)
	// Faint there, as it fades. (Edged, the eight copies of a character
	// faded a little lie over one another, darker than one: TestDeskFaded
	// keeps the edge from being clear too.)
	for style, most := range map[string]uint8{"plain": 100} {
		a := deskScrollApp(text)
		a.settings.DeskStyle, a.settings.DeskStill = style, true
		if m, _ := a.deskLines(); !m.scroll {
			t.Fatalf("the line does not slide: %+v", m)
		}
		tt := ui.NewTester(a.deskView, deskW, a.deskLieH())
		checked := 0
		// Along the line, held at each place long enough for the slide to
		// be where the singing is.
		for s := 20; s <= 80; s += 2 {
			a.pl.Hold(time.Duration(s) * time.Second)
			tt.Advance(2 * time.Second)
			tt.Frame()
			tt.Frame()
			room, sl := a.deskSlider.room, a.deskSlider
			if room.W <= 0 || sl.off < 1 || sl.off > sl.run-1 {
				continue // at an end, where that edge does not fade
			}
			checked++
			img := tt.Image()
			for _, x := range []int{int(room.X) + 1, int(room.X+room.W) - 2} {
				for y := int(room.Y); y < int(room.Y+room.H); y++ {
					if c := img.RGBAAt(x, y); c.A > most {
						t.Fatalf("%s at %ds: solid at the room's edge, x %d y %d: %v", style, s, x, y, c)
					}
				}
			}
		}
		if checked < 10 {
			t.Errorf("%s: the line slid between its ends at only %d places", style, checked)
		}
	}
}

// Faded, a color is never wholly clear, and shown whole it is as it was:
// its alpha was multiplied in twice, and the line sliding was dimmer than
// the same line still.
func TestDeskFaded(t *testing.T) {
	for _, c := range []ui.Color{white, white.Alpha(0.62), ui.RGBA(0, 0, 0, 0.82)} {
		if got := deskFaded(c, 1); got != c {
			t.Errorf("%v shown whole is %v", c, got)
		}
		for _, k := range []float32{0, 0.0005, 0.01} {
			if got := deskFaded(c, k); got.A == 0 || got.A > 3 {
				t.Errorf("%v faded to %v has alpha %d", c, k, got.A)
			}
		}
	}
	if got := deskFaded(ui.Transparent, 1); got.A != 0 {
		t.Errorf("clear became %v", got)
	}
}

// A long line that has slid leaves, as the next comes, from where it was,
// not from its start cut short with an ellipsis (#357).
func TestDeskSwapKeepsSlide(t *testing.T) {
	text := strings.Repeat("I wake up kind of wired and I wake up kind of cold ", 2)
	a := deskScrollApp(text)
	a.motion = motionFull
	tt := ui.NewTester(a.deskView, deskW, a.deskLieH())
	a.pl.Hold(60 * time.Second)
	tt.Frame()
	tt.Advance(2 * time.Second)
	tt.Frame()
	tt.Frame()
	slid := a.deskSlider.off
	if slid < 50 {
		t.Fatalf("the line has slid only %v", slid)
	}
	a.pl.Hold(100*time.Second + time.Millisecond)
	tt.Frame()
	s := a.desk.swap
	if s.at.IsZero() || s.old.text != text {
		t.Fatalf("not swapping from the long line: %q at %v", s.old.text, s.at)
	}
	if s.oldOff != slid {
		t.Errorf("the line before leaves slid %v, not %v as it was", s.oldOff, slid)
	}
	tt.Advance(40 * time.Millisecond)
	tt.Frame()
}
