package app

import (
	"context"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/nya-owo/cloudy/internal/music"
	"github.com/nya-owo/cloudy/internal/plugin"
)

type discoveryDemo struct {
	*accountDemo
	pages   []plugin.NavItem
	station string
}

type nativeDiscovery struct {
	music.Discover
	requested chan string
}

type personalPicksDemo struct {
	nativeDiscovery
}

func (p personalPicksDemo) HistoryDates(context.Context) (*music.HistoryDays, error) {
	return &music.HistoryDays{Dates: []string{"2026-11-19", "2026-11-18"}}, nil
}

func (p personalPicksDemo) HistoryDaily(_ context.Context, date string) ([]music.Track, error) {
	return []music.Track{{ID: date, Name: date, Source: accountSource}}, nil
}

func (p personalPicksDemo) StyleDaily(context.Context) (*music.StyleSongs, error) {
	p.requested <- "load"
	return &music.StyleSongs{Tracks: []music.Track{{ID: "style", Source: accountSource}}}, nil
}

func (p personalPicksDemo) Styles(context.Context) ([]music.StyleCategory, error) {
	return []music.StyleCategory{{ID: "M", Tags: []music.StyleTag{{ID: "M1"}}}}, nil
}

func (p personalPicksDemo) SaveStyleTags(_ context.Context, category string, tags []string) error {
	p.requested <- category + "/" + tags[0]
	return nil
}

// A daily list alone doesn't imply that a source can browse earlier days or choose styles.
func TestActiveSourcePersonalPicks(t *testing.T) {
	first, second := accountPair(t)
	picks := personalPicksDemo{nativeDiscovery{requested: make(chan string, 1)}}
	first.ext.Discover, second.ext.Discover = picks, nativeDiscovery{}
	first.caps = append(first.caps, "historyDates", "historyDaily", "styles", "styleDaily", "saveStyleTags")
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.ActiveSource = first.ID
	a.otherProfile = &music.Account{ID: "user-x"}
	days, err := historyDates(first.ID)
	if err != nil || len(days.Dates) != 2 {
		t.Fatalf("days %v, %v", days, err)
	}
	songs, err := historySongs(first.ID, days.Dates[1])
	if err != nil || len(songs) != 1 || songs[0].Ref() != (music.Ref{Source: first.ID, ID: days.Dates[1]}) {
		t.Fatalf("tracks %v, %v", songs, err)
	}
	style, err := dailyStyleSongs(first.ID)
	if err != nil || len(style.Tracks) != 1 || style.Tracks[0].Source != first.ID || <-picks.requested != "load" {
		t.Fatalf("style %v, %v", style, err)
	}
	a.style = styleState{loaded: true, songs: style}
	if !a.deckHas(deckStyle) {
		t.Fatal("missing style page")
	}
	cats, err := styleCategories(first.ID)
	if err != nil || len(cats) != 1 || len(cats[0].Tags) != 1 {
		t.Fatalf("categories %v, %v", cats, err)
	}
	a.pickStyle(cats[0].ID, cats[0].Tags[0].ID)
	a.saveStyles()
	if got := wait(t, picks.requested, "style save"); got != "M/M1" {
		t.Fatalf("saved %q", got)
	}
	if got := wait(t, picks.requested, "refresh styles"); got != "load" {
		t.Fatalf("reload %q", got)
	}
	for _, action := range []string{"page:style", "page:history_daily"} {
		if _, err = automationTarget(first.ID, action); err != nil {
			t.Fatal(err)
		}
		if _, err = automationTarget(second.ID, action); err == nil {
			t.Fatalf("second source unexpectedly offers %s", action)
		}
	}
}

// A date change uses this source's cache even with an opaque account ID. Switching clears it.
func TestActiveSourceHistorySwitch(t *testing.T) {
	first, second := accountPair(t)
	first.ext.Discover = personalPicksDemo{}
	first.caps = append(first.caps, "historyDates", "historyDaily")
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.ActiveSource = first.ID
	a.otherProfile = &music.Account{ID: "user-x"}
	a.route = route{page: pageDaily}
	a.daily = []music.Track{{Source: first.ID, ID: "today", Name: "今天"}}
	dates := []string{"2026-11-19", "2026-11-18"}
	songs := []music.Track{{Source: first.ID, ID: "yesterday", Name: "昨天"}}
	a.hist = historyDaily{forUser: a.ownRef(), asked: true, days: dates, date: dates[0],
		cache: map[string][]music.Track{dates[1]: songs}, songs: a.daily}
	tt := ui.NewTester(a.view, 1200, 900)
	if err := tt.Click("历史日推"); err != nil {
		t.Fatal(err)
	}
	tt.Advance(2 * time.Second)
	if err := tt.Click(dayWord(dates[1])); err != nil {
		t.Fatal(err)
	}
	if a.route.page != pageHistoryDaily || a.hist.date != dates[1] || len(a.hist.songs) != 1 || a.hist.songs[0].Ref() != songs[0].Ref() {
		t.Fatalf("wrong day or source: %+v", a.hist)
	}
	a.switchSource(second.ID)
	a.otherProfile = &music.Account{ID: "user-x"}
	if a.hist.asked || a.hist.cache != nil || len(a.hist.songs) > 0 || a.personalDiscovery(pageHistoryDaily) {
		t.Fatal("previous account's recommendations are still available")
	}
}

func (d nativeDiscovery) Featured(context.Context, int) ([]music.Playlist, error) {
	return []music.Playlist{{ID: "featured"}}, nil
}

func (d nativeDiscovery) Recommended(context.Context) ([]music.Playlist, error) {
	return []music.Playlist{{ID: "personal"}}, nil
}

func (d nativeDiscovery) Charts(context.Context) ([]music.Playlist, error) {
	return []music.Playlist{{ID: "chart"}}, nil
}

func (d nativeDiscovery) Daily(context.Context) ([]music.Track, error) {
	return []music.Track{{Source: accountSource, ID: "daily"}}, nil
}

func (d nativeDiscovery) Category(_ context.Context, category string, _ int) ([]music.Playlist, error) {
	d.requested <- category
	return []music.Playlist{{ID: "same", Name: category}}, nil
}

func (d nativeDiscovery) HighQuality(context.Context, int) ([]music.Playlist, error) {
	d.requested <- "curated"
	return nil, nil
}

func (d nativeDiscovery) Suggestions(context.Context, string) (*music.Suggestions, error) {
	return &music.Suggestions{Artists: []music.Artist{{ID: "one", Name: "artist"}}, Terms: []string{"another song"}}, nil
}

// Categorized playlists and suggestions must stay with the source that returned them.
func TestActiveSourceNativeDiscovery(t *testing.T) {
	first, second := accountPair(t)
	d := nativeDiscovery{requested: make(chan string, 4)}
	first.ext.Discover = d
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.ActiveSource = first.ID
	r := fetchPluginHome(first)
	a.homeAnswered(a.homeGen, time.Now(), r)
	if len(a.daily) != 1 || a.daily[0].Source != first.ID || !a.dailyAvailable() || !a.sideAvailable("charts") ||
		len(a.featured) != 1 || a.featured[0].ID != "featured" || len(a.recPlaylists) != 1 || a.recPlaylists[0].ID != "personal" {
		t.Fatalf("native discovery: %+v", r)
	}
	items, err := sourceSuggestions(first.ID, "a")
	if err != nil || len(items) != 2 || items[0].route.ref != (music.Ref{Source: first.ID, ID: "one"}) ||
		items[1].route.ref != searchRef(first.ID) || items[1].route.query != "another song" {
		t.Fatalf("source suggestions %v %v", items, err)
	}
	tt := ui.NewTester(func(c *ui.Context) { a.pal = paletteFor(c.Theme()); a.recommendedPlaylists(c) }, 1180, 700)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()
	choose := func(label, want string) {
		t.Helper()
		if err := tt.Click("歌单分类：" + label); err != nil {
			t.Fatal(err)
		}
		if got := wait(t, d.requested, "playlist category"); got != want {
			t.Fatalf("category %q", got)
		}
	}
	choose("华语", "华语")
	card := music.Playlist{ID: "same", Name: "源内歌单"}
	a.playlistFilterAnswered(a.accountGen, 2, a.filteredPlaylists[2], []music.Playlist{card}, nil)
	tt.Frame()
	ref := music.Ref{Source: first.ID, ID: card.ID}
	a.playlists[ref] = &card
	if err := tt.Click(card.Name); err != nil || a.route.ref != ref {
		t.Fatalf("opened %v: %v", a.route, err)
	}
	choose("精品", "curated")
	gen, old := a.accountGen, a.filteredPlaylists[1]
	a.switchSource(second.ID)
	a.playlistFilterAnswered(gen, 1, old, []music.Playlist{card}, nil)
	if a.playlistFilter != 0 || a.filteredPlaylists[1] != nil || a.filteredPlaylists[2] != nil || len(a.recPlaylists) != 0 {
		t.Fatal("the old source's category or daily picks survived a switch")
	}
}

func (s *discoveryDemo) Manifest() plugin.Manifest {
	return plugin.Manifest{Navigation: s.pages}
}

func (s *discoveryDemo) Browse(_ context.Context, page string) (*plugin.Browse, error) {
	switch page {
	case "daily":
		return &plugin.Browse{Sections: []plugin.Section{{Tracks: []music.Track{{Source: accountSource, ID: "same", Name: "日推歌曲", Duration: 180000}}}}}, nil
	case "charts":
		return &plugin.Browse{Sections: []plugin.Section{{Playlists: []music.Playlist{{ID: "chart:1", Name: "本周榜单"}}}}}, nil
	}
	return nil, music.ErrUnsupported
}

func (s *discoveryDemo) Stations(context.Context) ([]music.Station, error) {
	return []music.Station{{ID: s.station}}, nil
}

func (s *discoveryDemo) StationNext(_ context.Context, id string) ([]music.Track, error) {
	if id != s.station {
		return nil, music.ErrUnavailable
	}
	s.events <- s.ID
	return []music.Track{{Source: accountSource, ID: "song"}}, nil
}

// A plugin's home uses the calendar and the same charts as the sidebar.
// Cards must open at the selected plugin, even with NetEase installed.
func TestActiveSourceDiscovery(t *testing.T) {
	first, second := accountPair(t)
	first.caps = append(first.caps, "browse", "stations", "stationNext")
	s := &discoveryDemo{first, []plugin.NavItem{{Page: "daily"}, {Page: "charts"}}, "personal-fm"}
	sources.Set(s)
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.ActiveSource = first.ID
	a.otherProfile = &music.Account{ID: "listener"}
	a.route = route{page: pageHome}
	a.playlistFilter = 1 // An earlier NetEase category must not replace the plugin's home.
	reply := fetchPluginHome(s)
	a.homeAnswered(a.homeGen, time.Now(), reply)
	if len(a.daily) != 1 || a.daily[0].Source != first.ID || !a.sideAvailable("charts") || !a.sideAvailable("fm") {
		t.Fatalf("discovery: %+v", reply)
	}
	tt := ui.NewTester(a.view, 1200, 1100)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	click := func(label string) {
		t.Helper()
		settle(tt)
		if err := tt.Click(label); err != nil {
			t.Fatal(err)
		}
		settle(tt)
	}
	click("每日推荐")
	if a.route.page != pageDaily || tt.HasText("历史日推") {
		t.Fatal("daily did not open at the selected source")
	}
	click("排行榜")
	if a.route.page != pageCharts {
		t.Fatal("charts did not open")
	}
	chart := music.Ref{Source: first.ID, ID: "chart:1"}
	a.loadingPl[chart] = true
	click("本周榜单")
	if a.route.page != pagePlaylist || a.route.ref != chart {
		t.Fatalf("wrong chart route: %+v", a.route)
	}
	click("为你推荐")
	featured := music.Ref{Source: first.ID, ID: "same"}
	a.loadingPl[featured] = true
	click("first songs")
	if a.route.page != pagePlaylist || a.route.ref != featured {
		t.Fatalf("wrong playlist route: %+v", a.route)
	}
	click("私人 FM")
	if a.route.page != pageFM || tt.HasText("心动模式") {
		t.Fatal("wrong FM controls")
	}
	click("开始收听")
	if wait(t, s.events, "station") != first.ID || a.radioStarting != stationPrefix+first.ID {
		t.Fatal("started the wrong station")
	}
	pending := a.homeGen
	a.switchSource(second.ID)
	a.homeAnswered(pending, time.Now(), reply)
	if len(a.daily)+len(a.charts) > 0 || a.sideAvailable("fm") || a.radioStarting != "" {
		t.Fatal("switched source kept the old station or home")
	}
}

// A generic browse or stations export does not promise daily picks or FM.
func TestActiveSourceOptionalPages(t *testing.T) {
	first, _ := accountPair(t)
	first.caps = append(first.caps, "browse", "stations", "stationNext")
	s := &discoveryDemo{first, []plugin.NavItem{{Page: "charts"}}, "public"}
	sources.Set(s)
	reply := fetchPluginHome(s)
	if len(reply.daily) > 0 || len(reply.charts) != 1 || len(reply.stationModes) != 0 {
		t.Fatal("opened an unrelated page or station")
	}
	s.station = "personal-fm"
	tracks, err := stationNext(first.ID)
	if err != nil || len(tracks) != 1 || tracks[0].Source != first.ID {
		t.Fatal("plugin station lost its source")
	}
}

// Choosing a station variant should send its own opaque ID to the provider,
// keep NetEase's selection intact, and reset on a source switch.
func TestActiveSourceStationMode(t *testing.T) {
	first, second := accountPair(t)
	first.caps = append(first.caps, "stations", "stationNext")
	s := &discoveryDemo{first, nil, "small:alt"}
	sources.Set(s)
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.ActiveSource = first.ID
	a.fmMode = 2
	a.route = route{page: pageFM}
	a.stationModes = personalModes([]music.Station{
		{ID: "unrelated"}, {ID: "small:alt", FMMode: "小众"},
		{ID: "small:alt", FMMode: "重复"}, {ID: personalStation},
	})
	if len(a.stationModes) != 2 {
		t.Fatal("unrelated stations must not be accepted as FM modes")
	}
	tt := ui.NewTester(a.view, 1080, 760)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	settle(tt)
	if err := tt.Click("小众"); err != nil {
		t.Fatal(err)
	}
	settle(tt)
	if a.stationMode != 1 || a.fmMode != 2 || a.radioStarting != "" {
		t.Fatal("wrong station selected or playback started before clicking play")
	}
	if err := tt.Click("开始收听"); err != nil {
		t.Fatal(err)
	}
	if wait(t, s.events, "variant") != first.ID || a.radioStarting != stationPrefix+first.ID+":small:alt" {
		t.Fatal("the chosen station lost its ID")
	}
	a.switchSource(second.ID)
	if a.stationMode != 0 || len(a.stationModes) != 0 || a.radioStarting != "" || a.fmMode != 2 {
		t.Fatal("switching providers kept the wrong station")
	}
}
