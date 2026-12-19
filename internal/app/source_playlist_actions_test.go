package app

import (
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/nya-owo/cloudy/internal/music"
)

// The bar and Now Playing must add a plugin song to the listener's playlist at that plugin.
func TestActiveSourcePlaylistButtons(t *testing.T) {
	type edit struct {
		list  music.Ref
		songs []music.Ref
	}
	calls := make(chan edit, 2)
	old := addToPlaylist
	defer func() { addToPlaylist = old }()
	addToPlaylist = func(list music.Ref, songs []music.Ref) error {
		calls <- edit{list, songs}
		return nil
	}
	for _, full := range []bool{false, true} {
		a, src, tr := libraryDemoApp(t)
		a.pl.Cue([]music.Track{tr})
		a.nowPlaying = full
		a.mineCollapsed = true
		tt := ui.NewTester(a.view, 1260, 800)
		tt.SetPreferences(ui.Preferences{ReduceMotion: true})
		settle(tt)
		if err := tt.Click("添加到歌单"); err != nil {
			t.Fatalf("Now Playing %t: %v", full, err)
		}
		settle(tt)
		if !a.menu.open || a.login.open {
			t.Fatalf("Now Playing %t did not open the signed-in listener's playlists", full)
		}
		if err := tt.Click("自建"); err != nil {
			t.Fatal(err)
		}
		got := wait(t, calls, "add song")
		if got.list != (music.Ref{Source: src.ID, ID: "own"}) || len(got.songs) != 1 || got.songs[0] != tr.Ref() {
			t.Fatalf("wrong playlist edit: %+v", got)
		}
	}
}

// A default list accepts songs but must survive even a stale rename or delete dialog.
func TestSourceManagedPlaylist(t *testing.T) {
	a, src, tr := libraryDemoApp(t)
	src.caps = append(src.caps, "renamePlaylist", "deletePlaylist")
	ref := music.Ref{Source: src.ID, ID: "own"}
	own := a.editable(ref)
	a.startRename(own)
	a.confirmDelete(own)
	if !a.naming.open || !a.deleting.open {
		t.Fatal("an ordinary list should allow both actions")
	}
	own.Managed = true
	old := own.Name
	a.naming.name = "edited"
	a.submitName()
	a.deleteChosen()
	if list := a.editable(ref); list == nil || list.Name != old || len(a.playlistActions(&tr, ref)) != 2 {
		t.Fatal("a protected list should keep its name and still allow song edits")
	}
	a.startRename(own)
	a.confirmDelete(own)
	if a.naming.open || a.deleting.open {
		t.Fatal("protected list opened an unavailable action")
	}
}

// Dragging the second copy of a recording moves its own row and leaves the first copy alone.
func TestSourcePlaylistDuplicateDrag(t *testing.T) {
	a, src, song := libraryDemoApp(t)
	src.ext.Library = demoLibrary{s: src.demoSource}
	ref := music.Ref{Source: src.ID, ID: "own"}
	a.route = route{page: pagePlaylist, ref: ref}
	a.motion = motionOff
	list := &music.Playlist{ID: ref.ID, Mine: true, Name: "歌单", Tracks: []music.Track{song, song, song, song}}
	a.playlists[ref] = list
	for i, name := range []string{"第一条", "第二条", "第三条", "第四条"} {
		list.Tracks[i].Name, list.Tracks[i].EntryID = name, name
	}
	if a.orderable(list.Tracks) != nil {
		t.Fatal("a source must opt into moving a complete playlist")
	}
	list.Reorderable = true
	sent := make(chan orderMove, 1)
	real := movePlaylistSongs
	defer func() { movePlaylistSongs = real }()
	movePlaylistSongs = func(target music.Ref, ids []string, before string) ([]string, error) {
		if target != ref {
			t.Errorf("move reached %v", target)
		}
		sent <- orderMove{ids, before}
		return []string{"第一条", "第三条", "第二条", "第四条"}, nil
	}
	a.startBatch(ref)
	a.clickBatch(list.Tracks, 1, 0)
	if chosen := a.chosenOf(list.Tracks); len(chosen) != 1 || chosen[0].EntryID != "第二条" || chosen[0].Key() != song.Key() {
		t.Fatal("selection changed the playback identity or selected another copy")
	}
	tt := ui.NewTester(a.view, 1200, 900)
	tt.Frame()
	dragSong(t, tt, "第二条", "第三条")
	if list.Tracks[1].EntryID != "第三条" || list.Tracks[2].EntryID != "第二条" || list.Tracks[2].Key() != song.Key() {
		t.Fatal("the wrong occurrence moved")
	}
	move := wait(t, sent, "move playlist occurrence")
	if len(move.songs) != 1 || move.songs[0] != "第二条" || move.before != "第四条" {
		t.Fatalf("unexpected move %+v", move)
	}
}

// A plugin episode's audio ID used to reach the song menu, even when an unrelated song had that ID.
func TestActiveSourceEpisodeMenu(t *testing.T) {
	a, src, tr := libraryDemoApp(t)
	ref := music.Ref{Source: src.ID, ID: "show"}
	tr.EpisodeID, tr.ShowID = "episode", ref.ID
	a.podcasts[ref] = &podcastData{show: &music.Show{ID: ref.ID}, page: paged{loaded: true}}
	if a.canAddToPlaylist(&tr) || len(a.playlistActions(&tr, music.Ref{})) != 0 {
		t.Fatal("episode could edit song playlists")
	}
	for _, group := range a.songActions(&tr, music.Ref{}) {
		for _, item := range group {
			if item.icon == iconPodcast {
				item.do()
			}
		}
	}
	if a.route.page != pagePodcast || a.route.ref != ref {
		t.Fatalf("wrong podcast route: %+v", a.route)
	}
	tr.EpisodeID, tr.ShowID = "", ""
	tr.Source = accountSource
	if a.canAddToPlaylist(&tr) {
		t.Fatal("a song left in the queue could be added at another source")
	}
}
