package app

import (
	"fmt"
	"image/png"
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/lyrics"
	"github.com/nya-owo/cloudy/internal/music"
)

// The line spacing is 100% as designed, kept through a restart, and an old
// settings file without it loads as 100%.
func TestLyricLineSpacingPersists(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	if err := os.WriteFile(path, []byte(`{"lyricScale":1}`), 0o600); err != nil {
		t.Fatal(err)
	}
	s := loadSettingsFrom(path)
	if s.LyricLineSpacing != 1 {
		t.Fatalf("an old file loaded line spacing %v, want 100%%", s.LyricLineSpacing)
	}
	s.LyricLineSpacing = 1.25
	if err := s.save(); err != nil {
		t.Fatal(err)
	}
	if got := loadSettingsFrom(path).LyricLineSpacing; got != 1.25 {
		t.Fatalf("line spacing reloaded as %v, want 1.25", got)
	}
}

// lyricLineDistance is how far apart the middles of the first two lyric
// lines are, with the line spacing set to spacing.
func lyricLineDistance(t *testing.T, spacing float64) float32 {
	t.Helper()
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.LyricLineSpacing = spacing
	a.settings.NpCalm = false
	a.nowPlaying = true
	a.pl.Cue([]music.Track{fixtureTrack(1, music.Track{Name: "x", Duration: 60000})})
	a.pl.SetLyrics(lyrics.Build("[00:00]第一句歌词\n[00:05]第二句歌词\n[00:10]第三句歌词", "", ""))
	a.pl.Seek(5 * time.Second)
	tt := ui.NewTester(a.view, 1100, 760)
	tt.SetScale(0.25)
	for range 3 {
		tt.Frame()
		tt.Advance(time.Second)
	}
	tt.Frame()
	first, ok := tt.Find("第一句歌词")
	second, found := tt.Find("第二句歌词")
	if !ok || !found {
		t.Fatalf("line spacing %v: no lines found", spacing)
	}
	return second.Y + second.H/2 - first.Y - first.H/2
}

// The setting moves the lines apart at once: tighter at its lower bound,
// wider at its upper one, and 100% is what the lyrics always were.
func TestLyricLineSpacingMovesLines(t *testing.T) {
	base, tight, wide := lyricLineDistance(t, 1), lyricLineDistance(t, npLineSpacingMin), lyricLineDistance(t, npLineSpacingMax)
	if tight >= base-6 {
		t.Errorf("the tightest lines are %v apart, the default %v", tight, base)
	}
	if wide <= base+12 {
		t.Errorf("the widest lines are %v apart, the default %v", wide, base)
	}
	// The style itself scales its leading, the room over and under the
	// words, and the gap after them by the share set.
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.LyricLineSpacing = npLineSpacingMax
	st := a.lyricStyle(ui.Rect{W: 600, H: 600}, 760, false)
	if math.Abs(float64(st.lineHeight-max(1, npLineHeight*npLineSpacingMax))) > 0.001 ||
		math.Abs(float64(st.gap-lineGap*npLineSpacingMax)) > 0.001 ||
		math.Abs(float64(st.linePad()-npLinePad*npLineSpacingMax)) > 0.001 {
		t.Errorf("the widest style is leading %v, gap %v, pad %v", st.lineHeight, st.gap, st.linePad())
	}
}

// Moving the setting while the lyrics show sets the lines wider at once,
// rather than at the next song.
func TestLyricLineSpacingAppliesWhileShowing(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.NpCalm = false
	a.nowPlaying = true
	a.pl.Cue([]music.Track{fixtureTrack(1, music.Track{Name: "x", Duration: 60000})})
	a.pl.SetLyrics(lyrics.Build("[00:00]第一句歌词\n[00:05]第二句歌词\n[00:10]第三句歌词", "", ""))
	a.pl.Seek(5 * time.Second)
	tt := ui.NewTester(a.view, 1100, 760)
	tt.SetScale(0.25)
	settle := func() {
		for range 3 {
			tt.Frame()
			tt.Advance(time.Second)
		}
		tt.Frame()
	}
	distance := func() float32 {
		t.Helper()
		first, ok := tt.Find("第一句歌词")
		second, found := tt.Find("第二句歌词")
		if !ok || !found {
			t.Fatal("no lines found")
		}
		return second.Y + second.H/2 - first.Y - first.H/2
	}
	settle()
	before := distance()
	a.settings.LyricLineSpacing = 1.3
	a.redraw()
	settle()
	if after := distance(); after <= before+6 {
		t.Fatalf("the lines stayed %v apart after the spacing changed from %v", after, before)
	}
}

// With a translation and a line long enough to wrap, the widest spacing
// still keeps the translation under its line and the next line under it,
// word-timed lyrics included.
func TestLyricLineSpacingKeepsTranslationsAndLongLines(t *testing.T) {
	const long = "这一句歌词很长，长到在窄一些的窗口里要折成两行，看看行距调到两端以后它和翻译还不会挤在一起"
	lines := lyrics.Build("[00:00]第一句歌词\n[00:05]"+long+"\n[00:10]第三句歌词", "[00:05]A translation of the long line above", "")
	// The long line is word-timed, as a YRC or enhanced LRC would give it.
	for i := range lines {
		if lines[i].Text == long {
			lines[i].Timed = true
			lines[i].Words = nil
			for k, r := range []rune(long) {
				s := lines[i].At + time.Duration(k)*80*time.Millisecond
				lines[i].Words = append(lines[i].Words, lyrics.Word{Text: string(r), Start: s, End: s + 80*time.Millisecond})
			}
		}
	}
	for _, w := range []float32{780, 900, 1100} {
		h := float32(760)
		if w == 780 {
			h = 600
		}
		for _, spacing := range []float64{npLineSpacingMin, npLineSpacingMax} {
			a := newTestApp()
			a.settings = defaultSettings()
			a.settings.LyricLineSpacing = spacing
			a.settings.NpCalm = false
			a.nowPlaying = true
			a.pl.Cue([]music.Track{fixtureTrack(1, music.Track{Name: "x", Duration: 60000})})
			a.pl.SetLyrics(lines)
			a.pl.Seek(5 * time.Second)
			tt := ui.NewTester(a.view, w, h)
			tt.SetScale(0.25)
			for range 3 {
				tt.Frame()
				tt.Advance(time.Second)
			}
			tt.Frame()
			main, ok := tt.Find(long)
			trans, found := tt.Find("A translation of the long line above")
			next, foundNext := tt.Find("第三句歌词")
			if !ok || !found || !foundNext {
				t.Fatalf("width %v spacing %v: a line or its translation is missing", w, spacing)
			}
			if main.H < 90 {
				t.Fatalf("width %v spacing %v: the long line did not wrap: %+v", w, spacing, main)
			}
			if trans.Y < main.Y || trans.Y+trans.H > main.Y+main.H+1 {
				t.Errorf("width %v spacing %v: the translation at %v is not inside its line %+v", w, spacing, trans, main)
			}
			if trans.Y < 0 || trans.Y+trans.H > h {
				t.Errorf("width %v spacing %v: the translation at %v is out of the window", w, spacing, trans)
			}
			if next.Y < main.Y+main.H-1 {
				t.Errorf("width %v spacing %v: the next line at %v overlaps the line ending %v", w, spacing, next.Y, main.Y+main.H)
			}
		}
	}
}

// The settings' row puts the line spacing back to 100% when its percentage
// is clicked, and keeps that.
func TestLyricLineSpacingRowResets(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.settings.path = filepath.Join(t.TempDir(), "settings.json")
	a.settings.LyricLineSpacing = 1.3
	a.settingsView.open, a.settingsView.tab = true, settingsLyrics
	tt := ui.NewTester(a.view, 1000, 1300)
	tt.SetPreferences(ui.Preferences{ReduceMotion: true})
	for range 3 {
		tt.Frame()
		tt.Advance(time.Second)
	}
	tt.Frame()
	if err := tt.Click("恢复歌词行距"); err != nil {
		t.Fatal(err)
	}
	if a.settings.LyricLineSpacing != 1 {
		t.Fatalf("the row reset the spacing to %v, want 100%%", a.settings.LyricLineSpacing)
	}
	if got := loadSettingsFrom(a.settings.path).LyricLineSpacing; got != 1 {
		t.Fatalf("the reset spacing saved as %v, want 100%%", got)
	}
}

// With NM_FRAMES set, saves Now Playing's lyrics at the default spacing,
// the tightest and the widest, with a long wrapped line and its
// translation, for comparing them.
func TestLyricLineSpacingFrames(t *testing.T) {
	dir := os.Getenv("NM_FRAMES")
	if dir == "" {
		t.Skip("set NM_FRAMES to a directory to save frames")
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	const long = "这一句歌词很长，长到在窄一些的窗口里要折成两行，看看行距调到两端以后它和翻译还不会挤在一起"
	lines := lyrics.Build("[00:00]第一句歌词\n[00:05]"+long+"\n[00:10]谁知道这份渴望\n[00:16]最后一句歌词", "[00:05]A translation of the long line above", "")
	for i := range lines {
		if lines[i].Text == long {
			lines[i].Timed = true
			lines[i].Words = nil
			for k, r := range []rune(long) {
				s := lines[i].At + time.Duration(k)*80*time.Millisecond
				lines[i].Words = append(lines[i].Words, lyrics.Word{Text: string(r), Start: s, End: s + 80*time.Millisecond})
			}
		}
	}
	save := func(name string, tt *ui.Tester) {
		t.Helper()
		f, err := os.Create(filepath.Join(dir, fmt.Sprintf("%s.png", name)))
		if err != nil {
			t.Fatal(err)
		}
		err = png.Encode(f, tt.Image())
		f.Close()
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, size := range []struct {
		suffix string
		w, h   float32
	}{
		{"", 1100, 760},
		{"-narrow", 780, 600},
		{"-wide", 1500, 900},
	} {
		for _, c := range []struct {
			name    string
			spacing float64
		}{
			{"lyric-gap-default", 1},
			{"lyric-gap-tight", npLineSpacingMin},
			{"lyric-gap-wide", npLineSpacingMax},
		} {
			a := newTestApp()
			a.settings = defaultSettings()
			a.settings.LyricLineSpacing = c.spacing
			a.settings.NpCalm = false
			a.nowPlaying = true
			a.pl.Cue([]music.Track{fixtureTrack(1, music.Track{Name: "line spacing", Duration: 60000})})
			a.pl.SetLyrics(lines)
			a.pl.Seek(5 * time.Second)
			tt := ui.NewTester(a.view, size.w, size.h)
			tt.SetDark(true)
			tt.SetPreferences(ui.Preferences{ReduceMotion: true})
			for range 4 {
				tt.Frame()
				tt.Advance(time.Second)
			}
			tt.Frame()
			save(c.name+size.suffix, tt)
		}
	}
	// The settings' picture shows the spacing too.
	for _, c := range []struct {
		name    string
		spacing float64
		dark    bool
	}{
		{"lyric-gap-settings-default", 1, true},
		{"lyric-gap-settings-wide", npLineSpacingMax, true},
		{"lyric-gap-settings-light", npLineSpacingMax, false},
		{"lyric-gap-settings-plain", npLineSpacingMax, true},
	} {
		a := newTestApp()
		a.settings = defaultSettings()
		a.settings.LyricLineSpacing = c.spacing
		if c.name == "lyric-gap-settings-plain" {
			a.settings.GlassPanels = false
		}
		a.settingsView.open, a.settingsView.tab = true, settingsLyrics
		tt := ui.NewTester(a.view, 1000, 1300)
		tt.SetDark(c.dark)
		tt.SetPreferences(ui.Preferences{ReduceMotion: true})
		for range 4 {
			tt.Frame()
			tt.Advance(time.Second)
		}
		tt.Frame()
		save(c.name, tt)
	}
}
