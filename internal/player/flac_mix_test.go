package player

import (
	"math"
	"testing"

	frame "github.com/nya-owo/cloudy/internal/flacframe"
)

// A stereo output used to drop the singer and surrounds from a 5.1 FLAC.
func TestFLACSurroundStereo(t *testing.T) {
	f := &frame.Frame{Header: frame.Header{BlockSize: 6, BitsPerSample: 16}}
	for ch := range 6 {
		s := &frame.Subframe{Samples: make([]int32, 6)}
		// Center alone, left surround, right surround, LFE and a peak.
		if ch >= 2 {
			s.Samples[map[int]int{2: 1, 4: 2, 5: 3, 3: 4}[ch]] = 16384
		}
		s.Samples[5] = -32768
		f.Subframes = append(f.Subframes, s)
	}
	s := flacStream{skip: 1}
	s.decode(f)
	if len(s.pend) != 10 || s.skip != 0 {
		t.Fatalf("after seek: %v", s.pend)
	}
	const gain = .5 / math.Sqrt2 / (1 + math.Sqrt2)
	for i, want := range []float32{gain, gain, gain, 0, 0, gain, 0, 0, -1, -1} {
		if math.Abs(float64(s.pend[i]-want)) > 1e-6 {
			t.Fatalf("sample %d: %g, want %g", i, s.pend[i], want)
		}
	}
	// A subsequent stereo frame keeps the original channel gains.
	f.Subframes = f.Subframes[:2]
	s.decode(f)
	if len(s.pend) != 12 || s.pend[10] != -1 || s.pend[11] != -1 {
		t.Fatalf("stereo samples: %v", s.pend)
	}
}
