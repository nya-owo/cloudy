package app

import (
	"math"
	"os"
	"slices"
	"time"

	"github.com/egoist/mygo/ui"
)

// Deleting a picture of the gallery (收回红点, the user, 2026-12-03): the
// card draws itself into the red dot it was deleted with, blurring and
// fading as it goes, the dot gives a small pop and is gone, and from about
// half way the cards after it slide up a place, with a light spring, to
// close the gap. For a while after, 撤销删除 in the gallery's head puts it
// back, coming out of its dot again as the others make room.

// pageLeave is a picture of the gallery going into its dot, or, back,
// coming out of it, since at. dotW is how wide its 删除 was when pressed,
// which narrows to the dot.
type pageLeave struct {
	item pageImageItem
	at   time.Time
	back bool
	dotW float32
	// wasChosen is set if it was the background as it started to go.
	wasChosen bool
	// read brings the picture's copy, read as it starts to go, to write it
	// back if 撤销删除 asks; nil for a picture of the listener's own, which
	// is not deleted. Its file is deleted once read: on Windows a file open
	// cannot be.
	read chan []byte
}

// pageUndo is a picture just deleted, which 撤销删除 can put back where it
// was, chosen again if it was, until pageUndoFor has passed.
type pageUndo struct {
	item   pageImageItem
	index  int
	chosen bool
	data   []byte
	at     time.Time
}

// pageUndoFor is how long 撤销删除 is offered.
const pageUndoFor = 8 * time.Second

// The full motion's times, from the second press on 删除.
const (
	pageLeaveDot      = 120 * time.Millisecond // 删除 narrows to a dot
	pageLeaveCardFrom = 40 * time.Millisecond  // the card starts into it
	pageLeaveCardTo   = 340 * time.Millisecond
	pageLeavePopFrom  = 300 * time.Millisecond // the dot pops and goes
	pageLeavePopTo    = 430 * time.Millisecond
	pageLeaveSlide    = 260 * time.Millisecond // the cards after it move up
	pageLeaveDone     = 660 * time.Millisecond
	// Coming back.
	pageBackDot  = 140 * time.Millisecond
	pageBackCard = 80 * time.Millisecond // it comes out of the dot, until pageBackDone
	pageBackRoom = 340 * time.Millisecond
	pageBackDone = 440 * time.Millisecond
	// Lite: a fade, a little smaller, the others sliding without a spring.
	pageLiteFade      = 180 * time.Millisecond
	pageLiteSlideFrom = 90 * time.Millisecond
	pageLiteDone      = 270 * time.Millisecond
)

// pageLeaveLook is how far a picture is on its way at a moment: card into
// its dot (0 all there, 1 gone into it), dot (0 there, 1 gone), name under
// it, slide of the cards after it (0 where they were, 1 a place up, a
// little past it on the spring), pop the dot's size, and done.
type pageLeaveLook struct {
	card, dot, name, slide, pop float32
	done                        bool
}

// look is how far l is at now, in motion m.
func (l *pageLeave) look(m int, now time.Time) pageLeaveLook {
	t := now.Sub(l.at)
	span := func(from, to time.Duration) float32 {
		if to <= from {
			return b2f(t >= to)
		}
		return clamp01(float32(t-from) / float32(to-from))
	}
	switch {
	case m == motionOff:
		k := float32(1)
		if l.back {
			k = 0
		}
		return pageLeaveLook{card: k, dot: k, name: k, slide: k, pop: 1, done: true}
	case m == motionLite:
		fade := easeOutCubic(span(0, pageLiteFade))
		if l.back {
			return pageLeaveLook{card: 1 - fade, dot: 1, name: 1 - fade, slide: 1 - easeOutCubic(span(0, pageLiteFade)), pop: 1, done: t >= pageLiteFade}
		}
		return pageLeaveLook{card: fade, dot: 1, name: fade, slide: easeOutCubic(span(pageLiteSlideFrom, pageLiteDone)), pop: 1, done: t >= pageLiteDone}
	case l.back:
		in := span(0, pageBackDot)
		return pageLeaveLook{
			card:  1 - easeOutCubic(span(pageBackCard, pageBackDone)),
			// The dot it comes out of, there first, goes as it is out.
			dot:   max(1-easeOutCubic(in), easeOutCubic(span(pageBackDone-180*time.Millisecond, pageBackDone))),
			name:  1 - easeOutCubic(span(pageBackCard+120*time.Millisecond, pageBackDone)),
			slide: 1 - easeOutCubic(span(0, pageBackRoom)),
			pop:   0.6 + 0.4*springOut(in),
			done:  t >= pageBackDone,
		}
	}
	pop := span(pageLeavePopFrom, pageLeavePopTo)
	return pageLeaveLook{
		card:  easeInOutCubic(span(pageLeaveCardFrom, pageLeaveCardTo)),
		dot:   pop,
		name:  easeOutCubic(span(0, 200*time.Millisecond)),
		slide: springOut(span(pageLeaveSlide, pageLeaveDone)),
		pop:   dotPop(pop),
		done:  t >= pageLeaveDone,
	}
}

// springOut runs from 0 to 1 as a light spring settles, a little past 1 on
// the way, and exactly 1 at its end.
func springOut(t float32) float32 {
	if t >= 1 {
		return 1
	}
	f := func(t float64) float64 { return 1 - math.Exp(-7*t)*math.Cos(6*t) }
	return float32(f(float64(t)) / f(1))
}

// dotPop is the dot's size as it goes, k of the way: a little larger first,
// then down to nothing.
func dotPop(k float32) float32 {
	const up = 0.35
	if k < up {
		return 1 + 0.18*easeOutCubic(k/up)
	}
	u := (k - up) / (1 - up)
	return 1.18 * (1 - u*u*u)
}

func easeInOutCubic(t float32) float32 {
	if t < 0.5 {
		return 4 * t * t * t
	}
	u := -2*t + 2
	return 1 - u*u*u/2
}

// startPageDelete starts the picture it on its way out of the gallery: the
// background it was is none at once, and it goes from the list as the
// motion ends (settlePageLeave). Another on its way goes at once.
func (a *app) startPageDelete(it pageImageItem, dotW float32, now time.Time) {
	g := &a.pageGallery
	a.settlePageLeave(now, true)
	l := &pageLeave{item: it, at: now, dotW: dotW}
	g.leave = l
	if a.settings.PageImage == it.Path {
		a.choosePageImage("")
		l.wasChosen = true
	}
	if isKeptPageImage(it.Path) {
		l.read = make(chan []byte, 1)
		go func() {
			b, _ := os.ReadFile(it.Path)
			l.read <- b
		}()
	}
	a.redraw()
}

// settlePageLeave ends the picture on its way, if its motion is over at
// now, or at once if asked: one going leaves the list, deleted, and may be put back for a
// while; one coming back is simply there.
func (a *app) settlePageLeave(now time.Time, atOnce bool) {
	g := &a.pageGallery
	l := g.leave
	if l == nil || !atOnce && !l.look(a.motion, now).done {
		return
	}
	g.leave = nil
	if l.back {
		return
	}
	index := slices.IndexFunc(a.pageImages(), func(it pageImageItem) bool { return it.Path == l.item.Path })
	if index < 0 {
		return
	}
	// Its copy, to write back if asked, read by now as a rule.
	var data []byte
	if l.read != nil {
		data = <-l.read
	}
	a.settlePageUndo()
	g.undo = &pageUndo{item: l.item, index: index, chosen: l.wasChosen, data: data, at: now}
	a.deletePageImage(l.item.Path)
}

// settlePageUndo stops offering to put back the picture last deleted.
func (a *app) settlePageUndo() {
	g := &a.pageGallery
	if u := g.undo; u != nil {
		g.undo = nil
		if g.thumbs != nil {
			delete(g.thumbs, u.item.Path)
		}
	}
}

// undoPageDelete puts the picture last deleted back where it was, its copy
// written again, chosen again if it was, coming out of its dot.
func (a *app) undoPageDelete(now time.Time) {
	g := &a.pageGallery
	u := g.undo
	if u == nil {
		return
	}
	g.undo = nil
	if isKeptPageImage(u.item.Path) {
		if u.data == nil || os.WriteFile(u.item.Path, u.data, 0o644) != nil {
			a.toast = "没能恢复这张图片"
			return
		}
	}
	a.settlePageLeave(now, true)
	s := &a.settings
	list := slices.Clone(a.pageImages())
	s.PageImages = slices.Insert(list, min(u.index, len(list)), u.item)
	if u.chosen {
		a.choosePageImage(u.item.Path)
	} else {
		a.changed()
	}
	g.leave = &pageLeave{item: u.item, at: now, back: true, dotW: 24}
	a.redraw()
}

// pageSlotShift is how far the card at place j of the grid, cols across,
// stands from its place, slide of the way to the one before it: a card
// after one going moves up into its place, and after one coming back,
// it moves from there to make room.
func (a *app) pageSlotShift(j, cols int, slide float32) (dx, dy float32) {
	if j <= 0 || cols <= 0 {
		return 0, 0
	}
	col, row := j%cols, j/cols
	pc, pr := (j-1)%cols, (j-1)/cols
	return float32(pc-col) * (pageCardW + 14) * slide, float32(pr-row) * a.pageGallery.cellH * slide
}

// pageLeaving is the look of the card of it, if it is on its way.
func (a *app) pageLeaving(it pageImageItem, now time.Time) (pageLeaveLook, bool) {
	l := a.pageGallery.leave
	if l == nil || it.Path == "" || l.item.Path != it.Path {
		return pageLeaveLook{}, false
	}
	return l.look(a.motion, now), true
}

// pageLeaveDot is the red dot a card goes into, over it at the 删除's
// place, narrowing from the width the 删除 was, popping as it goes.
func (a *app) pageLeaveDot(c *ui.Context, look pageLeaveLook) {
	now := c.Now()
	l := a.pageGallery.leave
	if l == nil || look.dot >= 1 || a.motion != motionFull {
		return
	}
	narrow := float32(1)
	if !l.back {
		narrow = easeOutCubic(clamp01(float32(now.Sub(l.at)) / float32(pageLeaveDot)))
	}
	w := lerp(max(l.dotW, 24), 24, narrow)
	words := 1 - clamp01(narrow*1.6)
	dot := ui.Box(c.Key("leave-dot")).Absolute().Left(8).Top(8).Size(w, 24).Radius(999).Center().PassThrough().
		Background(dangerColor).TransformOrigin(12/w, 0.5).Scale(look.pop, look.pop)
	dot.Opacity(1 - easeRange(look.dot, 0.55, 1))
	if words > 0.01 {
		dot.Children(func() {
			ui.Text(c, "删除").FontSize(12).FontWeight(600).TextColor(white).Opacity(words).SingleLine()
		})
	}
}

// pageLeaveCard poses the card of a picture on its way, look: drawn into
// its dot at the top left, softening, or, in Lite, a little smaller as it
// fades. It returns how far it fades toward the pane.
func (a *app) pageLeaveCard(card ui.Element, look pageLeaveLook) float32 {
	if a.motion == motionLite {
		k := 1 - 0.04*look.card
		card.Scale(k, k).Opacity(1 - look.card)
		return 0
	}
	s := lerp(1, 24/float32(pageCardH), look.card)
	card.TransformOrigin(20/float32(pageCardW), 20/float32(pageCardH)).Scale(s, s)
	if look.card > 0.01 {
		card.Blur(6 * look.card)
	}
	card.Opacity(1 - easeRange(look.card, 0.55, 1))
	return 0.5 * look.card
}
