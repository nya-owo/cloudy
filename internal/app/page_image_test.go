package app

import (
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/egoist/mygo/ui"
)

// redPicture is a picture w×h, red, to tell it from the window's colors.
func redPicture(t *testing.T, w, h int) string {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i], img.Pix[i+1], img.Pix[i+2], img.Pix[i+3] = 230, 30, 40, 255
	}
	path := filepath.Join(t.TempDir(), "red.png")
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	png.Encode(f, img)
	return path
}

// withPageImage has a show the picture at path as its background, loaded
// as loadPageImage would, which posts it to the window there is none of.
func withPageImage(t *testing.T, a *app, path string, blur bool) {
	t.Helper()
	img, err := readPageImage(path, blur)
	if err != nil {
		t.Fatal(err)
	}
	a.settings.PageImage, a.settings.PageImageBlur = path, blur
	b := img.Bounds()
	a.pageImg = pageImageState{path: path, blur: blur, bmp: ui.NewBitmap(img), w: b.Dx(), h: b.Dy()}
}

// The listener's picture shows behind the pages (#222): the page is the
// picture's color under the window's, where it was the window's alone; not
// while saving power.
func TestPageImageShowsBehindPages(t *testing.T) {
	pageAt := func(a *app) color.Color {
		tt := ui.NewTester(a.view, 1200, 780)
		tt.Frame()
		tt.Frame()
		return tt.Image().At(900, 400)
	}
	a := playerBarLayoutApp()
	a.settings.SidebarGlass, a.settings.MainGlass = false, false
	r0, g0, _, _ := pageAt(a).RGBA()

	a = playerBarLayoutApp()
	a.settings.SidebarGlass, a.settings.MainGlass = false, false
	withPageImage(t, a, redPicture(t, 64, 48), false)
	if !a.pageImageOn() {
		t.Fatal("the picture is not on")
	}
	r1, g1, _, _ := pageAt(a).RGBA()
	if int(r1>>8)-int(g1>>8) < 60 || int(r0>>8)-int(g0>>8) > 20 {
		t.Errorf("the page is r %d g %d with the picture, r %d g %d without", r1>>8, g1>>8, r0>>8, g0>>8)
	}

	a.settings.PowerSaver = true
	if a.pageImageOn() {
		t.Error("the picture shows while saving power")
	}
}

// A blurred picture keeps its shape, small; a sharp one is no larger than
// pageImageLong across.
func TestPageImageSizes(t *testing.T) {
	wide := image.NewRGBA(image.Rect(0, 0, 4000, 2000))
	if b := blurPageImage(wide).Bounds(); b.Dx() != 160 || b.Dy() != 80 {
		t.Errorf("blurred: %v", b)
	}
	if b := fitImage(wide, pageImageLong).Bounds(); b.Dx() != pageImageLong || b.Dy() != pageImageLong/2 {
		t.Errorf("sharp: %v", b)
	}
	small := image.NewRGBA(image.Rect(0, 0, 300, 200))
	if fitImage(small, pageImageLong) != image.Image(small) {
		t.Error("a small picture was scaled")
	}
}

// The settings offer a picture; chosen, how much of it shows and whether
// it is soft (#222).
func TestPageImageSettings(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settingsView.tab = settingsAppearance
	tt := ui.NewTester(a.settingsBody, 640, 4000)
	tt.Frame()
	if !tt.HasText("背景图片") || !tt.HasText("无") {
		t.Fatal("no row for a background picture")
	}
	if tt.HasText("图片显示程度") {
		t.Error("offers how much shows of no picture")
	}
	withPageImage(t, a, redPicture(t, 8, 8), false)
	a.settings.PageImageLabel = "夕阳.jpg"
	tt.Frame()
	for _, s := range []string{"夕阳.jpg", "图片显示程度", "模糊图片"} {
		if !tt.HasText(s) {
			t.Errorf("chosen, no %s", s)
		}
	}
	a.setPageImage("")
	if a.settings.PageImage != "" || a.settings.PageImageLabel != "" || a.pageImg.bmp != nil {
		t.Errorf("removed, still %+v", a.settings.PageImage)
	}
}

// With NM_FRAMES set, saves the main window with a picture behind it, sharp
// and blurred, light and dark, and without, for looking at them.
func TestPageImageFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip("NM_FRAMES not set")
	}
	os.MkdirAll(dir, 0o755)
	pic, _ := filepath.Abs(filepath.Join("..", "..", "docs", "media", "backdrops.jpg"))
	for _, dark := range []bool{false, true} {
		theme := "light"
		if dark {
			theme = "dark"
		}
		for _, c := range []struct {
			name      string
			pic, blur bool
			show      float64
			sideGlass bool
		}{{"none", false, false, 0, true}, {"sharp", true, false, 0, true}, {"sharp-70", true, false, 0.7, true}, {"blur", true, true, 0, true}} {
			a := playerBarLayoutApp()
			a.route = route{page: pageHome}
			if c.pic {
				withPageImage(t, a, pic, c.blur)
				a.settings.PageImageShow = c.show
			}
			tt := ui.NewTester(a.view, 1200, 780)
			tt.SetDark(dark)
			for range 3 {
				tt.Frame()
			}
			f, err := os.Create(filepath.Join(dir, theme+"-"+c.name+".png"))
			if err != nil {
				t.Fatal(err)
			}
			png.Encode(f, tt.Image())
			f.Close()
		}
	}
}

// With NM_FRAMES set, saves the settings' rows of the picture, chosen.
func TestPageImageSettingsFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip("NM_FRAMES not set")
	}
	os.MkdirAll(dir, 0o755)
	for _, dark := range []bool{false, true} {
		a := newTestApp()
		a.settings = defaultSettings()
		a.settingsView.tab = settingsAppearance
		withPageImage(t, a, redPicture(t, 8, 8), false)
		a.settings.PageImageLabel = "夕阳.jpg"
		tt := ui.NewTester(a.settingsBody, 640, 1500)
		tt.SetDark(dark)
		tt.Frame()
		tt.Frame()
		name := "settings-light.png"
		if dark {
			name = "settings-dark.png"
		}
		f, err := os.Create(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		png.Encode(f, tt.Image())
		f.Close()
	}
}

// Before the window is there, the picture does not begin to load: what it
// posted then was dropped, and it stayed loading for good (test.23).
func TestPageImageWaitsForTheWindow(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.PageImage = redPicture(t, 8, 8)
	a.loadPageImage()
	if !a.pageImg.loading.IsZero() {
		t.Error("began to load with no window to hand the picture to")
	}
}
