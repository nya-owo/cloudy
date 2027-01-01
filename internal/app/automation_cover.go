package app

import (
	"errors"
	"fmt"
	"math"
	"time"

	"github.com/egoist/mygo"

	"github.com/nya-owo/cloudy/internal/music"
)

// Cover sizes offered to automation clients. Small fixed sizes keep one cache entry useful to several clients
// and bound the base64 payload carried by one JSON line.
var automationCoverSizes = [...]int{64, 96, 128, 192, 256}

func automationCoverSize(args map[string]any) (int, error) {
	value, ok := args["size"]
	if !ok || value == nil {
		return 96, nil
	}
	var number float64
	switch v := value.(type) {
	case float64:
		number = v
	case int:
		number = float64(v)
	default:
		return 0, errors.New("invalid_args: args.size must be 64, 96, 128, 192 or 256")
	}
	if math.Trunc(number) != number {
		return 0, errors.New("invalid_args: args.size must be 64, 96, 128, 192 or 256")
	}
	px := int(number)
	for _, allowed := range automationCoverSizes {
		if px == allowed {
			return px, nil
		}
	}
	return 0, errors.New("invalid_args: args.size must be 64, 96, 128, 192 or 256")
}

// automationCoverAddress resolves a current track or queue entry to the URL of its requested cover size. The
// reference must still exist in Cloudy's live playback queue, so a stale row cannot fetch another song's artwork.
func (a *app) automationCoverAddress(req automationRequest) (string, error) {
	var address string
	var err error
	mygo.RunOnMain(func() { address, err = automationCoverAddressIn(a.pl.Current(), a.pl.Queue(), req) })
	return address, err
}

// automationCoverAddressIn is the lookup itself, kept free of the event loop for tests.
func automationCoverAddressIn(current *music.Track, queue []music.Track, req automationRequest) (string, error) {
	px, err := automationCoverSize(req.Args)
	if err != nil {
		return "", err
	}
	if req.Source == "" || req.ID == "" {
		return "", errors.New("invalid_ref: get_cover requires source and id of a current or queued track")
	}
	episode, err := automationStringArg(req.Args, "episode_id")
	if err != nil {
		return "", err
	}
	want := music.TrackKey{Ref: music.Ref{Source: req.Source, ID: req.ID}, EpisodeID: episode}
	var address string
	found := false
	if current != nil && current.Key() == want {
		address, found = current.Album.ImageURL, true
	} else {
		for _, tr := range queue {
			if tr.Key() == want {
				address, found = tr.Album.ImageURL, true
				break
			}
		}
	}
	if !found {
		return "", fmt.Errorf("stale_target: %s is not the current track or a queue entry", want.Key())
	}
	if address == "" {
		return "", fmt.Errorf("not_found: %s has no cover", want.Key())
	}
	return sizedImage(address, px), nil
}

// automationCover waits for Cloudy's own artwork cache. A picture already shown by Cloudy returns its kept
// encoded bytes at once; a cache miss loads it once, and other requests for the same sized URL share that load.
func (a *app) automationCover(address string) ([]byte, error) {
	deadline := time.Now().Add(20 * time.Second)
	for {
		var art *artwork
		mygo.RunOnMain(func() { art = a.art.get(address, false) })
		if art != nil {
			if art.failed || len(art.data) == 0 {
				return nil, errors.New("cover: the picture could not be loaded")
			}
			return art.data, nil
		}
		if !time.Now().Before(deadline) {
			return nil, errors.New("cover: loading the picture timed out")
		}
		time.Sleep(25 * time.Millisecond)
	}
}
