package player

import (
	"fmt"
	"math"
	"testing"

	frame "netease-music-mygo/internal/flacframe"
)

// Every FLAC speaker reaches the correct stereo side; decoding only the
// first two channels used to discard center vocals, bass and surrounds.
func TestFLACDownmixSpeakers(t *testing.T) {
	s := math.Sqrt2 / 2
	for _, tc := range []struct {
		name    string
		weights [][2]float64
	}{
		{"mono", [][2]float64{{1, 1}}},
		{"stereo", [][2]float64{{1, 0}, {0, 1}}},
		{"3.0", [][2]float64{{1, 0}, {0, 1}, {s, s}}},
		{"quad", [][2]float64{{1, 0}, {0, 1}, {s, 0}, {0, s}}},
		{"5.0", [][2]float64{{1, 0}, {0, 1}, {s, s}, {s, 0}, {0, s}}},
		{"5.1", [][2]float64{{1, 0}, {0, 1}, {s, s}, {.5, .5}, {s, 0}, {0, s}}},
		{"6.1", [][2]float64{{1, 0}, {0, 1}, {s, s}, {.5, .5}, {.5, .5}, {s, 0}, {0, s}}},
		{"7.1", [][2]float64{{1, 0}, {0, 1}, {s, s}, {.5, .5}, {s, 0}, {0, s}, {s, 0}, {0, s}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := &frame.Frame{Header: frame.Header{BlockSize: uint16(len(tc.weights)), BitsPerSample: 16}}
			for ch := range tc.weights {
				samples := make([]int32, len(tc.weights))
				samples[ch] = 8192 // one isolated speaker at one-quarter full scale
				f.Subframes = append(f.Subframes, &frame.Subframe{Samples: samples})
			}
			var stream flacStream
			stream.decode(f)
			if len(stream.pend) != 2*len(tc.weights) {
				t.Fatalf("got %d samples, want %d", len(stream.pend), 2*len(tc.weights))
			}
			for ch, pair := range tc.weights {
				for side := range 2 {
					want := .25 * pair[side]
					if got := float64(stream.pend[2*ch+side]); math.Abs(got-want) > 1e-7 {
						t.Errorf("speaker %d side %d: %g, want %g", ch, side, got, want)
					}
				}
			}
		})
	}
}

// Summed speakers never clip, at any supported bit depth, and warmed
// multichannel decoding reuses its output buffer just as stereo does.
func TestFLACDownmixHeadroom(t *testing.T) {
	for channels := 3; channels <= 8; channels++ {
		for _, bits := range []uint8{16, 24, 32} {
			t.Run(fmt.Sprintf("%dch/%dbit", channels, bits), func(t *testing.T) {
				peak := int32(int64(1)<<(bits-1) - 1)
				floor := int32(-int64(1) << (bits - 1))
				f := &frame.Frame{Header: frame.Header{BlockSize: 3, BitsPerSample: bits}}
				for ch := 0; ch < channels; ch++ {
					f.Subframes = append(f.Subframes, &frame.Subframe{Samples: []int32{peak, floor, 0}})
				}
				var stream flacStream
				stream.decode(f)
				for i, sample := range stream.pend {
					want := []float64{1, -1, 0}[i/2]
					if math.Abs(float64(sample)) > 1 || math.Abs(float64(sample)-want) > 1e-7 {
						t.Errorf("sample %d: %g, want %g within full scale", i, sample, want)
					}
				}
				if allocs := testing.AllocsPerRun(20, func() { stream.decode(f) }); allocs != 0 {
					t.Errorf("warmed decode allocated %g times", allocs)
				}
			})
		}
	}
}

// A peak in one channel limits both in proportion, with no gain change
// for neighboring samples that already fit.
func TestFLACDownmixLinksStereoPeaks(t *testing.T) {
	f := &frame.Frame{Header: frame.Header{BlockSize: 3, BitsPerSample: 16}}
	for _, samples := range [][]int32{
		{16384, 16384, 16384}, {8192, 8192, 8192}, {0, 0, 0},
		{0, 0, 0}, {0, 32767, 0}, {0, 0, 0},
	} {
		f.Subframes = append(f.Subframes, &frame.Subframe{Samples: samples})
	}
	var stream flacStream
	stream.decode(f)
	rightAtPeak := float32(.25 / (.5 + (32767.0/32768)*(math.Sqrt2/2)))
	for i, want := range []float32{.5, .25, 1, rightAtPeak, .5, .25} {
		if got := stream.pend[i]; math.Abs(float64(got-want)) > 1e-7 {
			t.Errorf("sample %d = %g, want %g", i, got, want)
		}
	}
}

// A seek across surround frames skips the same source samples as stereo,
// without leaking samples decoded before the requested position.
func TestFLACDownmixSkipsFrames(t *testing.T) {
	f := &frame.Frame{Header: frame.Header{BlockSize: 3, BitsPerSample: 16}}
	for ch := range 6 {
		samples := []int32{0, 0, 0}
		if ch == 2 {
			samples = []int32{1000, 2000, 3000}
		}
		f.Subframes = append(f.Subframes, &frame.Subframe{Samples: samples})
	}
	stream := flacStream{skip: 4}
	stream.decode(f)
	if stream.skip != 1 || len(stream.pend) != 0 {
		t.Fatalf("whole skipped frame: skip=%d, pending=%v", stream.skip, stream.pend)
	}
	stream.decode(f)
	var full flacStream
	full.decode(f)
	if stream.skip != 0 || len(stream.pend) != 4 {
		t.Fatalf("partial skipped frame: skip=%d, pending=%v", stream.skip, stream.pend)
	}
	for i, sample := range stream.pend {
		if sample != full.pend[i+2] {
			t.Errorf("sample %d: %g, want %g", i, sample, full.pend[i+2])
		}
	}
}
