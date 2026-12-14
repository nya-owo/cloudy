package app

import (
	"context"
	"errors"
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/lyrics"
	"netease-music-mygo/internal/netease"
	"netease-music-mygo/internal/player"
	"netease-music-mygo/internal/together"
)

// Recent sessions are newest first, then online friends, then everyone else, preserving ties.
func TestTogetherFriendOrder(t *testing.T) {
	old := togetherMutualFollows
	defer func() { togetherMutualFollows = old }()
	togetherMutualFollows = func() ([]netease.TogetherFriend, error) {
		return []netease.TogetherFriend{
			{UserID: 1, LastTime: 999},
			{UserID: 2, Online: true},
			{UserID: 3, LastListen: true, LastTime: 100},
			{UserID: 4, LastListen: true},
			{UserID: 5, LastListen: true, LastTime: 200},
			{UserID: 6, LastListen: true, LastTime: 100, Online: true},
			{UserID: 7, Online: true},
		}, nil
	}
	friends := fetchTogetherFriends(10, []netease.TogetherFriend{{UserID: 11}})
	var order []int64
	for _, f := range friends {
		order = append(order, f.UserID)
	}
	if want := []int64{5, 3, 6, 2, 7, 1, 4}; !slices.Equal(order, want) {
		t.Fatalf("friend order = %v, want %v", order, want)
	}
}

type togetherContactsBackend struct {
	privateMessageBackend
	contacts []netease.PrivateConversation
}

func (b togetherContactsBackend) Conversations(context.Context, int) (netease.PrivateConversationPage, error) {
	return netease.PrivateConversationPage{Items: b.contacts}, nil
}

// An empty or failed mutual-follows request falls back to recent contacts without official accounts.
func TestTogetherFriendFallback(t *testing.T) {
	oldFriends, oldMessages := togetherMutualFollows, newPrivateMessageBackend
	defer func() { togetherMutualFollows, newPrivateMessageBackend = oldFriends, oldMessages }()
	contacts := []netease.PrivateConversation{
		{User: netease.MessageUser{UserID: 9003, Nickname: "通知"}},
		{User: netease.MessageUser{UserID: 12001, Nickname: "阿梨", AvatarURL: "avatar"}},
		{User: netease.MessageUser{UserID: 12002, Nickname: "鲸落不语"}},
	}
	want := []netease.TogetherFriend{{UserID: 12001, Nickname: "阿梨", AvatarURL: "avatar"}, {UserID: 12002, Nickname: "鲸落不语"}}
	for _, tc := range []struct {
		name   string
		err    error
		cached []netease.TogetherFriend
	}{
		{"empty", nil, nil},
		{"error", errors.New("request failed"), friendsOf(contacts)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			togetherMutualFollows = func() ([]netease.TogetherFriend, error) { return nil, tc.err }
			newPrivateMessageBackend = func(id int64) privateMessageBackend {
				if len(tc.cached) > 0 || id != 10 {
					t.Fatalf("unexpected contact request for %d", id)
				}
				return togetherContactsBackend{contacts: contacts}
			}
			if got := fetchTogetherFriends(10, tc.cached); !slices.Equal(got, want) {
				t.Fatalf("fallback = %+v, want %+v", got, want)
			}
		})
	}
}

// The last session is dated in local calendar days even around midnight and DST changes.
func TestTogetherLastListenDate(t *testing.T) {
	loc, err := time.LoadLocation("America/Los_Angeles")
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, time.March, 9, 0, 10, 0, 0, loc)
	for _, tc := range []struct {
		last time.Time
		want string
	}{
		{now.Add(-5 * time.Minute), "今天一起听"},
		{now.Add(-15 * time.Minute), "昨天一起听"},
		{time.Date(2026, time.March, 7, 23, 55, 0, 0, loc), "2 天前一起听"},
	} {
		if got := togetherLastListen(tc.last.UnixMilli(), now); got != tc.want {
			t.Errorf("last listen %v = %q, want %q", tc.last, got, tc.want)
		}
	}
}

// A long list can be scrolled to the last friend while keeping the link action in the same place.
func TestTogetherFriendListScrolls(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.UIZoom = 1.25
	a.together.open = true
	a.together.song = &netease.Track{Name: "かたわれ時"}
	a.together.clip = "https://st.music.163.com/listen-together/share/?roomId=a&inviterId=2"
	for i := range 12 {
		a.together.friends = append(a.together.friends, netease.TogetherFriend{UserID: int64(i + 12001), Nickname: fmt.Sprintf("好友 %d", i+1)})
	}
	tt := ui.NewTester(a.view, 880, 580)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	settle(tt)
	list, ok := tt.Find("邀请好友列表")
	if !ok {
		t.Fatal("friend list has no viewport")
	}
	link, ok := tt.Find("复制邀请链接")
	if !ok || link.Y < list.Y+list.H || link.Y+link.H > 580 {
		t.Fatalf("link action is outside the panel below the list: link %+v, list %+v", link, list)
	}
	if paste, ok := tt.Find("粘贴链接加入…"); !ok || paste.Y+paste.H > 580 {
		t.Fatalf("paste link action is outside the window: %+v", paste)
	}
	tt.Scroll(list.X+list.W/2, list.Y+list.H/2, 0, 2000)
	settle(tt)
	if last, ok := tt.Find("好友 12"); !ok || last.Y < list.Y || last.Y+last.H > list.Y+list.H {
		t.Fatalf("last friend is outside the list after scrolling: friend %+v, list %+v", last, list)
	}
	if after, ok := tt.Find("复制邀请链接"); !ok || after != link {
		t.Fatalf("scroll moved the link action: %+v → %+v", link, after)
	}
	if err := tt.Click("粘贴链接加入…"); err != nil || !a.together.pasting {
		t.Fatalf("could not open the paste field after scrolling: %v", err)
	}

	// At maximum zoom it is the panel itself that scrolls to the link actions.
	a.together.pasting = false
	a.settings.UIZoom = maxUIZoom
	settle(tt)
	panel, ok := tt.Find("一起听面板")
	if !ok || panel.Y < 0 || panel.Y+panel.H > 580 {
		t.Fatalf("panel is outside the window: %+v", panel)
	}
	tt.Scroll(panel.X+8, panel.Y+panel.H/2, 0, 1000)
	settle(tt)
	if err := tt.Click("粘贴链接加入…"); err != nil || !a.together.pasting {
		t.Fatalf("could not scroll the zoomed panel to the paste action: %v", err)
	}
}

// togetherTestApp is an app in a room of two, me with account 1 or 2 (the
// creator is 1), playing song 1 of three at 10 s, the room told as much.
func togetherTestApp(me int64) *app {
	a := newTestApp()
	a.profile = &netease.Profile{UserID: me, Nickname: "我"}
	a.pl.Cue([]netease.Track{{ID: 1, Name: "一"}, {ID: 2, Name: "二"}, {ID: 3, Name: "三"}})
	a.pl.Hold(10 * time.Second)
	t := &a.together
	t.in, t.sent = true, make(chan togetherReport, 16)
	t.room = together.Room{ID: "r", Creator: 1, Connected: true,
		Members: []netease.TogetherUser{{UserID: 1, Nickname: "阿梨"}, {UserID: 2, Nickname: "阿梨"}}}
	l := a.togetherLocal()
	t.told = togetherTold{song: l.Song, playing: l.Playing, pos: l.Position, at: time.Now(), list: localKey(l)}
	t.toldTrack = a.pl.Current()
	t.them = t.told
	a.pl.Changed = a.togetherNoteLocal
	return a
}

// reports takes what was sent to the room.
func reports(a *app) []togetherReport {
	var out []togetherReport
	for {
		select {
		case r := <-a.together.sent:
			out = append(out, r)
		default:
			return out
		}
	}
}

// The room hears what the listener does here, once, and nothing while
// nothing changed: the player says it changed far more often than that.
func TestTogetherTellsTheRoomOnlyWhatChanged(t *testing.T) {
	a, loads := togetherLoadingApp(t)
	a.togetherNoteLocal()
	if got := reports(a); len(got) != 0 {
		t.Fatalf("nothing changed, and the room was told %d times", len(got))
	}

	a.pl.Hold(80 * time.Second) // a seek
	a.togetherNoteLocal()
	a.togetherNoteLocal()
	got := reports(a)
	if len(got) != 1 || !got[0].seek || got[0].l.Position != 80*time.Second {
		t.Fatalf("a seek told %+v, want once, as a seek to 80 s", got)
	}

	a.pl.Jump(1)
	a.pl.Hold(0)
	a.togetherNoteLocal()
	loads.settle(t, a, 1)
	if got := reports(a); len(got) != 1 || got[0].l.Song != 2 {
		t.Fatalf("another song told %+v, want song 2 once", got)
	}
}

// When a song ends by itself, the member who is not the leader does not
// tell the room to go on: the leader does, and both would skip a song.
func TestTogetherOnlyTheLeaderMovesOn(t *testing.T) {
	for _, me := range []int64{1, 2} {
		a := togetherTestApp(me)
		a.together.natural = true
		a.pl.Cue([]netease.Track{{ID: 2, Name: "二"}, {ID: 3, Name: "三"}, {ID: 1, Name: "一"}})
		a.pl.Hold(0)
		a.togetherNoteLocal()
		got := reports(a)
		if leader := me == 1; leader != (len(got) == 1) {
			t.Fatalf("account %d (leader %v) told the room %d times", me, leader, len(got))
		}
		if a.together.told.song != 2 {
			t.Fatalf("account %d: the room taken to play %d, want 2", me, a.together.told.song)
		}
	}
}

// What the other member does is done here, said, and not told back.
func TestTogetherFollowsTheOther(t *testing.T) {
	a, loads := togetherLoadingApp(t)
	a.togetherPlay(&together.Follow{Command: true, Song: 1, Playing: false, Position: 30 * time.Second}, nil, false)
	if a.pl.Playing() || a.pl.Position() != 30*time.Second {
		t.Fatalf("playing %v at %v, want paused at 30 s", a.pl.Playing(), a.pl.Position())
	}
	if !strings.Contains(a.toast, "阿梨 暂停了") {
		t.Fatalf("said %q, want who paused", a.toast)
	}
	a.togetherNoteLocal()
	if got := reports(a); len(got) != 0 {
		t.Fatalf("what the room asked for was told back: %+v", got)
	}

	// The first state of a room is taken quietly.
	a.toast = ""
	a.togetherPlay(&together.Follow{Command: true, Song: 3, Playing: true}, nil, true)
	loads.settle(t, a, 1)
	if a.pl.Current().ID != 3 || a.toast != "" {
		t.Fatalf("playing %d, said %q; want 3, nothing said", a.pl.Current().ID, a.toast)
	}
	if got := reports(a); len(got) != 0 {
		t.Fatalf("opening the first room song sent %+v", got)
	}
}

// Changing the room's list and song together used to hide the song change behind Share.
func TestTogetherFollowsListAndSong(t *testing.T) {
	a, loads := togetherLoadingApp(t)
	tracks := loads.tracks
	a.togetherPlay(&together.Follow{Queue: []int64{2, 3}, Command: true, Song: 2, Position: time.Second, Mode: netease.TogetherOrderLoop},
		map[int64]netease.Track{2: tracks[1], 3: tracks[2]}, false)
	loads.settle(t, a, 1)
	if got := playsNow(a); got != 2 || a.pl.Queue()[0].ID != 2 {
		t.Fatalf("playing %d from %v, want song 2 and the new list", got, a.pl.Queue())
	}
	if !strings.Contains(a.toast, "阿梨 切到了《二》") || a.together.songs != 1 {
		t.Fatalf("said %q and counted %d songs, want one announced song", a.toast, a.together.songs)
	}
	if got := reports(a); len(got) != 0 {
		t.Fatalf("the room's list or song was told back: %+v", got)
	}

	a.togetherPlay(&together.Follow{Queue: []int64{3, 2}, Mode: netease.TogetherOrderLoop},
		map[int64]netease.Track{2: tracks[1], 3: tracks[2]}, false)
	if got := reports(a); len(got) != 0 || playsNow(a) != 2 || a.together.songs != 1 {
		t.Fatalf("reordering the list sent %+v, selected %d and counted %d songs", got, playsNow(a), a.together.songs)
	}
}

// A song missing from the local queue used to be counted and recorded as played.
func TestTogetherDoesNotClaimMissingSong(t *testing.T) {
	a := togetherTestApp(1)
	a.togetherPlay(&together.Follow{Command: true, Song: 99, Position: time.Minute}, nil, false)
	if playsNow(a) != 1 || a.together.told.song != 1 || a.together.told.pos != 10*time.Second || !a.together.told.playing {
		t.Fatalf("playing %d, baseline %+v, want song 1 still playing at 10 s", playsNow(a), a.together.told)
	}
	if a.together.them.song != 99 || a.together.songs != 0 || a.toast != "" {
		t.Fatalf("other member on %d, counted %d, said %q, want no local song change", a.together.them.song, a.together.songs, a.toast)
	}
	a.togetherNoteLocal()
	if got := reports(a); len(got) != 0 {
		t.Fatalf("the missed command was told back: %+v", got)
	}
}

// Opening the room's song can land at a different position when the audio is shorter than the room's copy.
func TestTogetherDoesNotEchoAnOpenedSong(t *testing.T) {
	a, loads := togetherLoadingApp(t)
	requested := 10 * time.Minute
	a.togetherPlay(&together.Follow{Command: true, Song: 2, Position: requested}, nil, false)
	loads.settle(t, a, 1)
	if a.pl.Err() != "" || a.pl.Position() >= requested {
		t.Fatalf("opened at %v with error %q, want a successful open short of %v", a.pl.Position(), a.pl.Err(), requested)
	}
	if got := reports(a); len(got) != 0 {
		t.Fatalf("opening the room's song sent %+v", got)
	}
	if a.together.told.pos != a.pl.Position() || a.together.them.pos != requested {
		t.Fatalf("local position %v, other member %v, want %v and %v", a.together.told.pos, a.together.them.pos, a.pl.Position(), requested)
	}
}

// An unplayable room song used to report its local fallback as a cut to the next song.
func TestTogetherDoesNotReportAnUnplayableSkip(t *testing.T) {
	a, loads := togetherLoadingApp(t)
	tracks := loads.tracks
	tracks[1].LocalPath = filepath.Join(t.TempDir(), "song.unsupported")
	if err := os.WriteFile(tracks[1].LocalPath, nil, 0600); err != nil {
		t.Fatal(err)
	}
	a.pl.Cue(tracks)
	a.togetherPlay(&together.Follow{Command: true, Song: 2}, nil, false)
	loads.settle(t, a, 2)
	if got := playsNow(a); got != 3 {
		t.Fatalf("playing %d, want local fallback song 3", got)
	}
	if got := reports(a); len(got) != 0 || a.together.them.song != 2 {
		t.Fatalf("fallback sent %+v, other member on %d, want no report and song 2", got, a.together.them.song)
	}
	if got := a.togetherForPoll(); got.Song != 2 {
		t.Fatalf("heartbeat would report song %d, want the room's song 2", got.Song)
	}

	a.pl.Next()
	loads.settle(t, a, 1)
	if got := reports(a); len(got) != 1 || got[0].l.Song != 1 {
		t.Fatalf("manual Next sent %+v, want one report of song 1", got)
	}
}

type togetherTestLoads struct {
	tracks []netease.Track
	posted chan func()
	lyrics chan struct{}
}

func togetherLoadingApp(t *testing.T) (*app, togetherTestLoads) {
	loads := togetherTestLoads{
		tracks: []netease.Track{{ID: 1, Name: "一"}, {ID: 2, Name: "二"}, {ID: 3, Name: "三"}},
		posted: make(chan func(), 16),
		lyrics: make(chan struct{}, 16),
	}
	old := player.OwnLyrics
	player.OwnLyrics = func(netease.Track) []lyrics.Line {
		loads.lyrics <- struct{}{}
		return []lyrics.Line{{Text: "歌词"}}
	}
	t.Cleanup(func() { player.OwnLyrics = old })
	a := togetherTestApp(1)
	a.pl = player.New(func(fn func()) { loads.posted <- fn })
	for i := range loads.tracks {
		loads.tracks[i].LocalPath = "../player/testdata/seek.mp3"
	}
	a.pl.Cue(loads.tracks)
	a.pl.Hold(10 * time.Second)
	a.together.toldTrack = a.pl.Current()
	a.pl.Changed = a.togetherNoteLocal
	t.Cleanup(a.pl.Clear)
	return a, loads
}

// settle runs the player's posts and waits for lyrics requests too, so the
// network stub can be restored even if an earlier load was skipped.
func (l togetherTestLoads) settle(t *testing.T, a *app, requests int) {
	t.Helper()
	deadline := time.After(5 * time.Second)
	for a.pl.Loading() || requests > 0 {
		select {
		case fn := <-l.posted:
			fn()
		case <-l.lyrics:
			requests--
		case <-deadline:
			t.Fatal("player did not finish opening the song")
		}
	}
}

// 一起听… heads a song's menu, 下一首播放 under it (the user,
// 2026-12-03), and names the other member in a room.
func TestTogetherInTheSongMenu(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	tr := netease.Track{ID: 5, Name: "五"}
	groups := a.songActions(&tr, 0)
	if groups[0][0].label != "一起听…" || groups[0][0].icon != iconTogether {
		t.Fatalf("first row %q, want 一起听…", groups[0][0].label)
	}
	if groups[0][1].label != "下一首播放" {
		t.Fatalf("second row %q, want 下一首播放", groups[0][1].label)
	}
	b := togetherTestApp(1)
	if act := b.togetherAction(tr); act.label != "一起听" || act.note != "阿梨" {
		t.Fatalf("in a room the row says %q %q, want 一起听 and who", act.label, act.note)
	}
}

// Only NetEase's songs go to a room: not a file of the listener's own, nor
// a podcast's episode.
func TestShareable(t *testing.T) {
	for _, c := range []struct {
		tr   netease.Track
		want bool
	}{
		{netease.Track{ID: 7}, true},
		{netease.Track{ID: 7, LocalPath: `C:\a.flac`}, true},
		{netease.Track{ID: -3, LocalPath: `C:\b.flac`}, false},
		{netease.Track{ID: 8, ProgramID: 9}, false},
	} {
		if got := shareable(&c.tr); got != c.want {
			t.Errorf("shareable(%+v) = %v, want %v", c.tr, got, c.want)
		}
	}
	if shareable(nil) {
		t.Error("nothing is shareable")
	}
}

func TestTogetherLength(t *testing.T) {
	for d, want := range map[time.Duration]string{
		30 * time.Second: "不到 1 分钟",
		23 * time.Minute: "23 分钟",
		time.Hour:        "1 小时",
		72 * time.Minute: "1 小时 12 分钟",
	} {
		if got := togetherLength(d); got != want {
			t.Errorf("togetherLength(%v) = %q, want %q", d, got, want)
		}
	}
}

// A drop arrives where it goes without passing it, and a step a few points
// long, as playing moves it, is taken at once.
func TestDropFollowArrivesWithoutOvershoot(t *testing.T) {
	for _, k := range []float32{dropThemStiffness, dropMeStiffness} {
		x, v := float32(0), float32(0)
		for range 120 {
			x, v = dropFollow(x, v, 200, k, 1.0/120)
			if x > 200.001 {
				t.Fatalf("stiffness %v: went past to %v", k, x)
			}
		}
		if x != 200 {
			t.Fatalf("stiffness %v: at %v after a second, want 200", k, x)
		}
	}
	if x, v := dropFollow(50, 0, 51.5, dropMeStiffness, 1.0/60); x != 51.5 || v != 0 {
		t.Fatalf("a small step glided: %v, %v", x, v)
	}
}

// With NM_FRAMES set, saves the panel of 一起听 in each of its states, the
// bar and Now Playing in a room, light and dark.
func TestTogetherFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip()
	}
	save := func(tt *ui.Tester, name string) {
		f, _ := os.Create(filepath.Join(dir, name+".png"))
		png.Encode(f, tt.Image())
		f.Close()
	}
	for _, dark := range []bool{false, true} {
		theme := "light"
		if dark {
			theme = "dark"
		}
		for _, state := range []string{"start", "wait", "room"} {
			a := togetherTestApp(1)
			a.settings = defaultSettings()
			a.pl.Cue([]netease.Track{{ID: 1, Name: "かたわれ時", Artists: []netease.Artist{{Name: "RADWIMPS"}}, Duration: 168000},
				{ID: 2, Name: "Citrus Love", Duration: 251000}, {ID: -3, Name: "睡前录音", LocalPath: `C:\a.m4a`, Duration: 60000}})
			a.pl.Hold(41 * time.Second)
			tg := &a.together
			tg.s = together.New(nil, 1, time.Now)
			now := time.Now()
			tg.friends = []netease.TogetherFriend{
				{UserID: 11, Nickname: "阿梨", Online: true, LastListen: true, LastTime: now.UnixMilli()},
				{UserID: 12, Nickname: "鲸落不语", LastListen: true, LastTime: now.AddDate(0, 0, -1).UnixMilli()},
				{UserID: 13, Nickname: "路灯下的唱片", LastListen: true, LastTime: now.AddDate(0, 0, -4).UnixMilli()},
				{UserID: 14, Nickname: "一个放不下的超长昵称，看看邀请按钮还有没有位置", Online: true},
				{UserID: 15, Nickname: "山茶"},
			}
			tg.invited = map[int64]bool{12: true}
			tg.since, tg.songs = now.Add(-18*time.Minute), 7
			switch state {
			case "start":
				tg.in, tg.room = false, together.Room{}
				tg.clip = "https://st.music.163.com/listen-together/share/?roomId=a&inviterId=2"
			case "wait":
				tg.room.Connected = false
				tg.room.Members = tg.room.Members[:1]
			}
			tg.open = true
			tt := ui.NewTester(a.view, 1100, 720)
			tt.SetDark(dark)
			tt.Frame()
			tt.Advance(time.Second)
			tt.Frame()
			save(tt, "together-"+state+"-"+theme)
			if state != "room" {
				continue
			}
			tg.open = false
			tg.them = togetherTold{song: 1, playing: true, pos: 112 * time.Second, at: time.Now()}
			tt.Advance(time.Second)
			tt.Frame()
			save(tt, "together-bar-"+theme)
			a.nowPlaying = true
			tt.Advance(2 * time.Second)
			tt.Frame()
			save(tt, "together-np-apart-"+theme)
			tg.them = togetherTold{song: 1, playing: true, pos: a.pl.Position() + 400*time.Millisecond, at: time.Now()}
			tt.Advance(time.Second)
			tt.Frame()
			save(tt, "together-np-met-"+theme)
			a.npPane = paneQueue
			tt.Advance(time.Second)
			tt.Frame()
			save(tt, "together-np-queue-"+theme)
		}
	}
}

// A room command whose song is not known here still brings the room's list:
// the song playing goes on in it, and nothing is told back.
func TestTogetherTakesTheListWithoutItsSong(t *testing.T) {
	a, loads := togetherLoadingApp(t)
	tracks := loads.tracks
	a.togetherPlay(&together.Follow{Queue: []int64{3, 1}, Command: true, Song: 99, Position: time.Minute, Mode: netease.TogetherOrderLoop},
		map[int64]netease.Track{1: tracks[0], 3: tracks[2]}, false)
	q := a.pl.Queue()
	if len(q) != 2 || q[0].ID != 3 || q[1].ID != 1 {
		t.Fatalf("queue %v, want the room's list 3, 1", q)
	}
	if playsNow(a) != 1 || a.pl.Loading() {
		t.Fatalf("playing %d (loading %v), want song 1 going on", playsNow(a), a.pl.Loading())
	}
	if a.together.them.song != 99 || a.together.songs != 0 || a.toast != "" {
		t.Fatalf("other member on %d, counted %d, said %q, want 99, 0 and nothing", a.together.them.song, a.together.songs, a.toast)
	}
	a.togetherNoteLocal()
	if got := reports(a); len(got) != 0 {
		t.Fatalf("the room's list was told back: %+v", got)
	}
}
