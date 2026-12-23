//go:build windows

package main

import (
	"image"
	"image/color"
	"math"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

// --- software 2D canvas (premultiplied BGRA source for UpdateLayeredWindow) ---

type tbColor struct{ R, G, B uint8 }

type tbCanvas struct {
	w, h       int
	px         []float32 // premultiplied r,g,b,a in 0..1
	clip       tbRect    // pixel bounds; zero value is replaced by the full canvas
	dirty      tbRect    // pixels touched since the last writeTo (union with old area)
	dirtyValid bool
	flushed    tbRect // dirty rect written to the surface on the previous frame
	flushedOn  bool
}

func newTbCanvas(w, h int) *tbCanvas {
	if w < 1 {
		w = 1
	}
	if h < 1 {
		h = 1
	}
	full := tbRect{0, 0, int32(w), int32(h)}
	return &tbCanvas{w: w, h: h, px: make([]float32, w*h*4), clip: full, dirty: full, dirtyValid: true}
}

// reset reuses the canvas buffer for another frame. The previous frame's dirty
// pixels are cleared and kept in the dirty rect so the next writeTo also clears
// them in the layered surface; untouched static pixels stay on screen.
func (c *tbCanvas) reset(w, h int) {
	if w < 1 {
		w = 1
	}
	if h < 1 {
		h = 1
	}
	full := tbRect{0, 0, int32(w), int32(h)}
	if c.w != w || c.h != h {
		n := w * h * 4
		if cap(c.px) >= n {
			c.px = c.px[:n]
		} else {
			c.px = make([]float32, n)
		}
		c.w, c.h = w, h
		clear(c.px)
		c.dirty, c.dirtyValid, c.flushedOn = full, true, false
		c.clip = full
		return
	}
	clear(c.px)
	if c.flushedOn {
		// Carry the previous surface area so pixels that are not redrawn this
		// frame get cleared there too.
		c.dirty, c.dirtyValid = c.flushed, true
	} else {
		c.dirty, c.dirtyValid = full, true
	}
	c.flushedOn = false
	c.clip = full
}

// setClip restricts subsequent draws to the given pixel rectangle.
func (c *tbCanvas) setClip(x0, y0, x1, y1 int) {
	if x0 < 0 {
		x0 = 0
	}
	if y0 < 0 {
		y0 = 0
	}
	if x1 > c.w {
		x1 = c.w
	}
	if y1 > c.h {
		y1 = c.h
	}
	if x1 < x0 {
		x1 = x0
	}
	if y1 < y0 {
		y1 = y0
	}
	c.clip = tbRect{int32(x0), int32(y0), int32(x1), int32(y1)}
}

func (c *tbCanvas) blend(x, y int, col tbColor, cov, alpha float32) {
	if x < 0 || y < 0 || x >= c.w || y >= c.h {
		return
	}
	if c.clip != (tbRect{}) && (x < int(c.clip.Left) || y < int(c.clip.Top) || x >= int(c.clip.Right) || y >= int(c.clip.Bottom)) {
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
	if !c.dirtyValid {
		c.dirty = tbRect{int32(x), int32(y), int32(x + 1), int32(y + 1)}
		c.dirtyValid = true
	} else {
		if int32(x) < c.dirty.Left {
			c.dirty.Left = int32(x)
		}
		if int32(y) < c.dirty.Top {
			c.dirty.Top = int32(y)
		}
		if int32(x+1) > c.dirty.Right {
			c.dirty.Right = int32(x + 1)
		}
		if int32(y+1) > c.dirty.Bottom {
			c.dirty.Bottom = int32(y + 1)
		}
	}
}

func (c *tbCanvas) writeTo(s *tbBitmapSurface) {
	if s == nil || s.w != c.w || s.h != c.h || s.bits == nil {
		return
	}
	if !c.dirtyValid {
		c.flushedOn = false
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
	x0, y0 := int(c.dirty.Left), int(c.dirty.Top)
	x1, y1 := int(c.dirty.Right), int(c.dirty.Bottom)
	if x0 < 0 {
		x0 = 0
	}
	if y0 < 0 {
		y0 = 0
	}
	if x1 > c.w {
		x1 = c.w
	}
	if y1 > c.h {
		y1 = c.h
	}
	for y := y0; y < y1; y++ {
		row := y * c.w
		for x := x0; x < x1; x++ {
			i := row + x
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
	c.flushed = c.dirty
	c.flushedOn = true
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

// wrap breaks text into lines no wider than maxW, preferring spaces and
// falling back to per-rune breaks (matching CSS overflow-wrap:anywhere).
func (te *tbTextEngine) wrap(text string, maxW int, sizePx float64, weight int, face string) []string {
	text = strings.ReplaceAll(text, "\r", "")
	if text == "" {
		return nil
	}
	if maxW < 1 {
		maxW = 1
	}
	var out []string
	for _, para := range strings.Split(text, "\n") {
		runes := []rune(para)
		if len(runes) == 0 || strings.TrimSpace(para) == "" {
			out = append(out, "")
			continue
		}
		start := 0
		for start < len(runes) {
			for start < len(runes) && (runes[start] == ' ' || runes[start] == '\t') {
				start++
			}
			if start >= len(runes) {
				break
			}
			if te.measure(string(runes[start:]), sizePx, weight, face) <= maxW {
				out = append(out, strings.TrimRight(string(runes[start:]), " \t"))
				break
			}
			lo, hi := start+1, len(runes)
			for lo < hi {
				mid := (lo + hi + 1) / 2
				if te.measure(string(runes[start:mid]), sizePx, weight, face) <= maxW {
					lo = mid
				} else {
					hi = mid - 1
				}
			}
			cut := lo
			if cut <= start {
				cut = start + 1
			}
			if cut < len(runes) && (runes[cut] == ' ' || runes[cut] == '\t') {
				out = append(out, strings.TrimRight(string(runes[start:cut]), " \t"))
				start = cut + 1
				continue
			}
			space := -1
			for i := cut - 1; i > start; i-- {
				if runes[i] == ' ' || runes[i] == '\t' {
					space = i
					break
				}
			}
			if space > start {
				out = append(out, strings.TrimRight(string(runes[start:space]), " \t"))
				start = space + 1
			} else {
				out = append(out, string(runes[start:cut]))
				start = cut
			}
		}
	}
	return out
}

func tbWrapLines(text string, maxW float64, sizePx float64, weight int, face string, te *tbTextEngine) []string {
	text = strings.TrimSpace(text)
	if text == "" {
		return nil
	}
	if te == nil {
		return []string{text}
	}
	w := int(math.Floor(maxW))
	if w < 1 {
		w = 1
	}
	return te.wrap(text, w, sizePx, weight, face)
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

func tbColorOf(t rgbToken, dark bool) tbColor {
	rgb := t.rgb(dark)
	return tbColor{rgb[0], rgb[1], rgb[2]}
}

func tbPalette(dark bool) (ink, glyph, track, hole tbColor, trackA, holeA float32) {
	ink = tbColorOf(tokenInkPrimary, dark)
	glyph = ink
	if dark {
		return ink, glyph, tbColor{255, 255, 255}, tbColor{255, 255, 255}, 48.0 / 255.0, 42.0 / 255.0
	}
	return ink, glyph, tbColor{0, 0, 0}, tbColor{255, 255, 255}, 0.16, 1.0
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
	drawTaskbarStrip(rt, w, h, c)
	return c
}

// drawTaskbarStrip draws the compact strip into an existing (reset) canvas so
// the runtime can reuse its pixel buffer between animation frames.
func drawTaskbarStrip(rt *taskbarRuntime, w, h int, c *tbCanvas) {
	snap := rt.snap
	if len(snap.Cells) == 0 || w <= 0 || h <= 0 {
		return
	}
	weeklyRing := normalizeNotchWeeklyRing(snap.WeeklyRing)
	slots := taskbarLayout(snap.Cells, float64(w), float64(h), rt.dpi, snap.Scale, weeklyRing)
	if len(slots) == 0 {
		return
	}
	dark := rt.dark
	now := timeNow()
	if rt.icons == nil {
		rt.icons = tbIconCache{}
	}
	ink, glyphCol, trackCol, holeCol, trackA, holeA := tbPalette(dark)
	for _, slot := range slots {
		if slot.Index < 0 || slot.Index >= len(snap.Cells) {
			continue
		}
		cell := snap.Cells[slot.Index]
		u := float64(slot.Unit)
		cx, cy := float64(slot.CenterX), float64(slot.CenterY)
		held := cell.Key != "" && (rt.input.pressed == cell.Key || rt.input.rightDown && rt.input.rightPressed == cell.Key)
		scale := 1.0
		if held || rt.isRefreshing(cell.Key, now) {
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
		// Activity arc: stays at full strength over a stale reading, like codenotch.
		switch rt.workState(cell.Provider) {
		case "busy":
			seconds := float64(now.UnixNano()) / 1e9
			step := tbActivitySpin(seconds)
			c.strokeArcs(cx, cy, 19*su, 1.25*su, []tbArcSpan{{Start: step, Sweep: 0.28}}, true, ink, 1)
		case "waiting":
			seconds := float64(now.UnixNano()) / 1e9
			watch := tbColorOf(tokenWarn, dark)
			c.strokeArcs(cx, cy, 19*su, 1.25*su, []tbArcSpan{{Start: 0, Sweep: 1}}, true, watch, tbActivityPulse(seconds))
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
		if iconPx := int(math.Round(26 * su)); iconPx > 0 {
			if img := tbIconImage(rt.icons, cell.Icon, iconPx, dark, glyphCol); img != nil {
				c.drawIcon(img, cx, cy, glyphAlpha)
			} else if rt.text != nil {
				fontPx := 20 * su
				if len([]rune(letter)) > 1 {
					fontPx = 15 * su
				}
				half := 28 * su
				rt.text.draw(c,
					letter,
					int(math.Round(cx-half)), 0, int(math.Round(2*half)), h,
					fontPx, 700, taskbarFontFace, 1, false, glyphCol, glyphAlpha)
			}
		}
		// Percentage figure to the right of the ring.
		text := taskbarCellText(cell)
		if rt.text != nil && text != "" {
			tx := int(math.Round(float64(slot.TextX) - 1))
			tw := int(math.Ceil(float64(slot.X+slot.Width))) - tx + 2
			if tw < 1 {
				tw = 1
			}
			rt.text.draw(c, text, tx, 0, tw, h, float64(slot.Font), 600, taskbarFontFaceSemibold, 0, false, ink, 1)
		}
	}
}

// --- provider icons (shared by the strip and the card) ---

type tbIconKey struct {
	icon *providerIconAsset
	px   int
	dark bool
	tint tbColor
}

type tbIconCache map[tbIconKey]*image.NRGBA

// tbIconImage rasterizes a provider logo at px×px and caches it per size and
// theme. It returns nil when the asset has no renderable image.
func tbIconImage(cache tbIconCache, icon *providerIconAsset, px int, dark bool, tint tbColor) *image.NRGBA {
	if icon == nil || px <= 0 {
		return nil
	}
	key := tbIconKey{icon: icon, px: px, dark: dark, tint: tint}
	if img, ok := cache[key]; ok {
		return img
	}
	if len(cache) > 96 {
		for k := range cache {
			delete(cache, k)
		}
	}
	var out *image.NRGBA
	switch {
	case icon.svg != nil:
		doc := icon.svg.WithDark(dark)
		var cur color.Color
		if icon.mono {
			cur = color.NRGBA{R: tint.R, G: tint.G, B: tint.B, A: 255}
		}
		out = tbNRGBAFromRGBA(doc.Image(px, px, cur))
		if !icon.mono {
			out = tbRoundIcon(out, 0.24)
		}
	case icon.img != nil:
		out = tbScaleIcon(icon.img, px)
		out = tbRoundIcon(out, 0.24)
	}
	if out != nil {
		cache[key] = out
	}
	return out
}

func tbNRGBAFromRGBA(src *image.RGBA) *image.NRGBA {
	if src == nil {
		return nil
	}
	b := src.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 0 || h <= 0 {
		return nil
	}
	out := image.NewNRGBA(image.Rect(0, 0, w, h))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			c := color.NRGBAModel.Convert(src.At(b.Min.X+x, b.Min.Y+y)).(color.NRGBA)
			out.SetNRGBA(x, y, c)
		}
	}
	return out
}

func tbAtNRGBA(src image.Image, b image.Rectangle, x, y int) color.NRGBA {
	if x < b.Min.X {
		x = b.Min.X
	} else if x >= b.Max.X {
		x = b.Max.X - 1
	}
	if y < b.Min.Y {
		y = b.Min.Y
	} else if y >= b.Max.Y {
		y = b.Max.Y - 1
	}
	return color.NRGBAModel.Convert(src.At(x, y)).(color.NRGBA)
}

func tbScaleIcon(src image.Image, px int) *image.NRGBA {
	b := src.Bounds()
	sw, sh := b.Dx(), b.Dy()
	if sw <= 0 || sh <= 0 || px <= 0 {
		return nil
	}
	out := image.NewNRGBA(image.Rect(0, 0, px, px))
	for y := 0; y < px; y++ {
		fy := (float64(y)+0.5)*float64(sh)/float64(px) - 0.5
		y0 := int(math.Floor(fy))
		ty := float32(fy - float64(y0))
		if y0 < 0 {
			y0, ty = 0, 0
		} else if y0 >= sh-1 {
			y0, ty = sh-1, 0
		}
		y1 := y0 + 1
		if y1 >= sh {
			y1 = sh - 1
		}
		for x := 0; x < px; x++ {
			fx := (float64(x)+0.5)*float64(sw)/float64(px) - 0.5
			x0 := int(math.Floor(fx))
			tx := float32(fx - float64(x0))
			if x0 < 0 {
				x0, tx = 0, 0
			} else if x0 >= sw-1 {
				x0, tx = sw-1, 0
			}
			x1 := x0 + 1
			if x1 >= sw {
				x1 = sw - 1
			}
			c00 := tbAtNRGBA(src, b, b.Min.X+x0, b.Min.Y+y0)
			c10 := tbAtNRGBA(src, b, b.Min.X+x1, b.Min.Y+y0)
			c01 := tbAtNRGBA(src, b, b.Min.X+x0, b.Min.Y+y1)
			c11 := tbAtNRGBA(src, b, b.Min.X+x1, b.Min.Y+y1)
			// Interpolate in premultiplied alpha so transparent edges don't fringe.
			mix := func(i int) float32 {
				comp := [4]float32{}
				for k, c := range []color.NRGBA{c00, c10, c01, c11} {
					vals := [4]uint8{c.R, c.G, c.B, c.A}
					if i == 3 {
						comp[k] = float32(c.A)
					} else {
						comp[k] = float32(vals[i]) * float32(c.A) / 255
					}
				}
				top := comp[0]*(1-tx) + comp[1]*tx
				bot := comp[2]*(1-tx) + comp[3]*tx
				return top*(1-ty) + bot*ty
			}
			a := mix(3)
			if a <= 0 {
				continue
			}
			i := y*out.Stride + x*4
			for k := 0; k < 3; k++ {
				v := mix(k) / (a / 255)
				if v < 0 {
					v = 0
				} else if v > 255 {
					v = 255
				}
				out.Pix[i+k] = uint8(v + 0.5)
			}
			out.Pix[i+3] = uint8(a + 0.5)
		}
	}
	return out
}

func tbRoundIcon(img *image.NRGBA, frac float64) *image.NRGBA {
	if img == nil || frac <= 0 {
		return img
	}
	w, h := img.Rect.Dx(), img.Rect.Dy()
	if w <= 0 || h <= 0 {
		return img
	}
	radius := float64(minInt(w, h)) * frac
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			sdf := tbRoundRectSDF(float64(x)+0.5, float64(y)+0.5, 0, 0, float64(w), float64(h), radius)
			cov := tbClampF01(float32(0.5 - sdf))
			i := y*img.Stride + x*4 + 3
			img.Pix[i] = uint8(float32(img.Pix[i])*cov + 0.5)
		}
	}
	return img
}

func (c *tbCanvas) drawIcon(img *image.NRGBA, cx, cy float64, alpha float32) {
	if img == nil || alpha <= 0 {
		return
	}
	w, h := img.Rect.Dx(), img.Rect.Dy()
	x0 := int(math.Round(cx - float64(w)/2))
	y0 := int(math.Round(cy - float64(h)/2))
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			i := y*img.Stride + x*4
			a := float32(img.Pix[i+3]) / 255
			if a <= 0 {
				continue
			}
			c.blend(x0+x, y0+y, tbColor{img.Pix[i], img.Pix[i+1], img.Pix[i+2]}, a, alpha)
		}
	}
}

// --- curved hover-card tail ---

func tbCubicSample(dst [][2]float64, p0, p1, p2, p3 [2]float64) [][2]float64 {
	for i := 1; i <= 20; i++ {
		t := float64(i) / 20
		u := 1 - t
		x := u*u*u*p0[0] + 3*u*u*t*p1[0] + 3*u*t*t*p2[0] + t*t*t*p3[0]
		y := u*u*u*p0[1] + 3*u*u*t*p1[1] + 3*u*t*t*p2[1] + t*t*t*p3[1]
		dst = append(dst, [2]float64{x, y})
	}
	return dst
}

// tbTailPolygon builds codenotch's curved wedge tail: 32.72 wide at the card
// and 28.2 long to the tip, rotated up when dir is -1.
func tbTailPolygon(cx, baseY, dir, scale float64) [][2]float64 {
	if scale <= 0 {
		return nil
	}
	to := func(x, y float64) [2]float64 {
		return [2]float64{cx + (x-notchTailHalf)*scale, baseY + dir*y*scale}
	}
	half := notchTailHalf
	poly := make([][2]float64, 0, 42)
	poly = append(poly, to(0, 0))
	poly = tbCubicSample(poly, to(0, 0), to(8.18, 0), to(12.43, 16.36), to(half, notchTailLen))
	poly = tbCubicSample(poly, to(half, notchTailLen), to(20.29, 16.36), to(24.54, 0), to(2*half, 0))
	return poly
}

func tbPointInPolygon(x, y float64, poly [][2]float64) bool {
	inside := false
	j := len(poly) - 1
	for i := 0; i < len(poly); i++ {
		xi, yi := poly[i][0], poly[i][1]
		xj, yj := poly[j][0], poly[j][1]
		if (yi > y) != (yj > y) && x < (xj-xi)*(y-yi)/(yj-yi)+xi {
			inside = !inside
		}
		j = i
	}
	return inside
}

func (c *tbCanvas) fillPolygon(poly [][2]float64, col tbColor, alpha float32) {
	if len(poly) < 3 || alpha <= 0 {
		return
	}
	minX, maxX := poly[0][0], poly[0][0]
	minY, maxY := poly[0][1], poly[0][1]
	for _, p := range poly[1:] {
		if p[0] < minX {
			minX = p[0]
		}
		if p[0] > maxX {
			maxX = p[0]
		}
		if p[1] < minY {
			minY = p[1]
		}
		if p[1] > maxY {
			maxY = p[1]
		}
	}
	x0 := int(math.Floor(minX))
	x1 := int(math.Ceil(maxX))
	y0 := int(math.Floor(minY))
	y1 := int(math.Ceil(maxY))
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
	const n = 3
	for y := y0; y <= y1; y++ {
		for x := x0; x <= x1; x++ {
			hits := 0
			for sy := 0; sy < n; sy++ {
				py := float64(y) + (float64(sy)+0.5)/n
				for sx := 0; sx < n; sx++ {
					px := float64(x) + (float64(sx)+0.5)/n
					if tbPointInPolygon(px, py, poly) {
						hits++
					}
				}
			}
			if hits > 0 {
				c.blend(x, y, col, float32(hits)/float32(n*n), alpha)
			}
		}
	}
}

// --- taskbar hover card (codenotch's notch card) ---

func tbLineH(size float64) float64 {
	v := math.Round(size * 1.35)
	if v < 10 {
		v = 10
	}
	return v
}

type tbCardPalette struct {
	bg, ink, ink2, ink3, inkDim, bar, cardLine tbColor
	barA                                       float32
}

func tbCardPal(dark bool) tbCardPalette {
	ink := tbColorOf(tokenInkPrimary, dark)
	if dark {
		return tbCardPalette{
			bg:       tbColor{0x0a, 0x0a, 0x0a},
			ink:      ink,
			ink2:     ink,
			ink3:     tbColorOf(tokenInkSecondary, dark),
			inkDim:   tbColorOf(tokenInkMuted, dark),
			bar:      tbColor{0x2d, 0x2d, 0x2d},
			barA:     1,
			cardLine: tbColorOf(tokenLine, dark),
		}
	}
	return tbCardPalette{
		bg:       tbColor{0xff, 0xff, 0xff},
		ink:      ink,
		ink2:     ink,
		ink3:     tbColorOf(tokenInkSecondary, dark),
		inkDim:   tbColorOf(tokenInkMuted, dark),
		bar:      tbColor{0, 0, 0},
		barA:     0.15,
		cardLine: tbColorOf(tokenLine, dark),
	}
}

func tbCardHeaderRowH(cs float64) float64 {
	return math.Max(16*cs, tbLineH(fontSizeXL*cs))
}

// tbCardHeaderHeight grows the header when a long account title wraps beside
// the provider mark; a single line keeps the mark's 16-unit row.
func tbCardHeaderHeight(title string, innerW, cs float64, te *tbTextEngine) float64 {
	base := tbCardHeaderRowH(cs)
	title = strings.TrimSpace(title)
	if title == "" {
		return base
	}
	titleW := innerW - (16+8)*cs
	if titleW < 1 {
		titleW = 1
	}
	n := len(tbWrapLines(title, titleW, fontSizeXL*cs, 600, taskbarFontFaceSemibold, te))
	if n < 1 {
		n = 1
	}
	if h := float64(n) * tbLineH(fontSizeXL*cs); h > base {
		return h
	}
	return base
}

func tbNoteLineH(cs float64) float64 {
	v := math.Round(fontSizeLG * cs * 1.5)
	if v < 1 {
		v = 1
	}
	return v
}

func tbRowHeadWraps(label, reset string, width, cs float64, te *tbTextEngine) bool {
	if label == "" || reset == "" || te == nil {
		return false
	}
	lw := float64(te.measure(label, fontSizeLG*cs, 600, taskbarFontFaceSemibold))
	rw := float64(te.measure(reset, fontSizeMD*cs, 400, taskbarFontFace))
	return lw+8*cs+rw > width
}

func tbWrappedCount(text string, width, size float64, weight int, face string, te *tbTextEngine) int {
	n := len(tbWrapLines(text, width, size, weight, face, te))
	if n < 1 {
		n = 1
	}
	return n
}

func tbCardRowHeight(row notchCardWindow, width, cs float64, te *tbTextEngine) float64 {
	lh := tbLineH(fontSizeLG * cs)
	h := 10*cs + lh
	label := strings.TrimSpace(row.Label)
	reset := strings.TrimSpace(row.ResetText)
	if tbRowHeadWraps(label, reset, width, cs, te) {
		h += tbLineH(fontSizeMD * cs)
	}
	if row.HasBar {
		h += 6*cs + 4*cs + 4*cs
		if used := strings.TrimSpace(row.UsedText); used != "" {
			h += float64(tbWrappedCount(used, width, fontSizeMD*cs, 400, taskbarFontFace, te)) * tbLineH(fontSizeMD*cs)
		}
	} else if txt := strings.TrimSpace(row.PctText); txt != "" {
		h += 2*cs + float64(tbWrappedCount(txt, width, fontSizeMD*cs, 400, taskbarFontFace, te))*tbLineH(fontSizeMD*cs)
	}
	return h
}

func tbCardRowsHeight(rows []notchCardWindow, width, cs float64, te *tbTextEngine) float64 {
	total := 0.0
	for i := 0; i < len(rows); {
		grp := rows[i].Group
		j := i + 1
		for j < len(rows) && rows[j].Group == grp {
			j++
		}
		if grp == "" {
			for _, r := range rows[i:j] {
				if r.Label == "" && r.PctText == "" {
					continue
				}
				total += tbCardRowHeight(r, width, cs, te)
			}
		} else {
			rowW := width - 22*cs
			total += fontSizeLG*cs + tbLineH(fontSizeLG*cs) + 6*cs + 2*cs + 8*cs
			for _, r := range rows[i:j] {
				total += tbCardRowHeight(r, rowW, cs, te)
			}
		}
		i = j
	}
	return total
}

func tbCardContentHeight(cell notchCell, width, cs float64, te *tbTextEngine) float64 {
	h := 2*notchCardPad*cs + tbCardHeaderHeight(cell.Title, width, cs, te) + 4*cs
	if n := len(tbWrapLines(cell.Subtitle, width, fontSizeMD*cs, 400, taskbarFontFace, te)); n > 0 {
		h += float64(n)*tbLineH(fontSizeMD*cs) + 10*cs
	}
	if n := len(tbWrapLines(cell.StaleText, width, fontSizeMD*cs, 400, taskbarFontFace, te)); n > 0 {
		h += float64(n)*tbLineH(fontSizeMD*cs) + 10*cs
	}
	if n := len(tbWrapLines(cell.ErrorText, width, fontSizeMD*cs, 400, taskbarFontFace, te)); n > 0 {
		h += float64(n)*tbLineH(fontSizeMD*cs) + 10*cs
	}
	noteLH := tbNoteLineH(cs)
	for _, note := range cell.Notes {
		if n := len(tbWrapLines(note, width, fontSizeLG*cs, 400, taskbarFontFace, te)); n > 0 {
			h += 6*cs + float64(n)*noteLH
		}
	}
	h += tbCardRowsHeight(cell.Windows, width, cs, te)
	return h
}

func tbCardHeightForWidth(cell notchCell, w, cs float64, te *tbTextEngine) int {
	innerW := w - 2*notchCardPad*cs
	if innerW < 1 {
		innerW = 1
	}
	return int(math.Ceil(tbCardContentHeight(cell, innerW, cs, te)))
}

func tbDrawWrapped(te *tbTextEngine, c *tbCanvas, text string, x, y, width, sizePx float64, weight int, face string, col tbColor, alpha float32, lineH float64) float64 {
	lines := tbWrapLines(text, width, sizePx, weight, face, te)
	if te == nil || len(lines) == 0 {
		return y
	}
	for _, line := range lines {
		if strings.TrimSpace(line) != "" {
			te.draw(c, line, int(math.Round(x)), int(math.Round(y)), int(math.Round(width)), int(math.Round(lineH)), sizePx, weight, face, 0, true, col, alpha)
		}
		y += lineH
	}
	return y
}

func tbDrawCardRow(c *tbCanvas, snap taskbarSnapshot, pal tbCardPalette, row notchCardWindow, x, y, innerW, cs float64, dark bool, te *tbTextEngine) float64 {
	y += 10 * cs
	lh := tbLineH(fontSizeLG * cs)
	label := strings.TrimSpace(row.Label)
	reset := strings.TrimSpace(row.ResetText)
	if te == nil {
		return y + lh
	}
	if tbRowHeadWraps(label, reset, innerW, cs, te) {
		te.draw(c, label, int(math.Round(x)), int(math.Round(y)), int(math.Round(innerW)), int(math.Round(lh)), fontSizeLG*cs, 600, taskbarFontFaceSemibold, 0, true, pal.ink2, 1)
		y += lh
		rh := tbLineH(fontSizeMD * cs)
		te.draw(c, reset, int(math.Round(x)), int(math.Round(y)), int(math.Round(innerW)), int(math.Round(rh)), fontSizeMD*cs, 400, taskbarFontFace, 2, true, pal.inkDim, 1)
		y += rh
	} else {
		resetW := 0.0
		if reset != "" {
			resetW = float64(te.measure(reset, fontSizeMD*cs, 400, taskbarFontFace)) + 8*cs
			if resetW > innerW/2 {
				resetW = innerW / 2
			}
		}
		if label != "" {
			lw := innerW - resetW
			if lw > 0 {
				te.draw(c, label, int(math.Round(x)), int(math.Round(y)), int(math.Round(lw)), int(math.Round(lh)), fontSizeLG*cs, 600, taskbarFontFaceSemibold, 0, true, pal.ink2, 1)
			}
		}
		if reset != "" {
			te.draw(c, reset, int(math.Round(x)), int(math.Round(y)), int(math.Round(innerW)), int(math.Round(lh)), fontSizeMD*cs, 400, taskbarFontFace, 2, true, pal.inkDim, 1)
		}
		y += lh
	}
	if row.HasBar {
		y += 6 * cs
		barH := 4 * cs
		c.fillRoundRect(x, y, innerW, barH, 2*cs, pal.bar, pal.barA)
		frac := row.Pct
		if math.IsNaN(frac) || frac < 0 {
			frac = 0
		} else if frac > 1 {
			frac = 1
		}
		if frac > 0 {
			tone, _ := tbUsageTone(row.Used, snap, dark)
			c.fillRoundRect(x, y, innerW*frac, barH, 2*cs, tone, 1)
		}
		y += barH + 4*cs
		if used := strings.TrimSpace(row.UsedText); used != "" {
			y = tbDrawWrapped(te, c, used, x, y, innerW, fontSizeMD*cs, 400, taskbarFontFace, pal.inkDim, 1, tbLineH(fontSizeMD*cs))
		}
	} else if txt := strings.TrimSpace(row.PctText); txt != "" {
		y += 2 * cs
		y = tbDrawWrapped(te, c, txt, x, y, innerW, fontSizeMD*cs, 400, taskbarFontFace, pal.inkDim, 1, tbLineH(fontSizeMD*cs))
	}
	return y
}

// renderTaskbarCard draws the hovered cell's details card and its curved tail.
func renderTaskbarCard(rt *taskbarRuntime, w, h int, below bool, tailCX float64) *tbCanvas {
	c := newTbCanvas(w, h)
	drawTaskbarCard(rt, w, h, below, tailCX, c)
	return c
}

func drawTaskbarCard(rt *taskbarRuntime, w, h int, below bool, tailCX float64, c *tbCanvas) {
	snap := rt.snap
	idx := rt.cardIdx
	if idx < 0 || idx >= len(snap.Cells) || w <= 0 || h <= 0 {
		return
	}
	cell := snap.Cells[idx]
	dark := rt.dark
	cs := rt.dpi * snap.Scale
	if cs <= 0 {
		cs = 1
	}
	if rt.icons == nil {
		rt.icons = tbIconCache{}
	}
	tailLen := int(math.Round(notchTailLen * cs))
	if tailLen < 1 {
		tailLen = 1
	}
	if tailLen >= h {
		tailLen = 0
	}
	cardH := h - tailLen
	pal := tbCardPal(dark)
	// The tail sits behind the card; the card's rounded edge covers its base.
	if tailLen > 0 {
		half := notchTailHalf * cs
		lo := 16*cs + half
		hi := float64(w) - 16*cs - half
		tx := tailCX
		if hi < lo {
			tx = float64(w) / 2
		} else if tx < lo {
			tx = lo
		} else if tx > hi {
			tx = hi
		}
		if below {
			c.fillPolygon(tbTailPolygon(tx, float64(tailLen), -1, cs), pal.bg, 1)
		} else {
			c.fillPolygon(tbTailPolygon(tx, float64(cardH), 1, cs), pal.bg, 1)
		}
	}
	cardTop := 0.0
	if below {
		cardTop = float64(tailLen)
	}
	c.fillRoundRect(0, cardTop, float64(w), float64(cardH), notchCardRadius*cs, pal.bg, 1)
	te := rt.text
	if te == nil {
		return
	}
	// Content scrolls inside the card body when it is taller than the monitor.
	c.setClip(0, int(math.Round(cardTop)), w, int(math.Round(cardTop+float64(cardH))))
	scroll := float64(rt.cardScroll)
	pad := notchCardPad * cs
	x := pad
	y := cardTop + pad - scroll
	innerW := float64(w) - 2*pad
	if innerW < 1 {
		return
	}
	// Header: provider mark and title.
	headH := tbCardHeaderHeight(cell.Title, innerW, cs, te)
	iconSize := 16 * cs
	titleX := x + iconSize + 8*cs
	if img := tbIconImage(rt.icons, cell.Icon, int(math.Round(iconSize)), dark, pal.ink2); img != nil {
		c.drawIcon(img, x+iconSize/2, y+headH/2, 1)
	} else {
		g := strings.TrimSpace(cell.Glyph)
		if g == "" || g == "?" {
			if l := taskbarGlyphLetter(cell.Provider); l != "?" {
				g = l
			}
		}
		if g == "" {
			g = "?"
		}
		te.draw(c, g, int(math.Round(x)), int(math.Round(y)), int(math.Round(iconSize)), int(math.Round(headH)), fontSize2XL*cs*0.82, 700, taskbarFontFace, 1, false, pal.ink2, 1)
	}
	if title := strings.TrimSpace(cell.Title); title != "" {
		titleW := x + innerW - titleX
		if titleW > 0 {
			lines := tbWrapLines(title, titleW, fontSizeXL*cs, 600, taskbarFontFaceSemibold, te)
			lh := tbLineH(fontSizeXL * cs)
			ty := y + (headH-float64(len(lines))*lh)/2
			for _, line := range lines {
				if strings.TrimSpace(line) != "" {
					te.draw(c, line, int(math.Round(titleX)), int(math.Round(ty)), int(math.Round(titleW)), int(math.Round(lh)), fontSizeXL*cs, 600, taskbarFontFaceSemibold, 0, false, pal.ink, 1)
				}
				ty += lh
			}
		}
	}
	y += headH + 4*cs
	if strings.TrimSpace(cell.Subtitle) != "" {
		y = tbDrawWrapped(te, c, cell.Subtitle, x, y, innerW, fontSizeMD*cs, 400, taskbarFontFace, pal.inkDim, 1, tbLineH(fontSizeMD*cs))
		y += 10 * cs
	}
	if strings.TrimSpace(cell.StaleText) != "" {
		y = tbDrawWrapped(te, c, cell.StaleText, x, y, innerW, fontSizeMD*cs, 400, taskbarFontFace, pal.inkDim, 1, tbLineH(fontSizeMD*cs))
		y += 10 * cs
	}
	if strings.TrimSpace(cell.ErrorText) != "" {
		y = tbDrawWrapped(te, c, cell.ErrorText, x, y, innerW, fontSizeMD*cs, 400, taskbarFontFace, tbColorOf(tokenCrit, dark), 1, tbLineH(fontSizeMD*cs))
		y += 10 * cs
	}
	noteLH := tbNoteLineH(cs)
	for _, note := range cell.Notes {
		if strings.TrimSpace(note) == "" {
			continue
		}
		y += 6 * cs
		y = tbDrawWrapped(te, c, note, x, y, innerW, fontSizeLG*cs, 400, taskbarFontFace, pal.ink3, 1, noteLH)
	}
	// Quota windows, wrapping grouped rows in a bordered box.
	rows := cell.Windows
	for i := 0; i < len(rows); {
		grp := rows[i].Group
		j := i + 1
		for j < len(rows) && rows[j].Group == grp {
			j++
		}
		if grp == "" {
			for _, row := range rows[i:j] {
				if row.Label == "" && row.PctText == "" {
					continue
				}
				y = tbDrawCardRow(c, snap, pal, row, x, y, innerW, cs, dark, te)
			}
		} else {
			y += 12 * cs
			te.draw(c, notchGroupHeading(grp), int(math.Round(x)), int(math.Round(y)), int(math.Round(innerW)), int(math.Round(tbLineH(fontSizeLG*cs))), fontSizeLG*cs, 600, taskbarFontFaceSemibold, 0, true, pal.ink2, 1)
			y += tbLineH(fontSizeLG * cs)
			y += 6 * cs
			boxTop := y
			rowX := x + fontSizeMD*cs
			rowW := innerW - 22*cs
			boxH := 2*cs + 8*cs
			for _, row := range rows[i:j] {
				boxH += tbCardRowHeight(row, rowW, cs, te)
			}
			c.strokeRoundRect(x, boxTop, innerW, boxH, 10*cs, cs, pal.cardLine, 1)
			y = boxTop + cs
			for _, row := range rows[i:j] {
				y = tbDrawCardRow(c, snap, pal, row, rowX, y, rowW, cs, dark, te)
			}
			y += 8*cs + cs
		}
		i = j
	}
	if rt.cardMaxScroll > 0 {
		// Thin scrollbar on the trailing edge, like codenotch's scrollbar-width:thin.
		barW := 2.5 * cs
		barX := float64(w) - 6*cs - barW
		top := cardTop + pad
		trackH := float64(cardH) - 2*pad
		if trackH > 0 {
			c.fillRoundRect(barX, top, barW, trackH, barW/2, pal.inkDim, 0.16)
			contentH := float64(cardH) + float64(rt.cardMaxScroll)
			thumbH := trackH * float64(cardH) / contentH
			if thumbH < 18*cs {
				thumbH = 18 * cs
			}
			if thumbH > trackH {
				thumbH = trackH
			}
			thumbY := top + (trackH-thumbH)*float64(rt.cardScroll)/float64(rt.cardMaxScroll)
			c.fillRoundRect(barX, thumbY, barW, thumbH, barW/2, pal.inkDim, 0.55)
		}
	}
}

// taskbarCardSize computes the physical card dimensions for the hovered cell,
// matching codenotch's 246-unit notch card.
func taskbarCardSize(snap taskbarSnapshot, cell notchCell, dpi float64, te *tbTextEngine) (int, int) {
	cs := dpi * snap.Scale
	if cs <= 0 {
		cs = 1
	}
	w := int(math.Round(notchCardW * cs))
	return w, tbCardHeightForWidth(cell, float64(w), cs, te)
}

// timeNow is overridable in tests; production uses the wall clock.
var timeNow = func() time.Time { return time.Now() }
