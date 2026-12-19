package app

import (
	"github.com/egoist/mygo/ui"
	"github.com/nya-owo/cloudy/internal/music"
)

func sourceName(id string) string {
	if src, err := sources.Of(music.Ref{Source: id}); err == nil && src.Info().Name != "" {
		return src.Info().Name
	}
	return music.SourceLabel(id)
}

func installedSource(id string) bool {
	_, err := sources.Of(music.Ref{Source: id})
	return err == nil
}

func (a *app) missingPage(r route) string {
	if a.plugins.installed == nil {
		return ""
	}
	ext := accountExtensions()
	var action string
	var ok bool
	switch r.page {
	case pageSearch:
		src, err := sources.Of(music.Ref{Source: r.searchSource()})
		action, ok = "搜索", err == nil && src.Can("search")
	case pageFM:
		action, ok = "收听私人 FM", a.sideAvailable("fm")
	case pageCharts:
		action, ok = "查看排行榜", a.sideAvailable("charts")
	case pageDaily:
		action, ok = "查看推荐", a.dailyAvailable()
	case pageHistoryDaily, pageStyle:
		action, ok = "查看推荐", a.personalDiscovery(r.page)
	case pageCloud:
		action, ok = "查看云盘", ext.Cloud != nil
	case pagePodcasts:
		action, ok = "收听播客", a.sideAvailable("podcasts")
	case pagePlaylist, pageArtist, pageAlbum, pageUser, pagePodcast:
		src, err := sources.Of(r.ref)
		if err != nil {
			return "此内容来自" + sourceName(r.ref.Source) + "，它的插件还没有安装"
		}
		switch r.page {
		case pagePlaylist:
			action, ok = "查看歌单", src.Can("playlist")
		case pageArtist:
			action, ok = "查看歌手", src.Can("artist")
		case pageAlbum:
			action, ok = "查看专辑", src.Can("album")
		case pagePodcast:
			action, ok = "收听播客", src.Can("show") || sourceExtensions(r.ref).Podcasts != nil
		case pageUser:
			action, ok = "查看主页", a.ownPage(r.ref) || sourceExtensions(r.ref).Social != nil
		}
	default:
		return ""
	}
	if ok {
		return ""
	}
	return "还没有可用音源，装一个插件才能" + action
}

func (a *app) addSourceButton(c *ui.Context) {
	if ui.Button(c, "添加音源").Clicked() {
		a.npComments, a.more.social.out = false, false
		a.open(route{page: pageHome})
	}
}

func accountSourceName() string {
	if !installedSource(accountSource) {
		return "音源"
	}
	return sourceName(accountSource)
}

// Public pages prefer the account source. Personal requests never fall back.
func publicSource(kind string) string {
	supports := func(s music.Source) bool {
		if kind == "search" {
			return s.Can("search")
		}
		e := s.Ext()
		return e != nil && (kind == "charts" && e.Discover != nil || kind == "podcasts" && e.Podcasts != nil)
	}
	if s, err := sources.Of(accountRef("")); err == nil && supports(s) {
		return accountSource
	}
	for _, s := range sources.All() {
		if supports(s) {
			return s.Info().ID
		}
	}
	return ""
}

func (a *app) dailyAvailable() bool {
	if a.activeSource() == accountSource {
		return accountExtensions().Discover != nil
	}
	src, err := sources.Of(music.Ref{Source: a.activeSource()})
	return err == nil && (src.Ext() != nil && src.Ext().Discover != nil || browsePage(src, "daily") != nil)
}

// Discover includes optional pages. Other sources export each page's
// entry points as well so the UI can check support without making a call.
func offersPersonalDiscovery(src music.Source, page pageKind) bool {
	if src == nil {
		return false
	}
	if ext := src.Ext(); ext == nil || ext.Discover == nil {
		return false
	}
	if src.Info().ID == accountSource {
		return true
	}
	switch page {
	case pageHistoryDaily:
		return src.Can("historyDates") && src.Can("historyDaily")
	case pageStyle:
		return src.Can("styleDaily") && src.Can("styles") && src.Can("saveStyleTags")
	}
	return false
}

func (a *app) personalDiscovery(page pageKind) bool {
	src, err := sources.Of(music.Ref{Source: a.activeSource()})
	return err == nil && offersPersonalDiscovery(src, page)
}

func (a *app) sideAvailable(id string) bool {
	if a.activeSource() != accountSource {
		switch id {
		case "home", "local", "downloads", "recent":
			return true
		case "fm":
			return len(a.stationModes) != 0
		case "podcasts":
			src, err := sources.Of(music.Ref{Source: a.activeSource()})
			return err == nil && src.Can("show") && (src.Can("shows") || browsePage(src, "podcasts") != nil)
		case "charts":
			src, err := sources.Of(music.Ref{Source: a.activeSource()})
			return err == nil && src.Can("playlist") && (src.Ext() != nil && src.Ext().Discover != nil || browsePage(src, "charts") != nil)
		case "albums":
			return a.otherProfile != nil && a.libraryAction("savedAlbums")
		case "mine", "saved":
			if a.otherProfile == nil {
				return false
			}
			src, err := sources.Of(music.Ref{Source: a.activeSource()})
			return err == nil && src.Can("playlists") && src.Can("playlist")
		default:
			return false
		}
	}
	switch id {
	case "home", "local", "downloads", "recent":
		return true
	case "charts", "podcasts":
		return publicSource(id) != ""
	case "fm": // plays signed out too, as in 1.x
		return accountExtensions().Radio != nil
	}
	if a.profile == nil {
		return false
	}
	src, err := sources.Of(accountRef(""))
	if err != nil {
		return false
	}
	switch id {
	case "cloud":
		return accountExtensions().Cloud != nil
	case "mine", "saved":
		return accountExtensions().Library != nil
	case "albums":
		return src.Can("savedAlbums")
	}
	return false
}
