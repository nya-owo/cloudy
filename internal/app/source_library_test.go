package app

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/nya-owo/cloudy/internal/music"
)

type sourceThreadDemo struct {
	music.Threads
	asked chan string
}

func (d sourceThreadDemo) Comments(_ context.Context, thread string, offset, limit int) (*music.CommentPage, error) {
	d.asked <- thread
	return &music.CommentPage{ReadOnly: true}, nil
}

func (d sourceThreadDemo) Delete(_ context.Context, thread, id string) error {
	d.asked <- thread + "/" + id
	return nil
}

// A comment can only be deleted from the active listener's own thread after confirming.
func TestActiveSourceDeleteComment(t *testing.T) {
	first, second := accountPair(t)
	first.caps = append(first.caps, "album", "comments", "deleteComment")
	d := sourceThreadDemo{asked: make(chan string, 3)}
	first.ext.Threads = d
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.ActiveSource = first.ID
	a.otherProfile = &music.Account{ID: "me"}
	ref := music.Ref{Source: first.ID, ID: "album"}
	a.albums[ref] = &albumData{album: &music.AlbumPage{Album: music.Album{ID: ref.ID, Name: "唱片", Thread: "album:1"}}}
	a.route = route{page: pageAlbum, ref: ref}
	own := music.Comment{ID: "9", AuthorID: "me", Text: "我的一条评论"}
	other := music.Comment{ID: "8", AuthorID: "someone", Text: "其他评论"}
	a.more.social = pageSocial{out: true, at: a.route, gen: a.accountGen,
		cs: commentState{source: first.ID, thread: "album:1", loaded: true, total: 2,
			latest: []music.Comment{own, other}, hot: []music.Comment{own}}}
	cs := &a.more.social.cs
	a.removeComment(cs, other.ID)
	cs.readOnly = true
	a.removeComment(cs, own.ID)
	cs.readOnly, cs.source = false, second.ID
	a.removeComment(cs, own.ID)
	cs.source = first.ID
	if cs.total != 2 || len(d.asked) != 0 {
		t.Fatal("accepted a foreign or read-only deletion")
	}
	tt := ui.NewTester(a.view, 1400, 830)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	settle(tt)
	if err := tt.Click("删除评论"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if cs.total != 2 || len(d.asked) > 0 {
		t.Fatal("deleted on the first click")
	}
	if err := tt.Click("确认删除评论"); err != nil {
		t.Fatal(err)
	}
	if got := wait(t, d.asked, "delete"); got != "album:1/9" || cs.total != 1 || cs.find("9") != nil || cs.find("8") == nil {
		t.Fatalf("removed the wrong comment: %q, %+v", got, cs.latest)
	}
}

// An album and playlist with the same ID must use their own supplied comment threads.
func TestActiveSourcePageComments(t *testing.T) {
	first, _ := accountPair(t)
	first.caps = append(first.caps, "album", "comments", "postComment", "likeComment")
	d := sourceThreadDemo{asked: make(chan string, 4)}
	first.ext.Threads = d
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.ActiveSource = first.ID
	a.otherProfile = &music.Account{ID: "listener"}
	ref := music.Ref{Source: first.ID, ID: "same"}
	a.albums[ref] = &albumData{album: &music.AlbumPage{Album: music.Album{ID: ref.ID, Name: "记录", Thread: "album:873"}}}
	a.playlists[ref] = &music.Playlist{ID: ref.ID, Name: "播放列表", Thread: "list:135"}
	a.route = route{page: pageAlbum, ref: ref}
	tt := ui.NewTester(a.view, 1400, 830)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	for _, item := range []struct {
		r      route
		thread string
	}{
		{route{page: pageAlbum, ref: ref}, "album:873"},
		{route{page: pagePlaylist, ref: ref}, "list:135"},
	} {
		a.route = item.r
		settle(tt)
		if err := tt.Click("评论"); err != nil {
			t.Fatalf("thread %q on page %v: %v", a.pageThread(), a.route.page, err)
		}
		if got := wait(t, d.asked, "thread"); got != item.thread {
			t.Fatalf("opened %q", got)
		}
		cs := &a.more.social.cs
		if !cs.readOnly || cs.source != first.ID || !a.pageCommentsOut() {
			t.Fatal("expected the source's read-only drawer")
		}
		cs.latest = []music.Comment{{ID: "1"}}
		cs.draft.text = "text"
		a.toggleCommentLike(cs, "1")
		a.sendComment(cs)
		if cs.draft.sending || cs.latest[0].Liked {
			t.Fatal("a read-only drawer accepted a write")
		}
		a.togglePageComments()
	}
	a.playlists[ref].Thread = ""
	if a.pageThread() != "" {
		t.Fatal("guessed a thread for a playlist without comments")
	}
	if thread := songThread(&music.Track{Source: first.ID, ID: "song"}); thread != "song" {
		t.Fatal("old queue entries lost song comments")
	}
}

type libraryDemo struct {
	*demoSource
	loop bool
}

func (s *libraryDemo) Liked(_ context.Context, offset int) (*music.Page, error) {
	if offset == 0 || s.loop {
		return &music.Page{Tracks: []music.Track{{ID: "song", Source: accountSource}}, More: true}, nil
	}
	return &music.Page{Tracks: []music.Track{{ID: "second"}}}, nil
}

func (s *libraryDemo) Comments(_ context.Context, id string, offset int) (*music.CommentPage, error) {
	if id != "song" || offset != 25 {
		return nil, errors.New("wrong song")
	}
	return &music.CommentPage{Total: 55, Hot: []music.Comment{{ID: "best"}}}, nil
}

func libraryDemoApp(t *testing.T) (*app, *libraryDemo, music.Track) {
	t.Helper()
	demo := &libraryDemo{demoSource: newDemoSource("music2", "search", "lyrics", "playlist", "playlists", "like", "liked", "comments", "createPlaylist", "addToPlaylist", "removeFromPlaylist", "savePlaylist")}
	demo.ext = music.Ext{}
	withSources(t, newDemoSource(accountSource, "search"), demo)
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	a.settings.ActiveSource = demo.ID
	a.otherProfile = &music.Account{ID: "42"}
	a.sourceListsAnswered(demo.ID, a.accountGen, []music.Playlist{
		{ID: "fixed", Name: "喜欢", Fixed: true, TrackCount: 2},
		{ID: "own", Name: "自建", Mine: true},
		{ID: "saved", Name: "收藏", Saved: true},
	}, nil)
	return a, demo, music.Track{Source: demo.ID, ID: "song", Name: "一"}
}

func TestSourceLibraryRefreshWaitsForHearts(t *testing.T) {
	a, src, tr := libraryDemoApp(t)
	a.librarySync.busy, a.librarySync.cancel = true, func() {}
	a.sourceListsAnswered(src.ID, a.accountGen, nil, nil)
	if !a.librarySync.busy || a.librarySync.cancel == nil {
		t.Fatal("sidebar finished an ongoing likes refresh")
	}
	likes := map[music.Ref]bool{tr.Ref(): true}
	a.sourceLikesAnswered(src.ID, a.accountGen-1, a.likeRevision, likes)
	if !a.librarySync.busy || a.liked[tr.Ref()] {
		t.Fatal("previous account changed the current refresh")
	}
	a.sourceLikesAnswered(src.ID, a.accountGen, a.likeRevision-1, likes)
	if a.librarySync.busy || a.librarySync.cancel != nil || a.liked[tr.Ref()] {
		t.Fatal("refresh overwrote a newer edit or did not finish")
	}
}

func TestSourceLibraryHearts(t *testing.T) {
	a, src, tr := libraryDemoApp(t)
	likes, ok := readSourceLikes(context.Background(), src)
	if !ok || !likes[tr.Ref()] || len(likes) != 2 || likes[accountRef(tr.ID)] {
		t.Fatal("mismatched liked track identities")
	}
	src.loop = true
	if _, ok = readSourceLikes(context.Background(), src); ok {
		t.Fatal("repeated page accepted")
	}
	a.liked = likes
	liked := music.Ref{Source: src.ID, ID: "fixed"}
	a.playlists[liked] = &music.Playlist{ID: liked.ID, Tracks: []music.Track{tr}, TrackCount: 2}
	if !a.isLiked(&tr) || !a.isLikedPlaylist(liked) {
		t.Fatal("missing heart")
	}
	e := a.newLikeEdit(&tr)
	a.applyLike(e, false)
	if a.isLiked(&tr) || len(a.playlists[liked].Tracks) != 0 || a.librarySync.made[0].TrackCount != 1 {
		t.Fatal("unlike did not update the playlist")
	}
	a.applyLike(e, true)
	if !a.isLiked(&tr) || len(a.playlists[liked].Tracks) != 1 || a.librarySync.made[0].TrackCount != 2 {
		t.Fatal("failed edit did not roll back")
	}
	a.settings.ActiveSource = accountSource
	a.toggleLike(&tr)
	if len(a.likeEdits) > 0 || len(a.mine) > 0 {
		t.Fatal("operation crossed account boundary")
	}
}

func TestSourceLibraryMenus(t *testing.T) {
	a, src, tr := libraryDemoApp(t)
	ref := music.Ref{Source: src.ID, ID: "own"}
	a.playlists[ref] = &music.Playlist{ID: ref.ID}
	if a.editable(ref) == nil || a.editable(accountRef(ref.ID)) != nil || a.savable(ref, a.playlists[ref]) {
		t.Fatal("incorrect ownership")
	}
	if acts := a.playlistActions(&tr, ref); len(acts) != 2 {
		t.Fatal("expected add and remove")
	}
	a.startRename(a.editable(ref))
	if a.naming.rename != ref {
		t.Fatal("lost playlist source")
	}
	a.setPlaylistName(ref, "new")
	if a.librarySync.made[1].Name != "new" || a.playlists[ref].Name != "new" {
		t.Fatal("rename not reflected")
	}
	if !commentable(&tr) || songThread(&tr) != tr.ID {
		t.Fatal("basic comments not enabled")
	}
	cm, err := threadComments(src.ID, tr.ID, 25, 30)
	if err != nil || cm.Total != 55 || len(cm.Hot) != 1 {
		t.Fatal("comment request did not use the correct source")
	}
	labels := map[string]bool{}
	for _, group := range a.songActions(&tr, ref) {
		for _, item := range group {
			labels[item.label] = true
		}
	}
	for _, label := range []string{"使用本地歌词文件", "下载歌词", "查看评论", "添加到歌单", "从歌单中移除"} {
		if !labels[label] {
			t.Errorf("missing %s", label)
		}
	}
	other := tr
	other.Source = accountSource
	if ownLyricsKey(tr) == ownLyricsKey(other) || len(a.playlistActions(&other, ref)) != 0 {
		t.Fatal("shared lyrics or playlists between providers")
	}
}
