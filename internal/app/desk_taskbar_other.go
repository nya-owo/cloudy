//go:build !windows

package app

import "github.com/egoist/mygo"

// keepOverTaskbar keeps a window over the taskbar: on Windows only.
func keepOverTaskbar(hwnd uintptr) bool { return false }

// keepAboveWindow places hwnd above ref: on Windows only.
func keepAboveWindow(hwnd, ref uintptr) {}

// dockInTaskbar embeds hwnd into the taskbar: on Windows only.
func dockInTaskbar(hwnd, bar uintptr) bool { return false }

// isDockedInTaskbar reports whether hwnd is docked in bar: on Windows only.
func isDockedInTaskbar(hwnd, bar uintptr) bool { return false }

// undockFromTaskbar detaches hwnd from its taskbar parent: on Windows only.
func undockFromTaskbar(hwnd uintptr) {}

// keepTopInTaskbar raises hwnd among taskbar children: on Windows only.
func keepTopInTaskbar(hwnd, bar uintptr) {}

// placeDockedInTaskbar places a docked capsule in the taskbar: on Windows only.
func placeDockedInTaskbar(hwnd, bar uintptr, band mygo.Rectangle, x, y, w, h int, d mygo.Display) bool {
	return false
}

// taskbarFor returns the taskbar HWND for band: on Windows only.
func taskbarFor(band mygo.Rectangle, d mygo.Display) (uintptr, struct{}, float32, bool) {
	return 0, struct{}{}, 1, false
}

// taskbarOccupied returns what covers a taskbar, in DIPs along it: on Windows
// only, where a taskbar has buttons over it.
func taskbarOccupied(band mygo.Rectangle, d mygo.Display) [][2]int { return nil }
