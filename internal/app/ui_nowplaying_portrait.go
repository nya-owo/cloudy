package app

import (
	"math"

	"github.com/egoist/mygo/ui"

	"netease-music-mygo/internal/netease"
)

// Tall, as a window on a screen turned on its side is, Now Playing puts the
// cover and the controls in a row over the lyrics, which take the width
// under them (#74). Beside the cover, the column, centered on the screen's
// height, left the lyrics a strip as narrow as the window less the cover,
// and started them level with the cover, a third of the way down: the room
// over them stayed empty.

const (
	// npPortraitEnter is how many times taller than wide the view must be
	// to go over to the tall layout, and npPortraitLeave how much it must
	// come back under to leave it: a window resized about the threshold
	// would go between the two at every step.
	npPortraitEnter = 1.2
	npPortraitLeave = 1.1
	npPortraitGap   = 40  // between the head and the lyrics under it
	npPortraitColW  = 520 // how wide the column by the cover goes
	// npPortraitFoot is kept under the lyrics, for their tools: some more
	// than beside the cover, where the tools have the column's foot too.
	npPortraitFoot = npRowFoot + 12
)

// npPortraitView reports whether Now Playing in a view w wide and h high is
// laid out tall.
func (a *app) npPortraitView(w, h float32) bool {
	k := float32(npPortraitEnter)
	if a.more.npPortrait {
		k = npPortraitLeave
	}
	a.more.npPortrait = h > w*k
	return a.more.npPortrait
}

// npPortraitCover is how large the cover is, laid out tall, in a view w
// wide and h high: under a third of the width, a quarter of the height.
func npPortraitCover(w, h float32) float32 {
	return max(npCardCover, min(w*0.3, h*0.24, npSideMax(w)))
}

// npPortrait lays Now Playing out tall: the cover and, beside it, what
// plays and the controls, then the pane chosen under them, the width of
// the view. Calm, the controls fold up beside the cover, which stays, as
// do the lyrics.
func (a *app) npPortrait(c *ui.Context, tr *netease.Track, art *artwork, accent ui.Color, w, h, calm float32) {
	padX := npSideX(w)
	// The comments, out, take their room from the lyrics' right, where the
	// window has it to spare; the head stays.
	padR := padX + a.npDrawer*npDrawerRoom(w)
	gap := max(40, npGapX(w)*0.75)
	cover := npPortraitCover(w, h)
	colW := max(npSideLeast, min(npPortraitColW, w-2*padX-cover-gap))
	a.more.npPaneW = w - padX - padR
	// As tall as the cover, or as what goes beside it awake if that is
	// taller: calming folds it up, and the lyrics under it would move.
	headH := max(cover, a.more.npHeadH)
	page := ui.Column(c.Key("np-portrait")).Grow(1).Padding(npTabsHeight+npTabsGap, 0, npPortraitFoot, 0)
	page.Children(func() {
		var col ui.Element
		ui.Row(c.Key("np-head")).Height(headH).Padding(0, padX, 0, padX).Gap(gap).AlignItems(ui.Center).Children(func() {
			a.npCover(c, tr, art, cover)
			col = ui.Column(c.Key("np-side")).Width(colW).Gap(0)
			col.Children(func() {
				ui.Column(c.Key("np-info")).Gap(4).Children(func() { a.npInfo(c, tr, 22) })
				// The heart and the comments at the left, the menu at the
				// right, as under a song in a list. Calm, they fold up.
				a.npFold(c, "np-actions", calm, func() {
					ui.Row(c.Key("np-actions")).Padding(6, 0, 10, 0).Margin(0, -6, 0, -6).Gap(14).AlignItems(ui.Center).Children(func() {
						a.npActions(c, tr, 20)
						ui.Spacer(c)
						a.songMenu(c.Key("more"), tr, 20, white.Alpha(0.7))
					})
				})
				a.npControls(c, tr, accent, calm)
			})
		})
		if b := col.LayoutBounds(); calm == 0 && b.H > 0 && math.Abs(float64(b.H-a.more.npHeadH)) > 0.5 {
			a.more.npHeadH = b.H
			c.AnimationFrame()
		}
		tools := lyricToolsNone
		pane := ui.Column(c.Key("pane")).Grow(1).Basis(0).MinWidth(0).MinHeight(0).Margin(npPortraitGap, padR, 0, padX)
		pane.Children(func() { tools = a.npPaneBody(c, tr, h) })
		// The lyrics' tools go under the lyrics, in the room the view
		// leaves at its foot.
		if tools != lyricToolsNone && calm < 0.5 {
			p, pg := pane.LayoutBounds(), page.LayoutBounds()
			if p.H == 0 {
				c.AnimationFrame() // not laid out yet: the next frame places them
				return
			}
			a.lyricTools(c, tr.ID, ui.Rect{X: p.X - pg.X, Y: p.Y + p.H - pg.Y + 8, W: p.W}, tools)
		}
	})
}
