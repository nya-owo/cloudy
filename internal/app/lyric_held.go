package app

import (
	"math"
	"slices"
	"time"
	"unicode"
	"unicode/utf8"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/lyrics"
)

// A word held (#892): its letters grow, rise and light one after another as
// the singing comes to each, and settle once it is sung, as Apple Music's do.
// They are drawn out of the line's own layout, each apart from the rest while
// it is moved, so that at rest they are where the line has them.

const (
	heldLeast  = 1.0  // seconds a word is held, at the least, to move
	heldLetter = 0.16 // and for each of its letters: less is only sung slowly
	heldGrow   = 0.09
	heldRise   = 0.055 // in sizes
	heldSettle = 0.65  // seconds
	heldHurry  = 0.35  // and at the least, the next line close after
)

// A heldPiece is what of a word held moves as one, a letter or a character:
// the runes from from to to, its middle and foot, and how much of the word is
// sung before it.
type heldPiece struct {
	from, to int
	x, foot  float32
	before   float32
}

// A heldPose is a piece as it shows at a moment: scaled about its middle and
// foot, and moved by dx and dy; light is how much it glows.
type heldPose struct {
	piece         heldPiece
	scale, dx, dy float32
	light         float32
}

// heldForce is how much word wd moves for how long it is held, up to 1; 0 for
// one sung as any other.
func heldForce(wd lyrics.Word) float32 {
	text := wd.Text[:lyrics.Inked(wd.Text)]
	held := (wd.End - wd.Start).Seconds()
	if text == "" || held < max(heldLeast, heldLetter*float64(utf8.RuneCountInString(text))) {
		return 0
	}
	return 0.55 + 0.45*clamp01(float32(held-heldLeast)/2)
}

// heldApart reports whether the letters of text can move each by itself: not
// where they join.
func heldApart(text string) bool {
	for _, r := range text {
		if unicode.IsLetter(r) && !unicode.In(r, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Hangul, unicode.Latin, unicode.Cyrillic, unicode.Greek) {
			return false
		}
	}
	return true
}

// piecesOf returns the pieces of word i, of text.
func (l *sweepLayout) piecesOf(i int, text string) []heldPiece {
	if ps, ok := l.pieces[i]; ok {
		return ps
	}
	runes := []rune(text[:lyrics.Inked(text)])
	apart := heldApart(text)
	var ps []heldPiece
	total := float32(0)
	var widths []float32
	for k := 0; k < len(runes); {
		to := k + 1
		for to < len(runes) && (!apart || unicode.Is(unicode.M, runes[to])) {
			to++
		}
		from := l.runes[i] + k
		k = to
		boxes := l.layout.Selection(from, l.runes[i]+to)
		if len(boxes) == 0 || boxes[0].W <= 0 {
			continue
		}
		// One wrapped is moved about its first row's middle.
		b := boxes[0]
		ps = append(ps, heldPiece{from: from, to: l.runes[i] + to, x: b.X + b.W/2, foot: b.Y + b.H*0.76})
		widths = append(widths, b.W)
		total += b.W
	}
	at := float32(0)
	for k := range ps {
		ps[k].before = at / total
		at += widths[k]
	}
	if l.pieces == nil {
		l.pieces = map[int][]heldPiece{}
	}
	l.pieces[i] = ps
	return ps
}

// heldEnv is how far a piece of a word held is up at t seconds into it, from
// 0 to 1: up from when the singing comes to it, at begins, easing a little as
// it goes on, and down again by gone.
func heldEnv(t, held, begins, gone float64) float32 {
	if t <= begins || t >= gone {
		return 0
	}
	rise := min(0.9, 0.6*held, max(0.35, held-begins))
	up := smoothstep(0, 1, float32((t-begins)/rise))
	ease := 1 - 0.3*smoothstep(0, 1, float32((t-begins-rise)/max(held, 0.1)))
	settle := min(heldSettle, max(heldHurry, gone-held))
	return up * ease * (1 - smoothstep(0, 1, float32((t-gone+settle)/settle)))
}

// heldPoses returns the pieces of line l's words held that show other than at
// rest at pos, the line laid out as lay in type of size: moved by motion of
// how far they go, 0 not at all. next is when the line after begins, or 0: by
// then the last word is at rest, for the line then sung no more to go on from.
func (lay *sweepLayout) heldPoses(l lyrics.Line, next, pos time.Duration, size, motion float32) []heldPose {
	if !l.Timed || lay == nil {
		return nil
	}
	var poses []heldPose
	for i, wd := range l.Words {
		if pos <= wd.Start {
			break
		}
		settle := time.Duration(heldSettle * float64(time.Second))
		if pos >= wd.End+settle || i >= len(lay.words) || len(lay.words[i]) == 0 {
			continue
		}
		force := heldForce(wd)
		if force == 0 {
			continue
		}
		ps := lay.piecesOf(i, wd.Text)
		held, t := (wd.End - wd.Start).Seconds(), (pos - wd.Start).Seconds()
		gone := held + heldSettle
		if next > wd.Start {
			gone = min(gone, (next - wd.Start).Seconds())
		}
		first := len(poses)
		mean := float32(0)
		for _, pc := range ps {
			e := heldEnv(t, held, held*float64(pc.before), gone) * force
			mean += e / float32(len(ps))
			poses = append(poses, heldPose{piece: pc, light: e})
		}
		// The letters grow away from the word's middle, not into each other,
		// on each of its rows.
		for k := first; k < len(poses); k++ {
			ps := &poses[k]
			lo, hi := ps.piece.x, ps.piece.x
			for _, o := range poses[first:] {
				if o.piece.foot == ps.piece.foot {
					lo, hi = min(lo, o.piece.x), max(hi, o.piece.x)
				}
			}
			ps.scale = 1 + heldGrow*motion*ps.light
			ps.dx = (ps.piece.x - (lo+hi)/2) * heldGrow * motion * mean
			ps.dy = -heldRise * size * motion * ps.light
		}
	}
	return poses
}

// moved reports whether the piece shows other than where the line has it.
func (hp *heldPose) moved() bool {
	return math.Abs(float64(hp.scale-1)) > 1e-4 || abs32(hp.dx) > 0.01 || abs32(hp.dy) > 0.01
}

// moveTo has what paint paints of the line, laid out as l with its corner at
// at, moved as the piece is posed.
func (l *sweepLayout) moveTo(p *ui.Painter, at ui.Point, hp *heldPose, paint func()) {
	if !hp.moved() {
		paint()
		return
	}
	x, y := at.X+hp.piece.x, at.Y+hp.piece.foot
	p.Transform(ui.Matrix{A: hp.scale, D: hp.scale, X: x + hp.dx - x*hp.scale, Y: y + hp.dy - y*hp.scale}, paint)
}

// paintPiece paints the piece where the line has it, in c, its corner at at.
func (l *sweepLayout) paintPiece(p *ui.Painter, at ui.Point, hp *heldPose, c s.Color) {
	p.TextColored(l.layout, at.X, at.Y, white.Alpha(0), func(r int) (s.Color, bool) { return c, r >= hp.piece.from && r < hp.piece.to })
}

// paintRest paints the line in c with its corner at at, but for the pieces of
// it moved.
func (l *sweepLayout) paintRest(p *ui.Painter, at ui.Point, poses []heldPose, c s.Color) {
	if !slices.ContainsFunc(poses, func(hp heldPose) bool { return hp.moved() }) {
		p.Text(l.layout, at.X, at.Y, c)
		return
	}
	p.TextColored(l.layout, at.X, at.Y, c, func(r int) (s.Color, bool) {
		for i := range poses {
			if hp := &poses[i]; r >= hp.piece.from && r < hp.piece.to && hp.moved() {
				return white.Alpha(0), true
			}
		}
		return c, false
	})
}

// heldMotion is how far the letters of a word held go, by how much of its
// motion the interface shows.
func (a *app) heldMotion(p *ui.Painter) float32 {
	switch {
	case p.ReduceMotion() || a.motion == motionOff:
		return 0
	case a.motion == motionLite:
		return 0.5
	}
	return 1
}
