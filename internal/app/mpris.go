package app

import (
	"fmt"
	"net/url"

	"github.com/egoist/mygo"

	"netease-music-mygo/internal/netease"
)

func mprisPlaylistID(id int64) string {
	return fmt.Sprintf("/org/cloudy/playlist/p%d", id)
}

func (a *app) mprisPlaylists() []mygo.NowPlayingPlaylist {
	seen := make(map[int64]bool, len(a.mine)+len(a.saved))
	playlists := make([]mygo.NowPlayingPlaylist, 0, len(a.mine)+len(a.saved))
	appendPlaylist := func(playlist netease.Playlist) {
		if playlist.ID <= 0 || playlist.Name == "" || playlist.Privacy == 10 || seen[playlist.ID] {
			return
		}
		seen[playlist.ID] = true
		playlists = append(playlists, mygo.NowPlayingPlaylist{
			ID:   mprisPlaylistID(playlist.ID),
			Name: playlist.Name,
			Icon: mprisPlaylistIcon(playlist.Cover()),
		})
	}
	for _, playlist := range a.orderedMine(a.mine) {
		appendPlaylist(playlist)
	}
	for _, playlist := range a.saved {
		appendPlaylist(playlist)
	}
	return playlists
}

func mprisPlaylistIcon(cover string) string {
	parsed, err := url.Parse(cover)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") {
		return ""
	}
	return parsed.String()
}

func (a *app) syncMPRISPlaylists() {
	if a.mprisActivePlaylist != 0 {
		playlist := a.playlists[a.mprisActivePlaylist]
		switch {
		case a.pl == nil, playlist == nil:
			a.mprisActivePlaylist = 0
		case a.pl.Choice() != a.mprisActiveChoice && mprisQueueMatches(a.pl.Queue(), playlist.Tracks):
			a.mprisActiveChoice = a.pl.Choice()
		case a.pl.Choice() != a.mprisActiveChoice:
			a.mprisActivePlaylist = 0
		}
	}
	if a.mprisPendingPlaylist != 0 && (a.pl == nil || a.pl.Choice() != a.mprisPendingChoice) {
		a.mprisPendingPlaylist = 0
	}
	playlists := a.mprisPlaylists()
	activePlaylistID := ""
	for _, playlist := range playlists {
		if playlist.ID == mprisPlaylistID(a.mprisActivePlaylist) {
			activePlaylistID = playlist.ID
			break
		}
	}
	if activePlaylistID == "" {
		a.mprisActivePlaylist = 0
	}
	mygo.NowPlaying.SetPlaylists(playlists, activePlaylistID)
}

func mprisQueueMatches(queue, playlist []netease.Track) bool {
	if len(queue) != len(playlist) {
		return false
	}
	for i := range queue {
		if !sameSong(&queue[i], &playlist[i]) {
			return false
		}
	}
	return true
}

func (a *app) activateMPRISPlaylist(id string) {
	for _, playlist := range a.mprisPlaylists() {
		if playlist.ID != id {
			continue
		}
		var playlistID int64
		if _, err := fmt.Sscanf(id, "/org/cloudy/playlist/p%d", &playlistID); err != nil {
			return
		}
		a.mprisPendingPlaylist = playlistID
		if a.pl != nil {
			a.mprisPendingChoice = a.pl.Choice()
		}
		a.open(route{page: pagePlaylist, id: playlistID})
		a.loadPlaylist(playlistID, true)
		a.syncMPRISPlaylists()
		return
	}
}
