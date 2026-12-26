package app

import (
	"embed"
	"sync"

	mygostyle "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// The background cards and the CPU-only still preview are pre-rendered from
// the real scene shaders at a small size and embedded in the executable.
// Drawing them is a plain bitmap blit, so opening the page never compiles or
// runs a shader on the UI thread, while every card still shows the actual
// scene instead of a crude approximation.
//
//go:embed scene_thumbs/*.png
var sceneThumbAssets embed.FS

var sceneThumbCache = struct {
	sync.Mutex
	m map[string]*ui.Bitmap
}{m: map[string]*ui.Bitmap{}}

func sceneThumbBitmap(name string) *ui.Bitmap {
	sceneThumbCache.Lock()
	defer sceneThumbCache.Unlock()
	if b, ok := sceneThumbCache.m[name]; ok {
		return b
	}
	data, err := sceneThumbAssets.ReadFile("scene_thumbs/" + name + ".png")
	if err != nil {
		sceneThumbCache.m[name] = nil
		return nil
	}
	b, err := ui.DecodeBitmap(data)
	if err != nil {
		b = nil
	}
	sceneThumbCache.m[name] = b
	return b
}

func sceneThumbKey(id string) string {
	if id == "" {
		return "smoke"
	}
	return id
}

// drawSceneCard paints the card of backdrop id. own says the scene keeps its
// own palette (not the cover's), so its colored still is exact. Otherwise a
// grayscale luminance mask rendered from the same shader is tinted with the
// scene's highlight color over its deep gradient, so cover colors still show.
func drawSceneCard(p *ui.Painter, r ui.Rect, id string, tint mygostyle.Color, still, own bool) {
	if still {
		drawBackdrop(p, r, nil, tint)
		return
	}
	key := sceneThumbKey(id)
	if own {
		if b := sceneThumbBitmap(key); b != nil {
			p.ImageRegion(b, ui.Rect{}, r, ui.ImageOptions{})
			return
		}
	}
	sc := backdropSceneOf(id)
	top, light := fogColors(tint)
	deep, a, b, c := top, light, light, light
	if sc != nil && sc.colors != nil {
		deep, a, b, c = sceneColors(sc, tint)
	}
	p.FillGradient(r, ui.LinearGradient{Angle: 180, Oklab: true, Stops: []ui.GradientStop{
		{Color: deep, At: 0}, {Color: a, At: 1},
	}}, 0)
	if mask := sceneThumbBitmap(key + "_mask"); mask != nil {
		p.ImageRegion(mask, ui.Rect{}, r, ui.ImageOptions{Tint: c})
		p.ImageRegion(mask, ui.Rect{}, r, ui.ImageOptions{Tint: b.Alpha(0.35)})
		return
	}
	p.FillGradient(r, ui.LinearGradient{Angle: 0, Stops: []ui.GradientStop{
		{Color: mygostyle.RGBA(0, 0, 0, 0), At: 0.4}, {Color: c.Alpha(0.25), At: 1},
	}}, 0)
}

// drawSceneStill paints the still picture of backdrop id in r, covering it
// from the embedded card art: the CPU preview's stand-in for the live scene.
func drawSceneStill(p *ui.Painter, r ui.Rect, id string, tint mygostyle.Color, still, own bool, radius float32) {
	if still {
		drawBackdrop(p, r, nil, tint)
		return
	}
	key := sceneThumbKey(id)
	sc := backdropSceneOf(id)
	top, light := fogColors(tint)
	deep, a, b, c := top, light, light, light
	if sc != nil && sc.colors != nil {
		deep, a, b, c = sceneColors(sc, tint)
	}
	p.FillGradient(r, ui.LinearGradient{Angle: 180, Oklab: true, Stops: []ui.GradientStop{
		{Color: deep, At: 0}, {Color: a, At: 1},
	}}, 0)
	clip := func(fn func()) {
		if radius > 0 {
			p.Clip(r, radius, fn)
		} else {
			fn()
		}
	}
	if own {
		if b := sceneThumbBitmap(key); b != nil {
			dst := coverRect(r, 360, 120)
			clip(func() { p.ImageRegion(b, ui.Rect{}, dst, ui.ImageOptions{}) })
			return
		}
	}
	if mask := sceneThumbBitmap(key + "_mask"); mask != nil {
		dst := coverRect(r, 360, 120)
		clip(func() {
			p.ImageRegion(mask, ui.Rect{}, dst, ui.ImageOptions{Tint: c})
			p.ImageRegion(mask, ui.Rect{}, dst, ui.ImageOptions{Tint: b.Alpha(0.35)})
		})
	}
}