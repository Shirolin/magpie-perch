package main

import (
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// Notch mode geometry constants, matching the codenotch reference (DIPs).
const (
	notchVertW        = 360
	notchLong         = 650
	notchPillDepth    = 70.0
	notchPillPad      = 12.0
	notchPillGap      = 8.0
	notchRing         = 44.0
	notchCellH        = 60.0  // ring 44 + gap 2 + percentage line 14
	notchPillMaxLen   = 510.0 // leaves room past the pill for the six-dot grip
	notchFilletR      = 38.7
	notchPillRadius   = 20.0
	notchEdgeW        = 2.5
	notchRestDepth    = 10.0
	notchRestLen      = 79.0
	notchRestRadius   = 6.0
	notchWakeBand     = 34.0
	notchTailGap      = 10.5
	notchTailLen      = 28.2
	notchCardDepth    = notchPillDepth + notchTailGap + notchTailLen
	notchCardW        = 246.0
	notchCardPad      = 16.0
	notchCardRadius   = 16.0
	notchCardMargin   = 8.0
	notchGripOffset   = 42.0  // grip centre beyond the pill body, along the edge
	notchGripHot      = 26.3  // codenotch gripHotZone 140px at its 0.376 scale
	notchGripPitch    = 11.66 // dot centre to dot centre (31px at codenotch's 0.376 scale)
	notchGripDotR     = 3.57  // gripDot 19px diameter at the same scale
	notchGripGrow     = 0.3   // dots swell 30% under the pointer (hoverGrowth)
	notchGripSqDot    = 0.7   // held dots squeeze to 0.7 size
	notchGripSqPitch  = 0.82  // and 0.82 spacing
	notchGripAnimDur  = 140 * time.Millisecond
	notchRingDepth    = 22.0 // ring centre offset from the cell top
	notchPctShift     = 31.0 // percentage line centre below the ring centre
	notchRingGlyph    = 20.0 // provider mark size inside the ring
	notchTailHalf     = 16.36
	notchDockMargin   = 24
	notchEdgeSticky   = 40.0
	notchFoldGrace    = 450 * time.Millisecond
	notchHideDelay    = 250 * time.Millisecond
	notchDragSlop     = 4.0
	notchFoldDur      = 360 * time.Millisecond
	notchCardGlideDur = 300 * time.Millisecond
	notchCellStagger  = 0.078 // 28ms of the 360ms fold per ring
	notchCellFade     = 0.5   // 180ms of the 360ms fold
	notchSpinDur      = 1200 * time.Millisecond
	notchPollInterval = 12 * time.Millisecond
)

// NotchSnapshot is the immutable state the notch view renders from.
type NotchSnapshot struct {
	Edge        string
	Width       int
	Height      int
	Folded      bool    // target state of the fold animation
	FoldT       float32 // 0 = folded rest pill, 1 = fully open pill
	CardVisible bool
	CardTop     float32 // animated card top along the edge (0 = compute statically)
	CardH       float32
	Dragging    bool
	GripHover   float32 // animated 0..1 pointer-over-grip growth
	GripSqueeze float32 // animated 0..1 squeeze while carried
	Hover       int
	PressedRing int     // ring held down (scale feedback), -1 for none
	SpinPhase   float32 // 0..1 rotation of the refresh spinner
	Cells       []notchCell
	Card        notchCard
	Lang        string
}

type notchCell struct {
	Key        string
	Provider   string
	Title      string
	PctText    string
	Pct        float64 // fill fraction 0..1
	Band       int     // 0 ample, 1 watch, 2 crit
	Stale      bool
	HasReading bool
	SecondPct  float64 // secondary window drawn as the thinner inner ring
	SecondBand int
	HasSecond  bool
	Refreshing bool
	Icon       *providerIconAsset
	Glyph      string // fallback mark when no provider logo is available
	Windows    []notchCardWindow
	Subtitle   string
	StaleText  string
	ErrorText  string
}

type notchCardWindow struct {
	Label     string
	PctText   string
	ResetText string
	ValueText string
	UsedText  string
	Pct       float64
	Band      int
	HasBar    bool
}

type notchCard struct {
	Title    string
	Subtitle string
	Stale    string
	Error    string
	Icon     *providerIconAsset
	Glyph    string
	Windows  []notchCardWindow
}

// notchRuntime holds main-thread-only view state plus the notch window.
type notchRuntime struct {
	win          *mygo.Window
	sig          *ui.Signal[NotchSnapshot]
	WinVisible   bool
	Folded       bool
	Hover        int
	CardVisible  bool
	LeaveStart   time.Time
	FoldHoldTill time.Time

	PressActive bool
	PressAlt    bool
	PressX      float32
	PressY      float32
	PressHover  int
	PressMoved  bool

	Dragging     bool
	DragEdge     string
	DragAlong    float64
	DragOffset   float64
	DragLabel    string
	DragArea     Rect2D
	lastBounds   mygo.Rectangle
	hasLastBnds  bool
	lastInputKey string

	// Animation state (main thread only). FoldT is the rendered open amount in
	// 0..1; Folded stays the target the cursor state machine switches between.
	FoldT      float32
	foldFrom   float32
	foldStart  time.Time
	cardTop    float32
	cardFrom   float32
	cardH      float32
	cardHover  int // hover index the current card position targets, -2 unset
	cardStart  time.Time
	refreshing map[string]time.Time

	gripHoverOn      bool
	GripHover        float32
	gripHoverFrom    float32
	gripHoverStart   time.Time
	gripSqueezeOn    bool
	GripSqueeze      float32
	gripSqueezeFrom  float32
	gripSqueezeStart time.Time
}

// setGripState starts animated transitions when the grip's hover or held state flips.
func (rt *notchRuntime) setGripState(hover, squeeze bool, now time.Time) {
	if hover != rt.gripHoverOn {
		rt.gripHoverOn = hover
		rt.gripHoverFrom = rt.GripHover
		rt.gripHoverStart = now
	}
	if squeeze != rt.gripSqueezeOn {
		rt.gripSqueezeOn = squeeze
		rt.gripSqueezeFrom = rt.GripSqueeze
		rt.gripSqueezeStart = now
	}
}

func advanceGripVal(on bool, from float32, start time.Time, now time.Time) (float32, bool) {
	target := float32(0)
	if on {
		target = 1
	}
	if start.IsZero() {
		return target, false
	}
	t := float32(now.Sub(start)) / float32(notchGripAnimDur)
	if t >= 1 {
		return target, false
	}
	if t < 0 {
		t = 0
	}
	return from + (target-from)*cubicBezierEase(t, 0.22, 1, 0.36, 1), true
}

func (rt *notchRuntime) advanceGrip(now time.Time) {
	var busy bool
	rt.GripHover, busy = advanceGripVal(rt.gripHoverOn, rt.gripHoverFrom, rt.gripHoverStart, now)
	if !busy {
		rt.gripHoverStart = time.Time{}
	}
	rt.GripSqueeze, busy = advanceGripVal(rt.gripSqueezeOn, rt.gripSqueezeFrom, rt.gripSqueezeStart, now)
	if !busy {
		rt.gripSqueezeStart = time.Time{}
	}
}

// setFolded changes the fold target, optionally animating from the rendered FoldT.
func (rt *notchRuntime) setFolded(folded bool, animate bool, now time.Time) {
	target := float32(1)
	if folded {
		target = 0
	}
	if rt.Folded == folded && (animate || rt.FoldT == target) {
		if !animate && rt.FoldT != target {
			rt.FoldT = target
			rt.foldStart = time.Time{}
		}
		return
	}
	rt.Folded = folded
	if !animate || rt.FoldT == target {
		rt.FoldT = target
		rt.foldStart = time.Time{}
		return
	}
	rt.foldFrom = rt.FoldT
	rt.foldStart = now
}

// advanceFold moves FoldT along the codenotch fold curve.
func (rt *notchRuntime) advanceFold(now time.Time) {
	target := float32(1)
	if rt.Folded {
		target = 0
	}
	if rt.foldStart.IsZero() {
		rt.FoldT = target
		return
	}
	t := float32(now.Sub(rt.foldStart)) / float32(notchFoldDur)
	if t >= 1 {
		rt.FoldT = target
		rt.foldStart = time.Time{}
		return
	}
	if t < 0 {
		t = 0
	}
	e := cubicBezierEase(t, 0.32, 0.72, 0.24, 1)
	rt.FoldT = rt.foldFrom + (target-rt.foldFrom)*e
}

func (rt *notchRuntime) animating(now time.Time) bool {
	if !rt.foldStart.IsZero() || !rt.cardStart.IsZero() || !rt.gripHoverStart.IsZero() || !rt.gripSqueezeStart.IsZero() {
		return true
	}
	rt.pruneRefreshing(now)
	return len(rt.refreshing) > 0
}

func (rt *notchRuntime) markRefreshing(provider string, now time.Time, d time.Duration) {
	if rt.refreshing == nil {
		rt.refreshing = map[string]time.Time{}
	}
	rt.refreshing[strings.ToLower(strings.TrimSpace(provider))] = now.Add(d)
}

func (rt *notchRuntime) pruneRefreshing(now time.Time) {
	for k, until := range rt.refreshing {
		if !now.Before(until) {
			delete(rt.refreshing, k)
		}
	}
}

func (rt *notchRuntime) isRefreshing(provider string, now time.Time) bool {
	for k, until := range rt.refreshing {
		if now.Before(until) && (k == provider || strings.HasPrefix(provider, k+"-")) {
			return true
		}
	}
	return false
}

func clamp01f(v float32) float32 {
	if v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

func lerpf(a, b, t float32) float32 { return a + (b-a)*t }

// cubicBezierEase evaluates the CSS cubic-bezier(x1,y1,x2,y2) timing function at x.
func cubicBezierEase(x, x1, y1, x2, y2 float32) float32 {
	if x <= 0 {
		return 0
	}
	if x >= 1 {
		return 1
	}
	// Sample x(t) and y(t) on a unit-spaced grid, then interpolate the y at x.
	const steps = 16
	sample := func(t float32) (float32, float32) {
		u := 1 - t
		bx := 3*u*u*t*x1 + 3*u*t*t*x2 + t*t*t
		by := 3*u*u*t*y1 + 3*u*t*t*y2 + t*t*t
		return bx, by
	}
	prevX, prevY := float32(0), float32(0)
	for i := 1; i <= steps; i++ {
		t := float32(i) / steps
		bx, by := sample(t)
		if x <= bx {
			if bx == prevX {
				return by
			}
			f := (x - prevX) / (bx - prevX)
			return prevY + (by-prevY)*f
		}
		prevX, prevY = bx, by
	}
	return 1
}

func NotchEdgeIsVertical(edge string) bool {
	return edge == "left" || edge == "right"
}

func NotchWindowSize(edge string) (int, int) {
	if NotchEdgeIsVertical(edge) {
		return notchVertW, notchLong
	}
	return notchLong, notchLong
}

// notchCellScale shrinks every cell when more rings would push the pill into
// the space kept for the six-dot grip.
func notchCellScale(n int) float32 {
	avail := notchPillMaxLen - 2*notchPillPad - float64(n-1)*notchPillGap
	f := avail / (float64(n) * notchCellH)
	if f > 1 {
		return 1
	}
	if f < 0.5 {
		f = 0.5
	}
	return float32(f)
}

// NotchPillLayout returns the pill length and the along-axis center of each ring.
// Each cell stacks the 44px ring above a 14px percentage line (60px tall).
func NotchPillLayout(n int) (float32, []float32) {
	if n < 1 {
		n = 1
	}
	f := notchCellScale(n)
	cellH := float32(notchCellH) * f
	length := float32(2*notchPillPad) + float32(n)*cellH + float32(n-1)*notchPillGap
	center := float32(notchLong) / 2
	start := center - length/2 + notchPillPad
	centers := make([]float32, n)
	for i := range centers {
		// ring centre sits notchRingDepth (22) below the cell top at full scale
		centers[i] = start + float32(i)*(cellH+notchPillGap) + cellH*0.5 - 8*f
	}
	return length, centers
}

func clampFloat(v, lo, hi float64) float64 {
	if hi < lo {
		return lo
	}
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// NotchBoundsOn anchors a notch window of winW x winH to area's edge at along ratio 0..1.
func NotchBoundsOn(edge string, along float64, winW, winH int, area Rect2D) (int, int) {
	along = clampFloat(along, 0, 1)
	if NotchEdgeIsVertical(edge) {
		span := area.Height - winH
		y := area.Y
		if span > 0 {
			y = area.Y + int(math.Round(along*float64(span)))
		}
		x := area.X + area.Width - winW
		if edge == "left" {
			x = area.X
		}
		return x, y
	}
	span := area.Width - winW
	x := area.X
	if span > 0 {
		x = area.X + int(math.Round(along*float64(span)))
	}
	y := area.Y + area.Height - winH
	if edge == "top" {
		y = area.Y
	}
	return x, y
}

// NotchAlongForPoint maps a cursor point on the current edge to an along ratio that centers
// the notch window on the cursor.
func NotchAlongForPoint(edge string, cx, cy, winW, winH int, area Rect2D) float64 {
	along := float64(cy)
	if !NotchEdgeIsVertical(edge) {
		along = float64(cx)
	}
	return notchAlongForCenter(edge, along, winW, winH, area)
}

// notchAlongForCenter maps the position of the window's centre along the edge to the
// window's along ratio. A carry keeps the centre offset from the pointer where it was
// taken up (codenotch's grip), so taking the grip moves nothing until the pointer moves.
func notchAlongForCenter(edge string, center float64, winW, winH int, area Rect2D) float64 {
	if NotchEdgeIsVertical(edge) {
		span := float64(area.Height - winH)
		if span <= 0 {
			return 0.5
		}
		return clampFloat((center-float64(winH)/2-float64(area.Y))/span, 0, 1)
	}
	span := float64(area.Width - winW)
	if span <= 0 {
		return 0.5
	}
	return clampFloat((center-float64(winW)/2-float64(area.X))/span, 0, 1)
}

// notchWindowCenterAlong is the position along edge of a window placed at along.
func notchWindowCenterAlong(edge string, along float64, winW, winH int, area Rect2D) float64 {
	if NotchEdgeIsVertical(edge) {
		span := float64(area.Height - winH)
		if span <= 0 {
			return float64(area.Y) + float64(winH)/2
		}
		return float64(area.Y) + along*span + float64(winH)/2
	}
	span := float64(area.Width - winW)
	if span <= 0 {
		return float64(area.X) + float64(winW)/2
	}
	return float64(area.X) + along*span + float64(winW)/2
}

// notchCursorAlong is the cursor's position along edge.
func notchCursorAlong(edge string, cur mygo.Point) float64 {
	if NotchEdgeIsVertical(edge) {
		return float64(cur.Y)
	}
	return float64(cur.X)
}

// NotchEdgeForCursor picks the nearest work-area edge under the cursor, sticking to current
// until another edge is at least sticky DIPs closer (codenotch EDGE_SWITCH_MARGIN).
func NotchEdgeForCursor(current string, cx, cy int, area Rect2D, sticky float64) string {
	dist := map[string]float64{
		"left":   float64(cx - area.X),
		"right":  float64(area.X + area.Width - cx),
		"top":    float64(cy - area.Y),
		"bottom": float64(area.Y + area.Height - cy),
	}
	order := []string{"right", "left", "top", "bottom"}
	best := order[0]
	for _, e := range order[1:] {
		if dist[e] < dist[best] {
			best = e
		}
	}
	if cur, ok := dist[current]; ok && current != "" {
		if cur <= dist[best]+sticky {
			return current
		}
	}
	return best
}

// notchAlongFromWindow converts a free HUD window rectangle into an along ratio on edge.
func notchAlongFromWindow(edge string, b Rect2D, area Rect2D) float64 {
	w, h := NotchWindowSize(edge)
	cx := b.X + b.Width/2
	cy := b.Y + b.Height/2
	if NotchEdgeIsVertical(edge) {
		span := float64(area.Height - h)
		if span <= 0 {
			return 0.5
		}
		return clampFloat((float64(cy)-float64(area.Y)-float64(h)/2)/span, 0, 1)
	}
	span := float64(area.Width - w)
	if span <= 0 {
		return 0.5
	}
	return clampFloat((float64(cx)-float64(area.X)-float64(w)/2)/span, 0, 1)
}

// notchLocal converts notch-local (depth from edge, along) DIPs to window pixels.
func notchLocal(edge string, W, H int, depth, along float32) (float32, float32) {
	switch edge {
	case "left":
		return depth, along
	case "top":
		return along, depth
	case "bottom":
		return along, float32(H) - depth
	default: // right
		return float32(W) - depth, along
	}
}

// notchLocalRect converts a notch-local box to an axis-aligned window rectangle.
func notchLocalRect(edge string, W, H int, d0, d1, s0, s1 float32) mygo.Rectangle {
	x0, y0 := notchLocal(edge, W, H, d0, s0)
	x1, y1 := notchLocal(edge, W, H, d1, s1)
	left, right := float32(math.Min(float64(x0), float64(x1))), float32(math.Max(float64(x0), float64(x1)))
	top, bottom := float32(math.Min(float64(y0), float64(y1))), float32(math.Max(float64(y0), float64(y1)))
	return mygo.Rectangle{
		X: int(math.Round(float64(left))), Y: int(math.Round(float64(top))),
		Width: int(math.Round(float64(right - left))), Height: int(math.Round(float64(bottom - top))),
	}
}

func formatNotchPct(v float64) string {
	if math.IsNaN(v) || math.IsInf(v, 0) {
		return "--"
	}
	return fmt.Sprintf("%.0f%%", v)
}

// --- snapshot building ---

func (a *perchApp) buildNotchSnapshot() (snap NotchSnapshot) {
	now := time.Now()
	a.mu.Lock()
	m := a.snapshotModelLocked(now)
	slots := append([]string(nil), a.cfg.NotchSlots...)
	edge := EffectiveNotchEdge(a.cfg, a.winState)
	a.mu.Unlock()

	cells := buildNotchCells(m, now)
	if len(cells) == 0 {
		cells = []notchCell{{Key: "__empty", Title: tr(m.Lang, "暂无额度", "No quota"), PctText: "--", HasReading: false}}
	}
	if len(slots) > 0 {
		allowed := make(map[string]bool, len(slots))
		for _, s := range slots {
			allowed[strings.ToLower(strings.TrimSpace(s))] = true
		}
		filtered := make([]notchCell, 0, len(cells))
		for _, c := range cells {
			if allowed[strings.ToLower(c.Key)] || allowed[strings.ToLower(c.Provider)] {
				filtered = append(filtered, c)
			}
		}
		if len(filtered) > 0 {
			cells = filtered
		}
	}
	w, h := NotchWindowSize(edge)
	snap = NotchSnapshot{
		Edge:   edge,
		Width:  w,
		Height: h,
		Cells:  cells,
		Lang:   m.Lang,
	}
	// main-thread runtime state
	if a.notch != nil {
		rt := a.notch
		rt.advanceFold(now)
		rt.advanceGrip(now)
		rt.pruneRefreshing(now)
		snap.Folded = rt.Folded
		snap.FoldT = rt.FoldT
		snap.GripHover = rt.GripHover
		snap.GripSqueeze = rt.GripSqueeze
		snap.Hover = rt.Hover
		snap.PressedRing = -1
		if rt.PressActive && !rt.PressMoved && rt.PressHover >= 0 && rt.PressHover < len(cells) {
			snap.PressedRing = rt.PressHover
		}
		spinMs := int64(notchSpinDur / time.Millisecond)
		snap.SpinPhase = float32(now.UnixMilli()%spinMs) / float32(spinMs)
		for i := range snap.Cells {
			if rt.isRefreshing(strings.ToLower(strings.TrimSpace(snap.Cells[i].Provider)), now) {
				snap.Cells[i].Refreshing = true
			}
		}
		snap.CardVisible = rt.CardVisible && rt.Hover >= 0 && rt.Hover < len(cells) && !rt.Folded
		snap.Dragging = rt.Dragging
		if rt.Dragging {
			snap.Edge = rt.DragEdge
			snap.Width, snap.Height = NotchWindowSize(rt.DragEdge)
		}
		if snap.Hover >= 0 && snap.Hover < len(cells) {
			c := cells[snap.Hover]
			snap.Card = notchCard{Title: c.Title, Subtitle: c.Subtitle, Stale: c.StaleText, Error: c.ErrorText, Icon: c.Icon, Glyph: c.Glyph, Windows: c.Windows}
		}
		rt.advanceCard(&snap, now)
	}
	return snap
}

func notchIconFor(m RenderModel, provider, title string) (*providerIconAsset, string) {
	glyph := providerInitial(provider)
	if glyph == "?" && strings.TrimSpace(title) != "" {
		glyph = providerInitial(title)
	}
	if m.ProviderIcons == nil || len(m.ProviderIcons.assets) == 0 {
		return nil, glyph
	}
	key := strings.ToLower(strings.TrimSpace(provider))
	if key == "" {
		key = strings.ToLower(strings.TrimSpace(title))
	}
	try := func(k string) *providerIconAsset {
		if a := m.ProviderIcons.assets[k]; a != nil {
			return a
		}
		return nil
	}
	if a := try(key); a != nil {
		return a, glyph
	}
	for k := key; strings.Contains(k, "-"); {
		i := strings.LastIndexByte(k, '-')
		k = k[:i]
		if a := try(k); a != nil {
			return a, glyph
		}
	}
	for _, alias := range []string{"chatgpt", "openai"} {
		if strings.Contains(key, alias) {
			if a := try("codex"); a != nil {
				return a, glyph
			}
			if a := try("openai"); a != nil {
				return a, glyph
			}
		}
	}
	return nil, glyph
}

func (rt *notchRuntime) advanceCard(snap *NotchSnapshot, now time.Time) {
	if !snap.CardVisible || snap.Hover < 0 {
		rt.cardHover = -1
		rt.cardStart = time.Time{}
		rt.cardTop = 0
		snap.CardTop, snap.CardH = 0, 0
		return
	}
	top, h := notchStaticCardGeom(*snap)
	if rt.cardHover != snap.Hover || rt.cardTop == 0 {
		if rt.cardHover >= 0 && rt.cardTop != 0 {
			rt.cardFrom = rt.cardTop
			rt.cardStart = now
		} else {
			rt.cardTop = top
			rt.cardStart = time.Time{}
		}
		rt.cardHover = snap.Hover
		rt.cardH = h
	}
	if !rt.cardStart.IsZero() {
		t := float32(now.Sub(rt.cardStart)) / float32(notchCardGlideDur)
		if t >= 1 {
			rt.cardTop = top
			rt.cardH = h
			rt.cardStart = time.Time{}
		} else {
			if t < 0 {
				t = 0
			}
			rt.cardTop = rt.cardFrom + (top-rt.cardFrom)*cubicBezierEase(t, 0.33, 1, 0.68, 1)
		}
	} else {
		rt.cardTop, rt.cardH = top, h
	}
	snap.CardTop, snap.CardH = rt.cardTop, rt.cardH
}

func notchBand(w QuotaWindow, warnPct int, stale bool) int {
	if w.IsNotReadSinceReset() || !w.HasPercentBar() {
		return 0
	}
	used := w.ClampedUsed()
	if w.Unlimited {
		return 0
	}
	switch {
	case used >= 99.5:
		return 2
	case used >= float64(warnPct):
		return 1
	default:
		return 0
	}
}

func buildNotchCells(m RenderModel, now time.Time) []notchCell {
	cells := make([]notchCell, 0, len(m.Accounts))
	for _, acc := range m.Accounts {
		cell := notchCell{
			Key:      acc.StableKey(),
			Provider: strings.ToLower(strings.TrimSpace(acc.Provider)),
			Title:    acc.CompactDisplayTitle(),
		}
		sub := AccountSubtitle(acc, m.Accounts)
		if sub == "" {
			sub = MaskIdentifier(acc.User)
		}
		if plan := strings.TrimSpace(acc.Plan); plan != "" {
			if sub != "" {
				sub += " · "
			}
			sub += plan
		}
		cell.Subtitle = sub
		cell.Icon, cell.Glyph = notchIconFor(m, acc.Provider, acc.Name)
		if ts := acc.StaleTimestamp(); ts != "" {
			age := FormatAgeShort(ts, now, m.Lang)
			if age != "" {
				cell.StaleText = tr(m.Lang, "数据于 ", "Reading ") + age
			}
		}
		if strings.TrimSpace(acc.Error) != "" {
			cell.ErrorText = acc.ShortErrorReason(m.Lang)
		}
		wins := PrimaryWindows(acc, 4)
		if len(wins) == 0 && strings.TrimSpace(acc.Balance) != "" {
			cell.PctText = "--"
			cell.Band = 0
		}
		for i, w := range wins {
			row := notchCardWindow{
				Label:     ShortWindowLabel(w.Name, m.Lang),
				ResetText: FormatResetCountdown(w.ResetsAt, now, m.Lang),
				Band:      notchBand(w, m.WarnThresholdPct, cell.StaleText != ""),
				HasBar:    w.HasPercentBar(),
			}
			if row.HasBar {
				rem := w.ClampedRemaining()
				used := w.ClampedUsed()
				val := rem
				if m.PercentMode == "used" {
					val = used
				}
				row.Pct = val / 100.0
				row.PctText = formatNotchPct(val)
				if w.Unlimited {
					row.PctText = "∞"
					row.Pct = 1
					row.Band = 0
				}
				if w.IsNotReadSinceReset() {
					row.PctText = "?"
					row.Pct = 0
				}
				if !w.Unlimited && !w.IsNotReadSinceReset() {
					row.UsedText = fmt.Sprintf(tr(m.Lang, "已用 %.0f%%", "Used %.0f%%"), w.ClampedUsed())
				}
			} else {
				row.ValueText = notchWindowValueText(acc, w, m.Lang)
				row.PctText = row.ValueText
			}
			cell.Windows = append(cell.Windows, row)
			if i == 0 {
				cell.HasReading = row.HasBar
				cell.Pct = row.Pct
				cell.PctText = row.PctText
				cell.Band = row.Band
				cell.Stale = cell.StaleText != "" || w.IsNotReadSinceReset()
				if cell.PctText == "" {
					cell.PctText = "--"
				}
			} else if i == 1 && row.HasBar {
				cell.HasSecond = true
				cell.SecondPct = row.Pct
				cell.SecondBand = row.Band
			}
		}
		if !cell.HasReading && cell.PctText == "" {
			cell.PctText = "--"
		}
		cells = append(cells, cell)
	}
	return cells
}

func notchWindowValueText(acc AccountQuota, w QuotaWindow, lang string) string {
	if w.Unlimited {
		return "∞"
	}
	if w.IsNotReadSinceReset() {
		return "?"
	}
	if txt := strings.TrimSpace(w.Display); txt != "" {
		return txt
	}
	if w.BalanceText != "" {
		return w.BalanceText
	}
	if w.Balance != nil {
		return fmt.Sprintf("%.2f", *w.Balance)
	}
	if strings.TrimSpace(acc.Balance) != "" {
		return acc.Balance
	}
	return "--"
}

// --- display helpers (main thread) ---

func notchDisplays() []mygo.Display {
	return mygo.Screen.Displays()
}

func notchDisplayForLabel(label string) mygo.Display {
	ds := notchDisplays()
	if label != "" {
		for _, d := range ds {
			if d.Label == label {
				return d
			}
		}
	}
	for _, d := range ds {
		if d.Primary {
			return d
		}
	}
	if len(ds) > 0 {
		return ds[0]
	}
	return mygo.Display{WorkArea: mygo.Rectangle{Width: 1920, Height: 1080}, ScaleFactor: 1}
}

func rect2D(r mygo.Rectangle) Rect2D {
	return Rect2D{X: r.X, Y: r.Y, Width: r.Width, Height: r.Height}
}

// --- app integration (main thread) ---

func (a *perchApp) isDocked() bool {
	if a.notch == nil {
		return false
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.winState.Docked
}

// ensureNotchWindow lazily creates the fixed-size transparent notch window (main thread).
func (a *perchApp) ensureNotchWindow() {
	if a.notch == nil {
		a.notch = &notchRuntime{sig: ui.NewSignalFunc(NotchSnapshot{}, func(NotchSnapshot, NotchSnapshot) bool { return false })}
	}
	if a.notch.win != nil && !a.notch.win.IsDestroyed() {
		return
	}
	rt := a.notch
	w, h := NotchWindowSize("right")
	win := mygo.NewWindow(mygo.WindowOptions{
		Title:         "Perch Notch",
		Width:         w,
		Height:        h,
		Position:      &mygo.Point{X: 0, Y: 0},
		Hidden:        true,
		Frameless:     true,
		Transparent:   true,
		AlwaysOnTop:   true,
		SkipTaskbar:   true,
		Panel:         true,
		DisableFocus:  true,
		DisableResize: true,
		DisableMove:   false, // P0: DisableMove blocks programmatic SetBounds on Windows
		DisableShadow: true,
		Vibrancy:      mygo.VibrancyNone,
		CornerRadius:  0,
		Opacity:       1.0,
		Content: ui.View(func() {
			renderNotchView(rt.sig, a.notchCallbacks())
		}),
	})
	rt.win = win
	rt.hasLastBnds = false
	rt.lastInputKey = ""
	win.OnClose(func(e *mygo.CloseEvent) {
		if !a.quitting.Load() {
			e.PreventDefault()
			a.undock()
		}
	})
}

func (a *perchApp) notchCallbacks() notchCallbacks {
	return notchCallbacks{
		OnPointer: a.onNotchPointer,
		Menu:      a.buildNotchMenu,
	}
}

// notion: snapshot construction has to happen on the main thread (runtime view state) but
// reads app config under a.mu, so background pushModel calls RunOnMain first.
func (a *perchApp) applyNotch() {
	if a.notch == nil {
		return
	}
	rt := a.notch
	if rt.win == nil || rt.win.IsDestroyed() {
		return
	}
	a.mu.Lock()
	docked := a.winState.Docked
	hidden := a.winState.Hidden
	show := EffectiveNotchShow(a.cfg, a.winState)
	label := a.winState.NotchMonitor
	a.mu.Unlock()
	if rt.Dragging && rt.DragLabel != "" {
		label = rt.DragLabel
	}

	if !docked {
		if rt.WinVisible {
			rt.win.Hide()
			rt.WinVisible = false
		}
		rt.win.SetInputRegion(nil)
		rt.lastInputKey = ""
		return
	}

	visible := !hidden && show != "hide"
	if !visible {
		if rt.WinVisible {
			rt.win.Hide()
			rt.WinVisible = false
		}
		return
	}
	if !rt.WinVisible {
		rt.win.ShowInactive()
		rt.WinVisible = true
	}

	snap := a.buildNotchSnapshot()
	rt.sig.Set(snap)

	winW, winH := NotchWindowSize(snap.Edge)
	if rt.Dragging {
		winW, winH = NotchWindowSize(rt.DragEdge)
	}
	var area Rect2D
	if rt.Dragging && rt.DragArea.Width > 0 {
		area = rt.DragArea
	} else {
		area = rect2D(notchDisplayForLabel(label).WorkArea)
	}
	along := 0.5
	if rt.Dragging {
		along = rt.DragAlong
	} else {
		a.mu.Lock()
		al, ok := a.winState.NotchAlong[snap.Edge]
		if !ok {
			al = 0.5
		}
		along = clampFloat(al, 0, 1)
		a.mu.Unlock()
	}
	x, y := NotchBoundsOn(snap.Edge, along, winW, winH, area)
	b := mygo.Rectangle{X: x, Y: y, Width: winW, Height: winH}
	if !rt.hasLastBnds || rt.lastBounds != b {
		rt.win.SetBounds(b)
		rt.lastBounds = b
		rt.hasLastBnds = true
	}
	rects := notchInputRects(snap)
	key := fmt.Sprintf("%v", rects)
	if key != rt.lastInputKey {
		rt.win.SetInputRegion(rects)
		rt.lastInputKey = key
	}
}

// notchGripAlong gives the six-dot carry grip's centre along the edge, past
// the far end of the pill (the pill is centred on the rings).
func notchGripAlong(pillLen float32) float32 {
	return float32(notchLong)/2 + pillLen/2 + notchGripOffset
}

// notchGripAt says whether (depth, along) is on the six-dot carry grip.
func notchGripAt(depth, along, pillLen float32) bool {
	cy := float32(notchPillDepth) / 2
	return math.Abs(float64(depth-cy)) <= notchGripHot && math.Abs(float64(along-notchGripAlong(pillLen))) <= notchGripHot
}

// notchInputRects returns the DIP rectangles (window-relative) that take the mouse.
func notchInputRects(snap NotchSnapshot) []mygo.Rectangle {
	W, H := snap.Width, snap.Height
	edge := snap.Edge
	center := float32(notchLong) / 2
	if snap.Folded {
		// wake band: small pill plus notchWakeBand inward and a little along slack
		return []mygo.Rectangle{notchLocalRect(edge, W, H, 0, float32(notchRestDepth+notchWakeBand), center-float32(notchRestLen/2+8), center+float32(notchRestLen/2+8))}
	}
	pillLen, _ := NotchPillLayout(len(snap.Cells))
	rects := []mygo.Rectangle{
		notchLocalRect(edge, W, H, 0, notchPillDepth, center-pillLen/2-notchFilletR, center+pillLen/2+notchFilletR),
	}
	// six-dot carry grip at the far end of the pill
	cy := float32(notchPillDepth) / 2
	gripAlong := notchGripAlong(pillLen)
	rects = append(rects, notchLocalRect(edge, W, H, cy-notchGripHot, cy+notchGripHot, gripAlong-notchGripHot, gripAlong+notchGripHot))
	if snap.CardVisible && snap.Hover >= 0 {
		top, ch := notchCardGeom(snap)
		rects = append(rects, notchCardRect(snap))
		// bridge the tail gap so crossing from the pill to the card stays hot
		rects = append(rects, notchLocalRect(edge, W, H, notchPillDepth, notchCardDepth, top, top+ch))
	}
	return rects
}

func notchCardHeight(card notchCard) float32 {
	// Mirrors drawNotchCard: 16px padding, 6px column gaps, and per-child line heights.
	h := float32(2*notchCardPad + 20) // head row (icon 16 / title line)
	children := 1
	if strings.TrimSpace(card.Subtitle) != "" {
		h += 15
		children++
	}
	if strings.TrimSpace(card.Stale) != "" {
		h += 13
		children++
	}
	if strings.TrimSpace(card.Error) != "" {
		h += 30
		children++
	}
	if n := len(card.Windows); n > 0 {
		// rule + per row (label 15 + bar 4 + used 13 + inner gaps 6 = 38)
		h += 1 + float32(n)*38
		children += 1 + n
	}
	h += 12 // footer hint
	children++
	h += float32(children-1) * 6
	if h < 80 {
		h = 80
	}
	if h > float32(notchLong)-2*notchCardMargin {
		h = float32(notchLong) - 2*notchCardMargin
	}
	return h
}

// notchStaticCardGeom returns the target card top along the edge and its extent along the edge.
// The extent is the card's height on vertical edges and its width on horizontal edges.
func notchStaticCardGeom(snap NotchSnapshot) (float32, float32) {
	size := notchCardHeight(snap.Card)
	if !NotchEdgeIsVertical(snap.Edge) {
		size = notchCardW
	}
	center := float32(notchLong) / 2
	if snap.Hover >= 0 && snap.Hover < len(snap.Cells) {
		_, centers := NotchPillLayout(len(snap.Cells))
		center = centers[snap.Hover]
	}
	top := center - size/2
	maxTop := float32(notchLong) - notchCardMargin - size
	if top < notchCardMargin {
		top = notchCardMargin
	}
	if top > maxTop {
		top = maxTop
	}
	if top < notchCardMargin {
		top = notchCardMargin
	}
	return top, size
}

// notchCardGeom returns the card's along-axis top (animated when set on the snapshot) and extent.
func notchCardGeom(snap NotchSnapshot) (float32, float32) {
	if snap.CardVisible && snap.CardTop != 0 && snap.CardH > 0 {
		return snap.CardTop, snap.CardH
	}
	return notchStaticCardGeom(snap)
}

// notchCardRect returns the card's rectangle in window pixels, accounting for edge orientation.
func notchCardRect(snap NotchSnapshot) mygo.Rectangle {
	top, size := notchCardGeom(snap)
	if NotchEdgeIsVertical(snap.Edge) {
		return notchLocalRect(snap.Edge, snap.Width, snap.Height, notchCardDepth, notchCardDepth+notchCardW, top, top+size)
	}
	return notchLocalRect(snap.Edge, snap.Width, snap.Height, notchCardDepth, notchCardDepth+notchCardHeight(snap.Card), top, top+size)
}

// notchPillCenterInWindow returns the window coordinates of ring i (or the pill center).
func notchPillCenterInWindow(edge string, W, H int, i, n int) (float32, float32) {
	_, centers := NotchPillLayout(n)
	center := float32(notchLong) / 2
	var along float32 = center
	if i >= 0 && i < len(centers) {
		along = centers[i]
	}
	return notchLocal(edge, W, H, notchPillDepth/2, along)
}

// --- window state transitions ---

func (a *perchApp) dock(edge string, along float64, monitorLabel string) {
	edge = normalizeNotchEdge(edge)
	a.mu.Lock()
	if a.winState.Docked {
		a.mu.Unlock()
		return
	}
	if a.win != nil && !a.win.IsDestroyed() {
		b := a.win.Bounds()
		a.winState.HasPosition = true
		a.winState.X = b.X
		a.winState.Y = b.Y
		a.winState.Hidden = a.winState.Hidden || !a.win.IsVisible()
	}
	a.winState.Docked = true
	a.winState.NotchEdge = edge
	a.winState.NotchEdgeLocal = edge
	a.winState.NotchOverrideAt = time.Now().UnixMilli()
	if a.winState.NotchAlong == nil {
		a.winState.NotchAlong = map[string]float64{}
	}
	a.winState.NotchAlong[edge] = clampFloat(along, 0, 1)
	a.winState.NotchMonitor = monitorLabel
	show := EffectiveNotchShow(a.cfg, a.winState)
	a.persistStateLocked()
	a.mu.Unlock()

	mygo.RunOnMain(func() {
		if a.win != nil && !a.win.IsDestroyed() {
			a.win.Hide()
		}
		a.ensureNotchWindow()
		if a.notch == nil {
			return
		}
		rt := a.notch
		rt.setFolded(show == "hover", false, time.Now())
		rt.Hover = -1
		rt.CardVisible = false
		rt.LeaveStart = time.Time{}
		rt.Dragging = false
		rt.hasLastBnds = false
		rt.cardHover = -2
		rt.refreshing = nil
		a.applyNotch()
		a.rebuildTrayMenu()
	})
}

func (a *perchApp) undock() {
	a.mu.Lock()
	if !a.winState.Docked {
		a.mu.Unlock()
		return
	}
	a.winState.Docked = false
	a.winState.Hidden = false
	a.persistStateLocked()
	a.mu.Unlock()

	mygo.RunOnMain(func() {
		if a.notch != nil {
			a.notch.Dragging = false
			a.notch.setFolded(false, false, time.Now())
			a.notch.Hover = -1
			a.notch.CardVisible = false
			a.notch.WinVisible = false
			a.notch.cardHover = -2
			a.notch.refreshing = nil
			if a.notch.win != nil && !a.notch.win.IsDestroyed() {
				a.notch.win.Hide()
				a.notch.win.SetInputRegion(nil)
			}
			a.notch.lastInputKey = ""
		}
		if a.win != nil && !a.win.IsDestroyed() {
			b := a.win.Bounds()
			nx, ny := a.clampOnCurrentDisplays(true, b.X, b.Y, b.Width, b.Height)
			a.suppressMv.Store(true)
			if nx != b.X || ny != b.Y {
				a.win.SetPosition(nx, ny)
			}
			a.suppressMv.Store(false)
			a.win.ShowInactive()
		}
		a.pushModel(true)
		a.rebuildTrayMenu()
	})
}

func (a *perchApp) toggleDock() {
	if a.isDocked() {
		a.undock()
		return
	}
	edge := "right"
	along := 0.5
	label := ""
	if a.win != nil && !a.win.IsDestroyed() && a.win.IsVisible() {
		b := a.win.Bounds()
		disp := mygo.Screen.DisplayNearestPoint(mygo.Point{X: b.X + b.Width/2, Y: b.Y + b.Height/2})
		area := rect2D(disp.WorkArea)
		fb := Rect2D{X: b.X, Y: b.Y, Width: b.Width, Height: b.Height}
		best := 1 << 30
		for _, c := range []struct {
			e string
			d int
		}{
			{"left", fb.X - area.X},
			{"right", area.X + area.Width - (fb.X + fb.Width)},
			{"top", fb.Y - area.Y},
			{"bottom", area.Y + area.Height - (fb.Y + fb.Height)},
		} {
			if c.d < best {
				best = c.d
				edge = c.e
			}
		}
		along = notchAlongFromWindow(edge, fb, area)
		label = disp.Label
	} else {
		a.mu.Lock()
		edge = EffectiveNotchEdge(a.cfg, a.winState)
		a.mu.Unlock()
		label = notchDisplayForLabel("").Label
	}
	a.dock(edge, along, label)
}

func (a *perchApp) setNotchEdge(edge string) {
	edge = normalizeNotchEdge(edge)
	a.mu.Lock()
	wasDocked := a.winState.Docked
	a.winState.NotchEdgeLocal = edge
	a.winState.NotchEdge = edge
	a.winState.NotchOverrideAt = time.Now().UnixMilli()
	if a.winState.NotchAlong == nil {
		a.winState.NotchAlong = map[string]float64{}
	}
	if _, ok := a.winState.NotchAlong[edge]; !ok {
		a.winState.NotchAlong[edge] = 0.5
	}
	a.persistStateLocked()
	a.mu.Unlock()
	mygo.RunOnMain(func() {
		if wasDocked && a.notch != nil {
			a.mu.Lock()
			hv := EffectiveNotchShow(a.cfg, a.winState) == "hover"
			a.mu.Unlock()
			a.notch.setFolded(hv, true, time.Now())
			a.notch.hasLastBnds = false
			a.applyNotch()
		}
		a.rebuildTrayMenu()
	})
}

func (a *perchApp) recentreNotch() {
	a.mu.Lock()
	edge := EffectiveNotchEdge(a.cfg, a.winState)
	if a.winState.NotchAlong == nil {
		a.winState.NotchAlong = map[string]float64{}
	}
	a.winState.NotchAlong[edge] = 0.5
	a.winState.NotchMonitor = ""
	a.persistStateLocked()
	a.mu.Unlock()
	mygo.RunOnMain(func() {
		if a.notch != nil {
			a.notch.hasLastBnds = false
			a.applyNotch()
		}
	})
}

func (a *perchApp) setNotchShowLocal(mode string) {
	mode = normalizeNotchShow(mode)
	a.mu.Lock()
	a.winState.NotchShowLocal = mode
	a.winState.NotchOverrideAt = time.Now().UnixMilli()
	a.persistStateLocked()
	a.mu.Unlock()
	mygo.RunOnMain(func() {
		if a.notch != nil {
			now := time.Now()
			switch mode {
			case "show":
				a.notch.setFolded(false, true, now)
			case "hover":
				if a.notch.Hover < 0 {
					a.notch.setFolded(true, true, now)
					a.notch.CardVisible = false
				}
			case "hide":
				a.notch.setFolded(true, true, now)
				a.notch.Hover = -1
				a.notch.CardVisible = false
			}
			a.applyNotch()
		}
		a.rebuildTrayMenu()
	})
}

// applyNotchConfig reacts to declarative config hot-reloads.
func (a *perchApp) applyNotchConfig(oldCfg, newCfg Config) {
	a.mu.Lock()
	docked := a.winState.Docked
	show := EffectiveNotchShow(newCfg, a.winState)
	edge := EffectiveNotchEdge(newCfg, a.winState)
	recenter := newCfg.NotchRecentreAt > a.winState.NotchRecentreAt
	slotChanged := strings.Join(oldCfg.NotchSlots, "\x00") != strings.Join(newCfg.NotchSlots, "\x00")
	edgeAdopted := false
	if cfgEdge := normalizeNotchEdge(newCfg.NotchEdge); cfgEdge != normalizeNotchEdge(a.winState.NotchCfgEdge) {
		// The settings page changed the docked edge: adopt it even though the local
		// drag override may look newer, then keep treating it as the config default.
		a.winState.NotchCfgEdge = cfgEdge
		a.winState.NotchEdge = cfgEdge
		a.winState.NotchEdgeLocal = cfgEdge
		a.winState.NotchOverrideAt = time.Now().UnixMilli()
		edge = cfgEdge
		edgeAdopted = true
		a.persistStateLocked()
	}
	if recenter {
		a.winState.NotchRecentreAt = newCfg.NotchRecentreAt
		if a.winState.NotchAlong == nil {
			a.winState.NotchAlong = map[string]float64{}
		}
		a.winState.NotchAlong[edge] = 0.5
		a.persistStateLocked()
	}
	a.mu.Unlock()
	if !docked && !slotChanged {
		return
	}
	mygo.RunOnMain(func() {
		if a.notch == nil {
			return
		}
		rt := a.notch
		if recenter || edgeAdopted {
			rt.hasLastBnds = false
		}
		showChanged := oldCfg.NotchShow != newCfg.NotchShow || recenter
		if showChanged || slotChanged {
			now := time.Now()
			switch show {
			case "show":
				rt.setFolded(false, true, now)
			case "hover":
				rt.setFolded(rt.Hover < 0, true, now)
			case "hide":
				rt.setFolded(true, true, now)
				rt.Hover = -1
				rt.CardVisible = false
			}
			if slotChanged {
				rt.Hover = -1
				rt.CardVisible = false
				rt.cardHover = -2
			}
		}
		a.applyNotch()
		a.rebuildTrayMenu()
	})
}

// --- cursor polling state machine (main thread) ---

func (a *perchApp) startNotchPoller() {
	go func() {
		t := time.NewTicker(notchPollInterval)
		defer t.Stop()
		for {
			select {
			case <-a.ctx.Done():
				return
			case <-t.C:
				if !a.isDocked() || a.quitting.Load() {
					continue
				}
				mygo.RunOnMain(a.notchTick)
			}
		}
	}()
}

func (a *perchApp) notchTick() {
	rt := a.notch
	if rt == nil || rt.win == nil || rt.win.IsDestroyed() || rt.Dragging {
		if rt != nil && rt.Dragging {
			a.notchDragTick()
		}
		return
	}
	a.mu.Lock()
	if !a.winState.Docked {
		a.mu.Unlock()
		return
	}
	hidden := a.winState.Hidden
	show := EffectiveNotchShow(a.cfg, a.winState)
	a.mu.Unlock()
	if hidden || show == "hide" {
		return
	}
	if rt.animating(time.Now()) {
		// Keep repainting while the fold, card glide or refresh spinner is in flight.
		defer a.applyNotch()
	}
	cur := mygo.Screen.CursorScreenPoint()
	curR := Rect2D{X: cur.X, Y: cur.Y, Width: 1, Height: 1}

	// Work out which window area the cursor is in using local (depth, along) units.
	bounds := rt.win.Bounds()
	snap := a.buildNotchSnapshot()
	depth, along, inside := notchCursorLocal(snap.Edge, bounds, cur)
	inHot := inside && pointInInputRects(notchInputRects(snap), curR, bounds)

	now := time.Now()
	if snap.Folded {
		rt.setGripState(false, false, now)
		if inHot {
			rt.setFolded(false, true, now)
			rt.Hover = -1
			rt.CardVisible = false
			rt.LeaveStart = time.Time{}
			a.applyNotch()
		}
		return
	}

	if !inHot {
		rt.setGripState(false, false, now)
		if rt.LeaveStart.IsZero() {
			rt.LeaveStart = now
		}
		if now.Before(rt.FoldHoldTill) {
			return
		}
		changed := false
		if rt.CardVisible && now.Sub(rt.LeaveStart) >= notchHideDelay {
			rt.CardVisible = false
			rt.Hover = -1
			changed = true
		}
		if show == "hover" && now.Sub(rt.LeaveStart) >= notchFoldGrace {
			rt.setFolded(true, true, now)
			rt.Hover = -1
			rt.CardVisible = false
			rt.LeaveStart = time.Time{}
			changed = true
		}
		if changed {
			a.applyNotch()
		}
		return
	}
	rt.LeaveStart = time.Time{}

	// grip hover: the six dots swell under the pointer
	{
		pillLen, _ := NotchPillLayout(len(snap.Cells))
		rt.setGripState(notchGripAt(depth, along, pillLen), rt.Dragging, now)
	}

	// hovered ring
	hover := -1
	if depth >= 0 && depth <= notchPillDepth+8 {
		_, centers := NotchPillLayout(len(snap.Cells))
		best := float32(1e9)
		for i, c := range centers {
			d := float32(math.Abs(float64(along - c)))
			if d < notchRing/2+4 && d < best {
				best = d
				hover = i
			}
		}
	}
	if hover < 0 && inHot && rt.CardVisible && rt.Hover >= 0 {
		// Keep the open card when the pointer moves onto the card, tail or carry grip,
		// but not when it sits on bare pill between rings (hovering off the rings closes it).
		pillLen, _ := NotchPillLayout(len(snap.Cells))
		pillCenter := float32(notchLong) / 2
		pillStart := pillCenter - pillLen/2 - notchFilletR
		pillEnd := pillCenter + pillLen/2 + notchFilletR
		inPillZone := depth <= notchPillDepth+8 && along >= pillStart && along <= pillEnd
		inGripZone := notchGripAt(depth, along, pillLen)
		overCard := depth > notchPillDepth+8
		if now.Before(rt.FoldHoldTill) || inGripZone || overCard || !inPillZone {
			hover = rt.Hover
		}
	}
	if hover != rt.Hover || (hover >= 0 && !rt.CardVisible) {
		rt.Hover = hover
		rt.CardVisible = hover >= 0
		a.applyNotch()
	}
}

func notchCursorLocal(edge string, b mygo.Rectangle, cur mygo.Point) (depth, along float32, inside bool) {
	relX := float32(cur.X - b.X)
	relY := float32(cur.Y - b.Y)
	inside = relX >= 0 && relY >= 0 && relX <= float32(b.Width) && relY <= float32(b.Height)
	var x, y float32
	switch edge {
	case "left":
		x, y = relX, relY
	case "top":
		x, y = relY, relX
	case "bottom":
		x, y = float32(b.Height)-relY, relX
	default:
		x, y = float32(b.Width)-relX, relY
	}
	return x, y, inside
}

func pointInInputRects(rects []mygo.Rectangle, cur Rect2D, bounds mygo.Rectangle) bool {
	px := cur.X - bounds.X
	py := cur.Y - bounds.Y
	for _, r := range rects {
		if px >= r.X && px < r.X+r.Width && py >= r.Y && py < r.Y+r.Height {
			return true
		}
	}
	return false
}

// --- pointer / drag ---

func (a *perchApp) onNotchPointer(ev ui.PointerEvent) {
	rt := a.notch
	if rt == nil || rt.win == nil {
		return
	}
	a.mu.Lock()
	docked := a.winState.Docked
	a.mu.Unlock()
	if !docked {
		return
	}
	// Convert window coordinates into local (depth, along).
	edge := rt.DragEdge
	if !rt.Dragging {
		a.mu.Lock()
		edge = EffectiveNotchEdge(a.cfg, a.winState)
		a.mu.Unlock()
	}
	bounds := rt.win.Bounds()
	cx := int(math.Round(float64(ev.Window.X))) + bounds.X
	cy := int(math.Round(float64(ev.Window.Y))) + bounds.Y
	depth, along, _ := notchCursorLocal(edge, bounds, mygo.Point{X: cx, Y: cy})
	snap := a.buildNotchSnapshot()

	switch ev.Kind {
	case ui.PointerPress:
		if ev.Button != 0 {
			return
		}
		pillLen, centers := NotchPillLayout(len(snap.Cells))
		inGrip := notchGripAt(depth, along, pillLen) && !snap.Folded
		rt.PressActive = true
		rt.PressAlt = ev.Mods&ui.Alt != 0
		rt.PressX = ev.Window.X
		rt.PressY = ev.Window.Y
		rt.PressMoved = false
		rt.PressHover = -1
		if depth <= notchPillDepth+8 {
			best := float32(1e9)
			for i, c := range centers {
				d := float32(math.Abs(float64(along - c)))
				if d < notchRing/2+4 && d < best {
					best = d
					rt.PressHover = i
				}
			}
		}
		if inGrip {
			a.beginNotchCarry(true)
		}
	case ui.PointerMove:
		if !rt.PressActive || rt.Dragging {
			return
		}
		dx := float64(ev.Window.X - rt.PressX)
		dy := float64(ev.Window.Y - rt.PressY)
		if dx*dx+dy*dy > notchDragSlop*notchDragSlop {
			rt.PressMoved = true
		}
		if rt.PressAlt && rt.PressMoved && !rt.Dragging {
			a.beginNotchCarry(false)
		}
	case ui.PointerRelease:
		if rt.Dragging {
			a.endNotchCarry()
			rt.PressActive = false
			return
		}
		if rt.PressActive && !rt.PressMoved && ev.Button == 0 && !snap.Folded && rt.PressHover >= 0 && rt.PressHover < len(snap.Cells) {
			cell := snap.Cells[rt.PressHover]
			rt.PressActive = false
			rt.PressMoved = false
			if cell.Key != "__empty" {
				rt.markRefreshing(cell.Provider, time.Now(), notchSpinDur)
				a.applyNotch()
				go a.refreshProvider(cell.Provider)
			}
			return
		}
		rt.PressActive = false
		rt.PressMoved = false
	case ui.PointerCancel:
		if rt.Dragging {
			a.endNotchCarry()
		}
		rt.PressActive = false
		rt.PressMoved = false
	}
}

func (a *perchApp) beginNotchCarry(fromGrip bool) {
	rt := a.notch
	if rt == nil {
		return
	}
	a.mu.Lock()
	if !a.winState.Docked {
		a.mu.Unlock()
		return
	}
	edge := EffectiveNotchEdge(a.cfg, a.winState)
	al, ok := a.winState.NotchAlong[edge]
	if !ok {
		al = 0.5
	}
	label := a.winState.NotchMonitor
	a.mu.Unlock()
	disp := notchDisplayForLabel(label)
	cursor := mygo.Screen.CursorScreenPoint()
	rt.Dragging = true
	rt.setGripState(false, true, time.Now())
	rt.setFolded(false, true, time.Now())
	rt.Hover = -1
	rt.CardVisible = false
	rt.LeaveStart = time.Time{}
	rt.cardHover = -2
	area := rect2D(disp.WorkArea)
	rt.DragLabel = disp.Label
	rt.DragArea = area
	// The carry keeps the window's centre where it was relative to the pointer, so
	// taking it up does not move the notch out from under the pointer.
	oldW, oldH := NotchWindowSize(edge)
	rt.DragOffset = notchWindowCenterAlong(edge, clampFloat(al, 0, 1), oldW, oldH, area) - notchCursorAlong(edge, cursor)
	if fromGrip {
		if ne := NotchEdgeForCursor(edge, cursor.X, cursor.Y, area, notchEdgeSticky); ne != edge {
			edge = ne
			rt.DragOffset = 0
		}
	}
	w, h := NotchWindowSize(edge)
	rt.DragEdge = edge
	rt.DragAlong = notchAlongForCenter(edge, notchCursorAlong(edge, cursor)+rt.DragOffset, w, h, area)
	rt.hasLastBnds = false
	a.applyNotch()
}

func (a *perchApp) notchDragTick() {
	rt := a.notch
	if rt == nil || !rt.Dragging {
		return
	}
	cursor := mygo.Screen.CursorScreenPoint()
	disp := mygo.Screen.DisplayNearestPoint(cursor).Label
	dispD := notchDisplayForLabel(disp)
	area := rect2D(dispD.WorkArea)
	prevEdge := rt.DragEdge
	edge := NotchEdgeForCursor(prevEdge, cursor.X, cursor.Y, area, notchEdgeSticky)
	offset := rt.DragOffset
	if edge != prevEdge {
		offset = 0 // another edge takes the notch centred on the pointer
	}
	w, h := NotchWindowSize(edge)
	along := notchAlongForCenter(edge, notchCursorAlong(edge, cursor)+offset, w, h, area)
	changed := edge != prevEdge || disp != rt.DragLabel || math.Abs(along-rt.DragAlong) > 0.0005
	rt.DragEdge = edge
	rt.DragOffset = offset
	rt.DragAlong = along
	rt.DragLabel = disp
	rt.DragArea = area
	if changed {
		rt.hasLastBnds = false
		a.applyNotch()
	}
}

func (a *perchApp) endNotchCarry() {
	rt := a.notch
	if rt == nil || !rt.Dragging {
		return
	}
	edge := rt.DragEdge
	along := rt.DragAlong
	label := rt.DragLabel
	rt.Dragging = false
	rt.setGripState(false, false, time.Now())
	rt.PressActive = false
	rt.PressMoved = false
	a.mu.Lock()
	a.winState.Docked = true
	a.winState.NotchEdge = edge
	a.winState.NotchEdgeLocal = edge
	a.winState.NotchOverrideAt = time.Now().UnixMilli()
	if a.winState.NotchAlong == nil {
		a.winState.NotchAlong = map[string]float64{}
	}
	a.winState.NotchAlong[edge] = clampFloat(along, 0, 1)
	a.winState.NotchMonitor = label
	show := EffectiveNotchShow(a.cfg, a.winState)
	a.persistStateLocked()
	a.mu.Unlock()
	rt.setFolded(show == "hover", true, time.Now())
	rt.Hover = -1
	rt.CardVisible = false
	rt.cardHover = -2
	rt.hasLastBnds = false
	a.applyNotch()
	a.rebuildTrayMenu()
}

// --- free HUD -> notch docking ---

// maybeDockFromFreeWindow checks whether the free HUD window sits against a work-area edge
// and, if so, docks it into notch mode. Must run on the main thread.
func (a *perchApp) maybeDockFromFreeWindow() {
	if a.win == nil || a.win.IsDestroyed() || !a.win.IsVisible() || a.isDocked() {
		return
	}
	a.mu.Lock()
	if a.winState.Locked {
		a.mu.Unlock()
		return
	}
	a.mu.Unlock()
	b := a.win.Bounds()
	if b.Width <= 0 || b.Height <= 0 {
		return
	}
	disp := mygo.Screen.DisplayNearestPoint(mygo.Point{X: b.X + b.Width/2, Y: b.Y + b.Height/2})
	wa := disp.WorkArea
	area := rect2D(wa)
	fb := Rect2D{X: b.X, Y: b.Y, Width: b.Width, Height: b.Height}
	dl := fb.X - area.X
	dr := area.X + area.Width - (fb.X + fb.Width)
	dt := fb.Y - area.Y
	db := area.Y + area.Height - (fb.Y + fb.Height)
	edge := ""
	minD := notchDockMargin + 1
	for _, c := range []struct {
		e string
		d int
	}{{"left", dl}, {"right", dr}, {"top", dt}, {"bottom", db}} {
		if c.d < minD {
			minD = c.d
			edge = c.e
		}
	}
	if edge == "" {
		return
	}
	along := notchAlongFromWindow(edge, fb, area)
	a.dock(edge, along, disp.Label)
}

func (a *perchApp) refreshProvider(provider string) {
	provider = strings.TrimSpace(provider)
	if provider == "" {
		a.triggerManualRefresh()
		return
	}
	if a.fixturePath != "" {
		// fixture runs are hermetic; clicking just republishes the current model
		a.pushModel(false)
		return
	}
	a.mu.Lock()
	if a.refreshing {
		a.mu.Unlock()
		return
	}
	a.refreshing = true
	client := a.client
	a.mu.Unlock()
	a.pushModel(false)
	data, err := client.RefreshLive(a.ctx, []string{provider})
	now := time.Now()
	a.mu.Lock()
	a.refreshing = false
	if err != nil {
		a.mu.Unlock()
		a.pushModel(false)
		return
	}
	a.rawAccounts = data
	a.connected = true
	a.updatedAt = now
	a.mu.Unlock()
	a.history.Record(data, now)
	a.history.FlushIfDue(now, historyMinFlushGap)
	_ = WriteJSONAtomic(a.indexPath, BuildSanitizedIndex(data, now))
	a.pushModel(true)
}
