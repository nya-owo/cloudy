package app

import (
	"math"
	"testing"

	"github.com/egoist/mygo/ui"
)

// The calendar's ground takes the page's hue, not its cover's: a red cover
// on a blue page made a dark red card on blue.
func TestDeckColorsFollowThePage(t *testing.T) {
	red := &artwork{tint: ui.Hex("#c8445a")}
	teal := &artwork{tint: ui.Hex("#2a9fb4")}
	for _, page := range []struct {
		name string
		tone ui.Color
	}{
		{"blue", ui.Hex("#1d5bc1")},
		{"beige", ui.Hex("#efe1da")},
		{"green dark", ui.Hex("#18301f")},
	} {
		_, _, ph := oklchOf(page.tone)
		for _, art := range []*artwork{red, teal} {
			deep, rich, _ := deckColors(art, page.tone)
			for _, c := range []ui.Color{deep, rich} {
				if _, _, h := oklchOf(c); hueGap(h, ph) > 30 {
					t.Errorf("%s page, cover %v: hue %.0f, page's %.0f", page.name, art.tint, h, ph)
				}
			}
		}
	}
}

// White reads over the calendar on any page, and its ground is quiet.
func TestDeckColorsReadWhite(t *testing.T) {
	for _, tone := range []string{"#ffffff", "#141416", "#efe1da", "#1d5bc1", "#f3d34a", "#b02040", "#7a7a7a"} {
		for _, cover := range []string{"#c8445a", "#2a9fb4", "#dba23a", "#8b8a90"} {
			deep, rich, _ := deckColors(&artwork{tint: ui.Hex(cover)}, ui.Hex(tone))
			// The words are over the deep shade; the rich one is under the
			// covers at the right.
			for i, c := range []ui.Color{deep, rich} {
				if r, least := contrast(white, c), []float64{4.5, 3}[i]; r < least {
					t.Errorf("page %s, cover %s: white on %v reads at %.2f", tone, cover, c, r)
				}
				if _, ch, _ := oklchOf(c); ch > 0.13 {
					t.Errorf("page %s, cover %s: chroma %.3f", tone, cover, ch)
				}
			}
		}
	}
}

// A page with no hue lends none: the ground takes the cover's, faintly; and
// the cover's own color glows.
func TestDeckColorsOnAGrayPage(t *testing.T) {
	art := &artwork{tint: ui.Hex("#2a9fb4")}
	_, _, ch := oklchOf(art.tint)
	deep, _, glow := deckColors(art, ui.Hex("#ffffff"))
	_, c, h := oklchOf(deep)
	if hueGap(h, ch) > 20 || c > 0.06 {
		t.Errorf("deep %v: hue %.0f chroma %.3f, cover's hue %.0f", deep, h, c, ch)
	}
	if _, _, h := oklchOf(glow); hueGap(h, ch) > 10 {
		t.Errorf("glow %v: hue %.0f, cover's %.0f", glow, h, ch)
	}
	// No cover yet: no hue to glow, and nothing to fail on.
	deckColors(nil, ui.Hex("#ffffff"))
}

func TestDeckPaperAt(t *testing.T) {
	for _, s := range []float32{0, 0.5, 1} {
		if got := deckPaperAt(0, s); got != 0 {
			t.Errorf("front page at spread %v: %v", s, got)
		}
		near, far := deckPaperAt(1, s), deckPaperAt(2, s)
		if !(near > 0 && near < far && far < 1) {
			t.Errorf("spread %v: near %v far %v", s, near, far)
		}
	}
	if deckPaperAt(1, 1) >= deckPaperAt(1, 0) {
		t.Error("spread pages show no more of themselves than at rest")
	}
}

func TestMixHue(t *testing.T) {
	for _, c := range []struct{ a, b, t, want float64 }{
		{350, 10, 0.5, 0},
		{10, 350, 0.5, 0},
		{100, 200, 0.25, 125},
		{262, 14, 0.12, 275.44},
	} {
		if got := mixHue(c.a, c.b, c.t); hueGap(got, c.want) > 0.01 {
			t.Errorf("mixHue(%v, %v, %v) = %v, want %v", c.a, c.b, c.t, got, c.want)
		}
	}
}

func hueGap(a, b float64) float64 {
	d := math.Abs(math.Mod(a-b+540, 360) - 180)
	return d
}

// contrast is the WCAG contrast ratio of a and b, as their sRGB shows
// them.
func contrast(a, b ui.Color) float64 {
	rel := func(c ui.Color) float64 {
		lin := func(v uint8) float64 {
			x := float64(v) / 255
			if x <= 0.04045 {
				return x / 12.92
			}
			return math.Pow((x+0.055)/1.055, 2.4)
		}
		return 0.2126*lin(c.R) + 0.7152*lin(c.G) + 0.0722*lin(c.B)
	}
	la, lb := rel(a)+0.05, rel(b)+0.05
	return math.Max(la, lb) / math.Min(la, lb)
}
