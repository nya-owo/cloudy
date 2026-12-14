package app

import (
	"math"
	"testing"
	"time"
)

// The number shows what the analysis or the tap says, at the listener's own
// level for it: a reading at the wrong level is a ×2 or a ÷2 away.
func TestTempoShown(t *testing.T) {
	var v anView
	v.bpm = 120
	if got := v.tempoShown(); math.Abs(float64(got-120)) > 1e-6 {
		t.Errorf("tempoShown = %v, want 120", got)
	}
	v.scale = 2
	if got := v.tempoShown(); math.Abs(float64(got-240)) > 1e-6 {
		t.Errorf("doubled: tempoShown = %v, want 240", got)
	}
	v.scale = 0.5
	if got := v.tempoShown(); math.Abs(float64(got-60)) > 1e-6 {
		t.Errorf("halved: tempoShown = %v, want 60", got)
	}

	// The tap's own tempo is scaled the same way.
	var tapped anView
	clock := time.Unix(1700000000, 0)
	for range 5 {
		tapped.tap.tapAt(clock)
		clock = clock.Add(500 * time.Millisecond)
	}
	tapped.scale = 2
	if got := tapped.tempoShown(); math.Abs(float64(got-240)) > 1 {
		t.Errorf("tapped and doubled: tempoShown = %v, want about 240", got)
	}
}

// Scaling keeps the tempo within a range a song could be in.
func TestScaleTempoBounds(t *testing.T) {
	a := newTestApp()
	for range 4 {
		a.scaleTempo(2)
	}
	if a.an.scale != 4 {
		t.Errorf("doubling four times: scale %v, want 4", a.an.scale)
	}
	for range 6 {
		a.scaleTempo(0.5)
	}
	if a.an.scale != 0.25 {
		t.Errorf("halving six times: scale %v, want 0.25", a.an.scale)
	}
}
