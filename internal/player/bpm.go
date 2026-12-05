package player

import (
	"math"
	"time"

	"github.com/marrasen/gunim/audio/beat"
)

// The tempo of what plays, heard by the beat follower of
// github.com/marrasen/gunim/audio/beat: the onsets of 40 bands of pitch,
// autocorrelated for the tempo, then placed by the dynamic programme of
// Ellis 2007 ("Beat Tracking by Dynamic Programming"). It follows what
// plays rather than the whole song, so it answers a few seconds in, and
// again where a seek lands.

// The follower's mistakes are known ones: it answers at half the real tempo
// where the drums thin out, at two thirds of it where a passage's onsets fit
// a beat and a half as well as a beat, and at four thirds of it where they
// fit the faster reading. Left alone it jumps between them from look to
// look, which of the listener's ten songs is what seventeen of the twenty
// wrong answers were: the real tempo times a half, two thirds or four
// thirds. So what it says is held, and only a reading that holds, and that
// is not the pulse heard slower, moves the tempo shown (tempoHold).

const (
	// hearAll is how much sound a look at the tempo hears. Longer than the
	// follower's six seconds: more onsets to line up, so a beat and a half
	// passes for a beat less often.
	hearAll = 8 * time.Second
	// slowest and fastest bound the tempo looked for. Higher than the
	// follower's 180 so that drum and bass at 178 is an answer of its own
	// rather than half of something.
	slowest, fastest = 60.0, 250.0
)

// follow writes the frames decoded, interleaved stereo, from frame at, to
// the beat follower, making it the first time, and holds what it says.
func (s *spectrum) follow(frames []float32, at int64) {
	if s.live == nil {
		s.live = beat.NewLive(s.rate)
		s.live.Hear = hearAll
		s.live.MinBPM, s.live.MaxBPM = slowest, fastest
		s.holdAt = at
	}
	if beats := s.live.Write(frames); len(beats) > 0 {
		s.beatN.Add(int64(len(beats)))
	}
	// A reading every quarter second of the sound, and what it says is
	// what the pane shows.
	if each := int64(sampleEach * float64(s.rate)); at-s.holdAt >= each {
		s.holdAt = at
		s.hold.step(float64(at)/float64(s.rate), s.live.BPM(), s.live.Confidence())
	}
	s.bpmVal.Store(math.Float64bits(s.hold.held))
	s.bpmConf.Store(math.Float64bits(s.live.Confidence()))
}

// forget drops what the beat follower heard, as on a seek: it was of
// another place in the song.
func (s *spectrum) forget() {
	s.live = nil
	s.holdAt = 0
	s.hold = tempoHold{}
	s.beatN.Store(0)
	s.bpmVal.Store(0)
	s.bpmConf.Store(0)
}

// ResetBPM drops what the analysis heard of the tempo, so that it hears it
// again from what plays from now on: the listener's right click on the
// number, for a stretch of the song it read wrong.
func (p *Player) ResetBPM() {
	if p.stream == nil {
		return
	}
	if _, spec := p.stream.source(); spec != nil {
		spec.forget()
	}
}

// tempo is the tempo held: beats a minute, how clearly the follower hears
// it from 0 to 1, and how many beats have fallen, true once there is one.
func (s *spectrum) tempo() (bpm, confidence float64, beats int64, ok bool) {
	bpm = math.Float64frombits(s.bpmVal.Load())
	confidence = math.Float64frombits(s.bpmConf.Load())
	beats = s.beatN.Load()
	return bpm, confidence, beats, bpm > 0
}

// raw is what the follower last said, before it is held, and how clearly:
// false until it has said one.
func (s *spectrum) raw() (bpm, confidence float64, ok bool) {
	bpm, confidence = s.hold.raw, s.hold.rawConf
	return bpm, confidence, bpm > 0
}

// AnalysisBPM returns the tempo the analysis hears in what plays, in beats
// a minute, how clearly it hears it, from 0 to 1, and how many beats have
// fallen: false until it hears a beat.
func (p *Player) AnalysisBPM() (bpm, confidence float64, beats int64, ok bool) {
	if p.stream == nil {
		return 0, 0, 0, false
	}
	_, spec := p.stream.source()
	if spec == nil {
		return 0, 0, 0, false
	}
	return spec.tempo()
}

// AnalysisBPMRaw returns what the beat follower says before it is held, in
// beats a minute, false until it says one.
func (p *Player) AnalysisBPMRaw() (bpm float64, ok bool) {
	if p.stream == nil {
		return 0, false
	}
	_, spec := p.stream.source()
	if spec == nil {
		return 0, false
	}
	bpm, _, ok = spec.raw()
	return bpm, ok
}

// How the readings are held.
const (
	// sure is how clear a reading has to be before it counts at all: below
	// it the sound is a break, or no beat is in it, and what shows holds.
	sure = 0.35
	// switchSure and switchFor are how clear, and how many seconds, a
	// reading of a tempo of its own has to hold to be taken.
	switchSure, switchFor = 0.5, 2.0
	// upSure and upFor are the same for a faster reading of the pulse
	// held: it is the same beat at one and a half times or twice it, and
	// the faster reading is the one a listener would tap.
	upSure, upFor = 0.4, 2.5
	// sampleEach is how much sound goes by between readings.
	sampleEach = 0.25
	// near is how close a ratio of two readings has to be to a ratio of
	// metrical levels: within two and a half per cent.
	near = 0.025
	// lapse is how long a candidate may go unheard before it is dropped:
	// the follower alternates its readings, holding a beat and a beat and
	// a half from one look to the next, so a candidate has to survive the
	// looks in between.
	lapse = 1.5
)

// tempoHold is the tempo shown, and the readings leading it there: one of
// the same pulse heard faster, to be taken once it holds, and one of a
// tempo of its own, likewise. Times are the sound's own seconds.
type tempoHold struct {
	held    float64
	up      float64 // a faster reading of the pulse held
	upAt    float64 // when it was first heard
	upSeen  float64 // when it was last heard
	try     float64 // a tempo of its own
	tryAt   float64
	trySeen float64
	raw     float64
	rawConf float64
}

// lapseOf drops a candidate that has not been heard for lapse seconds: the
// follower alternates its readings, and one that arrives every other look
// must still be able to earn the tempo shown.
func (h *tempoHold) lapseOf(at float64) {
	if h.up != 0 && at-h.upSeen > lapse {
		h.up = 0
	}
	if h.try != 0 && at-h.trySeen > lapse {
		h.try = 0
	}
}

// ratio reports whether r is q, or near it: readings are rounded and
// interpolated, so nothing is exact.
func ratio(r, q float64) bool { return math.Abs(r-q) <= near*q }

// step takes a reading of bpm, at seconds into the sound, heard as clearly
// as conf says, and moves the tempo held when the reading has earned it.
func (h *tempoHold) step(at, bpm, conf float64) {
	if bpm <= 0 || conf < sure {
		// A break, or no beat in it: what shows holds, as a listener
		// counting through a break does.
		return
	}
	h.raw, h.rawConf = bpm, conf
	if h.held == 0 {
		h.held = bpm
		return
	}
	// A candidate that stopped arriving is dropped, so an alternating
	// reading cannot keep one alive forever.
	h.lapseOf(at)
	switch r := bpm / h.held; {
	case ratio(r, 1):
		// The same pulse again: it neither starts nor ends a candidate.
	case ratio(r, 0.5), ratio(r, 2.0/3), ratio(r, 0.75), ratio(r, 0.8):
		// The pulse held, heard slower: what it answers where the drums
		// thin out, or where a beat and a half fits as well as a beat.
		// Never taken; the faster reading is the one a listener taps.
	case ratio(r, 1.5), ratio(r, 2), ratio(r, 1.25):
		// The pulse held, heard faster: taken once it holds, being the
		// reading a listener would give.
		if h.up != 0 && ratio(bpm/h.up, 1) {
			h.upSeen = at
			if at-h.upAt >= upFor {
				h.held, h.up, h.try = bpm, 0, 0
			}
			return
		}
		if conf >= upSure {
			h.up, h.upAt, h.upSeen = bpm, at, at
		}
	default:
		// A tempo of its own: taken once it holds, and is clear.
		if h.try != 0 && ratio(bpm/h.try, 1) {
			h.trySeen = at
			if at-h.tryAt >= switchFor && conf >= switchSure {
				h.held, h.up, h.try = bpm, 0, 0
			}
			return
		}
		if conf >= switchSure {
			h.try, h.tryAt, h.trySeen = bpm, at, at
		}
	}
}
