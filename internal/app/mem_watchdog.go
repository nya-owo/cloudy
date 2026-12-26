package app

import (
	"runtime/debug"
	"time"
)

// The first moments after starting load the window, covers and fonts: Go's GC
// stays loose so they do not stutter. Afterwards the GC tightens, and a
// watchdog keeps the Windows working set (which includes native renderer
// textures Go cannot free) from drifting up to hundreds of megabytes.
const (
	startupGrace     = 10 * time.Second
	startupGCPercent = 100
	steadyGCPercent  = 40
	watchEvery       = 2 * time.Second
	gentleWSHigh     = 105 << 20
	gentleWSTarget   = 76 << 20
	trimGap          = 3 * time.Second
)

func init() {
	debug.SetGCPercent(startupGCPercent)
	go watchMemory()
}

func watchMemory() {
	time.Sleep(startupGrace)
	debug.SetGCPercent(steadyGCPercent)
	var lastTrim time.Time
	for range time.Tick(watchEvery) {
		if time.Since(lastTrim) < trimGap {
			continue
		}
		ws := workingSet()
		if ws < gentleWSHigh {
			continue
		}
		target := uint64(gentleWSTarget)
		if ws > 200<<20 {
			// Startup can hold ~340 MB before the grace ends; bring it down in
			// two steps (about 150 MB, then 76 MB) so pages are not pulled out
			// all at once while the window is still being used.
			target = 150 << 20
		}
		if trimWorkingSetTo(target) {
			lastTrim = time.Now()
		}
	}
}
