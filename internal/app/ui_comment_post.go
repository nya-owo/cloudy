package app

import (
	"context"
	"fmt"
	"slices"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"

	"github.com/nya-owo/cloudy/internal/music"
)

// The listener comments on the song playing from Now Playing, or on an
// album, a playlist or a podcast from its page, as on
// NetEase's own apps, where the comment shows too; and deletes their own.

// These post a comment and delete one with the Threads of the thread's
// source; tests replace them.
var (
	addComment = func(source, thread, text string) (cm *music.Comment, err error) {
		if sourceExtensions(music.Ref{Source: source}).Threads == nil {
			err = sourceCall(music.Ref{Source: source, ID: thread}, func(ctx context.Context, src music.Source) (err error) {
				if !src.Can("postComment") {
					return music.ErrUnsupported
				}
				cm, err = src.PostComment(ctx, thread, text)
				return err
			})
			return cm, err
		}
		err = sourceThreads(source, func(ctx context.Context, th music.Threads) (err error) {
			cm, err = th.Post(ctx, thread, text)
			if err == nil && cm == nil {
				cm = &music.Comment{}
			}
			return err
		})
		return cm, err
	}
	deleteComment = func(source, thread, id string) error {
		return sourceThreads(source, func(ctx context.Context, th music.Threads) error { return th.Delete(ctx, thread, id) })
	}
)

// commentLimit is how long a comment NetEase takes, in characters.
const commentLimit = 140

// commentDraft is the comment being written, in the thread it is kept with.
type commentDraft struct {
	text    string
	box     ui.Handle
	sending bool
	// armed is the comment of the listener's a first click on 删除 asked
	// about, until when a second deletes it.
	armed     string
	armedTill time.Time
}

// Keep a missing song's drawer reachable so it can explain how to add its source.
func commentable(tr *music.Track) bool {
	return songThread(tr) != ""
}

func songThread(tr *music.Track) string {
	if tr.Source == "" {
		return ""
	}
	if !installedSource(tr.Source) || sourceExtensions(tr.Ref()).Threads != nil && (tr.Thread != "" || tr.Source == accountSource) {
		return tr.Thread
	}
	if sourceSupports(tr.Source, "comments") && !tr.IsEpisode() {
		return tr.ID
	}
	return ""
}

// commentComposer is the field to write a comment in, over the comments,
// with its button to send it. Signed out, it asks the listener to sign in.
func (a *app) commentComposer(c *ui.Context, cs *commentState) {
	if cs.readOnly || cs.source != a.activeSource() || !a.libraryAction("postComment") {
		return
	}
	ink := a.cmInk()
	d := &cs.draft
	n := utf8.RuneCountInString(d.text)
	over := n > commentLimit
	ui.Row(c.Key("compose")).Margin(4, 8, 6, 12).Padding(4, 4, 4, 16).Gap(8).Radius(999).AlignItems(ui.Center).
		Background(ink.Alpha(0.08)).Border(1, ink.Alpha(0.1)).Children(func() {
		if a.activeProfile() == nil {
			b := ui.ButtonBase(c.Key("compose-login")).Grow(1).Height(32).AlignItems(ui.Center).FocusRing(false).Label("登录后发表评论")
			b.Children(func() {
				ui.Text(c, "登录后发表评论，评论会同步到"+sourceName(cs.source)).FontSize(13).TextColor(ink.Alpha(0.5))
			})
			if b.Clicked() {
				a.openLogin()
			}
			return
		}
		in := ui.TextInputBase(c.Key("compose-input"), &d.text).Bind(&d.box).Grow(1).MinWidth(0).
			Placeholder("说点什么，评论会同步到" + sourceName(cs.source)).FontSize(13.5).TextColor(ink).Label("发表评论")
		if n > 0 {
			fg := ink.Alpha(0.4)
			if over {
				fg = a.pal.accent
			}
			ui.Text(c, fmt.Sprintf("%d/%d", n, commentLimit)).FontSize(11).FontFeatures("tnum").TextColor(fg)
		}
		ready := n > 0 && !over && !d.sending
		bg := ink.Alpha(0.1)
		if ready {
			bg = a.pal.accent
		}
		send := ui.ButtonBase(c.Key("compose-send")).Height(32).PaddingX(16).Radius(999).AlignItems(ui.Center).FocusRing(false).Label("发送")
		send.Background(send.AnimateColor("bg", bg, motionHover))
		send.Children(func() {
			label := "发送"
			if d.sending {
				label = "发送中…"
			}
			fg := ink.Alpha(0.55)
			if ready {
				fg = white // on the accent
			}
			ui.Text(c, label).FontSize(13).FontWeight(600).TextColor(fg)
		})
		if (send.Clicked() || in.Submitted()) && ready {
			a.sendComment(cs)
		}
	})
}

// sendComment posts the draft, and puts it first among the latest once
// its source took it.
func (a *app) sendComment(cs *commentState) {
	if cs.readOnly || cs.source != a.activeSource() || a.activeProfile() == nil || !a.libraryAction("postComment") {
		return
	}
	d := &cs.draft
	gen := a.accountGen
	source, thread, text := cs.source, cs.thread, d.text
	d.sending = true
	go func() {
		cm, err := addComment(source, thread, text)
		a.post(func() {
			if gen != a.accountGen || cs.source != source {
				return
			}
			if cs.thread == thread {
				d.sending = false
			}
			if err != nil {
				a.say("comment", commentFailure(err))
				return
			}
			if cs.thread == thread {
				d.text = ""
			}
			a.say("comment", "评论已发送，已同步到"+sourceName(cs.source))
			if cs.thread != thread {
				return
			}
			if cm == nil || cm.ID == "" || cm.Text == "" {
				// The source took it but said nothing of it: load them again.
				*cs = commentState{track: cs.track, source: source, thread: thread}
				a.loadComments(cs)
				return
			}
			if prof := a.activeProfile(); cm.AuthorID == "" && prof != nil {
				cm.AuthorID, cm.Author, cm.AvatarURL = prof.ID, prof.Name, prof.ImageURL
			}
			if cm.Time == 0 {
				cm.Time = time.Now().UnixMilli()
			}
			cs.latest = append([]music.Comment{*cm}, cs.latest...)
			cs.total++
			// It shows first of the latest, which come to it.
			cs.showNewest(true)
			cs.scrollNew.ScrollTo(0, 0, motionPage)
		})
	}()
}

// commentFailure says why a comment did not go, as far as its source said.
func commentFailure(err error) string {
	if r := refusal(err); r != "" {
		return "评论未发送：" + r
	}
	return "评论发送失败，请稍后再试"
}

func (a *app) canDeleteComment(cs *commentState, cm *music.Comment) bool {
	if cs.readOnly || cm == nil || cm.ID == "" || cm.AuthorID == "" || cs.source != a.activeSource() {
		return false
	}
	profile := a.activeProfile()
	return profile != nil && cm.AuthorID == profile.ID && a.libraryAction("deleteComment")
}

// commentDelete is the button on a comment of the listener's own that
// deletes it: a first click asks, a second within a few seconds deletes.
func (a *app) commentDelete(c *ui.Context, cs *commentState, cm *music.Comment) {
	ink := a.cmInk()
	if !a.canDeleteComment(cs, cm) {
		return
	}
	d := &cs.draft
	now := c.Now()
	armed := d.armed == cm.ID && now.Before(d.armedTill)
	if armed {
		c.After(d.armedTill.Sub(now))
	}
	label, fg := "删除", ink.Alpha(0.42)
	if armed {
		label, fg = "确认删除", a.pal.accent
	}
	b := ui.ButtonBase(c.Key("delete")).Padding(3, 6).Margin(-3, 0).Radius(999).FocusRing(false).Label(label + "评论")
	if b.Hovered() && !armed {
		fg = ink.Alpha(0.8)
	}
	b.Children(func() { ui.Text(c, label).FontSize(12).TextColor(fg) })
	if b.Clicked() {
		if armed {
			d.armed = ""
			a.removeComment(cs, cm.ID)
		} else {
			d.armed, d.armedTill = cm.ID, now.Add(4*time.Second)
		}
	}
}

// removeComment deletes the listener's comment id, from the list at once,
// back if its source refuses.
func (a *app) removeComment(cs *commentState, id string) {
	if !a.canDeleteComment(cs, cs.find(id)) {
		return
	}
	gen := a.accountGen
	source, thread := cs.source, cs.thread
	// One comment can appear in both tabs. Count it once and remember
	// its place in each tab to undo a refused deletion.
	match := func(cm music.Comment) bool { return cm.ID == id }
	take := func(list *[]music.Comment) func() {
		i := slices.IndexFunc(*list, match)
		if i < 0 {
			return func() {}
		}
		cm := (*list)[i]
		*list = append((*list)[:i:i], (*list)[i+1:]...)
		return func() {
			if !slices.ContainsFunc(*list, match) {
				*list = slices.Insert(*list, min(i, len(*list)), cm)
			}
		}
	}
	undoLatest, undoHot := take(&cs.latest), take(&cs.hot)
	counted := cs.total > 0
	if counted {
		cs.total--
	}
	go func() {
		err := deleteComment(source, thread, id)
		a.post(func() {
			if gen != a.accountGen || cs.source != source || cs.thread != thread {
				return
			}
			if err == nil {
				a.say("comment", "评论已删除")
				return
			}
			a.say("comment", "删除失败，请稍后再试")
			if counted && cs.find(id) == nil {
				cs.total++
			}
			undoLatest()
			undoHot()
		})
	}()
}

// commentCountButton is a speech bubble with how many comments the song
// has, by its heart in Now Playing: a click brings the comments out in
// their drawer, at the right, and another puts them away.
func (a *app) commentCountButton(c *ui.Context, tr *music.Track, size float32, color ui.Color) ui.Element {
	if !commentable(tr) {
		return ui.Box(c)
	}
	n := 0
	if cs := a.commentsFor(tr); cs.loaded && installedSource(tr.Source) {
		n = cs.total
	}
	wrap := ui.Box(c).Width(countSlot(size, true)).Height(size + 16).AlignItems(ui.Start)
	wrap.Children(func() {
		on := a.npCommentsOut()
		tint := color
		if on {
			tint = white
		}
		if commentIcon(c, size, tint, n > 0).Clicked() {
			if on {
				a.npComments = false
			} else {
				a.openNpComments()
			}
		}
		if n > 0 {
			notchCount(c.Key("comment-count"), commentBadge(n), size, tint)
		}
	})
	return wrap
}

// commentBadge is a count as NetEase's apps show one by a button: up to
// 999+, then in 万 (w), up to 100w+.
func commentBadge(n int) string {
	switch {
	case n < 1000:
		return fmt.Sprint(n)
	case n < 10000:
		return "999+"
	case n < 100000:
		return fmt.Sprintf("%dw+", n/10000)
	case n < 1000000:
		return "10w+"
	}
	return "100w+"
}

// barCommentButton is commentCountButton in the player bar, by the heart:
// a click brings the song's comments out over the page shown, as a row's
// button does, and again puts them away; on Now Playing, they come out in
// its own drawer.
// Without counted, the count is only in its tooltip.
func (a *app) barCommentButton(c *ui.Context, tr *music.Track, size float32, color ui.Color, counted bool) ui.Element {
	if !commentable(tr) {
		return ui.Box(c)
	}
	cs := a.commentsFor(tr)
	loaded := cs.loaded && installedSource(tr.Source)
	n := 0
	if loaded {
		n = cs.total
	}
	shown := n
	if !counted {
		shown = 0
	}
	wrap := ui.Box(c).Width(countSlot(size, counted)).Height(size + 16).AlignItems(ui.Start).Label("播放栏评论")
	wrap.Children(func() {
		if !a.nowPlaying && a.songCommentsOut(tr.Key()) {
			color = a.pal.text
		}
		button := commentIcon(c, size, color, shown > 0)
		if loaded {
			button.Tooltip(fmt.Sprintf("%d 条评论", n))
		}
		if button.Clicked() {
			if a.nowPlaying {
				a.openNpComments()
			} else {
				a.toggleSongComments(*tr)
			}
		}
		if shown > 0 {
			notchCount(c.Key("comment-count"), commentBadge(n), size, color)
		}
	})
	return wrap
}

// commentIcon is the speech bubble of the comments, a little smaller than
// the heart beside it, in a button as big as the heart's; notched, its
// upper right is open for the count.
func commentIcon(c *ui.Context, size float32, color ui.Color, notched bool) ui.Element {
	icon := iconComment
	if notched {
		icon = iconCommentNotch
	}
	return iconButton(c.Key("comments"), icon, size*0.9, color, "评论").Size(size+16, size+16)
}
