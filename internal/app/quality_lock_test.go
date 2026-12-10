package app

import (
	"testing"

	"netease-music-mygo/internal/netease"
)

// What a listener's membership cannot play is locked, and only once NetEase
// has said what they hold (#60).
func TestQualityLockedByMembership(t *testing.T) {
	a := newTestApp()
	for _, tc := range []struct {
		name         string
		signedIn     bool
		known        bool
		membership   string
		spatialOpen  bool
		surroundOpen bool
	}{
		{"signed out", false, false, "", false, false},
		{"unknown membership", true, false, "", true, true},
		{"no membership", true, true, "", false, false},
		{"music package", true, true, "音乐包", false, false},
		{"VIP", true, true, "黑胶VIP", true, false},
		{"SVIP", true, true, "黑胶SVIP", true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a.profile = nil
			if tc.signedIn {
				a.profile = &netease.Profile{UserID: 1}
			}
			a.vipKnown, a.vip = tc.known, nil
			if tc.membership != "" {
				a.vip = []netease.Membership{{Name: tc.membership}}
			}
			for level, want := range map[string]bool{"jyeffect": tc.spatialOpen, "sky": tc.surroundOpen} {
				if got := a.levelLocked(level) == ""; got != want {
					t.Errorf("%s open=%v, want %v", level, got, want)
				}
				found := false
				for _, act := range a.qualityAction(nil).sub[0] {
					for _, q := range qualityLevels {
						if q.level != level || act.label != q.label {
							continue
						}
						found = true
						if (act.locked == "") != want || act.tag != levelNeeds(level) {
							t.Errorf("%s menu: locked=%q, tag=%q", level, act.locked, act.tag)
						}
					}
				}
				if !found {
					t.Errorf("no menu action for %s", level)
				}
			}
		})
	}
	a.profile = nil
	if a.levelLocked("exhigh") != "" || a.levelLocked("lossless") == "" || a.levelLocked("jymaster") == "" {
		t.Error("signed out: lossy open, lossless and 超清母带 locked")
	}
	a.profile = &netease.Profile{UserID: 1}
	a.vipKnown = false
	if a.levelLocked("jymaster") != "" {
		t.Error("locked before NetEase said what is held")
	}
	a.vipKnown, a.vip = true, nil
	if a.levelLocked("hires") == "" || a.levelLocked("higher") != "" {
		t.Error("no membership: Hi-Res open or 较高 locked")
	}
	a.vip = []netease.Membership{{Name: "黑胶VIP"}}
	if a.levelLocked("lossless") != "" || a.levelLocked("jymaster") == "" {
		t.Error("黑胶VIP: lossless locked or 超清母带 open")
	}
	a.vip = []netease.Membership{{Name: "黑胶SVIP"}}
	if a.levelLocked("jymaster") != "" || a.levelLocked("hires") != "" {
		t.Error("黑胶SVIP: something locked")
	}
	a.vip = []netease.Membership{{Name: "音乐包"}}
	if a.levelLocked("lossless") == "" {
		t.Error("音乐包 opened lossless")
	}
	for _, act := range a.qualityAction(nil).sub[0] {
		if act.label == "超清母带" && act.locked == "" {
			t.Error("the menu left 超清母带 open to 音乐包")
		}
	}
}

// A song of the cloud drive streams as uploaded, so its menu locks no level
// for a listener without membership, nor tags one VIP (#253); another song's
// menu still does.
func TestCloudSongQualityOpen(t *testing.T) {
	a := newTestApp()
	a.profile = &netease.Profile{UserID: 1}
	a.vipKnown, a.vip = true, nil
	cloud := &netease.Track{ID: 1, Privilege: &netease.Privilege{ID: 1, Pl: 320000, Cs: true}}
	for _, act := range a.qualityAction(cloud).sub[0] {
		if act.locked != "" || act.tag != "" {
			t.Errorf("cloud song: %s locked %q, tagged %q", act.label, act.locked, act.tag)
		}
	}
	other := &netease.Track{ID: 2, Privilege: &netease.Privilege{ID: 2, Pl: 320000, St: 0}}
	locked := 0
	for _, act := range a.qualityAction(other).sub[0] {
		if act.locked != "" {
			locked++
		}
	}
	if locked == 0 {
		t.Error("another song: nothing locked without membership")
	}
}
