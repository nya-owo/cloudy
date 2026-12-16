package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"

	"github.com/egoist/mygo"

	"netease-music-mygo/internal/player"
)

// Where playback was left is kept in session.json in the user data
// directory: on quitting, and every little while as it plays, in case the
// app does not get to quit.

var sessionPath = func() (string, error) {
	dir, err := mygo.App.Path(mygo.PathUserData)
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, "session.json"), nil
}

// playbackSession keeps the queue and its playlist source in the same file.
type playbackSession struct {
	player.Session
	Playlist *resumeSource `json:"playlist,omitempty"`
}

// keptPlayMode ignores invalid values in the settings file.
func (a *app) keptPlayMode() *player.PlayMode {
	mode := a.settings.PlayMode
	if mode == nil || *mode < player.ModeOrder || *mode > player.ModeShuffle {
		return nil
	}
	return mode
}

func (a *app) applyKeptPlayMode() {
	if mode := a.keptPlayMode(); mode != nil {
		a.pl.SetMode(*mode)
	}
}

func (a *app) choosePlayMode(mode player.PlayMode) {
	a.pl.SetMode(mode)
	a.rememberPlayMode(mode)
}

func (a *app) cyclePlayMode() {
	mode := (a.pl.Mode() + 1) % 4
	a.choosePlayMode(mode)
	a.say("mode", mode.Name())
}

func (a *app) rememberPlayMode(mode player.PlayMode) {
	if a.inTogether() || a.pl.Radio() != "" {
		return
	}
	if !a.restored {
		a.modeChosenAtBoot = true
	}
	if old := a.keptPlayMode(); old == nil || *old != mode {
		a.settings.PlayMode = &mode
		_ = a.settings.save()
	}
}

// saveSession keeps where playback is, if it moved on since last kept,
// and drops the kept file once the queue is emptied.
func (a *app) saveSession() {
	a.followResume()
	a.saveResume()
	s, ok := a.pl.Session()
	if !ok {
		if len(a.pl.Queue()) == 0 && a.savedSession != "" {
			path, err := sessionPath()
			if err != nil {
				return
			}
			if err := os.Remove(path); err == nil || os.IsNotExist(err) {
				a.savedSession = ""
			}
		}
		return
	}
	snapshot := playbackSession{Session: s}
	if r := &a.resume; s.Radio == "" && r.from > 0 && r.gen == a.pl.RadioGeneration() {
		snapshot.Playlist = &resumeSource{ID: r.from, Songs: r.songs}
	}
	b, err := json.Marshal(snapshot)
	if err != nil || string(b) == a.savedSession {
		return
	}
	path, err := sessionPath()
	if err != nil {
		return
	}
	if writeFileAtomic(path, b, 0o600) == nil {
		a.savedSession = string(b)
	}
}

// sessionEvery is how long after playback changed, and how often as it
// plays, the session is kept.
const sessionEvery = 30 * time.Second

// keepSession saves the session a while after playback changed, and every
// while again as it plays. Paused, nothing is due, and the app sleeps.
func (a *app) keepSession() {
	if len(a.pl.Queue()) == 0 {
		a.saveSession()
		return
	}
	if a.sessionDue {
		return
	}
	a.sessionDue = true
	sessionAfter(sessionEvery, func() {
		a.sessionDue = false
		a.saveSession()
		if a.pl.Playing() {
			a.keepSession()
		}
	})
}

// sessionAfter runs fn on the main thread after d, without redrawing a
// window as Update would.
var sessionAfter = func(d time.Duration, fn func()) {
	time.AfterFunc(d, func() { mygo.RunOnMain(fn) })
}

// restoreSession picks up playback where it was left, paused, once the
// listener's session is back: the songs they may play depend on it.
func (a *app) restoreSession() {
	if a.restored {
		return
	}
	a.restored = true
	path, err := sessionPath()
	if err != nil {
		return
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return
	}
	var s playbackSession
	if json.Unmarshal(b, &s) != nil {
		return
	}
	a.savedSession = string(b)
	var override *player.PlayMode
	// Keep the existing queue's mode and exact order unless the listener
	// chose a different mode while waiting for it to be restored.
	if a.modeChosenAtBoot && !a.inTogether() && s.Radio == "" {
		override = a.keptPlayMode()
	}
	if !a.pl.RestoreWithMode(s.Session, override) {
		return
	}
	// Older settings didn't have a mode separate from the queue.
	if s.Radio == "" && a.keptPlayMode() == nil {
		a.rememberPlayMode(a.pl.Mode())
	}
	a.loadResume()
	r := &a.resume
	r.from, r.songs, r.gen = 0, nil, a.pl.RadioGeneration()
	if p := s.Playlist; s.Radio == "" && p != nil && p.ID > 0 && len(p.Songs) > 0 {
		r.from, r.songs = p.ID, p.Songs
	}
	// Kept from the last run, the songs say what the listener could play
	// then: a membership renewed since lets them play more.
	a.recheckQueue(true)
	if s.Radio != "" && a.pl.Current() != nil {
		a.pl.AttachRadio(s.Radio, a.radioFeed(s.Radio))
	}
}
