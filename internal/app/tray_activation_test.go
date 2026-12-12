package app

import (
	"testing"

	"github.com/egoist/mygo"
)

// Opening the window must not bring back the Dock icon in menu-bar-only mode.
func TestMenuBarOnlyKeepsDockHiddenWhenOpeningWindow(t *testing.T) {
	s := settings{AppIcon: "dock", MenuBarOnly: true}
	if !showsTray(s) {
		t.Fatal("menu-bar-only mode must retain a menu bar entry point")
	}
	for _, windowOpen := range []bool{false, true} {
		if got := activationPolicy(s, windowOpen, true); got != mygo.ActivationPolicyAccessory {
			t.Errorf("window open %t: policy = %v, want accessory", windowOpen, got)
		}
	}
	s.MenuBarOnly = false
	if got := activationPolicy(s, true, true); got != mygo.ActivationPolicyRegular {
		t.Errorf("after disabling menu-bar-only: policy = %v, want regular", got)
	}
}

// Losing the only menu bar entry point must leave the Dock available.
func TestMenuBarOnlyKeepsDockWithoutTray(t *testing.T) {
	s := settings{MenuBarOnly: true}
	if got := activationPolicy(s, false, false); got != mygo.ActivationPolicyRegular {
		t.Errorf("without a tray: policy = %v, want regular", got)
	}
}
