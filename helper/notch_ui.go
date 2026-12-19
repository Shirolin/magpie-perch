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
	track                    s.Color
	ample, watch, crit       s.Color
	ink, ink3, inkDim        s.Color
}

func notchPal() notchPalette {
	return notchPalette{
		pill:     s.LightDark(s.Hex("#f5f5f7"), s.Hex("#000000")),
		edge:     s.LightDark(s.Hex("#d2d2d7"), s.Hex("#2e2e2e")),
		restEdge: s.LightDark(s.Hex("#86868b"), s.Hex("#5c5c5c")),
		card:     s.LightDark(s.Hex("#ffffff"), s.Hex("#0a0a0a")),
		cardLine: s.LightDark(s.Hex("#e4e4e8"), s.Hex("#242424")),
		cardRule: s.LightDark(s.Hex("#e8e8ec"), s.Hex("#1e1e1e")),
		track:    s.LightDark(s.RGBA(0, 0, 0, 0.16), s.Hex("#303030")),
		ample:    s.LightDark(s.Hex("#00A356"), s.Hex("#00FF88")),
		watch:    s.LightDark(s.Hex("#B08800"), s.Hex("#F2FF00")),
		crit:     s.Hex("#FF3F00"),
		ink:      s.LightDark(s.Hex("#1d1d1f"), s.Hex("#ffffff")),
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

	// Background chrome: pill/fillets/tail/orb or the folded rest pill.
	ui.Box().Style(
		s.Position(s.Absolute), s.Left(s.Px(0)), s.Top(s.Px(0)),
		s.Width(s.Px(W)), s.Height(s.Px(H)),
	).Draw(func(p *ui.Painter, r ui.Rect) {
		drawNotchChrome(p, snap, pal)
	})

	if snap.Folded {
		return
	}

	// Rings + percentage inside each ring.
	for i, cell := range snap.Cells {
		cx, cy := notchPillCenterInWindow(snap.Edge, snap.Width, snap.Height, i, len(snap.Cells))
		drawNotchCell(cell, cx, cy, pal)
	}

	// Hover card.
	if snap.CardVisible && snap.Hover >= 0 {
		drawNotchCard(snap, pal)
	}
}

func drawNotchCell(cell notchCell, cx, cy float32, pal notchPalette) {
	w := float32(notchRing)
	ui.ZStack().Style(
		s.Position(s.Absolute), s.Left(s.Px(cx-w/2)), s.Top(s.Px(cy-w/2)),
		s.Width(s.Px(w)), s.Height(s.Px(w)),
		s.Align(s.Center), s.Justify(s.Center),
	).Children(func() {
		ui.Box().Style(s.Width(s.Fill), s.Height(s.Fill)).Draw(func(p *ui.Painter, r ui.Rect) {
			pcx := r.X + r.W/2
			pcy := r.Y + r.H/2
			strokeW := float32(4.0)
			rad := (min(r.W, r.H) - strokeW) / 2
			if rad <= 2 {
				return
			}
			track := pal.track
			arc := pal.band(cell.Band)
			if cell.Stale {
				track = track.Alpha(0.55)
				arc = arc.Alpha(0.55)
			}
			p.StrokePath((&ui.Path{}).Circle(pcx, pcy, rad), strokeW, track)
			frac := float32(cell.Pct)
			if frac < 0 {
				frac = 0
			}
			if frac > 1 {
				frac = 1
			}
			if cell.HasReading && frac > 0 {
				if path := buildClockwiseArcRangePath(pcx, pcy, rad, 0, float64(frac), true); path != nil {
					p.StrokePath(path, strokeW, arc)
				}
			}
		})
		txtCol := pal.ink
		if cell.Stale {
			txtCol = pal.ink.Alpha(0.55)
		}
		fontSize := float32(15)
		if len([]rune(cell.PctText)) >= 4 {
			fontSize = 12
		}
		ui.Text(cell.PctText).Style(
			s.FontSize(fontSize), s.FontWeight(s.Bold), s.FontFeatures("tnum"),
			s.TextColor(txtCol), s.SingleLine(true),
		)
	})
}

func drawNotchCard(snap NotchSnapshot, pal notchPalette) {
	top, ch := notchCardGeom(snap)
	rect := notchLocalRect(snap.Edge, snap.Width, snap.Height, notchCardDepth, notchCardDepth+notchCardW, top, top+ch)
	card := snap.Card
	ui.Column().Style(
		s.Position(s.Absolute), s.Left(s.Px(float32(rect.X))), s.Top(s.Px(float32(rect.Y))),
		s.Width(s.Px(float32(rect.Width))),
		s.Padding(notchCardPad), s.Gap(6),
		s.Background(pal.card), s.Radius(notchCardRadius),
		s.BorderWidth(1), s.BorderColor(pal.cardLine),
	).Children(func() {
		ui.Text(card.Title).Style(
			s.FontSize(14), s.FontWeight(s.Semibold), s.TextColor(pal.ink), s.SingleLine(true),
		)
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
	ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(6)).Children(func() {
			ui.Text(row.Label).Style(s.FontSize(11), s.TextColor(pal.ink3), s.SingleLine(true))
			ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
				if row.PctText != "" {
					ui.Text(row.PctText).Style(
						s.FontSize(11), s.FontWeight(s.Semibold), s.TextColor(pal.ink),
						s.FontFeatures("tnum"), s.SingleLine(true),
					)
				}
				if strings.TrimSpace(row.ResetText) != "" {
					ui.Text(row.ResetText).Style(s.FontSize(10), s.TextColor(pal.inkDim), s.SingleLine(true))
				}
			})
		})
		if row.HasBar {
			barW := float32(notchCardW - 2*notchCardPad)
			frac := float32(row.Pct)
			if frac < 0 {
				frac = 0
			}
			if frac > 1 {
				frac = 1
			}
			ui.ZStack().Style(s.Width(s.Fill), s.Height(s.Px(4)), s.Background(pal.track), s.Radius(2)).Children(func() {
				if frac > 0 {
					ui.Box().Style(
						s.Position(s.Absolute), s.Left(s.Px(0)), s.Top(s.Px(0)),
						s.Width(s.Px(barW*frac)), s.Height(s.Px(4)),
						s.Background(pal.band(row.Band)), s.Radius(2),
					)
				}
			})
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
	n := 12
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
	jx, jy := toWin(0, s0)
	fill.LineTo(jx, jy)
	fill.Close()
	return fill, arc
}

func notchRestPillPath(edge string, W, H int, center float32) *ui.Path {
	return notchPillPath(edge, W, H, center, notchRestLen, notchRestDepth, notchRestRadius)
}

func notchTailPath(edge string, W, H int, baseCenter, tip float32) *ui.Path {
	dTip := float32(notchPillDepth + notchTailGap)
	dBase := float32(notchCardDepth + 2)
	path := &ui.Path{}
	toWin := func(d, a float32) (float32, float32) { return notchLocal(edge, W, H, d, a) }
	// base side (card edge): top -> tip -> bottom
	x, y := toWin(dBase, baseCenter-16)
	path.MoveTo(x, y)
	c1x, c1y := toWin(dBase-7, baseCenter-9)
	tx, ty := toWin(dTip, tip)
	path.QuadTo(c1x, c1y, tx, ty)
	c2x, c2y := toWin(dBase-7, baseCenter+9)
	bx, by := toWin(dBase, baseCenter+16)
	path.QuadTo(c2x, c2y, bx, by)
	path.Close()
	return path
}

func drawNotchChrome(p *ui.Painter, snap NotchSnapshot, pal notchPalette) {
	W, H := snap.Width, snap.Height
	edge := snap.Edge
	center := float32(notchLong) / 2

	if snap.Folded {
		rest := notchRestPillPath(edge, W, H, center)
		p.FillPath(rest, pal.pill)
		p.StrokePath(rest, notchEdgeW+1.5, pal.restEdge)
		return
	}

	pillLen, centers := NotchPillLayout(len(snap.Cells))

	// Fillets behind the pill.
	s0 := center - pillLen/2
	s1 := center + pillLen/2
	for _, end := range []struct {
		s     float32
		start bool
	}{{s0, true}, {s1, false}} {
		fill, arc := notchFilletPath(edge, W, H, end.s, notchFilletR, end.start)
		p.FillPath(fill, pal.pill)
		p.StrokePath(arc, 1.6, pal.edge)
	}

	// Tail behind the card (only when a card is showing).
	if snap.CardVisible && snap.Hover >= 0 && snap.Hover < len(centers) {
		top, h := notchCardGeom(snap)
		c := centers[snap.Hover]
		baseC := c
		if baseC < top+16 {
			baseC = top + 16
		}
		if baseC > top+h-16 {
			baseC = top + h - 16
		}
		tail := notchTailPath(edge, W, H, baseC, c)
		p.FillPath(tail, pal.card)
	}

	// Pill body.
	pill := notchPillPath(edge, W, H, center, pillLen, notchPillDepth, notchPillRadius)
	p.FillPath(pill, pal.pill)
	p.StrokePath(pill, notchEdgeW, pal.edge)

	// Settings/drag orb beyond the far end of the pill.
	orbAlong := center + pillLen/2 + notchOrbOffset
	od, os := notchLocal(edge, W, H, notchPillDepth/2, orbAlong)
	p.FillPath((&ui.Path{}).Circle(od, os, notchOrbR), pal.pill)
	p.StrokePath((&ui.Path{}).Circle(od, os, notchOrbR), 1.8, pal.edge)
	dot := pal.ink3
	vertical := NotchEdgeIsVertical(edge)
	for _, dy := range []float32{-5.5, 0, 5.5} {
		for _, dx := range []float32{-3.4, 3.4} {
			var lx, ly float32
			if vertical {
				lx, ly = dx, dy
			} else {
				lx, ly = dy, dx
			}
			p.FillPath((&ui.Path{}).Circle(od+lx, os+ly, 1.55), dot)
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
