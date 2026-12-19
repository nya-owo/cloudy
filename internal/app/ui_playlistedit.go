package app

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/music"
)

// The listener's own playlists: making them, renaming them, deleting them,
// and adding songs to them or taking songs out.

// These edit playlists with their source; tests replace them.
var (
	createPlaylist     = createAccountPlaylist
	renamePlaylist     = renameSourcePlaylist
	addToPlaylist      = addSourceTracks
	removeFromPlaylist = removeSourceTracks
	deletePlaylist     = deleteSourcePlaylist
	savePlaylist       = saveSourcePlaylist
)

// nameDialog asks for a playlist's name: a new one's, or one's new name.
type nameDialog struct {
	open   bool
	name   string
	rename music.Ref     // the playlist renamed, or none to make one
	add    *music.Track  // the song to add to the playlist made, if any
	addAll []music.Track // or the songs, as the queue's 全部加入歌单
	busy   bool          // the source is making the playlist
}

// deleteDialog asks whether to delete a playlist or remove songs from it.
type deleteDialog struct {
	open  bool
	id    music.Ref
	name  string
	songs []music.Ref
	gen   int
	busy  bool
}

// myID is the listener's ID at their account's source; "" signed out.
func (a *app) myID() string {
	if a.profile == nil {
		return ""
	}
	return strconv.FormatInt(a.uid(), 10)
}

// editable returns the listener's playlist ref if they may edit its songs
// and name, or nil: the liked songs' are their hearts'.
func (a *app) editable(ref music.Ref) *music.Playlist {
	made, _ := a.personalPlaylists()
	for i := range made {
		if pl := &made[i]; a.personalListRef(pl) == ref && !pl.Fixed {
			return pl
		}
	}
	return nil
}

// isSaved reports whether the listener saved playlist pl, at ref, as its
// page or the sidebar says.
func (a *app) isSaved(ref music.Ref, pl *music.Playlist) bool {
	_, saved := a.personalPlaylists()
	return ref.Source == a.activeSource() && (pl.Saved || slices.ContainsFunc(saved, func(s music.Playlist) bool { return a.personalListRef(&s) == ref }))
}

// savable reports whether the listener may save playlist pl, at ref:
// anyone's of their account's source but their own. Signed out, saving
// asks them to sign in.
func (a *app) savable(ref music.Ref, pl *music.Playlist) bool {
	if ref.Source != a.activeSource() || !a.libraryAction("savePlaylist") {
		return false
	}
	if ref.Source != accountSource {
		return !pl.Mine && !pl.Fixed && !a.isLikedPlaylist(ref) && a.editable(ref) == nil && !strings.HasPrefix(ref.ID, "chart:")
	}
	return a.profile == nil || pl.OwnerID != a.myID()
}

// toggleSaved saves playlist pl, at ref, for the listener, or unsaves it,
// at once in the app and then with its source, going back if the source
// refuses. Signed out, it asks the listener to sign in.
func (a *app) toggleSaved(ref music.Ref, pl music.Playlist) {
	if ref.Source != a.activeSource() || !a.libraryAction("savePlaylist") {
		return
	}
	if a.activeProfile() == nil {
		a.showMain()
		a.openLogin()
		return
	}
	if a.savingPl[ref] {
		return
	}
	if a.savingPl == nil {
		a.savingPl = map[music.Ref]bool{}
	}
	a.savingPl[ref] = true
	save := !a.isSaved(ref, &pl)
	at := a.setSaved(ref, pl, save, 0)
	gen := a.accountGen
	go func() {
		err := savePlaylist(ref, save)
		a.post(func() {
			if gen != a.accountGen || a.activeProfile() == nil {
				return
			}
			delete(a.savingPl, ref)
			switch {
			case err != nil:
				a.setSaved(ref, pl, !save, max(at, 0))
				a.toast = "操作失败，请稍后再试"
			case save:
				a.say("save-playlist", "已收藏")
			default:
				a.say("save-playlist", "已取消收藏")
			}
		})
	}()
}

// setSaved marks playlist pl, at ref, saved or not, on its page and in the
// sidebar, where a saved one goes at index at, and returns where it was
// there, or -1.
func (a *app) setSaved(ref music.Ref, pl music.Playlist, save bool, at int) int {
	if loaded := a.playlists[ref]; loaded != nil {
		// Counted in among those who saved it, or out.
		if a.isSaved(ref, loaded) != save {
			if save {
				loaded.SavedCount++
			} else if loaded.SavedCount > 0 {
				loaded.SavedCount--
			}
		}
		loaded.Saved = save
	}
	// A new slice, not shifting the one the sidebar may be listing.
	_, old := a.personalPlaylists()
	saved := slices.Clone(old)
	was := slices.IndexFunc(saved, func(s music.Playlist) bool { return a.personalListRef(&s) == ref })
	if was >= 0 {
		saved = slices.Delete(saved, was, was+1)
	}
	if save {
		pl.Saved = true
		pl.Tracks, pl.TrackIDs = nil, nil
		saved = slices.Insert(saved, min(at, len(saved)), pl)
	}
	if ref.Source == accountSource {
		a.saved = saved
	} else {
		a.librarySync.saved = saved
	}
	return was
}

// loadMine loads the playlists the listener uid made and saved.
func (a *app) loadMine(uid int64) {
	if a.activeSource() != accountSource {
		a.retryPersonalLists()
		return
	}
	fetch := fetchPersonalPlaylists
	go func() {
		made, saved, err := fetch(uid)
		a.post(func() {
			if err == nil && a.profile != nil && a.uid() == uid {
				a.mine, a.saved = made, saved
			}
		})
	}()
}

// playlistChanged forgets what was loaded of playlist ref, which its
// source changed: loaded anew if shown, and the sidebar's covers with it.
func (a *app) playlistChanged(ref music.Ref) {
	if ref.Source != a.activeSource() {
		return
	}
	delete(a.playlists, ref)
	if a.route.page == pagePlaylist && a.route.ref == ref {
		a.loadPlaylist(ref, false)
	}
	if a.activeProfile() != nil {
		a.loadMine(a.uid())
	}
}

// newPlaylist asks for the name of a playlist to make, then adds tr to it
// if set. Signed out, it asks the listener to sign in.
func (a *app) newPlaylist(tr *music.Track) {
	if tr != nil && !a.canAddToPlaylist(tr) {
		return
	}
	if a.activeProfile() == nil {
		a.showMain()
		a.openLogin()
		return
	}
	a.naming = nameDialog{open: true, add: tr}
}

// newPlaylistOf is newPlaylist for many songs: they are added to the
// playlist made.
func (a *app) newPlaylistOf(tracks []music.Track) {
	a.newPlaylist(nil)
	if a.naming.open {
		a.naming.addAll = tracks
	}
}

// startRename asks for a new name for the listener's playlist pl.
func (a *app) startRename(pl *music.Playlist) {
	if pl.Fixed || pl.Managed {
		return
	}
	a.naming = nameDialog{open: true, name: pl.Name, rename: a.personalListRef(pl)}
}

// submitName makes the playlist named, or renames one: at once in the app,
// as the source may refuse, when renaming.
func (a *app) submitName() {
	d := &a.naming
	name := strings.TrimSpace(d.name)
	if name == "" || d.busy {
		return
	}
	if !d.rename.IsZero() {
		ref := d.rename
		d.open = false
		pl := a.editable(ref)
		if pl == nil || pl.Managed || pl.Name == name || !a.libraryAction("renamePlaylist") {
			return
		}
		gen := a.accountGen
		old := pl.Name
		a.setPlaylistName(ref, name)
		go func() {
			err := renamePlaylist(ref, name)
			a.post(func() {
				if gen != a.accountGen {
					return
				}
				if err != nil {
					a.setPlaylistName(ref, old)
					a.toast = "重命名失败，请稍后再试"
				}
			})
		}()
		return
	}
	if !a.libraryAction("createPlaylist") {
		return
	}
	create := createPlaylist
	if id := a.activeSource(); id != accountSource {
		create = func(name string) (*music.Playlist, error) { return createAtSource(id, name) }
	}
	d.busy = true
	add, addAll := d.add, d.addAll
	gen := a.accountGen
	go func() {
		pl, err := create(name)
		a.post(func() { a.playlistCreated(gen, pl, err, add, addAll) })
	}()
}

// playlistCreated shows a playlist just made, and adds the songs it was made
// for, unless another login took the place of the one that made it.
func (a *app) playlistCreated(gen int, pl *music.Playlist, err error, add *music.Track, addAll []music.Track) {
	if gen != a.accountGen {
		return
	}
	a.naming.busy = false
	if err != nil {
		a.toast = "创建歌单失败，请稍后再试"
		return
	}
	a.naming.open = false
	// Under the liked songs, as NetEase lists the newest.
	at := 0
	made, _ := a.personalPlaylists()
	if len(made) > 0 && made[0].Fixed {
		at = 1
	}
	pl.Mine = true
	a.setPersonalMine(slices.Insert(made, at, *pl))
	pl.Tracks = nil
	ref := a.personalListRef(pl)
	a.playlists[ref] = pl
	a.open(route{page: pagePlaylist, ref: ref})
	if add != nil {
		a.addTo(ref, add)
	}
	if len(addAll) > 0 {
		a.addAllTo(ref, addAll)
	}
}

// confirmDelete asks whether to delete the listener's playlist pl.
func (a *app) confirmDelete(pl *music.Playlist) {
	if pl.Fixed || pl.Managed {
		return
	}
	a.deleting = deleteDialog{open: true, id: a.personalListRef(pl), name: pl.Name}
}

// deleteChosen deletes the playlist the dialog asked about: at once from
// the sidebar, leaving its page, and then with its source, which may
// refuse: it comes back then.
func (a *app) deleteChosen() {
	ref := a.deleting.id
	a.deleting.open = false
	if ref.Source != a.activeSource() || !a.libraryAction("deletePlaylist") {
		return
	}
	gen := a.accountGen
	made, _ := a.personalPlaylists()
	i := slices.IndexFunc(made, func(pl music.Playlist) bool { return a.personalListRef(&pl) == ref })
	if i < 0 || made[i].Fixed || made[i].Managed {
		return
	}
	pl := made[i]
	a.setPersonalMine(slices.Delete(slices.Clone(made), i, i+1))
	// Leave no way back to its page, and leave it for the page before.
	gone := func(r route) bool { return r.page == pagePlaylist && r.ref == ref }
	a.history = slices.DeleteFunc(a.history, gone)
	a.forward = slices.DeleteFunc(a.forward, gone)
	if gone(a.route) {
		r := route{page: pageHome}
		if n := len(a.history); n > 0 {
			r, a.history = a.history[n-1], a.history[:n-1]
		}
		a.show(r)
	}
	go func() {
		err := deletePlaylist(ref)
		a.post(func() {
			if gen != a.accountGen {
				return
			}
			if err != nil {
				current, _ := a.personalPlaylists()
				a.setPersonalMine(slices.Insert(current, min(i, len(current)), pl))
				a.toast = "删除失败，请稍后再试"
				return
			}
			delete(a.playlists, ref)
			a.toast = "已删除歌单"
		})
	}()
}

func (a *app) setPlaylistName(ref music.Ref, name string) {
	if pl := a.editable(ref); pl != nil {
		pl.Name = name
	}
	if pl := a.playlists[ref]; pl != nil {
		pl.Name = name
	}
}

// The queue can outlive a source switch. An episode's audio ID is not a song ID.
func (a *app) canAddToPlaylist(tr *music.Track) bool {
	return tr != nil && tr.ID != "" && !tr.IsEpisode() && tr.Source == a.activeSource() && a.libraryAction("addToPlaylist")
}

// addTo adds tr to the listener's playlist list; a toast says how it went.
func (a *app) addTo(list music.Ref, tr *music.Track) {
	if !a.canAddToPlaylist(tr) || a.activeProfile() == nil || a.editable(list) == nil {
		return
	}
	gen := a.accountGen
	song := tr.Ref()
	go func() {
		err := addToPlaylist(list, []music.Ref{song})
		a.post(func() {
			if gen != a.accountGen {
				return
			}
			switch {
			case errors.Is(err, music.ErrInPlaylist):
				a.toast = "歌曲已在歌单中"
			case err != nil:
				a.toast = "添加失败，请稍后再试"
			default:
				a.toast = "已添加到歌单"
				a.playlistChanged(list)
			}
		})
	}()
}

// addableSongs are those of tracks playlist list can hold, once each:
// songs of its source, not episodes or files of the computer.
func addableSongs(list music.Ref, tracks []music.Track) []music.Ref {
	var refs []music.Ref
	seen := map[music.Ref]bool{}
	for i := range tracks {
		t := &tracks[i]
		r := t.Ref()
		if t.Source == list.Source && t.ID != "" && !t.IsEpisode() && !seen[r] {
			seen[r] = true
			refs = append(refs, r)
		}
	}
	return refs
}

// addAllTo adds tracks to the listener's playlist list at once; a toast
// says how it went.
func (a *app) addAllTo(list music.Ref, tracks []music.Track) {
	if list.Source != a.activeSource() || a.activeProfile() == nil || !a.libraryAction("addToPlaylist") || a.editable(list) == nil {
		return
	}
	gen := a.accountGen
	refs := addableSongs(list, tracks)
	if len(refs) == 0 {
		a.toast = "没有可以加入歌单的歌曲"
		return
	}
	go func() {
		err := addToPlaylist(list, refs)
		a.post(func() {
			if gen != a.accountGen {
				return
			}
			switch {
			case errors.Is(err, music.ErrInPlaylist):
				a.toast = "这些歌曲已在歌单中"
			case err != nil:
				a.toast = "添加失败，请稍后再试"
			default:
				a.toast = fmt.Sprintf("已添加 %d 首到歌单", len(refs))
				a.playlistChanged(list)
			}
		})
	}()
}

// addAllMenu opens, under b, the listener's playlists tracks can all be
// added to, and 新建歌单; signed out, it asks the listener to sign in.
func (a *app) addAllMenu(b ui.Element, onDark bool, tracks []music.Track) {
	if a.activeProfile() == nil {
		a.toast = "登录后才能添加到歌单"
		a.openLogin()
		return
	}
	tracks = slices.Clone(tracks)
	var to []menuAction
	made, _ := a.personalPlaylists()
	for i := range made {
		if pl := &made[i]; !pl.Fixed {
			ref := a.personalListRef(pl)
			to = append(to, menuAction{label: pl.Name, icon: iconNote, pictured: true, cover: a.playlistCover(ref, pl), key: menuPlaylist(ref), do: func() { a.addAllTo(ref, tracks) }})
		}
	}
	groups := [][]menuAction{{{label: "新建歌单…", icon: iconPlus, do: func() { a.newPlaylistOf(tracks) }}}}
	if len(to) > 0 {
		groups = append(groups, to)
	}
	a.menuBelow(b, onDark, groups, nil)
}

// removeFrom takes tr out of the listener's playlist list, at once in the
// app and then with its source, which may refuse: the song comes back
// then.
func (a *app) removeFrom(list music.Ref, tr *music.Track) {
	if tr.Source != list.Source || list.Source != a.activeSource() {
		return
	}
	gen := a.accountGen
	song := tr.EntryKey().Ref
	pl := a.playlists[list]
	var before []music.Track
	if pl != nil {
		// A new list: the player may be playing the old one.
		before = pl.Tracks
		pl.Tracks = slices.DeleteFunc(slices.Clone(before), func(t music.Track) bool { return t.EntryKey().Ref == song && !t.IsEpisode() })
	}
	go func() {
		err := removeFromPlaylist(list, []music.Ref{song})
		a.post(func() {
			if gen != a.accountGen {
				return
			}
			if err != nil {
				if pl != nil && a.playlists[list] == pl {
					pl.Tracks = before
				}
				a.toast = "移除失败，请稍后再试"
				return
			}
			// The songs listed are right: only the sidebar's covers may
			// have changed.
			if a.activeProfile() != nil {
				a.loadMine(a.uid())
			}
		})
	}()
}

// postPlaylistRemoval hands the result back to the view; headless tests
// take the callback themselves.
var postPlaylistRemoval = (*app).post

// removeChosen removes all the songs named in the dialog in one request.
func (a *app) removeChosen() {
	d := &a.deleting
	list, songs, gen := d.id, d.songs, d.gen
	d.busy = true
	remove, post := removeFromPlaylist, postPlaylistRemoval
	go func() {
		err := remove(list, songs)
		post(a, func() {
			if gen != a.accountGen {
				return
			}
			d.busy = false
			if err != nil {
				a.toast = "移除失败，请稍后再试"
				return
			}
			d.open = false
			if pl := a.playlists[list]; pl != nil {
				removed := make(map[music.Ref]bool, len(songs))
				for _, song := range songs {
					removed[song] = true
				}
				// A new list: the player may be playing the old one.
				pl.Tracks = slices.DeleteFunc(slices.Clone(pl.Tracks), func(t music.Track) bool { return !t.IsEpisode() && removed[t.EntryKey().Ref] })
			}
			if a.batchActive(list) {
				a.cancelBatch()
			}
			a.say("playlist-remove", fmt.Sprintf("已从歌单移除 %d 首", len(songs)))
			a.loadMine(a.uid())
		})
	}()
}

// playlistActions are the actions of a song's menu that put it in the
// listener's playlists, or take it out of list, the one it is listed in,
// if set.
func (a *app) playlistActions(t *music.Track, list music.Ref) []menuAction {
	if a.activeProfile() == nil || !a.canAddToPlaylist(t) {
		return nil
	}
	// The list can move under the menu; the song it names cannot.
	song := *t
	tr := &song
	var to []menuAction
	made, _ := a.personalPlaylists()
	for i := range made {
		if pl := &made[i]; !pl.Fixed && a.personalListRef(pl) != list {
			ref := a.personalListRef(pl)
			to = append(to, menuAction{label: pl.Name, icon: iconNote, pictured: true, cover: a.playlistCover(ref, pl), key: menuPlaylist(ref), do: func() { a.addTo(ref, tr) }})
		}
	}
	sub := [][]menuAction{{{label: "新建歌单…", icon: iconPlus, do: func() { a.newPlaylist(tr) }}}}
	if len(to) > 0 {
		sub = append(sub, to)
	}
	acts := []menuAction{{label: "添加到歌单", icon: iconPlus, sub: sub}}
	if a.editable(list) != nil && a.libraryAction("removeFromPlaylist") {
		acts = append(acts, menuAction{label: "从歌单中移除", icon: iconTrash, do: func() { a.removeFrom(list, tr) }})
	}
	return acts
}

// playlistNameDialog asks for the name of a playlist to make, or a new
// name for one.
func (a *app) playlistNameDialog(c *ui.Context) {
	p := a.pal
	d := &a.naming
	a.dialog(c, "playlist-name", 0.35, &d.open, func(panel ui.Element) {
		a.dialogPane(panel, 26, false)
		panel.Width(400).TextColor(a.inkOn(false).text)
		title, action := "新建歌单", "创建"
		if !d.rename.IsZero() {
			title, action = "重命名歌单", "保存"
		}
		if d.busy {
			action = "正在创建…"
		}
		ink := a.inkOn(false)
		dialogHeader(c, ink, title, "", func() { d.open = false })
		ui.Column(c).Padding(0, 28).Children(func() {
			in := ui.TextInput(c.Key("name"), &d.name).Placeholder("歌单名称").Label("歌单名称").FontSize(14).AutoFocus()
			if in.Submitted() {
				a.submitName()
			}
		})
		dialogFooter(c, func() {
			if settingButton(c.Key("cancel"), ink, "取消", nil, false, false).Clicked() {
				d.open = false
			}
			if primaryButton(c.Key("ok"), action, nil, p, strings.TrimSpace(d.name) == "" || d.busy).Clicked() {
				a.submitName()
			}
		})
	})
}

// deletePlaylistDialog asks before a playlist or its songs are removed.
func (a *app) deletePlaylistDialog(c *ui.Context) {
	d := &a.deleting
	removing := len(d.songs) > 0
	if removing && d.gen != a.accountGen {
		d.open, d.busy = false, false
	}
	open := d.open
	a.dialog(c, "playlist-delete", 0.35, &open, func(panel ui.Element) {
		a.dialogPane(panel, 26, false)
		ink := a.inkOn(false)
		width := float32(400)
		title, body, label := "删除歌单", "确定删除歌单“"+d.name+"”吗？删除后无法恢复。", "删除"
		if removing {
			width = 420
			title, body, label = "从歌单移除", fmt.Sprintf("确定从歌单移除选中的 %d 首吗？", len(d.songs)), "确认移除"
		}
		if d.busy {
			label = "正在移除…"
		}
		panel.Width(width).TextColor(ink.text)
		dialogHeader(c, ink, title, body, func() {
			if !d.busy {
				d.open = false
			}
		})
		dialogFooter(c, func() {
			if settingButton(c.Key("cancel"), ink, "取消", nil, d.busy, false).Clicked() {
				d.open = false
			}
			if dangerButton(c.Key("ok"), label, iconTrash, !d.open || d.busy).Clicked() {
				if removing {
					a.removeChosen()
				} else {
					a.deleteChosen()
				}
			}
		})
	})
	if !open && !d.busy {
		d.open = false
	}
}

// playlistMenu is what can be done with a playlist of the listener's.
func (a *app) playlistMenu(pl *music.Playlist) [][]menuAction {
	if a.activeSource() != accountSource {
		var groups [][]menuAction
		var look []menuAction
		if !pl.Managed && !pl.Fixed && a.libraryAction("renamePlaylist") {
			look = append(look, menuAction{label: "重命名…", icon: iconRename, do: func() { a.startRename(pl) }})
		}
		look = append(look, a.ownCoverActions(ownPlaylistKey(a.personalListRef(pl)), "")...)
		if len(look) > 0 {
			groups = append(groups, look)
		}
		if pl.URL != "" && !pl.Private {
			groups = append(groups, []menuAction{a.shareAction(pl)})
		}
		if !pl.Managed && !pl.Fixed && a.libraryAction("deletePlaylist") {
			groups = append(groups, []menuAction{{label: "删除歌单…", icon: iconTrash, danger: true, do: func() { a.confirmDelete(pl) }}})
		}
		return groups
	}
	look := append([]menuAction{{label: "重命名…", icon: iconRename, do: func() { a.startRename(pl) }}},
		a.ownCoverActions(ownPlaylistKey(a.personalListRef(pl)), "")...)
	return [][]menuAction{
		look,
		{a.shareAction(pl)},
		{{label: "删除歌单…", icon: iconTrash, danger: true, do: func() { a.confirmDelete(pl) }}},
	}
}
