package app

import (
	"context"
	"strings"
	"sync"
	"time"

	"github.com/nya-owo/cloudy/internal/lyrics"
	"github.com/nya-owo/cloudy/internal/music"
	"github.com/nya-owo/cloudy/internal/player"
	"github.com/nya-owo/cloudy/internal/plugin"
	"github.com/nya-owo/cloudy/internal/songmatch"
)

// A song of the listener's own with no words, beside it or in it, has them
// found at a source that searches and has lyrics: one that is on, or kept
// only for this (source_states.go). Only a sure match is taken, as wrong
// words are worse than none.

const (
	lyricMatchTime = 10 * time.Second
	// lyricMatchKept bounds what is remembered of songs looked for.
	lyricMatchKept = 500
)

var lyricMatch struct {
	mu       sync.Mutex
	matchers []*plugin.Plugin
	found    map[string][]lyrics.Line // nil for none found
}

// useLyricMatchers has the player ask matchers, in turn, and forget what
// it found of others.
func useLyricMatchers(matchers []*plugin.Plugin) {
	m := &lyricMatch
	m.mu.Lock()
	m.matchers, m.found = matchers, nil
	m.mu.Unlock()
}

func init() { player.MatchedLyrics = matchedLyrics }

func matchedLyrics(t music.Track) []lyrics.Line {
	q := songmatch.Query{Title: t.Name, Duration: time.Duration(t.Duration) * time.Millisecond}
	var artists []string
	for _, ar := range t.Artists {
		artists = append(artists, ar.Name)
	}
	q.Artist = strings.Join(artists, " / ")
	if strings.TrimSpace(q.Title) == "" {
		return nil
	}
	key := q.Title + "\n" + q.Artist + "\n" + (q.Duration / time.Second).String()
	m := &lyricMatch
	m.mu.Lock()
	lines, known := m.found[key]
	matchers := m.matchers
	m.mu.Unlock()
	if known || len(matchers) == 0 {
		return lines
	}
	ctx, cancel := context.WithTimeout(context.Background(), lyricMatchTime)
	defer cancel()
	sure := true // that none has them, as all answered
	for _, p := range matchers {
		got, err := matchAt(ctx, p, q)
		if len(got) > 0 {
			lines = got
			break
		}
		sure = sure && err == nil
	}
	if len(lines) == 0 && !sure {
		return nil // asked again next time
	}
	m.mu.Lock()
	if len(m.found) >= lyricMatchKept {
		m.found = nil
	}
	if m.found == nil {
		m.found = map[string][]lyrics.Line{}
	}
	m.found[key] = lines
	m.mu.Unlock()
	return lines
}

// matchAt finds the song at p and its words, if p is sure of it.
func matchAt(ctx context.Context, p *plugin.Plugin, q songmatch.Query) ([]lyrics.Line, error) {
	search := func(query string, limit int) ([]music.Track, error) {
		r, err := p.Search(ctx, query, music.SearchTracks, limit, 0)
		if err != nil || r == nil {
			return nil, err
		}
		return r.Tracks, nil
	}
	match, err := songmatch.Find(ctx, q, search, nil)
	if err != nil || match.Confidence != songmatch.Sure || match.Track == nil {
		return nil, err
	}
	l, err := p.Lyrics(music.WithTracks(ctx, *match.Track), match.Track.ID)
	if err != nil {
		return nil, err
	}
	return lyrics.FromSource(l), nil
}
