package app

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// The chorus is asked of NetEase once a song, and none for programs or
// local songs (#94).
func TestChorusAskedOnce(t *testing.T) {
	asked := make(chan int64, 4)
	a := newTestApp()
	songChoruses = func(ids []int64) (map[int64]netease.Chorus, error) {
		asked <- ids[0]
		return map[int64]netease.Chorus{ids[0]: {Start: time.Minute, End: 90 * time.Second}}, nil
	}
	defer func() { songChoruses = func([]int64) (map[int64]netease.Chorus, error) { return nil, os.ErrNotExist } }()
	tr := &netease.Track{ID: 7}
	if _, ok := a.chorusOf(tr); ok {
		t.Fatal("known before asked")
	}
	a.chorusOf(tr)
	select {
	case id := <-asked:
		if id != 7 {
			t.Fatalf("asked of %d", id)
		}
	case <-time.After(time.Second):
		t.Fatal("not asked")
	}
	select {
	case <-asked:
		t.Error("asked twice")
	case <-time.After(50 * time.Millisecond):
	}
	for _, tr := range []*netease.Track{{ID: -3}, {ID: 9, ProgramID: 4}, nil} {
		a.chorusOf(tr)
	}
	select {
	case id := <-asked:
		t.Errorf("asked of %d, a program or local song", id)
	case <-time.After(50 * time.Millisecond):
	}
}

// Where the chorus lies along a bar.
func TestChorusSpan(t *testing.T) {
	span := netease.Chorus{Start: 60 * time.Second, End: 90 * time.Second}
	x0, x1, ok := chorusSpan(span, true, 100, 200, 120)
	if !ok || x0 != 200 || x1 != 250 {
		t.Errorf("at %v to %v, %v", x0, x1, ok)
	}
	if _, _, ok := chorusSpan(span, false, 0, 200, 120); ok {
		t.Error("a chorus not known shows")
	}
	if _, _, ok := chorusSpan(span, true, 0, 200, 0); ok {
		t.Error("a chorus shows before the song's length is known")
	}
}

// 跳到副歌, in the song playing's menu where its chorus is known, plays from
// it (#94).
func TestJumpToChorus(t *testing.T) {
	a := playerBarLayoutApp()
	a.chorus = chorusState{spans: map[int64]netease.Chorus{7: {Start: 61 * time.Second, End: 95 * time.Second}}, asked: map[int64]bool{7: true}}
	tt := ui.NewTester(a.view, 1200, 780)
	tt.Frame()
	if err := tt.Click("歌曲详情"); err != nil {
		t.Fatal(err)
	}
	// The menu grows out of its button.
	for range 4 {
		tt.Advance(100 * time.Millisecond)
		tt.Frame()
	}
	if err := tt.Click("跳到副歌"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if at := a.pl.Position(); at < 60*time.Second || at > 62*time.Second {
		t.Errorf("at %v after 跳到副歌", at)
	}

	// Not known, not offered.
	b := playerBarLayoutApp()
	tt = ui.NewTester(b.view, 1200, 780)
	tt.Frame()
	tt.Click("歌曲详情")
	for range 4 {
		tt.Advance(100 * time.Millisecond)
		tt.Frame()
	}
	if !tt.HasText("音效") {
		t.Fatal("the menu did not open")
	}
	if tt.HasText("跳到副歌") {
		t.Error("offers 跳到副歌 with no chorus known")
	}
}

// With NM_FRAMES set, saves the player bar with the chorus marked, the
// pointer away and over it, light and dark, and Now Playing's bar.
func TestChorusFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip("NM_FRAMES not set")
	}
	os.MkdirAll(dir, 0o755)
	save := func(name string, tt *ui.Tester) {
		f, err := os.Create(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		png.Encode(f, tt.Image())
		f.Close()
	}
	for _, dark := range []bool{false, true} {
		theme := "light"
		if dark {
			theme = "dark"
		}
		for _, chorus := range []bool{false, true} {
			a := playerBarLayoutApp()
			if chorus {
				a.chorus = chorusState{spans: map[int64]netease.Chorus{7: {Start: 140 * time.Second, End: 190 * time.Second}}, asked: map[int64]bool{7: true}}
			}
			tt := ui.NewTester(a.view, 1200, 780)
			tt.SetDark(dark)
			tt.Frame()
			tt.Frame()
			name := theme + "-bar-none.png"
			if chorus {
				name = theme + "-bar-chorus.png"
			}
			save(name, tt)
			if !chorus {
				continue
			}
			r, ok := tt.Find("播放进度")
			if !ok {
				t.Fatal("no progress bar")
			}
			tt.Move(r.X+r.W*0.66, r.Y+r.H/2)
			for range 6 {
				tt.Advance(50 * time.Millisecond)
				tt.Frame()
			}
			save(theme+"-bar-chorus-hover.png", tt)
		}
	}
	a := playerBarLayoutApp()
	a.chorus = chorusState{spans: map[int64]netease.Chorus{7: {Start: 140 * time.Second, End: 190 * time.Second}}, asked: map[int64]bool{7: true}}
	a.nowPlaying = true
	a.settings.NpCalm = false
	tt := ui.NewTester(a.view, 1200, 780)
	for range 4 {
		tt.Frame()
		tt.Advance(300 * time.Millisecond)
	}
	save("np-chorus.png", tt)
}
