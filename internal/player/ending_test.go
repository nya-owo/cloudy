package player

import (
	"testing"
	"time"

	"github.com/nya-owo/cloudy/internal/music"
)

// Paused as its last moment sounds out, a song still comes to its end: what
// is next, or the song again, waits for play.
func TestPausedAsTheSongEnds(t *testing.T) {
	for _, c := range []struct {
		mode  PlayMode
		again bool
		want  string
	}{{ModeOrder, false, "2"}, {ModeOne, false, "1"}, {ModeOrder, true, "1"}} {
		p, ch := gaplessPlayer(t)
		p.SetMode(c.mode)
		p.SetAgain(c.again)
		p.TogglePlay()
		p.out.Pause() // as the audio leaves it at its end
		p.ended()
		finishNavigation(t, p, ch)
		if p.Current().ID != c.want || p.Playing() || p.out.Playing() {
			t.Errorf("%s, again %v: song %s, playing %v, sounding %v; want %s, paused", c.mode.Name(), c.again, p.Current().ID, p.Playing(), p.out.Playing(), c.want)
		}
		p.TogglePlay()
		if !p.Playing() || !p.out.Playing() {
			t.Errorf("%s, again %v: play does not start it", c.mode.Name(), c.again)
		}
	}
}

// Moved back before the end of the song is heard of, it plays on from there
// rather than go to the next.
func TestMovedBackAsTheSongEnds(t *testing.T) {
	p, _ := gaplessPlayer(t)
	out, s, gen := p.out, p.stream.(*checkedStream), p.gen
	out.Pause() // as the audio leaves it at its end
	p.Seek(time.Second)
	p.outEnded(gen, out, s)
	if p.Current().ID != "1" || p.out != out || !p.Playing() || !out.Playing() {
		t.Errorf("song %s, playing %v, sounding %v", p.Current().ID, p.Playing(), out.Playing())
	}
}

// Paused while the radio is asked for more, what it gives waits for play, and
// the song that ended does not begin again.
func TestPausedWaitingForTheRadio(t *testing.T) {
	for _, skipped := range []bool{true, false} {
		p, ch := gaplessPlayer(t)
		var give func([]music.Track)
		p.PlayRadio("fm", []music.Track{{Source: "netease", ID: "1", Duration: 60000}}, func(got func([]music.Track)) { give = got })
		finishNavigation(t, p, ch)
		if skipped {
			p.Next()
		} else {
			p.out.Pause()
			p.ended()
		}
		if !p.Playing() || !p.Loading() {
			t.Fatalf("skipped %v: playing %v, loading %v as it waits", skipped, p.Playing(), p.Loading())
		}
		p.TogglePlay()
		if p.Playing() || !p.Loading() {
			t.Errorf("skipped %v: paused, playing %v, loading %v", skipped, p.Playing(), p.Loading())
		}
		give([]music.Track{{Source: "netease", ID: "2", Duration: 60000}})
		finishNavigation(t, p, ch)
		if p.Current().ID != "2" || p.Playing() || p.out == nil || p.out.Playing() {
			t.Errorf("skipped %v: then song %s, playing %v", skipped, p.Current().ID, p.Playing())
		}
		p.TogglePlay()
		if !p.Playing() || !p.out.Playing() {
			t.Errorf("skipped %v: play does not start it", skipped)
		}
		p.EndRadio()
	}
}
