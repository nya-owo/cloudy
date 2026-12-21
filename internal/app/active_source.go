package app

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/nya-owo/cloudy/internal/music"
	"github.com/nya-owo/cloudy/internal/plugin"
)

// The active source owns the pages and the account. A queue, on the other
// hand, can mix sources: every track keeps its own provider.
func (a *app) activeSource() string {
	if id := a.settings.ActiveSource; id != "" && installedSource(id) {
		return id
	}
	if !installedSource(accountSource) {
		if id := publicSource("search"); id != "" {
			return id
		}
	}
	return accountSource
}

func (a *app) activeProfile() *music.Account {
	if a.activeSource() == accountSource {
		return a.profile
	}
	return a.otherProfile
}

func (a *app) hasAccount() bool {
	id := a.activeSource()
	src, err := sources.Of(music.Ref{Source: id})
	return err == nil && (id == accountSource || src.Can("account") && src.Can("signIn") && src.Can("signOut"))
}

func (a *app) switchSource(id string) {
	if id == a.activeSource() || !installedSource(id) {
		return
	}
	if a.inTogether() {
		a.say("source", "请先结束一起听，再切换音源")
		return
	}
	a.selectSource(id)
}

// Do not call SignOut when changing providers. Their independent sessions
// are restored by Account on the next visit, including after a restart.
func (a *app) selectSource(id string) {
	a.settings.ActiveSource = id
	a.sideFold()
	a.changed()
	a.dismissSuggestions()
	a.accountOpen, a.signingOut = false, false
	if a.login.cancel != nil {
		a.login.cancel()
	}
	a.login = loginState{gen: a.login.gen + 1}
	a.closeSongRecognition()
	a.closePrivateMessages()
	a.history, a.forward = nil, nil
	a.searched, a.batch = route{}, batchSelection{}
	a.shownTracks, a.playlistPlay = nil, nil
	a.more.social.out = false
	a.featured, a.charts = nil, nil
	a.playlistFilter, a.playlistPill = 0, ui.Rect{}
	a.homeAt = time.Time{}
	a.pageScroll, a.navScroll = ui.ScrollState{}, ui.ScrollState{}
	switch a.route.page {
	case pageSearch:
		a.route.ref = searchRef(id)
		a.route.kind = searchKindFor(id, a.route.kind)
		a.searched = a.route
	case pageLocal, pageDownloads, pageRecent:
	default:
		a.route = route{page: pageHome}
	}
	// Clear personal data immediately, even if the next account is offline.
	a.signedIn(nil)
	if a.win != nil && !isolatedProfile && a.hasAccount() {
		a.restoreSourceAccount()
	}
}

// A late response must not replace the next source, or a manual login.
func (a *app) restoreSourceAccount() {
	id, gen, login := a.activeSource(), a.accountGen, a.login.gen
	src, err := sources.Of(music.Ref{Source: id})
	if err != nil {
		return
	}
	go func() {
		var prof *music.Account
		if id == accountSource {
			prof = accountAtBoot()
		} else {
			ctx, cancel := sourceContext()
			defer cancel()
			prof, err = src.Account(ctx)
		}
		a.post(func() {
			if gen != a.accountGen || login != a.login.gen || id != a.activeSource() {
				return
			}
			if err == nil && prof != nil {
				a.signedIn(prof)
			}
		})
	}()
}

// browsePage checks the plugin's declared pages. A general browse export
// may serve unrelated pages and does not by itself promise recommendations.
type pageSource interface {
	Manifest() plugin.Manifest
	Browse(context.Context, string) (*plugin.Browse, error)
}

func browsePage(src music.Source, page string) pageSource {
	s, ok := src.(pageSource)
	if !ok || !src.Can("browse") {
		return nil
	}
	for _, nav := range s.Manifest().Navigation {
		if nav.Page == page {
			return s
		}
	}
	return nil
}

// The same homeReply feeds every source's calendar and grids. Fetch its
// independent sections together, keeping the others if one is unavailable.
func fetchPluginHome(src music.Source) homeReply {
	ctx, cancel := sourceContext()
	defer cancel()
	var r homeReply
	var wg sync.WaitGroup
	var homeErr, dailyErr, chartsErr error
	var d music.Discover
	if ext := src.Ext(); ext != nil {
		d = ext.Discover
	}
	if d != nil {
		wg.Go(func() { r.rec, _ = d.Recommended(ctx) })
	}
	if h, ok := src.(interface {
		Home(context.Context) (*plugin.Browse, error)
	}); d != nil || ok && src.Can("home") {
		wg.Go(func() {
			if d != nil {
				r.featured, homeErr = d.Featured(ctx, 30)
				if !errors.Is(homeErr, music.ErrUnsupported) || !ok || !src.Can("home") {
					return
				}
			}
			var home *plugin.Browse
			home, homeErr = h.Home(ctx)
			if homeErr == nil && home != nil {
				for _, section := range home.Sections {
					r.featured = append(r.featured, section.Playlists...)
				}
			}
		})
	}
	if s := browsePage(src, "daily"); d != nil || s != nil {
		wg.Go(func() {
			if d != nil {
				r.daily, dailyErr = d.Daily(ctx)
				if !errors.Is(dailyErr, music.ErrUnsupported) || s == nil {
					music.FromSource(src.Info().ID, r.daily)
					return
				}
			}
			var page *plugin.Browse
			page, dailyErr = s.Browse(ctx, "daily")
			if dailyErr == nil && page != nil && len(page.Sections) > 0 {
				r.daily = page.Sections[0].Tracks
				music.FromSource(src.Info().ID, r.daily)
			}
		})
	}
	if s := browsePage(src, "charts"); (d != nil || s != nil) && src.Can("playlist") {
		wg.Go(func() {
			if d != nil {
				r.charts, chartsErr = d.Charts(ctx)
				if !errors.Is(chartsErr, music.ErrUnsupported) || s == nil {
					return
				}
			}
			var page *plugin.Browse
			page, chartsErr = s.Browse(ctx, "charts")
			if chartsErr == nil && page != nil && len(page.Sections) > 0 {
				r.charts = page.Sections[0].Playlists
			}
		})
	}
	if src.Can("stations") && src.Can("stationNext") {
		wg.Go(func() {
			stations, err := src.Stations(ctx)
			if err == nil {
				r.stationModes = personalModes(stations)
			}
		})
	}
	wg.Wait()
	if len(r.featured)+len(r.rec)+len(r.daily)+len(r.charts)+len(r.stationModes) == 0 {
		r.err = errors.Join(homeErr, dailyErr, chartsErr)
	}
	return r
}
