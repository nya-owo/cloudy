package app

import (
	"time"
	"unsafe"
)

// watchFloatDismiss watches for a mouse press outside any window returned by
// regions, and runs dismiss once when one lands outside all of them. Used for
// non-activating taskbar flyouts (the capsule's lyric card and panel settings)
// so opening or closing them never takes focus or lifts the taskbar over the
// capsule.
func watchFloatDismiss(regions func() []uintptr, done <-chan struct{}, dismiss func()) {
	go func() {
		t := time.NewTicker(35 * time.Millisecond)
		defer t.Stop()
		down := func(vk uintptr) bool {
			r, _, _ := procGetAsyncKeyState.Call(vk)
			return r&0x8000 != 0
		}
		// Ignore buttons still held from the click that opened the flyout.
		held := down(0x01) || down(0x02) || down(0x04)
		for {
			select {
			case <-done:
				return
			case <-t.C:
			}
			pressed := down(0x01) || down(0x02) || down(0x04)
			if !pressed {
				held = false
				continue
			}
			if held {
				continue
			}
			pt := cursorPos()
			inside := false
			for _, h := range regions() {
				if h == 0 {
					continue
				}
				if v, _, _ := procIsWindowVisible.Call(h); v == 0 {
					continue
				}
				var r trayRect
				if ok, _, _ := procGetWindowRect.Call(h, uintptr(unsafe.Pointer(&r))); ok != 0 {
					if pt.x >= r.left && pt.x < r.right && pt.y >= r.top && pt.y < r.bottom {
						inside = true
						break
					}
				}
			}
			if !inside {
				dismiss()
				return
			}
			held = true
		}
	}()
}
