package player

import (
	"math"
	"math/rand/v2"
	"testing"
)

// A 1 kHz tone at -20 dBFS in both channels is about -20 LUFS (EBU
// R128's reference, the K-weighting near flat there), and its peak is
// its amplitude; an A held is the pitch class A.
func TestAnalysisLoudnessPeakAndPitch(t *testing.T) {
	const rate = 44100
	tone := func(hz, amp float64, frames int) []float32 {
		out := make([]float32, frames*2)
		for i := range frames {
			v := float32(amp * math.Sin(2*math.Pi*hz*float64(i)/rate))
			out[2*i], out[2*i+1] = v, v
		}
		return out
	}
	SetAnalyzing(true)
	defer SetAnalyzing(false)
	s := newSpectrum(rate, 0)
	const chunks = 200 // ~4.6 s, past the short-term's 3 s
	s.feed(0, tone(1000, 0.1, fftSize*chunks))
	an := s.analyzer()
	per := float64(rate) / fftSize
	for _, n := range []int{int(math.Round(0.4 * per)), int(math.Round(3 * per))} {
		ms, ok := an.loudness(chunks-1, n)
		if !ok {
			t.Fatalf("%d chunks not measured", n)
		}
		if lufs := lufsOf(ms); math.Abs(lufs+20) > 0.6 {
			t.Errorf("over %d chunks: %.2f LUFS, want about -20", n, lufs)
		}
	}
	if p := an.peakOver(chunks-1, 40); math.Abs(float64(p)-0.1) > 0.002 {
		t.Errorf("peak %.4f, want 0.1", p)
	}

	s = newSpectrum(rate, 0)
	s.feed(0, tone(440, 0.3, fftSize*64))
	an = s.analyzer()
	if an.keyN == 0 {
		t.Fatal("no pitch measured")
	}
	best := 0
	for c := range an.chroma {
		if an.chroma[c] > an.chroma[best] {
			best = c
		}
	}
	if best != 9 {
		t.Errorf("440 Hz is pitch class %d, want 9 (A): %.2f", best, an.chroma)
	}
}

// Decimated HPCP chroma resolves bass roots below 190 Hz (82.41 Hz E2), tracks
// detuned pitches (432 Hz A4), and rejects broadband white noise.
func TestAnalysisBassDetunedAndNoisePitch(t *testing.T) {
	const rate = 44100
	tone := func(hz, amp float64, frames int) []float32 {
		out := make([]float32, frames*2)
		for i := range frames {
			v := float32(amp * math.Sin(2*math.Pi*hz*float64(i)/rate))
			out[2*i], out[2*i+1] = v, v
		}
		return out
	}
	SetAnalyzing(true)
	defer SetAnalyzing(false)

	// Bass note E2 (82.41 Hz) -> pitch class 4 (E).
	s := newSpectrum(rate, 0)
	s.feed(0, tone(82.41, 0.3, fftSize*64))
	an := s.analyzer()
	if an.keyN == 0 || an.keyW <= 0 {
		t.Fatal("bass E2: no pitch measured")
	}
	best := 0
	for c := range an.chroma {
		if an.chroma[c] > an.chroma[best] {
			best = c
		}
	}
	if best != 4 {
		t.Errorf("82.41 Hz (E2) is pitch class %d, want 4 (E): %.2f", best, an.chroma)
	}

	// Detuned A4 (432 Hz, ~31.8 cents flat) -> pitch class 9 (A) with minimal leakage.
	s = newSpectrum(rate, 0)
	s.feed(0, tone(432, 0.3, fftSize*64))
	an = s.analyzer()
	if an.keyN == 0 || an.keyW <= 0 {
		t.Fatal("detuned 432 Hz: no pitch measured")
	}
	best = 0
	for c := range an.chroma {
		if an.chroma[c] > an.chroma[best] {
			best = c
		}
	}
	if best != 9 {
		t.Errorf("432 Hz is pitch class %d, want 9 (A): %.2f", best, an.chroma)
	}
	if an.chroma[8] > 0.25*an.chroma[9] || an.chroma[10] > 0.25*an.chroma[9] {
		t.Errorf("432 Hz leaked into neighbours: G#=%.3f A=%.3f A#=%.3f", an.chroma[8], an.chroma[9], an.chroma[10])
	}

	// Broadband white noise should produce negligible weighted chroma.
	rng := rand.New(rand.NewPCG(1, 2))
	noise := make([]float32, fftSize*64*2)
	for i := 0; i < len(noise); i += 2 {
		v := float32((rng.Float64()*2 - 1) * 0.25)
		noise[i], noise[i+1] = v, v
	}
	s = newSpectrum(rate, 0)
	s.feed(0, noise)
	an = s.analyzer()
	avgW := 0.0
	if an.keyN > 0 {
		avgW = an.keyW / float64(an.keyN)
	}
	if avgW > 0.25 {
		t.Errorf("white noise mean frameWeight %.3f too high (keyN=%d, keyW=%.3f)", avgW, an.keyN, an.keyW)
	}
}
