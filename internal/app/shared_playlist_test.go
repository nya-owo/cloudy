package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

func sharedEditTestApp() *app {
	a := editTestApp()
	shared := netease.Playlist{
		ID:          30,
		Name:        "冬日共享",
		Subscribed:  true,
		SpecialType: 300,
		Creator: struct {
			UserID   int64  `json:"userId"`
			Nickname string `json:"nickname"`
		}{UserID: 99, Nickname: "好友"},
		SharedUsers: []struct {
			UserID int64 `json:"userId"`
		}{{UserID: 1}},
	}
	otherShared := netease.Playlist{
		ID:          31,
		Name:        "别人的共享歌单",
		Subscribed:  true,
		SpecialType: 300,
		Creator: struct {
			UserID   int64  `json:"userId"`
			Nickname string `json:"nickname"`
		}{UserID: 99, Nickname: "好友"},
		SharedUsers: []struct {
			UserID int64 `json:"userId"`
		}{{UserID: 88}},
	}
	a.saved = append(a.saved, shared, otherShared)
	sharedDetail := shared
	sharedDetail.Tracks = []netease.Track{
		{ID: 101, Name: "白昼", Artists: []netease.Artist{{Name: "歌手甲"}}, Duration: 200000},
		{ID: 102, Name: "长夜", Artists: []netease.Artist{{Name: "歌手乙"}}, Duration: 200000},
	}
	a.playlists[30] = &sharedDetail
	otherDetail := otherShared
	otherDetail.Tracks = []netease.Track{
		{ID: 201, Name: "路过", Artists: []netease.Artist{{Name: "歌手丙"}}, Duration: 200000},
	}
	a.playlists[31] = &otherDetail
	return a
}

// Songs can be added to a collaborative playlist the listener is in
// sharedUsers of, while public collaborative playlists they only saved stay
// out of the menu.
func TestAddSongToSharedPlaylist(t *testing.T) {
	type add struct{ pid, song int64 }
	calls := make(chan add, 1)
	addToPlaylist = func(pid int64, songs ...int64) error { calls <- add{pid, songs[0]}; return nil }
	defer func() { addToPlaylist = netease.AddToPlaylist }()

	a := sharedEditTestApp()
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if err := tt.RightClick("宝船"); err != nil {
		t.Fatal(err)
	}
	if err := chooseItem(tt, "添加到歌单"); err != nil {
		t.Fatalf("%v; the view shows %q", err, tt.Texts())
	}
	if len(a.menu.sub.sub) != 3 {
		t.Fatalf("got %d menu groups, want 3 (new, own, shared)", len(a.menu.sub.sub))
	}
	offered := map[string]func(){}
	for _, group := range a.menu.sub.sub {
		for _, act := range group {
			offered[act.label] = act.do
		}
	}
	if offered["别人的共享歌单"] != nil {
		t.Error("offered a saved collaborative playlist the listener is not a collaborator on")
	}
	if offered["冬日共享"] == nil {
		t.Fatalf("missing collaborative playlist in menu: %v", offered)
	}
	offered["冬日共享"]()
	tt.Frame()
	select {
	case got := <-calls:
		if got != (add{30, 2}) {
			t.Errorf("added %+v, want song 2 to shared playlist 30", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("adding to shared playlist did not call addToPlaylist")
	}
}

// Batch adding songs lists collaborative playlists alongside own playlists and
// skips non-collaborator saved ones.
func TestBatchAddToSharedPlaylist(t *testing.T) {
	calls := make(chan int64, 1)
	addToPlaylist = func(pid int64, songs ...int64) error { calls <- pid; return nil }
	defer func() { addToPlaylist = netease.AddToPlaylist }()

	a := sharedEditTestApp()
	groups := a.playlistAddGroups(0, menuAction{label: "新建歌单…", icon: iconPlus}, func(id int64) {
		a.addAllTo(id, a.playlists[10].Tracks)
	})
	offered := map[string]func(){}
	for _, g := range groups {
		for _, act := range g {
			offered[act.label] = act.do
		}
	}
	if offered["别人的共享歌单"] != nil {
		t.Error("batch add offered a non-collaborator saved shared playlist")
	}
	if offered["冬日共享"] == nil {
		t.Fatal("batch add missing collaborative playlist")
	}
	offered["冬日共享"]()
	select {
	case pid := <-calls:
		if pid != 30 {
			t.Errorf("batch added to %d, want 30", pid)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("batch add did not call addToPlaylist")
	}
}

// Inside a collaborative playlist, songs can be removed and the playlist itself
// is left out of its own add-to-playlist submenu; a non-collaborator saved
// collaborative playlist offers no remove action.
func TestRemoveSongFromSharedPlaylist(t *testing.T) {
	type rm struct{ pid, song int64 }
	calls := make(chan rm, 1)
	removeFromPlaylist = func(pid int64, songs ...int64) error { calls <- rm{pid, songs[0]}; return nil }
	defer func() { removeFromPlaylist = netease.RemoveFromPlaylist }()

	a := sharedEditTestApp()
	a.route = route{page: pagePlaylist, id: 30}
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if err := tt.RightClick("长夜"); err != nil {
		t.Fatal(err)
	}
	acts := a.playlistActions(&a.playlists[30].Tracks[1], 30)
	for _, g := range acts[0].sub {
		for _, act := range g {
			if act.label == "冬日共享" {
				t.Error("offered to add song to the shared playlist it is already in")
			}
		}
	}
	if err := chooseItem(tt, "从歌单中移除"); err != nil {
		t.Fatalf("%v; the view shows %q", err, tt.Texts())
	}
	tt.Frame()
	select {
	case got := <-calls:
		if got != (rm{30, 102}) {
			t.Errorf("removed %+v, want song 102 from playlist 30", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("removing from shared playlist did not call removeFromPlaylist")
	}

	// Non-collaborator saved shared playlist must not offer removal.
	for _, act := range a.playlistActions(&a.playlists[31].Tracks[0], 31) {
		if act.label == "从歌单中移除" {
			t.Error("offered removal on a non-collaborator saved playlist")
		}
	}
}

// A collaborative playlist's menus offer renaming but neither reordering (which
// NetEase rejects with 401) nor deleting the creator's playlist.
func TestSharedPlaylistMenus(t *testing.T) {
	a := sharedEditTestApp()
	hasLabel := func(groups [][]menuAction, label string) bool {
		for _, g := range groups {
			for _, act := range g {
				if act.label == label {
					return true
				}
			}
		}
		return false
	}

	details := a.playlistDetailsMenu(a.playlists[30])
	if !hasLabel(details, "批量操作") || !hasLabel(details, "重命名…") || !hasLabel(details, "分享") {
		t.Fatalf("collaborative details menu missing expected actions: %+v", details)
	}
	if hasLabel(details, "调整顺序") {
		t.Error("collaborative details menu must not offer reordering")
	}
	if hasLabel(details, "删除歌单…") {
		t.Error("collaborative details menu must not offer deleting the creator's playlist")
	}

	savedMenu := a.savedPlaylistMenu(&a.saved[1])
	if !hasLabel(savedMenu, "重命名…") || !hasLabel(savedMenu, "取消收藏") {
		t.Fatalf("collaborative sidebar menu missing expected actions: %+v", savedMenu)
	}

	otherMenu := a.savedPlaylistMenu(&a.saved[2])
	if hasLabel(otherMenu, "重命名…") {
		t.Error("non-collaborator saved playlist menu must not offer rename")
	}
}

// Renaming a collaborative playlist from the sidebar updates both the saved
// list and the open page, and sends the new name to NetEase.
func TestRenameSharedPlaylist(t *testing.T) {
	type rename struct {
		id   int64
		name string
	}
	calls := make(chan rename, 1)
	renamePlaylist = func(id int64, name string) error {
		calls <- rename{id, name}
		return nil
	}
	defer func() { renamePlaylist = netease.RenamePlaylist }()

	a := sharedEditTestApp()
	a.route = route{page: pageHome}
	a.homeLoading = true
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	if err := tt.RightClick("冬日共享"); err != nil {
		t.Fatal(err)
	}
	if err := chooseItem(tt, "重命名…"); err != nil {
		t.Fatalf("%v; the menu shows %q", err, tt.Texts())
	}
	tt.Advance(300 * time.Millisecond)
	tt.Frame()
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Type("冬日精选")
	if err := tt.Click("保存"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	select {
	case got := <-calls:
		if got != (rename{30, "冬日精选"}) {
			t.Fatalf("renamed %+v, want playlist 30 to 冬日精选", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("renaming shared playlist did not call renamePlaylist")
	}
	if a.saved[1].Name != "冬日精选" || a.playlists[30].Name != "冬日精选" {
		t.Fatalf("names after rename: saved=%q page=%q", a.saved[1].Name, a.playlists[30].Name)
	}
	// Restoring the old name updates both copies.
	a.setPlaylistName(30, "冬日共享")
	if a.saved[1].Name != "冬日共享" || a.playlists[30].Name != "冬日共享" {
		t.Fatalf("names after restore: saved=%q page=%q", a.saved[1].Name, a.playlists[30].Name)
	}
}
