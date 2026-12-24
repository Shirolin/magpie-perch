package main

import (
	"strings"
	"sync/atomic"

	s "github.com/egoist/mygo/style"
)

// Typography tokens: one family and one size ramp shared by the HUD, notch,
// taskbar, calendar and the plugin page (mirrored as --fs-* in page/style.css).
const (
	// defaultUIFontFamily is the mygo stack when Magpie's uiFont.family is
	// unset. Segoe UI Variable Text is Windows 11's optical-size UI face and
	// stays legible at the ramp's small sizes; Windows 10 falls back to Segoe
	// UI, and Chinese to Microsoft YaHei UI. A configured Magpie font is
	// prepended to this stack so missing families still fall back safely.
	defaultUIFontFamily = `"Segoe UI Variable Text", "Segoe UI", "Microsoft YaHei UI", sans-serif`

	// The taskbar canvas draws through GDI CreateFontW, which cannot drive
	// a variable font's weight axis: by default it keeps static Segoe UI and
	// picks semibold by face name.
	defaultTaskbarFontFace         = "Segoe UI"
	defaultTaskbarFontFaceSemibold = "Segoe UI Semibold"
)

type uiFonts struct {
	stack               string
	taskbarFace         string
	taskbarFaceSemibold string
}

// activeUIFonts is published by the preference loader; readers (mygo draw and
// the taskbar render thread) call the getters below without locking.
var activeUIFonts atomic.Pointer[uiFonts]

// setUIFontFamily applies Magpie's uiFont.family. An empty or unusable family
// restores the built-in stack and GDI faces.
func setUIFontFamily(family string) {
	family = strings.TrimSpace(family)
	if family == "" || strings.ContainsAny(family, "\",\n\r") {
		activeUIFonts.Store(&uiFonts{
			stack:               defaultUIFontFamily,
			taskbarFace:         defaultTaskbarFontFace,
			taskbarFaceSemibold: defaultTaskbarFontFaceSemibold,
		})
		return
	}
	activeUIFonts.Store(&uiFonts{
		stack:               `"` + family + `", ` + defaultUIFontFamily,
		taskbarFace:         family,
		taskbarFaceSemibold: family,
	})
}

func uiFontFamily() string {
	if f := activeUIFonts.Load(); f != nil {
		return f.stack
	}
	return defaultUIFontFamily
}

func taskbarFontFace() string {
	if f := activeUIFonts.Load(); f != nil {
		return f.taskbarFace
	}
	return defaultTaskbarFontFace
}

func taskbarFontFaceSemibold() string {
	if f := activeUIFonts.Load(); f != nil {
		return f.taskbarFaceSemibold
	}
	return defaultTaskbarFontFaceSemibold
}

// The size ramp, in DIPs. Surfaces pick the rungs that fit their density:
// the compact HUD reads from 2XS to LG, the settings page from LG to 3XL.
const (
	fontSize2XS = 8  // badges, glyph marks
	fontSizeXS  = 9  // meta lines, small labels
	fontSizeSM  = 10 // secondary rows, compact values
	fontSizeMD  = 11 // body rows, standard labels
	fontSizeLG  = 12 // card and section titles
	fontSizeXL  = 14 // headings, emphasis values
	fontSize2XL = 16 // display values, page headings
	fontSize3XL = 18 // the settings page title
)

// rgbToken is one semantic colour with a light and a dark RGB value.
// Every surface (glass HUD, calendar, edge notch, taskbar) resolves its
// palette through these tokens so the same reading keeps one colour.
type rgbToken struct{ light, dark [3]uint8 }

func (t rgbToken) rgb(dark bool) [3]uint8 {
	if dark {
		return t.dark
	}
	return t.light
}

func (t rgbToken) color() s.Color {
	return s.LightDark(
		s.RGB(t.light[0], t.light[1], t.light[2]),
		s.RGB(t.dark[0], t.dark[1], t.dark[2]),
	)
}

func (t rgbToken) tint(alphaLight, alphaDark float32) s.Color {
	l, d := t.light, t.dark
	return s.LightDark(
		s.RGBA(l[0], l[1], l[2], alphaLight),
		s.RGBA(d[0], d[1], d[2], alphaDark),
	)
}

var (
	// Quota status tones: calm jade / amber / red, shared by every surface.
	tokenOK   = rgbToken{[3]uint8{28, 140, 104}, [3]uint8{74, 196, 154}}
	tokenWarn = rgbToken{[3]uint8{178, 110, 20}, [3]uint8{230, 178, 82}}
	tokenCrit = rgbToken{[3]uint8{204, 58, 62}, [3]uint8{242, 108, 108}}
	tokenInfo = rgbToken{[3]uint8{36, 128, 184}, [3]uint8{98, 180, 228}}

	// Text hierarchy, solid so both mygo styles and the taskbar canvas use it.
	tokenInkPrimary   = rgbToken{[3]uint8{24, 28, 36}, [3]uint8{236, 240, 248}}
	tokenInkSecondary = rgbToken{[3]uint8{106, 111, 119}, [3]uint8{129, 137, 152}}
	tokenInkMuted     = rgbToken{[3]uint8{138, 142, 149}, [3]uint8{100, 107, 121}}

	// Hairline for card outlines, group boxes and calendar grid lines.
	tokenLine = rgbToken{[3]uint8{228, 231, 236}, [3]uint8{32, 34, 41}}
)
