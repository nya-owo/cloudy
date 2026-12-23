package app

import (
	"image"
	"math"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/music"
)

// maxChroma is how far the colors of img stray from gray in r: ClearType's
// fringes on white text reach past 100, grayscale coverage over a gray
// backdrop stays near 0.
func maxChroma(img *image.RGBA, r image.Rectangle) int {
	most := 0
	r = r.Intersect(img.Bounds())
	for y := r.Min.Y; y < r.Max.Y; y++ {
		for x := r.Min.X; x < r.Max.X; x++ {
			c := img.RGBAAt(x, y)
			dr, dg, db := int(c.R)-int(c.G), int(c.G)-int(c.B), int(c.R)-int(c.B)
			most = max(most, int(math.Abs(float64(dr))), int(math.Abs(float64(dg))), int(math.Abs(float64(db))))
		}
	}
	return most
}

// The text of Now Playing is drawn in grayscale, without ClearType's
// colored fringes around white strokes on its dark (#252).
func TestNowPlayingTextHasNoColorFringes(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.Smoke, a.settings.Fog, a.settings.BarSpin = false, false, false
	tr := fixtureTrack(101, music.Track{Name: "Gray Text Title", Duration: 366000,
		Artists: []music.Artist{{ID: "1", Name: "Some Artist Name"}}, Album: music.Album{ID: "1", Name: "An Album", Thread: "R_AL_3_1"}})
	a.pl.Cue([]music.Track{tr})
	tt := ui.NewTester(a.view, 1100, 760)
	tt.Move(550, 380)
	a.nowPlaying = true
	for range 4 {
		tt.Frame()
		tt.Advance(time.Second)
	}
	tt.Frame()
	img := tt.Image()
	b := img.Bounds()
	// The left half: the title, the artist, the times and the buttons.
	left := image.Rect(0, b.Dy()/6, b.Dx()/2, b.Dy())
	if got := maxChroma(img, left); got > 60 {
		t.Errorf("text of Now Playing strays %d from gray, want grayscale coverage (<= 60)", got)
	}
}
