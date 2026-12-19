package main

import (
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
	hole, track              s.Color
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

func renderNotchView(sig *ui.Signal[NotchSnapshot], cb notchCallbacks) {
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
			renderNotchContent(sig.Get())
		})
	})
}

func renderNotchContent(snap NotchSnapshot) {
	W, H := float32(snap.Width), float32(snap.Height)
	pal := notchPal()

	// Background chrome: pill/fillets/tail/grip or the folded rest pill.
	ui.Box().Style(
		s.Position(s.Absolute), s.Left(s.Px(0)), s.Top(s.Px(0)),
		s.Width(s.Px(W)), s.Height(s.Px(H)),
	).Draw(func(p *ui.Painter, r ui.Rect) {
		drawNotchChrome(p, snap, pal)
	})

	foldT := clamp01f(snap.FoldT)
	if foldT <= 0.001 {
		return
	}

	// Rings + percentage under each ring.
	n := len(snap.Cells)
	pillLen, centers := NotchPillLayout(n)

	// Hand cursor over the six-dot carry grip (grabbing while carried).
	if foldT > 0.86 {
		gx, gy := notchLocal(snap.Edge, snap.Width, snap.Height, notchPillDepth/2, notchGripAlong(pillLen))
		gr := float32(notchGripHot)
		cur := s.CursorPointer
		if snap.Dragging {
			cur = s.CursorGrabbing
		}
		ui.Box().Style(
			s.Position(s.Absolute), s.Left(s.Px(gx-gr)), s.Top(s.Px(gy-gr)),
			s.Width(s.Px(2*gr)), s.Height(s.Px(2*gr)), s.Cursor(cur),
		)
	}

	cellF := notchCellScale(n)
	center := float32(notchLong) / 2
	halfLen := lerpf(notchRestLen, pillLen, foldT) / 2
	depthP := lerpf(notchRestDepth, notchPillDepth, foldT)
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
		diff := centers[i] - center
		if float32(math.Abs(float64(diff))) > halfLen-2 {
			continue
		}
		// Soft-clip the ring and its label to the shrinking pill ends while folding.
		lo := diff - 22*cellF - 2
		hi := diff + 22*cellF + 2
		pdy := diff + notchPctShift*cellF
		if pdy+9 > hi {
			hi = pdy + 9
		}
		if pdy-9 < lo {
			lo = pdy - 9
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
		depth := float32(notchPillDepth)/2 + slide
		rx, ry := notchLocal(snap.Edge, snap.Width, snap.Height, depth, centers[i])
		px, py := notchLocal(snap.Edge, snap.Width, snap.Height, depth, centers[i]+notchPctShift*cellF)
		scale := cellF
		if snap.PressedRing == i {
			scale *= 0.93
		} else if snap.Hover == i && !snap.Folded {
			scale *= 1.04
		}
		drawNotchCell(cell, rx, ry, px, py, scale, alpha, snap.SpinPhase, pal)
	}

	// Hover card.
	if snap.CardVisible && snap.Hover >= 0 && foldT > 0.9 {
		drawNotchCard(snap, pal)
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

func notchArcPath(cx, cy, radius, a0, a1 float32) *ui.Path {
	const steps = 28
	path := &ui.Path{}
	for i := 0; i <= steps; i++ {
		a := a0 + (a1-a0)*float32(i)/float32(steps)
		x := cx + radius*float32(math.Cos(float64(a)))
		y := cy + radius*float32(math.Sin(float64(a)))
		if i == 0 {
			path.MoveTo(x, y)
		} else {
			path.LineTo(x, y)
		}
	}
	return path
}

func drawNotchCell(cell notchCell, rx, ry, px, py, scale, alpha, spin float32, pal notchPalette) {
	staleDim := float32(1)
	if cell.Stale {
		staleDim = 0.55
	}
	rSize := float32(notchRing) * scale
	ui.ZStack().Style(
		s.Position(s.Absolute), s.Left(s.Px(rx-rSize/2)), s.Top(s.Px(ry-rSize/2)),
		s.Width(s.Px(rSize)), s.Height(s.Px(rSize)),
		s.Align(s.Center), s.Justify(s.Center), s.Opacity(alpha),
	).Children(func() {
		ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Draw(func(p *ui.Painter, r ui.Rect) {
			kk := min(r.W, r.H) / 56
			if kk <= 0 {
				return
			}
			cx, cy := r.X+r.W/2, r.Y+r.H/2
			stroke := 5 * kk
			rad := 25 * kk
			// Inner hole keeps the centre a touch lighter than the black pill.
			p.FillPath((&ui.Path{}).Circle(cx, cy, 22*kk), pal.hole)
			// Main track and main reading arc (r25 / stroke 5 of the 56 design box).
			p.StrokePath((&ui.Path{}).Circle(cx, cy, rad), stroke, pal.track.Alpha(staleDim))
			if cell.HasSecond {
				p.StrokePath((&ui.Path{}).Circle(cx, cy, 16*kk), 2.4*kk, pal.track.Alpha(0.7*staleDim))
			}
			if cell.HasReading && cell.Pct > 0 {
				if path := buildClockwiseArcRangePath(cx, cy, rad, 0, clampFloat(cell.Pct, 0, 1), true); path != nil {
					p.StrokePath(path.Cap(ui.RoundCap), stroke, pal.band(cell.Band).Alpha(staleDim))
				}
			}
			if cell.HasSecond && cell.SecondPct > 0 {
				if path := buildClockwiseArcRangePath(cx, cy, 16*kk, 0, clampFloat(cell.SecondPct, 0, 1), true); path != nil {
					p.StrokePath(path.Cap(ui.RoundCap), 2.4*kk, pal.band(cell.SecondBand).Alpha(0.88*staleDim))
				}
			}
			// Thin inner arc: a white spinner while this provider is refreshing.
			if cell.Refreshing {
				a0 := spin * 2 * math.Pi
				path := notchArcPath(cx, cy, 19*kk, a0, a0+0.34*2*math.Pi)
				p.StrokePath(path.Cap(ui.RoundCap), 2.5*kk, pal.ink)
			}
		})
		// Provider mark inside the ring (dims with a stale reading).
		ui.ZStack().Style(
			s.Position(s.Absolute), s.Left(s.Px(0)), s.Top(s.Px(0)),
			s.Width(s.Fill), s.Height(s.Fill),
			s.Align(s.Center), s.Justify(s.Center), s.Opacity(staleDim),
		).Children(func() {
			notchGlyphEl(cell.Icon, cell.Glyph, notchRingGlyph*scale, pal.ink2)
		})
	})
	// Percentage under the ring.
	ui.ZStack().Style(
		s.Position(s.Absolute), s.Left(s.Px(px-32)), s.Top(s.Px(py-8)),
		s.Width(s.Px(64)), s.Height(s.Px(16)),
		s.Align(s.Center), s.Justify(s.Center), s.Opacity(alpha*staleDim),
	).Children(func() {
		ui.Text(cell.PctText).Style(
			s.FontSize(11*scale), s.FontWeight(s.Semibold), s.FontFeatures("tnum"),
			s.TextColor(pal.ink), s.SingleLine(true),
		)
	})
}

func drawNotchCard(snap NotchSnapshot, pal notchPalette) {
	rect := notchCardRect(snap)
	card := snap.Card
	ui.Column().Style(
		s.Position(s.Absolute), s.Left(s.Px(float32(rect.X))), s.Top(s.Px(float32(rect.Y))),
		s.Width(s.Px(float32(rect.Width))), s.Height(s.Px(float32(rect.Height))),
		s.Padding(notchCardPad), s.Gap(6),
		s.Background(pal.card), s.Radius(notchCardRadius),
	).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
			notchGlyphEl(card.Icon, card.Glyph, 16, pal.ink2)
			ui.Text(card.Title).Style(
				s.FontSize(14), s.FontWeight(s.Bold), s.TextColor(pal.ink), s.SingleLine(true),
			)
		})
		if strings.TrimSpace(card.Subtitle) != "" {
			ui.Text(card.Subtitle).Style(
				s.FontSize(11), s.TextColor(pal.inkDim), s.SingleLine(true),
			)
		}
		if strings.TrimSpace(card.Stale) != "" {
			ui.Text(card.Stale).Style(s.FontSize(10), s.TextColor(pal.inkDim), s.SingleLine(true))
		}
		if strings.TrimSpace(card.Error) != "" {
			ui.Text(card.Error).Style(s.FontSize(11), s.TextColor(pal.crit))
		}
		if len(card.Windows) > 0 {
			ui.Box().Style(s.Width(s.Fill), s.Height(s.Px(1)), s.Background(pal.cardRule))
			for _, row := range card.Windows {
				drawNotchCardRow(row, pal)
			}
		}
		ui.Text(tr(snap.Lang, "点击圆环刷新", "Click a ring to refresh")).Style(
			s.FontSize(9.5), s.TextColor(pal.inkDim), s.SingleLine(true),
		)
	})
}

func drawNotchCardRow(row notchCardWindow, pal notchPalette) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(3)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(6)).Children(func() {
			ui.Text(row.Label).Style(
				s.FontSize(12), s.FontWeight(s.Semibold), s.TextColor(pal.ink2), s.SingleLine(true),
			)
			if strings.TrimSpace(row.ResetText) != "" {
				ui.Text(row.ResetText).Style(s.FontSize(11), s.TextColor(pal.inkDim), s.SingleLine(true))
			}
		})
		if row.HasBar {
			barW := float32(notchCardW - 2*notchCardPad - 2)
			frac := clamp01f(float32(row.Pct))
			ui.ZStack().Style(s.Width(s.Fill), s.Height(s.Px(4)), s.Background(pal.track), s.Radius(2)).Children(func() {
				if frac > 0 {
					ui.Box().Style(
						s.Position(s.Absolute), s.Left(s.Px(0)), s.Top(s.Px(0)),
						s.Width(s.Px(barW*frac)), s.Height(s.Px(4)),
						s.Background(pal.band(row.Band)), s.Radius(2),
					)
				}
			})
			if strings.TrimSpace(row.UsedText) != "" {
				ui.Text(row.UsedText).Style(s.FontSize(11), s.TextColor(pal.inkDim), s.SingleLine(true))
			}
		} else if txt := strings.TrimSpace(row.PctText); txt != "" {
			ui.Text(txt).Style(
				s.FontSize(11), s.FontWeight(s.Semibold), s.TextColor(pal.ink),
				s.FontFeatures("tnum"), s.SingleLine(true),
			)
		}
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
	dTip := float32(notchPillDepth + notchTailGap)
	dBase := float32(notchCardDepth)
	if dBase-dTip != notchTailLen {
		dBase = dTip + notchTailLen
	}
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

func drawNotchChrome(p *ui.Painter, snap NotchSnapshot, pal notchPalette) {
	W, H := snap.Width, snap.Height
	edge := snap.Edge
	center := float32(notchLong) / 2
	pT := clamp01f(snap.FoldT)
	if pT <= 0.001 {
		rest := notchPillPath(edge, W, H, center, notchRestLen, notchRestDepth, notchRestRadius)
		p.FillPath(rest, pal.pill)
		p.StrokePath(rest, notchEdgeW, pal.restEdge)
		return
	}

	pillLen, centers := NotchPillLayout(len(snap.Cells))
	lenP := lerpf(notchRestLen, pillLen, pT)
	depthP := lerpf(notchRestDepth, notchPillDepth, pT)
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
	pill := notchPillPath(edge, W, H, center, lenP, depthP, radP)
	p.FillPath(pill, pal.pill)
	p.StrokePath(pill, notchEdgeW, strokeCol)

	// Fillets sit on top of the pill body so their fill covers the pill's end stroke
	// between the screen edge and the arc, leaving one continuous outer outline.
	fa := clamp01f((pT - 0.5) / 0.5)
	if fa > 0.01 {
		s0 := center - lenP/2
		s1 := center + lenP/2
		for _, end := range []struct {
			s     float32
			start bool
		}{{s0, true}, {s1, false}} {
			fill, arc := notchFilletPath(edge, W, H, end.s, notchFilletR, end.start)
			p.FillPath(fill, pal.pill.Alpha(fa))
			p.StrokePath(arc.Cap(ui.RoundCap), notchEdgeW, pal.edge.Alpha(fa))
		}
	}

	// Six-dot carry grip beyond the far end of the pill: codenotch's goo drop
	// that separates into two lines of three, solid like the notch with no
	// outline. Dots swell under the pointer and squeeze while carried.
	sep := clamp01f((pT - 0.86) / 0.14)
	if sep > 0.01 {
		step := func(x float32) float32 {
			x = clamp01f(x)
			return x * x * (3 - 2*x)
		}
		vertical := NotchEdgeIsVertical(edge)
		gripAlong := notchGripAlong(pillLen)
		gd, gs := notchLocal(edge, W, H, notchPillDepth/2, gripAlong)
		sq := clamp01f(snap.GripSqueeze)
		dotR := notchGripDotR * (1 + notchGripGrow*clamp01f(snap.GripHover)) * lerpf(1, notchGripSqDot, sq)
		pitch := notchGripPitch * lerpf(1, notchGripSqPitch, sq)
		idx := 0
		for _, dl := range []float32{-0.5, 0.5} {
			for _, dd := range []float32{-1, 0, 1} {
				s := step((sep - 0.32 - 0.015*float32(idx)) / 0.4)
				r := dotR * (1 + 1.9*(1-s)) * step(sep/0.12)
				idx++
				if r <= 0.05 {
					continue
				}
				var ox, oy float32
				if vertical {
					ox, oy = dd*pitch*s, dl*pitch*s
				} else {
					ox, oy = dl*pitch*s, dd*pitch*s
				}
				p.FillPath((&ui.Path{}).Circle(gd+ox, gs+oy, r), pal.pill)
			}
		}
	}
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
	a.mu.Unlock()

	menu.Item(tr(lang, "立即刷新", "Refresh now")).OnClick(a.triggerManualRefresh)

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

	menu.Separator()
	if docked {
		menu.Item(tr(lang, "恢复自由卡片", "Back to free HUD")).OnClick(a.undock)
	}
	menu.Item(tr(lang, "重启", "Restart")).OnClick(a.requestRestart)
	menu.Item(tr(lang, "退出", "Quit")).Danger().OnClick(a.shutdown)
}
