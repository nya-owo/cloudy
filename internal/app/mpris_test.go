package app

import (
	"slices"
	"testing"

	"netease-music-mygo/internal/netease"
)

// MPRIS lists the listener's public playlists once each and leaves out private ones.
func TestMPRISPlaylistsUsePublicLibrary(t *testing.T) {
	a := newTestApp()
	a.mine = []netease.Playlist{
		{ID: 1, Name: "我喜欢的音乐"},
		{ID: 2, Name: "私人歌单", Privacy: 10},
	}
	a.saved = []netease.Playlist{
		{ID: 1, Name: "duplicate"},
		{ID: 3, Name: "收藏歌单"},
	}

	got := a.mprisPlaylists()
	ids := make([]string, len(got))
	names := make([]string, len(got))
	for i, playlist := range got {
		ids[i], names[i] = playlist.ID, playlist.Name
	}
	if !slices.Equal(ids, []string{"/org/cloudy/playlist/p1", "/org/cloudy/playlist/p3"}) {
		t.Fatalf("playlist IDs %v", ids)
	}
	if !slices.Equal(names, []string{"我喜欢的音乐", "收藏歌单"}) {
		t.Fatalf("playlist names %v", names)
	}
}

// MPRIS keeps a playlist active while a selected track stays in its queue.
func TestMPRISQueueMatchesPlaylist(t *testing.T) {
	playlist := []netease.Track{{ID: 1}, {ID: 2, ProgramID: 3}}
	if !mprisQueueMatches([]netease.Track{{ID: 1}, {ID: 2, ProgramID: 3}}, playlist) {
		t.Fatal("an unchanged queue did not match its playlist")
	}
	if mprisQueueMatches([]netease.Track{{ID: 1}, {ID: 3}}, playlist) {
		t.Fatal("a changed queue still matched its playlist")
	}
}
