package app

import (
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/music"
)

// The count over the comments' drawer holds the last song's while the
// next one's loads, for it to roll from one to the other, and goes once
// the next song turns out to have none.
func TestCommentCountHoldsWhileLoading(t *testing.T) {
	a, tt, _ := coverApp(t)
	a.npComments = true
	a.comments = commentState{track: neteaseKey(2), loaded: true, total: 128}
	a.redraw()
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	a.pl.Next()
	a.comments = commentState{track: neteaseKey(3), loading: true}
	a.redraw()
	tt.Frame()
	if _, ok := tt.Find("评论 128"); !ok {
		t.Fatal("the count went as the next song's loads")
	}
	a.comments.loading, a.comments.loaded, a.comments.total = false, true, 96
	a.redraw()
	tt.Frame()
	if _, ok := tt.Find("评论 96"); !ok {
		t.Error("the count did not change once loaded")
	}
	a.pl.Next()
	a.comments = commentState{track: neteaseKey(1), loaded: true}
	a.redraw()
	tt.Advance(time.Second)
	tt.Frame()
	if _, ok := tt.Find("评论"); !ok {
		t.Error("a song without comments shows a count")
	}
}

// An episode's own thread opens over its description or its queue.
func TestEpisodeComments(t *testing.T) {
	asked := make(chan string, 4)
	threadComments = func(_, thread string, offset, limit int) (*music.CommentPage, error) {
		asked <- thread
		return &music.CommentPage{}, nil
	}
	defer func() { threadComments = realThreadComments }()
	a := newTestApp()
	a.settings = defaultSettings()
	a.pl.Cue([]music.Track{fixtureTrack(13, music.Track{Name: "第一期", Duration: 600000, EpisodeID: "3", ShowID: "5"})})
	a.pl.SetLyrics(nil)
	a.nowPlaying = true
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Advance(time.Second)
	tt.Frame()
	if thread := wait(t, asked, "the comments"); thread != "A_DJ_1_3" {
		t.Fatalf("asked for the comments of %s", thread)
	}
	if a.npPane != paneProgram {
		t.Fatalf("opened on pane %d", a.npPane)
	}
	if err := tt.Click("评论"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	tt.Frame()
	if !a.npComments || a.npPane != paneProgram {
		t.Fatalf("comments out %v, on pane %d", a.npComments, a.npPane)
	}
	for i, name := range []string{"待播清单", "评论", "评论"} {
		if err := tt.Click(name); err != nil {
			t.Fatal(err)
		}
		settle(tt)
		if a.npPane != paneQueue || a.npComments != (i == 1) {
			t.Errorf("after %s: comments out %v, on pane %d", name, a.npComments, a.npPane)
		}
	}
}

// 赞 on a comment likes it at once, counting the listener in where it is
// hot and where it is latest, and asks NetEase to; again, it unlikes it.
func TestLikeComment(t *testing.T) {
	type call struct {
		thread string
		id     string
		like   bool
	}
	calls := make(chan call, 4)
	likeComment = func(_, thread, id string, like bool) error { calls <- call{thread, id, like}; return nil }
	defer func() { likeComment = realLikeComment }()
	a, tt, _ := coverApp(t)
	a.profile = &music.Account{ID: "1"}
	cm := music.Comment{ID: "9", Text: "好听", Likes: 41}
	a.comments = commentState{track: neteaseKey(2), source: music.NetEase, thread: "R_SO_4_2", loaded: true, total: 1, hot: []music.Comment{cm}, latest: []music.Comment{cm}}
	a.npComments = true
	a.redraw()
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	if err := tt.Click("赞"); err != nil {
		t.Fatal(err)
	}
	if c := wait(t, calls, "the like"); c != (call{"R_SO_4_2", "9", true}) {
		t.Errorf("asked NetEase for %+v", c)
	}
	for _, cm := range []music.Comment{a.comments.hot[0], a.comments.latest[0]} {
		if !cm.Liked || cm.Likes != 42 {
			t.Fatalf("liked %v by %d", cm.Liked, cm.Likes)
		}
	}
	tt.Frame()
	if err := tt.Click("取消赞"); err != nil {
		t.Fatal(err)
	}
	if c := wait(t, calls, "the unlike"); c.like {
		t.Error("liked again")
	}
	for _, cm := range []music.Comment{a.comments.hot[0], a.comments.latest[0]} {
		if cm.Liked || cm.Likes != 41 {
			t.Errorf("unliked: liked %v by %d", cm.Liked, cm.Likes)
		}
	}
}

// Opening comments used to force the lyrics pane, discarding the current
// view. Every pane should let the listener read and dismiss them in place.
func TestCommentDrawerKeepsPane(t *testing.T) {
	a, tt := wallApp(t, 8, 0)
	a.settings.NpCalm = false
	a.more.wiki = wikiState{track: a.pl.Current().Ref(), wiki: &music.SongWiki{}}
	tt.MoveTo(ui.Point{X: 120, Y: 60})
	for _, tab := range a.npTabs() {
		t.Run(tab.label, func(t *testing.T) {
			if err := tt.Click(tab.label); err != nil {
				t.Fatal(err)
			}
			settle(tt)
			stage := a.settings.LyricsStage
			if err := tt.Click("评论"); err != nil {
				t.Fatal(err)
			}
			settle(tt)
			if !a.npComments || a.npPane != tab.pane || a.settings.LyricsStage != stage {
				t.Fatalf("opened on pane %d with comments %v, stage %v", a.npPane, a.npComments, a.settings.LyricsStage)
			}
			if err := tt.Click("收起评论"); err != nil {
				t.Fatal(err)
			}
			settle(tt)
			if a.npComments || a.npPane != tab.pane {
				t.Fatalf("closed on pane %d with comments %v", a.npPane, a.npComments)
			}
		})
	}
}

// Escape dismisses the comments over a search before clearing the search.
func TestCommentDrawerKeepsWallSearch(t *testing.T) {
	a, tt := wallApp(t, 30, 0)
	tt.Key(ui.Cmd, ui.KeyF)
	tt.Frame()
	tt.Type("歌01")
	settle(tt)
	if err := tt.Click("评论"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if !a.npComments {
		t.Fatal("comments did not open during a search")
	}
	tt.Key(0, ui.KeyEscape)
	settle(tt)
	if a.npComments || !a.wallState.find.open || a.wallState.find.query != "歌01" {
		t.Fatalf("comments %v, search %v, query %q", a.npComments, a.wallState.find.open, a.wallState.find.query)
	}
}

// Escape closes comments before leaving Now Playing. Going to another
// tab also puts them away, without changing the queue while reading.
func TestCommentDrawerKeepsQueuePosition(t *testing.T) {
	a, tt := wallApp(t, 60, 0)
	a.settings.NpCalm = false
	tt.MoveTo(ui.Point{X: 120, Y: 60})
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		settle(tt)
	}
	click("待播清单")
	tt.Scroll(find(t, tt, "歌004").Center(), 0, 500)
	settle(tt)
	before := find(t, tt, "歌012")
	click("评论")
	tt.Key(0, ui.KeyEscape)
	settle(tt)
	if !a.nowPlaying || a.npPane != paneQueue || a.npComments {
		t.Fatalf("Escape: player %v, pane %d, comments %v", a.nowPlaying, a.npPane, a.npComments)
	}
	if after := find(t, tt, "歌012"); before != after {
		t.Fatalf("the queue moved from %v to %v", before, after)
	}
	click("评论")
	click("歌词")
	if a.npPane != paneLyrics || a.npComments {
		t.Fatalf("changed to pane %d, comments %v", a.npPane, a.npComments)
	}
}

// The drawer shows the best comments, or, chosen, the latest; a thread
// with no best ones shows the latest without a choice, and a comment
// written shows among the latest.
func TestCommentsBestOrLatest(t *testing.T) {
	a, tt, _ := coverApp(t)
	best := music.Comment{ID: "8", Text: "精彩的一条"}
	best.Author = "甲"
	late := music.Comment{ID: "9", Text: "刚写的一条"}
	late.Author = "乙"
	a.comments = commentState{track: neteaseKey(2), source: music.NetEase, thread: "R_SO_4_2", loaded: true, total: 2,
		hot: []music.Comment{best}, latest: []music.Comment{late}}
	a.npComments = true
	a.redraw()
	tt.Advance(time.Second)
	tt.Frame()
	if _, ok := tt.Find("精彩的一条"); !ok {
		t.Fatal("the best do not show first")
	}
	if _, ok := tt.Find("刚写的一条"); ok {
		t.Error("the latest show among the best")
	}
	if err := tt.Click("最新"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	tt.Frame()
	if _, ok := tt.Find("刚写的一条"); !ok {
		t.Fatal("最新 does not show the latest")
	}
	if _, ok := tt.Find("精彩的一条"); ok {
		t.Error("the best show among the latest")
	}

	none := commentState{loaded: true, latest: []music.Comment{late}}
	if !none.showsNewest() || none.choosable() {
		t.Error("a thread without best comments offers a choice")
	}
}

// A comment's words select by dragging (#488); a right click on them opens
// the menu that copies what is selected, or the whole comment.
func TestCommentSelectCopy(t *testing.T) {
	var copied string
	old := copyText
	copyText = func(s string) error { copied = s; return nil }
	defer func() { copyText = old }()
	a, tt, _ := coverApp(t)
	cm := music.Comment{ID: "9", Text: "这首歌陪我走过了整个夏天", Likes: 41}
	cm.Author = "听歌的人"
	a.comments = commentState{track: neteaseKey(2), source: music.NetEase, thread: "R_SO_4_2", loaded: true, total: 1, hot: []music.Comment{cm}, latest: []music.Comment{cm}}
	a.npComments = true
	a.redraw()
	tt.Frame()
	tt.Advance(time.Second)
	tt.Frame()
	r, ok := tt.Find(cm.Text)
	if !ok {
		t.Fatal("no comment")
	}
	y := r.Y + r.H/2
	tt.Press(ui.Point{X: r.X + 2, Y: y}, 0)
	for i := 1; i <= 6; i++ {
		tt.Advance(16 * time.Millisecond)
		tt.MoveTo(ui.Point{X: r.X + 2 + (r.W*0.4)*float32(i)/6, Y: y})
	}
	tt.Release(ui.Point{X: r.X + 2 + r.W*0.4, Y: y})
	tt.Frame()
	tt.RightClickAt(ui.Point{X: r.X + r.W*0.2, Y: y})
	tt.Frame()
	items := strings.Join(tt.Menu(), " ")
	if !strings.Contains(items, "复制评论") {
		t.Fatalf("the menu on the words: %q", items)
	}
	if err := tt.ChooseMenuItem("复制评论"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if copied != cm.Text {
		t.Fatalf("copied %q", copied)
	}
	// The selection is still the words dragged over, not the row's.
	if a.comments.hot[0].Liked {
		t.Fatal("dragging over the words liked the comment")
	}
}
