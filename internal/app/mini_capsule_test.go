package app

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/lyrics"
	"netease-music-mygo/internal/netease"
)

// The capsule takes three quarters of the bar's thickness, as Melos draws it,
// and its parts add up to its width, the line of how far the song has played
// ending where the line sung does.
func TestCapsuleMeasuresTheBar(t *testing.T) {
	if w, h := capsuleSize(48); w != 328 || h != 36 {
		t.Fatalf("in a 48 DIP bar the capsule is %d by %d, want 328 by 36", w, h)
	}
	for _, bar := range []float32{30, 40, 48, 56, 72} {
		w, h := capsuleSize(bar)
		if h > int(bar)-2 || h < 26 {
			t.Errorf("bar %v tall: the capsule is %d tall, which does not fit it", bar, h)
		}
		if w != int(capsuleWidth(float32(h))+0.5) {
			t.Errorf("bar %v tall: the capsule is %d wide, not what it holds", bar, w)
		}
	}
	f := capsuleFitOf(36)
	r := capsuleRailRect(328, 36, f)
	if want := f.artIn + f.art + f.artGap; r.X != want {
		t.Errorf("the rail starts at %v, the line sung at %v", r.X, want)
	}
	if right := 328 - (f.trail + f.ctrl + f.barGap + f.bars + f.barGap); r.X+r.W != right {
		t.Errorf("the rail ends at %v, where the controls start at %v", r.X+r.W, right)
	}
}

// The capsule goes at the start of the widest stretch of the bar that nothing
// on it covers, a little in from it, and stays within the bar whatever it is
// given.
func TestCapsuleGoesInAFreeStretch(t *testing.T) {
	band := mygo.Rectangle{X: 0, Y: 1392, Width: 2560, Height: 48}
	for _, tc := range []struct {
		name  string
		free  [][2]int
		wantX int
	}{
		{"no stretch known", nil, (2560 - 328) / 2},
		{"the left of the apps", [][2]int{{48, 1148}, {1324, 2143}}, 48 + capsuleEdge},
		{"the wider on the right", [][2]int{{48, 848}, {1324, 2143}}, 1324 + capsuleEdge},
		{"too narrow for it", [][2]int{{100, 200}, {2000, 2100}}, (2560 - 328) / 2},
		{"nearly wide enough", [][2]int{{900, 1200}}, 900 + (300-328)/2},
	} {
		x, y := capsuleSpot(band, tc.free, 328, 36)
		if x != tc.wantX {
			t.Errorf("%s: the capsule is at %d, want %d", tc.name, x, tc.wantX)
		}
		if x < band.X || x+328 > band.X+band.Width || y != band.Y+(band.Height-36)/2 {
			t.Errorf("%s: %d,%d is not in the middle of the bar", tc.name, x, y)
		}
	}
}

// In the taskbar the mini window is the capsule: next and prev switch songs,
// clicking the cover or lyric toggles the floating lyric card, and right click
// toggles 面板设置.
func TestCapsuleNextPlaysTheNext(t *testing.T) {
	origCard, origRight := capsuleToggleCard, miniRightClick
	defer func() { capsuleToggleCard, miniRightClick = origCard, origRight }()

	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.MiniBar = true
	a.pl.Cue([]netease.Track{
		{ID: 1, Name: "一", Duration: 200000},
		{ID: 2, Name: "二", Duration: 200000},
	})
	toggledCard, toggledPanel := 0, 0
	capsuleToggleCard = func(*app) { toggledCard++ }
	miniRightClick = func(*app) { toggledPanel++ }

	w, h := capsuleSize(48)
	tt := ui.NewTester(a.miniView, w, h)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	tt.Frame()

	if err := tt.Click("下一首"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if id := a.pl.Current().ID; id != 2 {
		t.Errorf("clicked next: playing %d, want 2", id)
	}
	if err := tt.Click("上一首"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if id := a.pl.Current().ID; id != 1 {
		t.Errorf("clicked before: playing %d, want 1", id)
	}
	if err := tt.Click("迷你窗口封面"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if toggledCard != 1 {
		t.Errorf("clicked the cover: toggled card %d times, want 1", toggledCard)
	}
	if err := tt.Click("展开歌词卡片"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if toggledCard != 2 {
		t.Errorf("clicked the lyric area: toggled card %d times, want 2", toggledCard)
	}
	tt.RightClickAt(float32(w)/2, float32(h)/2)
	tt.Frame()
	if toggledPanel != 1 {
		t.Errorf("right clicked the capsule: toggled panel %d times, want 1", toggledPanel)
	}
}

// Scrolling the wheel on the taskbar capsule adjusts volume and enters the
// liquid-glass water overlay, then cleanly dissolves back to media controls
// once the hold period elapses.
func TestCapsuleWaterVolumeOverlay(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.MiniBar = true
	a.volume = 0.40
	a.pl.Cue([]netease.Track{{ID: 1, Name: "季候风", Duration: 200000}})

	w, h := capsuleSize(48)
	tt := ui.NewTester(a.miniView, w, h)
	tt.Frame()

	// Scroll up to raise volume and trigger the liquid water overlay.
	tt.Scroll(float32(w)/2, float32(h)/2, 0, -500)
	for range 12 {
		tt.Advance(20 * time.Millisecond)
		tt.Frame()
	}
	if !a.more.caps.water.active {
		t.Fatal("wheel scroll did not activate water volume overlay")
	}
	if a.volume <= 0.40 {
		t.Errorf("scroll up did not increase volume: got %v", a.volume)
	}
	if a.more.caps.water.mediaPresence() > 0.2 {
		t.Errorf("media controls still visible over water overlay: media=%v", a.more.caps.water.mediaPresence())
	}

	// Advance past hold + exit transition: overlay dissolves and media returns.
	for range 120 {
		tt.Advance(20 * time.Millisecond)
		tt.Frame()
	}
	if a.more.caps.water.active {
		t.Error("water volume overlay did not dismiss after hold period")
	}
	if a.more.caps.water.mediaPresence() < 0.99 {
		t.Errorf("media controls did not return after water overlay: media=%v", a.more.caps.water.mediaPresence())
	}
}

// The floating lyric card sits directly above the bottom taskbar capsule aligned
// to its left edge, flips below a top taskbar, and 面板设置 opens beside it.
func TestCapsuleCardSpotAndBesideMore(t *testing.T) {
	wa := mygo.Rectangle{X: 0, Y: 0, Width: 1920, Height: 1032}
	cap := mygo.Rectangle{X: 20, Y: 1038, Width: 328, Height: 36}
	cw, ch := capsuleCardW+2*deskMoreEdge, capsuleCardH+2*deskMoreEdge
	x, y := capsuleCardSpot(cap, wa, cw, ch)
	if x+deskMoreEdge != cap.X {
		t.Errorf("card visible left %d, want capsule left %d", x+deskMoreEdge, cap.X)
	}
	if y+ch-deskMoreEdge > cap.Y {
		t.Errorf("card bottom %d overlaps bottom capsule at %d", y+ch-deskMoreEdge, cap.Y)
	}

	// Top taskbar flips card below capsule.
	topWA := mygo.Rectangle{X: 0, Y: 48, Width: 1920, Height: 1032}
	topCap := mygo.Rectangle{X: 20, Y: 6, Width: 328, Height: 36}
	_, ty := capsuleCardSpot(topCap, topWA, cw, ch)
	if ty+deskMoreEdge < topCap.Y+topCap.Height {
		t.Errorf("top taskbar: card top %d did not flip below capsule bottom %d", ty+deskMoreEdge, topCap.Y+topCap.Height)
	}

	// 面板设置 sits to the right of the lyric card when there is room.
	cardInner := mygo.Rectangle{X: x + deskMoreEdge, Y: y + deskMoreEdge, Width: capsuleCardW, Height: capsuleCardH}
	mw, mh := miniMoreW+2*deskMoreEdge, miniMoreH+2*deskMoreEdge
	mx, _ := miniMoreBesideCard(cardInner, wa, mw, mh)
	if mx+deskMoreEdge < cardInner.X+cardInner.Width {
		t.Errorf("panel left %d overlapped card right %d", mx+deskMoreEdge, cardInner.X+cardInner.Width)
	}
}

// Clicking controls on the floating lyric card plays next/prev, opens 面板设置,
// and restores the main window across all three 面板布局 shapes.
func TestCapsuleCardInteractions(t *testing.T) {
	origRestore, origRight := cardRestoreMain, miniRightClick
	defer func() { cardRestoreMain, miniRightClick = origRestore, origRight }()

	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.MiniBar = true
	a.pl.Cue([]netease.Track{
		{ID: 1, Name: "季候风", Artists: []netease.Artist{{Name: "王菲"}}, Duration: 276000},
		{ID: 2, Name: "late night lover", Artists: []netease.Artist{{Name: "三棱镜"}}, Duration: 127000},
	})
	a.pl.SetLyrics([]lyrics.Line{
		{At: 0, Text: "撩起爱念极浓"},
		{At: 10 * time.Second, Text: "这次季候风", Words: []lyrics.Word{
			{Start: 10 * time.Second, End: 11 * time.Second, Text: "这次"},
			{Start: 11 * time.Second, End: 12 * time.Second, Text: "季候"},
			{Start: 12 * time.Second, End: 13 * time.Second, Text: "风"},
		}},
		{At: 20 * time.Second, Text: "吹得格外凶"},
		{At: 30 * time.Second, Text: "彷佛世上一切"},
	})

	restored, rightClicks := 0, 0
	cardRestoreMain = func(*app) { restored++ }
	miniRightClick = func(*app) { rightClicks++ }

	for _, shape := range []string{"card", "wide", "square"} {
		t.Run(shape, func(t *testing.T) {
			a.settings.MiniShape = shape
			a.pl.Jump(0)
			w, h := a.capsuleCardBox()
			tt := ui.NewTester(a.capsuleCardView, w, h)
			tt.SetPreferences(ui.Preferences{ReduceMotion: true})
			tt.Frame()

			if err := tt.Click("下一首"); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
			if a.pl.Current().ID != 2 {
				t.Errorf("%s: clicked next, got track %d, want 2", shape, a.pl.Current().ID)
			}
			before := restored
			if err := tt.Click("回到主窗口"); err != nil {
				t.Fatal(err)
			}
			tt.Frame()
			if restored != before+1 {
				t.Errorf("%s: clicked 回到主窗口, restored=%d, want %d", shape, restored, before+1)
			}
		})
	}
}

// Water caustics (水纹) on the taskbar capsule must clip strictly inside the
// rounded pill corners; previously thick unclipped strokes bled into the four
// transparent corners of the capsule window.
func TestCapsuleCausticsStaysInsidePill(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.MiniBar = true
	a.settings.MiniLook = "caustics"
	a.pl.Cue([]netease.Track{{ID: 1, Name: "Stroke of Love", Duration: 146000}})

	cw, ch := capsuleSize(48)
	tt := ui.NewTester(a.miniView, cw, ch)
	tt.Frame()
	img := tt.Image()
	corners := [][2]int{{0, 0}, {cw - 1, 0}, {0, ch - 1}, {cw - 1, ch - 1}, {2, 2}, {cw - 3, ch - 3}}
	for _, pt := range corners {
		_, _, _, alpha := img.At(pt[0], pt[1]).RGBA()
		if alpha != 0 {
			t.Errorf("capsule corner (%d,%d) has alpha=%d, want 0 (caustics bled outside pill)", pt[0], pt[1], alpha)
		}
	}
}

// The left album jacket of 歌词卡片 must honor the card's 20px top-left and
// bottom-left rounded corners; previously jacket.Clip() pushed a zero-radius
// clip that overrode card-vessel's rounded shader clip on the GPU.
func TestCapsuleCardLeftCornersRounded(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.MiniBar = true
	a.settings.MiniShape = "card"
	a.settings.MiniLook = "caustics"

	coverURL := "https://example.com/card-cover.jpg"
	rgba := image.NewNRGBA(image.Rect(0, 0, 64, 64))
	for y := range 64 {
		for x := range 64 {
			rgba.SetNRGBA(x, y, color.NRGBA{R: 120, G: 180, B: 230, A: 255})
		}
	}
	bmp := ui.NewBitmap(rgba)
	px := miniArtPx(224, 224)
	a.art.add(netease.Sized(coverURL, px), &artwork{bmp: bmp, tint: ui.RGB(52, 110, 140), used: time.Now(), size: 1})
	a.npArt = &artwork{bmp: bmp, tint: ui.RGB(52, 110, 140)}

	tr := netease.Track{ID: 1, Name: "Stroke of Love", Artists: []netease.Artist{{Name: "BorderWalker"}}, Duration: 146000}
	tr.Album.PicURL = coverURL
	a.pl.Cue([]netease.Track{tr})

	w, h := a.capsuleCardBox()
	tt := ui.NewTester(a.capsuleCardView, w, h)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	for range 4 {
		tt.Advance(200 * time.Millisecond)
		tt.Frame()
	}
	img := tt.Image()
	// Interior of the album jacket must be opaque.
	_, _, _, insideA := img.At(deskMoreEdge+30, deskMoreEdge+30).RGBA()
	if insideA < 0xf000 {
		t.Fatalf("album jacket interior alpha=%d, want opaque", insideA)
	}
	// Outer top-left and bottom-left corners of the card rect must NOT contain
	// the solid jacket (only transparent / soft drop shadow).
	for _, pt := range [][2]int{
		{deskMoreEdge + 1, deskMoreEdge + 1},
		{deskMoreEdge + 1, deskMoreEdge + capsuleCardH - 2},
	} {
		r, g, b, alpha := img.At(pt[0], pt[1]).RGBA()
		if alpha > 0x6000 && (r > 0x3000 || g > 0x4000 || b > 0x5000) {
			t.Errorf("card left corner (%d,%d) leaked album cover RGBA=(%d,%d,%d,%d)", pt[0], pt[1], r>>8, g>>8, b>>8, alpha>>8)
		}
	}
}

// With NM_FRAMES set, saves screenshots of the taskbar capsule (normal, caustics,
// water volume at 45% and 78%) and the floating lyric card in all 3 layouts + caustics.
func TestCapsuleVisualFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip("set NM_FRAMES to save capsule visual frames")
	}
	save := func(name string, tt *ui.Tester) {
		f, err := os.Create(filepath.Join(dir, name+".png"))
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		if err := png.Encode(f, tt.Image()); err != nil {
			t.Fatal(err)
		}
	}

	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.MiniBar = true
	a.volume = 0.40

	// Provide a real gradient artwork bitmap so rounded corners on the album
	// jacket and cover-tinted caustics are clearly visible in the saved PNGs.
	coverURL := "https://example.com/visual-cover.jpg"
	rgba := image.NewNRGBA(image.Rect(0, 0, 128, 128))
	for y := range 128 {
		for x := range 128 {
			rgba.SetNRGBA(x, y, color.NRGBA{
				R: uint8(70 + (x*120)/128),
				G: uint8(120 + (y*90)/128),
				B: uint8(190 + ((128-y)*55)/128),
				A: 255,
			})
		}
	}
	bmp := ui.NewBitmap(rgba)
	for _, px := range []int{240, 480, 800} {
		a.art.add(netease.Sized(coverURL, px), &artwork{bmp: bmp, tint: ui.RGB(58, 126, 158), used: time.Now(), size: 1})
	}
	a.npArt = &artwork{bmp: bmp, tint: ui.RGB(58, 126, 158)}

	tr1 := netease.Track{ID: 1, Name: "Stroke of Love", Artists: []netease.Artist{{Name: "BorderWalker, 鸡皮疙瘩"}}, Duration: 146000}
	tr1.Album.PicURL = coverURL
	tr2 := netease.Track{ID: 2, Name: "late night lover", Artists: []netease.Artist{{Name: "三棱镜"}}, Duration: 127000}
	tr2.Album.PicURL = coverURL
	a.pl.Cue([]netease.Track{tr1, tr2})
	a.pl.SetLyrics([]lyrics.Line{
		{At: 0, Text: "尽情的缠绵 这是属于我们的疯狂"},
		{At: 1 * time.Second, Text: "要知道在你出现之前没人愿意拯救我", Words: []lyrics.Word{
			{Start: 1 * time.Second, End: 2 * time.Second, Text: "要知道在你出现之前"},
			{Start: 2 * time.Second, End: 3 * time.Second, Text: "没人愿意"},
			{Start: 3 * time.Second, End: 4 * time.Second, Text: "拯救我"},
		}},
		{At: 5 * time.Second, Text: "我相信你就是命中注定的那个人"},
		{At: 9 * time.Second, Text: "彷佛世上一切"},
	})

	// 1. Resting taskbar capsule (default + caustics)
	cw, ch := capsuleSize(48)
	ttCap := ui.NewTester(a.miniView, cw, ch)
	ttCap.Frame()
	save("capsule-rest", ttCap)

	a.settings.MiniLook = "caustics"
	ttCap.Advance(300 * time.Millisecond)
	ttCap.Frame()
	save("capsule-caustics", ttCap)
	a.settings.MiniLook = ""

	// 2. Water volume overlay at 45% and 78%
	ttCap.Scroll(float32(cw)/2, float32(ch)/2, 0, -500)
	for range 12 {
		ttCap.Advance(16 * time.Millisecond)
		ttCap.Frame()
	}
	save("capsule-water-45", ttCap)

	a.volume = 0.78
	a.more.caps.water.trigger(0.78, 1, time.Now(), false)
	for range 12 {
		ttCap.Advance(16 * time.Millisecond)
		ttCap.Frame()
	}
	save("capsule-water-78", ttCap)

	// 3. Floating lyric card in all 3 shapes + caustics card with artwork
	for _, shape := range []string{"card", "wide", "square"} {
		a.settings.MiniShape = shape
		a.settings.MiniLook = "caustics"
		w, h := a.capsuleCardBox()
		tt := ui.NewTester(a.capsuleCardView, w, h)
		for range 20 {
			tt.Advance(25 * time.Millisecond)
			tt.Frame()
		}
		save("capsule-card-"+shape, tt)
	}
}
