package app

import (
	"math"
	"sort"
	"time"
)

// tapTempo turns a stream of taps into a tempo, as the TapBPM project does
// it (2.0.0, Core/TapTempo.cs, https://github.com/vipszsz/TAP-BPM, MIT,
// © 2025 Vipz), ported to Go:
//
//   - the estimate is a least-squares fit of the tap times against their
//     beat numbers, so every tap counts and one shaky tap barely moves it,
//     where the mean of the gaps would throw all but the first and last
//     away;
//   - only the last 16 taps count, so a sloppy start stops weighing on the
//     number forever;
//   - a tap closer than 125 ms to the one before is a key repeat, not a
//     beat;
//   - a gap longer than 2.5 s starts a new measurement;
//   - a gap far from the median gap (below 0.62 of it or above 1.62) is a
//     misfired tap and is dropped, unless two come in a row, which is a
//     tempo change and starts a new measurement on those two;
//   - stability, 0 to 1, says how even the gaps are: 1 per cent off the
//     beat reads as rock solid, 10 per cent as unusable.
const (
	tapWindow      = 16
	tapResetGap    = 2500.0 // ms
	tapMinInterval = 125.0  // ms, about 480 a minute
	tapOutlierLow  = 0.62
	tapOutlierHigh = 1.62
)

// tapResult is what a tap did.
type tapResult int

const (
	tapAccepted  tapResult = iota // it counts
	tapIgnored                    // a key repeat, or a misfire dropped
	tapRestarted                  // a new measurement began with it
)

// tapTempo is the taps, and the tempo they make.
type tapTempo struct {
	// base is the first tap's time, so the times kept stay small enough
	// for a float64 to hold to the nanosecond.
	base     int64
	hasBase  bool
	taps     []float64 // tap times, ms from base
	last     float64   // the last tap made, taken or not
	hasLast  bool
	outliers int
	bpm      float64
	stable   float64
	hasBPM   bool
	hasStab  bool
}

// tapAt takes a tap at at, and reports what it did.
func (t *tapTempo) tapAt(at time.Time) tapResult {
	if !t.hasBase {
		t.base, t.hasBase = at.UnixNano(), true
	}
	now := float64(at.UnixNano()-t.base) / 1e6
	previous := t.last
	if t.hasLast {
		gap := now - previous
		switch {
		case gap < tapMinInterval:
			return tapIgnored // a key repeat or a double strike
		case gap > tapResetGap:
			t.start(now)
			return tapRestarted
		case len(t.taps) >= 3:
			median := t.medianGap()
			if gap < median*tapOutlierLow || gap > median*tapOutlierHigh {
				t.last = now
				// One wild gap is usually a fumbled or missed tap, and is
				// dropped. Two in a row mean the tempo really changed, and
				// those two taps are the evidence for the new one.
				if t.outliers++; t.outliers >= 2 {
					t.start(previous)
					t.taps = append(t.taps, now)
					t.recalculate()
					return tapRestarted
				}
				return tapIgnored
			}
		}
	}
	t.outliers = 0
	t.last, t.hasLast = now, true
	t.taps = append(t.taps, now)
	if len(t.taps) > tapWindow {
		t.taps = t.taps[1:]
	}
	t.recalculate()
	return tapAccepted
}

// reset forgets the taps, and the last one made too: the first tap after
// a reset is not measured against a tap from before it.
func (t *tapTempo) reset() {
	t.taps = t.taps[:0]
	t.hasLast = false
	t.last = 0
	t.outliers = 0
	t.hasBPM, t.hasStab = false, false
	t.bpm, t.stable = 0, 0
}

// start begins a new measurement with the tap at at.
func (t *tapTempo) start(at float64) {
	t.taps = t.taps[:0]
	t.outliers = 0
	t.hasBPM, t.hasStab = false, false
	t.bpm, t.stable = 0, 0
	t.last, t.hasLast = at, true
	t.taps = append(t.taps, at)
}

// medianGap is the middle of the gaps between the taps.
func (t *tapTempo) medianGap() float64 {
	gaps := t.gaps()
	sort.Float64s(gaps)
	mid := len(gaps) / 2
	if len(gaps)%2 == 0 {
		return (gaps[mid-1] + gaps[mid]) / 2
	}
	return gaps[mid]
}

// gaps are the times between the taps.
func (t *tapTempo) gaps() []float64 {
	out := make([]float64, 0, len(t.taps)-1)
	for i := 1; i < len(t.taps); i++ {
		out = append(out, t.taps[i]-t.taps[i-1])
	}
	return out
}

// recalculate fits the beat and its length to the taps: the tempo, and how
// evenly they came.
func (t *tapTempo) recalculate() {
	n := len(t.taps)
	if n < 2 {
		t.hasBPM, t.hasStab = false, false
		t.bpm, t.stable = 0, 0
		return
	}
	// Least squares of the tap times against their beat numbers: the fit
	// uses every tap, so one shaky one barely moves the result.
	meanIndex := float64(n-1) / 2
	var meanTime float64
	for _, v := range t.taps {
		meanTime += v
	}
	meanTime /= float64(n)
	var covariance, variance float64
	for i, v := range t.taps {
		d := float64(i) - meanIndex
		covariance += d * (v - meanTime)
		variance += d * d
	}
	period := covariance / variance
	if period <= 0 {
		t.hasBPM, t.hasStab = false, false
		t.bpm, t.stable = 0, 0
		return
	}
	t.bpm = clampFloat(60000/period, 20, 999)
	t.hasBPM = true
	t.stable, t.hasStab = t.stability(period)
}

// stability is how even the beat is, from 0 to 1, against how far the gaps
// stray from the beat found.
func (t *tapTempo) stability(period float64) (float64, bool) {
	if len(t.taps) < 4 {
		return 0, false
	}
	gaps := t.gaps()
	var mean float64
	for _, g := range gaps {
		mean += g
	}
	mean /= float64(len(gaps))
	var squares float64
	for _, g := range gaps {
		squares += (g - mean) * (g - mean)
	}
	deviation := math.Sqrt(squares / float64(len(gaps)))
	// Within 1 per cent of the beat reads as rock solid, 10 per cent off
	// as unusable.
	relative := deviation / period
	return clampFloat(1-(relative-0.01)/0.09, 0, 1), true
}

func clampFloat(v, lo, hi float64) float64 { return math.Max(lo, math.Min(hi, v)) }
