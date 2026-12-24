package main

import (
	"bytes"
	_ "embed"
	"image"
	"image/draw"
	"image/png"
	"sync"

	"github.com/egoist/mygo/ui"
)

//go:embed tray.png
var trayIconSource []byte

// page_icon.svg mirrors page/icon.svg (enforced by TestPerchMarkMatchesPageIcon)
// so the HUD can embed the same monochrome currentColor mark.
//
//go:embed page_icon.svg
var perchIconSVG []byte

var perchMarkSVG = sync.OnceValue(func() *ui.SVG {
	return ui.MustParseSVG(perchIconSVG)
})

var (
	trayIconOnce     sync.Once
	trayIconTemplate []byte
)

// makeTrayIconPNG returns the 32x32 monochrome template tray icon as a black
// PNG carrying the shape in its alpha channel. mygo shows it as-is on a light
// taskbar (black stands out) and whitens it on a dark one (alpha only), which
// matches IconIsTemplate: true; tray.png itself has a white foreground.
func makeTrayIconPNG() []byte {
	trayIconOnce.Do(func() {
		src, err := png.Decode(bytes.NewReader(trayIconSource))
		if err != nil {
			trayIconTemplate = trayIconSource
			return
		}
		b := src.Bounds()
		img := image.NewNRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
		draw.Draw(img, img.Bounds(), src, b.Min, draw.Src)
		for i := 3; i < len(img.Pix); i += 4 {
			img.Pix[i-3], img.Pix[i-2], img.Pix[i-1] = 0, 0, 0
		}
		var buf bytes.Buffer
		if err := png.Encode(&buf, img); err != nil {
			trayIconTemplate = trayIconSource
			return
		}
		trayIconTemplate = buf.Bytes()
	})
	return trayIconTemplate
}
