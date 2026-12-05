package player

import (
	"math"
	"testing"
)

// A steady beat comes back at its tempo, and a seek forgets it.
func TestTempoOfClicks(t *testing.T) {
	const rate = 44100
	SetAnalyzing(true)
	defer SetAnalyzing(false)

	// Sixteen seconds of clicks half a second apart: 120 a minute.
	const seconds = 16
	n := seconds * rate
	stereo := make([]float32, 2*n)
	for at := 0; at < n; at += rate / 2 {
		for k := 0; k < 400 && at+k < n; k++ {
			v := float32(math.Sin(2*math.Pi*1000*float64(k)/rate) * math.Exp(-float64(k)/120))
			stereo[2*(at+k)] += v
			stereo[2*(at+k)+1] += v
		}
	}

	// As the decoder hands it over: a buffer at a time, not all at once.
	s := newSpectrum(rate, 0)
	const buffer = 4096
	for off := 0; off < n; off += buffer {
		end := min(off+buffer, n)
		s.feed(int64(off), stereo[2*off:2*end])
	}

	bpm, conf, beats, ok := s.tempo()
	if !ok {
		t.Fatalf("no tempo from clicks at 120")
	}
	if bpm < 117 || bpm > 123 {
		t.Errorf("bpm %.0f, want about 120", bpm)
	}
	if conf < 0.3 {
		t.Errorf("confidence %.2f, want a clear beat above 0.3", conf)
	}
	t.Logf("bpm %.1f, confidence %.2f, %d beats", bpm, conf, beats)
	if beats < 10 {
		t.Errorf("%d beats, want more", beats)
	}

	// A seek forgets what it heard of the old place.
	s.forget()
	if bpm, _, _, ok := s.tempo(); ok || bpm != 0 {
		t.Errorf("after a seek: %.0f bpm, ok %v, want none", bpm, ok)
	}
}

// The tempo held keeps through the readings the follower is known to get
// wrong (a half, two thirds), holds still where it hears no beat, and moves
// up to a faster reading of the same pulse, or to a tempo of its own.
func TestTempoHold(t *testing.T) {
	var h tempoHold
	h.step(0, 128, 0.9)
	if h.held != 128 {
		t.Fatalf("first reading: held %v, want 128", h.held)
	}

	// The drums thin out, and the onsets fit a beat and a half: it answers
	// at the half, then at two thirds. Neither is taken.
	for at := 0.5; at < 6; at += 0.5 {
		h.step(at, 64, 0.9)
		h.step(at+0.1, 85, 0.9)
	}
	if h.held != 128 {
		t.Errorf("after halves and thirds: held %v, want 128", h.held)
	}

	// A break, barely heard: nothing moves while it is unsure.
	for at := 6.0; at < 9; at += 0.5 {
		h.step(at, 116, 0.2)
	}
	if h.held != 128 {
		t.Errorf("through a break: held %v, want 128", h.held)
	}

	// The same pulse read faster: taken once it holds.
	for at := 10.0; at < 13.0; at += 0.5 {
		h.step(at, 192, 0.9)
	}
	if h.held != 192 {
		t.Errorf("after a faster reading: held %v, want 192", h.held)
	}

	// A tempo of its own, clear and long enough: taken.
	for at := 20.0; at < 23.0; at += 0.5 {
		h.step(at, 170, 0.8)
	}
	if h.held != 170 {
		t.Errorf("after a tempo of its own: held %v, want 170", h.held)
	}
}

// A reading that alternates with another still earns the tempo shown: the
// follower holds a beat and a beat and a half from look to look, so a
// candidate that arrives every other look must not be dropped by the look
// between.
func TestTempoHoldAlternating(t *testing.T) {
	var h tempoHold
	h.step(0, 93, 0.9)
	for at := 0.5; at < 5.0; at += 0.5 {
		h.step(at, 93, 0.9)
		h.step(at+0.25, 140, 0.9)
	}
	if h.held != 140 {
		t.Errorf("held %v after a faster reading every other look, want 140", h.held)
	}
}

// Four fifths is the pulse heard slower too: a quarter note against five,
// and not taken.
func TestTempoHoldFourFifths(t *testing.T) {
	var h tempoHold
	h.step(0, 156, 0.9)
	for at := 0.5; at < 5.0; at += 0.5 {
		h.step(at, 125, 0.9)
	}
	if h.held != 156 {
		t.Errorf("held %v after readings at four fifths, want 156", h.held)
	}
}
