package app

import (
	"fmt"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/music"
)

// On the analysis tab, the transport buttons' laid-out hit boxes stay clear of
// the elapsed time, and both times stay clear of the progress bar across window
// sizes. Previously roundButton's unscaled 16 px padding made the next button
// overlap the elapsed time at mid and small window scales.
func TestAnalysisTransportClearsProgressClock(t *testing.T) {
	top := topBar() + npTabsHeight + 16
	for _, tc := range []struct {
		name string
		w, h float32
	}{
		{"smallest", 880, 580},
		{"compact", 1000, 640},
		{"default", 1180, 780},
		{"wide", 1440, 900},
		{"large", 1920, 1080},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := newTestApp()
			a.settings = defaultSettings()
			a.settings.Fog, a.settings.LiquidGlass = false, false
			a.pl.Cue([]music.Track{fixtureTrack(1, music.Track{
				Name:     "Angel's Salad ('Le mythe étendu' ver.)",
				Artists:  []music.Artist{{Name: "かたぎり"}},
				Album:    music.Album{Name: "かたぎりの長い午後"},
				Duration: 212000,
			})})
			a.pl.SetLyrics(nil)
			a.nowPlaying, a.npPane = true, paneAnalysis

			tt := ui.NewTester(a.view, tc.w, tc.h)
			tt.Frame()
			tt.MoveTo(ui.Point{X: tc.w / 2, Y: tc.h / 2})
			tt.Frame()

			findIn := func(label string, yMin, yMax float32) (ui.Rect, bool) {
				for _, n := range tt.AccessAll() {
					if n.Name == label && n.Bounds.Y >= yMin && n.Bounds.Y <= yMax {
						return n.Bounds, true
					}
				}
				return ui.Rect{}, false
			}

			s, tall := analysisScale(tc.w, tc.h, top)
			W := max(anW, min(anWMost, (tc.w-96)/s))
			row := anProgressRow(s, W)
			y0 := top + max(0, (tc.h-top-tall*s)/2)
			cardTop, cardBot := y0+anInfoY*s, y0+(anInfoY+anInfoH)*s

			cover, ok := findIn("专辑封面", y0, y0+anCover*s)
			if !ok {
				t.Fatal("cover not found")
			}
			prev, ok := findIn("上一首", cardTop, cardBot)
			if !ok {
				t.Fatal("prev button not found")
			}
			next, ok := findIn("下一首", cardTop, cardBot)
			if !ok {
				t.Fatal("next button not found")
			}
			bar, ok := findIn("播放进度", cardTop, cardBot)
			if !ok {
				t.Fatal("progress bar not found")
			}

			x0 := cover.X - anSleeveX*s
			posX := x0 + row.posX
			durRight := x0 + row.durRight

			if gap := posX - (next.X + next.W); gap < 11.5 {
				t.Errorf("next button right %.2f too close to elapsed time %.2f (gap %.2f)", next.X+next.W, posX, gap)
			}
			if want := x0 + row.ctlLeft; abs32(prev.X-want) > 1 {
				t.Errorf("prev button left %.2f, want %.2f", prev.X, want)
			}
			if bar.W < 80 {
				t.Errorf("progress bar too narrow: %.2f", bar.W)
			}
			// Reserve enough room between each clock anchor and the scrubber for
			// a five-character time such as "12:34".
			clockNeed := row.clockSize * 3.2
			if leftSlot := bar.X - posX; leftSlot < clockNeed {
				t.Errorf("elapsed clock slot %.2f narrower than %.2f", leftSlot, clockNeed)
			}
			if rightSlot := durRight - (bar.X + bar.W); rightSlot < clockNeed {
				t.Errorf("duration clock slot %.2f narrower than %.2f", rightSlot, clockNeed)
			}

			if dir := os.Getenv("NM_FRAMES"); dir != "" {
				img := tt.Image()
				f, err := os.Create(filepath.Join(dir, fmt.Sprintf("analysis-%s.png", tc.name)))
				if err != nil {
					t.Fatal(err)
				}
				if err := png.Encode(f, img); err != nil {
					f.Close()
					t.Fatal(err)
				}
				f.Close()
			}
		})
	}
}
