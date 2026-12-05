package app

import (
	"math"
	"testing"
	"time"
)

// A clock the tests drive by hand, so the timing is exact.
type tapClock struct{ at time.Time }

func newTapClock() *tapClock { return &tapClock{at: time.Unix(1700000000, 0)} }

func (c *tapClock) advance(d time.Duration) { c.at = c.at.Add(d) }
func (c *tapClock) now() time.Time          { return c.at }

// tapEvenly taps n times, a beat apart, leaving the clock on the last tap.
func tapEvenly(t *tapTempo, c *tapClock, n int, beat time.Duration) {
	for i := range n {
		if i > 0 {
			c.advance(beat)
		}
		t.tapAt(c.now())
	}
}

// Two taps are a tempo; one is not.
func TestTapNeedsTwo(t *testing.T) {
	var tempo tapTempo
	c := newTapClock()
	tempo.tapAt(c.now())
	if tempo.hasBPM {
		t.Errorf("one tap gave %.0f, want no tempo", tempo.bpm)
	}
	if len(tempo.taps) != 1 {
		t.Errorf("%d taps, want 1", len(tempo.taps))
	}
}

// Even taps give the tempo exactly.
func TestTapEven(t *testing.T) {
	for _, tc := range []struct {
		beat time.Duration
		bpm  float64
	}{
		{500 * time.Millisecond, 120},
		{400 * time.Millisecond, 150},
		{1000 * time.Millisecond, 60},
		{300 * time.Millisecond, 200},
	} {
		var tempo tapTempo
		c := newTapClock()
		tapEvenly(&tempo, c, 8, tc.beat)
		if !tempo.hasBPM || math.Abs(tempo.bpm-tc.bpm) > 1e-6 {
			t.Errorf("%v apart: %.6f, want %v", tc.beat, tempo.bpm, tc.bpm)
		}
	}
}

// A reset forgets the last tap too, so the next one is not measured against
// a tap from before it.
func TestTapResetForgetsTheLast(t *testing.T) {
	var tempo tapTempo
	c := newTapClock()
	tapEvenly(&tempo, c, 6, 500*time.Millisecond)

	tempo.reset()
	if tempo.hasBPM || len(tempo.taps) != 0 {
		t.Fatalf("after a reset: %.0f bpm, %d taps", tempo.bpm, len(tempo.taps))
	}
	c.advance(5 * time.Second)
	tempo.tapAt(c.now())
	if tempo.hasBPM || len(tempo.taps) != 1 {
		t.Errorf("one tap after a reset: %.0f bpm, %d taps", tempo.bpm, len(tempo.taps))
	}
}

// A long gap starts a new measurement.
func TestTapLongGap(t *testing.T) {
	var tempo tapTempo
	c := newTapClock()
	tapEvenly(&tempo, c, 6, 500*time.Millisecond)

	c.advance(4 * time.Second)
	if got := tempo.tapAt(c.now()); got != tapRestarted {
		t.Errorf("after four seconds: %v, want a restart", got)
	}
	if tempo.hasBPM {
		t.Errorf("after a restart: %.0f bpm, want none", tempo.bpm)
	}
	c.advance(400 * time.Millisecond)
	tapEvenly(&tempo, c, 7, 400*time.Millisecond)
	if math.Abs(tempo.bpm-150) > 1e-6 {
		t.Errorf("taps 400 ms apart: %.6f, want 150", tempo.bpm)
	}
}

// A tap closer than 125 ms is a key repeat, not a beat.
func TestTapTooClose(t *testing.T) {
	var tempo tapTempo
	c := newTapClock()
	tapEvenly(&tempo, c, 5, 500*time.Millisecond)
	before := len(tempo.taps)
	c.advance(40 * time.Millisecond)
	if got := tempo.tapAt(c.now()); got != tapIgnored {
		t.Errorf("a tap 40 ms after: %v, want ignored", got)
	}
	if len(tempo.taps) != before {
		t.Errorf("%d taps after a key repeat, want %d", len(tempo.taps), before)
	}
}

// One misfired tap does not move the tempo.
func TestTapOneStray(t *testing.T) {
	var tempo tapTempo
	c := newTapClock()
	tapEvenly(&tempo, c, 8, 500*time.Millisecond)
	steady := tempo.bpm

	c.advance(250 * time.Millisecond)
	tempo.tapAt(c.now())
	if math.Abs(tempo.bpm-steady) > 1e-6 {
		t.Errorf("after one stray tap: %.6f, want %.6f", tempo.bpm, steady)
	}
}

// Two misfires in a row mean the tempo changed, and start again on them.
func TestTapTwoStrays(t *testing.T) {
	var tempo tapTempo
	c := newTapClock()
	tapEvenly(&tempo, c, 8, 500*time.Millisecond)

	c.advance(250 * time.Millisecond)
	if got := tempo.tapAt(c.now()); got != tapIgnored {
		t.Fatalf("the first stray: %v, want ignored", got)
	}
	c.advance(250 * time.Millisecond)
	if got := tempo.tapAt(c.now()); got != tapRestarted {
		t.Fatalf("the second stray: %v, want a restart", got)
	}
	c.advance(250 * time.Millisecond)
	tapEvenly(&tempo, c, 8, 250*time.Millisecond)
	if math.Abs(tempo.bpm-240) > 1e-6 {
		t.Errorf("taps 250 ms apart: %.6f, want 240", tempo.bpm)
	}
}

// Jitter averages out instead of accumulating.
func TestTapJitter(t *testing.T) {
	var tempo tapTempo
	c := newTapClock()
	tempo.tapAt(c.now())
	for _, ms := range []int{470, 530, 480, 520, 495, 505, 510, 490} {
		c.advance(time.Duration(ms) * time.Millisecond)
		tempo.tapAt(c.now())
	}
	if tempo.bpm < 119 || tempo.bpm > 121 {
		t.Errorf("jittered taps: %.2f, want about 120", tempo.bpm)
	}
	if tempo.stable < 0.5 {
		t.Errorf("stability %.2f, want the jitter to read as steady", tempo.stable)
	}
}

// Only the last window of taps counts: a sloppy start ages out.
func TestTapWindow(t *testing.T) {
	var tempo tapTempo
	c := newTapClock()
	tempo.tapAt(c.now())
	c.advance(900 * time.Millisecond) // deliberately off the tempo
	tempo.tapAt(c.now())
	c.advance(500 * time.Millisecond)
	tapEvenly(&tempo, c, 20, 500*time.Millisecond)
	if math.Abs(tempo.bpm-120) > 1e-6 {
		t.Errorf("after twenty even taps: %.6f, want 120", tempo.bpm)
	}
	if len(tempo.taps) != tapWindow {
		t.Errorf("%d taps kept, want the window's %d", len(tempo.taps), tapWindow)
	}
}
