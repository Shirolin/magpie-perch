package main

import (
	"fmt"
	"math"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// primaryInkColor returns the high-contrast neutral text color used for healthy quota numbers.
func primaryInkColor() s.Color {
	return s.LightDark(s.RGB(24, 28, 36), s.RGB(236, 240, 248))
}

func secondaryInkColor() s.Color {
	return s.LightDark(s.RGBA(20, 26, 38, 0.62), s.RGBA(204, 216, 236, 0.60))
}

func mutedInkColor() s.Color {
	return s.LightDark(s.RGBA(20, 26, 38, 0.48), s.RGBA(198, 210, 232, 0.46))
}

// quotaNumberColor keeps healthy percentages in calm neutral ink (Magpie / CodexBar style),
// introducing color only for warning, exhaustion, bonus credits, or stale dimming.
func quotaNumberColor(w QuotaWindow, warnPct int, stale bool) s.Color {
	if warnPct <= 0 {
		warnPct = 80
	}
	if stale || w.IsNotReadSinceReset() {
		return mutedInkColor()
	}
	used := w.ClampedUsed()
	if w.Credits && used >= 100 {
		return s.LightDark(s.RGB(18, 114, 174), s.RGB(102, 186, 238))
	}
	switch {
	case used >= 100:
		return s.LightDark(s.RGB(204, 54, 58), s.RGB(242, 108, 108))
	case used >= float64(warnPct):
		return s.LightDark(s.RGB(172, 102, 12), s.RGB(238, 186, 86))
	default:
		return primaryInkColor()
	}
}

// softenRGB blends a vibrant brand accent subtly toward a neutral midpoint so
// provider-colored bars feel refined on frosted glass rather than neon.
func softenRGB(rgb [3]uint8, target [3]uint8, t float64) (uint8, uint8, uint8) {
	blend := func(a, b uint8) uint8 {
		v := float64(a)*(1-t) + float64(b)*t
		if v < 0 {
			return 0
		}
		if v > 255 {
			return 255
		}
		return uint8(math.Round(v))
	}
	return blend(rgb[0], target[0]), blend(rgb[1], target[1]), blend(rgb[2], target[2])
}

func softenedProviderBarColor(provider string) s.Color {
	light, dark := providerAccentPalette(provider)
	lr, lg, lb := softenRGB(light, [3]uint8{76, 88, 108}, 0.16)
	dr, dg, db := softenRGB(dark, [3]uint8{152, 168, 192}, 0.22)
	return s.LightDark(s.RGB(lr, lg, lb), s.RGB(dr, dg, db))
}

// quotaVisualColor resolves the bar/ring fill color (water level / stock channel).
// Respects stale dimming, warning/exhausted status, and barColorMode ("status" | "provider").
func quotaVisualColor(provider string, w QuotaWindow, warnPct int, barColorMode string, stale bool) s.Color {
	if warnPct <= 0 {
		warnPct = 80
	}
	if stale || w.IsNotReadSinceReset() {
		return s.LightDark(s.RGBA(24, 28, 38, 0.26), s.RGBA(200, 212, 232, 0.28))
	}
	used := w.ClampedUsed()
	if w.Credits && used >= 100 {
		return s.LightDark(s.RGB(36, 128, 184), s.RGB(98, 180, 228))
	}
	switch {
	case used >= 100:
		return s.LightDark(s.RGB(204, 58, 62), s.RGB(232, 104, 104))
	case used >= float64(warnPct):
		return s.LightDark(s.RGB(178, 110, 20), s.RGB(230, 178, 82))
	case normalizeBarColorMode(barColorMode) == "provider":
		return softenedProviderBarColor(provider)
	default:
		// Calm, slightly desaturated emerald teal (rests easier on desktop glass than neon green).
		return s.LightDark(s.RGB(28, 140, 104), s.RGB(74, 196, 154))
	}
}

// paceAccentColor resolves the secondary velocity (slope) accent used exclusively for
// pace ticks, deficit gap tints, depletion ETAs, and burn-down annotations.
func paceAccentColor(zone PaceZone) s.Color {
	switch zone {
	case PaceHot:
		return s.LightDark(s.RGB(208, 72, 54), s.RGB(244, 124, 98))
	case PaceWarning:
		return s.LightDark(s.RGB(172, 102, 14), s.RGB(238, 188, 84))
	case PaceSurplus:
		return s.LightDark(s.RGB(16, 128, 166), s.RGB(78, 198, 232))
	default:
		return s.LightDark(s.RGB(28, 140, 104), s.RGB(74, 196, 154))
	}
}

func paceTickColor(zone PaceZone) s.Color {
	switch zone {
	case PaceHot:
		return s.LightDark(s.RGB(214, 72, 52), s.RGB(246, 128, 102))
	case PaceWarning:
		return s.LightDark(s.RGB(180, 108, 18), s.RGB(242, 194, 90))
	case PaceSurplus:
		return s.LightDark(s.RGB(14, 134, 174), s.RGB(84, 206, 238))
	default:
		return s.LightDark(s.RGBA(18, 22, 32, 0.52), s.RGBA(255, 255, 255, 0.62))
	}
}

func paceDeficitFillColor(zone PaceZone) s.Color {
	if zone == PaceHot {
		return s.LightDark(s.RGBA(214, 76, 56, 0.22), s.RGBA(246, 118, 92, 0.26))
	}
	return s.LightDark(s.RGBA(188, 118, 18, 0.16), s.RGBA(238, 186, 78, 0.20))
}

// renderPaceBar draws a softened dual-channel GPU capsule bar:
//   - primary fill shows remaining/used water level (calm desaturated teal or brand color)
//   - translucent warm deficit band bridges actual <-> even pace when burning too fast
//   - subtle Pace Tick protrudes only 0.5px per side to integrate naturally with the track.
func renderPaceBar(fillPct float64, fillCol s.Color, pace WindowPace, percentMode string, showPace bool, stale bool, height float32, widthAttr s.Attr) {
	if fillPct < 0 {
		fillPct = 0
	}
	if fillPct > 100 {
		fillPct = 100
	}
	tickRatio, hasTick := PaceTickRatio(pace, percentMode)
	if !showPace || stale {
		hasTick = false
	}

	trackCol := s.LightDark(s.RGBA(16, 22, 34, 0.09), s.RGBA(255, 255, 255, 0.10))
	tickCol := paceTickColor(pace.Zone)
	tickHalo := s.LightDark(s.RGBA(255, 255, 255, 0.42), s.RGBA(12, 16, 24, 0.50))
	deficitCol := paceDeficitFillColor(pace.Zone)
	showDeficit := hasTick && (pace.Zone == PaceHot || pace.Zone == PaceWarning)

	boxH := height + 1.0
	if height <= 2.5 {
		boxH = height + 1.4
	}

	ui.Box().Style(widthAttr, s.Height(s.Px(boxH))).Draw(func(p *ui.Painter, r ui.Rect) {
		if r.W <= 1 || r.H <= 1 {
			return
		}
		barY := r.Y + (r.H-height)/2
		barRect := ui.Rect{X: r.X, Y: barY, W: r.W, H: height}
		radius := height / 2

		p.Fill(barRect, trackCol, radius)

		fillFrac := fillPct / 100.0
		fw := r.W * float32(fillFrac)
		if fw < height && fillPct >= 1 {
			fw = height
		}
		if fw > r.W {
			fw = r.W
		}

		// Deficit gap band in remaining mode
		if showDeficit && percentMode != "used" && tickRatio > fillFrac+0.015 {
			tx := r.X + r.W*float32(tickRatio)
			gx0 := r.X + fw
			if tx > gx0+1 {
				p.Clip(barRect, radius, func() {
					p.Fill(ui.Rect{X: gx0, Y: barY, W: tx - gx0, H: height}, deficitCol, 0)
				})
			}
		}

		// Primary water-level fill
		if fillPct > 0 {
			p.Fill(ui.Rect{X: r.X, Y: barY, W: fw, H: height}, fillCol, radius)
		}

		// Overshoot tint in used mode
		if showDeficit && percentMode == "used" && fillFrac > tickRatio+0.015 {
			tx := r.X + r.W*float32(tickRatio)
			if r.X+fw > tx+1 {
				p.Clip(barRect, radius, func() {
					p.Fill(ui.Rect{X: tx, Y: barY, W: (r.X + fw) - tx, H: height}, deficitCol, 0)
				})
			}
		}

		// Softened Pace Tick
		if hasTick {
			tx := r.X + r.W*float32(tickRatio)
			tickW := float32(1.25)
			if height <= 2.5 {
				tickW = 1.1
			}
			p.Line(tx, r.Y, tx, r.Y+r.H, tickW+1.0, tickHalo)
			p.Line(tx, r.Y, tx, r.Y+r.H, tickW, tickCol)
		}
	})
}

// buildClockwiseArcRangePath builds a circular arc sweeping clockwise from startFrac to endFrac in [0, 1],
// where 0 is 12 o'clock (-pi/2).
func buildClockwiseArcRangePath(cx, cy, radius float32, startFrac, endFrac float64, roundCap bool) *ui.Path {
	if endFrac <= startFrac {
		return nil
	}
	if startFrac < 0 {
		startFrac = 0
	}
	if endFrac > 1 {
		endFrac = 1
	}
	span := endFrac - startFrac
	steps := max(6, int(math.Ceil(span*48)))
	path := &ui.Path{}
	startAngle := -math.Pi/2 + startFrac*2*math.Pi
	sweep := span * 2 * math.Pi
	for i := 0; i <= steps; i++ {
		a := startAngle + sweep*(float64(i)/float64(steps))
		x := cx + radius*float32(math.Cos(a))
		y := cy + radius*float32(math.Sin(a))
		if i == 0 {
			path.MoveTo(x, y)
		} else {
			path.LineTo(x, y)
		}
	}
	if roundCap {
		path.Cap(ui.RoundCap)
	}
	return path
}

// renderQuotaRing draws a refined 2.8px GPU circular ring:
//   - centered percentage uses calm neutral ink (Magpie native aesthetic)
//   - outer arc shows calm water level (desaturated teal or brand color, gray when stale)
//   - translucent deficit arc + subtle Pace Dot communicate burn velocity independently.
func renderQuotaRing(provider string, w QuotaWindow, pace WindowPace, m RenderModel, stale bool, size float32) {
	arcCol := quotaVisualColor(provider, w, m.WarnThresholdPct, m.BarColorMode, stale)
	numCol := quotaNumberColor(w, m.WarnThresholdPct, stale)
	rem := w.ClampedRemaining()
	used := w.ClampedUsed()

	fillPct := rem
	centerTxt := fmt.Sprintf("%.0f%%", rem)
	if m.PercentMode == "used" {
		fillPct = used
		centerTxt = fmt.Sprintf("%.0f%%", used)
	}
	switch {
	case w.IsNotReadSinceReset():
		fillPct = 0
		centerTxt = "?"
	case w.Unlimited:
		fillPct = 100
		centerTxt = "∞"
	case w.Credits && used >= 100:
		fillPct = 100
		centerTxt = tr(m.Lang, "赠", "+")
	}

	tickRatio, hasTick := PaceTickRatio(pace, m.PercentMode)
	if !m.ShowPaceMarks || stale || w.IsNotReadSinceReset() || w.Unlimited {
		hasTick = false
	}

	trackCol := s.LightDark(s.RGBA(16, 22, 34, 0.09), s.RGBA(255, 255, 255, 0.11))
	dotCol := paceTickColor(pace.Zone)
	dotHalo := s.LightDark(s.RGBA(255, 255, 255, 0.72), s.RGBA(16, 20, 28, 0.78))
	deficitCol := paceDeficitFillColor(pace.Zone)
	showDeficit := hasTick && (pace.Zone == PaceHot || pace.Zone == PaceWarning)

	ui.Column().Style(s.Align(s.Center), s.Gap(2), s.Width(s.Px(size+4)), s.NoShrink(true)).Children(func() {
		ui.ZStack().Style(s.Width(s.Px(size)), s.Height(s.Px(size)), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Draw(func(p *ui.Painter, r ui.Rect) {
				cx := r.X + r.W/2
				cy := r.Y + r.H/2
				strokeW := float32(2.8)
				rad := (min(r.W, r.H) - strokeW - 2.5) / 2
				if rad <= 2 {
					return
				}

				p.StrokePath((&ui.Path{}).Circle(cx, cy, rad), strokeW, trackCol)

				fillFrac := fillPct / 100.0

				if showDeficit && m.PercentMode != "used" && tickRatio > fillFrac+0.02 {
					if defArc := buildClockwiseArcRangePath(cx, cy, rad, fillFrac, tickRatio, false); defArc != nil {
						p.StrokePath(defArc, strokeW, deficitCol)
					}
				}

				if fillFrac > 0 {
					if arc := buildClockwiseArcRangePath(cx, cy, rad, 0, fillFrac, true); arc != nil {
						p.StrokePath(arc, strokeW, arcCol)
					}
				}

				if showDeficit && m.PercentMode == "used" && fillFrac > tickRatio+0.02 {
					if ovArc := buildClockwiseArcRangePath(cx, cy, rad, tickRatio, fillFrac, false); ovArc != nil {
						p.StrokePath(ovArc, strokeW, deficitCol)
					}
				}

				if hasTick {
					a := -math.Pi/2 + tickRatio*2*math.Pi
					dx := cx + rad*float32(math.Cos(a))
					dy := cy + rad*float32(math.Sin(a))
					dotR := float32(1.5)
					if pace.Zone == PaceHot || pace.Zone == PaceSurplus {
						dotR = 1.85
					}
					p.FillPath((&ui.Path{}).Circle(dx, dy, dotR+0.9), dotHalo)
					p.FillPath((&ui.Path{}).Circle(dx, dy, dotR), dotCol)
				}
			})

			fontSize := float32(9.5)
			if len(centerTxt) >= 4 {
				fontSize = 8.5
			}
			ui.Text(centerTxt).Style(
				s.FontSize(fontSize),
				s.FontWeight(s.Semibold),
				s.FontFeatures("tnum"),
				s.TextColor(numCol),
			)
		})

		ui.Text(MicroWindowLabel(w.Name, m.Lang)).Style(
			s.FontSize(8.2),
			s.SingleLine(true),
			s.TextColor(secondaryInkColor()),
		)
	})
}

// renderHourglassIcon draws a crisp monochrome vector hourglass replacing the colorful Windows emoji.
func renderHourglassIcon(size float32, col s.Color) {
	ui.Box().Style(s.Width(s.Px(size)), s.Height(s.Px(size)), s.NoShrink(true)).Draw(func(p *ui.Painter, r ui.Rect) {
		pad := size * 0.14
		left := r.X + pad
		right := r.X + r.W - pad
		top := r.Y + pad
		bot := r.Y + r.H - pad
		cx := r.X + r.W/2
		cy := r.Y + r.H/2
		sw := float32(1.1)

		caps := (&ui.Path{}).
			MoveTo(left, top).LineTo(right, top).
			MoveTo(left, bot).LineTo(right, bot)
		caps.Cap(ui.RoundCap)
		p.StrokePath(caps, sw, col)

		body := (&ui.Path{}).
			MoveTo(left+sw*0.4, top).LineTo(cx, cy).LineTo(right-sw*0.4, top).
			MoveTo(left+sw*0.4, bot).LineTo(cx, cy).LineTo(right-sw*0.4, bot)
		body.Cap(ui.RoundCap)
		p.StrokePath(body, sw*0.92, col)
	})
}

// renderResetIcon draws a crisp monochrome 270-degree circular reset arrow aligned with text baselines.
func renderResetIcon(size float32, col s.Color) {
	ui.Box().Style(s.Width(s.Px(size)), s.Height(s.Px(size)), s.NoShrink(true)).Draw(func(p *ui.Painter, r ui.Rect) {
		cx := r.X + r.W/2
		cy := r.Y + r.H/2
		rad := min(r.W, r.H) * 0.36
		sw := float32(1.05)

		// Sweep clockwise from 12 o'clock (0.04) to 9 o'clock (0.78)
		arc := buildClockwiseArcRangePath(cx, cy, rad, 0.06, 0.80, true)
		if arc != nil {
			p.StrokePath(arc, sw, col)
		}
		// Small arrowhead pointing toward 12 o'clock near start of arc
		tipX := cx + rad*0.20
		tipY := cy - rad*0.98
		head := (&ui.Path{}).
			MoveTo(tipX-size*0.20, tipY-size*0.04).
			LineTo(tipX, tipY).
			LineTo(tipX-size*0.05, tipY+size*0.21)
		head.Cap(ui.RoundCap)
		p.StrokePath(head, sw, col)
	})
}

// renderChevronIcon draws a whisper-thin expand/collapse chevron.
func renderChevronIcon(size float32, expanded bool, col s.Color) {
	ui.Box().Style(s.Width(s.Px(size)), s.Height(s.Px(size)), s.NoShrink(true)).Draw(func(p *ui.Painter, r ui.Rect) {
		cx := r.X + r.W/2
		cy := r.Y + r.H/2
		d := size * 0.24
		path := &ui.Path{}
		if expanded {
			path.MoveTo(cx-d, cy-d*0.55).LineTo(cx, cy+d*0.55).LineTo(cx+d, cy-d*0.55)
		} else {
			path.MoveTo(cx-d*0.50, cy-d).LineTo(cx+d*0.50, cy).LineTo(cx-d*0.50, cy+d)
		}
		path.Cap(ui.RoundCap)
		p.StrokePath(path, 1.15, col)
	})
}

// renderBurndownSparkline paints a Magpie-style remaining-vs-even-pace burn-down chart:
//   - dashed diagonal equilibrium line from (windowStart, 100%) -> (resetsAt, 0%)
//   - actual remaining polyline from local history snapshots (or honest 2-point chord on cold start)
//   - soft emerald/cyan fill when ahead of even pace, soft warm coral/amber when behind
//   - crisp endpoint dot at the current timestamp.
func renderBurndownSparkline(w QuotaWindow, pace WindowPace, history []HistoryPoint, now time.Time, stale bool, height float32) {
	if !pace.HasPace || pace.Span <= 0 {
		return
	}
	resetsAt, ok := ParseRFC3339(w.ResetsAt)
	if !ok {
		return
	}
	winStart := resetsAt.Add(-pace.Span)
	totalSec := pace.Span.Seconds()
	if totalSec <= 0 {
		return
	}

	type normPt struct {
		x float64
		r float64
	}

	var pts []normPt
	startUnix := winStart.Unix()
	nowUnix := now.Unix()
	for _, hp := range history {
		if hp.T < startUnix || hp.T > nowUnix+60 {
			continue
		}
		xf := float64(hp.T-startUnix) / totalSec
		if xf < 0 {
			xf = 0
		}
		if xf > 1 {
			xf = 1
		}
		pts = append(pts, normPt{x: xf, r: math.Max(0, math.Min(100, hp.R))})
	}

	curX := pace.ElapsedRatio
	curR := w.ClampedRemaining()
	if len(pts) == 0 || pts[0].x > 0.02 {
		pts = append([]normPt{{x: 0, r: 100}}, pts...)
	}
	if len(pts) == 0 || curX-pts[len(pts)-1].x > 0.005 || math.Abs(curR-pts[len(pts)-1].r) > 0.2 {
		pts = append(pts, normPt{x: curX, r: curR})
	}

	eqLineCol := s.LightDark(s.RGBA(30, 50, 82, 0.22), s.RGBA(150, 180, 220, 0.28))
	aheadFill := s.LightDark(s.RGBA(28, 140, 104, 0.14), s.RGBA(74, 196, 154, 0.16))
	behindFill := s.LightDark(s.RGBA(196, 114, 24, 0.18), s.RGBA(236, 166, 72, 0.20))
	aheadStroke := s.LightDark(s.RGB(24, 134, 98), s.RGB(78, 196, 156))
	behindStroke := s.LightDark(s.RGB(186, 104, 16), s.RGB(238, 178, 84))

	switch {
	case stale:
		aheadFill = s.LightDark(s.RGBA(24, 28, 38, 0.08), s.RGBA(200, 212, 232, 0.10))
		behindFill = aheadFill
		aheadStroke = mutedInkColor()
		behindStroke = mutedInkColor()
	case pace.Zone == PaceHot:
		behindFill = s.LightDark(s.RGBA(214, 76, 56, 0.18), s.RGBA(244, 118, 92, 0.22))
		behindStroke = paceAccentColor(PaceHot)
	case pace.Zone == PaceSurplus:
		aheadStroke = paceAccentColor(PaceSurplus)
		aheadFill = s.LightDark(s.RGBA(16, 128, 166, 0.14), s.RGBA(78, 198, 232, 0.18))
	}

	ui.Box().Style(s.Width(s.Fill), s.Height(s.Px(height))).Draw(func(p *ui.Painter, r ui.Rect) {
		if r.W <= 8 || r.H <= 6 {
			return
		}
		padX := float32(2)
		padY := float32(3)
		wPx := r.W - padX*2
		hPx := r.H - padY*2
		xOf := func(xf float64) float32 { return r.X + padX + float32(xf)*wPx }
		yOf := func(rem float64) float32 { return r.Y + padY + float32((100.0-rem)/100.0)*hPx }

		baseLineCol := s.LightDark(s.RGBA(15, 23, 42, 0.08), s.RGBA(255, 255, 255, 0.07))
		p.Line(xOf(0), yOf(0), xOf(1), yOf(0), 0.75, baseLineCol)

		eqPath := (&ui.Path{}).
			MoveTo(xOf(0), yOf(100)).
			LineTo(xOf(1), yOf(0)).
			Dash(0, 2.5, 2.5)
		p.StrokePath(eqPath, 1.0, eqLineCol)

		for i := 0; i < len(pts)-1; i++ {
			a0, a1 := pts[i], pts[i+1]
			eq0 := (1 - a0.x) * 100
			eq1 := (1 - a1.x) * 100
			d0 := a0.r - eq0
			d1 := a1.r - eq1

			fillQuad := func(x0, ar0, er0, x1, ar1, er1 float64, ahead bool) {
				quad := (&ui.Path{}).
					MoveTo(xOf(x0), yOf(ar0)).
					LineTo(xOf(x1), yOf(ar1)).
					LineTo(xOf(x1), yOf(er1)).
					LineTo(xOf(x0), yOf(er0)).
					Close()
				if ahead {
					p.FillPath(quad, aheadFill)
				} else {
					p.FillPath(quad, behindFill)
				}
			}

			if (d0 > 0 && d1 < 0) || (d0 < 0 && d1 > 0) {
				t := d0 / (d0 - d1)
				xm := a0.x + (a1.x-a0.x)*t
				rm := (1 - xm) * 100
				fillQuad(a0.x, a0.r, eq0, xm, rm, rm, d0 >= 0)
				fillQuad(xm, rm, rm, a1.x, a1.r, eq1, d1 >= 0)
			} else {
				fillQuad(a0.x, a0.r, eq0, a1.x, a1.r, eq1, d0+d1 >= 0)
			}
		}

		linePts := make([][2]float32, len(pts))
		for i, pt := range pts {
			linePts[i] = [2]float32{xOf(pt.x), yOf(pt.r)}
		}
		strokeCol := aheadStroke
		if curR < pace.EvenRemaining {
			strokeCol = behindStroke
		}
		p.StrokePolyline(linePts, 1.5, strokeCol)

		endX := xOf(curX)
		endY := yOf(curR)
		dotHalo := s.LightDark(s.RGBA(255, 255, 255, 0.85), s.RGBA(16, 20, 28, 0.85))
		p.FillPath((&ui.Path{}).Circle(endX, endY, 3.2), dotHalo)
		p.FillPath((&ui.Path{}).Circle(endX, endY, 2.1), strokeCol)
	})
}
