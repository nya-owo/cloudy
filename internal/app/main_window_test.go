package app

import "testing"

// The small window closes the large one it replaced, and the large one is
// made again when the listener comes back to it: everywhere that reaches
// for it has to do without it in between (the user, 2026-12-08).
func TestThePathsToTheMainWindowDoWithoutIt(t *testing.T) {
	a := newTestApp()
	// Closed there, as the small window's morph goes out: the window is
	// gone, and the app goes on.
	a.win = nil
	a.hideMain()
	a.toggleWindow()
	a.closeMain()
	a.showMain()
	a.barOnScreen()
	a.post(func() {})
	quit := false
	a.postQuiet(func() bool { return false })(func() { quit = true })
	if quit {
		t.Errorf("postQuiet ran its work without a window: tests have none to take a frame")
	}
}

// closeMain keeps the place the window was for a minute, so that the one
// made again comes back there rather than where it starts.
func TestCloseMainKeepsThePlaceForAMinute(t *testing.T) {
	a := newTestApp()
	if !mainWindowAt.at.IsZero() {
		t.Fatalf("a place was kept before any window was closed: %v", mainWindowAt.at)
	}
	a.closeMain()
	if !mainWindowAt.at.IsZero() {
		t.Errorf("closing no window kept a place: %v", mainWindowAt.at)
	}
	if keepsMainWindowFor.String() != "1m0s" {
		t.Errorf("the place is kept for %v, want a minute", keepsMainWindowFor)
	}
}
