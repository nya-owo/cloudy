package app

import (
	"fmt"
	"math"

	"github.com/egoist/mygo/ui"
)

type sceneDebris struct {
	kind                  int
	x, y, size, vx, vy, r float64
	ring                  ui.Path
}

type sceneDebrisKey float64

func init() {
	sceneDraw[setGrid] = (*sceneG).drawGrid
	sceneDraw[setDebris] = (*sceneG).drawDebris
	sceneDraw[setProgress] = (*sceneG).drawProgress
}

func (g *sceneG) debris(seed float64) *[26]sceneDebris {
	return sceneCached(g, sceneDebrisKey(seed), func() *[26]sceneDebris { return g.makeDebris(seed) })
}

func (g *sceneG) makeDebris(seed float64) *[26]sceneDebris {
	a := new([26]sceneDebris)
	for i := range a {
		r := func(o float64) float64 { return rnd(seed*7+float64(i), o) }
		kind := int(r(1) * 8)
		limit, rot := 28.0, 0.0
		if kind < 2 {
			limit = min(g.W, g.H) * 0.26
			if r(7) >= 0.7 {
				rot = (r(7) - 0.5) * 0.6
			}
		}
		a[i] = sceneDebris{kind: kind, x: r(2) * g.W, y: r(3) * g.H, size: mix(10, limit, r(4)), vx: (r(5) - 0.5) * 8, vy: (r(6) - 0.5) * 6, r: rot}
	}
	return a
}

func (g *sceneG) debrisField(s *sceneShot, ink ui.Color) {
	a := g.debris(s.seed)
	dt, pulse := g.t-s.t0, g.pulse()
	dr := g.drift()
	move := dt * dr
	k := min(0.9, pace(s)*0.6) / float64(len(a))
	for i, p := range a {
		e := 1.0
		if !g.still {
			e = eoc((dt - float64(i)*k) / 0.4)
		}
		if e <= 0 {
			continue
		}
		z, alpha, rot := p.size*(0.6+0.4*e), 0.8, p.r
		if p.kind < 2 {
			alpha = 0.55
			rot += math.Sin(g.t*0.33+float64(i)) * 0.02 * dr
		}
		g.in(sim{x: p.x + p.vx*move, y: p.y + p.vy*move, r: rot, s: 1}, func() {
			c := ink.Alpha(f32(e * alpha))
			h := z * 0.3
			switch p.kind {
			case 0, 1:
				g.boxStroke(-z/2, -z/2, z, z, 1.4, c)
				g.rect(z/2-4, -z/2+4, 3, 3, c)
			case 2, 3:
				d := z * (1 + pulse*0.35) * 0.2
				g.rect(-d, -d, 2*d, 2*d, c)
			case 4:
				g.segment(-h, -h, h, h, 1.4, c)
				g.segment(h, -h, -h, h, 1.4, c)
			case 5:
				g.line(-h, 0, h, 0, 1.4, c)
				g.line(0, -h, 0, h, 1.4, c)
			case 6:
				path := &a[i].ring
				path.Reset().Circle(0, 0, f32(z*0.9)).Dash(0, 3, 4).Cap(ui.ButtCap)
				g.p.StrokePath(path, 1.4, g.col(c))
			default:
				for x := range 3 {
					for y := range 3 {
						g.rect(float64(x)*6-6, float64(y)*6-6, 1.6, 1.6, c)
					}
				}
			}
		})
	}
}

// drawDebris is 碎屑场: floating marks and a pale plate across the words.
func (g *sceneG) drawDebris(si int) {
	W, H, t := g.W, g.H, g.t
	txt, inv, plate := ui.Hex("#f1f0ea"), ui.Hex("#131418"), ui.Hex("#e9e8e2")
	g.fillBg(inv)
	g.drawShots(si, func(s *sceneShot, L *sceneLayout, xf shotXf, par [2]float64) []scenePan {
		flow := g.fl(s, 1, xf)
		g.in(flow, func() { g.debrisField(s, plate) })
		g.wmark(s, xf, plate, 0.09)
		e := g.stag(s, 0.02, 0.35)
		if L == nil || e <= 0 {
			return nil
		}
		f := flow.of(L.frame())
		ph, dr := rnd(s.seed, 23)*6, g.drift()
		var p scenePan
		switch s.idx % 3 {
		case 0:
			x := mix(L.x0, L.x1, 0.38+rnd(s.seed, 24)*0.24) + math.Sin(t*0.7+ph)*L.f*0.18*dr
			w := W * 1.3 * e
			if rnd(s.seed, 25) <= 0.5 {
				x -= w
			}
			p = pan(f, x, L.y0-L.bh()*0.55, w, L.bh()*2.1, 0)
		case 1:
			w := max(L.f*1.2, L.bw()*0.26)
			x := mix(L.x0, L.x1, 0.3+rnd(s.seed, 24)*0.4) + math.Sin(t*0.6+ph)*L.f*0.22*dr
			h := H * 1.6 * e
			p = pan(f, x-w/2, L.bcy()-h/2, w, h, 0)
		default:
			z := max(L.bw(), L.bh()) * 1.05 * e
			f = f.of(sim{x: L.bcx() + z*0.5, y: L.bcy() + z*0.42, r: s.lean * (0.38 + math.Sin(t*0.4+ph)*0.05*dr), s: 1})
			p = pan(f, -z/2, -z/2, z, z, 0)
		}
		g.fillPan(p, plate)
		g.heroFrame(setDebris, s, false, g.pal.a, par)
		return []scenePan{p}
	}, func(s *sceneShot, L *sceneLayout, inverse bool, par [2]float64) {
		c, hero := txt, g.pal.a
		if inverse {
			c, hero = inv, hero.Mix(black, 0.5)
		}
		g.drawLine(s, L, setDebris, c, hero, g.pal.a, par)
	}, txt)
	g.vignette(0.55, black)
}

// drawGrid is 透视网格: a moving floor and wire shapes under a light plate.
func (g *sceneG) drawGrid(si int) {
	W, H, t, dr := g.W, g.H, g.t, g.drift()
	txt, inv, ground := ui.Hex("#f2f2ff"), ui.Hex("#0b0b14"), ui.Hex("#07070e")
	neon, hor := g.pal.slab.Mix(white, 0.2), H*0.64
	g.p.FillGradient(ui.Rect{X: f32(-W * 0.15), Y: f32(-H * 0.15), W: f32(W * 1.3), H: f32(H * 1.3)}, ui.LinearGradient{
		Angle: 180, Stops: []ui.GradientStop{
			{Color: g.col(ground), At: 0.15 / 1.3},
			{Color: g.col(g.pal.ink.Mix(ground, 0.55)), At: 0.79 / 1.3},
			{Color: g.col(ground), At: 1.15 / 1.3},
		},
	}, 0)
	var mountains ui.Path
	mountains.MoveTo(-10, f32(hor))
	for x := 0.0; x <= W+20; x += W / 14 {
		mountains.LineTo(f32(x), f32(hor-rnd(math.Round(x), 3)*H*0.12))
	}
	g.p.StrokePath(mountains.Cap(ui.ButtCap), 1, g.col(neon.Alpha(0.35)))
	ph := math.Mod(t/sceneBeat*0.5*dr, 1)
	for k := range 14 {
		d := (float64(k) + ph) / 14
		y := hor + (H*1.1-hor)*d*d
		g.line(-W*0.2, y, W*1.2, y, 1.2, neon.Alpha(f32(0.15+0.6*d)))
	}
	for i := -12; i <= 12; i++ {
		g.segment(W/2+float64(i)*W*0.02, hor, W/2+float64(i)*W*0.16, H*1.15, 1.2, neon.Alpha(0.4))
	}
	g.rect(-W*0.15, hor-1, W*1.3, 2, g.pal.b.Alpha(0.9))
	g.drawShots(si, func(s *sceneShot, L *sceneLayout, xf shotXf, par [2]float64) []scenePan {
		flow := g.fl(s, 1, xf)
		g.in(flow, func() { g.gridFigures(s, neon.Alpha(0.7)) })
		e := g.stag(s, 0.02, 0.35)
		if L == nil || e <= 0 {
			return nil
		}
		f, ph := flow.of(L.frame()), rnd(s.seed, 56)*6
		var p scenePan
		switch s.idx % 3 {
		case 0:
			x := mix(L.x0, L.x1, 0.45+rnd(s.seed, 57)*0.2) + math.Sin(t*0.6+ph)*L.f*0.2*dr
			p = pan(f, x, L.y0-L.bh()*0.45, W*1.2*e, L.bh()*1.9, 0)
		case 1:
			y := mix(L.y0, L.y1, 0.2) + (0.5+0.5*math.Sin(t*1.1+ph))*L.bh()*0.7*dr
			p = pan(f, -W*0.7*e, y, W*1.4*e, L.bh()*0.36, 0)
		default:
			// The plate leans along the original shear's long edge.
			w, h := L.bw()*0.7*e, L.bh()*1.5
			f = f.of(sim{x: L.bcx() + L.bw()*0.2, y: L.bcy(), r: s.lean * math.Atan(0.35), s: 1})
			p = pan(f, -w/2, -h/2, w, h, 0)
		}
		g.fillPan(p, neon)
		g.heroFrame(setGrid, s, false, g.pal.a, par)
		return []scenePan{p}
	}, func(s *sceneShot, L *sceneLayout, inverse bool, par [2]float64) {
		c, hero := txt, g.pal.a
		if inverse {
			c, hero = inv, inv
		}
		g.drawLine(s, L, setGrid, c, hero, g.pal.a, par)
	}, txt)
	g.vignette(0.5, black)
}

func (g *sceneG) gridFigures(s *sceneShot, c ui.Color) {
	for i := range 4 {
		j := float64(i)
		q := g.stag(s, j*0.08, 0.4)
		if q <= 0 {
			continue
		}
		r := func(o float64) float64 { return rnd(s.seed*9+j, o) }
		x, y := g.W*(0.1+r(1)*0.8), g.H*(0.1+r(2)*0.45)
		z := min(g.W, g.H) * mix(0.05, 0.11, r(3)) * q
		a := g.t*(r(4)-0.5)*1.2*g.drift() + r(5)*6
		g.in(sim{x: x, y: y, r: a, s: 1}, func() {
			if i%2 != 0 {
				g.boxStroke(-z/2, -z/2, z, z, 1.3, c)
				g.boxStroke(-z/4, -z*0.75, z, z, 1.3, c)
				for _, x := range [2]float64{-z / 2, z / 2} {
					for _, y := range [2]float64{-z / 2, z / 2} {
						g.segment(x, y, x+z*0.25, y-z*0.25, 1.3, c)
					}
				}
			} else {
				var path ui.Path
				ellipseArc(&path, z*0.7, z*0.25, 2*math.Pi)
				path.Close()
				ellipseArc(&path, z*0.25, z*0.7, 2*math.Pi)
				g.p.StrokePath(path.Close(), 1.3, g.col(c))
			}
		})
	}
}

// hud draws changing digits from the plan's glyphs without keeping a
// new layout for every clock reading.
func (g *sceneG) hud(s string, size, x, y float64, right bool, c ui.Color) {
	scale := size / sceneRef
	if right {
		for _, r := range s {
			x -= g.plan.text(string(r)).w * scale
		}
	}
	for _, r := range s {
		ch := g.plan.text(string(r))
		w := ch.w * scale
		g.word(ch, size, x+w/2, y, 0, 1, c)
		x += w
	}
}

// drawProgress is 进度: a clock and a ruler over the words, with a
// stepped gauge for the current section at the left.
func (g *sceneG) drawProgress(si int) {
	W, H, t, dr := g.W, g.H, g.t, g.drift()
	txt, inv := ui.Hex("#efeee8"), ui.Hex("#0e0e10")
	g.fillBg(inv)
	for y := -4 + math.Mod(t*10*dr, 4); y < H; y += 4 {
		g.rect(0, y, W, 1, white.Alpha(0.025))
	}
	sec := g.plan.secs[si]
	rem := max(0, sec.end-t)
	g.drawShots(si, func(s *sceneShot, L *sceneLayout, xf shotXf, par [2]float64) []scenePan {
		e := g.stag(s, 0, 0.4)
		if e <= 0 {
			return nil
		}
		g.in(g.fl(s, e, xf), func() {
			g.hud(fmt.Sprintf("%02d", int(math.Ceil(rem))), H*0.5, W*0.98, H*(0.3+rnd(s.seed, 41)*0.4), true, txt.Alpha(f32(0.1*e)))
		})
		y := H * 0.7
		if L != nil {
			y = L.cy + L.y1*math.Cos(L.rot) + L.f*0.55
		}
		x0, length := W*0.3, W*0.65*e
		flow := g.fl(s, 1, xf)
		g.in(flow, func() {
			c := txt.Alpha(0.7)
			g.rect(x0, y, length, 1.5, c)
			for i := 0; float64(i)*12 <= length; i++ {
				h := 5.0
				if i%5 == 0 {
					h = 11
				}
				g.rect(x0+float64(i)*12, y, 1.2, h, c)
			}
			size := max(10, W*0.009)
			g.hud(fmt.Sprintf("T-%.2f   SHOT %02d", rem, s.idx+1), size, x0, y+16+size/2, false, c)
		})
		e = g.stag(s, 0.03, 0.35)
		if L == nil || e <= 0 {
			return nil
		}
		f, ph, lx := flow.of(L.frame()), rnd(s.seed, 42)*6, W*0.3-L.cx
		var p scenePan
		switch s.idx % 3 {
		case 0:
			x := mix(L.x0, L.x1, 0.5+rnd(s.seed, 43)*0.15) + math.Sin(t*0.7+ph)*L.f*0.2*dr
			p = pan(f, x, L.y0-L.bh()*0.35, W*e, L.bh()*1.85, 0)
		case 1:
			h := L.bh() * 0.42
			y := L.bcy() + math.Sin(t*0.8+ph)*L.bh()*0.12*dr
			p = pan(f, lx, y-h*0.2, W*0.8*e, h, 0)
		default:
			x := mix(L.x0, L.x1, 0.35+rnd(s.seed, 43)*0.15) + math.Sin(t*0.6+ph)*L.f*0.2*dr
			p = pan(f, lx, L.y0-L.bh()*0.5, max(0, x-lx)*e, L.bh()*1.8, 0)
		}
		g.fillPan(p, g.pal.b)
		g.heroFrame(setProgress, s, true, txt, par)
		return []scenePan{p}
	}, func(s *sceneShot, L *sceneLayout, inverse bool, par [2]float64) {
		c, accent := txt, g.pal.b
		if inverse {
			c, accent = inv, inv
		}
		g.drawLine(s, L, setProgress, c, c, accent, par)
	}, txt)
	g.progressGauge(sec, txt)
	g.vignette(0.5, black)
}

func (g *sceneG) progressGauge(sec sceneSection, txt ui.Color) {
	W, H := g.W, g.H
	pad := min(0.4, (sec.end-sec.start)/4)
	start, end := sec.start+pad, sec.end-pad
	pr := clamp((g.t-start)/max(end-start, 0.001), 0, 1)
	fill := math.Floor(pr*50) / 50
	x, w, top, h := W*0.13, max(26, W*0.045), H*0.18, H*0.64
	height := max(0, h-8) * fill
	y := top + h - height - 4
	g.boxStroke(x, top, w, h, 2, txt)
	g.rect(x+4, y, w-8, height, g.pal.b)
	for i := 0; i <= 20; i++ {
		length, a := 7.0, float32(0.4)
		if i%5 == 0 {
			length, a = 15, 0.9
		}
		g.rect(x+w+6, top+h*float64(i)/20, length, 1.5, txt.Alpha(a))
	}
	var pointer ui.Path
	pointer.MoveTo(f32(x-8), f32(y)).LineTo(f32(x-20), f32(y-7)).LineTo(f32(x-20), f32(y+7)).Close()
	g.p.FillPath(&pointer, g.col(txt))
	size := max(14, H*0.05)
	px, py := x+w+24, y
	if W < 640 {
		px, py = x, top+h+10+size/2
	}
	g.hud(fmt.Sprintf("%3d%%", int(math.Round(fill*100))), size, px, py, false, txt)
}
