package app

import (
	"fmt"

	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/music"
)

// recentState is the songs played in Cloudy on this computer, as the
// 最近播放 page lists them: kept in history.json, as history.go does.
type recentState struct {
	played   []playedSong
	loaded   bool // whether history.json was read
	shown    []music.Track
	shownCur music.TrackKey
	tracks   []music.Track
	// sure is the 清空 button asked again, its next click clearing.
	sure   bool
	remote *sourceRecent
}

// A source's history belongs to the current login. It never enters the
// computer's history file or its clear action.
type sourceRecent struct {
	source  string
	tracks  []music.Track
	tab     int
	loading bool
	failed  bool
}

// Ask on opening the page, not when starting the app or switching sources.
func (a *app) loadSourceRecent() {
	id := a.activeSource()
	if id == accountSource || a.activeProfile() == nil {
		return
	}
	src, err := sources.Of(music.Ref{Source: id})
	if err != nil || !src.Can("recent") {
		return
	}
	r := &sourceRecent{source: id, loading: true}
	if old := a.recent.remote; old != nil && old.source == id {
		if old.loading {
			return
		}
		r.tab = old.tab
	}
	a.recent.remote = r
	go func() {
		ctx, cancel := sourceContext()
		defer cancel()
		tracks, err := src.Recent(ctx)
		a.post(func() { a.recentAnswered(r, tracks, err) })
	}()
}

func (a *app) recentAnswered(r *sourceRecent, tracks []music.Track, err error) {
	if a.recent.remote != r || a.activeSource() != r.source {
		return
	}
	r.loading, r.failed = false, err != nil
	if err == nil {
		music.FromSource(r.source, tracks)
		r.tracks = tracks
	}
}

// recentPage keeps the local list available even if the source is offline.
func (a *app) recentPage(c *ui.Context) {
	r := &a.recent
	remote := r.remote
	online := remote != nil && remote.tab == 0
	var tracks []music.Track
	if online {
		tracks = remote.tracks
	} else {
		tracks = a.recentSongs()
	}
	header := func(c *ui.Context) {
		p := a.pal
		sub := "在这台电脑上用 Cloudy 听过的歌曲"
		if online {
			sub = sourceName(remote.source)
			if len(tracks) > 0 {
				sub += fmt.Sprintf(" · %d 首", len(tracks))
			}
		} else if len(tracks) > 0 {
			sub = fmt.Sprintf("在这台电脑上用 Cloudy 听过的 %d 首", len(tracks))
		}
		if remote == nil {
			a.heading(c, "最近播放", sub)
		} else {
			ui.Row(c).AlignItems(ui.End).Children(func() {
				ui.Box(c).Grow(1).Children(func() { a.heading(c, "最近播放", sub) })
				ui.Box(c).Margin(0, 0, 22, 0).Children(func() {
					if a.segmented(c.Key("recent-source"), &remote.tab, sourceName(remote.source), "本机") {
						r.sure = false
						a.pageScroll, a.plView, a.batch = ui.ScrollState{}, plView{}, batchSelection{}
					}
				})
			})
		}
		if len(tracks) > 0 {
			ui.Row(c).Gap(10).Margin(0, 0, 18, 0).Children(func() {
				if pillButton(c.Key("play"), iconPlay, "播放全部", p.accent, p.onAccent).Clicked() {
					a.playList(tracks, false)
				}
				if pillButton(c.Key("shuffle"), iconShuffle, "随机播放", p.hover.Over(p.bg), p.text).Clicked() {
					a.playList(tracks, true)
				}
				if online || len(r.played) == 0 {
					return
				}
				label, color := "清空记录", p.text
				if r.sure {
					label, color = "再点一次清空", p.accent
				}
				clear := pillButton(c.Key("clear"), iconTrash, label, p.hover.Over(p.bg), color)
				if clear.Clicked() {
					if r.sure {
						a.clearHistory()
					}
					r.sure = !r.sure
				} else if r.sure && !clear.Hovered() {
					// Moved away from, it asks again from the start.
					r.sure = false
				}
			})
		}
	}
	if len(tracks) == 0 {
		a.shownTracks = nil
		if remote == nil {
			a.centered(c, "还没有播放记录：在 Cloudy 里听过的歌会出现在这里", nil)
		} else if online && remote.loading {
			a.trackSkeleton(c, a.pageShimmer(c), true, header)
		} else {
			a.scrollPage(c, func() {
				header(c)
				if online && remote.failed {
					a.empty(c, "播放记录加载失败")
					if ui.Button(c, "重试").AlignSelf(ui.Center).Clicked() {
						a.loadSourceRecent()
					}
				} else {
					a.empty(c, "还没有播放记录")
				}
			})
		}
		return
	}
	a.toolRows(c, tracks, true, header)
}
