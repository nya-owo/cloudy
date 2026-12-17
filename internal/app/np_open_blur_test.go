package app

import "testing"

// While Now Playing opens or closes, no line of the lyrics is blurred: each
// would be a layer blurred every frame of the motion, as large as the
// window lets it be (#293). Landed, they are as before.
func TestNpLineBlurWaitsForLanding(t *testing.T) {
	for _, d := range []float32{1, 2, 5} {
		if got := npLineBlur(d, 1, false); got != 0 {
			t.Errorf("opening, a line %v away blurred %v", d, got)
		}
	}
	if got, want := npLineBlur(1, 1, true), float32(1.8); got != want {
		t.Errorf("landed, a line away blurred %v, want %v", got, want)
	}
	if got, want := npLineBlur(9, 1, true), float32(8); got != want {
		t.Errorf("landed, far lines blurred %v, want the cap %v", got, want)
	}
}
