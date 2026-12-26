//go:build linux

package app

import (
	"os"
	"strconv"
	"strings"
	"time"
)

// trimGap is how long Linux waits between idle resident-memory checks and
// releases; longer than Windows because there is no partial working-set trim.
const trimGap = 15 * time.Second

// workingSet is the process's resident set size on Linux, read from
// /proc/self/statm (second field is resident pages). 0 when unknown.
func workingSet() uint64 {
	b, err := os.ReadFile("/proc/self/statm")
	if err != nil {
		return 0
	}
	fields := strings.Fields(string(b))
	if len(fields) < 2 {
		return 0
	}
	pages, err := strconv.ParseUint(fields[1], 10, 64)
	if err != nil {
		return 0
	}
	return pages * uint64(os.Getpagesize())
}

// trimWorkingSetTo has no Linux equivalent of Windows's working-set cap;
// trimHigh falls back to debug.FreeOSMemory when this returns false.
func trimWorkingSetTo(uint64) bool { return false }
