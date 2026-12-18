package app

import (
	"context"
	"testing"

	"github.com/nya-owo/cloudy/internal/music"
)

// A VIP song that still looks grey after NetEase is asked again (playGrey)
// is asked for its address: the daily picks' VIP songs play whole for listeners
// without VIP in the official client (#502). One that comes plays; none,
// and the toast says why.
func TestGreyVIPSongAsksForItsStream(t *testing.T) {
	vip := withRights(fixtureTrack(7, music.Track{Name: "会员歌", Duration: 200000}), 1, &fixturePrivilege{ID: 7, Pl: 0})
	asked := make(chan music.Ref, 1)
	streamProbe = func(_ context.Context, song music.Track, _ string) (*music.Stream, error) {
		asked <- song.Ref()
		return nil, music.ErrUnavailable
	}
	defer func(old func(context.Context, music.Track, string) (*music.Stream, error)) { streamProbe = old }(streamProbe)

	a := newTestApp()
	a.profile = &music.Account{ID: "1"}
	a.playIfStreams(playRequest{a.playGen, a.pl.Choice(), a.accountGen}, a.greyPress, vip, func(music.Track) {})
	if ref := wait(t, asked, "the stream"); ref != vip.Ref() {
		t.Fatalf("asked for %v", ref)
	}

	if vipToast(&music.Stream{URL: "https://m804.music.126.net/a.flac"}, nil) != "" {
		t.Error("a song with an address did not play")
	}
	if got := vipToast(nil, music.ErrUnavailable); got != "这首歌需要 VIP 才能播放" {
		t.Errorf("toast %q", got)
	}
}

// Each grey song pressed takes the place of the one before it: pressed
// one after the other, the last plays, whichever answer comes first; and
// what still loads is not dropped for a grey song (review).
func TestGreyPressTakesThePlaceOfTheOneBefore(t *testing.T) {
	a := newTestApp()
	gen := a.playGen
	tracks := []music.Track{fixtureTrack(7, music.Track{Source: music.NetEase, Unavailable: true}), fixtureTrack(8, music.Track{Source: music.NetEase, Unavailable: true})}
	a.playGrey(tracks, 0, func(music.Track) {})
	first := a.greyPress
	a.playGrey(tracks, 1, func(music.Track) {})
	if a.greyPress != first+1 || a.playGen != gen {
		t.Fatalf("presses %d → %d, play requests %d → %d", first, a.greyPress, gen, a.playGen)
	}
}

// A queued song pressed plays where it is once NetEase answers, the queue
// changed meanwhile, or not at all once gone (review).
func TestJumpQueuedFindsTheSong(t *testing.T) {
	a := newTestApp()
	x, y, z := fixtureTrack(1, music.Track{}), fixtureTrack(2, music.Track{}), fixtureTrack(3, music.Track{})
	a.pl.Cue([]music.Track{y, z})
	a.jumpQueued(2, z) // pressed at 2 of [x y z]; x left since
	if cur := a.pl.Current(); cur == nil || cur.Ref() != z.Ref() {
		t.Fatalf("playing %v, want %v", cur, z.Ref())
	}
	a.jumpQueued(0, x)
	if cur := a.pl.Current(); cur == nil || cur.Ref() != z.Ref() {
		t.Fatalf("a song gone from the queue played: %v", cur)
	}
}
