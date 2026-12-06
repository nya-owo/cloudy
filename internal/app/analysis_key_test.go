package app

import "testing"

// The key of pitch classes heard as a key's profile is that key, major or
// minor; silence has none.
func TestKeyOfProfiles(t *testing.T) {
	var g, a [12]float32
	for i := range 12 {
		g[(7+i)%12] = float32(keyMajor[i])
		a[(9+i)%12] = float32(keyMinor[i])
	}
	if name, sure := keyOf(g); name != "G 大调" || sure <= 0 {
		t.Errorf("G major's profile: %q, sure %.2f", name, sure)
	}
	if name, _ := keyOf(a); name != "A 小调" {
		t.Errorf("A minor's profile: %q", name)
	}
	if name, _ := keyOf([12]float32{}); name != "" {
		t.Errorf("silence: %q", name)
	}
}

// Natural minor (Am-G-F-E) and pop major (C-G-Am-F) chord progressions resolve
// to their respective keys rather than swapping relative major/minor.
func TestKeyOfNaturalMinorAndChords(t *testing.T) {
	// Natural A minor progression: Am (A,C,E) + G (G,B,D) + F (F,A,C) + E (E,G#,B),
	// with tonic A slightly emphasized in bass/melody.
	am := [12]float32{
		0: 0.7, // C
		2: 0.4, // D
		4: 0.8, // E
		5: 0.5, // F
		7: 0.5, // G
		8: 0.3, // G#
		9: 1.0, // A
		11: 0.6, // B
	}
	if name, sure := keyOf(am); name != "A 小调" || sure <= 0 {
		t.Errorf("natural A minor progression: %q (sure %.3f), want A 小调", name, sure)
	}

	// Pure natural A minor (Am-F-C-G, zero G#).
	amPure := [12]float32{
		0:  0.7, // C
		2:  0.4, // D
		4:  0.8, // E
		5:  0.5, // F
		7:  0.7, // G
		9:  1.0, // A
		11: 0.5, // B
	}
	if name, sure := keyOf(amPure); name != "A 小调" || sure <= 0 {
		t.Errorf("pure natural A minor progression: %q (sure %.3f), want A 小调", name, sure)
	}

	// C major pop progression: C (C,E,G) + G (G,B,D) + Am (A,C,E) + F (F,A,C),
	// with tonic C emphasized.
	cmaj := [12]float32{
		0:  1.0, // C
		2:  0.4, // D
		4:  0.8, // E
		5:  0.5, // F
		7:  0.9, // G
		9:  0.5, // A
		11: 0.5, // B
	}
	if name, sure := keyOf(cmaj); name != "C 大调" || sure <= 0 {
		t.Errorf("C major progression: %q (sure %.3f), want C 大调", name, sure)
	}
}

// A D-major pentatonic verse with strong A/E and subdominant G (no G#) stays
// D major rather than flipping to the dominant A major.
func TestKeyOfDPentatonicWithBassG(t *testing.T) {
	// C=0, D=2, E=4, F#=6, G=7, A=9, B=11
	dPent := [12]float32{
		2:  0.82, // D
		4:  0.85, // E
		6:  0.65, // F#
		7:  0.55, // G (natural 4th, distinguishes D major from A major)
		9:  0.95, // A
		11: 0.50, // B
	}
	if name, sure := keyOf(dPent); name != "D 大调" || sure <= 0 {
		t.Errorf("D pentatonic with G: %q (sure %.3f), want D 大调", name, sure)
	}
}

// keyUpdate holds the current key when a rival only leads by less than
// keyHysteresis, and switches once the lead crosses the threshold.
func TestKeyUpdateHysteresis(t *testing.T) {
	var cProf, aProf [12]float32
	for i := range 12 {
		cProf[i] = float32(keyMajor[i])
		aProf[(9+i)%12] = float32(keyMinor[i])
	}
	// Blend near the boundary between C major and A minor until A minor leads
	// by a tiny (< keyHysteresis) margin, and verify keyUpdate holds C major.
	var tinyLead [12]float32
	foundTiny := false
	for step := 1; step < 1000; step++ {
		alpha := float32(step) / 1000
		var mix [12]float32
		for i := range 12 {
			mix[i] = (1-alpha)*cProf[i] + alpha*aProf[i]
		}
		if name, sure := keyOf(mix); name == "A 小调" && sure > 0 && sure < keyHysteresis {
			tinyLead = mix
			foundTiny = true
			break
		}
	}
	if !foundTiny {
		t.Fatal("could not construct a near-tie chroma between C major and A minor")
	}
	if name, _ := keyUpdate("C 大调", tinyLead); name != "C 大调" {
		t.Errorf("tiny lead switched key to %q, want C 大调 held", name)
	}
	if name, _ := keyUpdate("C 大调", aProf); name != "A 小调" {
		t.Errorf("clear lead stayed %q, want A 小调", name)
	}
}
