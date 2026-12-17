package app

import (
	"math"
	"os"
	"syscall"
	"unsafe"

	"github.com/egoist/mygo"
)

var (
	procFindWindowExW         = user32.NewProc("FindWindowExW")
	procGetWindowZ            = user32.NewProc("GetWindow")
	procGetParent             = user32.NewProc("GetParent")
	procSetParent             = user32.NewProc("SetParent")
	procGetWindowLongPtrW     = user32.NewProc("GetWindowLongPtrW")
	procSetWindowLongPtrW     = user32.NewProc("SetWindowLongPtrW")
	procSendMessageTimeoutW   = user32.NewProc("SendMessageTimeoutW")
	procGetClientRect         = user32.NewProc("GetClientRect")
	procMapWindowPoints       = user32.NewProc("MapWindowPoints")
	procGetWindowThreadProcID = user32.NewProc("GetWindowThreadProcessId")
	procGetDpiForWindow       = user32.NewProc("GetDpiForWindow")
)

// taskbarClasses are the classes of the taskbars: the main screen's, and
// those of the others.
var taskbarClasses = []string{"Shell_TrayWnd", "Shell_SecondaryTrayWnd"}

// taskbars returns the taskbars' windows.
func taskbars() []uintptr {
	var out []uintptr
	for _, class := range taskbarClasses {
		name, err := syscall.UTF16PtrFromString(class)
		if err != nil {
			continue
		}
		var after uintptr
		for range 16 {
			h, _, _ := procFindWindowExW.Call(0, after, uintptr(unsafe.Pointer(name)), 0)
			if h == 0 {
				break
			}
			out = append(out, h)
			after = h
		}
	}
	return out
}

// taskbarResponsive verifies that a taskbar HWND belongs to a responsive
// Explorer thread before performing cross-process SetParent / SetWindowPos.
func taskbarResponsive(bar uintptr) bool {
	if bar == 0 {
		return false
	}
	if ok, _, _ := procIsWindow.Call(bar); ok == 0 {
		return false
	}
	const smtoBlock, smtoAbortIfHung = 0x0001, 0x0002
	var res uintptr
	r, _, _ := procSendMessageTimeoutW.Call(bar, 0 /* WM_NULL */, 0, 0, smtoBlock|smtoAbortIfHung, 120, uintptr(unsafe.Pointer(&res)))
	return r != 0
}

// dockInTaskbar embeds hwnd as a WS_CHILD of taskbar bar (Shell_TrayWnd or
// Shell_SecondaryTrayWnd), matching Melos / FluentFlyout's TaskbarDockService:
// clicking the taskbar or switching taskbar apps then raises the taskbar and
// capsule together as one atomic DWM visual tree with zero flash and zero
// chance of the taskbar (or Windhawk Taskbar Styler) covering the capsule.
func dockInTaskbar(hwnd, bar uintptr) bool {
	if hwnd == 0 || !taskbarResponsive(bar) {
		return false
	}
	if ok, _, _ := procIsWindow.Call(hwnd); ok == 0 {
		return false
	}
	if p, _, _ := procGetParent.Call(hwnd); p == bar {
		keepTopInTaskbar(hwnd, bar)
		return true
	}
	const (
		gwlStyle         = ^uintptr(15) // -16
		gwlExStyle       = ^uintptr(19) // -20
		wsChild          = 0x40000000
		wsPopup          = 0x80000000
		wsExTopmost      = 0x00000008
		wsExNoParentNtfy = 0x00000004
	)
	style, _, _ := procGetWindowLongPtrW.Call(hwnd, gwlStyle)
	ex, _, _ := procGetWindowLongPtrW.Call(hwnd, gwlExStyle)
	newStyle := (style &^ wsPopup) | wsChild
	newEx := (ex &^ wsExTopmost) | wsExNoParentNtfy
	procSetWindowLongPtrW.Call(hwnd, gwlStyle, newStyle)
	procSetWindowLongPtrW.Call(hwnd, gwlExStyle, newEx)
	procSetParent.Call(hwnd, bar)
	if p, _, _ := procGetParent.Call(hwnd); p == bar {
		keepTopInTaskbar(hwnd, bar)
		return true
	}
	// Roll back styles if SetParent was refused.
	procSetWindowLongPtrW.Call(hwnd, gwlExStyle, ex)
	procSetWindowLongPtrW.Call(hwnd, gwlStyle, style)
	return false
}

// isDockedInTaskbar reports whether hwnd is currently a live child of bar.
func isDockedInTaskbar(hwnd, bar uintptr) bool {
	if hwnd == 0 || bar == 0 {
		return false
	}
	if ok, _, _ := procIsWindow.Call(bar); ok == 0 {
		return false
	}
	p, _, _ := procGetParent.Call(hwnd)
	return p == bar
}

// undockFromTaskbar detaches hwnd from its taskbar parent and restores its
// top-level WS_POPUP styles, matching Melos's UndockWindow so Explorer is
// never left holding a stale child or stalled on close.
func undockFromTaskbar(hwnd uintptr) {
	if hwnd == 0 {
		return
	}
	if ok, _, _ := procIsWindow.Call(hwnd); ok == 0 {
		return
	}
	parent, _, _ := procGetParent.Call(hwnd)
	if parent == 0 {
		return
	}
	const (
		gwlStyle         = ^uintptr(15) // -16
		gwlExStyle       = ^uintptr(19) // -20
		wsChild          = 0x40000000
		wsPopup          = 0x80000000
		wsExTopmost      = 0x00000008
		wsExNoParentNtfy = 0x00000004
		swpNoSize        = 0x0001
		swpNoMove        = 0x0002
		swpNoZOrder      = 0x0004
		swpNoActivate    = 0x0010
		swpHideWindow    = 0x0080
		swpAsyncPos      = 0x4000
	)
	procSetWindowPosMini.Call(hwnd, 0, 0, 0, 0, 0, swpNoMove|swpNoSize|swpNoZOrder|swpNoActivate|swpHideWindow|swpAsyncPos)
	if taskbarResponsive(parent) {
		procSetParent.Call(hwnd, 0)
	}
	style, _, _ := procGetWindowLongPtrW.Call(hwnd, gwlStyle)
	procSetWindowLongPtrW.Call(hwnd, gwlStyle, (style&^wsChild)|wsPopup)
	ex, _, _ := procGetWindowLongPtrW.Call(hwnd, gwlExStyle)
	procSetWindowLongPtrW.Call(hwnd, gwlExStyle, (ex&^wsExNoParentNtfy)|wsExTopmost)
}

// keepTopInTaskbar ensures a docked capsule stays at HWND_TOP among the
// taskbar's children (above Windows 11's DesktopWindowContentBridge and
// Windhawk Taskbar Styler visuals), using SWP_ASYNCWINDOWPOS so it never
// blocks Explorer.
func keepTopInTaskbar(hwnd, bar uintptr) {
	if hwnd == 0 || bar == 0 {
		return
	}
	const gwHwndPrev = 3
	if prev, _, _ := procGetWindowZ.Call(hwnd, gwHwndPrev); prev == 0 {
		return // already topmost child of bar
	}
	const (
		hwndTop       = 0
		swpNoSize     = 0x0001
		swpNoMove     = 0x0002
		swpNoActivate = 0x0010
		swpAsyncPos   = 0x4000
	)
	procSetWindowPosMini.Call(hwnd, hwndTop, 0, 0, 0, 0, swpNoSize|swpNoMove|swpNoActivate|swpAsyncPos)
}

// placeDockedInTaskbar positions a docked capsule hwnd inside bar's client area
// corresponding to screen DIPs (x, y, w, h) within taskbar band on display d.
func placeDockedInTaskbar(hwnd, bar uintptr, band mygo.Rectangle, x, y, w, h int, d mygo.Display) bool {
	if hwnd == 0 || bar == 0 {
		return false
	}
	var client trayRect
	if ok, _, _ := procGetClientRect.Call(bar, uintptr(unsafe.Pointer(&client))); ok == 0 {
		return false
	}
	clientW, clientH := client.right-client.left, client.bottom-client.top
	if clientW <= 0 || clientH <= 0 {
		return false
	}
	scale := float64(d.ScaleFactor)
	if procGetDpiForWindow.Find() == nil {
		if dpi, _, _ := procGetDpiForWindow.Call(bar); dpi > 0 {
			scale = float64(dpi) / 96.0
		}
	}
	if scale <= 0 {
		scale = 1
	}
	var origin trayPoint
	procMapWindowPoints.Call(bar, 0, uintptr(unsafe.Pointer(&origin)), 1)
	pxW := int32(math.Round(float64(w) * scale))
	pxH := int32(math.Round(float64(h) * scale))
	pxX := int32(math.Round(float64(x-band.X) * scale))
	pxY := (clientH - pxH) / 2
	pxX = max(int32(0), min(pxX, max(int32(0), clientW-pxW)))
	pxY = max(int32(0), min(pxY, max(int32(0), clientH-pxH)))

	vis, _, _ := procIsWindowVisible.Call(hwnd)
	// Avoid redundant cross-process SetWindowPos when already landed and visible.
	var cur trayRect
	if vis != 0 {
		if ok, _, _ := procGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&cur))); ok != 0 {
			if cur.left == origin.x+pxX && cur.top == origin.y+pxY &&
				cur.right-cur.left == pxW && cur.bottom-cur.top == pxH {
				keepTopInTaskbar(hwnd, bar)
				return true
			}
		}
	}

	const (
		hwndTop       = 0
		swpNoActivate = 0x0010
		swpAsyncPos   = 0x4000
	)
	flags := uintptr(swpNoActivate)
	if vis != 0 {
		flags |= swpAsyncPos
	}
	procSetWindowPosMini.Call(hwnd, hwndTop, uintptr(pxX), uintptr(pxY), uintptr(pxW), uintptr(pxH), flags)
	return true
}

// keepOverTaskbar puts hwnd, a window always on top, back over a taskbar
// it lies on that has come over it, and reports whether it had to. The
// taskbar is always on top too, and comes over the others so whenever it
// is pressed, or an app made it clear, as TranslucentTB does: lyrics left
// on it were under it, clicked or not (#360). hwnd goes just over it, not
// over all: what the taskbar opens, previews and lists, stays over hwnd.
func keepOverTaskbar(hwnd uintptr) bool {
	if hwnd == 0 {
		return false
	}
	var r trayRect
	if ok, _, _ := procGetWindowRect.Call(hwnd, uintptr(unsafe.Pointer(&r))); ok == 0 {
		return false
	}
	for _, bar := range taskbars() {
		if v, _, _ := procIsWindowVisible.Call(bar); v == 0 {
			continue
		}
		var b trayRect
		if ok, _, _ := procGetWindowRect.Call(bar, uintptr(unsafe.Pointer(&b))); ok == 0 || !rectsMeet(r, b) {
			continue
		}
		if !windowAbove(bar, hwnd) {
			continue
		}
		const gwHwndPrev = 3
		const hwndTopmost = ^uintptr(0)
		const swpNoSize, swpNoMove, swpNoActivate, swpNoOwnerZOrder = 0x0001, 0x0002, 0x0010, 0x0200
		after, _, _ := procGetWindowZ.Call(bar, gwHwndPrev)
		if after == 0 || after == hwnd {
			after = hwndTopmost
		}
		procSetWindowPosMini.Call(hwnd, after, 0, 0, 0, 0, swpNoSize|swpNoMove|swpNoActivate|swpNoOwnerZOrder)
		if windowAbove(bar, hwnd) {
			procSetWindowPosMini.Call(hwnd, hwndTopmost, 0, 0, 0, 0, swpNoSize|swpNoMove|swpNoActivate|swpNoOwnerZOrder)
		}
		return true
	}
	return false
}

// keepAboveWindow places hwnd directly above ref in the topmost Z-order
// without activating either window or disturbing the taskbar's Z-order.
func keepAboveWindow(hwnd, ref uintptr) {
	if hwnd == 0 {
		return
	}
	const gwHwndPrev = 3
	const hwndTopmost = ^uintptr(0)
	const swpNoSize, swpNoMove, swpNoActivate, swpNoOwnerZOrder = 0x0001, 0x0002, 0x0010, 0x0200
	after := hwndTopmost
	if ref != 0 {
		if !windowAbove(ref, hwnd) {
			return // already above ref
		}
		if prev, _, _ := procGetWindowZ.Call(ref, gwHwndPrev); prev != 0 && prev != hwnd {
			after = prev
		}
	}
	procSetWindowPosMini.Call(hwnd, after, 0, 0, 0, 0, swpNoSize|swpNoMove|swpNoActivate|swpNoOwnerZOrder)
}

// rectsMeet reports whether a and b overlap.
func rectsMeet(a, b trayRect) bool {
	return a.left < b.right && b.left < a.right && a.top < b.bottom && b.top < a.bottom
}

// windowAbove reports whether the window a is above b: what is above b,
// always on top, is a few windows.
func windowAbove(a, b uintptr) bool {
	const gwHwndPrev = 3
	h := b
	for range 1024 {
		h, _, _ = procGetWindowZ.Call(h, gwHwndPrev)
		if h == 0 {
			return false
		}
		if h == a {
			return true
		}
	}
	return false
}

var (
	procEnumChildWindows = user32.NewProc("EnumChildWindows")
	// barKids is what EnumChildWindows found on the bar, gathered by barKid,
	// which is made once: a callback made afresh for each look would not keep.
	barKids []uintptr
	barKid  = syscall.NewCallback(func(h, _ uintptr) uintptr {
		barKids = append(barKids, h)
		return 1
	})
)

// taskbarFor returns the bar the band is on, its rect, and how many pixels of
// the screen a DIP is there.
func taskbarFor(band mygo.Rectangle, d mygo.Display) (uintptr, trayRect, float32, bool) {
	scale := float32(d.ScaleFactor)
	if scale <= 0 {
		scale = 1
	}
	to := func(x int) int32 { return int32(float32(x) * scale) }
	want := trayRect{left: to(band.X), top: to(band.Y), right: to(band.X + band.Width), bottom: to(band.Y + band.Height)}
	for _, h := range taskbars() {
		var r trayRect
		if ok, _, _ := procGetWindowRect.Call(h, uintptr(unsafe.Pointer(&r))); ok == 0 {
			continue
		}
		if near(r.left, want.left) && near(r.top, want.top) && near(r.right, want.right) && near(r.bottom, want.bottom) {
			return h, r, scale, true
		}
	}
	return 0, trayRect{}, scale, false
}

// near reports whether a and b are within a few pixels: a scaled band's edges
// are rounded.
func near(a, b int32) bool { return a-b < 4 && b-a < 4 }

// taskbarOccupied returns the stretches of band, a taskbar, that what is on the
// bar covers, in DIPs along it: its start button, the apps' buttons and the
// tray, which the capsule keeps out of the way of. What fills the bar whole, as
// the host Windows 11 draws the apps in, and Cloudy's own docked capsule child,
// are left out.
func taskbarOccupied(band mygo.Rectangle, d mygo.Display) [][2]int {
	bar, rect, scale, ok := taskbarFor(band, d)
	if !ok {
		return nil
	}
	selfPID := uint32(os.Getpid())
	barKids = barKids[:0]
	procEnumChildWindows.Call(bar, barKid, 0)
	whole := float32(rect.right - rect.left)
	var out [][2]int
	for _, kid := range barKids {
		var pid uint32
		procGetWindowThreadProcID.Call(kid, uintptr(unsafe.Pointer(&pid)))
		if pid == selfPID {
			continue // ignore Cloudy's own docked capsule and its surface child
		}
		var r trayRect
		if ok, _, _ := procGetWindowRect.Call(kid, uintptr(unsafe.Pointer(&r))); ok == 0 {
			continue
		}
		if v, _, _ := procIsWindowVisible.Call(kid); v == 0 {
			continue
		}
		if r.right <= r.left || r.bottom <= r.top {
			continue
		}
		if float32(r.right-r.left) >= whole*0.9 {
			continue
		}
		lo := band.X + int(float32(r.left-rect.left)/scale)
		hi := band.X + int(float32(r.right-rect.left)/scale)
		out = append(out, [2]int{lo, hi})
	}
	return out
}
