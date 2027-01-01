package app

import (
	"strings"
	"testing"

	"github.com/nya-owo/cloudy/internal/music"
)

// A cover request names a current or queued track, fills the source's size placeholder and refuses stale targets.
func TestAutomationCoverAddress(t *testing.T) {
	a := newTestApp()
	song := music.Track{Source: "demo", ID: "7", Name: "Song", Album: music.Album{ImageURL: "https://img.example/a.jpg?param={size}y{size}"}}
	episode := music.Track{Source: "demo", ID: "audio", EpisodeID: "ep:1", Name: "Episode", Album: music.Album{ImageURL: "https://img.example/ep.jpg?w={size}"}}
	blank := music.Track{Source: "demo", ID: "9", Name: "No artwork"}
	a.pl.Cue([]music.Track{song, episode, blank})

	for _, c := range []struct {
		name string
		req  automationRequest
		want string
	}{
		{"song default", automationRequest{Source: "demo", ID: "7"}, "https://img.example/a.jpg?param=96y96"},
		{"song enlarged", automationRequest{Source: "demo", ID: "7", Args: map[string]any{"size": float64(256)}}, "https://img.example/a.jpg?param=256y256"},
		{"episode", automationRequest{Source: "demo", ID: "audio", Args: map[string]any{"episode_id": "ep:1", "size": 128}}, "https://img.example/ep.jpg?w=128"},
	} {
		got, err := automationCoverAddressIn(a.pl.Current(), a.pl.Queue(), c.req)
		if err != nil || got != c.want {
			t.Errorf("%s = %q, %v; want %q", c.name, got, err, c.want)
		}
	}
	for _, c := range []struct {
		name string
		req  automationRequest
		want string
	}{
		{"missing reference", automationRequest{Source: "demo"}, "invalid_ref:"},
		{"oversized cover", automationRequest{Source: "demo", ID: "7", Args: map[string]any{"size": float64(512)}}, "invalid_args:"},
		{"stale reference", automationRequest{Source: "demo", ID: "8"}, "stale_target:"},
		{"wrong episode", automationRequest{Source: "demo", ID: "audio", Args: map[string]any{"episode_id": "ep:2"}}, "stale_target:"},
		{"no artwork", automationRequest{Source: "demo", ID: "9"}, "not_found:"},
	} {
		if _, err := automationCoverAddressIn(a.pl.Current(), a.pl.Queue(), c.req); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s error = %v, want %q", c.name, err, c.want)
		}
	}
}
