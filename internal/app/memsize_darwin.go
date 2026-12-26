//go:build darwin

package app

import (
	"os"
	"sync"
	"time"
	"unsafe"

	"github.com/ebitengine/purego"
)

// trimGap is how long macOS waits between idle resident-memory checks and
// releases; longer than Windows because there is no partial working-set trim.
const trimGap = 15 * time.Second

const (
	procPIDTaskInfo = 4
	procTaskInfoSz  = 96
)

// procTaskInfo is the prefix of macOS's struct proc_taskinfo that carries
// resident size; the fields after it are counters we do not need.
type procTaskInfo struct {
	VirtualSize uint64
	Resident    uint64
	_           [procTaskInfoSz - 16]byte
}

var loadProcPidInfo = sync.OnceValue(func() func(int32, uint32, uint64, uintptr, int32) int32 {
	lib, err := purego.Dlopen("/usr/lib/libSystem.B.dylib", purego.RTLD_GLOBAL|purego.RTLD_NOW)
	if err != nil {
		return nil
	}
	var fn func(int32, uint32, uint64, uintptr, int32) int32
	purego.RegisterLibFunc(&fn, lib, "proc_pidinfo")
	return fn
})

// workingSet is the process's resident set size on macOS, from libproc's
// proc_pidinfo(PROC_PIDTASKINFO). 0 when unknown.
func workingSet() uint64 {
	fn := loadProcPidInfo()
	if fn == nil {
		return 0
	}
	var info procTaskInfo
	n := fn(int32(os.Getpid()), procPIDTaskInfo, 0, uintptr(unsafe.Pointer(&info)), int32(unsafe.Sizeof(info)))
	if n <= 0 {
		return 0
	}
	return info.Resident
}

// trimWorkingSetTo has no macOS equivalent of Windows's working-set cap;
// trimHigh falls back to debug.FreeOSMemory when this returns false.
func trimWorkingSetTo(uint64) bool { return false }
