package main

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"math"
)

// makeTrayIconPNG generates a crisp 32x32 monochrome template PNG (a minimalist bird-on-perch mark)
// so Windows dark/light taskbars tint it cleanly via IconIsTemplate: true.
func makeTrayIconPNG() []byte {
	const size = 32
	img := image.NewNRGBA(image.Rect(0, 0, size, size))

	set := func(x, y int, a uint8) {
		if x < 0 || x >= size || y < 0 || y >= size {
			return
		}
		cur := img.NRGBAAt(x, y)
		if a > cur.A {
			img.SetNRGBA(x, y, color.NRGBA{R: 0, G: 0, B: 0, A: a})
		}
	}

	// Draw horizontal perch bar near bottom (y = 22..25, x = 4..27) with rounded ends.
	for y := 22; y <= 25; y++ {
		for x := 4; x <= 27; x++ {
			set(x, y, 240)
		}
	}
	// Draw stylized ring/gauge arc above the perch representing quota perch.
	cx, cy := 16.0, 14.0
	for y := 2; y < 24; y++ {
		for x := 2; x < 30; x++ {
			dx := float64(x) + 0.5 - cx
			dy := float64(y) + 0.5 - cy
			dist := math.Hypot(dx, dy)
			// Outer ring r in [6.2, 9.2]
			if dist >= 6.0 && dist <= 9.5 {
				alpha := 1.0
				if dist < 6.8 {
					alpha = (dist - 6.0) / 0.8
				} else if dist > 8.7 {
					alpha = (9.5 - dist) / 0.8
				}
				if alpha > 0 {
					set(x, y, uint8(math.Min(255, alpha*255)))
				}
			}
			// Center dot r <= 2.5
			if dist <= 2.6 {
				set(x, y, 245)
			}
		}
	}

	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}
