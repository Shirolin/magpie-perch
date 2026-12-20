//go:build windows

package main

import (
	"math"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

// --- software 2D canvas (premultiplied BGRA source for UpdateLayeredWindow) ---

type tbColor struct{ R, G, B uint8 }

type tbCanvas struct {
	w, h int
	px   []float32 // premultiplied r,g,b,a in 0..1
}

func newTbCanvas(w, h int) *tbCanvas {
	if w < 1 {
		w = 1
	}
	if h < 1 {
		h = 1
	}
	return &tbCanvas{w: w, h: h, px: make([]float32, w*h*4)}
}

func (c *tbCanvas) blend(x, y int, col tbColor, cov, alpha float32) {
	if x < 0 || y < 0 || x >= c.w || y >= c.h {
		return
	}
	a := cov * alpha
	if a <= 0 {
		return
	}
	if a > 1 {
		a = 1
	}
	i := (y*c.w + x) * 4
	inv := 1 - a
	c.px[i] = float32(col.R)/255*a + c.px[i]*inv
	c.px[i+1] = float32(col.G)/255*a + c.px[i+1]*inv
	c.px[i+2] = float32(col.B)/255*a + c.px[i+2]*inv
	c.px[i+3] = a + c.px[i+3]*inv
}

func (c *tbCanvas) writeTo(s *tbBitmapSurface) {
	if s == nil || s.w != c.w || s.h != c.h || s.bits == nil {
		return
	}
	out := s.pixels()
	toByte := func(v float32) uint32 {
		if v <= 0 {
			return 0
		}
		if v >= 1 {
			return 255
		}
		return uint32(v*255 + 0.5)
	}
	for i := 0; i < c.w*c.h; i++ {
		j := i * 4
		r, g, b, a := toByte(c.px[j]), toByte(c.px[j+1]), toByte(c.px[j+2]), toByte(c.px[j+3])
		if a == 0 {
			out[i] = 0
			continue
		}
		if r > a {
			r = a
		}
		if g > a {
			g = a
		}
		if b > a {
			b = a
		}
		out[i] = a<<24 | r<<16 | g<<8 | b
	}
}

func tbClampF01(v float32) float32 {
	if v <= 0 {
		return 0
	}
	if v >= 1 {
		return 1
	}
	return v
}

func (c *tbCanvas) fillCircle(cx, cy, r float64, col tbColor, alpha float32) {
	if r <= 0 {
		return
	}
	x0 := int(math.Floor(cx - r - 1))
	x1 := int(math.Ceil(cx + r + 1))
	y0 := int(math.Floor(cy - r - 1))
	y1 := int(math.Ceil(cy + r + 1))
	if x0 < 0 {
		x0 = 0
	}
	if y0 < 0 {
		y0 = 0
	}
	if x1 >= c.w {
		x1 = c.w - 1
	}
	if y1 >= c.h {
		y1 = c.h - 1
	}
	for y := y0; y <= y1; y++ {
		dy := float64(y) + 0.5 - cy
		for x := x0; x <= x1; x++ {
			dx := float64(x) + 0.5 - cx
			d := math.Hypot(dx, dy)
			cov := tbClampF01(float32(r - d + 0.5))
			if cov > 0 {
				c.blend(x, y, col, cov, alpha)
			}
		}
	}
}

func tbRoundRectSDF(px, py, x, y, w, h, radius float64) float64 {
	if radius > w/2 {
		radius = w / 2
	}
	if radius > h/2 {
		radius = h / 2
	}
	if radius < 0 {
		radius = 0
	}
	cx := x + w/2
	cy := y + h/2
	qx := math.Abs(px-cx) - (w/2 - radius)
	qy := math.Abs(py-cy) - (h/2 - radius)
	ox := math.Max(qx, 0)
	oy := math.Max(qy, 0)
	return math.Hypot(ox, oy) + math.Min(math.Max(qx, qy), 0) - radius
}

func (c *tbCanvas) fillRoundRect(x, y, w, h, radius float64, col tbColor, alpha float32) {
	if w <= 0 || h <= 0 {
		return
	}
	x0 := int(math.Floor(x - 1))
	x1 := int(math.Ceil(x + w + 1))
	y0 := int(math.Floor(y - 1))
	y1 := int(math.Ceil(y + h + 1))
	if x0 < 0 {
		x0 = 0
	}
	if y0 < 0 {
		y0 = 0
	}
	if x1 >= c.w {
		x1 = c.w - 1
	}
	if y1 >= c.h {
		y1 = c.h - 1
	}
	for py := y0; py <= y1; py++ {
		fy := float64(py) + 0.5
		for px := x0; px <= x1; px++ {
			fx := float64(px) + 0.5
			sdf := tbRoundRectSDF(fx, fy, x, y, w, h, radius)
			cov := tbClampF01(float32(0.5 - sdf))
			if cov > 0 {
				c.blend(px, py, col, cov, alpha)
			}
		}
	}
}

func (c *tbCanvas) strokeRoundRect(x, y, w, h, radius, width float64, col tbColor, alpha float32) {
	if w <= 0 || h <= 0 || width <= 0 {
		return
	}
	x0 := int(math.Floor(x - width - 1))
	x1 := int(math.Ceil(x + w + width + 1))
	y0 := int(math.Floor(y - width - 1))
	y1 := int(math.Ceil(y + h + width + 1))
	if x0 < 0 {
		x0 = 0
	}
	if y0 < 0 {
		y0 = 0
	}
	if x1 >= c.w {
		x1 = c.w - 1
	}
	if y1 >= c.h {
		y1 = c.h - 1
	}
	for py := y0; py <= y1; py++ {
		fy := float64(py) + 0.5
		for px := x0; px <= x1; px++ {
			fx := float64(px) + 0.5
			sdf := tbRoundRectSDF(fx, fy, x, y, w, h, radius)
			cov := tbClampF01(float32(width/2 - math.Abs(sdf) + 0.5))
			if cov > 0 {
				c.blend(px, py, col, cov, alpha)
			}
		}
	}
}

type tbArcSpan struct {
	Start float64 // turns from twelve o'clock, clockwise
	Sweep float64 // turns
}

// strokeArcs strokes one or more arcs of a circle (turns from 12 o'clock
// clockwise). Round caps are used for quota tracks; flat ends for dashed
// weekly ticks, matching codenotch's dashedArc.
func (c *tbCanvas) strokeArcs(cx, cy, radius, halfW float64, arcs []tbArcSpan, roundCaps bool, col tbColor, alpha float32) {
	if radius <= 0 || halfW <= 0 || len(arcs) == 0 {
		return
	}
	outer := radius + halfW + 1
	x0 := int(math.Floor(cx - outer))
	x1 := int(math.Ceil(cx + outer))
	y0 := int(math.Floor(cy - outer))
	y1 := int(math.Ceil(cy + outer))
	if x0 < 0 {
		x0 = 0
	}
	if y0 < 0 {
		y0 = 0
	}
	if x1 >= c.w {
		x1 = c.w - 1
	}
	if y1 >= c.h {
		y1 = c.h - 1
	}
	type capCircle struct{ x, y float64 }
	var caps []capCircle
	if roundCaps {
		for _, a := range arcs {
			if a.Sweep >= 0.999 {
				continue
			}
			for _, t := range []float64{a.Start, a.Start + a.Sweep} {
				ang := (t - 0.25) * 2 * math.Pi
				caps = append(caps, capCircle{cx + radius*math.Cos(ang), cy + radius*math.Sin(ang)})
			}
		}
	}
	full := len(arcs) == 1 && arcs[0].Sweep >= 0.999
	for y := y0; y <= y1; y++ {
		dy := float64(y) + 0.5 - cy
		for x := x0; x <= x1; x++ {
			dx := float64(x) + 0.5 - cx
			d := math.Hypot(dx, dy)
			radial := float32(halfW + 0.5 - math.Abs(d-radius))
			if radial <= 0 {
				continue
			}
			if radial > 1 {
				radial = 1
			}
			cov := float32(0)
			if full {
				cov = radial
			} else {
				ang := math.Atan2(dx, -dy) / (2 * math.Pi)
				if ang < 0 {
					ang += 1
				}
				for _, a := range arcs {
					if a.Sweep <= 0 {
						continue
					}
					if a.Sweep >= 0.999 {
						if radial > cov {
							cov = radial
						}
						continue
					}
					off := math.Mod(ang-a.Start+1, 1)
					if off > a.Sweep {
						continue
					}
					if roundCaps {
						if radial > cov {
							cov = radial
						}
					} else {
						dpx := math.Min(off, a.Sweep-off) * 2 * math.Pi * radius
						ac := tbClampF01(float32(dpx + 0.5))
						if v := radial * ac; v > cov {
							cov = v
						}
					}
				}
				for _, cp := range caps {
					cd := math.Hypot(float64(x)+0.5-cp.x, float64(y)+0.5-cp.y)
					cc := tbClampF01(float32(halfW + 0.5 - cd))
					if cc > cov {
						cov = cc
					}
				}
			}
			if cov > 0 {
				c.blend(x, y, col, cov, alpha)
			}
		}
	}
}

// --- GDI text mask engine (grayscale AA, composited into the software canvas) ---

type tbFontKey struct {
	size   int
	weight int
	face   string
}

type tbTextEngine struct {
	dc, hbmp, oldBmp uintptr
	bits             unsafe.Pointer
	w, h             int
	fonts            map[tbFontKey]uintptr
}

func newTbTextEngine() *tbTextEngine {
	return &tbTextEngine{fonts: map[tbFontKey]uintptr{}}
}

func (te *tbTextEngine) ensureMask(w, h int) bool {
	if w < 1 {
		w = 1
	}
	if h < 1 {
		h = 1
	}
	if te.dc != 0 && te.hbmp != 0 && te.w >= w && te.h >= h {
		return true
	}
	te.releaseMask()
	dc, _, _ := tbProcCreateCompatibleDC.Call(0)
	if dc == 0 {
		return false
	}
	bi := tbBitmapInfo{}
	bi.Header = tbBitmapInfoHeader{
		Size:        uint32(unsafe.Sizeof(tbBitmapInfoHeader{})),
		Width:       int32(w),
		Height:      -int32(h),
		Planes:      1,
		BitCount:    32,
		Compression: 0,
	}
	var bits unsafe.Pointer
	hbmp, _, _ := tbProcCreateDIBSection.Call(dc, uintptr(unsafe.Pointer(&bi)), 0, uintptr(unsafe.Pointer(&bits)), 0, 0)
	if hbmp == 0 || bits == nil {
		tbProcDeleteDC.Call(dc)
		return false
	}
	old, _, _ := tbProcSelectObject.Call(dc, hbmp)
	te.dc, te.hbmp, te.bits, te.oldBmp = dc, hbmp, bits, old
	te.w, te.h = w, h
	return true
}

func (te *tbTextEngine) releaseMask() {
	if te.dc != 0 {
		if te.oldBmp != 0 {
			tbProcSelectObject.Call(te.dc, te.oldBmp)
		}
		tbProcDeleteDC.Call(te.dc)
	}
	if te.hbmp != 0 {
		tbProcDeleteObject.Call(te.hbmp)
	}
	te.dc, te.hbmp, te.bits, te.oldBmp = 0, 0, nil, 0
	te.w, te.h = 0, 0
}

func (te *tbTextEngine) release() {
	te.releaseMask()
	for _, f := range te.fonts {
		tbProcDeleteObject.Call(f)
	}
	te.fonts = map[tbFontKey]uintptr{}
}

func (te *tbTextEngine) font(sizePx float64, weight int, face string) uintptr {
	px := int(math.Round(sizePx))
	if px < 1 {
		px = 1
	}
	if px > 400 {
		px = 400
	}
	key := tbFontKey{size: px, weight: weight, face: face}
	if f := te.fonts[key]; f != 0 {
		return f
	}
	facePtr, err := syscall.UTF16PtrFromString(face)
	if err != nil {
		return 0
	}
	// CreateFontW(h, w, escapement, orientation, weight, italic, underline,
	// strikeout, charset, outPrecision, clipPrecision, quality, pitch, face)
	f, _, _ := tbProcCreateFontW.Call(
		uintptr(int32(-px)), 0, 0, 0, uintptr(weight),
		0, 0, 0, 1, 0, 0, 4 /* ANTIALIASED_QUALITY */, 0,
		uintptr(unsafe.Pointer(facePtr)),
	)
	if f == 0 {
		return 0
	}
	if len(te.fonts) > 64 {
		// Font sizes are stable per panel; cap runaway growth from odd DPI churn.
		for k, old := range te.fonts {
			tbProcDeleteObject.Call(old)
			delete(te.fonts, k)
			if len(te.fonts) < 32 {
				break
			}
		}
	}
	te.fonts[key] = f
	return f
}

func (te *tbTextEngine) measure(text string, sizePx float64, weight int, face string) int {
	if text == "" || !te.ensureMask(1, 1) {
		return 0
	}
	u16, err := syscall.UTF16FromString(text)
	if err != nil || len(u16) <= 1 {
		return 0
	}
	u16 = u16[:len(u16)-1]
	f := te.font(sizePx, weight, face)
	if f == 0 {
		return 0
	}
	old, _, _ := tbProcSelectObject.Call(te.dc, f)
	tbProcSetBkMode.Call(te.dc, 1)
	var sz tbSize
	tbProcGetTextExtentPoint32W.Call(te.dc, uintptr(unsafe.Pointer(&u16[0])), uintptr(len(u16)), uintptr(unsafe.Pointer(&sz)))
	tbProcSelectObject.Call(te.dc, old)
	return int(sz.W)
}

// draw renders text (single line, vertically centred) and composites it onto c.
// align: 0 left, 1 center, 2 right. ellipsis enables end ellipsis.
func (te *tbTextEngine) draw(c *tbCanvas, text string, x, y, width, height int, sizePx float64, weight int, face string, align int, ellipsis bool, col tbColor, alpha float32) {
	text = strings.ReplaceAll(text, "\r", "")
	if text == "" || alpha <= 0 {
		return
	}
	if x < 0 {
		width += x
		x = 0
	}
	if y < 0 {
		height += y
		y = 0
	}
	if x >= c.w || y >= c.h {
		return
	}
	if x+width > c.w {
		width = c.w - x
	}
	if y+height > c.h {
		height = c.h - y
	}
	if width <= 0 || height <= 0 {
		return
	}
	if !te.ensureMask(width, height) {
		return
	}
	u16, err := syscall.UTF16FromString(text)
	if err != nil || len(u16) <= 1 {
		return
	}
	u16 = u16[:len(u16)-1]
	f := te.font(sizePx, weight, face)
	if f == 0 {
		return
	}
	// Clear the used mask region to white.
	bits := unsafe.Slice((*uint32)(te.bits), te.w*te.h)
	for row := 0; row < height; row++ {
		off := row * te.w
		for i := 0; i < width; i++ {
			bits[off+i] = 0x00FFFFFF
		}
	}
	tbProcSetBkMode.Call(te.dc, 1) // TRANSPARENT
	tbProcSetTextColor.Call(te.dc, 0)
	old, _, _ := tbProcSelectObject.Call(te.dc, f)
	rect := tbRect{Left: 0, Top: 0, Right: int32(width), Bottom: int32(height)}
	flags := uintptr(0x4 | 0x20 | 0x800 | align) // DT_VCENTER | DT_SINGLELINE | DT_NOPREFIX
	if ellipsis {
		flags |= 0x8000 // DT_END_ELLIPSIS
	}
	tbProcDrawTextW.Call(te.dc, uintptr(unsafe.Pointer(&u16[0])), ^uintptr(0), uintptr(unsafe.Pointer(&rect)), flags)
	tbProcSelectObject.Call(te.dc, old)

	for row := 0; row < height; row++ {
		off := row * te.w
		for i := 0; i < width; i++ {
			p := bits[off+i]
			r := (p >> 16) & 0xFF
			g := (p >> 8) & 0xFF
			b := p & 0xFF
			if r == 255 && g == 255 && b == 255 {
				continue
			}
			// White background minus glyph coverage gives alpha.
			lum := (r*299 + g*587 + b*114) / 1000
			if lum >= 254 {
				continue
			}
			cov := float32(255-lum) / 255
			c.blend(x+i, y+row, col, cov, alpha)
		}
	}
}

// --- taskbar strip and details card rendering ---

func tbPalette(dark bool) (ink, glyph, track, hole tbColor, trackA, holeA float32) {
	if dark {
		return tbColor{255, 255, 255}, tbColor{0xe8, 0xe8, 0xea}, tbColor{255, 255, 255}, tbColor{255, 255, 255}, 48.0 / 255.0, 42.0 / 255.0
	}
	return tbColor{0x1d, 0x1d, 0x1f}, tbColor{0x1d, 0x1d, 0x1f}, tbColor{0, 0, 0}, tbColor{255, 255, 255}, 0.16, 1.0
}

func tbUsageTone(used float64, snap taskbarSnapshot, dark bool) (tbColor, bool) {
	rgb := taskbarUsageColor(used, snap.Ramp, snap.Watch, snap.Crit, dark)
	return tbColor{rgb[0], rgb[1], rgb[2]}, true
}

func tbDashedSpans(radius, fraction, unit float64) []tbArcSpan {
	if radius <= 0 || fraction <= 0 || unit <= 0 || math.IsNaN(radius) || math.IsNaN(fraction) || math.IsNaN(unit) {
		return nil
	}
	if fraction > 1 {
		fraction = 1
	}
	circ := 2 * math.Pi * radius
	length := circ * fraction
	out := make([]tbArcSpan, 0, 16)
	for pos := 0.0; pos < length; pos += 6 * unit {
		dash := math.Min(4*unit, length-pos)
		if dash <= 0 {
			break
		}
		out = append(out, tbArcSpan{Start: pos / circ, Sweep: dash / circ})
	}
	return out
}

// renderTaskbarStrip draws the compact strip into a fresh canvas.
func renderTaskbarStrip(rt *taskbarRuntime, w, h int) *tbCanvas {
	c := newTbCanvas(w, h)
	snap := rt.snap
	if len(snap.Cells) == 0 || w <= 0 || h <= 0 {
		return c
	}
	weeklyRing := normalizeNotchWeeklyRing(snap.WeeklyRing)
	slots := taskbarLayout(snap.Cells, float64(w), float64(h), rt.dpi, snap.Scale, weeklyRing)
	if len(slots) == 0 {
		return c
	}
	dark := rt.dark
	ink, glyphCol, trackCol, holeCol, trackA, holeA := tbPalette(dark)
	for _, slot := range slots {
		if slot.Index < 0 || slot.Index >= len(snap.Cells) {
			continue
		}
		cell := snap.Cells[slot.Index]
		u := float64(slot.Unit)
		cx, cy := float64(slot.CenterX), float64(slot.CenterY)
		scale := 1.0
		if rt.pressed == slot.Index || (!rt.pulseUntil.IsZero() && timeNow().Before(rt.pulseUntil) && rt.pulseIdx == slot.Index) {
			scale = 0.93
		}
		// ring geometry scales about its centre when pressed.
		su := u * scale
		ringAlpha := float32(1)
		if cell.Stale {
			ringAlpha = 0.55
		}
		// Hole, track and weekly ring share the readable stack.
		c.fillCircle(cx, cy, 22*su, holeCol, holeA*ringAlpha)
		c.strokeArcs(cx, cy, 25*su, 2.5*su, []tbArcSpan{{Start: 0, Sweep: 1}}, true, trackCol, trackA*ringAlpha)
		if weeklyRing != "off" && cell.HasSecond {
			wr := 31.0 * su
			if weeklyRing == "inside" {
				wr = 16.0 * su
			}
			tone, _ := tbUsageTone(cell.SecondUsed, snap, dark)
			fraction := cell.SecondPct
			if math.IsNaN(fraction) || fraction < 0 {
				fraction = 0
			} else if fraction > 1 {
				fraction = 1
			}
			if snap.WeeklyDash {
				if spans := tbDashedSpans(wr, 1, su); len(spans) > 0 {
					c.strokeArcs(cx, cy, wr, 1.2*su, spans, false, trackCol, 0.7*ringAlpha)
				}
				if spans := tbDashedSpans(wr, fraction, su); len(spans) > 0 {
					c.strokeArcs(cx, cy, wr, 1.2*su, spans, false, tone, 0.85*ringAlpha)
				}
			} else {
				c.strokeArcs(cx, cy, wr, 1.2*su, []tbArcSpan{{Start: 0, Sweep: 1}}, true, trackCol, 0.7*ringAlpha)
				if fraction > 0 {
					c.strokeArcs(cx, cy, wr, 1.2*su, []tbArcSpan{{Start: 0, Sweep: fraction}}, true, tone, 0.85*ringAlpha)
				}
			}
		}
		if cell.HasReading {
			meter := cell.Pct
			if math.IsNaN(meter) || meter < 0 {
				meter = 0
			} else if meter > 1 {
				meter = 1
			}
			if meter > 0 {
				tone, _ := tbUsageTone(cell.Used, snap, dark)
				c.strokeArcs(cx, cy, 25*su, 2.5*su, []tbArcSpan{{Start: 0, Sweep: meter}}, true, tone, ringAlpha)
			}
		}
		// Provider fallback letter, dimmed when stale or used up.
		letter := taskbarGlyphLetter(cell.Provider)
		if cell.Glyph != "" && letter == "?" {
			letter = cell.Glyph
		}
		glyphAlpha := float32(1)
		if cell.Stale || cell.Exhausted {
			glyphAlpha = 0.55
		}
		fontPx := 20 * su
		if len([]rune(letter)) > 1 {
			fontPx = 15 * su
		}
		if rt.text != nil {
			half := 18 * su
			rt.text.draw(c,
				letter,
				int(math.Round(cx-half)), 0, int(math.Round(2*half)), h,
				fontPx, 700, "Segoe UI", 1, false, glyphCol, glyphAlpha)
		}
		// Percentage figure to the right of the ring.
		text := taskbarCellText(cell)
		if rt.text != nil && text != "" {
			tx := int(math.Round(float64(slot.TextX) - 1))
			tw := int(math.Ceil(float64(slot.X+slot.Width))) - tx + 2
			if tw < 1 {
				tw = 1
			}
			rt.text.draw(c, text, tx, 0, tw, h, float64(slot.Font), 400, "Segoe UI Semibold", 0, false, ink, 1)
		}
	}
	return c
}

func tbCardColors(dark bool) (bg, title, sub, muted, rule tbColor, trackA float32) {
	if dark {
		return tbColor{0x18, 0x18, 0x1a}, tbColor{0xf5, 0xf5, 0xf7}, tbColor{0xa1, 0xa1, 0xa6}, tbColor{0x86, 0x86, 0x8b}, tbColor{0x2c, 0x2c, 0x2e}, 0.15
	}
	return tbColor{0xff, 0xff, 0xff}, tbColor{0x1d, 0x1d, 0x1f}, tbColor{0x6b, 0x6b, 0x70}, tbColor{0x86, 0x86, 0x8b}, tbColor{0xe4, 0xe4, 0xe8}, 0.14
}

func tbCardBorder(snap taskbarSnapshot, dark bool) (tbColor, float32) {
	if r, g, b, ok := parseHexRGB(snap.BorderColor); ok {
		a := float32(snap.BorderAlpha)
		if a < 0.05 {
			a = 0.05
		}
		if a > 0.6 {
			a = 0.6
		}
		return tbColor{r, g, b}, a
	}
	if dark {
		return tbColor{0x3a, 0x3a, 0x3d}, 0.8
	}
	return tbColor{0xd2, 0xd2, 0xd7}, 0.9
}

// renderTaskbarCard draws the hovered cell's details card.
func renderTaskbarCard(rt *taskbarRuntime, w, h int) *tbCanvas {
	c := newTbCanvas(w, h)
	snap := rt.snap
	idx := rt.cardIdx
	if idx < 0 || idx >= len(snap.Cells) || w <= 0 || h <= 0 {
		return c
	}
	cell := snap.Cells[idx]
	dark := rt.dark
	cs := rt.dpi * snap.Scale
	if cs <= 0 {
		cs = 1
	}
	bg, titleCol, subCol, mutedCol, _, trackA := tbCardColors(dark)
	radius := 14 * cs
	c.fillRoundRect(0, 0, float64(w), float64(h), radius, bg, 1)
	if snap.BorderW > 0 {
		bcol, ba := tbCardBorder(snap, dark)
		c.strokeRoundRect(0.5, 0.5, float64(w)-1, float64(h)-1, radius, math.Max(1, snap.BorderW*cs), bcol, ba)
	}
	pad := 16 * cs
	innerW := float64(w) - 2*pad
	x := pad
	y := pad
	alignLeft := int(x)
	width := int(innerW)
	te := rt.text
	if te == nil {
		return c
	}
	drawLine := func(text string, size, weight float64, face string, col tbColor, alpha float32, align int) {
		lineH := int(math.Round(size * 1.35))
		if lineH < 10 {
			lineH = 10
		}
		if text != "" {
			te.draw(c, text, alignLeft, int(math.Round(y)), width, lineH, size, int(weight), face, align, true, col, alpha)
		}
		y += float64(lineH)
	}
	// Header.
	titleSize := 15 * cs
	drawLine(strings.TrimSpace(cell.Title), titleSize, 600, "Segoe UI Semibold", titleCol, 1, 0)
	if sub := strings.TrimSpace(cell.Subtitle); sub != "" {
		y += 1 * cs
		drawLine(sub, 12*cs, 400, "Segoe UI", subCol, 1, 0)
	}
	if st := strings.TrimSpace(cell.StaleText); st != "" {
		y += 2 * cs
		drawLine(st, 11.5*cs, 400, "Segoe UI", tbColor{0xff, 0xb0, 0x20}, 0.95, 0)
	}
	if errText := strings.TrimSpace(cell.ErrorText); errText != "" {
		y += 2 * cs
		drawLine(errText, 11.5*cs, 400, "Segoe UI", tbColor{0xff, 0x5f, 0x52}, 0.95, 0)
	}
	// Quota windows.
	rowGap := 11 * cs
	for _, row := range cell.Windows {
		if row.Label == "" && row.PctText == "" {
			continue
		}
		y += rowGap
		labelSize := 12 * cs
		pctSize := 12 * cs
		lineH := int(math.Round(17 * cs))
		label := strings.TrimSpace(row.Label)
		if label == "" {
			label = cell.Title
		}
		pct := strings.TrimSpace(row.PctText)
		if !row.HasBar && pct == "" {
			pct = strings.TrimSpace(row.ValueText)
		}
		pctW := te.measure(pct, pctSize, 600, "Segoe UI Semibold")
		pctW += 6
		if pctW > width/2 {
			pctW = width / 2
		}
		te.draw(c, label, int(math.Round(x)), int(math.Round(y)), width-pctW-6, lineH, labelSize, 400, "Segoe UI", 0, true, subCol, 1)
		if pct != "" {
			te.draw(c, pct, int(math.Round(x))+width-pctW, int(math.Round(y)), pctW, lineH, pctSize, 600, "Segoe UI Semibold", 2, true, titleCol, 1)
		}
		y += float64(lineH)
		if row.HasBar {
			y += 5 * cs
			barH := 5 * cs
			track := tbColor{255, 255, 255}
			if !dark {
				track = tbColor{0, 0, 0}
			}
			c.fillRoundRect(x, y, innerW, barH, barH/2, track, trackA)
			fill := row.Pct
			if math.IsNaN(fill) || fill < 0 {
				fill = 0
			} else if fill > 1 {
				fill = 1
			}
			if fill > 0 {
				tone, _ := tbUsageTone(row.Used, snap, dark)
				fw := innerW * fill
				if fw < barH {
					fw = barH
				}
				if fw > innerW {
					fw = innerW
				}
				c.fillRoundRect(x, y, fw, barH, barH/2, tone, 1)
			}
			y += barH + 5*cs
			line2 := strings.TrimSpace(row.UsedText)
			reset := strings.TrimSpace(row.ResetText)
			if line2 != "" || reset != "" {
				lh := int(math.Round(15 * cs))
				mw := 0
				if reset != "" {
					mw = te.measure(reset, 11*cs, 400, "Segoe UI") + 8
				}
				if line2 != "" {
					te.draw(c, line2, int(math.Round(x)), int(math.Round(y)), width-mw, lh, 11*cs, 400, "Segoe UI", 0, true, mutedCol, 1)
				}
				if reset != "" {
					te.draw(c, reset, int(math.Round(x))+width-mw, int(math.Round(y)), mw, lh, 11*cs, 400, "Segoe UI", 2, true, mutedCol, 1)
				}
				y += float64(lh)
			}
		}
	}
	for _, note := range cell.Notes {
		if strings.TrimSpace(note) == "" {
			continue
		}
		y += 5 * cs
		drawLine(note, 11*cs, 400, "Segoe UI", mutedCol, 1, 0)
	}
	return c
}

// taskbarCardSize computes the physical card dimensions for the hovered cell.
func taskbarCardSize(snap taskbarSnapshot, cell notchCell, dpi float64, te *tbTextEngine) (int, int) {
	cs := dpi * snap.Scale
	if cs <= 0 {
		cs = 1
	}
	w := int(math.Round(300 * cs))
	if w < 240 {
		w = 240
	}
	h := 2 * 16 * cs
	lineH := func(size float64) float64 {
		v := math.Round(size * 1.35)
		if v < 10 {
			v = 10
		}
		return v
	}
	h += lineH(15 * cs)
	if strings.TrimSpace(cell.Subtitle) != "" {
		h += 1*cs + lineH(12*cs)
	}
	if strings.TrimSpace(cell.StaleText) != "" {
		h += 2*cs + lineH(11.5*cs)
	}
	if strings.TrimSpace(cell.ErrorText) != "" {
		h += 2*cs + lineH(11.5*cs)
	}
	for _, row := range cell.Windows {
		if row.Label == "" && row.PctText == "" {
			continue
		}
		h += 11*cs + lineH(12*cs)
		if row.HasBar {
			h += 5*cs + 5*cs + 5*cs
			if strings.TrimSpace(row.UsedText) != "" || strings.TrimSpace(row.ResetText) != "" {
				h += lineH(11 * cs)
			}
		}
	}
	for _, note := range cell.Notes {
		if strings.TrimSpace(note) != "" {
			h += 5*cs + lineH(11*cs)
		}
	}
	return w, int(math.Ceil(h))
}

// timeNow is overridable in tests; production uses the wall clock.
var timeNow = func() time.Time { return time.Now() }
