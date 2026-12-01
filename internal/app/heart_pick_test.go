package app

import (
	"testing"

	"netease-music-mygo/internal/netease"
)

// A song picked from the liked songs while heart mode plays goes on with
// heart mode, from that song; one picked from another list ends it (#235).
func TestHeartModeGoesOnFromALikedSongPicked(t *testing.T) {
	liked := []netease.Track{{ID: 11, Name: "喜欢一"}, {ID: 12, Name: "喜欢二"}, {ID: 13, Name: "喜欢三"}}
	other := []netease.Track{{ID: 21, Name: "别的歌"}, {ID: 22, Name: "别的歌二"}}
	for _, c := range []struct {
		name   string
		list   int64
		tracks []netease.Track
		heart  bool
	}{
		{"liked songs", 10, liked, true},
		{"another playlist", 20, other, false},
	} {
		a := newTestApp()
		a.settings = defaultSettings()
		a.mine = []netease.Playlist{{ID: 10, Name: "我喜欢的音乐", SpecialType: 5}, {ID: 20, Name: "别的歌单"}}
		a.pl.Cue([]netease.Track{{ID: 1, Name: "心动一"}, {ID: 2, Name: "心动二"}})
		a.pl.AttachRadio(heartRadio, func(func([]netease.Track)) {})
		a.route = route{page: pagePlaylist, id: c.list}
		a.playPicked(c.tracks, 1)
		cur := a.pl.Current()
		if cur == nil || cur.ID != c.tracks[1].ID {
			t.Fatalf("%s: playing %v, want %s", c.name, cur, c.tracks[1].Name)
		}
		if on := a.pl.Radio() == heartRadio; on != c.heart {
			t.Errorf("%s: heart mode on %v, want %v (radio %q)", c.name, on, c.heart, a.pl.Radio())
		}
		if c.heart && len(a.pl.Queue()) != 1 {
			t.Errorf("%s: queue %d songs, want the song picked, for heart mode to go on from", c.name, len(a.pl.Queue()))
		}
	}
}
