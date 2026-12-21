package app

import (
	"context"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/music"
)

// Switching sources repeats the displayed search, keeps the next search
// there, and goes back to the account source if the chosen plugin goes.
func TestSearchSwitchSources(t *testing.T) {
	withSources(t, newDemoSource(accountSource, "search"), newDemoSource("second", "search", "album"), newDemoSource("player", "stream"))
	asked := fakeSearch(t)
	a := newTestApp()
	a.settings = defaultSettings()
	a.search("春")
	wait(t, asked, "initial search")
	tt := ui.NewTester(a.view, 1100, 680)
	settle(tt)
	if err := chooseItem(tt, "切换音源", "second"); err != nil {
		t.Fatal(err)
	}
	req := wait(t, asked, "same query at the second source")
	if req.query != "春" || a.route.searchSource() != "second" || a.route.kind != music.SearchTracks {
		t.Fatalf("request %+v, route %+v", req, a.route)
	}
	settle(tt)
	if err := tt.Click("专辑"); err != nil {
		t.Fatal(err)
	}
	wait(t, asked, "albums")
	a.search("冬")
	if req = wait(t, asked, "next search"); req.kind != music.SearchAlbums || a.route.searchSource() != "second" {
		t.Fatalf("request %+v, route %+v", req, a.route)
	}
	sources.Remove("second")
	a.search("秋")
	wait(t, asked, "fallback")
	if a.route.ref != (music.Ref{}) || a.route.searchSource() != accountSource {
		t.Fatalf("fallback route %+v", a.route)
	}
}

type suggestingSource struct{ *demoSource }

func (s suggestingSource) Suggest(_ context.Context, q string) ([]string, error) {
	return []string{"", q, q + "风"}, nil
}

// A suggestion clicked before the first search stays with its provider,
// even if the account plugin is also able to search.
func TestSearchChooseProviderFirst(t *testing.T) {
	withSources(t, newDemoSource(accountSource, "search"), suggestingSource{newDemoSource("second", "search", "suggest")})
	asked := fakeSearch(t)
	a := newTestApp()
	a.settings = defaultSettings()
	tt := ui.NewTester(a.view, 900, 600)
	settle(tt)
	if err := chooseItem(tt, "切换音源", "second"); err != nil {
		t.Fatal(err)
	}
	if a.route.page == pageSearch || len(asked) != 0 {
		t.Fatal("picking a source submitted a search")
	}
	items, err := sourceSuggestions(a.searchProvider(), "春")
	if err != nil || len(items) != 1 {
		t.Fatalf("suggestions %+v, %v", items, err)
	}
	a.suggestions.items = items
	a.choose(items[0].key, "春")
	if req := wait(t, asked, "suggested term"); req.query != "春风" || a.route.searchSource() != "second" {
		t.Fatalf("request %+v, route %+v", req, a.route)
	}
}
