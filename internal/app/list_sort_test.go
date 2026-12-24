package app

import (
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/music"
)

// Sorting local music by album used to last only until another list opened (#606).
func TestLibrarySortKept(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	tracks := []music.Track{
		{Name: "A", Album: music.Album{Name: "B"}},
		{Name: "B", Album: music.Album{Name: "A"}},
	}
	a := newTestApp()
	a.settings = loadSettingsFrom(path)
	tt := ui.NewTester(func(c *ui.Context) {
		a.listTools(c, tracks, a.listShown(tracks))
		a.menuOverlay(c)
	}, 960, 640)
	choose := func(page pageKind, order int) {
		t.Helper()
		a.route = route{page: page}
		settle(tt)
		if err := chooseItem(tt, "排序", plSorts[order]); err != nil {
			t.Fatal(err)
		}
		if a.plView.sort != order {
			t.Fatalf("page %d: chose %d, got %d", page, order, a.plView.sort)
		}
	}
	choose(pageLocal, sortAlbum)
	choose(pageDownloads, 1)
	choose(pageCloud, sortArtist)
	check := func(a *app) {
		t.Helper()
		for _, tc := range []struct {
			page pageKind
			want int
		}{{pageLocal, sortAlbum}, {pageDownloads, 1}, {pageCloud, sortArtist}, {pagePlaylist, 0}} {
			a.route = route{page: tc.page}
			shown := a.listShown(tracks)
			if a.plView.sort != tc.want {
				t.Errorf("page %d: sort %d, want %d", tc.page, a.plView.sort, tc.want)
			}
			if tc.page == pageLocal && shown[0].Album.Name != "A" {
				t.Error("local music is no longer in album order")
			}
		}
	}
	check(a)
	reopened := newTestApp()
	reopened.settings = loadSettingsFrom(path)
	check(reopened)

	// Going back to a page left before its songs loaded keeps the order too.
	reopened.route = route{page: pageLocal}
	reopened.keepPage()
	reopened.route = route{page: pageDownloads}
	reopened.listShown(tracks)
	reopened.route = route{page: pageLocal}
	reopened.restorePage(reopened.route)
	if got := reopened.listShown(tracks); got[0].Album.Name != "A" {
		t.Error("going back lost the album order")
	}

	choose(pageLocal, 0)
	reset := newTestApp()
	reset.settings = loadSettingsFrom(path)
	reset.route = route{page: pageLocal}
	if got := reset.listShown(tracks); got[0].Name != "A" || reset.plView.sort != 0 {
		t.Error("the default order did not stick")
	}
}

// A saved order unknown to this version must not index past the sort menu.
func TestUnknownLibrarySort(t *testing.T) {
	a := newTestApp()
	a.settings.LocalSort, a.settings.CloudSort = -1, len(plSorts)
	for _, page := range []pageKind{pageLocal, pageCloud} {
		a.route = route{page: page}
		a.listShown([]music.Track{fixtureSong(1)})
		if a.plView.sort != 0 {
			t.Fatalf("page %d: kept invalid order %d", page, a.plView.sort)
		}
	}
}
