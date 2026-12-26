package app

import (
	"math"
	"runtime/debug"
	"runtime/metrics"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
)

// Left to itself, Go collects an idle heap only every two minutes, and
// gives the pages it frees back to Windows slowly, keeping a heap's worth
// more than it uses; the renderer frees a canvas's texture only once the
// canvas is collected. So what a page or a view took stays counted
// against the app long after it goes. debug.FreeOSMemory collects at once
// and hands the free pages back: the app calls it when it is quiet.
const (
	// releaseDelay is how long after a heavy view goes (Now Playing
	// closed, the desk lyrics or the mini player shut) that the memory
	// goes back: past the frames that let go of it, and late enough that
	// turning it on and off again in quick turns pays once.
	releaseDelay = 1500 * time.Millisecond
	// hiddenDelay is how long after the window hides or minimizes: past
	// the two seconds after which its renderer frees its frame.
	hiddenDelay = 2500 * time.Millisecond
	// blurDelay is how long after the window loses the focus to another.
	blurDelay = 3 * time.Second
	// pageDelay is how long after the last change of page, browsing having
	// stopped there.
	pageDelay = 5 * time.Second
	// startupGrace is how long after starting the app leaves Go's GC looser
	// and skips memory releases and working-set trimming: loading the
	// window, covers and fonts is smoother with memory headroom, and the
	// app settles afterwards.
	startupGrace = 10 * time.Second
	// startupGCPercent and steadyGCPercent are Go's GC target before and
	// after startupGrace. 100 lets the heap grow instead of collecting
	// during the first frames; 40 keeps the steady heap small.
	startupGCPercent = 100
	steadyGCPercent  = 40
	// quietEvery is how often the app looks whether memory it no longer
	// uses has piled up without any of the above: what starting took, what
	// opening Now Playing did, and what it leaves behind when it plays for
	// hours. A look takes microseconds.
	quietEvery = 2 * time.Second
	// quietGap and eventGap are how long after memory last went back that
	// such a look, or a blur or page change, may send it back again.
	quietGap = 10 * time.Second
	eventGap = 10 * time.Second
	// quietWorth and eventWorth are the least memory that sending back
	// takes, for a look or for a blur or page change to do it.
	quietWorth = 16 << 20
	eventWorth = 10 << 20
	// gentleWSHigh and gentleWSTarget bound the working set without emptying
	// it: once it passes gentleWSHigh (usually native renderer textures Go
	// cannot free), the system trims it back to about gentleWSTarget, so it
	// stays roughly 70–110 MB instead of growing to 300 MB or collapsing
	// from 100 MB to a few MB.
	gentleWSHigh   = 105 << 20
	gentleWSTarget = 76 << 20
	// softCap is the working set past which an idle app trims it even when
	// the Go heap has nothing to give back, leaving room for the frames of
	// a page change.
	softCap = 230 << 20
)

// releaseLow keeps Go's releases from pushing the working set below the
// range the app wants to stay in. It is a variable so tests on a small
// test process can turn the floor off and exercise the release paths.
var releaseLow uint64 = 60 << 20

// memRelease is when memory last went back, and the release on its way.
type memRelease struct {
	t        *time.Timer
	pending  bool
	worth    uint64 // the least memory the release on its way needs to get back; 0, any
	last     time.Time
	lastTrim time.Time
	count    int // how many times memory went back, for the mem scene
}

// releaseSoon gives back the memory of a view just gone, once
// releaseDelay passes with no other release asked for. Call it on the
// main thread, as all of these.
func (a *app) releaseSoon() { a.releaseAfter(releaseDelay, 0) }

// releaseAfter gives back the memory the app no longer uses, once d
// passes with no other release asked for, if at least worth bytes of it
// would go (any for 0) and, unless worth is 0, eventGap passed since it
// last went back.
func (a *app) releaseAfter(d time.Duration, worth uint64) {
	m := &a.mem
	if m.pending {
		m.worth = min(m.worth, worth)
	} else {
		m.pending, m.worth = true, worth
	}
	if a.win == nil {
		// No window, no main thread to run it on: as in tests.
		return
	}
	if m.t == nil {
		m.t = time.AfterFunc(d, func() { mygo.RunOnMain(a.releaseDue) })
	} else {
		m.t.Reset(d)
	}
}

// inStartupGrace reports whether the app is still in the first moments
// after starting, when memory releases and tight GC would cause stutter.
// Apps made in tests have no startedAt, so they are never in the grace.
func (a *app) inStartupGrace() bool {
	return !a.startedAt.IsZero() && time.Since(a.startedAt) < startupGrace
}

// releaseDue runs the release on its way, when its time comes.
func (a *app) releaseDue() {
	m := &a.mem
	if !m.pending {
		return
	}
	if a.inStartupGrace() {
		m.pending = false
		return
	}
	if a.npMoving() {
		// Opening or closing Now Playing allocates as it goes: once it
		// stops.
		if m.t != nil {
			m.t.Reset(time.Second)
		}
		return
	}
	m.pending = false
	if m.worth > 0 && (time.Since(m.last) < eventGap || reclaimable() < m.worth) {
		return
	}
	a.freeOSMemory()
}

// quietCheck gives back the memory piled up, unused, when it finds
// quietWorth of it, or the working set is past softCap, quietGap after it
// last went back. Below releaseLow it leaves memory alone so the working
// set stays steady instead of dipping to a few megabytes.
func (a *app) quietCheck() {
	m := &a.mem
	ws := workingSet()
	if a.inStartupGrace() || m.pending || a.npMoving() || time.Since(m.last) < quietGap || (ws > 0 && ws < releaseLow) {
		return
	}
	if ws < gentleWSHigh && reclaimable() < quietWorth {
		return
	}
	a.freeOSMemory()
}

// trimHigh keeps the resident memory from drifting up to 300 MB: past
// gentleWSHigh, Windows trims only the excess down to about gentleWSTarget
// instead of emptying it to a few megabytes. macOS and Linux have no
// working-set cap API, so they return freed Go pages and drop idle textures
// instead. Runs on the main thread from watchQuiet, throttled by trimGap.
func (a *app) trimHigh() {
	m := &a.mem
	if a.inStartupGrace() || a.npMoving() || time.Since(m.lastTrim) < trimGap {
		return
	}
	ws := workingSet()
	if ws == 0 || ws < gentleWSHigh {
		return
	}
	target := uint64(gentleWSTarget)
	if ws > 200<<20 {
		// Startup can hold a lot before the grace ends; bring it down in
		// two steps (≈150 MB, then ≈76 MB) so pages are not pulled out all
		// at once while the window is still being used.
		target = 150 << 20
	}
	if trimWorkingSetTo(target) {
		m.lastTrim = time.Now()
		return
	}
	a.freeOSMemory()
	m.lastTrim = time.Now()
}

// watchQuiet has quietCheck look every quietEvery for as long as the app
// runs. The first 10 seconds after starting are left alone (startupGrace):
// the window, covers and fonts are still loading, and collecting or
// trimming then makes startup stutter; afterwards GC tightens to
// steadyGCPercent and the working set is gradually brought under softCap.
func (a *app) watchQuiet() {
	go func() {
		if a.inStartupGrace() {
			time.Sleep(time.Until(a.startedAt.Add(startupGrace)))
		}
		mygo.RunOnMain(func() { debug.SetGCPercent(steadyGCPercent) })
		for range time.Tick(quietEvery) {
			if a.inStartupGrace() {
				continue
			}
			raiseLimit()
			if workingSet() >= gentleWSHigh {
				mygo.RunOnMain(a.trimHigh)
			} else if reclaimable() >= quietWorth || workingSet() >= softCap {
				mygo.RunOnMain(a.quietCheck)
			}
		}
	}()
}

// releaseHidden lets go of what a hidden window has no use for, then gives
// the memory back: hidden to the tray, what the window drew (releaseViews)
// too, as it may stay hidden for hours. Minimized, it keeps what it drew as
// it is often back soon, but lets the covers beyond hiddenArtLimit go:
// each kept cover also keeps its texture, and minimized is when the app
// sits in the background the longest.
func (a *app) releaseHidden(tray bool) {
	a.art.setHidden(true)
	if tray {
		a.releaseViews()
	}
	a.trimPageCaches()
	a.trimAutoCache()
	a.releaseAfter(hiddenDelay, 0)
}

// releaseViews lets go of what the window drew, each of it drawn again for
// what it shows when it is back: the backdrop Now Playing paints, the
// record's label and spectrogram, the window a theme change keeps for its
// reveal, and the gallery's previews, a megabyte each.
func (a *app) releaseViews() {
	a.backdropCache = backdropCache{}
	a.an.drop()
	if r := a.reveal; r != nil && !r.applied.IsZero() {
		// The theme changed already: the reveal of a window out of sight
		// is over. One not yet applied stays, to apply it.
		a.reveal, r.old = nil, nil
	}
	clear(a.pageGallery.thumbs)
	clear(a.pageGallery.thumbSeen)
}

// hiddenArtLimit is how many bytes of covers the cache keeps while the
// window is hidden to the tray or minimized.
const hiddenArtLimit = 2 << 20

// setHidden keeps the tray budget in effect even for covers that finish
// loading after the window has gone away.
func (c *artCache) setHidden(hidden bool) {
	c.limit = artLimit
	if hidden {
		c.limit = hiddenArtLimit
		if c.size > c.limit {
			c.trim(c.limit)
		}
	}
}

// npMoving reports whether Now Playing is opening or closing.
func (a *app) npMoving() bool { return a.npAt() > 0.001 && a.npAt() < 0.999 }

func (a *app) freeOSMemory() {
	if a.inStartupGrace() {
		return
	}
	if ws := workingSet(); ws > 0 && ws < releaseLow {
		// Already at the bottom of the range we want to stay in: collecting
		// now would only drop the working set lower and make the next frames
		// fault it all back in.
		return
	}
	a.mem.last = time.Now()
	a.mem.count++
	// Off the main thread: collecting takes a few milliseconds that the
	// window's frames need not wait for.
	go func() {
		debug.FreeOSMemory()
		// The working set is bounded separately by trimHigh, which drops
		// only pages above a target instead of emptying the process.
		if objects, _, free, ok := heapNow(); ok {
			heapKept.Store(objects + free)
			limitGarbage()
		}
	}()
}

// garbageRoom is how far Go's memory grows past what it held after the last
// release before Go collects more often than SetGCPercent has it: pages
// opened one after the other leave a few dozen covers' pixels each, and
// would double it.
const garbageRoom = 24 << 20

// limitGarbage sets Go's memory limit garbageRoom above what it holds now.
func limitGarbage() { debug.SetMemoryLimit(int64(goMemory()) + garbageRoom) }

// raiseLimit sets the limit anew once memory in use, as of the last
// collection, comes within half of garbageRoom of it, as with a playlist
// of thousands: Go would collect all the time to stay below it.
func raiseLimit() {
	limit := debug.SetMemoryLimit(-1)
	if limit == math.MaxInt64 {
		return // not set yet
	}
	objects, live, free, ok := heapNow()
	if !ok {
		return
	}
	inUse := goMemory() - min(free, goMemory())
	if objects > live {
		inUse -= min(objects-live, inUse)
	}
	if int64(inUse)+garbageRoom/2 > limit {
		debug.SetMemoryLimit(int64(inUse) + garbageRoom)
	}
}

// goMemory is how many bytes Go holds of the system, as its memory limit
// counts them.
func goMemory() uint64 {
	s := []metrics.Sample{{Name: "/memory/classes/total:bytes"}, {Name: "/memory/classes/heap/released:bytes"}}
	metrics.Read(s)
	if s[0].Value.Kind() != metrics.KindUint64 || s[1].Value.Kind() != metrics.KindUint64 {
		return 0
	}
	return s[0].Value.Uint64() - s[1].Value.Uint64()
}

// heapKept is how many bytes the heap held right after memory last went
// back, 0 before it first did.
var heapKept atomic.Uint64

// reclaimable is about how many bytes of the heap a collection would free
// and give back: the garbage made since the last one, the pages freed
// that Go still holds, and what the heap grew past what memory last went
// back with, as when a page is built up front.
func reclaimable() uint64 {
	objects, live, free, ok := heapNow()
	if !ok {
		return 0
	}
	var garbage, grown uint64
	if objects > live {
		garbage = objects - live
	}
	if kept := heapKept.Load(); objects+free > kept {
		grown = objects + free - kept
	}
	return max(garbage+free, grown)
}

// heapNow is how many bytes the heap's objects take, how many of them were
// in use at the last collection, and how many it holds free.
func heapNow() (objects, live, free uint64, ok bool) {
	s := []metrics.Sample{
		{Name: "/memory/classes/heap/objects:bytes"},
		{Name: "/gc/heap/live:bytes"},
		{Name: "/memory/classes/heap/free:bytes"},
	}
	metrics.Read(s)
	for _, x := range s {
		if x.Value.Kind() != metrics.KindUint64 {
			return 0, 0, 0, false
		}
	}
	return s[0].Value.Uint64(), s[1].Value.Uint64(), s[2].Value.Uint64(), true
}