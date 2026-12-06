package player

import (
	"math"
	"sync"
	"testing"
	"time"
)

// readings feeds the vote n readings, a quarter second apart, from second
// from, all of bpm heard as clearly as conf says, and returns the second after
// the last.
func readings(v *tempoVote, from float64, n int, bpm, conf float64) float64 {
	at := from
	for range n {
		v.step(at, bpm, conf)
		at += voteEvery
	}
	return at
}

// A tempo of its own is shown from the first reading clear enough to hold.
func TestVoteFirstReading(t *testing.T) {
	var v tempoVote
	v.step(0, 128, 0.2) // a break: not yet
	if v.shown != 0 {
		t.Fatalf("shown %v from an unclear reading", v.shown)
	}
	v.step(0.25, 128, 0.8)
	if v.shown != 128 {
		t.Fatalf("shown %v, want 128", v.shown)
	}
}

// A break holds the tempo shown, however long it lasts.
func TestVoteBreakHolds(t *testing.T) {
	var v tempoVote
	v.step(0, 128, 0.8)
	readings(&v, 0.25, 40, 128, 0.1) // ten seconds of no beat in it
	if v.shown != 128 {
		t.Errorf("shown %v through a break, want 128", v.shown)
	}
}

// Readings that alternate between a beat and a beat and a half are the
// follower's habit: the faster reading is taken within a few seconds, since a
// listener would tap that one.
func TestVoteFasterUnderAlternation(t *testing.T) {
	var v tempoVote
	v.step(0, 93, 0.9)
	at := 0.25
	for range 24 { // six seconds, every other reading faster
		v.step(at, 93, 0.9)
		at += voteEvery
		v.step(at, 140, 0.9)
		at += voteEvery
	}
	if v.shown != 140 {
		t.Errorf("shown %v after six seconds of alternating readings, want 140", v.shown)
	}
}

// A slower reading waits: the pulse shown has to have gone quiet, and the
// slower class has to fill nine seconds. The bug this pins: a tempo misread as
// 180 stayed 180 for four minutes of clear 120.
func TestVoteSlowerWaits(t *testing.T) {
	var v tempoVote
	v.step(0, 180, 0.9)
	readings(&v, 0.25, 16, 120, 0.9) // four seconds
	if v.shown != 180 {
		t.Fatalf("shown %v after four seconds of 120, want 180 still", v.shown)
	}
	readings(&v, 4.25, 40, 120, 0.9) // ten more
	if v.shown != 120 {
		t.Errorf("shown %v after ten seconds of 120, want 120", v.shown)
	}
}

// Four thirds is not a fold the follower makes quickly: three seconds of it
// does not move a tempo of 90, so a burst cannot drag the number to 120.
func TestVoteFourThirdsWaits(t *testing.T) {
	var v tempoVote
	v.step(0, 90, 0.9)
	readings(&v, 0.25, 12, 120, 0.9) // three seconds
	if v.shown != 90 {
		t.Fatalf("shown %v after three seconds of four thirds, want 90 still", v.shown)
	}
	readings(&v, 3.25, 24, 120, 0.9) // six more
	if v.shown != 120 {
		t.Errorf("shown %v after nine seconds of 120, want 120", v.shown)
	}
}

// A tempo of its own takes the number once it fills six seconds.
func TestVoteUnrelated(t *testing.T) {
	var v tempoVote
	v.step(0, 100, 0.9)
	readings(&v, 0.25, 12, 128, 0.9) // three seconds: not yet
	if v.shown != 100 {
		t.Fatalf("shown %v after three seconds of 128, want 100 still", v.shown)
	}
	readings(&v, 3.25, 20, 128, 0.9)
	if v.shown != 128 {
		t.Errorf("shown %v after eight seconds of 128, want 128", v.shown)
	}
}

// clicks makes seconds of a click track: a low thump on every beat, and a tick
// every tick every beat, as hats would.
func clicks(rate int, bpm float64, seconds int, ticks int) []float32 {
	n := seconds * rate
	stereo := make([]float32, 2*n)
	beat := float64(rate) * 60 / bpm
	for at := 0.0; at < float64(n); at += beat {
		for k := 0; k < 900 && int(at)+k < n; k++ {
			v := float32(math.Sin(2*math.Pi*55*float64(k)/float64(rate)) * math.Exp(-float64(k)/220))
			stereo[2*(int(at)+k)] += v
			stereo[2*(int(at)+k)+1] += v
		}
	}
	for at := 0.0; at < float64(n); at += beat / float64(ticks) {
		for k := 0; k < 200 && int(at)+k < n; k++ {
			v := float32(math.Sin(2*math.Pi*3200*float64(k)/float64(rate)) * math.Exp(-float64(k)/40))
			stereo[2*(int(at)+k)] += 0.6 * v
			stereo[2*(int(at)+k)+1] += 0.6 * v
		}
	}
	return stereo
}

// hears runs a click track through the decoder's path and returns the tempo
// shown at the end.
func hears(t *testing.T, bpm float64, seconds, ticks int) float64 {
	t.Helper()
	const rate = 44100
	stereo := clicks(rate, bpm, seconds, ticks)
	SetAnalyzing(true)
	defer SetAnalyzing(false)
	s := newSpectrum(rate, 0)
	const buffer = 4096
	for off := 0; off < len(stereo)/2; off += buffer {
		s.feed(int64(off), stereo[2*off:min(2*(off+buffer), len(stereo))])
	}
	shown, conf, ok := s.tempo()
	if !ok {
		t.Fatalf("%v BPM: no tempo at all", bpm)
	}
	t.Logf("%v BPM asked: shown %.1f, confidence %.2f", bpm, shown, conf)
	return shown
}

// A steady 120 is shown as 120.
func TestTempoOfClicks(t *testing.T) {
	if shown := hears(t, 120, 20, 4); math.Abs(shown-120) > 2 {
		t.Errorf("shown %.1f, want about 120", shown)
	}
}

// Drum and bass at 178 is an answer of its own, not half of something: the
// range goes to 250 for it, and eight seconds of sound at a time are heard.
func TestTempoOfFast(t *testing.T) {
	if shown := hears(t, 178, 20, 1); math.Abs(shown-178) > 3 {
		t.Errorf("shown %.1f, want about 178", shown)
	}
}

// A hundred and eighty with sixteenths under it may come out at two thirds:
// the follower weighs its readings towards 130, and 120 sits closer than 180
// does, while the hats put onsets on a grid that fits both. This is the known
// limit of the reader — the ×2 in the listener's menu is the way back for a
// song it happens to — and the test says which of the two it is, so that a
// change in the follower shows up here.
func TestTempoOfVeryFast(t *testing.T) {
	shown := hears(t, 180, 20, 4)
	if math.Abs(shown-180) > 3 && math.Abs(shown-120) > 3 {
		t.Errorf("shown %.1f, want about 180, or its known fold, 120", shown)
	}
}

// Forgetting the tempo while the decoder is feeding it is safe, and reading it
// from the pane while it is: the follower used to be freed under the decoder's
// feet.
func TestForgetWhileDecoding(t *testing.T) {
	const rate = 44100
	stereo := clicks(rate, 120, 2, 4)
	SetAnalyzing(true)
	defer SetAnalyzing(false)
	s := newSpectrum(rate, 0)
	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		for i := range 40 {
			s.feed(int64(i*len(stereo)/2/40), stereo)
		}
	}()
	go func() {
		defer wg.Done()
		for range 200 {
			s.forget()
			s.tempo()
			time.Sleep(time.Millisecond)
		}
	}()
	wg.Wait()
}

// The beats kept for the dot fall on the clicks, counted in the frames of the
// song, wherever in it the follower started: the dot used to light on a grid
// of its own, a beat long but starting at the song's first frame. (With a
// tick every sixteenth as loud as the thump, the follower may take a sixteenth
// for the beat: that is the follower, not where its beats are put.)
func TestBeatsFallOnTheClicks(t *testing.T) {
	const rate, bpm = 44100, 120.0
	stereo := clicks(rate, bpm, 12, 2)
	SetAnalyzing(true)
	defer SetAnalyzing(false)
	s := newSpectrum(rate, 0)
	const from = 3*rate + 1234 // a seek, part way into a chunk
	const buffer = 4096
	for off := 0; off < len(stereo)/2; off += buffer {
		s.feed(int64(from+off), stereo[2*off:min(2*(off+buffer), len(stereo))])
	}
	period := float64(rate) * 60 / bpm
	end := int64(from + len(stereo)/2)
	checked := 0
	for frame := end; frame > end-4*int64(period); frame -= int64(period) / 3 {
		b, ok := s.beats.before(frame)
		if !ok {
			t.Fatalf("no beat kept before frame %d", frame)
		}
		off := math.Mod(float64(b-from), period)
		if off > period/2 {
			off -= period
		}
		if math.Abs(off) > 0.03*rate {
			t.Errorf("beat at frame %d is %.0f ms off the clicks", b, 1000*off/rate)
		}
		checked++
	}
	if checked == 0 {
		t.Fatal("nothing checked")
	}
}

// Alternating 95 and 190 BPM passages stay locked on 95 BPM instead of
// ping-ponging between 1× and 2× across verse/chorus transitions.
func TestVoteOctaveDoesNotPingPong(t *testing.T) {
	var v tempoVote
	at := readings(&v, 0, 60, 95, 0.85) // 15 s verse
	if math.Abs(v.shown-95) > 1 {
		t.Fatalf("initial shown %.1f, want 95", v.shown)
	}
	for cycle := range 3 {
		at = readings(&v, at, 60, 190, 0.85) // 15 s chorus
		if math.Abs(v.shown-95) > 1 {
			t.Fatalf("cycle %d chorus: shown %.1f, want 95", cycle, v.shown)
		}
		at = readings(&v, at, 60, 95, 0.85) // 15 s verse
		if math.Abs(v.shown-95) > 1 {
			t.Fatalf("cycle %d verse: shown %.1f, want 95", cycle, v.shown)
		}
	}
}

// A brief 190 BPM misread at the intro corrects to 95 BPM once 95 holds, and
// does not bounce back to 190 during a later 190 BPM chorus.
func TestVoteOctaveCorrectsBadIntro(t *testing.T) {
	var v tempoVote
	at := readings(&v, 0, 12, 190, 0.85) // 3 s intro misread
	if math.Abs(v.shown-190) > 1 {
		t.Fatalf("intro shown %.1f, want 190", v.shown)
	}
	at = readings(&v, at, 48, 95, 0.85) // 12 s of 95 BPM
	if math.Abs(v.shown-95) > 1 {
		t.Fatalf("after 12 s of 95 BPM: shown %.1f, want 95", v.shown)
	}
	_ = readings(&v, at, 60, 190, 0.85) // 15 s chorus at 190
	if math.Abs(v.shown-95) > 1 {
		t.Fatalf("after subsequent 190 chorus: shown %.1f, want 95", v.shown)
	}
}

// End-to-end 95 BPM track whose double-time hi-hats switch on and off every
// 10 s stays near 95 BPM throughout without jumping to 190 BPM.
func TestTempoOfVerseChorusHats(t *testing.T) {
	const rate, bpm = 44100, 95.0
	const totalSec = 40
	n := totalSec * rate
	stereo := make([]float32, 2*n)
	beat := float64(rate) * 60 / bpm
	for at := 0.0; at < float64(n); at += beat {
		for k := 0; k < 1200 && int(at)+k < n; k++ {
			v := float32(0.8 * math.Sin(2*math.Pi*55*float64(k)/float64(rate)) * math.Exp(-float64(k)/280))
			stereo[2*(int(at)+k)] += v
			stereo[2*(int(at)+k)+1] += v
		}
	}
	for at := 0.0; at < float64(n); at += beat / 2 {
		sec := int(at) / rate
		if (sec/10)%2 == 0 {
			continue // hats off during verses
		}
		for k := 0; k < 240 && int(at)+k < n; k++ {
			v := float32(0.75 * math.Sin(2*math.Pi*5000*float64(k)/float64(rate)) * math.Exp(-float64(k)/50))
			stereo[2*(int(at)+k)] += v
			stereo[2*(int(at)+k)+1] += v
		}
	}
	SetAnalyzing(true)
	defer SetAnalyzing(false)
	s := newSpectrum(rate, 0)
	const buffer = 4096
	for off := 0; off < len(stereo)/2; off += buffer {
		s.feed(int64(off), stereo[2*off:min(2*(off+buffer), len(stereo))])
		if shown, _, ok := s.tempo(); ok && math.Abs(shown-bpm) > 3 {
			t.Fatalf("at %.1f s: shown %.1f BPM, want about %v", float64(off)/rate, shown, bpm)
		}
	}
	if shown, _, ok := s.tempo(); !ok || math.Abs(shown-bpm) > 3 {
		t.Fatalf("final shown %.1f (ok=%v), want about %v", shown, ok, bpm)
	}
}
