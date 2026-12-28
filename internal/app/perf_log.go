package app

import (
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/nya-owo/cloudy/internal/diag"
	"github.com/nya-owo/cloudy/internal/memuse"
	"github.com/nya-owo/cloudy/internal/music"
)

// perf.log says how much memory the app took as it changed page, song or
// window, so that a listener who sees it take too much has something to
// send in: by then what took it is mostly over. It names kinds of pages
// only, never what they show.
const (
	// perfSettle is how long after the last change a line says what it
	// came to: past the covers of a page.
	perfSettle = 4 * time.Second
	// perfJump is how much more memory within perfWindow gets a line.
	perfJump   = 150 << 20
	perfWindow = 10 * time.Second
)

// perfState is what of the app perf.log follows.
type perfState struct {
	page             pageKind
	song             music.TrackKey
	np, lyrics, mini bool
}

// perfLog writes perf.log. The main thread tells it what changes; what
// looks at the memory runs beside it.
type perfLog struct {
	mu      sync.Mutex
	known   bool // at is set
	at      perfState
	covers  int       // bytes the covers' cache holds
	changed time.Time // the last change without its line on what it came to; zero, none
	seen    []perfSeen

	// Tests put their own.
	read func() memuse.Use
	note func(format string, args ...any)
	now  func() time.Time
}

type perfSeen struct {
	at    time.Time
	total uint64
}

// watchPerf tells perf.log what the app shows and plays. It is called as
// often as syncThumbs, and as cheap when nothing changed.
func (a *app) watchPerf() {
	if a.perf == nil || a.pl == nil || a.art == nil {
		return
	}
	st := perfState{page: a.route.page, np: a.npShown(), lyrics: a.deskWin != nil, mini: a.miniWin != nil}
	if tr := a.pl.Current(); tr != nil {
		st.song = tr.Key()
	}
	a.perf.follow(st, a.art.size)
}

// follow writes a line for each thing that changed.
func (p *perfLog) follow(st perfState, covers int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.covers = covers
	was := p.at
	if p.known && st == was {
		return
	}
	p.at = st
	if !p.known {
		p.known = true
		p.write("first page "+automationPages[st.page], true)
		return
	}
	var what []string
	if st.page != was.page {
		what = append(what, "page "+automationPages[was.page]+" -> "+automationPages[st.page])
	}
	if st.song != was.song {
		what = append(what, "song changed")
	}
	for _, v := range []struct {
		name    string
		is, was bool
	}{{"now playing", st.np, was.np}, {"desktop lyrics", st.lyrics, was.lyrics}, {"mini player", st.mini, was.mini}} {
		switch {
		case v.is && !v.was:
			what = append(what, v.name+" opened")
		case !v.is && v.was:
			what = append(what, v.name+" closed")
		}
	}
	p.write(strings.Join(what, ", "), true)
}

// event writes a line for what follow doesn't see.
func (p *perfLog) event(what string) {
	if p == nil {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	p.write(what, false)
}

// look writes what the last change came to, once it settled, and a line
// when memory jumped. Call it every few seconds.
func (p *perfLog) look() {
	p.mu.Lock()
	defer p.mu.Unlock()
	now, u := p.time(), p.use()
	for len(p.seen) > 0 && now.Sub(p.seen[0].at) > perfWindow {
		p.seen = p.seen[1:]
	}
	// The last of the lowest, for how long the jump took.
	least := perfSeen{now, u.Total()}
	for _, s := range p.seen {
		if s.total <= least.total {
			least = s
		}
	}
	p.seen = append(p.seen, perfSeen{now, u.Total()})
	if grown := u.Total() - least.total; grown >= perfJump {
		p.line(fmt.Sprintf("jumped +%d MB in %.0f s", grown>>20, now.Sub(least.at).Seconds()), u)
		// The next line is for as much again.
		p.seen = p.seen[len(p.seen)-1:]
	}
	if !p.changed.IsZero() && now.Sub(p.changed) >= perfSettle {
		p.changed = time.Time{}
		p.line("settled", u)
	}
}

// write writes a line with the memory as it is; change has look write
// another once it settled. The caller holds p.mu, as for line.
func (p *perfLog) write(what string, change bool) {
	if change {
		p.changed = p.time()
	}
	p.line(what, p.use())
}

func (p *perfLog) line(what string, u memuse.Use) {
	note := p.note
	if note == nil {
		note = diag.Perf
	}
	commit := ""
	if u.Commit > 0 {
		commit = fmt.Sprintf(", commit %d", u.Commit>>20)
	}
	at := []string{"on " + automationPages[p.at.page]}
	for _, v := range []struct {
		name string
		on   bool
	}{{"now playing", p.at.np}, {"desktop lyrics", p.at.lyrics}, {"mini player", p.at.mini}} {
		if v.on {
			at = append(at, v.name)
		}
	}
	note("%s | %d MB%s, go %d + %d free, covers %d | %s", what,
		u.Private>>20, commit, u.GoUsed>>20, u.GoFree>>20, p.covers>>20, strings.Join(at, ", "))
}

func (p *perfLog) use() memuse.Use {
	if p.read != nil {
		return p.read()
	}
	return memuse.Read()
}

func (p *perfLog) time() time.Time {
	if p.now != nil {
		return p.now()
	}
	return time.Now()
}
