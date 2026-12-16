package app

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"netease-music-mygo/internal/netease"
	"netease-music-mygo/internal/player"
)

func TestPlayModeSurvivesClearingQueue(t *testing.T) {
	session := isolateSessionPath(t)
	path := filepath.Join(t.TempDir(), "settings.json")
	a := newTestApp()
	a.settings = loadSettingsFrom(path)
	a.restoreSession()
	a.pl.Cue([]netease.Track{{ID: -1}})
	a.choosePlayMode(player.ModeShuffle)
	a.saveSession()
	if _, err := os.Stat(session); err != nil {
		t.Fatal(err)
	}
	a.pl.Changed = a.keepSession
	a.pl.Clear()
	if _, err := os.Stat(session); !os.IsNotExist(err) {
		t.Fatalf("session remains after clearing: %v", err)
	}

	b := newTestApp()
	b.settings = loadSettingsFrom(path)
	b.applyKeptPlayMode()
	b.restoreSession()
	if b.pl.Mode() != player.ModeShuffle || len(b.pl.Queue()) != 0 {
		t.Fatalf("restarted with mode %v and %d songs, want shuffle and no songs", b.pl.Mode(), len(b.pl.Queue()))
	}

	// Sequential is a real choice, even though its underlying value is zero.
	b.choosePlayMode(player.ModeOrder)
	c := newTestApp()
	c.settings = loadSettingsFrom(path)
	if mode := c.keptPlayMode(); mode == nil || *mode != player.ModeOrder {
		t.Fatalf("explicit sequential mode not saved: %v", mode)
	}
}

func TestRestoreSessionKeepsNewPlayModeChoice(t *testing.T) {
	for _, tc := range []struct {
		name    string
		order   []int
		at      int
		shuffle bool
		mode    player.PlayMode
		wantAt  int
	}{
		{"new shuffle", []int{0, 1, 2}, 2, false, player.ModeShuffle, 0},
		{"new sequential", []int{2, 0, 1}, 0, true, player.ModeOrder, 2},
		{"same shuffle keeps order", []int{1, 2, 0}, 1, true, player.ModeShuffle, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			session := isolateSessionPath(t)
			dir := t.TempDir()
			tracks := []netease.Track{
				{ID: -1, LocalPath: filepath.Join(dir, "a.mp3")},
				{ID: -2, LocalPath: filepath.Join(dir, "b.mp3")},
				{ID: -3, LocalPath: filepath.Join(dir, "c.mp3")},
			}
			s := playbackSession{Session: player.Session{
				Queue: tracks, Order: slices.Clone(tc.order), At: tc.at, Shuffle: tc.shuffle, Position: 2400,
			}}
			b, err := json.Marshal(s)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(session, b, 0o600); err != nil {
				t.Fatal(err)
			}
			a := newTestApp()
			defer a.pl.Clear()
			a.choosePlayMode(tc.mode)
			a.restoreSession()
			order, at := a.pl.PlayOrder()
			if a.pl.Mode() != tc.mode || at != tc.wantAt || a.pl.Current() == nil || a.pl.Current().ID != tracks[2].ID {
				t.Fatalf("restored wrong mode, index or track: mode=%v, order=%v, at=%d, track=%v", a.pl.Mode(), order, at, a.pl.Current())
			}
			if a.pl.Playing() || a.pl.Position() != 2400*time.Millisecond {
				t.Fatalf("restored wrong playback state: playing=%v, position=%v", a.pl.Playing(), a.pl.Position())
			}
			if tc.mode == player.ModeOrder && !slices.Equal(order, []int{0, 1, 2}) {
				t.Fatalf("sequential mode kept the shuffled order %v", order)
			}
			if tc.name == "same shuffle keeps order" && !slices.Equal(order, tc.order) {
				t.Fatalf("same mode unexpectedly reshuffled %v", order)
			}
		})
	}
}

func TestRoomAndRadioDoNotReplaceKeptPlayMode(t *testing.T) {
	a := newTestApp()
	a.choosePlayMode(player.ModeShuffle)
	a.together.in = true
	a.choosePlayMode(player.ModeOne)
	a.together.in = false
	a.pl.AttachRadio("test", nil)
	a.choosePlayMode(player.ModeLoop)
	if a.pl.Mode() != player.ModeLoop || *a.keptPlayMode() != player.ModeShuffle {
		t.Fatalf("temporary mode changed the keep: active=%v, kept=%v", a.pl.Mode(), *a.keptPlayMode())
	}
}

func TestNormalPlaylistPlayStillTurnsOffShuffle(t *testing.T) {
	a := newTestApp()
	defer a.pl.Clear()
	a.choosePlayMode(player.ModeShuffle)
	tracks := []netease.Track{
		{ID: -1, LocalPath: filepath.Join(t.TempDir(), "a.mp3")},
		{ID: -2, LocalPath: filepath.Join(t.TempDir(), "b.mp3")},
	}
	a.playList(tracks, false)
	order, at := a.pl.PlayOrder()
	if a.pl.Mode() != player.ModeLoop || at != 0 || !slices.Equal(order, []int{0, 1}) {
		t.Fatalf("normal playlist play changed: mode=%v, order=%v, at=%d", a.pl.Mode(), order, at)
	}
	if mode := a.keptPlayMode(); mode == nil || *mode != player.ModeShuffle {
		t.Fatalf("normal play overwrote the explicitly saved mode: %v", mode)
	}
}
