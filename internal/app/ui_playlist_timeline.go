package app

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/music"
)

const (
	playlistTimelineWidth   = 76
	playlistTimelineRight   = 14
	playlistTimelinePadding = playlistTimelineWidth + playlistTimelineRight + 8
	playlistMonthHeight     = 24
)

// playlistTimeline keeps the dates of the playlist's entries and the month
// boundaries of the songs currently shown. A search can move those boundaries.
type playlistTimeline struct {
	trackIDs []string
	addedAt  []int64
	dates    map[string]int64
	songs    []music.Track
	months   []playlistMonth
}

type playlistMonth struct {
	at          int // index of the first song shown from this month
	label, jump string
}

// readDates refreshes the dates when a source or local edit replaces the
// membership list. Song details can omit entries, so join by source ID.
func (t *playlistTimeline) readDates(trackIDs []string, addedAt []int64) bool {
	if len(t.trackIDs) == len(trackIDs) && (len(trackIDs) == 0 || &t.trackIDs[0] == &trackIDs[0]) &&
		len(t.addedAt) == len(addedAt) && (len(addedAt) == 0 || &t.addedAt[0] == &addedAt[0]) {
		return false
	}
	*t = playlistTimeline{trackIDs: trackIDs, addedAt: addedAt, dates: make(map[string]int64)}
	for i, id := range trackIDs {
		if i < len(addedAt) && addedAt[i] > 0 {
			t.dates[id] = addedAt[i]
		}
	}
	return true
}

func (v *plView) timelineMonths(tracks []music.Track) []playlistMonth {
	t := &v.timeline
	if len(t.dates) == 0 || len(tracks) < 2 || v.sort != 0 && v.sort != sortAdded {
		return nil
	}
	if len(t.songs) == len(tracks) && &t.songs[0] == &tracks[0] {
		return t.months
	}
	t.songs, t.months = tracks, nil
	previous, direction := 0, 0
	for i, tr := range tracks {
		ms := t.dates[tr.ID]
		if ms == 0 {
			continue
		}
		year, month, _ := time.UnixMilli(ms).Date()
		period := year*12 + int(month)
		if period == previous {
			continue
		}
		if previous != 0 {
			step := 1
			if period < previous {
				step = -1
			}
			if direction != 0 && direction != step {
				t.months = nil
				break // the playlist's own order can be changed by hand
			}
			direction = step
		}
		previous = period
		t.months = append(t.months, playlistMonth{
			at: i, label: fmt.Sprintf("%d.%02d", year, month),
			jump: fmt.Sprintf("跳到 %d 年 %d 月加入的歌曲", year, month),
		})
	}
	return t.months
}

// drawPlaylistTimeline places date labels in the scrollbar gutter. A date's
// position follows its place in the list, so a long month takes more room.
func (a *app) drawPlaylistTimeline(c *ui.Context, months []playlistMonth, leaving []*rowLeave, count int, top, bottom float32) {
	start := top + 6
	travel := bottom - start - playlistMonthHeight - 6
	position := func(m playlistMonth) float32 { return start + travel*float32(m.at)/float32(count-1) }
	lastY := position(months[len(months)-1])
	nextY := start
	p := a.pal
	for i, m := range months {
		y := position(m)
		switch {
		case i == 0:
			y = min(y, bottom-2*playlistMonthHeight-6)
		case i == len(months)-1:
			y = max(y, nextY)
		case y < nextY || y+playlistMonthHeight > lastY:
			continue
		}
		nextY = y + playlistMonthHeight
		button := ui.ButtonBase(c.Key(m.jump)).Absolute().Right(playlistTimelineRight).Top(y).
			Size(playlistTimelineWidth, playlistMonthHeight).PaddingX(4).Gap(6).AlignItems(ui.Center).
			Justify(ui.End).Radius(8).Cursor(ui.CursorPointer).Label(m.jump)
		if !a.nowPlaying {
			button.Tooltip(m.jump)
		}
		ink, background := p.muted, ui.Transparent
		if button.Hovered() || button.FocusVisible() {
			ink, background = p.text, p.hover
		}
		if a.motion != motionOff {
			background = button.AnimateColor("hover", background, motionHover)
		}
		button.Background(background).Children(func() {
			ui.Text(c, m.label).FontSize(11.5).FontFeatures("tnum").TextColor(ink).SingleLine()
			ui.Box(c).Size(8, 1).Shrink(0).Background(ink)
		})
		button.OnClick(func() {
			item := a.trackRow[m.at]
			row := item
			for _, ghost := range leaving {
				if ghost.at <= item {
					row++
				}
			}
			a.listLocate, a.listAim = -1, 0
			a.listScroll = ui.ScrollState{}
			a.trackList.ScrollTo(row, ui.Start)
		})
	}
}
