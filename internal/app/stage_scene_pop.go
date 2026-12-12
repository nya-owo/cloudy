package app

import (
	"math"

	"github.com/egoist/mygo/ui"
)

// splitLine is the dividing line through a point in the shot's words.
func init() {
	sceneDraw[setSplit] = (*sceneG).drawSplit
	sceneDraw[setPop] = (*sceneG).drawPop
	sceneDraw[setFull] = (*sceneG).drawFull
}

func (g *sceneG) splitLine(s *sceneShot) sim {
	if s.bridge || len(s.words) == 0 {
		return sim{x: g.W * 0.5, y: g.H * 0.5, r: 0.12, s: 1}
	}
	L := g.layout(s, setSplit)
	r := rnd(s.seed, 59)
	a := (r - 0.5) * 0.3
	switch s.idx % 3 {
	case 1:
		a = -0.6
		if r > 0.5 {
			a = 0.6
		}
	case 2:
		a = math.Pi/2 + (r-0.5)*0.2
	}
	a += math.Sin(g.t*0.35+rnd(s.seed, 58)*6) * 0.06 * g.drift()
	x := mix(L.x0, L.x1, 0.42+rnd(s.seed, 60)*0.16)
	return L.frame().of(sim{x: x, y: L.bcy(), r: a, s: 1})
}

// drawSplit is 双色劈屏: both shots share a moving line between two colors.
func (g *sceneG) drawSplit(si int) {
	W, H := g.W, g.H
	a, b := g.pal.bg, g.pal.ink
	g.fillBg(a)
	g.grain(0.05)
	cur, _, prev := g.shotState(si)
	ln := g.splitLine(cur)
	if prev != nil {
		old := g.splitLine(prev)
		q := eio((g.t - cur.at) / prev.hd)
		d := ln.r - old.r
		ln = sim{x: mix(old.x, ln.x, q), y: mix(old.y, ln.y, q), r: old.r + math.Atan2(math.Sin(d), math.Cos(d))*q, s: 1}
	}
	d := math.Hypot(W, H) * 1.3
	sweep := 0.0
	if si == 0 && !g.still {
		sweep = (1 - eio((g.t-g.plan.secs[si].start)/0.5)) * d
	}
	plane := pan(ln, sweep, -d, d*2, d*2, 0)
	g.fillPan(plane, b)
	g.in(ln, func() { g.rect(sweep-1.5, -d, 3, d*2, g.pal.slab) })
	g.drawShots(si, func(s *sceneShot, L *sceneLayout, xf shotXf, _ [2]float64) []scenePan {
		if e := g.stag(s, 0, 0.4); e > 0 {
			g.in(g.fl(s, 1, xf), func() {
				for i := range 12 {
					r := func(o float64) float64 { return rnd(s.seed*4+float64(i), o) }
					c := a
					if i%2 != 0 {
						c = b
					}
					g.circle(W*r(1), H*r(2), mix(2, 6, r(3)), c.Alpha(f32(0.5*e)))
				}
			})
		}
		if L == nil {
			return nil
		}
		// The plane stays on the stage as each shot moves underneath it.
		p := plane
		p.f = g.shotFrame(s, xf).inv().of(plane.f)
		return []scenePan{p}
	}, func(s *sceneShot, L *sceneLayout, inverse bool, par [2]float64) {
		c := b
		if inverse {
			c = a
		}
		g.drawLine(s, L, setSplit, c, c, g.pal.slab, par)
	}, b)
}

// A sceneRay is a ray of 波普's burst: its angle, its half width in
// radians at the rim, and how far out it starts, in the burst's base.
type sceneRay struct{ angle, w, reach float64 }

type sceneRaysKey float64

func (g *sceneG) popRays(seed float64) *[64]sceneRay {
	return sceneCached(g, sceneRaysKey(seed), func() *[64]sceneRay {
		a := new([64]sceneRay)
		for i := range a {
			j := float64(i)
			a[i] = sceneRay{j/64*math.Pi*2 + rnd(seed, j)*0.04, 0.004 + rnd(seed, j+70)*0.012, 1 + rnd(seed, j+140)*0.5}
		}
		return a
	})
}

// sceneWedge is a ray's shape, rayLen long and rayHalf wide each way at
// its end, which every ray stretches: the burst is filled from one small
// mask, where a path of all its rays would take one as big as the stage.
var sceneWedge = func() *ui.Path {
	var p ui.Path
	p.MoveTo(0, 0).LineTo(rayLen, -rayHalf).LineTo(rayLen, rayHalf).Close()
	return &p
}()

const rayLen, rayHalf = 256, 24

// drawRays draws the burst of rays from base out past rim.
func (g *sceneG) drawRays(rays *[64]sceneRay, base, rim float64, c ui.Color) {
	for _, r := range rays {
		inner := base * r.reach
		l := rim*math.Cos(r.w) - inner
		if l <= 0 {
			continue
		}
		t := ui.Scaling(f32(l/rayLen), f32(rim*math.Sin(r.w)/rayHalf)).Then(ui.Translation(f32(inner), 0)).Then(ui.Rotation(f32(r.angle * 180 / math.Pi)))
		g.p.Transform(t, 0, 0, func() { g.p.FillPath(sceneWedge, g.col(c)) })
	}
}

// comicPanel puts a white border behind the black panel's edge.
func (g *sceneG) comicPanel(p scenePan, ink ui.Color) {
	g.in(p.f, func() {
		r := p.r
		g.boxStroke(float64(r.X), float64(r.Y), float64(r.W), float64(r.H), 10, white)
	})
	g.fillPan(p, ink)
}

// drawPop is 波普放射线: pulsing halftone dots, rotating rays and comic panels.
func (g *sceneG) drawPop(si int) {
	W, H, t, dr := g.W, g.H, g.t, g.drift()
	ink, bg := ui.Hex("#111111"), g.pal.bg
	g.fillBg(bg)
	dots, pulse := g.sp.dotsBitmaps(W, H), g.pulse()
	dw, dh := dots[0].Size()
	g.image(dots[0], ui.Rect{}, 0, 0, float64(dw), float64(dh), false, ink.Alpha(f32(0.12*(1-pulse))))
	if pulse > 0.01 {
		g.image(dots[1], ui.Rect{}, 0, 0, float64(dw), float64(dh), false, ink.Alpha(f32(0.12*pulse)))
	}
	g.drawShots(si, func(s *sceneShot, L *sceneLayout, xf shotXf, _ [2]float64) []scenePan {
		x, y, base := W/2, H/2, min(W, H)*0.2
		if L != nil {
			x, y, base = L.cx, L.cy, max(L.bw(), L.bh())*0.62
		}
		flow := g.fl(s, 1, xf)
		if e := g.stag(s, 0, 0.3); e > 0 {
			f := flow.of(sim{x: x, y: y, r: t*0.12*dr + rnd(s.seed, 61)*6, s: 1})
			// They fade in rather than grow.
			g.in(f, func() { g.drawRays(g.popRays(s.seed), base, math.Hypot(W, H), ink.Alpha(f32(0.55*e))) })
		}
		e := g.stag(s, 0.02, 0.35)
		if L == nil || e <= 0 {
			return nil
		}
		f, ph := flow.of(L.frame()), rnd(s.seed, 62)*6
		var p scenePan
		switch s.idx % 3 {
		case 0:
			x := L.bcx() + math.Sin(t*0.6+ph)*L.f*0.2*dr
			f = f.of(sim{x: x, y: L.bcy(), r: 0.32 * s.lean, s: 1})
			p = pan(f, 0, -H, W*1.4*e, H*2, 0)
		case 1:
			// The star is drawn at a size of its own and scaled to the
			// shot's, and grows by its scale: its masks stay small and the
			// same throughout.
			const r = 280.0
			k := max(L.bw()*0.36, L.bh()*0.95) / r
			f = f.of(sim{x: L.x1 - L.bw()*0.18, y: L.bcy() - L.bh()*0.15, r: t*0.2*dr + ph, s: e * k})
			const n = 28
			var star ui.Path
			star.MoveTo(f32(r*(1+rnd(s.seed, 0)*0.18)), 0)
			for i := 1; i < n; i++ {
				a, reach := float64(i)/n*math.Pi*2, r*0.62
				if i%2 == 0 {
					reach = r * (1 + rnd(s.seed, float64(i))*0.18)
				}
				star.LineTo(f32(math.Cos(a)*reach), f32(math.Sin(a)*reach))
			}
			star.Close().Join(ui.MiterJoin).MiterLimit(10)
			g.in(f, func() {
				g.p.StrokePath(&star, f32(10/k), g.col(white))
				g.p.FillPath(&star, g.col(ink))
			})
			core := r * 0.62
			return []scenePan{pan(f, -core, -core, core*2, core*2, core)}
		default:
			y := mix(L.y0, L.y1, 0.55) + math.Sin(t*0.7+ph)*L.bh()*0.08*dr
			p = pan(f, -W*1.2, y, W*2.4, H*e, 0)
		}
		g.comicPanel(p, ink)
		return []scenePan{p}
	}, func(s *sceneShot, L *sceneLayout, inverse bool, par [2]float64) {
		c, hero, accent := ink, g.pal.b.Mix(black, 0.55), g.pal.b
		if inverse {
			c, hero, accent = white, bg, bg
		}
		g.drawLine(s, L, setPop, c, hero, accent, par)
	}, ink)
}

// slabScheme inverts the colors for the section's second line.
func slabScheme(s *sceneShot) bool {
	return s != nil && !s.bridge && s.lidx == 1
}

// slabShape draws a growing slab with a slanted tip and returns the
// rectangular body through which the words can be redrawn.
func (g *sceneG) slabShape(f sim, h, e, tip float64, c ui.Color) scenePan {
	// It slides in from beyond the stage's edge rather than grows: a
	// path that keeps its shape is filled from a mask made once.
	length := math.Hypot(g.W, g.H) * 1.3
	x0, x1 := -length/2, length/2
	f = f.of(simT((e-1)*length, 0))
	if e > 0 {
		var path ui.Path
		path.MoveTo(f32(x0), f32(-h/2)).LineTo(f32(x1+tip), f32(-h/2)).
			LineTo(f32(x1), f32(h/2)).LineTo(f32(x0), f32(h/2)).Close()
		g.in(f, func() { g.p.FillPath(&path, g.col(c)) })
	}
	return pan(f, x0, -h/2, x1-x0, h, 0)
}

func (g *sceneG) slabInterlude(si int, ink ui.Color) {
	W, H := g.W, g.H
	v := g.t - g.plan.secs[si].start
	text := "AGAIN"
	if si == 2 {
		text = "CHORUS"
	}
	g.word(g.plan.text(text), min(H*0.42, W*0.2), W*(0.56-v*0.025*g.drift()), H*0.5, 0, 1, ink.Alpha(0.23))
	e := 1.0
	if !g.still {
		e = eoc((v - 0.3) / 0.6)
	}
	g.slabShape(sim{x: W / 2, y: H * 0.5, r: -0.32, s: 1}, H*0.12, e, H*0.06, g.pal.slab)
}

// drawFull is 满屏: bands cross the words, and a wipe changes the
// colors between lines.
func (g *sceneG) drawFull(si int) {
	cur, last, _ := g.shotState(si)
	newScheme, oldScheme := slabScheme(cur), slabScheme(last)
	u := g.t - cur.at
	if last == nil || newScheme == oldScheme || u >= 0.45 || g.still {
		g.renderFull(si, cur, newScheme)
		return
	}
	W, H := g.W, g.H
	g.renderFull(si, cur, oldScheme)
	// A straight wipe, from the left or the right line by line: a turned
	// one would cut the whole set through a mask made again each frame.
	x := mix(0, W+14, eio(u/0.45))
	at, edge := 0.0, x-12
	if cur.idx%2 != 0 {
		at, edge = W-x, W-x
	}
	g.p.Clip(ui.Rect{X: f32(at), W: f32(x), H: f32(H)}, 0, func() {
		g.renderFull(si, cur, newScheme)
	})
	c := g.pal.bg
	if !newScheme {
		c = g.pal.ink
	}
	g.rect(edge, 0, 12, H, c)
}

func (g *sceneG) renderFull(si int, cur *sceneShot, inverse bool) {
	W, H, t, dr := g.W, g.H, g.t, g.drift()
	bg, ink := g.pal.bg, g.pal.ink
	if inverse {
		bg, ink = ink, bg
	}
	shake := 0.0
	if cur.main && !g.still && g.beat > 0 {
		u := t - cur.words[cur.hero].start
		if u >= 0 && u < 0.05 {
			bg, ink = ink, bg
		} else if u >= 0.05 && u < 0.25 {
			d := u - 0.05
			shake = math.Sin(d*70) * 7 * math.Exp(-d*16) * g.beat
		}
	}
	g.fillBg(bg)
	g.grain(0.06)
	breath := 1 + g.pulse()*0.04
	for i := range 3 {
		r := func(o float64) float64 { return rnd(77+float64(i), o) }
		g.circle(r(1)*W+math.Sin(t*0.4+float64(i))*20*dr, r(2)*H, min(W, H)*(0.18+r(3)*0.14)*breath, ink.Alpha(0.07))
	}
	g.drawShots(si, func(s *sceneShot, L *sceneLayout, xf shotXf, par [2]float64) []scenePan {
		if L == nil {
			g.slabInterlude(si, ink)
			return nil
		}
		h, a, side := max(L.f*1.25, H*0.18), L.rot, 1.0
		if s.idx%2 != 0 {
			side = -1
		}
		if a == 0 {
			a = -0.32
			if side < 0 {
				a = 0.3
			}
		}
		e, small := 1.0, 1.0
		if !g.still {
			e, small = eoc((t-s.at)/0.4), eoc((t-s.at-0.08)/0.45)
		}
		f := g.fl(s, 1, xf).of(sim{x: L.cx, y: L.cy, r: a, s: 1})
		g.slabShape(f.of(simT(0, -side*h*0.66)), h*0.16, small, h*0.08, g.pal.slab)
		off := side*h*0.3 + math.Sin(t*0.8+rnd(s.seed, 29)*6)*h*0.12*dr + shake
		p := g.slabShape(f.of(simT(0, off)), h, e, h*0.5, ink)
		g.slabBurst(s, L)
		g.heroFrame(setFull, s, true, g.pal.b, par)
		if e <= 0 {
			return nil
		}
		return []scenePan{p}
	}, func(s *sceneShot, L *sceneLayout, inside bool, par [2]float64) {
		c, accent := ink, g.pal.b
		if inside {
			c = bg
		}
		if sceneEntries[setFull][s.idx%3] == enMask {
			accent = white
			if inverse {
				accent = g.pal.slab
			}
		}
		g.drawLine(s, L, setFull, c, c, accent, par)
	}, ink)
	g.fullViewfinder(cur, ink)
}

func (g *sceneG) slabBurst(s *sceneShot, L *sceneLayout) {
	q := (g.t - s.words[s.hero].start - 0.13) / 0.5
	x, y, w, h, ok := L.heroBox()
	if g.still || !ok || q <= 0 || q >= 1 {
		return
	}
	g.in(L.frame(), func() {
		x, y := x+w/2, y+h/2
		r := max(w, h) * 0.62
		r0 := r * (1 + eoc(q)*0.25)
		r1 := r0 + r*0.22
		c := g.pal.b.Alpha(f32(1 - q))
		for i := range 16 {
			sn, cs := math.Sincos(float64(i) / 16 * math.Pi * 2)
			g.segment(x+cs*r0, y+sn*r0, x+cs*r1, y+sn*r1, 3, c)
		}
	})
}

func (g *sceneG) fullViewfinder(cur *sceneShot, ink ui.Color) {
	W, H := g.W, g.H
	m, b := min(W, H)*0.06, min(W, H)*0.07
	for _, sx := range [2]float64{1, -1} {
		for _, sy := range [2]float64{1, -1} {
			x, y := m, m
			if sx < 0 {
				x = W - m
			}
			if sy < 0 {
				y = H - m
			}
			g.line(x, y+sy*b, x, y, 2, ink)
			g.line(x, y, x+sx*b, y, 2, ink)
		}
	}
	fs := max(11, W*0.011)
	if !cur.bridge && (g.still || int(math.Floor(g.t*1.6))%2 == 0) {
		g.circle(m+b*0.5, m+b*0.55, fs*0.35, ui.Hex("#e8322b"))
	}
	x, y := W-m-b*0.5-fs*2.6, m+b*0.55-fs*0.45
	g.boxStroke(x, y, fs*2.2, fs*0.9, 2, ink)
	g.rect(x+3, y+3, fs*1.4, fs*0.9-6, ink)
}
