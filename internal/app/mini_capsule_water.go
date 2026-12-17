package app

import (
	"fmt"
	"math"
	"time"

	"github.com/egoist/mygo/ui"
)

// Liquid-glass volume overlay for the taskbar capsule, modeled on Melos's
// CapsuleWaterPhysics & CapsuleVolumeWaterOverlay (github.com/Yourkaikai/Melos):
// scrolling the wheel over the capsule cross-fades the media controls out into
// a blown-glass vessel whose crystal water level rises and sloshes from bottom
// to top with a luminous meniscus, floor caustics, speaker icon, etched hairline
// divider, and tabular percentage readout, then dissolves cleanly back after
// scrolling stops.

const (
	waterHoldSeconds   = 1.45
	waterMediaExitSec  = 0.105
	waterMediaEnterSec = 0.265
	waterShellEnterSec = 0.165
	waterShellExitSec  = 0.245
	waterUIEnterSec    = 0.145
	waterUIExitSec     = 0.135
	waterRippleLifeSec = 0.68
	waterMaxRipples    = 5
	waterSamples       = 96
)

type waterRipple struct {
	progress float64
	dir      float64 // +1 rising crest, -1 receding trough
	strength float64
	active   bool
}

type capsuleWaterState struct {
	active        bool
	entering      bool
	reduced       bool
	lastAt        time.Time
	holdRemaining float64

	// Four choreographed presence channels (0..1) so media text and volume
	// digits never ghost over one another.
	media float64 // 1 = normal media visible, 0 = tucked away
	shell float64 // 0..1 blown-glass cavity and rim
	water float64 // 0..1 crystal water body & meniscus
	ui    float64 // 0..1 speaker icon, divider, readout

	// Spring-damped liquid level (0..1) and slosh dynamics.
	targetFill  float64
	fill        float64
	fillVel     float64
	sloshPhase  float64
	sloshEnergy float64
	tilt        float64
	tiltVel     float64
	lastDir     int
	lastPercent int
	digitKick   float64 // subtle vertical roll impulse on digit change

	ripples [waterMaxRipples]waterRipple
	frontY  [waterSamples + 1]float32
	rearY   [waterSamples + 1]float32
}

// trigger starts or extends the liquid volume session for volume v (0..1).
func (w *capsuleWaterState) trigger(v float64, dir int, now time.Time, reduced bool) {
	v = max(0, min(1, v))
	pct := int(v*100 + 0.5)
	if !w.active {
		w.media = 1
		w.shell, w.water, w.ui = 0, 0, 0
		w.fill = v
		w.fillVel = 0
		w.sloshEnergy = 0
		w.tilt, w.tiltVel = 0, 0
		w.lastPercent = pct
	}
	w.active = true
	w.entering = true
	w.reduced = reduced
	w.holdRemaining = waterHoldSeconds
	w.targetFill = v
	w.lastDir = dir
	if w.lastAt.IsZero() {
		w.lastAt = now
	}
	if pct != w.lastPercent {
		sign := 1.0
		if pct < w.lastPercent {
			sign = -1.0
		}
		w.digitKick = sign
		w.lastPercent = pct
	}
	if reduced {
		w.media, w.shell, w.water, w.ui = 0, 1, 1, 1
		w.fill = v
		w.fillVel, w.sloshEnergy, w.tilt, w.tiltVel, w.digitKick = 0, 0, 0, 0, 0
		return
	}
	if dir != 0 {
		w.sloshEnergy = min(1.0, w.sloshEnergy+0.34)
		w.tiltVel += float64(dir) * 2.4
		w.spawnRipple(float64(dir), 0.75)
	}
}

func (w *capsuleWaterState) spawnRipple(dir, strength float64) {
	slot := 0
	best := -1.0
	for i := range w.ripples {
		if !w.ripples[i].active {
			slot = i
			break
		}
		if w.ripples[i].progress > best {
			best = w.ripples[i].progress
			slot = i
		}
	}
	w.ripples[slot] = waterRipple{progress: 0, dir: dir, strength: strength, active: true}
}

// step advances the four transition channels and liquid physics to now, and
// reports whether the overlay is still visible or animating.
func (w *capsuleWaterState) step(now time.Time) bool {
	if !w.active {
		w.media = 1
		return false
	}
	dt := now.Sub(w.lastAt).Seconds()
	w.lastAt = now
	if dt < 0 {
		dt = 0
	}
	if dt > 0.05 {
		dt = 0.05
	}
	if w.holdRemaining > 0 {
		w.holdRemaining -= dt
		if w.holdRemaining <= 0 {
			w.holdRemaining = 0
			w.entering = false
		}
	}

	if w.reduced {
		if w.entering {
			w.media, w.shell, w.water, w.ui = 0, 1, 1, 1
			w.fill = w.targetFill
			return true
		}
		w.active = false
		w.media, w.shell, w.water, w.ui = 1, 0, 0, 0
		return false
	}

	// Choreographed four-channel transitions.
	if w.entering {
		w.media = max(0, w.media-dt/waterMediaExitSec)
		w.shell = min(1, w.shell+dt/waterShellEnterSec)
		w.water = min(1, w.water+dt/waterShellEnterSec)
		if w.media < 0.55 {
			w.ui = min(1, w.ui+dt/waterUIEnterSec)
		}
	} else {
		w.ui = max(0, w.ui-dt/waterUIExitSec)
		w.shell = max(0, w.shell-dt/waterShellExitSec)
		w.water = max(0, w.water-dt/waterShellExitSec)
		if w.ui < 0.35 {
			w.media = min(1, w.media+dt/waterMediaEnterSec)
		}
	}

	// Sub-step spring-damped water level and slosh tilt for stability.
	const omega = 15.6
	const zeta = 0.74
	const tiltOmega = 9.2
	const tiltZeta = 0.42
	sub := max(1, int(math.Ceil(dt/0.008)))
	h := dt / float64(sub)
	for range sub {
		acc := omega*omega*(w.targetFill-w.fill) - 2*zeta*omega*w.fillVel
		w.fillVel += acc * h
		w.fill = max(0, min(1, w.fill+w.fillVel*h))

		tAcc := -tiltOmega*tiltOmega*w.tilt - 2*tiltZeta*tiltOmega*w.tiltVel
		w.tiltVel += tAcc * h
		w.tilt = max(-0.4, min(0.4, w.tilt+w.tiltVel*h))
	}

	w.sloshPhase += dt * (5.2 + 2.2*w.sloshEnergy)
	w.sloshEnergy *= math.Exp(-dt * 2.1)
	if w.sloshEnergy < 0.002 {
		w.sloshEnergy = 0
	}
	w.digitKick *= math.Exp(-dt * 18)
	if math.Abs(w.digitKick) < 0.01 {
		w.digitKick = 0
	}

	for i := range w.ripples {
		if !w.ripples[i].active {
			continue
		}
		w.ripples[i].progress += dt / waterRippleLifeSec
		if w.ripples[i].progress >= 1 {
			w.ripples[i].active = false
		}
	}

	if !w.entering && w.shell <= 0.001 && w.water <= 0.001 && w.ui <= 0.001 && w.media >= 0.999 {
		w.active = false
		w.media, w.shell, w.water, w.ui = 1, 0, 0, 0
		return false
	}
	return true
}

// mediaPresence returns the opacity (0..1) of the resting media controls.
func (w *capsuleWaterState) mediaPresence() float32 {
	if !w.active {
		return 1
	}
	return smooth01(float32(w.media))
}

func smooth01(t float32) float32 {
	t = max(0, min(1, t))
	return t * t * (3 - 2*t)
}

// sampleDisp returns the normalized surface displacement at horizontal u (0..1),
// offset by phaseShift for rear vs. front wave parallax.
func (w *capsuleWaterState) sampleDisp(u, phaseShift float64) float64 {
	// Primary slosh tilt + subtle harmonic ripple.
	centered := u*2 - 1
	disp := w.tilt * centered * 0.08
	if w.sloshEnergy > 0.001 {
		env := math.Sin(u * math.Pi)
		disp += w.sloshEnergy * env * (0.048*math.Sin(u*math.Pi*2.5+w.sloshPhase+phaseShift) +
			0.022*math.Sin(u*math.Pi*5.0-w.sloshPhase*1.35+phaseShift*0.7))
	}
	for i := range w.ripples {
		rp := w.ripples[i]
		if !rp.active {
			continue
		}
		dist := math.Abs(u - 0.5)
		front := rp.progress * 0.55
		delta := dist - front
		spread := 0.075 + 0.05*rp.progress
		decay := (1 - rp.progress) * (1 - rp.progress)
		packet := math.Exp(-(delta*delta)/(2*spread*spread)) * math.Cos(delta*26+phaseShift*0.8)
		disp += rp.dir * rp.strength * decay * packet * 0.065
	}
	return disp
}

// drawCapsuleWater paints the blown-glass cavity, bottom-to-top crystal water
// body, luminous double meniscus ribbon, and floor caustic bounce inside r.
func (a *app) drawCapsuleWater(p *ui.Painter, r ui.Rect, st *capsuleWaterState) {
	shellA := smooth01(float32(st.shell))
	waterA := smooth01(float32(st.water))
	if shellA <= 0.002 && waterA <= 0.002 {
		return
	}
	radius := min(26, r.H/2)
	p.Clip(r, radius, func() {
		// 1. Blown-glass cavity backdrop.
		if shellA > 0.002 {
			p.Fill(r, ui.RGBA(8, 10, 15, 0.96*shellA), radius)
			// Top dome inner reflection.
			p.FillGradient(r, ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
				{Color: white.Alpha(0.18 * shellA), At: 0},
				{Color: white.Alpha(0.04 * shellA), At: 0.18},
				{Color: white.Alpha(0), At: 0.42},
				{Color: white.Alpha(0.06 * shellA), At: 1},
			}}, radius)
		}

		// 2. Crystal water body + meniscus wave surface.
		if waterA > 0.002 {
			fill := float32(st.fill)
			// Slight vertical padding so 0% sits neatly at bottom and 100% kisses top.
			usableH := r.H - 3
			levelY := r.Y + r.H - 1.5 - usableH*fill
			exposure := min(1, fill/0.06) * min(1, (1-fill)/0.05)
			if fill > 0.95 {
				exposure = (1 - fill) / 0.05
			}
			exposure = max(0, min(1, exposure))

			wallLen := float64(max(3.0, min(8.0, radius*0.34)))
			halfSheet := float64(max(0.5, min(1.6, radius*0.07))) * float64(exposure)

			for i := 0; i <= waterSamples; i++ {
				u := float64(i) / waterSamples
				wallDist := min(u, 1-u) * float64(r.W)
				meniscus := float64(min(1.6, radius*0.09)) * float64(exposure) * math.Exp(-wallDist/wallLen)
				frontLift := float64(r.H) * st.sampleDisp(u, 0)
				rearLift := float64(r.H) * st.sampleDisp(u, 1.05)
				center := float64(levelY) - meniscus - (frontLift+rearLift)*0.5
				hw := max(halfSheet*0.25, min(halfSheet*2.1, halfSheet+(rearLift-frontLift)*0.65))
				fy := max(float64(r.Y+1), min(float64(r.Y+r.H), center+hw))
				ry := max(float64(r.Y+1), min(float64(r.Y+r.H), center-hw))
				st.frontY[i] = float32(fy)
				st.rearY[i] = float32(ry)
			}

			// Draw non-overlapping pixel-aligned translucent water columns from
			// surface to floor so adjacent columns never double-blend seams.
			if fill > 0.005 {
				for i := 0; i < waterSamples; i++ {
					x0 := r.X + float32(math.Floor(float64(r.W)*float64(i)/waterSamples))
					x1 := r.X + float32(math.Floor(float64(r.W)*float64(i+1)/waterSamples))
					if i == waterSamples-1 {
						x1 = r.X + r.W
					}
					w := x1 - x0
					if w <= 0 {
						continue
					}
					yTop := (st.frontY[i] + st.frontY[i+1]) * 0.5
					colH := r.Y + r.H - yTop
					if colH <= 0.5 {
						continue
					}
					// Subtle specular modulation from surface slope.
					slope := float64(st.frontY[i+1]-st.frontY[i]) / max(1, float64(w))
					glint := float32(max(0, min(1, 0.42+0.58*math.Exp(-math.Pow((float64(i)/waterSamples-0.52+slope*0.7)/0.24, 2)))))
					colRect := ui.Rect{X: x0, Y: yTop, W: w, H: colH}
					p.FillGradient(colRect, ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
						{Color: ui.RGBA(228, 238, 250, (0.20+0.10*glint)*waterA), At: 0},
						{Color: ui.RGBA(145, 162, 186, 0.11*waterA), At: 0.42},
						{Color: ui.RGBA(196, 214, 236, (0.14+0.10*glint)*waterA), At: 1},
					}}, 0)
				}
			}

			// Draw rear meniscus & luminous front water crest ribbon.
			if exposure > 0.01 {
				stepX := r.W / waterSamples
				for i := 0; i < waterSamples; i++ {
					x0 := r.X + float32(i)*stepX
					x1 := r.X + float32(i+1)*stepX
					u := (float64(i) + 0.5) / waterSamples
					slope := float64(st.frontY[i+1]-st.frontY[i]) / max(1, float64(stepX))
					// Two virtual room window reflections modulated by surface normal.
					refl := 0.72*math.Exp(-math.Pow((u+0.9*slope-0.48)/0.18, 2)) +
						0.80*math.Exp(-math.Pow((u+0.9*slope-0.80)/0.07, 2))
					refl = max(0, min(1, refl))

					// Rear rim.
					p.Line(x0, st.rearY[i], x1, st.rearY[i+1], 1.1,
						white.Alpha(float32(0.24+0.26*refl)*waterA*exposure))
					// Soft glow halo along front crest.
					p.Line(x0, st.frontY[i], x1, st.frontY[i+1], 3.0,
						ui.RGBA(225, 240, 255, float32(0.14+0.18*refl)*waterA*exposure))
					// Crisp specular front meniscus.
					p.Line(x0, st.frontY[i], x1, st.frontY[i+1], 1.4,
						white.Alpha(float32(0.56+0.40*refl)*waterA*exposure))
				}
			}
		}

		// 3. Top crystal rim highlight and glass edge stroke.
		if shellA > 0.002 {
			p.Stroke(r, white.Alpha(0.32*shellA), radius, 1)
		}
	})
}

// capsuleVolumeOverlay renders the liquid crystal water volume gauge over the
// capsule while active, fading in and out cleanly without text ghosting.
func (a *app) capsuleVolumeOverlay(c *ui.Context, f capsuleFit) {
	st := &a.more.caps.water
	if !st.active {
		return
	}
	uiA := smooth01(float32(st.ui))
	pct := int(a.volume*100 + 0.5)
	layer := ui.Box(c.Key("cap-water")).Absolute().Top(0).Left(0).Right(0).Bottom(0).PassThrough().
		Draw(func(p *ui.Painter, r ui.Rect) {
			a.drawCapsuleWater(p, r, st)
			if st.active {
				if st.reduced && st.entering {
					p.After(time.Duration(max(0.05, st.holdRemaining) * float64(time.Second)))
				} else {
					p.AnimationFrame()
				}
			}
		})
	layer.Children(func() {
		if uiA <= 0.01 {
			return
		}
		padL := max(11*f.s, f.artIn+6*f.s)
		ui.Row(c.Key("cap-water-ui")).Fill().Padding(0, padL, 0, padL).Gap(9 * f.s).
			AlignItems(ui.Center).Opacity(uiA).PassThrough().Children(func() {
			iconSz := max(13, 15*f.s)
			ui.Icon(c, volumeIcon(a.volume)).Size(iconSz, iconSz).TextColor(white.Alpha(0.92)).Shrink(0)
			// Vertical etched glass hairline divider.
			ui.Box(c.Key("cap-water-sep")).Size(1, max(12, 16*f.s)).Shrink(0).PassThrough().
				Draw(func(p *ui.Painter, r ui.Rect) {
					p.FillGradient(r, ui.LinearGradient{Angle: 180, Stops: []ui.GradientStop{
						{Color: white.Alpha(0), At: 0},
						{Color: white.Alpha(0.52), At: 0.5},
						{Color: white.Alpha(0), At: 1},
					}}, 0)
				})
			// Volume percentage readout with subtle optical roll on change.
			kickY := float32(st.digitKick) * 3.5 * f.s
			ui.Row(c.Key("cap-water-num")).Gap(1.5 * f.s).AlignItems(ui.Baseline).Translate(0, kickY).PassThrough().Children(func() {
				ui.Text(c, fmt.Sprintf("%d", pct)).FontSize(max(13, 14.5*f.s)).FontWeight(600).
					TextColor(white.Alpha(0.95)).SingleLine()
				ui.Text(c, "%").FontSize(max(10.5, 11.5*f.s)).FontWeight(400).
					TextColor(white.Alpha(0.62)).SingleLine()
			})
		})
	})
}
