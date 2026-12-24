package main

import (
	"bytes"
	"image"
	"image/png"
	"testing"
)

// TestTrayIconTemplateBlackAlpha guards the template contract mygo relies on:
// light taskbars show the PNG as-is, dark ones whiten its alpha only.
func TestTrayIconTemplateBlackAlpha(t *testing.T) {
	src, err := png.Decode(bytes.NewReader(trayIconSource))
	if err != nil {
		t.Fatalf("decode tray.png: %v", err)
	}
	got, err := png.Decode(bytes.NewReader(makeTrayIconPNG()))
	if err != nil {
		t.Fatalf("decode makeTrayIconPNG: %v", err)
	}
	if got.Bounds() != image.Rect(0, 0, 32, 32) {
		t.Fatalf("bounds = %v, want 32x32", got.Bounds())
	}
	opaque := 0
	for y := range 32 {
		for x := range 32 {
			r, g, b, a := got.At(x, y).RGBA()
			if r != 0 || g != 0 || b != 0 {
				t.Fatalf("pixel (%d,%d) rgb = (%d,%d,%d), want black", x, y, r>>8, g>>8, b>>8)
			}
			_, _, _, wantA := src.At(x, y).RGBA()
			if a != wantA {
				t.Fatalf("pixel (%d,%d) alpha = %d, want %d", x, y, a>>8, wantA>>8)
			}
			if a != 0 {
				opaque++
			}
		}
	}
	if opaque == 0 {
		t.Fatal("tray icon has no visible pixels")
	}
}
