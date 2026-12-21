package main

import (
	"fmt"
	"math"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type notchCallbacks struct {
	OnPointer func(ui.PointerEvent)
	Menu      func(*ui.Menu)
}

type notchPalette struct {
	pill, edge, restEdge     s.Color
	card, cardLine, cardRule s.Color
	hole, bar, track         s.Color
	ample, watch, crit       s.Color
	ink, ink2, ink3, inkDim  s.Color
}

func notchPal() notchPalette {
	return notchPalette{
		pill:     s.LightDark(s.Hex("#f5f5f7"), s.Hex("#000000")),
		edge:     s.LightDark(s.Hex("#d2d2d7"), s.Hex("#2e2e2e")),
		restEdge: s.LightDark(s.Hex("#86868b"), s.Hex("#5c5c5c")),
		card:     s.LightDark(s.Hex("#ffffff"), s.Hex("#0a0a0a")),
		cardLine: s.LightDark(s.Hex("#e4e4e8"), s.Hex("#242424")),
		cardRule: s.LightDark(s.Hex("#e8e8ec"), s.Hex("#1e1e1e")),
		hole:     s.LightDark(s.Hex("#ffffff"), s.Hex("#2a2a2a")),
		bar:      s.LightDark(s.RGBA(0, 0, 0, 0.15), s.Hex("#2d2d2d")),
		track:    s.LightDark(s.RGBA(0, 0, 0, 0.16), s.Hex("#303030")),
		ample:    s.LightDark(s.Hex("#00A356"), s.Hex("#00FF88")),
		watch:    s.LightDark(s.Hex("#B08800"), s.Hex("#F2FF00")),
		crit:     s.Hex("#FF3F00"),
		ink:      s.LightDark(s.Hex("#1d1d1f"), s.Hex("#ffffff")),
		ink2:     s.LightDark(s.Hex("#1d1d1f"), s.Hex("#e8e8ea")),
		ink3:     s.LightDark(s.Hex("#3c3c43"), s.Hex("#c8c8c8")),
		inkDim:   s.LightDark(s.Hex("#6b6b6b"), s.Hex("#808080")),
	}
}

// notchPaletteFor applies the user's border colour and opacity to the notch
// palette (codenotch's border thickness/opacity/colour settings).
func notchPaletteFor(snap NotchSnapshot) notchPalette {
	pal := notchPal()
	if r, g, b, ok := parseHexRGB(snap.BorderColor); ok {
		alpha := clamp01f(snap.BorderAlpha)
		pal.edge = s.RGB(r, g, b).Alpha(alpha)
		restA := alpha * 1.25
		if restA > 1 {
			restA = 1
		}
		pal.restEdge = s.RGB(r, g, b).Alpha(restA)
	}
	return pal
}

func (p notchPalette) band(b int) s.Color {
	switch b {
	case 1:
		return p.watch
	case 2:
		return p.crit
	default:
		return p.ample
	}
}

// notchToneSpec is the notch's colour transition configuration, mirroring
// codenotch's colorTransition + watch/critical limits (resolved to 0..1).
type notchToneSpec struct {
	Ramp        bool
	Watch, Crit float64
}

func resolveNotchToneSpec(transition string, watchPct, critPct, warnPct int) notchToneSpec {
	if watchPct <= 0 {
		watchPct = warnPct
	}
	if watchPct <= 0 {
		watchPct = 80
	}
	if watchPct < 1 {
		watchPct = 1
	} else if watchPct > 95 {
		watchPct = 95
	}
	if critPct <= 0 {
		critPct = 100
	}
	if critPct < 1 {
		critPct = 1
	} else if critPct > 100 {
		critPct = 100
	}
	if critPct <= watchPct {
		critPct = watchPct + 1
		if critPct > 100 {
			critPct = 100
			watchPct = 99
		}
	}
	return notchToneSpec{
		Ramp:  normalizeNotchColorTransition(transition) == "ramp",
		Watch: float64(watchPct) / 100,
		Crit:  float64(critPct) / 100,
	}
}

func notchLerpRGB(a, b [3]uint8, t float64) (uint8, uint8, uint8) {
	if t < 0 {
		t = 0
	} else if t > 1 {
		t = 1
	}
	ch := func(x, y uint8) uint8 {
		return uint8(math.Round(float64(x) + (float64(y)-float64(x))*t))
	}
	return ch(a[0], b[0]), ch(a[1], b[1]), ch(a[2], b[2])
}

func notchRampRGB(used float64, watch float64, ample, watchC, critC [3]uint8) (uint8, uint8, uint8) {
	if used < watch {
		if watch <= 0 {
			return watchC[0], watchC[1], watchC[2]
		}
		return notchLerpRGB(ample, watchC, used/watch)
	}
	return notchLerpRGB(watchC, critC, (used-watch)/(1-watch))
}

// notchToneColor colours a meter by how much of the window is spent: either
// hard steps at the watch/critical limits, or codenotch's continuous ramp from
// ample to watch at the watch limit and on to critical at 100%.
func notchToneColor(used float64, spec notchToneSpec, pal notchPalette) s.Color {
	if used < 0 {
		used = 0
	} else if used > 1 {
		used = 1
	}
	if !spec.Ramp {
		switch {
		case used >= spec.Crit:
			return pal.crit
		case used >= spec.Watch:
			return pal.watch
		default:
			return pal.ample
		}
	}
	// Palette values: light ample #00A356 / watch #B08800 / crit #FF3F00,
	// dark ample #00FF88 / watch #F2FF00 / crit #FF3F00.
	lr, lg, lb := notchRampRGB(used, spec.Watch, [3]uint8{0x00, 0xA3, 0x56}, [3]uint8{0xB0, 0x88, 0x00}, [3]uint8{0xFF, 0x3F, 0x00})
	dr, dg, db := notchRampRGB(used, spec.Watch, [3]uint8{0x00, 0xFF, 0x88}, [3]uint8{0xF2, 0xFF, 0x00}, [3]uint8{0xFF, 0x3F, 0x00})
	return s.LightDark(s.RGB(lr, lg, lb), s.RGB(dr, dg, db))
}

// restPalette picks the folded rest pill's fill and outline. When the backdrop
// probe knows what is behind it, the pill takes whichever of codenotch's two
// rest palettes stands out there; otherwise the theme palette is kept.
func (p notchPalette) restPalette(behindKnown, behindDark bool) (pill, edge s.Color) {
	if behindKnown {
		if behindDark {
			return s.Hex("#f5f5f7"), s.Hex("#86868b")
		}
		return s.Hex("#000000"), s.Hex("#5c5c5c")
	}
	return p.pill, p.restEdge
}

// notchAAHalo maps the border anti-aliasing tier to an outer feather drawn
// behind the crisp contour stroke (mygo always renders the contour as vectors,
// so codenotch's vector tier is the plain stroke).
func notchAAHalo(aa string) (extra, alpha float32) {
	switch normalizeNotchAA(aa) {
	case "off", "vector":
		return 0, 0
	case "subpixel":
		return 0.7, 0.45
	case "ssaa8x":
		return 1.8, 0.34
	case "ultra":
		return 2.6, 0.42
	default: // ssaa 4x
		return 1.0, 0.26
	}
}

// notchEdgeHalo paints the soft outer feather for the current AA tier; call it
// before filling the shape so the feather only shows on the outside.
func notchEdgeHalo(p *ui.Painter, path *ui.Path, col s.Color, aa string, round bool, alpha, width float32) {
	if width <= 0 {
		return
	}
	hw, ha := notchAAHalo(aa)
	if hw <= 0 || alpha <= 0 {
		return
	}
	if round {
		path = path.Cap(ui.RoundCap)
	}
	p.StrokePath(path, width+hw, col.Alpha(ha*alpha))
}

func notchEdgeStroke(p *ui.Painter, path *ui.Path, col s.Color, round bool, alpha, width float32) {
	if width <= 0 || alpha <= 0 {
		return
	}
	if round {
		path = path.Cap(ui.RoundCap)
	}
	if alpha < 1 {
		col = col.Alpha(alpha)
	}
	p.StrokePath(path, width, col)
}

func renderNotchView(rt *notchRuntime, cb notchCallbacks) {
	ctx := ui.Current()
	ctx.Root().Style(s.Background(s.Transparent), s.Width(s.Fill), s.Height(s.Fill))
	root := ui.ZStack().Style(
		s.Width(s.Fill), s.Height(s.Fill), s.Background(s.Transparent),
	).OnPointer(cb.OnPointer)
	if cb.Menu != nil {
		root.ContextMenu(cb.Menu)
	}
	root.Children(func() {
		ui.Dynamic(func() {
			renderNotchContent(rt, rt.sig.Get())
		})
	})
}

func renderNotchContent(rt *notchRuntime, snap NotchSnapshot) {
	scale := snap.Scale
	if scale <= 0 {
		scale = 1
	}
	if scale == 1 {
		renderNotchContentBase(rt, snap)
		return
	}
	W, H := float32(snap.Width), float32(snap.Height)
	ui.Box().Style(
		s.Position(s.Absolute), s.Left(s.Px(0)), s.Top(s.Px(0)),
		s.Width(s.Px(W)), s.Height(s.Px(H)),
		s.Scale(scale), s.Origin(0, 0),
	).Children(func() {
		renderNotchContentBase(rt, snap)
	})
}

// liveNotchSnap returns the most recent snapshot for Draw callbacks; animation
// frames repaint with it without rebuilding the view tree.
func (rt *notchRuntime) liveNotchSnap(fallback NotchSnapshot) NotchSnapshot {
	if rt != nil && rt.hasSnap {
		return rt.lastSnap
	}
	return fallback
}

// liveCellScale reads a cell's current hover/press spring for style bindings.
func (rt *notchRuntime) liveCellScale(i int) float32 {
	if rt == nil {
		return 1
	}
	if rt.animSig != nil {
		rt.animSig.Get()
	}
	if i >= 0 && i < len(rt.cellScale) && rt.cellScale[i] > 0.2 {
		return rt.cellScale[i]
	}
	return 1
}

func renderNotchContentBase(rt *notchRuntime, snap NotchSnapshot) {
	W, H := float32(snap.Width), float32(snap.Height)
	pal := notchPaletteFor(snap)

	// Background chrome: pill/fillets/tail/grip or the folded rest pill.
	ui.Box().Style(
		s.Position(s.Absolute), s.Left(s.Px(0)), s.Top(s.Px(0)),
		s.Width(s.Px(W)), s.Height(s.Px(H)),
	).Draw(func(p *ui.Painter, r ui.Rect) {
		live := rt.liveNotchSnap(snap)
		drawNotchChrome(p, live, notchPaletteFor(live))
	})

	foldT := clamp01f(snap.FoldT)
	if foldT > 0.001 {

		// Rings + percentage under each ring.
		n := len(snap.Cells)
		pillLen, centers := NotchPillLayoutFor(snap.Edge, n)
		pillDepth := notchPillDepthFor(snap.Edge)
		vertical := NotchEdgeIsVertical(snap.Edge)
		center := float32(notchLong)/2 - snap.DragShift
		baseLenP := lerpf(notchRestLen, pillLen, foldT)
		baseDepthP := lerpf(notchRestDepth, pillDepth, foldT)
		pillCenter, pillLenDraw, pillDepthDraw, gripAlongDraw := notchPillDrawGeom(snap, baseLenP, baseDepthP)
		if !snap.Dragging {
			gripAlongDraw = notchGripAlong(pillLen)
		}

		// Hand cursor over the clickable pill (rings refresh on click); a closed
		// hand everywhere while the notch is being carried.
		if snap.Dragging {
			ui.Box().Style(
				s.Position(s.Absolute), s.Left(s.Px(0)), s.Top(s.Px(0)),
				s.Width(s.Px(W)), s.Height(s.Px(H)), s.Cursor(s.CursorGrabbing),
			)
		} else if foldT > 0.3 {
			x0, y0 := notchLocal(snap.Edge, snap.Width, snap.Height, 0, pillCenter-pillLenDraw/2)
			x1, y1 := notchLocal(snap.Edge, snap.Width, snap.Height, pillDepthDraw, pillCenter+pillLenDraw/2)
			left, top := min(x0, x1), min(y0, y1)
			ui.Box().Style(
				s.Position(s.Absolute), s.Left(s.Px(left)), s.Top(s.Px(top)),
				s.Width(s.Px(float32(math.Abs(float64(x1-x0))))), s.Height(s.Px(float32(math.Abs(float64(y1-y0))))),
				s.Cursor(s.CursorPointer),
			)
		}

		// Open-hand cursor over the six-dot carry grip (closed hand while carried).
		if foldT > 0.86 {
			gx, gy := notchLocal(snap.Edge, snap.Width, snap.Height, pillDepth/2, gripAlongDraw)
			gr := float32(notchGripHot)
			cur := s.CursorGrab
			if snap.Dragging {
				cur = s.CursorGrabbing
			}
			ui.Box().Style(
				s.Position(s.Absolute), s.Left(s.Px(gx-gr)), s.Top(s.Px(gy-gr)),
				s.Width(s.Px(2*gr)), s.Height(s.Px(2*gr)), s.Cursor(cur),
			)
		}

		cellF := notchCellScaleFor(snap.Edge, n)
		halfLen := pillLenDraw / 2
		depthP := pillDepthDraw
		reveal := clamp01f((depthP - 8) / 24)
		for i, cell := range snap.Cells {
			alpha := float32(1)
			if foldT < 0.999 {
				start := float32(i) * notchCellStagger
				alpha = clamp01f((foldT-start)/notchCellFade) * reveal
			}
			if alpha <= 0.01 {
				continue
			}
			along := centers[i] - snap.DragShift
			diff := along - center
			if float32(math.Abs(float64(diff))) > halfLen-2 {
				continue
			}
			// Soft-clip the ring (and its label on side edges) to the shrinking pill ends while folding.
			lo := diff - 22*cellF - 2
			hi := diff + 22*cellF + 2
			if vertical {
				pdy := diff + notchPctShift*cellF
				if pdy+9*cellF > hi {
					hi = pdy + 9*cellF
				}
				if pdy-9*cellF < lo {
					lo = pdy - 9*cellF
				}
			}
			ext := hi
			if -lo > ext {
				ext = -lo
			}
			if over := ext - halfLen; over > 0 {
				alpha *= clamp01f(1 - over/8)
			}
			if alpha <= 0.01 {
				continue
			}
			slide := -(1 - alpha) * 10
			ringD, pctD := notchCellDepths(snap.Edge, cellF, slide)
			rx, ry := notchLocal(snap.Edge, snap.Width, snap.Height, ringD, along)
			pctAlong := along
			if vertical {
				pctAlong += notchPctShift * cellF
			}
			px, py := notchLocal(snap.Edge, snap.Width, snap.Height, pctD, pctAlong)
			drawNotchCell(rt, i, cell, rx, ry, px, py, cellF, alpha, pal, snap.WeeklyRing, snap.WeeklyDash)
		}

		// Hover card.
		if snap.CardVisible && snap.Hover >= 0 && foldT > 0.9 {
			drawNotchCard(rt, snap, pal)
		}
	}
	if snap.Alert != nil {
		drawNotchResetAlert(snap, pal)
	}
}

// notchGlyphEl renders a provider's logo (themed) or its letter fallback.
func notchGlyphEl(icon *providerIconAsset, glyph string, size float32, color s.Color) ui.Element {
	if icon != nil {
		switch {
		case icon.svg != nil && icon.mono:
			return ui.Icon(icon.svg).Style(
				s.Width(s.Px(size)), s.Height(s.Px(size)), s.NoShrink(true), s.TextColor(color),
			)
		case icon.svg != nil:
			return ui.Image(icon.svg).Style(
				s.Width(s.Px(size)), s.Height(s.Px(size)), s.NoShrink(true), s.Radius(size*0.24),
			)
		case icon.bitmap != nil:
			return ui.Image(icon.bitmap).Style(
				s.Width(s.Px(size)), s.Height(s.Px(size)), s.NoShrink(true), s.Radius(size*0.24),
			)
		}
	}
	if glyph == "" {
		glyph = "?"
	}
	return ui.Text(glyph).Style(
		s.FontSize(size*0.82), s.FontWeight(s.Bold), s.SingleLine(true), s.TextColor(color),
	)
}

func notchTurningArcPath(cx, cy, radius, frac, phase float32) *ui.Path {
	steps := max(6, int(math.Ceil(float64(frac*48))))
	path := &ui.Path{}
	start := -math.Pi/2 + float64(phase)*2*math.Pi
	sweep := float64(frac) * 2 * math.Pi
	for i := 0; i <= steps; i++ {
		a := start + sweep*(float64(i)/float64(steps))
		x := cx + radius*float32(math.Cos(a))
		y := cy + radius*float32(math.Sin(a))
		if i == 0 {
			path.MoveTo(x, y)
		} else {
			path.LineTo(x, y)
		}
	}
	return path
}

// notchDashedArcPath draws butt-capped 4-on/2-off ticks along the circular sweep
// from 12 o'clock, like codenotch's dashedArc for the weekly ring.
func notchDashedArcPath(cx, cy, radius, dashOn, dashOff float32, frac float64) *ui.Path {
	if radius <= 0 || frac <= 0 {
		return nil
	}
	total := 2 * math.Pi * float64(radius) * math.Min(frac, 1)
	if total <= 0 {
		return nil
	}
	on, off := float64(dashOn), float64(dashOff)
	path := &ui.Path{}
	for pos := 0.0; pos < total-0.01; pos += on + off {
		d := math.Min(on, total-pos)
		a0 := -math.Pi/2 + pos/float64(radius)
		a1 := a0 + d/float64(radius)
		steps := max(2, int(math.Ceil(d/3)))
		for i := 0; i <= steps; i++ {
			a := a0 + (a1-a0)*float64(i)/float64(steps)
			x := cx + radius*float32(math.Cos(a))
			y := cy + radius*float32(math.Sin(a))
			if i == 0 {
				path.MoveTo(x, y)
			} else {
				path.LineTo(x, y)
			}
		}
	}
	return path
}

func drawNotchCell(rt *notchRuntime, index int, cell notchCell, rx, ry, px, py, scale, alpha float32, pal notchPalette, weeklyRing string, weeklyDashed bool) {
	staleDim := float32(1)
	if cell.Stale {
		staleDim = 0.55
	}
	glyphDim := staleDim
	if cell.Exhausted {
		glyphDim *= 0.55
	}
	// The drawing box is wider than the 44 ring so the outside weekly ring (r31
	// in the 56 design box) is not clipped; kk keeps the ring's own 44/56 scale.
	const ringBox = 52.0
	boxSize := float32(ringBox) * scale
	ui.ZStack().Style(
		s.Position(s.Absolute), s.Left(s.Px(rx-boxSize/2)), s.Top(s.Px(ry-boxSize/2)),
		s.Width(s.Px(boxSize)), s.Height(s.Px(boxSize)),
		s.Align(s.Center), s.Justify(s.Center), s.Opacity(alpha),
		s.Dynamic(func() s.Attr { return s.Scale(rt.liveCellScale(index)) }),
	).Children(func() {
		ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Draw(func(p *ui.Painter, r ui.Rect) {
			now := p.Now()
			kk := float32(notchRing) * scale / 56
			if kk <= 0 {
				return
			}
			// Press squeeze (codenotch pressIn) plays on the ring from the frame
			// clock, so it never rebuilds the view while the refresh turn runs.
			if !cell.RefreshAt.IsZero() {
				if elapsed := now.Sub(cell.RefreshAt); elapsed >= 0 && elapsed < notchPressPulseDur {
					kk *= notchPressPulseScale(float32(elapsed) / float32(notchPressPulseDur))
				}
			}
			cx, cy := r.X+r.W/2, r.Y+r.H/2
			stroke := 5 * kk
			rad := 25 * kk
			fill := clampFloat(cell.Pct, 0, 1)
			tick := float64(cell.PaceTick)
			drawDef := cell.HasPace && cell.PaceDef && (cell.PaceZone == PaceHot || cell.PaceZone == PaceWarning)
			defCol := paceDeficitFillColor(cell.PaceZone)
			// Inner hole keeps the centre a touch lighter than the black pill.
			p.FillPath((&ui.Path{}).Circle(cx, cy, 22*kk), pal.hole)
			// Main track and main reading arc (r25 / stroke 5 of the 56 design box).
			p.StrokePath((&ui.Path{}).Circle(cx, cy, rad), stroke, pal.track.Alpha(staleDim))
			// Remaining mode: the pace tick sits ahead of the fill when burning too fast.
			if drawDef && !cell.PaceUsed && tick > fill+0.02 {
				if path := buildClockwiseArcRangePath(cx, cy, rad, fill, tick, false); path != nil {
					p.StrokePath(path, stroke, defCol)
				}
			}
			if cell.HasReading && cell.Pct > 0 {
				// Refreshing turns the reading arc itself one full turn (codenotch turnReading).
				// The turn is drawn from the frame clock and repaints only this drawing,
				// so it stays smooth without rebuilding the view from the poll ticker.
				if !cell.RefreshAt.IsZero() && now.Sub(cell.RefreshAt) < notchTurnDur {
					elapsed := now.Sub(cell.RefreshAt)
					if elapsed < 0 {
						elapsed = 0
					}
					t := float32(elapsed) / float32(notchTurnDur)
					phase := cubicBezierEase(t, 0.32, 0, 0.14, 1)
					path := notchTurningArcPath(cx, cy, rad, float32(fill), phase)
					p.StrokePath(path.Cap(ui.RoundCap), stroke, cell.Tone.Alpha(staleDim))
					p.AnimationFrame()
				} else if path := buildClockwiseArcRangePath(cx, cy, rad, 0, fill, true); path != nil {
					p.StrokePath(path.Cap(ui.RoundCap), stroke, cell.Tone.Alpha(staleDim))
				}
			}
			// Used mode: the overshoot from the pace tick to the fill is tinted.
			if drawDef && cell.PaceUsed && fill > tick+0.02 {
				if path := buildClockwiseArcRangePath(cx, cy, rad, tick, fill, false); path != nil {
					p.StrokePath(path, stroke, defCol)
				}
			}
			// Weekly (second) window: thinner ring at r31 outside or r16 inside.
			if weeklyRing != "off" && cell.HasSecond && cell.SecondPct > 0 {
				r := 16
				if weeklyRing == "outside" {
					r = 31
				}
				rr := float32(r) * kk
				ws := 2.4 * kk
				if weeklyDashed {
					if path := notchDashedArcPath(cx, cy, rr, 4*kk, 2*kk, 1); path != nil {
						p.StrokePath(path, ws, pal.track.Alpha(0.7*staleDim))
					}
					if path := notchDashedArcPath(cx, cy, rr, 4*kk, 2*kk, cell.SecondPct); path != nil {
						p.StrokePath(path, ws, cell.SecondTone.Alpha(0.85*staleDim))
					}
				} else {
					p.StrokePath((&ui.Path{}).Circle(cx, cy, rr), ws, pal.track.Alpha(0.7*staleDim))
					if path := buildClockwiseArcRangePath(cx, cy, rr, 0, clampFloat(cell.SecondPct, 0, 1), true); path != nil {
						p.StrokePath(path.Cap(ui.RoundCap), ws, cell.SecondTone.Alpha(0.85*staleDim))
					}
				}
			}
			// Pace tick dot on the main ring.
			if cell.HasPace {
				a := -math.Pi/2 + float64(cell.PaceTick)*2*math.Pi
				dx := cx + rad*float32(math.Cos(a))
				dy := cy + rad*float32(math.Sin(a))
				dotR := float32(1.7)
				if cell.PaceZone == PaceHot || cell.PaceZone == PaceSurplus {
					dotR = 2.0
				}
				p.FillPath((&ui.Path{}).Circle(dx, dy, dotR+0.8), pal.pill)
				p.FillPath((&ui.Path{}).Circle(dx, dy, dotR), paceTickColor(cell.PaceZone))
			}
		})
		// Provider mark inside the ring (dims with a stale or exhausted reading).
		ui.ZStack().Style(
			s.Position(s.Absolute), s.Left(s.Px(0)), s.Top(s.Px(0)),
			s.Width(s.Fill), s.Height(s.Fill),
			s.Align(s.Center), s.Justify(s.Center), s.Opacity(glyphDim),
		).Children(func() {
			notchGlyphEl(cell.Icon, cell.Glyph, notchRingGlyph*scale, pal.ink2)
		})
	})
	// Percentage under the ring.
	ui.ZStack().Style(
		s.Position(s.Absolute), s.Left(s.Px(px-32)), s.Top(s.Px(py-9*scale)),
		s.Width(s.Px(64)), s.Height(s.Px(18*scale)),
		s.Align(s.Center), s.Justify(s.Center), s.Opacity(alpha*staleDim),
		s.Dynamic(func() s.Attr { return s.Scale(rt.liveCellScale(index)) }),
	).Children(func() {
		ui.Text(cell.PctText).Style(
			s.FontSize(15*scale), s.FontWeight(s.Semibold), s.FontFeatures("tnum"),
			s.TextColor(pal.ink), s.SingleLine(true),
		)
	})
}

func notchGroupHeading(pool string) string {
	pool = strings.TrimSpace(pool)
	if pool == "" {
		return ""
	}
	r := []rune(pool)
	if r[0] >= 'a' && r[0] <= 'z' {
		r[0] -= 'a' - 'A'
	}
	return string(r)
}

func drawNotchCard(rt *notchRuntime, snap NotchSnapshot, pal notchPalette) {
	// Lay the card out at its target ring; the animated glide is a paint-time
	// translate driven by rt.animSig so sliding the card never rebuilds its rows.
	targetTop, targetSize := notchStaticCardGeom(snap)
	rect := notchCardRectFor(snap, targetTop, targetSize)
	card := snap.Card
	ui.Column().Style(
		s.Position(s.Absolute), s.Left(s.Px(float32(rect.X))), s.Top(s.Px(float32(rect.Y))),
		s.Width(s.Px(float32(rect.Width))), s.Height(s.Px(float32(rect.Height))),
		s.Padding(notchCardPad),
		s.Background(pal.card), s.Radius(notchCardRadius),
		s.Dynamic(func() s.Attr {
			if rt == nil {
				return s.Translate(0, 0)
			}
			if rt.animSig != nil {
				rt.animSig.Get()
			}
			live := rt.liveNotchSnap(snap)
			cur := notchCardRect(live)
			return s.Translate(float32(cur.X-rect.X), float32(cur.Y-rect.Y))
		}),
	).Children(func() {
		ui.Box().Style(s.Width(s.Fill), s.Padding(0, 0, 4, 0)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
				notchGlyphEl(card.Icon, card.Glyph, 16, pal.ink2)
				ui.Text(card.Title).Style(
					s.FontSize(14), s.FontWeight(s.Bold), s.TextColor(pal.ink), s.SingleLine(true),
				)
			})
		})
		if strings.TrimSpace(card.Subtitle) != "" {
			ui.Box().Style(s.Width(s.Fill), s.Padding(0, 0, 10, 0)).Children(func() {
				ui.Text(card.Subtitle).Style(
					s.FontSize(11), s.TextColor(pal.inkDim), s.SingleLine(true),
				)
			})
		}
		if strings.TrimSpace(card.Stale) != "" {
			ui.Box().Style(s.Width(s.Fill), s.Padding(0, 0, 10, 0)).Children(func() {
				ui.Text(card.Stale).Style(
					s.FontSize(11), s.TextColor(pal.inkDim), s.SingleLine(true),
				)
			})
		}
		if strings.TrimSpace(card.Error) != "" {
			ui.Box().Style(s.Width(s.Fill), s.Padding(0, 0, 10, 0)).Children(func() {
				ui.Column().Style(s.Width(s.Fill)).Children(func() {
					ui.Text(card.Error).Style(s.FontSize(11), s.TextColor(pal.crit))
					ui.Box().Style(s.Width(s.Fill), s.Padding(2, 0, 0, 0)).Children(func() {
						ui.Text(tr(snap.Lang, "点击卡片重试", "Click card to retry")).Style(
							s.FontSize(11), s.FontWeight(s.Semibold), s.TextColor(accentColor(snap.Accent)), s.SingleLine(true),
						)
					})
				})
			})
		}
		for _, note := range card.Notes {
			if strings.TrimSpace(note) == "" {
				continue
			}
			ui.Box().Style(s.Width(s.Fill), s.Padding(6, 0, 0, 0)).Children(func() {
				ui.Text(note).Style(s.FontSize(12), s.TextColor(pal.ink3))
			})
		}
		if len(card.Windows) > 0 {
			drawNotchCardWindows(card.Windows, pal)
		}
		if strings.TrimSpace(card.Notice) != "" {
			ui.Box().Style(s.Width(s.Fill), s.Padding(10, 0, 0, 0)).Children(func() {
				ui.Text(card.Notice).Style(
					s.FontSize(11), s.FontWeight(s.Semibold), s.TextColor(pal.crit),
				)
			})
		}
	})
}

// drawNotchCardWindows lays out window rows, wrapping rows that share a pool in
// a bordered group box with its own heading (codenotch's .g-head / .g-box).
func drawNotchCardWindows(rows []notchCardWindow, pal notchPalette) {
	innerBarW := float32(notchCardW - 2*notchCardPad)
	for i := 0; i < len(rows); {
		grp := rows[i].Group
		j := i
		for j < len(rows) && rows[j].Group == grp {
			j++
		}
		if grp == "" {
			for _, row := range rows[i:j] {
				drawNotchCardRow(row, pal, innerBarW)
			}
		} else {
			seg := rows[i:j]
			ui.Column().Style(s.Width(s.Fill)).Children(func() {
				ui.Box().Style(s.Width(s.Fill), s.Padding(12, 0, 0, 0)).Children(func() {
					ui.Text(notchGroupHeading(grp)).Style(
						s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(pal.ink2), s.SingleLine(true),
					)
				})
				ui.Box().Style(s.Width(s.Fill), s.Padding(6, 0, 0, 0)).Children(func() {
					ui.Column().Style(
						s.Width(s.Fill), s.Padding(0, 10, 8, 10),
						s.BorderWidth(1), s.BorderColor(pal.cardLine), s.Radius(10),
					).Children(func() {
						for _, row := range seg {
							// Inside the box: 1px border each side + 10px horizontal padding.
							drawNotchCardRow(row, pal, innerBarW-22)
						}
					})
				})
			})
		}
		i = j
	}
}

func drawNotchCardRow(row notchCardWindow, pal notchPalette, barW float32) {
	ui.Box().Style(s.Width(s.Fill), s.Padding(10, 0, 0, 0)).Children(func() {
		ui.Column().Style(s.Width(s.Fill)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8)).Children(func() {
				ui.Text(row.Label).Style(
					s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(pal.ink2), s.SingleLine(true),
				)
				if strings.TrimSpace(row.ResetText) != "" {
					ui.Text(row.ResetText).Style(s.FontSize(11), s.TextColor(pal.inkDim), s.SingleLine(true))
				}
			})
			if row.HasBar {
				frac := clamp01f(float32(row.Pct))
				ui.Box().Style(s.Width(s.Fill), s.Padding(6, 0, 4, 0)).Children(func() {
					ui.ZStack().Style(
						s.Width(s.Fill), s.Height(s.Px(4)), s.Background(pal.bar), s.Radius(2),
					).Children(func() {
						if frac > 0 {
							ui.Box().Style(
								s.Position(s.Absolute), s.Left(s.Px(0)), s.Top(s.Px(0)),
								s.Width(s.Px(barW*frac)), s.Height(s.Px(4)),
								s.Background(row.Tone), s.Radius(2),
							)
						}
					})
				})
				if strings.TrimSpace(row.UsedText) != "" {
					ui.Text(row.UsedText).Style(s.FontSize(11), s.TextColor(pal.inkDim), s.SingleLine(true))
				}
			} else if txt := strings.TrimSpace(row.PctText); txt != "" {
				ui.Box().Style(s.Width(s.Fill), s.Padding(2, 0, 0, 0)).Children(func() {
					ui.Text(txt).Style(
						s.FontSize(11), s.TextColor(pal.inkDim),
						s.FontFeatures("tnum"), s.SingleLine(true),
					)
				})
			}
		})
	})
}

// --- vector chrome ---

func arcPoints(cx, cy, r, a0, a1 float32, steps int) [][2]float32 {
	out := make([][2]float32, 0, steps+1)
	for i := 0; i <= steps; i++ {
		a := a0 + (a1-a0)*float32(i)/float32(steps)
		out = append(out, [2]float32{cx + r*float32(math.Cos(float64(a))), cy + r*float32(math.Sin(float64(a)))})
	}
	return out
}

// roundedPillLocal builds a pill path in window coordinates from notch-local parameters.
// The edge-side corners (depth 0) are square; the inner corners (depth = depth) are rounded.
func notchPillPath(edge string, W, H int, center, length, depth, radius float32) *ui.Path {
	d0 := float32(0)
	d1 := depth
	s0 := center - length/2
	s1 := center + length/2
	if radius > depth {
		radius = depth
	}
	if radius > length/2 {
		radius = length / 2
	}
	path := &ui.Path{}
	add := func(d, a float32, first bool) {
		x, y := notchLocal(edge, W, H, d, a)
		if first {
			path.MoveTo(x, y)
		} else {
			path.LineTo(x, y)
		}
	}
	const k = 0.5522848
	add(d0, s0, true)
	add(d1-radius, s0, false)
	// inner corner at (d1, s0): from (d1-radius, s0) to (d1, s0+radius)
	{
		c1x, c1y := notchLocal(edge, W, H, d1-radius+radius*k, s0)
		c2x, c2y := notchLocal(edge, W, H, d1, s0+radius-radius*k)
		x2, y2 := notchLocal(edge, W, H, d1, s0+radius)
		path.CubeTo(c1x, c1y, c2x, c2y, x2, y2)
	}
	add(d1, s1-radius, false)
	// inner corner at (d1, s1): from (d1, s1-radius) to (d1-radius, s1)
	{
		c1x, c1y := notchLocal(edge, W, H, d1, s1-radius+radius*k)
		c2x, c2y := notchLocal(edge, W, H, d1-radius+radius*k, s1)
		x2, y2 := notchLocal(edge, W, H, d1-radius, s1)
		path.CubeTo(c1x, c1y, c2x, c2y, x2, y2)
	}
	add(d0, s1, false)
	path.Close()
	return path
}

// notchFilletPath builds the concave fillet at one end of the pill.
// startEnd=true is the smaller-along end (before the pill), false the larger end.
func notchFilletPath(edge string, W, H int, s0, R float32, startEnd bool) (*ui.Path, *ui.Path) {
	// Local coordinates: depth d in [0,R], along s in [s0-R, s0] (start) or [s0, s0+R] (end).
	// Filled region sits between the screen edge and the concave arc.
	var fill, arc *ui.Path
	toWin := func(d, a float32) (float32, float32) { return notchLocal(edge, W, H, d, a) }
	n := 16
	points := make([][2]float32, 0, n+1)
	if startEnd {
		// circle centre (R, s0-R): arc from (0, s0-R) to (R, s0)
		cx, cy := R, s0-R
		for _, p := range arcPoints(cx, cy, R, float32(math.Pi), float32(math.Pi/2), n) {
			points = append(points, [2]float32{p[0], p[1]})
		}
	} else {
		// circle centre (R, s0+R): arc from (0, s0+R) to (R, s0)
		cx, cy := R, s0+R
		for _, p := range arcPoints(cx, cy, R, -float32(math.Pi), -float32(math.Pi/2), n) {
			points = append(points, [2]float32{p[0], p[1]})
		}
	}
	// arc path (stroke)
	arc = &ui.Path{}
	for i, pt := range points {
		x, y := toWin(pt[0], pt[1])
		if i == 0 {
			arc.MoveTo(x, y)
		} else {
			arc.LineTo(x, y)
		}
	}
	// fill path: edge point -> arc -> back along pill end to edge
	fill = &ui.Path{}
	edgeAlong := s0 - R
	if !startEnd {
		edgeAlong = s0 + R
	}
	ex, ey := toWin(0, edgeAlong)
	fill.MoveTo(ex, ey)
	for _, pt := range points {
		x, y := toWin(pt[0], pt[1])
		fill.LineTo(x, y)
	}
	// Extend the fill half a stroke width into the pill body so the fillet fill covers
	// the pill's end stroke underneath it, leaving one continuous outer outline.
	ext := float32(notchEdgeW/2 + 0.6)
	endAlong := s0 + ext
	if !startEnd {
		endAlong = s0 - ext
	}
	jx, jy := toWin(R, endAlong)
	fill.LineTo(jx, jy)
	jx, jy = toWin(0, endAlong)
	fill.LineTo(jx, jy)
	fill.Close()
	return fill, arc
}

// notchTailPath is codenotch's curved wedge tail: tip at the hovered ring, shoulders
// tangent to the card edge so card and tail read as one shape.
func notchTailPath(edge string, W, H int, baseCenter, tip float32) *ui.Path {
	dTip := notchPillDepthFor(edge) + float32(notchTailGap)
	dBase := notchCardDepthFor(edge)
	if dBase-dTip != notchTailLen {
		dBase = dTip + notchTailLen
	}
	return notchWedgePath(edge, W, H, baseCenter, tip, dTip, dBase)
}

// notchAlertTailPath attaches the reset card to the screen edge with the same
// curved wedge, base on the card and tip touching the edge.
func notchAlertTailPath(edge string, W, H int, center float32) *ui.Path {
	return notchWedgePath(edge, W, H, center, center, 0, float32(notchAlertTailLen))
}

func notchWedgePath(edge string, W, H int, baseCenter, tip, dTip, dBase float32) *ui.Path {
	path := &ui.Path{}
	toWin := func(d, a float32) (float32, float32) { return notchLocal(edge, W, H, d, a) }
	x, y := toWin(dBase, baseCenter-notchTailHalf)
	path.MoveTo(x, y)
	c1x, c1y := toWin(dBase, baseCenter-8.18)
	c2x, c2y := toWin(dBase-notchTailHalf, baseCenter-3.93)
	tx, ty := toWin(dTip, tip)
	path.CubeTo(c1x, c1y, c2x, c2y, tx, ty)
	c3x, c3y := toWin(dBase-notchTailHalf, baseCenter+3.93)
	c4x, c4y := toWin(dBase, baseCenter+8.18)
	bx, by := toWin(dBase, baseCenter+notchTailHalf)
	path.CubeTo(c3x, c3y, c4x, c4y, bx, by)
	// Tuck the base under the card (the card is drawn on top) so pixel rounding between
	// the card's rounded rect and the tail's exact depth can't leave a hairline seam.
	const overlap = float32(4)
	ox, oy := toWin(dBase+overlap, baseCenter+notchTailHalf)
	path.LineTo(ox, oy)
	ox, oy = toWin(dBase+overlap, baseCenter-notchTailHalf)
	path.LineTo(ox, oy)
	path.Close()
	return path
}

// notchPillDrawGeom applies codenotch's carry stretch to a pill centred on the hand:
// the pill draws out along its velocity (its front stays with the hand, the back
// trails) and thins slightly, while cells and the grip stay on the hand.
func notchPillDrawGeom(snap NotchSnapshot, pillLen, pillDepth float32) (center, length, depth, gripAlong float32) {
	center = float32(notchLong)/2 - snap.DragShift
	s := snap.DragStretch
	if s < 0 {
		s = 0
	}
	length = pillLen * (1 + s)
	depth = pillDepth * (1 - s*0.35)
	if snap.DragDir > 0 {
		center -= pillLen * s * 0.5
	} else if snap.DragDir < 0 {
		center += pillLen * s * 0.5
	}
	gripAlong = center + length/2 + notchGripOffset
	return
}

func drawNotchChrome(p *ui.Painter, snap NotchSnapshot, pal notchPalette) {
	W, H := snap.Width, snap.Height
	edge := snap.Edge
	center := float32(notchLong) / 2
	pT := clamp01f(snap.FoldT)
	if pT <= 0.001 {
		rest := notchPillPath(edge, W, H, center, notchRestLen, notchRestDepth, notchRestRadius)
		restPill, restEdge := pal.restPalette(snap.BehindKnown, snap.BehindDark)
		notchEdgeHalo(p, rest, restEdge, snap.AA, false, 1, snap.BorderW)
		p.FillPath(rest, restPill)
		notchEdgeStroke(p, rest, restEdge, false, 1, snap.BorderW)
		return
	}

	pillLen, centers := NotchPillLayoutFor(edge, len(snap.Cells))
	pillDepth := notchPillDepthFor(edge)
	lenP := lerpf(notchRestLen, pillLen, pT)
	depthP := lerpf(notchRestDepth, pillDepth, pT)
	pillCenter, lenP, depthP, gripAlong := notchPillDrawGeom(snap, lenP, depthP)
	if !snap.Dragging {
		gripAlong = notchGripAlong(pillLen)
	}
	radP := lerpf(notchRestRadius, notchPillRadius, pT)
	if radP > depthP {
		radP = depthP
	}
	strokeCol := pal.edge
	if pT < 0.18 {
		strokeCol = pal.restEdge
	}

	// Tail behind the card.
	if snap.CardVisible && snap.Hover >= 0 && snap.Hover < len(snap.Cells) && pT > 0.85 {
		top, h := notchCardGeom(snap)
		c := centers[snap.Hover]
		baseC := c
		if baseC < top+notchTailHalf {
			baseC = top + notchTailHalf
		}
		if baseC > top+h-notchTailHalf {
			baseC = top + h - notchTailHalf
		}
		p.FillPath(notchTailPath(edge, W, H, baseC, c), pal.card)
	}

	// Pill body.
	pill := notchPillPath(edge, W, H, pillCenter, lenP, depthP, radP)
	notchEdgeHalo(p, pill, strokeCol, snap.AA, false, 1, snap.BorderW)
	p.FillPath(pill, pal.pill)
	notchEdgeStroke(p, pill, strokeCol, false, 1, snap.BorderW)

	// Fillets sit on top of the pill body so their fill covers the pill's end stroke
	// between the screen edge and the arc, leaving one continuous outer outline.
	fa := clamp01f((pT - 0.5) / 0.5)
	if fa > 0.01 {
		s0 := pillCenter - lenP/2
		s1 := pillCenter + lenP/2
		for _, end := range []struct {
			s     float32
			start bool
		}{{s0, true}, {s1, false}} {
			fill, arc := notchFilletPath(edge, W, H, end.s, notchFilletR, end.start)
			notchEdgeHalo(p, arc, pal.edge, snap.AA, true, fa, snap.BorderW)
			p.FillPath(fill, pal.pill.Alpha(fa))
			notchEdgeStroke(p, arc, pal.edge, true, fa, snap.BorderW)
		}
	}

	// Six-dot carry grip beyond the far end of the pill: codenotch's goo drop
	// that pushes out of the pill on a tapered neck, then divides into two lines
	// of three. Liquid while they come and go; crisp and apart once open.
	sep := clamp01f(snap.GripSep)
	if sep > 0.01 {
		step := func(x float32) float32 {
			x = clamp01f(x)
			return x * x * (3 - 2*x)
		}
		vertical := NotchEdgeIsVertical(edge)
		gd, gs := notchLocal(edge, W, H, pillDepth/2, gripAlong)
		mapPt := func(dAlong, dDepth float32) (float32, float32) {
			if vertical {
				return gd + dDepth, gs + dAlong
			}
			return gd + dAlong, gs + dDepth
		}
		sq := snap.GripSqueeze
		if sq > 1.1 {
			sq = 1.1
		}
		if sq < -0.25 {
			sq = -0.25
		}
		hover := snap.GripHover
		if hover > 1.3 {
			hover = 1.3
		}
		if hover < 0 {
			hover = 0
		}
		dotR := notchGripDotR * (1 + notchGripGrow*hover) * lerpf(1, notchGripSqDot, sq)
		pitch := notchGripPitch * lerpf(1, notchGripSqPitch, sq)

		// Drop centre: pushed out from the orb at the pill end with a little pull
		// while coming out (codenotch's GRIP_REACH / DISC_R geometry).
		reach := float32(notchGripOffset)
		orbR := float32(notchPillRadius)
		orbCenter := gripAlong - reach - orbR // far cap centre inside the pill
		reachDist := reach + orbR
		start := orbR * 0.6
		pull := reachDist * 0.18 * float32(math.Sin(math.Pi*float64(min(sep/0.8, 1))))
		out := start + (reachDist-start)*step(sep/0.6) + pull
		mx := orbCenter + out
		baseDelta := mx - gripAlong
		goo := 3 * (1 - step((sep-0.42)/0.36))
		liquid := goo > 0.3

		if liquid {
			// A piece of the orb swells out toward the dots for the neck to grow from.
			core := orbR * 0.55 * step(sep/0.15)
			if core > 0.3 {
				cx, cy := mapPt(-reach-core, 0)
				p.FillPath((&ui.Path{}).Circle(cx, cy, core), pal.pill)
			}
			// Tapered neck, pinched in the middle and thinning out as the drop divides.
			gw := float32(notchGripPitch + 2*notchGripDotR)
			neck := gw * 0.55 * (1 - step((sep-0.25)/0.35))
			fxRel := -reach - 2 // just inside the orb's edge
			if neck > 0.5 && baseDelta > fxRel+1 {
				baseHalf := gw * 0.4
				topHalf := gw * 0.25
				midHalf := neck / 2
				mid := (fxRel + baseDelta) / 2
				p1x, p1y := mapPt(fxRel, baseHalf)
				q1x, q1y := mapPt(mid, midHalf)
				p2x, p2y := mapPt(baseDelta, topHalf)
				p3x, p3y := mapPt(baseDelta, -topHalf)
				q2x, q2y := mapPt(mid, -midHalf)
				p4x, p4y := mapPt(fxRel, -baseHalf)
				neckPath := (&ui.Path{}).MoveTo(p1x, p1y).QuadTo(q1x, q1y, p2x, p2y).
					LineTo(p3x, p3y).QuadTo(q2x, q2y, p4x, p4y).Close()
				p.FillPath(neckPath, pal.pill)
			}
		}

		idx := 0
		for _, dl := range []float32{-0.5, 0.5} {
			for _, dd := range []float32{-1, 0, 1} {
				s := step((sep - 0.32 - 0.015*float32(idx)) / 0.4)
				r := dotR * (1 + 1.9*(1-s)) * step(sep/0.12)
				idx++
				if r <= 0.05 {
					continue
				}
				x, y := mapPt(baseDelta+dl*pitch*s, dd*pitch*s)
				p.FillPath((&ui.Path{}).Circle(x, y, r), pal.pill)
			}
		}
	}

	// Reset-alert tail: attaches the card to the screen edge at the notch centre.
	if snap.Alert != nil && snap.AlertT > 0 {
		tail := notchAlertTailPath(edge, W, H, float32(notchLong)/2)
		p.FillPath(tail, pal.card.Alpha(snap.AlertT))
	}
}

// drawNotchResetAlert draws the reset card (codenotch reset-alert.html):
// provider mark + "renewed" title/subtitle, dismiss button, status dot and
// next-reset line.
func drawNotchResetAlert(snap NotchSnapshot, pal notchPalette) {
	alert := snap.Alert
	if alert == nil {
		return
	}
	t := clamp01f(snap.AlertT)
	if t <= 0.001 {
		return
	}
	rect := notchResetAlertRect(snap)
	x, y := float32(rect.X), float32(rect.Y)
	slide := (1 - t) * 5
	if NotchEdgeIsVertical(snap.Edge) {
		y -= slide
	} else {
		x -= slide
	}
	ui.Column().Style(
		s.Position(s.Absolute), s.Left(s.Px(x)), s.Top(s.Px(y)),
		s.Width(s.Px(float32(rect.Width))), s.Height(s.Px(float32(rect.Height))),
		s.Padding(13, 15, 13, 15),
		s.Background(pal.card), s.Radius(notchCardRadius),
		s.BorderWidth(1), s.BorderColor(pal.cardLine),
		s.Opacity(t),
	).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(9)).Children(func() {
			notchGlyphEl(alert.Icon, alert.Glyph, 21, pal.ink)
			ui.Column().Style(s.Grow(1), s.MinWidth(0)).Children(func() {
				ui.Text(alert.Title).Style(
					s.FontSize(14), s.FontWeight(s.Bold), s.TextColor(pal.ink), s.SingleLine(true),
				)
				ui.Text(alert.Subtitle).Style(
					s.FontSize(11), s.TextColor(pal.inkDim), s.SingleLine(true),
				)
			})
			// Dismiss cross (13px, stroke 1.8).
			ui.Box().Style(
				s.Width(s.Px(30)), s.Height(s.Px(30)), s.Align(s.Center), s.Justify(s.Center),
			).Draw(func(p *ui.Painter, r ui.Rect) {
				cx, cy := r.X+r.W/2, r.Y+r.H/2
				col := pal.inkDim
				for _, d := range [][4]float32{{-6.5, -6.5, 6.5, 6.5}, {6.5, -6.5, -6.5, 6.5}} {
					p.Line(cx+d[0], cy+d[1], cx+d[2], cy+d[3], 1.8, col)
				}
			})
		})
		ui.Box().Style(s.Width(s.Fill), s.Padding(13, 0, 0, 0)).Children(func() {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
				ui.Box().Style(s.Width(s.Px(8)), s.Height(s.Px(8)), s.Radius(4), s.Background(pal.ample))
				ui.Text(alert.Status).Style(s.FontSize(12), s.TextColor(pal.ample), s.SingleLine(true))
			})
		})
		if strings.TrimSpace(alert.Next) != "" {
			ui.Box().Style(s.Width(s.Fill), s.Padding(8, 16, 0, 0)).Children(func() {
				ui.Text(alert.Next).Style(s.FontSize(11), s.TextColor(pal.inkDim), s.SingleLine(true))
			})
		}
	})
}

// buildNotchMenu is the notch window's right-click menu (main thread).
func (a *perchApp) buildNotchMenu(menu *ui.Menu) {
	if a.notch != nil {
		a.notch.FoldHoldTill = time.Now().Add(2 * time.Second)
	}
	lang := a.currentLang()
	a.mu.Lock()
	show := EffectiveNotchShow(a.cfg, a.winState)
	edge := EffectiveNotchEdge(a.cfg, a.winState)
	docked := a.winState.Docked
	weeklyRing := normalizeNotchWeeklyRing(EffectiveNotchWeeklyRing(a.cfg, a.winState))
	weeklyDash := EffectiveNotchWeeklyDashed(a.cfg, a.winState)
	adaptive := !EffectiveNotchAdaptiveOff(a.cfg, a.winState)
	aa := EffectiveNotchAA(a.cfg, a.winState)
	colorTransition := normalizeNotchColorTransition(EffectiveNotchColorTransition(a.cfg, a.winState))
	watchPct := EffectiveNotchWatchPct(a.cfg, a.winState)
	effWatch := watchPct
	if effWatch <= 0 {
		effWatch = a.cfg.WarnThresholdPct
	}
	critPct := EffectiveNotchCriticalPct(a.cfg, a.winState)
	effCrit := critPct
	if effCrit <= 0 {
		effCrit = 100
	}
	resetOn := !EffectiveNotchResetAlertsOff(a.cfg, a.winState)
	resetSound := !EffectiveNotchResetSoundOff(a.cfg, a.winState)
	currentScale := EffectiveNotchScale(a.cfg, a.winState)
	borderW := EffectiveNotchBorderWidth(a.cfg, a.winState)
	borderOpacity := EffectiveNotchBorderOpacity(a.cfg, a.winState)
	borderColor := EffectiveNotchBorderColor(a.cfg, a.winState)
	monitor := a.winState.NotchMonitor
	taskbarMode := EffectiveTaskbarMode(a.cfg, a.winState)
	surface := EffectiveSurface(a.cfg, a.winState)
	style := EffectiveStyle(a.cfg, a.winState)
	a.mu.Unlock()
	displays := notchDisplays()

	if docked && surface == "notch" {
		menu.Item(tr(lang, "取消吸附（恢复自由卡片）", "Undock (back to free HUD)")).OnClick(func() { a.setSurface("hud") })
		menu.Separator()
	}

	menu.Item(tr(lang, "立即刷新", "Refresh now")).OnClick(a.triggerManualRefresh)

	menu.Submenu(tr(lang, "显示表面", "Surface"), func(sm *ui.Menu) {
		for _, it := range []struct{ id, zh, en string }{
			{"hud", "自由 HUD", "Free HUD"},
			{"notch", "贴边 Notch", "Edge notch"},
			{"taskbar", "任务栏", "Taskbar"},
		} {
			item := it
			sm.Item(tr(lang, item.zh, item.en)).Checked(surface == item.id).OnClick(func() {
				a.setSurface(item.id)
			})
		}
	})

	menu.Submenu(tr(lang, "HUD 外观样式", "HUD style"), func(sm *ui.Menu) {
		for _, it := range []struct{ id, zh, en string }{
			{"glass", "玻璃卡片（步调进度条）", "Glass (pace bars)"},
			{"rings", "紧凑圆环（Magpie 风格）", "Rings (Magpie style)"},
			{"numbers", "极简微仪表（超紧凑）", "Numbers (micro meters)"},
			{"tabs", "单账号卡（顶部 Tab）", "Tabs (single account)"},
		} {
			item := it
			sm.Item(tr(lang, item.zh, item.en)).Checked(style == item.id).OnClick(func() {
				a.setStyle(item.id)
			})
		}
	})

	menu.Submenu(tr(lang, "显示方式", "Show"), func(sm *ui.Menu) {
		for _, it := range []struct{ id, zh, en string }{
			{"show", "始终显示", "Always show"},
			{"hover", "悬停显示", "Show on hover"},
			{"hide", "隐藏（仅托盘）", "Hide (tray only)"},
		} {
			item := it
			sm.Item(tr(lang, item.zh, item.en)).Checked(show == item.id).OnClick(func() {
				a.setNotchShowLocal(item.id)
			})
		}
	})

	menu.Submenu(tr(lang, "贴边位置", "Edge"), func(sm *ui.Menu) {
		for _, it := range []struct{ id, zh, en string }{
			{"right", "右侧", "Right"},
			{"left", "左侧", "Left"},
			{"top", "顶部", "Top"},
			{"bottom", "底部", "Bottom"},
		} {
			item := it
			sm.Item(tr(lang, item.zh, item.en)).Checked(edge == item.id).OnClick(func() {
				a.setNotchEdge(item.id)
			})
		}
		sm.Separator()
		sm.Item(tr(lang, "重新居中", "Recentre")).OnClick(a.recentreNotch)
	})

	menu.Submenu(tr(lang, "屏幕", "Screen"), func(sm *ui.Menu) {
		sm.Item(tr(lang, "自动（主屏）", "Automatic (primary)")).Checked(monitor == "").OnClick(func() {
			a.setNotchMonitor("")
		})
		for _, d := range displays {
			if strings.TrimSpace(d.Label) == "" {
				continue
			}
			label := d.Label
			if d.Bounds.Width > 0 && d.Bounds.Height > 0 {
				label += fmt.Sprintf(" · %d×%d", d.Bounds.Width, d.Bounds.Height)
			}
			if d.Primary {
				label += tr(lang, "（主屏）", " (primary)")
			}
			lbl := d.Label
			sm.Item(label).Checked(monitor == lbl).OnClick(func() {
				a.setNotchMonitor(lbl)
			})
		}
	})

	menu.Submenu(tr(lang, "任务栏模式", "Taskbar mode"), func(sm *ui.Menu) {
		for _, it := range []struct{ id, zh, en string }{
			{"off", "关闭", "Off"},
			{"left", "任务栏左侧空档", "Left gap"},
			{"right", "任务栏右侧空档", "Right gap"},
		} {
			item := it
			checked := surface != "taskbar" && item.id == "off"
			if surface == "taskbar" && item.id != "off" {
				checked = taskbarMode == item.id
			}
			sm.Item(tr(lang, item.zh, item.en)).Checked(checked).OnClick(func() {
				a.setTaskbarModeLocal(item.id)
			})
		}
	})

	menu.Submenu(tr(lang, "尺寸", "Size"), func(sm *ui.Menu) {
		for _, scale := range []float64{0.5, 0.6, 0.7, 0.8, 0.9, 1, 1.1, 1.25} {
			item := scale
			label := fmt.Sprintf("%d%%", int(math.Round(item*100)))
			sm.Item(label).Checked(math.Abs(currentScale-item) < 0.005).OnClick(func() {
				a.setNotchScale(item)
			})
		}
	})

	menu.Submenu(tr(lang, "边框", "Border"), func(bm *ui.Menu) {
		bm.Submenu(tr(lang, "厚度", "Thickness"), func(tm *ui.Menu) {
			for _, w := range []float64{0, 1, 1.5, 2, 2.5, 3} {
				width := w
				label := fmt.Sprintf("%.1f px", width)
				if width == 0 {
					label = tr(lang, "关闭", "Off")
				}
				tm.Item(label).Checked(math.Abs(borderW-width) < 0.01).OnClick(func() {
					a.setNotchBorderWidth(width)
				})
			}
		})
		bm.Submenu(tr(lang, "透明度", "Opacity"), func(om *ui.Menu) {
			for _, p := range []int{0, 5, 10, 15, 25, 50, 75, 100} {
				pct := p
				om.Item(fmt.Sprintf("%d%%", pct)).Checked(int(math.Round(borderOpacity*100)) == pct).OnClick(func() {
					a.setNotchBorderOpacity(float64(pct) / 100)
				})
			}
		})
		bm.Submenu(tr(lang, "颜色", "Colour"), func(cm *ui.Menu) {
			colors := []struct{ hex, zh, en string }{
				{"#ffffff", "白色", "White"},
				{"#000000", "黑色", "Black"},
				{"#86868b", "灰色", "Gray"},
				{"#0a84ff", "蓝色", "Blue"},
				{"#00ff88", "绿色", "Green"},
				{"#f2ff00", "黄色", "Yellow"},
				{"#ff3f00", "红色", "Red"},
				{"#bf5af2", "紫色", "Purple"},
			}
			for _, c := range colors {
				col := c
				cm.Item(tr(lang, col.zh, col.en)).Checked(strings.EqualFold(borderColor, col.hex)).OnClick(func() {
					a.setNotchBorderColor(col.hex)
				})
			}
		})
	})

	menu.Submenu(tr(lang, "周环", "Weekly ring"), func(sm *ui.Menu) {
		for _, it := range []struct{ id, zh, en string }{
			{"outside", "外置", "Outside"},
			{"inside", "内置", "Inside"},
			{"off", "关闭", "Off"},
		} {
			item := it
			sm.Item(tr(lang, item.zh, item.en)).Checked(weeklyRing == item.id).OnClick(func() {
				a.setNotchWeeklyRing(item.id)
			})
		}
		sm.Separator()
		sm.Item(tr(lang, "虚线", "Dashed")).Checked(weeklyDash).OnClick(a.toggleNotchWeeklyRingDashed)
	})

	menu.Submenu(tr(lang, "外观", "Appearance"), func(sm *ui.Menu) {
		sm.Item(tr(lang, "自适应折叠配色", "Adaptive folded pill")).Checked(adaptive).OnClick(a.toggleNotchAdaptivePill)
		sm.Separator()
		sm.Submenu(tr(lang, "颜色过渡", "Colour transition"), func(cm *ui.Menu) {
			cm.Item(tr(lang, "硬切", "Hard step")).Checked(colorTransition == "hard_step").OnClick(func() {
				a.setNotchColorTransition("hard_step")
			})
			cm.Item(tr(lang, "颜色渐变", "Colour ramp")).Checked(colorTransition == "ramp").OnClick(func() {
				a.setNotchColorTransition("ramp")
			})
		})
		sm.Submenu(tr(lang, "警戒阈值", "Watch limit"), func(wm *ui.Menu) {
			wm.Item(tr(lang, fmt.Sprintf("跟随配置（%d%%）", effWatch), fmt.Sprintf("Follow config (%d%%)", effWatch))).Checked(watchPct == 0).OnClick(func() {
				a.setNotchWatchPct(0)
			})
			for _, pct := range []int{50, 60, 70, 80, 90} {
				p := pct
				wm.Item(fmt.Sprintf("%d%%", p)).Checked(watchPct == p).OnClick(func() {
					a.setNotchWatchPct(p)
				})
			}
		})
		sm.Submenu(tr(lang, "严重阈值", "Critical limit"), func(cm *ui.Menu) {
			for _, pct := range []int{100, 90, 80, 70, 60, 50} {
				p := pct
				cm.Item(fmt.Sprintf("%d%%", p)).Checked(effCrit == p).OnClick(func() {
					a.setNotchCriticalPct(p)
				})
			}
		})
		sm.Separator()
		sm.Submenu(tr(lang, "边框抗锯齿", "Border anti-aliasing"), func(am *ui.Menu) {
			for _, it := range []struct{ id, zh, en string }{
				{"ssaa", "SSAA 4x", "SSAA 4x"},
				{"ssaa8x", "SSAA 8x", "SSAA 8x"},
				{"ultra", "Ultra", "Ultra"},
				{"vector", "矢量 SVG", "Vector SVG"},
				{"subpixel", "子像素", "Subpixel"},
				{"off", "关闭", "Off"},
			} {
				item := it
				am.Item(tr(lang, item.zh, item.en)).Checked(aa == item.id).OnClick(func() {
					a.setNotchAA(item.id)
				})
			}
		})
	})

	menu.Submenu(tr(lang, "重置提醒", "Reset alerts"), func(sm *ui.Menu) {
		sm.Item(tr(lang, "重置时显示卡片", "Reset notifications")).Checked(resetOn).OnClick(a.toggleNotchResetAlerts)
		sm.Item(tr(lang, "通知声音", "Notification sound")).Checked(resetSound).OnClick(a.toggleNotchResetSound)
		sm.Separator()
		sm.Item(tr(lang, "预览重置卡片", "Preview reset card")).OnClick(a.previewNotchResetAlert)
	})

	menu.Separator()
	menu.Item(tr(lang, "设置…", "Settings…")).OnClick(a.openNotchSettings)
	menu.Item(tr(lang, "重启", "Restart")).OnClick(a.requestRestart)
	menu.Item(tr(lang, "退出", "Quit")).Danger().OnClick(a.shutdown)
}
