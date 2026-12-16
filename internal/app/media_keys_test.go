package app

import (
	"errors"
	"testing"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// keyRegistry stands in for the system's shortcut registry: it holds what
// it is asked for, unless refuse says otherwise, and held says what it holds.
func keyRegistry(t *testing.T, held map[string]bool, refuse func(acc string) bool) {
	t.Helper()
	oldRegister, oldUnregister := registerShortcut, unregisterShortcut
	registerShortcut = func(acc string, fn func()) error {
		if refuse != nil && refuse(acc) {
			return errors.New("taken")
		}
		held[acc] = true
		return nil
	}
	unregisterShortcut = func(acc string) { delete(held, acc) }
	t.Cleanup(func() { registerShortcut, unregisterShortcut = oldRegister, oldUnregister })
}

// The media keys, on by default, are Cloudy's own where the shortcut
// registry has them, whatever the 全局快捷键 switch says: they are the
// multimedia keyboard's, with a group of their own. Before, they only came
// by the system's media controls, and where those carry them to no app
// they did nothing at all.
func TestMediaKeysAreCloudysOwn(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.GlobalKeys = false
	held := map[string]bool{}
	keyRegistry(t, held, nil)
	a.applyGlobalKeys()
	want := 0
	if mediaKeysTaken {
		want = len(mediaKeys)
	}
	if len(held) != want {
		t.Fatalf("held %v, want the media keys and no more where the registry has them (%v)", held, mediaKeysTaken)
	}
}

// A media key's switch turns that one key off and on: off, Cloudy does not
// hold it, and the player takes no such command from the system's controls
// either; the other keys are as they were.
func TestMediaKeySwitch(t *testing.T) {
	if !mediaKeysTaken {
		t.Skip("the shortcut registry has no media keys here")
	}
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.GlobalKeys = false
	a.pl.MediaCommand = a.mediaCommandOn
	held := map[string]bool{}
	keyRegistry(t, held, nil)
	a.applyGlobalKeys()
	a.openSettingsAt(settingsSystem)
	tt := ui.NewTester(a.view, 1200, 800)
	tt.Frame()
	tt.Scroll(600, 400, 0, 100000)
	settle(tt)
	if err := tt.Click("启用下一首的多媒体按键"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if held["MediaNextTrack"] || !held["MediaPlayPause"] || !held["MediaPreviousTrack"] {
		t.Fatalf("next switched off, held %v", held)
	}
	if a.mediaCommandOn(mygo.MediaNext) || !a.mediaCommandOn(mygo.MediaPrevious) {
		t.Fatal("the player takes a next from the system's controls though it is off")
	}
	if err := tt.Click("启用下一首的多媒体按键"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !held["MediaNextTrack"] || !a.mediaCommandOn(mygo.MediaNext) {
		t.Fatalf("next switched on again, held %v", held)
	}
	if len(a.settings.MediaKeysOff) != 0 {
		t.Fatalf("still off: %v", a.settings.MediaKeysOff)
	}
}

// Where another app holds a media key, that key is taken, as a shortcut's
// is, and the others are held.
func TestMediaKeyHeldByAnotherApp(t *testing.T) {
	if !mediaKeysTaken {
		t.Skip("the shortcut registry has no media keys here")
	}
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.GlobalKeys = false
	held := map[string]bool{}
	keyRegistry(t, held, func(acc string) bool { return acc == "MediaNextTrack" })
	a.applyGlobalKeys()
	if !a.keys.taken["media-next"] || len(a.keys.taken) != 1 {
		t.Fatalf("taken %v, want only media-next", a.keys.taken)
	}
	if !held["MediaPlayPause"] || !held["MediaPreviousTrack"] {
		t.Fatalf("the other keys went with it: %v", held)
	}
}
