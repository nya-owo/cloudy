package app

import (
	"fmt"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/music"
)

// wheelTestApp is a home page whose calendar has the daily and style pages.
func wheelTestApp() *app {
	a := newTestApp()
	accentHome(a)
	a.profile = &music.Account{ID: "1", Name: "听众"}
	var songs []music.Track
	for i, name := range []string{"Best Part", "Location", "Japanese Denim", "第四首"} {
		songs = append(songs, fixtureTrack(int64(100+i), music.Track{Name: name, Duration: 200000, Artists: []music.Artist{{Name: "歌手"}}, Album: music.Album{ImageURL: fmt.Sprintf("cover-%d", i+1)}}))
	}
	a.style.songs = music.StyleSongs{Picked: music.StyleCategory{ID: "1000", Tags: []music.StyleTag{{ID: "1", Name: "R&B", Category: "0"}}}, Tracks: songs}
	a.style.loaded = true
	a.settings.DeckOff = []string{"fm", "radar", "week"}
	return a
}

// Wheel travel over the calendar turns its pages there and leaves the home page still.
func TestCalendarWheelFlips(t *testing.T) {
	a := wheelTestApp()
	tt := ui.NewTester(a.view, 1700, 1100)
	tt.Advance(time.Second)
	at := func(label string) ui.Point {
		t.Helper()
		r, ok := tt.Find(label)
		if !ok {
			t.Fatalf("no %q", label)
		}
		return r.Center()
	}
	wheel := func(at ui.Point, dy float32) {
		t.Helper()
		tt.Wheel(at, 0, dy, false, 0)
	}

	// A notch turns the page. More scrolling while that page is still in
	// motion waits for it and leaves no turn to start after the wheel stops.
	at1 := at("翻到风格推荐")
	wheel(at1, 100)
	if !a.deck.flipping || a.deck.front != deckStyle {
		t.Fatalf("a wheel notch down left front %v, flipping %v", a.deck.front, a.deck.flipping)
	}
	wheel(at1, 100)
	wheel(at1, 100)
	was, turns := a.deck.front, 0
	for range 180 {
		tt.Advance(16 * time.Millisecond)
		if a.deck.front != was {
			turns, was = turns+1, a.deck.front
		}
	}
	if a.deck.flipping || a.deck.front != deckStyle || turns != 0 {
		t.Fatalf("scrolling during a flip left %d pages turning afterward, front %v, flipping %v", turns, a.deck.front, a.deck.flipping)
	}
	if y := a.pageScroll.Y(); y != 0 {
		t.Fatalf("the wheel over the calendar scrolled the home page to %v", y)
	}

	// Up returns to the page behind it, without flipping the stack forward.
	at2 := at("翻到每日推荐")
	wheel(at2, -100)
	if a.deck.flipping || a.deck.front != deckDaily {
		t.Fatalf("a wheel notch up left front %v, flipping %v", a.deck.front, a.deck.flipping)
	}
	if y := a.pageScroll.Y(); y != 0 {
		t.Fatalf("the wheel up scrolled the home page to %v", y)
	}

	// A touchpad gathers its small distances into a notch. Momentum after
	// the fingers leave is taken without spending another page.
	at3 := at("翻到风格推荐")
	for range 3 {
		tt.Wheel(at3, 0, 30, true, 0)
	}
	if a.deck.flipping || a.deck.front != deckDaily {
		t.Fatalf("90 DIPs on a touchpad turned the calendar to %v", a.deck.front)
	}
	tt.Wheel(at3, 0, 20, true, 0)
	if !a.deck.flipping || a.deck.front != deckStyle {
		t.Fatalf("110 DIPs on a touchpad left front %v, flipping %v", a.deck.front, a.deck.flipping)
	}
	tt.SendScroll(at3, ui.ScrollEvent{DY: 400, Precise: true, Momentum: true})
	tt.Advance(1500 * time.Millisecond)
	if a.deck.flipping || a.deck.front != deckStyle {
		t.Fatalf("touchpad momentum turned past %v, flipping %v", a.deck.front, a.deck.flipping)
	}
	if y := a.pageScroll.Y(); y != 0 {
		t.Fatalf("the touchpad gesture scrolled the home page to %v", y)
	}
}

// With one page the wheel rolls the home page rather than being taken by the calendar.
func TestCalendarWheelLeavesSinglePage(t *testing.T) {
	a := newTestApp()
	accentHome(a)
	tt := ui.NewTester(a.view, 1200, 900)
	tt.Advance(time.Second)
	r, ok := tt.Find("每日推荐")
	if !ok {
		t.Fatal("no daily page")
	}
	tt.Wheel(r.Center(), 0, 100, false, 0)
	tt.Advance(time.Second)
	if y := a.pageScroll.Y(); y <= 0 {
		t.Fatalf("the wheel over a one-page calendar left the home page at %v", y)
	}
}
