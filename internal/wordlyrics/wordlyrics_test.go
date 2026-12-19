package wordlyrics

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/nya-owo/cloudy/internal/lyrics"
)

func TestProviderLyricsLookup(t *testing.T) {
	const hash = "0123456789abcdef0123456789ABCDEF"
	paths := make(chan string, 4)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		paths <- r.URL.Path
		if r.URL.Path == "/search" {
			if r.URL.Query().Get("hash") != hash {
				t.Error("missing original Kugou recording")
			}
			json.NewEncoder(w).Encode(map[string][]kugouCandidate{
				"candidates": {{ID: "1", AccessKey: "k", Song: "other", Duration: 222040}},
			})
			return
		}
		w.Write([]byte(`<tt><body><div><p begin="00:01.000" end="00:03.000"><span begin="00:01.000" end="00:02.000">一</span><span begin="00:02.000" end="00:03.000">二</span></p></div></body></tt>`))
	}))
	defer server.Close()
	bases, kg := amllBases, kugouBase
	defer func() { amllBases, kugouBase = bases, kg }()
	amllBases, kugouBase = []string{server.URL + "/"}, server.URL
	for _, tc := range []struct {
		s    Song
		path string
	}{
		{Song{ID: 42}, "/ncm-lyrics/42.ttml"},
		{Song{QQMid: "0000Dso20pNy35"}, "/qq-lyrics/0000Dso20pNy35.ttml"},
	} {
		lines, source := Find(context.Background(), tc.s)
		if len(lines) != 1 || source != "AMLL" || len(paths) != 1 || <-paths != tc.path {
			t.Fatalf("incorrect provider lookup for %s", tc.path)
		}
	}
	Find(context.Background(), Song{QQMid: "../../bad/path"})
	if len(paths) != 0 {
		t.Fatal("invalid QQ id reached the network")
	}
	lines, _ := Find(context.Background(), Song{KugouHash: hash, Name: "song", Length: 222 * time.Second})
	if len(lines) != 0 || len(paths) != 1 || <-paths != "/search" {
		t.Fatal("hash alone must not accept another song")
	}
}

func TestPick(t *testing.T) {
	s := Song{Name: "晴天 (Live)", Artists: []string{"周杰伦"}, Length: 269 * time.Second}
	cs := []kugouCandidate{
		{ID: "1", AccessKey: "k", Song: "晴天", Singer: "别人", Duration: 269000},
		{ID: "2", AccessKey: "k", Song: "晴天", Singer: "周杰伦", Duration: 280000},
		{ID: "3", AccessKey: "k", Song: "晴 天", Singer: "周杰伦、杨瑞代", Duration: 270500},
	}
	if c := pick(cs, s); c == nil || c.ID != "3" {
		t.Fatalf("picked %+v, want 3", c)
	}
	if pick(cs[:2], s) != nil {
		t.Fatal("picked one of another artist or length")
	}
}

// TestKugouFeaturedArtist checks that a featured artist can match a Kugou candidate.
func TestKugouFeaturedArtist(t *testing.T) {
	const title = "クリームソーダとシャンデリア"
	for _, tt := range []struct {
		name   string
		suffix string
		singer string
		match  bool
	}{
		{"feat", " (feat. ねんね)", "ねんね", true},
		{"ft", "（FT. A、B / C & ねんね, D，E; F）", "ねんね", true},
		{"featuring", " featuring A; ねんね", "ねんね", true},
		{"unrelated", " (feat. ねんね)", "別人", false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			s := Song{Name: title + tt.suffix, Artists: []string{"mei"}, Length: 222 * time.Second}
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				q := r.URL.Query()
				switch r.URL.Path {
				case "/search":
					if got, want := q.Get("keyword"), "mei - "+s.Name; got != want {
						t.Errorf("keyword = %q, want %q", got, want)
					}
					json.NewEncoder(w).Encode(map[string][]kugouCandidate{
						"candidates": {{ID: "1", AccessKey: "k", Song: s.Name, Singer: tt.singer, Duration: 222040}},
					})
				case "/download":
					if !tt.match || q.Get("id") != "1" || q.Get("accesskey") != "k" {
						t.Errorf("unexpected download: %v", q)
					}
					// One KRC line with three words of different lengths.
					w.Write([]byte(`{"content":"a3JjMTjb6kFqAkSX4AYEonvjvlhydbBG7kmo848w9R/45GiY2hC478Son19KLrFUtWpuC1ZJrA=="}`))
				default:
					http.NotFound(w, r)
				}
			}))
			defer server.Close()
			base := kugouBase
			kugouBase = server.URL
			defer func() { kugouBase = base }()

			lines, err := kugou(context.Background(), s)
			if !tt.match {
				if err != errNone || len(lines) != 0 {
					t.Fatalf("kugou = %v, %v, want no match", lines, err)
				}
				return
			}
			if err != nil || len(lines) != 1 || lines[0].Text != "クリー" || !lyrics.Uneven(lines) {
				t.Fatalf("kugou = %v, %v, want word-timed lyrics", lines, err)
			}
		})
	}
}

func TestTrimKugou(t *testing.T) {
	s := Song{Name: "晴天"}
	lines := trimKugou(lyricsOf("周杰伦 - 晴天", "故事的小黄花"), s)
	if len(lines) != 1 || lines[0].Text != "故事的小黄花" {
		t.Fatalf("lines = %+v", lines)
	}
}

func lyricsOf(texts ...string) []lyrics.Line {
	var out []lyrics.Line
	for _, t := range texts {
		out = append(out, lyrics.Line{Text: t})
	}
	return out
}
