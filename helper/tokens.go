package main

import s "github.com/egoist/mygo/style"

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
