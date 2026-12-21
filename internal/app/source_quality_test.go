package app

import (
	"slices"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/music"
	"github.com/nya-owo/cloudy/internal/player"
	"github.com/nya-owo/cloudy/internal/testmusic"
)

type qualitySource struct {
	testmusic.Source
	levels []music.Quality
}

func (s *qualitySource) Info() music.Info {
	return music.Info{ID: s.ID, Name: "别的音源", Qualities: s.levels}
}

func (s *qualitySource) Can(what string) bool { return what == "search" || what == "stream" }

func withQualities(t *testing.T) *qualitySource {
	t.Helper()
	other := &qualitySource{Source: testmusic.Source{ID: "other"}, levels: []music.Quality{
		{ID: "lo", Label: "低"}, {ID: "mid", Label: "中"}, {ID: "lossless", Label: "无损"},
	}}
	withSources(t, &accountStandIn{Source: testmusic.Source{ID: accountSource}}, other)
	return other
}

// Each source streams at its own level, named as its plugin names them:
// NetEase's level is never sent to another source.
func TestQualityPerSource(t *testing.T) {
	other := withQualities(t)
	a := newTestApp()
	a.settings.Quality = "exhigh"
	if a.qualityFor(accountSource) != "exhigh" || a.qualityFor("other") != "mid" || a.qualityFor(music.Local) != "exhigh" {
		t.Fatalf("defaults: %q %q", a.qualityFor(accountSource), a.qualityFor("other"))
	}
	a.settings.SourceQuality = map[string]string{"other": "lossless", "gone": "old"}
	if a.qualityFor("other") != "lossless" || a.qualityFor(accountSource) != "exhigh" {
		t.Fatal("one source's level changed the other's")
	}
	if a.qualityFor("gone") != "" {
		t.Fatal("a source not installed has a level")
	}
	other.levels = other.levels[:1]
	if a.qualityFor("other") != "lo" || len(a.qualityAction(&music.Track{Source: "other"}).sub) != 0 {
		t.Fatal("still offers the levels a plugin no longer has")
	}
}

// The same settings control edits the active source and applies membership
// checks only to NetEase's own levels.
func TestQualitySettingsFollowSource(t *testing.T) {
	withQualities(t)
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.ActiveSource = "other"
	a.openSettingsAt(settingsPlayback)
	tt := ui.NewTester(a.view, 1100, 760)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	pick := func(label string) {
		t.Helper()
		settle(tt)
		// The label at the left of the row is text. Click the value.
		_, current := a.playbackQualities(a.activeSource())
		if err := chooseItem(tt, current.Label, label); err != nil {
			t.Fatal(err)
		}
	}
	pick("无损")
	if a.qualityFor("other") != "lossless" || a.qualityFor(accountSource) != "exhigh" {
		t.Fatal("the plugin's choice was locked or changed NetEase's")
	}
	a.settings.ActiveSource = accountSource
	pick("无损（FLAC）")
	if a.qualityFor(accountSource) != "exhigh" {
		t.Fatal("NetEase's locked level was selected")
	}
	pick("较高（192k）")
	if a.qualityFor(accountSource) != "higher" || a.qualityFor("other") != "lossless" {
		t.Fatal("NetEase's choice changed the plugin's")
	}
}

// A mixed queue can keep playing a plugin's song while NetEase is selected.
// Its menu uses the song's source, and only that source can reload it.
func TestQualityMenuFollowsSong(t *testing.T) {
	withQualities(t)
	a := newTestApp()
	a.settings = defaultSettings()
	track := music.Track{Source: "other", ID: "one", Duration: 30000}
	var asked []string
	a.pl.Quality = func(source string) string {
		q := a.qualityFor(source)
		asked = append(asked, q)
		return q
	}
	if !a.pl.Restore(player.Session{Queue: []music.Track{track}, Order: []int{0}, Position: 3200}) {
		t.Fatal("restore failed")
	}
	a.setQuality(accountSource, "higher")
	menu := a.qualityAction(a.pl.Current())
	if len(menu.sub) != 1 || len(menu.sub[0]) != 3 || !menu.sub[0][1].checked {
		t.Fatalf("wrong quality menu: %+v", menu)
	}
	lossless := menu.sub[0][2]
	if lossless.locked != "" || lossless.tag != "" {
		t.Fatal("the plugin's lossless option inherited NetEase restrictions")
	}
	lossless.do()
	lossless.do()
	if !slices.Equal(asked, []string{"mid", "lossless"}) || a.pl.Position().Milliseconds() != 3200 || a.pl.Playing() {
		t.Fatalf("requests %v, position %v, playing %v", asked, a.pl.Position(), a.pl.Playing())
	}
	// The other direction: switching away from NetEase cleared its visible
	// profile without signing the listener out.
	a.settings.ActiveSource = "other"
	netEase := a.qualityAction(&music.Track{Source: accountSource})
	if netEase.sub[0][3].tag != "VIP" || netEase.sub[0][3].locked != "" {
		t.Fatal("the other profile was used for NetEase's membership check")
	}
}
