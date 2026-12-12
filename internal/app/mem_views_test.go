package app

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
)

// The pictures' previews kept are bounded, the ones asked for last staying,
// and hidden they go: each is a megabyte, as it is and blurred, and the
// gallery may be browsed for hours.
func TestReleaseViewsDropsWhatTheWindowDrew(t *testing.T) {
	a := newTestApp()
	g := &a.pageGallery
	g.thumbs, g.thumbSeen = map[string]*pageThumb{}, map[string]time.Time{}
	now := time.Now()
	for i := range maxPageThumbs + 8 {
		path := "/pictures/" + string(rune('a'+i))
		g.thumbs[path] = &pageThumb{w: 480, h: 270}
		g.thumbSeen[path] = now.Add(time.Duration(i) * time.Second)
	}
	a.trimPageCaches()
	if n := len(g.thumbs); n > maxPageThumbs {
		t.Fatalf("kept %d previews, want at most %d", n, maxPageThumbs)
	}
	last := "/pictures/" + string(rune('a'+maxPageThumbs+7))
	if g.thumbs[last] == nil {
		t.Fatal("the preview asked for last went")
	}
	if g.thumbSeen[last].IsZero() {
		t.Fatal("the preview kept lost its age")
	}
	for path := range g.thumbSeen {
		if g.thumbs[path] == nil {
			t.Errorf("the age of %s kept after it went", path)
		}
	}
	// Asked for again, a preview is young again and stays: the trim counts
	// by when it was asked for last.
	asked := "/pictures/a"
	g.thumbs[asked] = &pageThumb{w: 480, h: 270}
	g.thumbSeen[asked] = now.Add(time.Hour)
	a.trimPageCaches()
	if g.thumbs[asked] == nil || len(g.thumbs) > maxPageThumbs {
		t.Fatalf("the preview asked for again went: %d kept", len(g.thumbs))
	}

	// Hidden, all of them go, and the card's canvases with it.
	a.an.labels[0].canvas = &ui.Canvas{}
	a.an.gram[0], a.an.gram[1] = &ui.Canvas{}, &ui.Canvas{}
	a.an.front, a.an.gramAt = 1, now
	a.backdropCache.canvas = &ui.Canvas{}
	a.releaseHidden()
	if len(g.thumbs) != 0 || len(g.thumbSeen) != 0 {
		t.Errorf("hidden: %d previews kept, %d ages", len(g.thumbs), len(g.thumbSeen))
	}
	if a.backdropCache.canvas != nil || a.backdropCache.before != nil {
		t.Error("hidden: the backdrop Now Playing paints was kept")
	}
	for i, label := range a.an.labels {
		if label.canvas != nil {
			t.Errorf("hidden: the label %d of the record was kept", i)
		}
	}
	if a.an.gram[0] != nil || a.an.gram[1] != nil || a.an.front != 0 || !a.an.gramAt.IsZero() {
		t.Error("hidden: the spectrogram was kept")
	}
	// Nor a theme change's window as it was, past the reveal.
	a.reveal = &themeReveal{a: a, old: &ui.Canvas{}}
	a.releaseHidden()
	if a.reveal == nil || a.reveal.old != nil {
		t.Fatal("hidden: the window as it was kept for the reveal")
	}
	a.reveal = nil
}
