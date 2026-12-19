package app

import (
	"bytes"
	"encoding/base64"
	"errors"
	"image/png"
	"strings"

	"rsc.io/qr"
)

const maxQRImageBytes = 128 << 10

var errQRImage = errors.New("invalid QR image")

// decodeQRImage converts a plugin's black-and-white PNG to the modules
// drawQR paints. Never interpret the text inside it. Bound both the input
// and the decoded dimensions before allocating an image.
func decodeQRImage(encoded string) (*qr.Code, error) {
	if len(encoded) > base64.StdEncoding.EncodedLen(maxQRImageBytes) || strings.ContainsAny(encoded, "\r\n") {
		return nil, errQRImage
	}
	data, err := base64.StdEncoding.Strict().DecodeString(encoded)
	if err != nil || len(data) > maxQRImageBytes {
		return nil, errQRImage
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width != cfg.Height || cfg.Width < 21 || cfg.Width > 768 {
		return nil, errQRImage
	}
	r := bytes.NewReader(data)
	img, err := png.Decode(r)
	if err != nil || r.Len() != 0 {
		return nil, errQRImage
	}

	// The three finder squares touch the four edges of the symbol. Drop
	// the surrounding white margin, which the dialog supplies itself.
	side := cfg.Width
	pixels := make([]bool, side*side)
	left, top, right, bottom := side, side, 0, 0
	for y := range side {
		for x := range side {
			r, g, b, a := img.At(x, y).RGBA()
			if a == 0 || min(r, g, b) >= 0xe0e0 {
				continue
			}
			if a != 0xffff || max(r, g, b) > 0x3030 {
				return nil, errQRImage
			}
			pixels[y*side+x] = true
			left, top = min(left, x), min(top, y)
			right, bottom = max(right, x+1), max(bottom, y+1)
		}
	}
	width := right - left
	if width != bottom-top {
		return nil, errQRImage
	}

	// Sample module centres, including when a site resized the PNG. Keep
	// at least two DIPs per module in the 184 DIP drawing area, so a large
	// PNG cannot make every frame paint hundreds of thousands of squares.
	for n := 21; n <= min(width, 89); n += 4 {
		centre := func(i int) int { return (2*i + 1) * width / (2 * n) }
		black := func(x, y int) bool { return pixels[(top+centre(y))*side+left+centre(x)] }
		if !qrGridMatches(n, black) {
			continue
		}
		stride := (n + 7) / 8
		code := &qr.Code{Size: n, Scale: 1, Stride: stride, Bitmap: make([]byte, n*stride)}
		for y := range n {
			for x := range n {
				if black(x, y) {
					code.Bitmap[y*stride+x/8] |= 0x80 >> (x % 8)
				}
			}
		}
		return code, nil
	}
	return nil, errQRImage
}

// Check the three 7x7 finder patterns, their white separators and the
// alternating timing marks. None of these carry the login payload.
func qrGridMatches(n int, black func(int, int) bool) bool {
	for y := range 8 {
		for x := range 8 {
			d := min(x, y, 6-x, 6-y)
			ink := d == 0 || d >= 2
			if black(x, y) != ink || black(n-1-x, y) != ink || black(x, n-1-y) != ink {
				return false
			}
		}
	}
	for i := 8; i < n-8; i++ {
		ink := i%2 == 0
		if black(6, i) != ink || black(i, 6) != ink {
			return false
		}
	}
	return true
}
