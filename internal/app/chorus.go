package app

import (
	"slices"
	"strings"
	"time"
	"unicode"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/lyrics"
	"netease-music-mygo/internal/netease"
)

// Where a song's choruses are shows on the progress bars as lighter
// stretches, each named under the pointer, and 跳到副歌 seeks to the next
// (#94). NetEase marks one chorus a song, of some songs: the lyrics give
// the rest, the same lines sung again, or, where NetEase marks none, the
// lines sung most often. 设置 → 播放 turns them off.

// songChoruses asks NetEase where songs' choruses are; tests replace it.
var songChoruses = netease.Choruses

// chorusFade is how long the choruses take to come in on the bars, as they
// are known or the song starts; chorusLiteFade in Lite.
const (
	chorusFade     = 450 * time.Millisecond
	chorusLiteFade = 200 * time.Millisecond
)

// chorusState is what the app knows of the songs' choruses: where NetEase
// marks each, the songs asked of, once each, and those of the song playing
// as its lyrics give them, with when they came in.
type chorusState struct {
	spans map[int64]netease.Chorus
	asked map[int64]bool
	// shown are the choruses of the song playing, song, as worked out from
	// lines and whether NetEase marked one (marked); since is when they
	// came in on the bars.
	song   int64
	lines  *lyrics.Line
	nLines int
	marked bool
	shown  []netease.Chorus
	since  time.Time
}

// chorusOf returns where NetEase marks tr's chorus, if it does: asked of
// it the first time, off the main thread. Programs and local songs have
// none.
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

// choruses returns where the choruses of the song playing are, in order,
// and when they came in on the bars: none while they are off.
func (a *app) choruses(now time.Time) ([]netease.Chorus, time.Time) {
	st := &a.chorus
	tr := a.pl.Current()
	if a.settings.ChorusOff || tr == nil || tr.ProgramID != 0 {
		st.song, st.shown = 0, nil
		return nil, time.Time{}
	}
	span, marked := a.chorusOf(tr)
	lines, _ := a.shownLyrics()
	var first *lyrics.Line
	if len(lines) > 0 {
		first = &lines[0]
	}
	if st.song != tr.ID || st.lines != first || st.nLines != len(lines) || st.marked != marked {
		was := len(st.shown) > 0 && st.song == tr.ID
		st.song, st.lines, st.nLines, st.marked = tr.ID, first, len(lines), marked
		var official *netease.Chorus
		if marked {
			official = &span
		}
		st.shown = chorusSegments(official, lines)
		// Come in as they are known, or as another song's are: what the
		// lyrics add to those shown already joins them at once.
		if len(st.shown) > 0 && !was {
			st.since = now
		}
	}
	return st.shown, st.since
}

// chorusAlpha is how far in the choruses are, since they came in.
func (a *app) chorusAlpha(since, now time.Time) float32 {
	fade := chorusFade
	switch a.motion {
	case motionOff:
		return 1
	case motionLite:
		fade = chorusLiteFade
	}
	if since.IsZero() {
		return 1
	}
	return easeOutCubic(clamp01(float32(now.Sub(since)) / float32(fade)))
}

// chorusLine is a line of the lyrics as its words are, for telling the
// same line sung again: no case, spaces or punctuation.
func chorusLine(text string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(text) {
		if unicode.IsLetter(r) || unicode.IsNumber(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// chorusSegments is where the choruses of a song with lines are: official,
// NetEase's one, if any, and wherever its lines are sung again; with none,
// the run of lines sung most often, two lines or more, wherever it is sung.
// Each runs from its first line to the end of its last; those that touch
// are one.
func chorusSegments(official *netease.Chorus, lines []lyrics.Line) []netease.Chorus {
	var out []netease.Chorus
	if official != nil {
		out = append(out, *official)
	}
	// The lines that have words, and what they say.
	var idx []int
	var text []string
	for i, l := range lines {
		if t := chorusLine(l.Text); t != "" {
			idx, text = append(idx, i), append(text, t)
		}
	}
	n := len(text)
	end := func(k int) time.Duration {
		i := idx[k]
		if l := lines[i]; l.End > l.At {
			return l.End
		}
		if i+1 < len(lines) {
			return lines[i+1].At
		}
		return lines[i].At + 4*time.Second
	}
	// where returns the places the run of text from, length long, is sung,
	// not over one another.
	where := func(from, length int) []int {
		var at []int
		for j := 0; j+length <= n; {
			if slices.Equal(text[j:j+length], text[from:from+length]) {
				at = append(at, j)
				j += length
				continue
			}
			j++
		}
		return at
	}
	switch {
	case n == 0:
	case official != nil:
		// The lines NetEase's chorus holds, and where they come again: as
		// many of them in a row as half of them at least, two at least.
		from, to := -1, -1
		for k := range n {
			if at := lines[idx[k]].At; at >= official.Start-time.Second && at < official.End {
				if from < 0 {
					from = k
				}
				to = k + 1
			}
		}
		if from < 0 {
			break
		}
		least := max(2, (to-from+1)/2)
		for j := 0; j < n; {
			if j >= from && j < to {
				j = to // NetEase's own
				continue
			}
			m := 0
			for j+m < n && from+m < to && text[j+m] == text[from+m] && (j+m < from || j+m >= to) {
				m++
			}
			if m >= least {
				out = append(out, netease.Chorus{Start: lines[idx[j]].At, End: end(j + m - 1)})
				j += m
				continue
			}
			j++
		}
	default:
		// The run sung most often, weighed by its length: two lines at
		// least, sung twice at least, six seconds at least.
		bestFrom, bestLen, bestScore := -1, 0, 0
		for i := range n {
			for j := i + 1; j < n; j++ {
				r := 0
				for i+r < j && j+r < n && text[i+r] == text[j+r] {
					r++
				}
				if r < 2 || end(i+r-1)-lines[idx[i]].At < 6*time.Second {
					continue
				}
				if times := len(where(i, r)); times >= 2 && r*times > bestScore {
					bestFrom, bestLen, bestScore = i, r, r*times
				}
			}
		}
		if bestFrom >= 0 {
			for _, j := range where(bestFrom, bestLen) {
				out = append(out, netease.Chorus{Start: lines[idx[j]].At, End: end(j + bestLen - 1)})
			}
		}
	}
	// In order; those that touch or overlap, one.
	slices.SortFunc(out, func(x, y netease.Chorus) int { return int(x.Start - y.Start) })
	var merged []netease.Chorus
	for _, c := range out {
		if k := len(merged) - 1; k >= 0 && c.Start <= merged[k].End+1500*time.Millisecond {
			merged[k].End = max(merged[k].End, c.End)
			continue
		}
		merged = append(merged, c)
	}
	return merged
}

// chorusAction is 跳到副歌 for tr, the song playing, where its choruses are
// known: it plays from the next chorus on, or the first past the last.
func (a *app) chorusAction(tr *netease.Track) (menuAction, bool) {
	if cur := a.pl.Current(); cur == nil || tr == nil || cur.ID != tr.ID {
		return menuAction{}, false
	}
	segs, _ := a.choruses(time.Now())
	if len(segs) == 0 {
		return menuAction{}, false
	}
	next := segs[0]
	pos := a.pl.Position()
	for _, c := range segs {
		if c.Start > pos+time.Second {
			next = c
			break
		}
	}
	return menuAction{label: "跳到副歌", icon: iconForward, note: clock(next.Start), do: func() {
		a.pl.Seek(next.Start)
		a.say("chorus", "跳到副歌")
	}}, true
}

// drawChorus marks a chorus, from x0 to x1 along the bar at y, thick, in
// fill, faint, alpha of the way in: the track a little lighter there,
// under what has played.
func drawChorus(p *ui.Painter, x0, x1, y, thick float32, fill ui.Color, alpha float32) {
	if x1-x0 < 1 || alpha <= 0.01 {
		return
	}
	p.Fill(ui.Rect{X: x0, Y: y, W: x1 - x0, H: thick}, solid(fill).Alpha(0.3*alpha), thick/2)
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
// has span.
func chorusSpan(span netease.Chorus, x, w float32, dur float64) (x0, x1 float32, ok bool) {
	if dur <= 0 || span.End <= span.Start {
		return 0, 0, false
	}
	at := func(d time.Duration) float32 { return x + w*float32(min(1, max(0, d.Seconds()/dur))) }
	return at(span.Start), at(span.End), true
}

// chorusUnder is the chorus of segs under x along a bar from x0, w wide,
// for a song of dur seconds, if any.
func chorusUnder(segs []netease.Chorus, x, x0, w float32, dur float64) (netease.Chorus, bool) {
	for _, c := range segs {
		if a, b, ok := chorusSpan(c, x0, w, dur); ok && x >= a && x <= b {
			return c, true
		}
	}
	return netease.Chorus{}, false
}
