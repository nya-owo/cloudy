package app

import "github.com/egoist/mygo/ui"

// grayText has the text in e drawn with grayscale coverage rather than
// ClearType's subpixels: light text on the dark of Now Playing and the
// mini window showed colored fringes and a white edge around its strokes
// on a 2K screen at 150% (#252), as GDI draws it too. Glyphs under a
// transform are drawn in grayscale, and a move of a ten-thousandth of a
// pixel is a transform that shows nothing else: the title of Now Playing
// had it already, to land from its flight without a snap (ui_nowplaying.go).
func grayText(e ui.Element) {
	e.Translate(-1e-4, 0)
}
