package beat

import (
	"math"
	"testing"
	"time"
)

// thumps is seconds of a low thump on every beat at bpm, interleaved stereo.
func thumps(rate int, bpm float64, seconds int) []float32 {
	n := seconds * rate
	out := make([]float32, 2*n)
	per := float64(rate) * 60 / bpm
	for at := 0.0; at < float64(n); at += per {
		for k := 0; k < 900 && int(at)+k < n; k++ {
			v := float32(math.Sin(2*math.Pi*55*float64(k)/float64(rate)) * math.Exp(-float64(k)/220))
			out[2*(int(at)+k)], out[2*(int(at)+k)+1] = v, v
		}
	}
	return out
}

// A steady beat is heard at its tempo, and the beats Write reports fall a
// beat apart, on the thumps, as times from the first frame written.
func TestLiveFollowsAThump(t *testing.T) {
	const rate, bpm = 44100, 120.0
	l := NewLive(rate)
	sound := thumps(rate, bpm, 12)
	var beats []time.Duration
	for off := 0; off < len(sound); off += 8192 {
		beats = append(beats, l.Write(sound[off:min(off+8192, len(sound))])...)
	}
	if got := l.BPM(); math.Abs(got-bpm) > 1 {
		t.Fatalf("tempo %.1f, want %v", got, bpm)
	}
	if l.Confidence() < 0.4 {
		t.Errorf("confidence %.2f for a steady beat", l.Confidence())
	}
	if len(beats) < 8 {
		t.Fatalf("%d beats in twelve seconds", len(beats))
	}
	for _, b := range beats[len(beats)-6:] {
		off := math.Mod(b.Seconds(), 0.5)
		if off > 0.25 {
			off -= 0.5
		}
		if math.Abs(off) > 0.03 {
			t.Errorf("beat at %v is %.0f ms off the thumps", b, off*1000)
		}
	}
}

// Strong double-time hi-hats over a 95 BPM kick do not pull Live up to 190 BPM.
func TestLiveResistsDoubleTimeHats(t *testing.T) {
	const rate, bpm = 44100, 95.0
	const seconds = 16
	n := seconds * rate
	sound := make([]float32, 2*n)
	beat := float64(rate) * 60 / bpm
	for at := 0.0; at < float64(n); at += beat {
		for k := 0; k < 1200 && int(at)+k < n; k++ {
			v := float32(0.8 * math.Sin(2*math.Pi*55*float64(k)/float64(rate)) * math.Exp(-float64(k)/280))
			sound[2*(int(at)+k)] += v
			sound[2*(int(at)+k)+1] += v
		}
	}
	for at := 0.0; at < float64(n); at += beat / 2 {
		for k := 0; k < 240 && int(at)+k < n; k++ {
			v := float32(0.7 * math.Sin(2*math.Pi*5000*float64(k)/float64(rate)) * math.Exp(-float64(k)/50))
			sound[2*(int(at)+k)] += v
			sound[2*(int(at)+k)+1] += v
		}
	}
	l := NewLive(rate)
	l.MinBPM, l.MaxBPM = 60, 250
	for off := 0; off < len(sound); off += 8192 {
		l.Write(sound[off:min(off+8192, len(sound))])
	}
	if got := l.BPM(); math.Abs(got-bpm) > 2 {
		t.Fatalf("tempo %.1f, want about %v (not double-time)", got, bpm)
	}
}
