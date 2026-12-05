package app

import (
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/lyrics"
	"netease-music-mygo/internal/netease"
)

// npLaidOut opens Now Playing in a view w wide and h high, a song with
// lyrics playing, and gives where its cover and its first line of lyrics
// came out.
func npLaidOut(t *testing.T, w, h int) (a *app, cover, line ui.Rect) {
	t.Helper()
	a = newTestApp()
	a.settings = defaultSettings()
	a.pl.Cue([]netease.Track{{ID: 1, Name: "Copines", Duration: 200000, Artists: []netease.Artist{{Name: "Aya Nakamura"}}, Album: netease.Album{Name: "NAKAMURA"}}})
	var lines []lyrics.Line
	for i := 0; i < 20; i++ {
		lines = append(lines, lyrics.Line{At: time.Duration(i) * 4 * time.Second, Text: fmt.Sprintf("第 %d 句歌词", i)})
	}
	a.pl.SetLyrics(lines)
	a.nowPlaying = true
	old := npCursor
	npCursor = func() mygo.Point { return mygo.Point{X: 10, Y: 10} }
	t.Cleanup(func() { npCursor = old })
	tt := ui.NewTester(a.view, w, h)
	tt.Move(float32(w)/2, float32(h)/2)
	for i := 0; i < 30; i++ {
		tt.Advance(32 * time.Millisecond)
		tt.Frame()
	}
	line, ok := tt.Find("第 0 句歌词")
	if !ok {
		t.Fatalf("%dx%d: no lyrics", w, h)
	}
	return a, a.npSpot.cover, line
}

// On a screen turned on its side the lyrics started level with the cover,
// beside it, in the middle of the window's height: its top half stayed
// empty (#74). Tall, they go under the cover, the width of the view.
func TestNowPlayingTallPutsLyricsUnderCover(t *testing.T) {
	for _, sz := range [][2]int{{912, 1368}, {1597, 2557}} {
		w, h := sz[0], sz[1]
		_, cover, line := npLaidOut(t, w, h)
		if cover.H <= 0 {
			t.Fatalf("%dx%d: no cover", w, h)
		}
		if line.Y < cover.Y+cover.H {
			t.Errorf("%dx%d: lyrics start at %.0f, beside the cover (%.0f to %.0f), not under it", w, h, line.Y, cover.Y, cover.Y+cover.H)
		}
		if line.X > cover.X+cover.W {
			t.Errorf("%dx%d: lyrics at x %.0f, right of the cover's %.0f: not the view's width", w, h, line.X, cover.X+cover.W)
		}
		// The cover at the top, under the tabs, not centered on the height.
		if cover.Y > float32(h)*0.15 {
			t.Errorf("%dx%d: cover at %.0f, not at the top", w, h, cover.Y)
		}
	}
}

// Wide, the lyrics stay beside the cover.
func TestNowPlayingWideKeepsLyricsBesideCover(t *testing.T) {
	_, cover, line := npLaidOut(t, 1180, 780)
	if line.X < cover.X+cover.W {
		t.Errorf("lyrics at x %.0f, not right of the cover's %.0f", line.X, cover.X+cover.W)
	}
}

// A window resized about the threshold does not go between the two layouts
// at every step.
func TestNowPlayingTallHolds(t *testing.T) {
	a := newTestApp()
	steps := []struct {
		w, h float32
		tall bool
	}{
		{1000, 1000, false},
		{1000, 1150, false}, // under npPortraitEnter
		{1000, 1250, true},
		{1000, 1150, true}, // over npPortraitLeave: stays
		{1000, 1050, false},
	}
	for _, s := range steps {
		if got := a.npPortraitView(s.w, s.h); got != s.tall {
			t.Fatalf("%vx%v: tall %v, want %v", s.w, s.h, got, s.tall)
		}
	}
}
