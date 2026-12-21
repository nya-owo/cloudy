package app

import (
	"bytes"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	"strings"
	"testing"

	"rsc.io/qr"
)

func syntheticQR(t *testing.T, size, scale int) *qr.Code {
	t.Helper()
	code, err := qr.Encode(strings.Repeat("x", size), qr.L)
	if err != nil {
		t.Fatal(err)
	}
	code.Scale = scale
	return code
}

func qrTestPNG(t *testing.T, img image.Image) []byte {
	t.Helper()
	var b bytes.Buffer
	if err := png.Encode(&b, img); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

// The dialog should paint the original modules once, even for a small
// 1-bit PNG with a quiet zone, or a symbol resized to a fractional pitch.
func TestDecodeQRImage(t *testing.T) {
	check := func(want *qr.Code, data []byte) {
		t.Helper()
		got, err := decodeQRImage(base64.StdEncoding.EncodeToString(data))
		if err != nil {
			t.Fatal(err)
		}
		if got.Size != want.Size {
			t.Fatalf("got %d modules, want %d", got.Size, want.Size)
		}
		for y := range got.Size {
			for x := range got.Size {
				if got.Black(x, y) != want.Black(x, y) {
					t.Fatalf("module (%d,%d) changed", x, y)
				}
			}
		}
	}
	for _, length := range []int{1, 40, 110, 700} {
		code := syntheticQR(t, length, 3)
		check(code, code.PNG())
	}
	code := syntheticQR(t, 40, 3)
	if code.Image().Bounds().Dx() != 111 {
		t.Fatal("expected 111px test input")
	}
	for _, side := range []int{code.Size, 137} {
		img := image.NewGray(image.Rect(0, 0, side, side))
		for y := range side {
			for x := range side {
				if !code.Black(x*code.Size/side, y*code.Size/side) {
					img.SetGray(x, y, color.Gray{Y: 255})
				}
			}
		}
		check(code, qrTestPNG(t, img))
	}
}

// Reject unrelated images, broken finder and timing marks, large symbols
// and oversized or malformed input without returning a partial bitmap.
func TestDecodeQRImageRejectsInvalid(t *testing.T) {
	encode := base64.StdEncoding.EncodeToString
	good := syntheticQR(t, 40, 3).PNG()
	badFinder := syntheticQR(t, 40, 3)
	badFinder.Bitmap[3*badFinder.Stride] ^= 0x10
	badTiming := syntheticQR(t, 40, 3)
	badTiming.Bitmap[6*badTiming.Stride+1] ^= 0x80
	for name, encoded := range map[string]string{
		"empty":               "",
		"base64":              "@",
		"prefix":              "data:image/png;base64," + encode(good),
		"newline":             encode(good) + "\n",
		"oversize":            encode(make([]byte, maxQRImageBytes+1)),
		"notPNG":              encode([]byte("GIF89a")),
		"truncated":           encode(good[:len(good)-1]),
		"trailing":            encode(append(good, 0)),
		"nonsquare":           encode(qrTestPNG(t, image.NewGray(image.Rect(0, 0, 111, 110)))),
		"oversizedDimensions": encode(qrTestPNG(t, image.NewGray(image.Rect(0, 0, 769, 769)))),
		"solid":               encode(qrTestPNG(t, image.NewGray(image.Rect(0, 0, 111, 111)))),
		"oversizedGrid":       encode(syntheticQR(t, 720, 2).PNG()),
		"finder":              encode(badFinder.PNG()),
		"timing":              encode(badTiming.PNG()),
	} {
		if got, err := decodeQRImage(encoded); err == nil || got != nil {
			t.Errorf("%s accepted", name)
		}
	}
}
