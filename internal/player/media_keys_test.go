package player

import (
	"testing"

	"github.com/egoist/mygo"
)

// A media command the listener switched off is neither offered to the
// system's controls nor taken; switched on again, it is both, and the key
// does its work.
func TestMediaCommandSwitchedOff(t *testing.T) {
	p, ch := gaplessPlayer(t)
	next := false
	p.MediaCommand = func(cmd mygo.MediaCommand) bool { return cmd != mygo.MediaNext || next }
	if got, want := p.mediaCommands(), mygo.MediaPlay|mygo.MediaPause|mygo.MediaPrevious|mygo.MediaSeek; got != want {
		t.Fatalf("with next off, offered %b, want %b", got, want)
	}
	p.mediaCommand(mygo.MediaNext, 0)
	if p.Current().ID != 1 {
		t.Fatalf("a next switched off went on to song %d", p.Current().ID)
	}
	next = true
	if got, want := p.mediaCommands(), mygo.MediaPlay|mygo.MediaPause|mygo.MediaNext|mygo.MediaPrevious|mygo.MediaSeek; got != want {
		t.Fatalf("with next on, offered %b, want %b", got, want)
	}
	p.mediaCommand(mygo.MediaNext, 0)
	finishNavigation(t, p, ch)
	if p.Current().ID != 2 {
		t.Fatalf("a next switched on stayed on song %d", p.Current().ID)
	}
}
