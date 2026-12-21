//go:build !windows

package app

// Only Windows has a taskbar the lyrics can go in (taskbar_host_windows.go).

const tbSupported = false

type tbRect struct{ L, T, R, B int32 }

func (r tbRect) w() int32 { return r.R - r.L }
func (r tbRect) h() int32 { return r.B - r.T }

type tbLayout struct {
	ok          bool
	taskbar     uintptr
	bar         tbRect
	dpi         int
	left, right tbRect
}

func (l tbLayout) roomFor(string) (tbRect, bool) { return tbRect{}, false }

func tbPx(dip float32, dpi int) int32 { return int32(dip*float32(dpi)/96 + 0.5) }

type tbScanner struct{}

func startTaskbarScan(func(tbLayout)) *tbScanner { return nil }
func (s *tbScanner) wake()                       {}
func (s *tbScanner) stop()                       {}
func tbAttach(hwnd, taskbar uintptr) bool        { return false }
func tbParent(uintptr) uintptr                   { return 0 }
func tbMove(hwnd uintptr, x, y, w, h int32)      {}
func tbSetOwn(tbRect)                            {}
