package app

import (
	"syscall"
	"unsafe"
)

var (
	psapi     = syscall.NewLazyDLL("psapi.dll")
	procEmpty = psapi.NewProc("EmptyWorkingSet")
	procMem   = psapi.NewProc("GetProcessMemoryInfo")
)

// trimWorkingSet hands back the pages the app has stopped touching, so that
// what it is charged for is what it is using rather than all the large
// window had, a window ago: hidden, or playing in the small one, the app
// comes back to few megabytes of them, and the pages it left are the system's
// until they are read again (the user, 2026-12-08: the small window went on
// taking most of what the large one had).
func trimWorkingSet() {
	h, err := syscall.GetCurrentProcess()
	if err != nil {
		return
	}
	procEmpty.Call(uintptr(h))
}

// processMemoryCounters is PROCESS_MEMORY_COUNTERS_EX: the process's memory,
// as psapi counts it.
type processMemoryCounters struct {
	cb                         uint32
	pageFaultCount             uint32
	peakWorkingSetSize         uintptr
	workingSetSize             uintptr
	quotaPeakPagedPoolUsage    uintptr
	quotaPagedPoolUsage        uintptr
	quotaPeakNonPagedPoolUsage uintptr
	quotaNonPagedPoolUsage     uintptr
	pagefileUsage              uintptr
	peakPagefileUsage          uintptr
}

// workingSet is how much memory the app is charged for: the pages it has
// touched that are in RAM, the number the task manager shows.
func workingSet() uint64 {
	h, err := syscall.GetCurrentProcess()
	if err != nil {
		return 0
	}
	var c processMemoryCounters
	c.cb = uint32(unsafe.Sizeof(c))
	r, _, _ := procMem.Call(uintptr(h), uintptr(unsafe.Pointer(&c)), uintptr(c.cb))
	if r == 0 {
		return 0
	}
	return uint64(c.workingSetSize)
}
