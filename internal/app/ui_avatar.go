package app

import "github.com/egoist/mygo/ui"

var onlineGreen = ui.Hex("#38B764")

// avatarWithPresence shows an online dot over the avatar's lower right corner.
func (a *app) avatarWithPresence(c *ui.Context, url string, size float32, empty, ring ui.Color, online bool) {
	ui.Box(c).Size(size, size).Shrink(0).Children(func() {
		a.avatar(c, url, size, empty)
		if online {
			const ringWidth = 1.5
			dot := size*2/7 + 2*ringWidth
			ui.Box(c.Key("online")).Absolute().Right(-ringWidth).Bottom(-ringWidth).Size(dot, dot).Radius(999).
				Background(onlineGreen).Border(ringWidth, ring).PassThrough()
		}
	})
}
