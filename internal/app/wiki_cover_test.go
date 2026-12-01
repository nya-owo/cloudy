package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
	"netease-music-mygo/internal/netease"
)

// The wiki's song and playlist cards keep the one cover they asked for as
// the pane changes width, dragging the window or as Now Playing calms: a
// size of their own for each width had each card load its cover anew,
// blank meanwhile, so the covers flickered (#201).
func TestWikiCardsKeepTheirCoverAcrossWidths(t *testing.T) {
	a := newTestApp()
	song := netease.WikiSong{ID: 1, Name: "相似", Artist: "某人", CoverURL: "http://127.0.0.1:9/song.jpg"}
	list := netease.WikiPlaylist{ID: 2, Name: "歌单", CoverURL: "http://127.0.0.1:9/list.jpg"}
	width := float32(120)
	tt := ui.NewTester(func(c *ui.Context) {
		a.pal = paletteFor(c.Theme())
		ui.Row(c).Children(func() {
			a.wikiSong(c.Key("song"), song, false, width)
			a.wikiPlaylist(c.Key("list"), list, width)
		})
	}, 640, 400)
	for ; width <= 260; width += 7 {
		tt.Frame()
	}
	asked := map[string]bool{}
	for key := range a.art.busy {
		asked[key] = true
	}
	for key := range a.art.art {
		asked[key] = true
	}
	if len(asked) != 2 {
		t.Fatalf("asked for %d covers across widths, want one each for the song and the playlist: %v", len(asked), asked)
	}
}
