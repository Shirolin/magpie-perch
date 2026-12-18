package main

import (
	"fmt"
	"math"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// quotaSmartColor resolves the semantic color for a quota window.
// When showPace is true and pace was computed, it uses the 4-tier smart pacing palette
// (surplus cyan / on-track green / tight amber / hot coral); otherwise it falls back
// cleanly to the static warnThresholdPct palette.
func quotaSmartColor(w QuotaWindow, pace WindowPace, warnPct int, showPace bool) s.Color {
	if w.IsNotReadSinceReset() {
		return s.LightDark(s.RGBA(24, 28, 38, 0.56), s.RGBA(198, 210, 232, 0.62))
	}
	used := w.ClampedUsed()
	if w.Credits && used >= 100 {
		return s.LightDark(s.RGB(10, 106, 176), s.RGB(82, 186, 255))
	}
	if showPace && pace.HasPace {
		switch pace.Zone {
		case PaceHot, PaceDepleted:
			return s.LightDark(s.RGB(214, 38, 48), s.RGB(255, 96, 96))
		case PaceWarning:
			return s.LightDark(s.RGB(172, 98, 0), s.RGB(255, 186, 62))
		case PaceSurplus:
			return s.LightDark(s.RGB(6, 130, 168), s.RGB(56, 206, 240))
		default:
			return s.LightDark(s.RGB(8, 128, 76), s.RGB(52, 224, 148))
		}
	}
	return quotaBarColor(used, warnPct, w.Credits)
}

// renderPaceBar draws a GPU-accelerated capsule progress bar with an optional
// high-contrast Pace Tick showing where an even burn would land right now.
func renderPaceBar(fillPct float64, fillCol s.Color, pace WindowPace, percentMode string, showPace bool, height float32, widthAttr s.Attr) {
	if fillPct < 0 {
		fillPct = 0
	}
	if fillPct > 100 {
		fillPct = 100
	}
	tickRatio, hasTick := PaceTickRatio(pace, percentMode)
	if !showPace {
		hasTick = false
	}

	trackCol := s.LightDark(s.RGBA(0, 0, 0, 0.10), s.RGBA(255, 255, 255, 0.12))
	tickCol := s.LightDark(s.RGBA(18, 22, 32, 0.78), s.RGBA(255, 255, 255, 0.88))
	tickHalo := s.LightDark(s.RGBA(255, 255, 255, 0.65), s.RGBA(10, 14, 22, 0.70))

	ui.Box().Style(widthAttr, s.Height(s.Px(height+2))).Draw(func(p *ui.Painter, r ui.Rect) {
		if r.W <= 1 || r.H <= 1 {
			return
		}
		barY := r.Y + (r.H-height)/2
		barRect := ui.Rect{X: r.X, Y: barY, W: r.W, H: height}
		radius := height / 2

		p.Fill(barRect, trackCol, radius)
		if fillPct > 0 {
			fw := r.W * float32(fillPct/100.0)
			if fw < height && fillPct >= 1 {
				fw = height
			}
			if fw > r.W {
				fw = r.W
			}
			p.Fill(ui.Rect{X: r.X, Y: barY, W: fw, H: height}, fillCol, radius)
		}

		if hasTick {
			tx := r.X + r.W*float32(tickRatio)
			tickW := float32(1.5)
			if height <= 3 {
				tickW = 1.2
			}
			top := r.Y
			bot := r.Y + r.H
			// Subtle halo so the tick stays crisp both over empty track and bright fill.
			p.Line(tx, top, tx, bot, tickW+1.4, tickHalo)
			p.Line(tx, top, tx, bot, tickW, tickCol)
		}
	})
}

// buildClockwiseArcPath builds a smooth circular arc starting from 12 o'clock (-pi/2)
// sweeping clockwise by fraction in (0, 1].
func buildClockwiseArcPath(cx, cy, radius float32, fraction float64) *ui.Path {
	if fraction <= 0 {
		return nil
	}
	if fraction > 1 {
		fraction = 1
	}
	steps := max(8, int(math.Ceil(fraction*48)))
	path := &ui.Path{}
	startAngle := -math.Pi / 2
	sweep := fraction * 2 * math.Pi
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
	path.Cap(ui.RoundCap)
	return path
}

// renderQuotaRing draws a crisp GPU circular progress ring with centered tabular percentage,
// optional clockwise Pace Dot on the track, and a compact window label underneath.
func renderQuotaRing(w QuotaWindow, pace WindowPace, m RenderModel, size float32) {
	col := quotaSmartColor(w, pace, m.WarnThresholdPct, m.ShowPaceMarks)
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
	if !m.ShowPaceMarks || w.IsNotReadSinceReset() || w.Unlimited {
		hasTick = false
	}

	trackCol := s.LightDark(s.RGBA(0, 0, 0, 0.10), s.RGBA(255, 255, 255, 0.13))
	dotCol := s.LightDark(s.RGBA(18, 22, 32, 0.85), s.RGBA(255, 255, 255, 0.92))
	dotHalo := s.LightDark(s.RGBA(255, 255, 255, 0.85), s.RGBA(14, 18, 26, 0.90))
	labelCol := s.LightDark(s.RGBA(20, 24, 34, 0.64), s.RGBA(206, 218, 238, 0.68))

	ui.Column().Style(s.Align(s.Center), s.Gap(2), s.Width(s.Px(size+4)), s.NoShrink(true)).Children(func() {
		ui.ZStack().Style(s.Width(s.Px(size)), s.Height(s.Px(size)), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Draw(func(p *ui.Painter, r ui.Rect) {
				cx := r.X + r.W/2
				cy := r.Y + r.H/2
				strokeW := float32(3.4)
				rad := (min(r.W, r.H) - strokeW - 2) / 2
				if rad <= 2 {
					return
				}

				// Full track circle
				track := (&ui.Path{}).Circle(cx, cy, rad)
				p.StrokePath(track, strokeW, trackCol)

				// Active arc clockwise from 12 o'clock
				if fillPct > 0 {
					if arc := buildClockwiseArcPath(cx, cy, rad, fillPct/100.0); arc != nil {
						p.StrokePath(arc, strokeW, col)
					}
				}

				// Pace marker dot on track
				if hasTick {
					a := -math.Pi/2 + tickRatio*2*math.Pi
					dx := cx + rad*float32(math.Cos(a))
					dy := cy + rad*float32(math.Sin(a))
					p.FillPath((&ui.Path{}).Circle(dx, dy, 2.7), dotHalo)
					p.FillPath((&ui.Path{}).Circle(dx, dy, 1.7), dotCol)
				}
			})

			fontSize := float32(10)
			if len(centerTxt) >= 4 {
				fontSize = 9
			}
			ui.Text(centerTxt).Style(
				s.FontSize(fontSize),
				s.FontWeight(s.Semibold),
				s.FontFeatures("tnum"),
				s.TextColor(col),
			)
		})

		ui.Text(MicroWindowLabel(w.Name, m.Lang)).Style(
			s.FontSize(8.5),
			s.SingleLine(true),
			s.TextColor(labelCol),
		)
	})
}

// renderBurndownSparkline paints a Magpie-style remaining-vs-even-pace burn-down chart:
//   - dashed diagonal equilibrium line from (windowStart, 100%) -> (resetsAt, 0%)
//   - actual remaining polyline from local history snapshots (or honest 2-point chord on cold start)
//   - green shaded region when actual remaining stays above even pace, amber/red when below
//   - glowing endpoint dot at the current timestamp.
func renderBurndownSparkline(w QuotaWindow, pace WindowPace, history []HistoryPoint, now time.Time, height float32) {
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
		x float64 // [0, 1]
		r float64 // [0, 100] remaining%
	}

	var pts []normPt
	// Collect history points falling inside this cycle.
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
	// Anchor cycle start at (0, 100%) so the delta area against equilibrium reads immediately,
	// even on a cold start or fixture sample.
	if len(pts) == 0 || pts[0].x > 0.02 {
		pts = append([]normPt{{x: 0, r: 100}}, pts...)
	}
	if len(pts) == 0 || curX-pts[len(pts)-1].x > 0.005 || math.Abs(curR-pts[len(pts)-1].r) > 0.2 {
		pts = append(pts, normPt{x: curX, r: curR})
	}

	eqLineCol := s.LightDark(s.RGBA(30, 50, 82, 0.28), s.RGBA(140, 175, 220, 0.34))
	aheadFill := s.LightDark(s.RGBA(12, 160, 96, 0.20), s.RGBA(48, 210, 140, 0.22))
	behindFill := s.LightDark(s.RGBA(218, 92, 24, 0.24), s.RGBA(240, 134, 48, 0.28))
	aheadStroke := s.LightDark(s.RGB(10, 138, 96), s.RGB(64, 214, 158))
	behindStroke := s.LightDark(s.RGB(206, 90, 18), s.RGB(250, 156, 66))
	if pace.Zone == PaceHot {
		behindFill = s.LightDark(s.RGBA(214, 46, 56, 0.24), s.RGBA(255, 86, 86, 0.28))
		behindStroke = s.LightDark(s.RGB(214, 38, 48), s.RGB(255, 98, 98))
	}
	if pace.Zone == PaceSurplus {
		aheadStroke = s.LightDark(s.RGB(6, 130, 168), s.RGB(56, 206, 240))
		aheadFill = s.LightDark(s.RGBA(6, 130, 168, 0.18), s.RGBA(56, 206, 240, 0.22))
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

		// 1. Dashed equilibrium diagonal: (0, 100%) -> (1, 0%)
		eqPath := (&ui.Path{}).
			MoveTo(xOf(0), yOf(100)).
			LineTo(xOf(1), yOf(0)).
			Dash(0, 3, 3)
		p.StrokePath(eqPath, 1.0, eqLineCol)

		// 2. Per-segment shaded delta polygons between actual curve and equilibrium line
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

			// Handle segment crossing the equilibrium line cleanly by splitting at the zero-crossing.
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

		// 3. Actual remaining polyline
		linePts := make([][2]float32, len(pts))
		for i, pt := range pts {
			linePts[i] = [2]float32{xOf(pt.x), yOf(pt.r)}
		}
		strokeCol := aheadStroke
		if curR < pace.EvenRemaining {
			strokeCol = behindStroke
		}
		p.StrokePolyline(linePts, 1.6, strokeCol)

		// 4. Current live endpoint marker
		endX := xOf(curX)
		endY := yOf(curR)
		p.FillPath((&ui.Path{}).Circle(endX, endY, 2.5), strokeCol)
	})
}
