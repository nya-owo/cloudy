package app

import (
	"slices"
	"strings"
)

// Where the taskbar has room for its lyrics (taskbar_lyrics.go), told from
// its parts as taskbar_host_windows.go finds them.

// tbRect is a rectangle of the screen, in pixels.
type tbRect struct{ L, T, R, B int32 }

func (r tbRect) w() int32 { return r.R - r.L }
func (r tbRect) h() int32 { return r.B - r.T }

func tbPx(dip float32, dpi int) int32 { return int32(dip*float32(dpi)/96 + 0.5) }

// tbPart is a part of the taskbar UI Automation tells of.
type tbPart struct {
	id, class string
	r         tbRect
}

// tbLayout is what a look at the taskbar found: the taskbar, its scale,
// and its free room.
type tbLayout struct {
	ok      bool
	taskbar uintptr // Shell_TrayWnd
	bar     tbRect
	dpi     int
	// gaps are all the free rooms wide enough for the lyrics, from the left.
	gaps []tbRect
	// left is the room before the apps' buttons, where they are centered:
	// left of the Start button, or right of it as another app keeps Start
	// alone in the corner (#776). right is the room after them, up to the
	// tray, or to the widgets there.
	left, right tbRect
}

// same reports whether nothing changed since the look that found o.
func (l tbLayout) same(o tbLayout) bool {
	return l.ok == o.ok && l.taskbar == o.taskbar && l.bar == o.bar && l.dpi == o.dpi &&
		l.left == o.left && l.right == o.right && slices.Equal(l.gaps, o.gaps)
}

// roomFor returns where the lyrics go, and whether that is the left: the
// side chosen, else the left on a centered taskbar (#650: its left corner),
// else by the tray. A side with no room gives way to the other.
func (l tbLayout) roomFor(side string) (tbRect, bool) {
	least := tbPx(tbMinW, l.dpi)
	left := side == "left" || side != "right" && (l.left.w() >= l.right.w() || l.left.w() >= tbPx(240, l.dpi))
	if left && l.left.w() < least && l.right.w() >= least {
		left = false
	} else if !left && l.right.w() < least && l.left.w() >= least {
		left = true
	}
	if left {
		return l.left, true
	}
	return l.right, false
}

// find finds the free room of a taskbar lying along the screen's edge, from
// its parts: what is between those that take some, less a little kept clear
// by each. Its buttons take room (a part whose class says it is a button, the
// tray's icons), and others, the windows of other apps in it; what holds them,
// as the frame, takes none. own is the lyrics' own window, which is in the
// taskbar's tree too, and takes none; tray is the tray's window.
func (l *tbLayout) find(own, tray tbRect, parts []tbPart, others []tbRect) {
	bar, pad, least := l.bar, tbPx(8, l.dpi), tbPx(tbMinW, l.dpi)
	inBar := func(r tbRect) bool { return r.w() > 0 && r.h() > 0 && r.R > bar.L && r.L < bar.R }
	inOwn := func(r tbRect) bool { return r.L >= own.L && r.R <= own.R && r.T >= own.T && r.B <= own.B }
	var taken []tbRect
	if inBar(tray) {
		taken = append(taken, tray) // whole: what is between its icons is its own
	}
	for _, r := range others {
		// One over most of the taskbar is its backdrop, or covers it all.
		if inBar(r) && r.w() < bar.w()/2 {
			taken = append(taken, r)
		}
	}
	var start, apps int32 = -1, -1 // where Start is, and the first app's button
	for _, p := range parts {
		button := strings.Contains(p.class, "Button") || p.id == "SystemTrayIcon"
		// The lyrics' own parts have no class: one told by where it is would
		// hide an app's button that comes in under them.
		if !button || strings.HasPrefix(p.class, "MyGo") || !inBar(p.r) {
			continue
		}
		taken = append(taken, p.r)
		if p.id == "StartButton" {
			start = p.r.L
		} else if strings.Contains(p.class, "TaskListButton") && (apps < 0 || p.r.L < apps) {
			apps = p.r.L
		}
	}
	if start < 0 {
		// Not Windows 11's taskbar (Windows 10's names its parts
		// otherwise): by the tray alone, after whatever small part is
		// before it, the apps' buttons among them.
		if tray.w() <= 0 {
			return
		}
		before := bar.L
		for _, p := range parts {
			if r := p.r; r.w() > 0 && r.w() < bar.w()/4 && r.h() > 0 && r.R <= tray.L && !inOwn(r) && !strings.HasPrefix(p.class, "MyGo") {
				before = max(before, r.R)
			}
		}
		taken, apps = append(taken, tbRect{L: bar.L, T: bar.T, R: before, B: bar.B}), before
	}
	l.ok = true
	if apps < 0 {
		apps = start
	}
	slices.SortFunc(taken, func(a, b tbRect) int { return int(a.L - b.L) })
	at := bar.L
	for _, r := range append(taken, tbRect{L: bar.R, R: bar.R}) {
		if gap := (tbRect{L: at + pad, T: bar.T, R: r.L - pad, B: bar.B}); gap.w() >= least {
			l.gaps = append(l.gaps, gap)
			if gap.R > apps {
				l.right = gap // the last: by the tray
			} else if gap.w() > l.left.w() {
				l.left = gap
			}
		}
		at = max(at, r.R)
	}
}
