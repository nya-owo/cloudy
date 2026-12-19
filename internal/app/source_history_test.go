package app

import (
	"context"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/nya-owo/cloudy/internal/music"
	"github.com/nya-owo/cloudy/internal/plugin"
)

type historyDemo struct{ *discoveryDemo }

func (s *historyDemo) Recent(context.Context) ([]music.Track, error) {
	s.events <- "recent"
	return nil, nil
}

func (s *historyDemo) Shows(context.Context) ([]music.Show, error) {
	return []music.Show{{ID: "s", Name: "节目甲"}}, nil
}

func (s *historyDemo) Browse(_ context.Context, page string) (*plugin.Browse, error) {
	if page != "podcasts" {
		return nil, music.ErrUnsupported
	}
	return &plugin.Browse{Sections: []plugin.Section{{Shows: []music.Show{{ID: "p", Name: "节目乙"}}}}}, nil
}

func (s *historyDemo) Show(_ context.Context, id string, offset int) (*music.ShowPage, error) {
	return &music.ShowPage{Show: music.Show{ID: id, Name: "节目甲"}, Episodes: []music.Track{{ID: "audio", ShowID: id, EpisodeID: "part", Source: accountSource, Name: "单集"}}}, nil
}

// A source's history must not replace, merge with or clear the computer's.
func TestActiveSourceRecent(t *testing.T) {
	first, _ := accountPair(t)
	first.caps = append(first.caps, "recent")
	s := &historyDemo{&discoveryDemo{accountDemo: first}}
	sources.Set(s)
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.ActiveSource = s.ID
	a.otherProfile = &music.Account{ID: "listener"}
	a.recent.loaded = true
	a.recent.played = addPlayed(nil, music.Track{Source: accountSource, ID: "1", Name: "本地歌曲"}, time.Now())
	a.open(route{page: pageRecent})
	if wait(t, s.events, "recent") != "recent" {
		t.Fatal("wrong recent source")
	}
	r := a.recent.remote
	a.recentAnswered(r, []music.Track{{Source: accountSource, ID: "1", Name: "平台曲目"}}, nil)
	tt := ui.NewTester(a.view, 1200, 820)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	settle(tt)
	if len(a.shownTracks) != 1 || a.shownTracks[0].Source != s.ID || tt.HasText("清空记录") {
		t.Fatalf("wrong remote tracks: %+v", a.shownTracks)
	}
	if err := tt.Click("本机"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if len(a.shownTracks) != 1 || a.shownTracks[0].Source != accountSource || len(a.recent.played) != 1 {
		t.Fatalf("wrong local tracks: %+v", a.shownTracks)
	}
	a.nextLogin()
	a.recentAnswered(r, nil, nil)
	if a.recent.remote != nil || len(r.tracks) != 1 {
		t.Fatal("accepted a reply meant for the previous account")
	}
}

// A plugin can have public shows alone or public shows and subscriptions.
func TestActiveSourcePodcasts(t *testing.T) {
	first, _ := accountPair(t)
	first.caps = append(first.caps, "browse", "shows", "show")
	s := &historyDemo{&discoveryDemo{accountDemo: first}}
	sources.Set(s)
	picks, subs, err := pluginPodcasts(s, false)
	if err != nil || len(picks) != 1 || picks[0].ID != "s" || len(subs) != 0 {
		t.Fatalf("directory: %v %v %v", picks, subs, err)
	}
	s.pages = []plugin.NavItem{{Page: "podcasts"}}
	picks, subs, err = pluginPodcasts(s, true)
	if err != nil || len(picks) != 1 || picks[0].ID != "p" || len(subs) != 1 || subs[0].ID != "s" {
		t.Fatalf("subscriptions: %v %v %v", picks, subs, err)
	}
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.ActiveSource = s.ID
	a.otherProfile = &music.Account{ID: "listener"}
	a.route = route{page: pagePodcasts}
	a.podcastTab = &podcastTab{picks: picks, subs: subs, hotPage: paged{loaded: true}}
	ref := music.Ref{Source: s.ID, ID: "s"}
	page, err := sourceShow(ref)
	if err != nil || len(page.Episodes) != 1 || page.Episodes[0].Source != s.ID || page.Episodes[0].EpisodeID != "part" {
		t.Fatalf("episodes: %+v %v", page, err)
	}
	a.podcasts[ref] = &podcastData{show: &page.Show, episodes: page.Episodes, page: paged{loaded: true}}
	tt := ui.NewTester(a.view, 1200, 820)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	settle(tt)
	if err := tt.Click("节目甲"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if a.route.page != pagePodcast || a.route.ref != ref {
		t.Fatalf("wrong show: %+v", a.route)
	}
}
