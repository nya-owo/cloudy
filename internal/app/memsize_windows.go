//go:build windows

package app

import (
	"syscall"
	"time"
	"unsafe"
)

// trimGap is how long Windows waits between gentle working-set trims.
const trimGap = 3 * time.Second

var (
	procGetProcessMemoryInfo     = syscall.NewLazyDLL("psapi.dll").NewProc("GetProcessMemoryInfo")
	procSetProcessWorkingSetSize = syscall.NewLazyDLL("kernel32.dll").NewProc("SetProcessWorkingSetSize")
)

// processMemoryCounters is PROCESS_MEMORY_COUNTERS:
// https://learn.microsoft.com/windows/win32/api/psapi/ns-psapi-process_memory_counters
type processMemoryCounters struct {
	Cb                         uint32
	PageFaultCount             uint32
	PeakWorkingSetSize         uintptr
	WorkingSetSize             uintptr
	QuotaPeakPagedPoolUsage    uintptr
	QuotaPagedPoolUsage        uintptr
	QuotaPeakNonPagedPoolUsage uintptr
	QuotaNonPagedPoolUsage     uintptr
	PagefileUsage              uintptr
	PeakPagefileUsage          uintptr
}

// workingSet is the process's working set in bytes: the memory Windows
// keeps resident for it, including the renderer's textures. 0 when unknown.
func workingSet() uint64 {
	var c processMemoryCounters
	c.Cb = uint32(unsafe.Sizeof(c))
	ok, _, _ := procGetProcessMemoryInfo.Call(^uintptr(0), uintptr(unsafe.Pointer(&c)), uintptr(c.Cb))
	if ok == 0 {
		return 0
	}
	return uint64(c.WorkingSetSize)
}

// trimWorkingSetTo asks Windows to trim the working set down to about max
// bytes, instead of emptying it like Task Manager's Empty Working Set (which
// drops the process to ~9 MB and makes the next frames fault everything back
// in). Passing real min/max limits makes Windows drop only the excess pages.
func trimWorkingSetTo(max uint64) bool {
	if max == 0 {
		return false
	}
	ok, _, _ := procSetProcessWorkingSetSize.Call(^uintptr(0), uintptr(max/2), uintptr(max))
	return ok != 0
}
