package app

import (
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// Where a song's chorus is, as NetEase marks it, shows on the progress bars
// as a lighter stretch, named 副歌 under the pointer, and 跳到副歌 seeks to
// it (#94).

// songChoruses asks NetEase where songs' choruses are; tests replace it.
var songChoruses = netease.Choruses

// chorusState is what the app knows of the songs' choruses: where each is,
// and the songs asked of, once each.
type chorusState struct {
	spans map[int64]netease.Chorus
	asked map[int64]bool
}

// chorusOf returns where tr's chorus is, if NetEase marks one: asked of it
// the first time, off the main thread. Programs and local songs have none.
func (a *app) chorusOf(tr *netease.Track) (netease.Chorus, bool) {
	if tr == nil || tr.ID <= 0 || tr.ProgramID != 0 {
		return netease.Chorus{}, false
	}
	st := &a.chorus
	if span, ok := st.spans[tr.ID]; ok {
		return span, true
	}
	if st.asked[tr.ID] {
		return netease.Chorus{}, false
	}
	if st.asked == nil {
		st.asked, st.spans = map[int64]bool{}, map[int64]netease.Chorus{}
	}
	st.asked[tr.ID] = true
	id := tr.ID
	go func() {
		got, err := songChoruses([]int64{id})
		if err != nil {
			return
		}
		a.post(func() {
			if span, ok := got[id]; ok {
				st.spans[id] = span
			}
		})
	}()
	return netease.Chorus{}, false
}

// chorusAction is 跳到副歌 for tr, the song playing, where its chorus is
// known: it plays from the chorus on.
func (a *app) chorusAction(tr *netease.Track) (menuAction, bool) {
	if cur := a.pl.Current(); cur == nil || tr == nil || cur.ID != tr.ID {
		return menuAction{}, false
	}
	span, ok := a.chorusOf(tr)
	if !ok {
		return menuAction{}, false
	}
	return menuAction{label: "跳到副歌", icon: iconForward, note: clock(span.Start), do: func() {
		a.pl.Seek(span.Start)
		a.say("chorus", "跳到副歌")
	}}, true
}

// drawChorus marks the chorus, from x0 to x1 along the bar at y, thick, in
// fill, faint: the track a little lighter there, under what has played.
func drawChorus(p *ui.Painter, x0, x1, y, thick float32, fill ui.Color) {
	if x1-x0 < 1 {
		return
	}
	p.Fill(ui.Rect{X: x0, Y: y, W: x1 - x0, H: thick}, solid(fill).Alpha(0.3), thick/2)
}

// drawChorusName names the chorus with the pointer over it, k of the way
// in: 副歌 and when it is, in a bubble over its middle, x, as the time the
// bar is dragged to shows, in r.
func drawChorusName(p *ui.Painter, r ui.Rect, x, top float32, span netease.Chorus, k float32) {
	sp := ui.Span{Text: "副歌  " + clock(span.Start) + "–" + clock(span.End), Size: 12, Weight: 700, Color: white.Alpha(k), Features: "tnum"}
	tw, th := p.MeasureText(200, sp)
	w, h := tw+16, th+8
	bx := min(max(x-w/2, r.X), r.X+r.W-w)
	b := ui.Rect{X: bx, Y: top - 8 - h + 4*(1-k), W: w, H: h}
	p.Shadow(b, h/2, 0, 2, 8, 0, ui.RGBA(0, 0, 0, 0.3*k))
	p.Fill(b, ui.RGBA(24, 24, 28, 0.92*k), h/2)
	p.RichText(b.X+8, b.Y+4, 200, sp)
}

// chorusSpan is where along a bar from x, w wide, a song of dur seconds
// has its chorus, if it has one.
func chorusSpan(span netease.Chorus, ok bool, x, w float32, dur float64) (x0, x1 float32, has bool) {
	if !ok || dur <= 0 || span.End <= span.Start {
		return 0, 0, false
	}
	at := func(d time.Duration) float32 { return x + w*float32(min(1, max(0, d.Seconds()/dur))) }
	return at(span.Start), at(span.End), true
}
