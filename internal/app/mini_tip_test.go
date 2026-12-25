package app

import (
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/music"
)

// The tips of the mini window's buttons show in a flyout of their own, once
// the pointer has rested on the button, and go out as it leaves: drawn in
// the mini window they were cut off at its edge. A press puts the tip out
// until the pointer moves to another button.
func TestMiniTipGoesOut(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.pl.Cue([]music.Track{fixtureTrack(7, music.Track{Name: "宝船", Duration: 200000})})
	tt := ui.NewTester(a.miniView, miniW, miniH)
	tt.Frame()
	lock, ok := tt.Find("锁定位置和大小")
	if !ok {
		t.Fatal("the mini window has no lock")
	}
	tt.Move(lock.X+lock.W/2, lock.Y+lock.H/2)
	tt.Frame()
	tip := a.more.miniTip
	if tip.shown || tip.over != "lock" {
		t.Fatalf("before the pointer rested: over %q, shown %v", tip.over, tip.shown)
	}
	tt.Advance(miniTipDelay)
	tt.Frame()
	tip = a.more.miniTip
	if !tip.shown || tip.text != "锁定位置和大小" {
		t.Fatalf("after the pointer rested: shown %v, text %q", tip.shown, tip.text)
	}
	if tip.win != nil {
		t.Error("headless, it made a flyout window")
	}
	tt.Move(2, 2)
	tt.Frame()
	if tip = a.more.miniTip; tip.shown || tip.over != "" {
		t.Fatalf("after the pointer left: over %q, shown %v", tip.over, tip.shown)
	}
	// Another button has a tip of its own.
	gear, ok := tt.Find("迷你窗口设置")
	if !ok {
		t.Fatal("the mini window has no settings button")
	}
	tt.Move(gear.X+gear.W/2, gear.Y+gear.H/2)
	tt.Frame()
	tt.Advance(miniTipDelay)
	tt.Frame()
	if tip = a.more.miniTip; !tip.shown || tip.text != "设置" {
		t.Fatalf("over the settings button: shown %v, text %q", tip.shown, tip.text)
	}
	// A press on the button takes its tip away until the pointer leaves.
	tt.Move(lock.X+lock.W/2, lock.Y+lock.H/2)
	tt.Frame()
	tt.Advance(miniTipDelay)
	tt.Frame()
	if !a.more.miniTip.shown {
		t.Fatal("back over the lock, its tip did not show")
	}
	tt.Press(lock.X+lock.W/2, lock.Y+lock.H/2)
	tt.Release(lock.X+lock.W/2, lock.Y+lock.H/2)
	tt.Frame()
	tt.Advance(miniTipDelay)
	tt.Frame()
	tip = a.more.miniTip
	if !a.settings.MiniLocked {
		t.Fatal("the press did not lock it")
	}
	if tip.shown || !tip.dismiss {
		t.Fatalf("after a press on the button: shown %v, dismiss %v", tip.shown, tip.dismiss)
	}
	tt.Move(2, 2)
	tt.Frame()
	unlocked, ok := tt.Find("解除锁定")
	if !ok {
		t.Fatal("locked, the lock has no 解除锁定")
	}
	tt.Move(unlocked.X+unlocked.W/2, unlocked.Y+unlocked.H/2)
	tt.Frame()
	tt.Advance(miniTipDelay)
	tt.Frame()
	if tip = a.more.miniTip; !tip.shown || tip.text != "解除锁定" {
		t.Fatalf("after leaving and resting again: shown %v, text %q", tip.shown, tip.text)
	}
}

// The tip's own view draws its text, so its window is sized for it.
func TestMiniTipView(t *testing.T) {
	a := newTestApp()
	a.settings = defaultSettings()
	a.more.miniTip.text = "解除锁定"
	tt := ui.NewTester(a.miniTipView, 160, 48)
	tt.Frame()
	if !tt.HasText("解除锁定") {
		t.Errorf("the tip shows %q", tt.Texts())
	}
}
