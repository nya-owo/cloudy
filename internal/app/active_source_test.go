package app

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/nya-owo/cloudy/internal/music"
	"github.com/nya-owo/cloudy/internal/player"
	"github.com/nya-owo/cloudy/internal/plugin"
)

type accountDemo struct {
	*demoSource
	events chan string
	shown  chan music.SignInPrompt
}

type membershipDemo struct {
	music.Membership
	called chan string
	id     string
}

func (m membershipDemo) Memberships(context.Context) ([]music.MemberPlan, error) {
	m.called <- m.id
	return []music.MemberPlan{{Name: m.id}}, nil
}

// Each login asks only its own provider for a plan and clears any previous badge.
func TestActiveSourceMembership(t *testing.T) {
	first, second := accountPair(t)
	ch := make(chan string, 4)
	first.ext.Membership = membershipDemo{called: ch, id: first.ID}
	second.ext.Membership = membershipDemo{called: ch, id: second.ID}
	a := newTestApp()
	a.settings = defaultSettings()
	for _, id := range []string{first.ID, second.ID} {
		a.switchSource(id)
		a.vip = []music.MemberPlan{{Name: "other account"}}
		a.vipKnown = true
		a.signedIn(&music.Account{ID: "same"})
		if got := wait(t, ch, "account plan"); got != id || a.vipKnown || len(a.vip) != 0 {
			t.Fatalf("membership %q after login at %q: %v", got, id, a.vip)
		}
	}
}

func (s *accountDemo) SignIn(ctx context.Context, show func(music.SignInPrompt)) (*music.Account, error) {
	p := music.SignInPrompt{QR: "https://example.org/test", Text: "使用手机扫码"}
	show(p)
	s.shown <- p
	s.events <- s.ID + ":start"
	<-ctx.Done()
	s.events <- s.ID + ":cancel"
	return nil, ctx.Err()
}

func (s *accountDemo) SignOut(context.Context) error {
	s.events <- s.ID + ":logout"
	return nil
}

func (s *accountDemo) Home(context.Context) (*plugin.Browse, error) {
	return &plugin.Browse{Sections: []plugin.Section{{Title: "歌单", Playlists: []music.Playlist{{ID: "same", Name: s.ID + " songs"}}}}}, nil
}

func accountPair(t *testing.T) (*accountDemo, *accountDemo) {
	t.Helper()
	events := make(chan string, 5)
	makeOne := func(id string) *accountDemo {
		return &accountDemo{newDemoSource(id, "search", "home", "account", "signIn", "signOut", "playlist", "playlists"), events, make(chan music.SignInPrompt, 2)}
	}
	first, second := makeOne("first"), makeOne("second")
	withSources(t, newDemoSource(accountSource, "search"), first, second)
	return first, second
}

// A profile reply belongs to one sign-in, even after signing into the same ID again.
func TestActiveSourceProfile(t *testing.T) {
	first, _ := accountPair(t)
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.ActiveSource = first.ID
	a.route = route{page: pageHome}
	prof := &music.Account{ID: "12", Name: "小云", ImageURL: "avatar"}
	a.signedIn(prof)
	ref := a.ownRef()
	old := &userData{}
	a.users[ref] = old
	a.signedIn(nil)
	a.signedIn(prof)
	current := &userData{}
	a.users[ref] = current
	user := &music.User{ID: "12", Name: "other", Signature: "在听", Follows: 9, Followers: 0}
	a.sourceProfileAnswered(ref, old, user)
	a.sourceProfileAnswered(ref, current, &music.User{ID: "13", Follows: 1})
	a.sourceProfileAnswered(ref, current, &music.User{ID: "12", Followers: -1})
	if current.user != nil || old.user != nil {
		t.Fatal("accepted a profile for a different login or invalid counts")
	}
	a.sourceProfileAnswered(ref, current, user)
	want := music.User{ID: prof.ID, Name: prof.Name, ImageURL: prof.ImageURL, Signature: "在听", Follows: 9}
	if current.user == nil || *current.user != want {
		t.Fatalf("profile got %+v, want %+v", current.user, want)
	}
}

// A switch drops the last provider's personal pages and account, even for
// the same numeric ID. It keeps global settings and the queue.
func TestActiveSourceAccountIsolation(t *testing.T) {
	first, second := accountPair(t)
	a := newTestApp()
	a.settings = defaultSettings()
	track := music.Track{Source: first.ID, ID: "song", Duration: 120000}
	if !a.pl.Restore(player.Session{Queue: []music.Track{track}, Order: []int{0}, Position: 2300}) {
		t.Fatal("restore")
	}
	a.restored = true
	a.settings.Volume = 0.37
	a.profile = &music.Account{ID: "42", Name: "primary"}
	a.route = route{page: pagePlaylist, ref: accountRef("same")}
	a.playlists[a.route.ref] = &music.Playlist{ID: "same", Name: "private"}
	a.history = []route{{page: pageDaily}}
	a.switchSource(first.ID)
	if a.profile != nil || a.activeProfile() != nil || a.uid() != 0 || len(a.playlists) != 0 || len(a.history) != 0 || a.route.page != pageHome {
		t.Fatal("previous profile or page survived the switch")
	}
	firstUser := &music.Account{ID: "42", Name: "other"}
	a.signedIn(firstUser)
	if a.activeProfile() != firstUser || a.uid() != 0 || a.profile != nil || a.sideAvailable("fm") {
		t.Fatal("foreign account entered the official library")
	}
	a.featured = []music.Playlist{{ID: "same"}}
	a.switchSource(second.ID)
	if cur := a.pl.Current(); cur == nil || cur.Ref() != track.Ref() || a.pl.Position().Milliseconds() != 2300 {
		t.Fatal("interrupted queue")
	}
	if a.activeProfile() != nil || len(a.featured) > 0 || len(first.events) > 0 || a.settings.ActiveSource != second.ID || a.settings.Volume != 0.37 {
		t.Fatal("switch leaked the account, signed it out, or changed shared settings")
	}
	a.signedIn(&music.Account{ID: "42", Name: "second"})
	a.signOut()
	if got := wait(t, first.events, "logout"); got != "second:logout" {
		t.Fatal(got)
	}
}

// The regular account row opens exactly the selected source. Cancelling
// the native login dialog stops that request without logging out another.
func TestActiveSourceLogin(t *testing.T) {
	first, _ := accountPair(t)
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.ActiveSource = first.ID
	tt := ui.NewTester(a.view, 1100, 720)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	settle(tt)
	if err := tt.Click("登录"); err != nil {
		t.Fatal(err)
	}
	if got := wait(t, first.events, "login"); got != "first:start" {
		t.Fatal(got)
	}
	// A windowless tester drops a.post. Apply the emitted prompt on its UI thread.
	p := wait(t, first.shown, "prompt")
	code, err := loginCode(p)
	if err != nil {
		t.Fatal(err)
	}
	a.login.updatePrompt(first.ID, code, p)
	settle(tt)
	if a.login.code == nil || !tt.HasText("扫码登录") || !tt.HasText("使用手机扫码") || tt.HasText("Cookie 登录") {
		t.Fatal("the selected source did not use the native QR dialog")
	}
	a.login.updatePrompt(first.ID, nil, music.SignInPrompt{Scanned: true})
	settle(tt)
	if !tt.HasText("请在手机上确认登录") || a.login.code != code {
		t.Fatal("scan did not advance the same dialog")
	}
	a.login.err = "二维码已过期，请刷新"
	settle(tt)
	if !tt.HasText("刷新二维码") {
		t.Fatal("cannot refresh after scanning an expired code")
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if got := wait(t, first.events, "cancel"); got != "first:cancel" || a.login.open {
		t.Fatal(got)
	}
}

// A plugin login must not open the NetEase cloud or report, or put
// either source's leftover queue into the other account's ledger.
func TestActiveSourceAccountOnlyPages(t *testing.T) {
	native := newDemoSource(accountSource)
	native.ext.Cloud = struct{ music.Cloud }{}
	other := newDemoSource("other", "account", "recent")
	withSources(t, native, other)
	a := newTestApp()
	a.settings.ActiveSource = other.ID
	a.route = route{page: pageHome}
	a.otherProfile = &music.Account{ID: "42"}
	if a.sideAvailable("cloud") || a.deckHas(deckWeek) || !a.sideAvailable("recent") {
		t.Fatal("source mixed account-only pages with Recent")
	}
	for _, req := range []automationRequest{
		{Action: "navigate", Page: "week"},
		{Action: "navigate", Page: "cloud", Source: accountSource},
	} {
		if err := a.automationAction(req); err == nil || a.route.page != pageHome {
			t.Fatalf("inactive account's %s page opened", req.Page)
		}
	}
	now := time.Date(2026, 12, 12, 12, 0, 0, 0, beijing)
	a.keepListened(fixtureTrack(1, music.Track{}), time.Minute, true, false, now)
	if a.listen.loaded {
		t.Fatal("a plugin session wrote to the guest ledger")
	}
	a.settings.ActiveSource = accountSource
	a.otherProfile, a.profile = nil, &music.Account{ID: "42"}
	a.keepListened(music.Track{Source: other.ID, ID: "1"}, time.Minute, true, false, now)
	if a.listen.loaded || !a.sideAvailable("cloud") {
		t.Fatal("switching back mixed a plugin queue into the NetEase account or hid its cloud")
	}
	a.keepListened(fixtureTrack(1, music.Track{}), time.Minute, true, false, now)
	if len(a.listen.plays) != 1 || len(a.report(weekStartOf(now)).songs) != 1 {
		t.Fatal("NetEase's own listening report stopped recording songs")
	}
}

// The home feed is for discoveries. A login must not duplicate personal lists here.
func TestActiveSourceShelves(t *testing.T) {
	first, second := accountPair(t)
	first.own = []music.Playlist{{ID: "private"}}
	guest := fetchPluginHome(first)
	if guest.err != nil || len(guest.featured) != 1 || guest.featured[0].Name != "first songs" {
		t.Fatalf("guest %+v", guest)
	}
	a := newTestApp()
	a.settings.ActiveSource = first.ID
	a.otherProfile = &music.Account{ID: "1"}
	a.featured = guest.featured
	sources.Remove(first.ID)
	// With the official plugin gone too, the remaining plugin takes over.
	sources.Remove(accountSource)
	a.refreshPluginPages(first.ID)
	if a.activeSource() != second.ID || a.activeProfile() != nil || len(a.featured) > 0 {
		t.Fatal("removed source's data survived fallback")
	}
}

// A private playlist is identified by the provider and ID, never its
// displayed title or an ID interpreted as a NetEase number.
func TestActiveSourceSidebar(t *testing.T) {
	first, second := accountPair(t)
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.ActiveSource = first.ID
	a.route = route{page: pageHome}
	a.signedIn(&music.Account{ID: "artist-7", Name: "测试用户"})
	lists := []music.Playlist{
		{ID: "work", Name: "通勤", Mine: true}, {ID: "work", Name: "重复"},
		{ID: "liked", Name: "我喜欢", Mine: true, Fixed: true},
		{ID: "123", Name: "收藏 A", Saved: true}, {ID: "work-2", Name: "通勤", Mine: true},
		{Name: "坏数据"},
	}
	a.sourceListsAnswered(first.ID, a.accountGen, lists, nil)
	a.featured = []music.Playlist{{ID: "public", Name: "公开"}}
	made, saved := a.personalPlaylists()
	if len(made) != 3 || made[0].ID != "liked" || len(saved) != 1 || saved[0].ID != "123" || len(a.mine)+len(a.saved) != 0 {
		t.Fatalf("unexpected sidebar lists %v, %v", made, saved)
	}
	tt := ui.NewTester(a.view, 1150, 940)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	settle(tt)
	for _, label := range []string{"我的歌单", "我喜欢", "通勤", "收藏的歌单", "收藏 A"} {
		r, ok := tt.Find(label)
		if !ok || r.X >= sidebarWidth {
			t.Fatalf("%q missing from sidebar %v", label, r)
		}
	}
	if tt.HasText("新建歌单") || tt.HasText("重复") {
		t.Fatal("unexpected editing affordance or repeated playlist")
	}
	if err := tt.Click("我的歌单"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if tt.HasText("通勤") || !tt.HasText("收藏 A") {
		t.Fatal("group folding lost the other section")
	}
	if err := tt.Click("收藏 A"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if a.route.page != pagePlaylist || a.route.ref != (music.Ref{Source: first.ID, ID: "123"}) {
		t.Fatalf("wrong source %+v", a.route)
	}
	old := a.accountGen
	a.sourceListsAnswered(first.ID, old, nil, errors.New("offline"))
	made, saved = a.personalPlaylists()
	if len(made) != 3 || len(saved) != 1 {
		t.Fatal("refresh failure erased lists")
	}
	a.switchSource(second.ID)
	a.signedIn(&music.Account{ID: "artist-7", Name: "另一平台"})
	a.sourceListsAnswered(first.ID, old, lists, nil)
	made, saved = a.personalPlaylists()
	if len(made)+len(saved) != 0 {
		t.Fatal("stale reply reached a different account")
	}
}

func TestActiveSourceAllPlaylists(t *testing.T) {
	first, _ := accountPair(t)
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.ActiveSource = first.ID
	a.route = route{page: pageHome}
	a.signedIn(&music.Account{ID: "user-x", Name: "测试"})
	var lists []music.Playlist
	for i := 0; i < 10; i++ {
		lists = append(lists, music.Playlist{ID: fmt.Sprintf("pl-%d", i), Name: fmt.Sprintf("歌单%d", i), Mine: true, Fixed: i == 0})
	}
	a.sourceListsAnswered(first.ID, a.accountGen, lists, nil)
	a.keepMinePlaylistOrder(lists, 2, 1)
	if sorted := a.orderedMine(lists); sorted[0].ID != "pl-0" || sorted[1].ID != "pl-2" || len(a.settings.SidebarPlaylistOrder) != 0 {
		t.Fatalf("drag order crossed providers %v", sorted)
	}
	tt := ui.NewTester(a.view, 1200, 1200)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	settle(tt)
	if err := tt.Click("向下展开 10 个"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if !tt.HasText("歌单9") {
		t.Fatal("no expansion")
	}
	if err := tt.Click("查看全部 10 个"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if a.route.page != pageUser || a.route.ref != (music.Ref{Source: first.ID, ID: "user-x"}) || !tt.HasText("创建的歌单") {
		t.Fatalf("missing full library %+v", a.route)
	}
	a.signedIn(nil)
	settle(tt)
	if a.route.page != pageHome || tt.HasText("歌单9") || a.sideAvailable("mine") {
		t.Fatal("logout left personal lists visible")
	}
}
