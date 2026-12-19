package app

import (
	"context"
	"slices"
	"strconv"
	"time"

	"github.com/nya-owo/cloudy/internal/music"
)

const personalRefreshGap = 5 * time.Second

var (
	fetchPlaylist          = sourcePlaylist
	fetchLiked             = accountLikedIDs
	fetchPersonalPlaylists = accountPlaylists
)

// accountLikedIDs are all the songs uid likes, at the account's source.
func accountLikedIDs(uid int64) ([]music.Ref, error) {
	lib := accountExtensions().Library
	if lib == nil {
		return nil, music.ErrUnsupported
	}
	ctx, cancel := sourceContext()
	defer cancel()
	ids, err := lib.LikedIDs(ctx, strconv.FormatInt(uid, 10))
	if err != nil {
		return nil, err
	}
	out := make([]music.Ref, 0, len(ids))
	for _, id := range ids {
		if id != "" {
			out = append(out, music.Ref{Source: accountSource, ID: id})
		}
	}
	return out, nil
}

type librarySync struct {
	at     time.Time
	busy   bool
	pollAt time.Time

	// Keep provider-specific cards out of NetEase-only operations.
	made, saved []music.Playlist
	failed      bool
	cancel      context.CancelFunc
}

type libraryReply struct {
	liked              []music.Ref
	made, saved        []music.Playlist
	likesErr, listsErr error
}

// freshenPersonal checks changes made on another device without emptying
// any page. Focus and re-entry share a short throttle.
func (a *app) freshenPersonal() {
	a.freshenHome()
	a.refreshLibrary(time.Now())
	if a.route.page == pagePlaylist {
		a.loadPlaylist(a.route.ref, false)
	}
}

func (a *app) pollPersonal(now time.Time) {
	if now.Sub(a.librarySync.pollAt) < 30*time.Second {
		return
	}
	a.librarySync.pollAt = now
	a.freshenPersonal()
}

func (a *app) refreshLibrary(now time.Time) {
	if a.activeProfile() == nil || a.win == nil || a.librarySync.busy || len(a.likeEdits) != 0 || a.likeBatches != 0 || now.Sub(a.librarySync.at) < personalRefreshGap {
		return
	}
	if id := a.activeSource(); id != accountSource {
		src, err := sources.Of(music.Ref{Source: id})
		if err != nil || !src.Can("playlist") {
			return
		}
		lib := sourceExtensions(music.Ref{Source: id}).Library
		if lib == nil && !src.Can("playlists") {
			return
		}
		user := a.activeProfile().ID
		ctx, cancel := sourceContext()
		s := &a.librarySync
		s.busy, s.at, s.cancel = true, now, cancel
		gen, revision := a.accountGen, a.likeRevision
		go func() {
			defer cancel()
			lists, err := readPersonalLists(ctx, src, lib, user)
			a.post(func() { a.sourceListsAnswered(id, gen, lists, err) })
			var likes map[music.Ref]bool
			if err == nil && src.Can("like") {
				if lib != nil {
					likes = readLibraryLikes(ctx, lib, id, user)
				} else if src.Can("liked") {
					likes, _ = readSourceLikes(ctx, src)
				}
			}
			a.post(func() { a.sourceLikesAnswered(id, gen, revision, likes) })
		}()
		return
	}
	a.librarySync.busy, a.librarySync.at = true, now
	uid, gen, revision := a.uid(), a.accountGen, a.likeRevision
	go func() {
		var r libraryReply
		r.liked, r.likesErr = fetchLiked(uid)
		r.made, r.saved, r.listsErr = fetchPersonalPlaylists(uid)
		a.post(func() { a.libraryAnswered(gen, revision, r) })
	}()
}

// The library API separates created and saved playlists. Older sources
// instead mark the entries of a single list.
func readPersonalLists(ctx context.Context, src music.Source, lib music.Library, user string) ([]music.Playlist, error) {
	if lib == nil {
		return src.Playlists(ctx)
	}
	made, saved, err := lib.UserPlaylists(ctx, user)
	if err != nil {
		return nil, err
	}
	out := make([]music.Playlist, 0, len(made)+len(saved))
	for _, p := range made {
		p.Saved = false
		out = append(out, p)
	}
	for _, p := range saved {
		p.Saved, p.Mine = true, false
		out = append(out, p)
	}
	return out, nil
}

func readLibraryLikes(ctx context.Context, lib music.Library, source, user string) map[music.Ref]bool {
	ids, err := lib.LikedIDs(ctx, user)
	if err != nil {
		return nil
	}
	liked := make(map[music.Ref]bool, len(ids))
	for _, id := range ids {
		if id != "" {
			liked[music.Ref{Source: source, ID: id}] = true
		}
	}
	return liked
}

// personalPlaylists is shared by the sidebar and the listener's full page.
func (a *app) personalPlaylists() (made, saved []music.Playlist) {
	if a.activeSource() != accountSource {
		return a.librarySync.made, a.librarySync.saved
	}
	return a.mine, a.saved
}

func readSourceLikes(ctx context.Context, src music.Source) (map[music.Ref]bool, bool) {
	liked := map[music.Ref]bool{}
	id := src.Info().ID
	for offset := 0; ; {
		p, err := src.Liked(ctx, offset)
		if err != nil || p == nil {
			return nil, false
		}
		before := len(liked)
		for _, t := range p.Tracks {
			if t.ID != "" {
				liked[music.Ref{Source: id, ID: t.ID}] = true
			}
		}
		if !p.More {
			return liked, true
		}
		if len(liked) == before {
			return nil, false
		}
		offset += len(p.Tracks)
	}
}

func (a *app) setPersonalMine(made []music.Playlist) {
	if a.activeSource() == accountSource {
		a.mine = made
	} else {
		a.librarySync.made = made
	}
}

func (a *app) inPersonalLists(ref music.Ref) bool {
	if ref.Source != a.activeSource() {
		return false
	}
	made, saved := a.personalPlaylists()
	match := func(pl music.Playlist) bool { return pl.ID == ref.ID }
	return slices.ContainsFunc(made, match) || slices.ContainsFunc(saved, match)
}

func (a *app) retryPersonalLists() {
	a.librarySync.at = time.Time{}
	a.refreshLibrary(time.Now())
}

func (a *app) sourceListsAnswered(id string, gen int, lists []music.Playlist, err error) {
	if gen != a.accountGen || id != a.activeSource() || a.otherProfile == nil {
		return
	}
	s := &a.librarySync
	s.failed = err != nil
	if err != nil {
		return // keep the last good lists on a transient failure
	}
	seen := make(map[string]bool, len(lists))
	s.made, s.saved = nil, nil
	for _, pl := range lists {
		if pl.ID == "" || seen[pl.ID] {
			continue
		}
		seen[pl.ID] = true
		if pl.Saved && !pl.Mine {
			s.saved = append(s.saved, pl)
		} else {
			s.made = append(s.made, pl)
		}
	}
	slices.SortStableFunc(s.made, func(x, y music.Playlist) int {
		if x.Fixed == y.Fixed {
			return 0
		}
		if x.Fixed {
			return -1
		}
		return 1
	})
}

// The sidebar can render first. Keep the request cancellable and prevent
// overlapping refreshes until the last page of liked tracks has arrived.
func (a *app) sourceLikesAnswered(id string, gen, revision int, likes map[music.Ref]bool) {
	if gen != a.accountGen || id != a.activeSource() || a.otherProfile == nil {
		return
	}
	a.librarySync.busy, a.librarySync.cancel = false, nil
	if likes != nil && revision == a.likeRevision && len(a.likeEdits) == 0 && a.likeBatches == 0 {
		a.liked = likes
	}
}

func (a *app) libraryAnswered(gen, revision int, r libraryReply) {
	if gen != a.accountGen || a.profile == nil {
		return
	}
	a.librarySync.busy = false
	// A heart changed after this request started. Keep that newer state,
	// including its playlist edits, until the next quiet refresh.
	if revision != a.likeRevision || len(a.likeEdits) != 0 || a.likeBatches != 0 {
		return
	}
	if r.likesErr == nil {
		a.liked = make(map[music.Ref]bool, len(r.liked))
		for _, id := range r.liked {
			a.liked[id] = true
		}
		a.heartsGone(a.liked, time.Now())
	}
	if r.listsErr == nil {
		a.mine, a.saved = r.made, r.saved
	}
}

func (a *app) isLikedPlaylist(id music.Ref) bool {
	if id.Source != a.activeSource() {
		return false
	}
	if pl := a.playlists[id]; pl != nil && pl.Fixed {
		return true
	}
	made, _ := a.personalPlaylists()
	for i := range made {
		if pl := &made[i]; a.personalListRef(pl) == id && pl.Fixed {
			return true
		}
	}
	return false
}
