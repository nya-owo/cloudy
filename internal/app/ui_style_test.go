package app

import (
	"testing"
	"time"

	"github.com/nya-owo/cloudy/internal/music"
)

// A style whose playlists are slow to come does not hold up the one chosen
// after it.
func TestRoamStylesDoNotWait(t *testing.T) {
	old := fetchPlaylist
	defer func() { fetchPlaylist = old }()
	slow, asked := make(chan struct{}), make(chan struct{}, 1)
	fetchPlaylist = func(ref music.Ref) (*music.Playlist, error) {
		if ref.ID == "1" {
			asked <- struct{}{}
			<-slow
		}
		return &music.Playlist{ID: ref.ID, Tracks: []music.Track{song(neteaseNum(ref.ID), "x")}}, nil
	}
	r := &roamer{pools: map[string][]music.Playlist{"运动": {{ID: "1"}}, "助眠": {{ID: "2"}}}, dealing: map[string][]music.Track{}, played: map[music.Ref]bool{}}
	type dealt struct {
		songs []music.Track
		err   error
	}
	got := map[string]chan dealt{"运动": make(chan dealt, 1), "助眠": make(chan dealt, 1)}
	next := func(label string) {
		songs, err := r.next(label)
		got[label] <- dealt{songs, err}
	}
	go next("运动")
	wait(t, asked, "the slow style's playlist")
	go next("助眠")
	select {
	case d := <-got["助眠"]:
		if d.err != nil || len(d.songs) != 1 {
			t.Errorf("%+v", d)
		}
	case <-time.After(5 * time.Second):
		t.Error("the second style waits for the first")
	}
	close(slow)
	if d := wait(t, got["运动"], "the slow style"); d.err != nil || len(d.songs) != 1 {
		t.Errorf("%+v", d)
	}
}
