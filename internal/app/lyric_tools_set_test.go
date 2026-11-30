package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/lyrics"
	"netease-music-mygo/internal/netease"
)

// A song without words keeps the way to the lyrics' settings, where its hot
// comments and the desktop lyrics are set; it lost the whole bar (#111).
// Lyrics without times have no use for times, timed ones for all.
func TestLyricToolsFollowTheLyrics(t *testing.T) {
	timed := []lyrics.Line{{At: time.Second, End: 3 * time.Second, Text: "一", Timed: true}, {At: 3 * time.Second, End: 5 * time.Second, Text: "二", Timed: true}}
	for _, tc := range []struct {
		name  string
		lines []lyrics.Line
		want  lyricToolSet
	}{
		{"none", nil, lyricToolsSettings},
		{"pure music", lyrics.FromText("[00:01.00]纯音乐，请欣赏"), lyricToolsSettings},
		{"plain", lyrics.FromText("一\n二"), lyricToolsPlain},
		{"timed", timed, lyricToolsAll},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := newTestApp()
			a.settings = defaultSettings()
			tr := netease.Track{ID: 1, Name: "曲", Duration: 180000}
			a.pl.Cue([]netease.Track{tr})
			a.pl.SetLyrics(tc.lines)
			var got lyricToolSet
			tt := ui.NewTester(func(c *ui.Context) { got = a.lyricsPane(c, &tr, 600) }, 600, 600)
			settle(tt)
			if got != tc.want {
				t.Fatalf("tools %v, want %v", got, tc.want)
			}
		})
	}
}

// With the settings alone, the bar holds the way there and nothing else.
func TestLyricToolsSettingsAlone(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.npPointer = true
	for _, tc := range []struct {
		set        lyricToolSet
		size, time bool
	}{{lyricToolsSettings, false, false}, {lyricToolsPlain, true, false}, {lyricToolsAll, true, true}} {
		tt := ui.NewTester(func(c *ui.Context) {
			a.lyricTools(c, 1, ui.Rect{X: 20, Y: 60, W: 430, H: 32}, tc.set)
		}, 470, 160)
		tt.Frame()
		if _, ok := tt.Find("更多歌词设置"); !ok {
			t.Errorf("set %v: no way to the lyrics' settings", tc.set)
		}
		if _, ok := tt.Find("歌词字号增大"); ok != tc.size {
			t.Errorf("set %v: size shown %v", tc.set, ok)
		}
		if _, ok := tt.Find("歌词提前 0.1 秒"); ok != tc.time {
			t.Errorf("set %v: times shown %v", tc.set, ok)
		}
		if _, ok := tt.Find("原文下方显示意译"); ok != tc.time {
			t.Errorf("set %v: under shown %v", tc.set, ok)
		}
	}
}
