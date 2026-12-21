package main

import (
	"fmt"
	"math"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// Notch mode geometry constants, matching the codenotch reference (DIPs).
const (
	notchVertW          = 360
	notchLong           = 650
	notchPillDepth      = 70.0
	notchPillPad        = 18.0
	notchPillGap        = 14.0
	notchRing           = 44.0
	notchCellH          = 68.0  // ring 44 + gap 6 + percentage line 18
	notchPillMaxLen     = 510.0 // leaves room past the pill for the six-dot grip
	notchFilletR        = 38.7
	notchPillRadius     = 20.0
	notchEdgeW          = 2.5
	notchRestDepth      = 10.0
	notchRestLen        = 79.0
	notchRestRadius     = 6.0
	notchWakeBand       = 34.0
	notchTailGap        = 10.5
	notchTailLen        = 28.2
	notchFlatPad        = 18.0 // flat edges: pill end padding along the edge
	notchFlatGap        = 14.0 // flat edges: gap between ring cells along the edge
	notchFlatCellW      = 44.0 // flat edges: a cell claims the ring's width along the edge
	notchFlatTop        = 12.0 // flat edges: pill padding above the cell stack (in depth)
	notchFlatDepth      = 92.0 // flat edges: 12 padding each side + the 68-tall cell
	notchCardW          = 246.0
	notchCardPad        = 16.0
	notchCardRadius     = 16.0
	notchCardMargin     = 8.0
	notchGripOffset     = 30.0  // rest grip centre beyond the pill body, along the edge
	notchGripOutline    = 0.9   // contrasting halo around each dot, so the grip reads on any backdrop
	notchGripHot        = 26.3  // codenotch gripHotZone 140px at its 0.376 scale
	notchGripPitch      = 11.66 // dot centre to dot centre (31px at codenotch's 0.376 scale)
	notchGripDotR       = 3.57  // gripDot 19px diameter at the same scale
	notchGripGrow       = 0.3   // dots swell 30% under the pointer (hoverGrowth)
	notchGripSqDot      = 0.7   // held dots squeeze to 0.7 size
	notchGripSqPitch    = 0.82  // and 0.82 spacing
	notchGripAnimDur    = 140 * time.Millisecond
	notchGripPressDur   = 260 * time.Millisecond
	notchGripReleaseDur = 340 * time.Millisecond
	notchRingDepth      = 22.0 // ring centre offset from the cell top
	notchPctShift       = 37.0 // percentage line centre below the ring centre
	notchRingGlyph      = 20.0 // provider mark size inside the ring
	notchTailHalf       = 16.36
	notchDockMargin     = 24
	notchDockApproach   = 4 // px closer to the edge needed when a drag starts inside the snap margin
	notchEdgeSticky     = 40.0
	notchFoldGrace      = 450 * time.Millisecond
	notchHideDelay      = 250 * time.Millisecond
	notchDragSlop       = 4.0
	notchFoldDur        = 360 * time.Millisecond
	notchCardGlideDur   = 300 * time.Millisecond
	notchCellStagger    = 0.078 // 28ms of the 360ms fold per ring
	notchCellFade       = 0.5   // 180ms of the 360ms fold
	notchPressMin       = 380 * time.Millisecond
	notchPressMax       = 6000 * time.Millisecond
	notchTurnDur        = 950 * time.Millisecond
	notchDragMaxStretch = 0.14
	notchDragStretchSpd = 2600.0
	notchPollInterval   = 12 * time.Millisecond
	notchPressPulseDur  = 430 * time.Millisecond
	notchResetAlertDur  = 8 * time.Second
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
	DragStretch float32   // 0..notchDragMaxStretch speed stretch while carried
	DragShift   float32   // local along shift of the hand during stretch, 0 outside drag
	DragDir     float32   // -1/0/+1 carried velocity direction along the edge
	WeeklyRing  string    // "off" | "inside" | "outside"
	WeeklyDash  bool      // dashed weekly ring
	BehindKnown bool      // folded rest pill follows the sampled backdrop
	BehindDark  bool      // sampled backdrop is dark (rest pill turns light)
	AA          string    // border anti-aliasing tier
	Accent      string    // Magpie accent "#rrggbb", "" for default
	Scale       float32   // notch size factor (0.5..1.25 in 0.05 steps)
	BorderW     float32   // notch outline width in logical DIPs (0..3)
	BorderColor string    // #rrggbb outline colour
	BorderAlpha float32   // 0..1 outline opacity
	CellScale   []float32 // per-cell hover scale (1 = rest, >1 = hovered)
	GripHover   float32   // animated 0..1 pointer-over-grip growth
	GripSqueeze float32   // animated 0..1 squeeze while carried
	GripSep     float32   // animated 0..1 dots divided out of the pill
	Hover       int
	PressedRing int // ring held down (scale feedback), -1 for none
	Alert       *notchResetAlert
	AlertT      float32
	Cells       []notchCell
	Card        notchCard
	Lang        string
}

// notchResetAlert is the card shown when a quota window resets (codenotch's
// reset alert): written by evaluateAlerts on the refresh goroutine and
// rendered on the main thread.
type notchResetAlert struct {
	Provider string
	Title    string
	Subtitle string
	Status   string
	Next     string
	Icon     *providerIconAsset
	Glyph    string
	Until    time.Time
}

// resetWindowTrack remembers the previous reading of one quota window so a
// drop in usage can be recognised as a reset.
type resetWindowTrack struct {
	Used     float64
	ResetsAt string
	HasRead  bool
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
	RefreshAt  time.Time // start of the refresh turn; the Draw callback animates from it
	Used       float64   // used fraction 0..1 of the headline window
	SecondUsed float64   // used fraction 0..1 of the secondary (weekly) window
	Exhausted  bool      // used >= 100%, dims the glyph like codenotch
	HasPace    bool
	PaceTick   float32 // pace mark position in the meter's 0..1 direction
	PaceUsed   bool    // meter is showing used (vs remaining)
	PaceZone   PaceZone
	PaceDef    bool // draw the deficit gap arc
	Icon       *providerIconAsset
	Glyph      string // fallback mark when no provider logo is available
	Tone       s.Color
	SecondTone s.Color
	Windows    []notchCardWindow
	Notes      []string
	Subtitle   string
	StaleText  string
	ErrorText  string
}

type notchCardWindow struct {
	Label     string
	Group     string
	PctText   string
	ResetText string
	ValueText string
	UsedText  string
	Pct       float64
	Used      float64
	Band      int
	Tone      s.Color
	HasBar    bool
}

type notchCard struct {
	Title    string
	Subtitle string
	Stale    string
	Error    string
	Notice   string
	Notes    []string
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
	PressOnCard bool

	Notice      string
	NoticeUntil time.Time

	Dragging     bool
	DragEdge     string
	DragAlong    float64
	dragPerimOff float64 // window-centre perimeter offset from the cursor during carry
	DragCells    int
	DragStretch  float32
	DragShift    float32
	DragDir      float32
	dragVel      float64
	dragLastAt   time.Time
	dragLastPos  float64
	cardKey      string
	DragLabel    string
	DragArea     Rect2D
	// Spring-followed hand position on the work-area perimeter (px, wrapped) and
	// its velocity; the edge and along are derived from it so crossing a corner
	// carries the notch round continuously.
	dragShownPerim  float64
	dragPerimVel    float64
	dragLastAlongPx float64
	dragSpringAt    time.Time

	// Landing spring after a carry is released: the notch glides to the
	// clamped resting place with a little give past it (codenotch SETTLE).
	Landing    bool
	landEdge   string
	landLabel  string
	landAlong  float64
	landTarget float64
	landVel    float64
	landArea   Rect2D
	landLast   time.Time

	FullScreen bool // a foreground app currently covers a whole monitor

	behindAt     time.Time
	BehindKnown  bool
	BehindDark   bool
	cellScale    []float32 // per-cell hover spring, parallel to the current cells
	cellScaleVel []float64
	cellScaleAt  time.Time
	cellScaleOn  bool
	Reduced      bool

	ResetAlert   *notchResetAlert
	resetAlertAt time.Time

	lastBounds   mygo.Rectangle
	hasLastBnds  bool
	lastInputKey string
	lastSnap     NotchSnapshot // last painted snapshot, reused by idle poll ticks
	hasSnap      bool
	viewHash     uint64
	viewValid    bool
	animSeq      uint64
	animSig      *ui.Signal[uint64]

	baseValid bool
	baseRev   uint64
	baseSec   int64
	baseSnap  NotchSnapshot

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
	refreshing map[string]*notchRefresh

	gripHoverOn      bool
	GripHover        float32
	gripHoverVel     float64
	gripHoverLast    time.Time
	gripSqueezeOn    bool
	GripSqueeze      float32
	gripSqueezeFrom  float32
	gripSqueezeStart time.Time

	// Grip separation (dots out of the pill), on codenotch's GRIP_OUT/GRIP_IN curves.
	GripSep      float32
	gripSepTo    float32
	gripSepFrom  float32
	gripSepStart time.Time
}

// springStep advances a damped spring by dt (two half-steps like codenotch's
// spring in carry.html). gap = target - current; returns displacement and velocity.
func springStep(gap, velocity, dt, response, damping float64) (moved, outVel float64) {
	omega := 2 * math.Pi / response
	for i := 0; i < 2; i++ {
		h := dt / 2
		velocity += (omega*omega*(gap-moved) - 2*damping*omega*velocity) * h
		moved += velocity * h
	}
	return moved, velocity
}

// setGripState starts animated transitions when the grip's hover or held state flips.
func (rt *notchRuntime) setGripState(hover, squeeze bool, now time.Time) {
	if hover != rt.gripHoverOn {
		rt.gripHoverOn = hover
		if rt.gripHoverLast.IsZero() {
			rt.gripHoverLast = now
		}
	}
	if squeeze != rt.gripSqueezeOn {
		rt.gripSqueezeOn = squeeze
		rt.gripSqueezeFrom = rt.GripSqueeze
		rt.gripSqueezeStart = now
	}
}

func advanceGripVal(on bool, from float32, start time.Time, now time.Time, dur time.Duration, y1 float32) (float32, bool) {
	target := float32(0)
	if on {
		target = 1
	}
	if start.IsZero() {
		return target, false
	}
	t := float32(now.Sub(start)) / float32(dur)
	if t >= 1 {
		return target, false
	}
	if t < 0 {
		t = 0
	}
	return from + (target-from)*cubicBezierEase(t, 0.22, y1, 0.36, 1), true
}

func (rt *notchRuntime) advanceGrip(now time.Time) {
	// Hover growth is a quick springy spring (codenotch response .22, damping .55).
	targetHover := float64(0)
	if rt.gripHoverOn {
		targetHover = 1
	}
	if rt.Reduced {
		rt.GripHover = float32(targetHover)
		rt.gripHoverVel = 0
		rt.gripHoverLast = time.Time{}
		if rt.gripSqueezeOn {
			rt.GripSqueeze = 1
		} else {
			rt.GripSqueeze = 0
		}
		rt.gripSqueezeStart = time.Time{}
		sepTo := float32(0)
		if !rt.Folded {
			sepTo = 1
		}
		rt.GripSep = sepTo
		rt.gripSepTo = sepTo
		rt.gripSepStart = time.Time{}
		return
	}
	if rt.gripHoverLast.IsZero() {
		rt.GripHover = float32(targetHover)
		rt.gripHoverVel = 0
	} else {
		dt := now.Sub(rt.gripHoverLast).Seconds()
		if dt < 0 {
			dt = 0
		}
		if dt > 1.0/30 {
			dt = 1.0 / 30
		}
		rt.gripHoverLast = now
		gap := targetHover - float64(rt.GripHover)
		if math.Abs(gap) < 0.002 && math.Abs(rt.gripHoverVel) < 0.02 {
			rt.GripHover = float32(targetHover)
			rt.gripHoverVel = 0
			rt.gripHoverLast = time.Time{}
		} else if dt > 0 {
			moved, v := springStep(gap, rt.gripHoverVel, dt, 0.22, 0.55)
			rt.GripHover = float32(float64(rt.GripHover) + moved)
			if rt.GripHover > 1.35 {
				rt.GripHover = 1.35
			} else if rt.GripHover < -0.35 {
				rt.GripHover = -0.35
			}
			rt.gripHoverVel = v
		}
	}
	sqDur := notchGripReleaseDur
	if rt.gripSqueezeOn {
		sqDur = notchGripPressDur
	}
	var busy bool
	rt.GripSqueeze, busy = advanceGripVal(rt.gripSqueezeOn, rt.gripSqueezeFrom, rt.gripSqueezeStart, now, sqDur, 1.4)
	if !busy {
		rt.gripSqueezeStart = time.Time{}
	}
	// The dots divide out of the orb on GRIP_OUT (420ms) and return on GRIP_IN (200ms).
	sepTo := float32(0)
	if !rt.Folded {
		sepTo = 1
	}
	if sepTo != rt.gripSepTo {
		rt.gripSepFrom = rt.GripSep
		rt.gripSepTo = sepTo
		rt.gripSepStart = now
	}
	if !rt.gripSepStart.IsZero() {
		dur := 200 * time.Millisecond
		delay := time.Duration(0)
		if rt.gripSepTo == 1 {
			dur = 420 * time.Millisecond
			delay = 20 * time.Millisecond
		}
		el := now.Sub(rt.gripSepStart) - delay
		t := float32(el) / float32(dur)
		if t >= 1 {
			rt.GripSep = rt.gripSepTo
			rt.gripSepStart = time.Time{}
		} else {
			if t < 0 {
				t = 0
			}
			var e float32
			if rt.gripSepTo == 1 {
				e = cubicBezierEase(t, 0.35, 0, 0.25, 1)
			} else {
				e = cubicBezierEase(t, 0.42, 0, 1, 1)
			}
			rt.GripSep = rt.gripSepFrom + (rt.gripSepTo-rt.gripSepFrom)*e
		}
	} else {
		rt.GripSep = sepTo
	}
}

// setFolded changes the fold target, optionally animating from the rendered FoldT.
func (rt *notchRuntime) setFolded(folded bool, animate bool, now time.Time) {
	if folded && !rt.Folded {
		// The rest pill contrasts against the live backdrop, so sample it afresh
		// on every fold instead of reusing a stale probe from minutes ago.
		rt.behindAt = time.Time{}
	}
	if rt.Reduced {
		animate = false
	}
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
	if rt.foldStart.IsZero() || rt.Reduced {
		rt.FoldT = target
		rt.foldStart = time.Time{}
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
	if !rt.foldStart.IsZero() || !rt.cardStart.IsZero() || !rt.gripHoverLast.IsZero() || !rt.gripSqueezeStart.IsZero() || !rt.gripSepStart.IsZero() || rt.Landing || rt.cellScaleOn {
		return true
	}
	if rt.ResetAlert != nil && now.Sub(rt.resetAlertAt) < 180*time.Millisecond {
		return true
	}
	rt.pruneRefreshing(now)
	// The refresh turn itself is animated by the ring's Draw callback
	// (Painter.AnimationFrame), so it needs no view rebuilds here.
	return false
}

// notchPressPulseScale is codenotch's pressIn: down fast to .84 by 21%, then
// back with a small overshoot over the rest of the 430ms.
func notchPressPulseScale(t float32) float32 {
	if t <= 0 || t >= 1 {
		return 1
	}
	if t < 0.21 {
		x := t / 0.21
		e := 1 - (1-x)*(1-x)*(1-x)
		return lerpf(1, 0.84, e)
	}
	x := (t - 0.21) / 0.79
	return lerpf(0.84, 1, cubicBezierEase(x, 0.34, 1.56, 0.64, 1))
}

// advanceCellScales springs every ring toward its hover scale (1.04 for the
// hovered ring, 1.0 otherwise) and its pressed scale (.93 while held or
// refreshing), so the active ring grows and its neighbours compress back with
// a short bounce instead of snapping.
func (rt *notchRuntime) advanceCellScales(n, hover int, pressed []bool, now time.Time) []float32 {
	if n <= 0 {
		rt.cellScaleOn = false
		return nil
	}
	if len(rt.cellScale) != n {
		rt.cellScale = make([]float32, n)
		rt.cellScaleVel = make([]float64, n)
		for i := range rt.cellScale {
			rt.cellScale[i] = 1
		}
		rt.cellScaleAt = now
	}
	dt := 0.0
	if !rt.cellScaleAt.IsZero() {
		dt = now.Sub(rt.cellScaleAt).Seconds()
	}
	rt.cellScaleAt = now
	if dt > 0.05 {
		dt = 0.05
	}
	if dt < 0 {
		dt = 0
	}
	moving := false
	for i := range rt.cellScale {
		target := 1.0
		if i == hover {
			target = 1.04
		}
		if i < len(pressed) && pressed[i] {
			target = 0.93
		}
		cur := float64(rt.cellScale[i])
		if rt.Reduced {
			rt.cellScale[i] = float32(target)
			rt.cellScaleVel[i] = 0
			continue
		}
		if dt > 0 {
			moved, vel := springStep(target-cur, rt.cellScaleVel[i], dt, 0.3, 0.68)
			cur += moved
			rt.cellScaleVel[i] = vel
			if math.Abs(target-cur) < 0.0015 && math.Abs(vel) < 0.004 {
				cur = target
				rt.cellScaleVel[i] = 0
			}
			rt.cellScale[i] = float32(cur)
		}
		if math.Abs(target-cur) > 0.0015 || math.Abs(rt.cellScaleVel[i]) >= 0.004 {
			moving = true
		}
	}
	rt.cellScaleOn = moving
	out := make([]float32, n)
	copy(out, rt.cellScale)
	return out
}

const notchBehindPoll = 500 * time.Millisecond

// notchBackdropIsDark decides the rest pill's contrast direction from the
// average luminance of the strip sampled beside it.
func notchBackdropIsDark(lum float64) bool { return lum < 128 }

// sampleNotchBackdrop reads a thin strip of the screen beside the folded rest
// pill (codenotch's backdrop probe) and records whether it is dark.
func sampleNotchBackdrop(rt *notchRuntime, edge string, scale float64) bool {
	if rt.win == nil || rt.win.IsDestroyed() {
		return false
	}
	b := notchWindowBounds(rt.win)
	w, h := NotchWindowSize(edge)
	center := float32(notchLong) / 2
	offs := []float32{
		-(notchRestLen/2 + 10), -(notchRestLen/2 + 24),
		notchRestLen/2 + 10, notchRestLen/2 + 24,
	}
	sc := float32(scale)
	if sc <= 0 {
		sc = 1
	}
	var sum float64
	n := 0
	for _, off := range offs {
		for _, d := range []float32{3, 7} {
			lx, ly := notchLocal(edge, w, h, d, center+off)
			if lum, ok := screenLuminanceAt(b.X+int(math.Round(float64(lx*sc))), b.Y+int(math.Round(float64(ly*sc)))); ok {
				sum += lum
				n++
			}
		}
	}
	if n == 0 {
		return false
	}
	dark := notchBackdropIsDark(sum / float64(n))
	changed := !rt.BehindKnown || rt.BehindDark != dark
	rt.BehindKnown = true
	rt.BehindDark = dark
	return changed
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

// notchWindowSizeScaled returns the window bounds for a Size preset.
func notchWindowSizeScaled(edge string, scale float64) (int, int) {
	w, h := NotchWindowSize(edge)
	scale = snapNotchScale(scale)
	return int(math.Round(float64(w) * scale)), int(math.Round(float64(h) * scale))
}

// effectiveNotchScale reads the current Size preset safely from any goroutine.
func (a *perchApp) effectiveNotchScale() float64 {
	a.mu.Lock()
	defer a.mu.Unlock()
	return EffectiveNotchScale(a.cfg, a.winState)
}

// notchScaleRects scales base-space hit rectangles into window DIPs.
func notchScaleRects(rects []mygo.Rectangle, scale float32) []mygo.Rectangle {
	if scale <= 0 || scale == 1 {
		return rects
	}
	out := make([]mygo.Rectangle, len(rects))
	for i, r := range rects {
		out[i] = mygo.Rectangle{
			X:      int(math.Round(float64(float32(r.X) * scale))),
			Y:      int(math.Round(float64(float32(r.Y) * scale))),
			Width:  int(math.Round(float64(float32(r.Width) * scale))),
			Height: int(math.Round(float64(float32(r.Height) * scale))),
		}
	}
	return out
}

func notchPillDepthFor(edge string) float32 {
	if NotchEdgeIsVertical(edge) {
		return float32(notchPillDepth)
	}
	return float32(notchFlatDepth)
}

func notchCardDepthFor(edge string) float32 {
	return notchPillDepthFor(edge) + float32(notchTailGap+notchTailLen)
}

func notchCellScaleFor(edge string, n int) float32 {
	if NotchEdgeIsVertical(edge) {
		return notchCellScale(n)
	}
	avail := notchPillMaxLen - 2*notchFlatPad - float64(n-1)*notchFlatGap
	f := avail / (float64(n) * notchFlatCellW)
	if f > 1 {
		return 1
	}
	if f < 0.5 {
		f = 0.5
	}
	return float32(f)
}

// NotchPillLayoutFor returns the pill length and ring centres along the edge for
// the given edge: rings stacked with their labels below on side edges, and
// rings side by side with labels beneath them in depth on flat edges.
func NotchPillLayoutFor(edge string, n int) (float32, []float32) {
	if n < 1 {
		n = 1
	}
	if NotchEdgeIsVertical(edge) {
		return NotchPillLayout(n)
	}
	f := notchCellScaleFor(edge, n)
	cellW := float32(notchFlatCellW) * f
	length := float32(2*notchFlatPad) + float32(n)*cellW + float32(n-1)*notchFlatGap
	center := float32(notchLong) / 2
	start := center - length/2 + notchFlatPad
	centers := make([]float32, n)
	for i := range centers {
		centers[i] = start + float32(i)*(cellW+notchFlatGap) + cellW/2
	}
	return length, centers
}

// notchCellDepths returns the ring and percentage-line depths from the screen
// edge for a cell of the given scale. On flat edges the label sits under the
// ring in depth rather than beside it along the edge.
func notchCellDepths(edge string, scale, slide float32) (ringD, pctD float32) {
	if NotchEdgeIsVertical(edge) {
		d := float32(notchPillDepth)/2 + slide
		return d, d
	}
	return notchFlatTop + float32(notchRingDepth)*scale + slide, notchFlatTop + float32(notchRingDepth+notchPctShift)*scale + slide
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
		centers[i] = start + float32(i)*(cellH+notchPillGap) + float32(notchRingDepth)*f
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
// notchAlongForCenterFree is notchAlongForCenter without clamping: during a carry
// the hand may run past the work area's end so it can travel continuously round
// a corner, with the window hanging off-screen until the edge switches.
func notchAlongForCenterFree(edge string, center float64, winW, winH int, area Rect2D) float64 {
	if NotchEdgeIsVertical(edge) {
		span := float64(area.Height - winH)
		if span <= 0 {
			return 0.5
		}
		return (center - float64(winH)/2 - float64(area.Y)) / span
	}
	span := float64(area.Width - winW)
	if span <= 0 {
		return 0.5
	}
	return (center - float64(winW)/2 - float64(area.X)) / span
}

// notchBoundsOnFree is NotchBoundsOn without clamping the along position.
func notchBoundsOnFree(edge string, along float64, winW, winH int, area Rect2D) (int, int) {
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

// Perimeter helpers follow the work-area border clockwise from the top-left
// corner; screen along coordinates use the same axes as notchLocal.
func notchPerimFromEdge(edge string, along float64, area Rect2D) float64 {
	W, H := float64(area.Width), float64(area.Height)
	X, Y := float64(area.X), float64(area.Y)
	switch edge {
	case "top":
		return along - X
	case "right":
		return W + (along - Y)
	case "bottom":
		return W + H + (X + W - along)
	default:
		return 2*W + H + (Y + H - along)
	}
}

func notchAlongFromPerim(edge string, p float64, area Rect2D) float64 {
	W, H := float64(area.Width), float64(area.Height)
	X, Y := float64(area.X), float64(area.Y)
	switch edge {
	case "top":
		return X + p
	case "right":
		return Y + (p - W)
	case "bottom":
		return X + W - (p - (W + H))
	default:
		return Y + H - (p - (2*W + H))
	}
}

// notchPerimForPoint projects a screen point onto the nearest work-area edge
// and returns its perimeter coordinate; it is continuous across corners.
func notchPerimLen(area Rect2D) float64 {
	return 2 * (float64(area.Width) + float64(area.Height))
}

func notchPerimWrap(p, perim float64) float64 {
	if perim <= 0 {
		return 0
	}
	p = math.Mod(p, perim)
	if p < 0 {
		p += perim
	}
	return p
}

// notchPerimDelta is the signed shortest displacement from a to b around the
// closed work-area border.
func notchPerimDelta(b, a, perim float64) float64 {
	if perim <= 0 {
		return 0
	}
	d := math.Mod(b-a, perim)
	if d > perim/2 {
		d -= perim
	} else if d < -perim/2 {
		d += perim
	}
	return d
}

// notchPlaceAtPerim maps a wrapped perimeter coordinate to the edge and screen
// along coordinate where the notch's hand sits.
func notchPlaceAtPerim(p float64, area Rect2D) (string, float64) {
	W, H := float64(area.Width), float64(area.Height)
	P := 2 * (W + H)
	if P <= 0 {
		return "right", float64(area.Y)
	}
	p = notchPerimWrap(p, P)
	X, Y := float64(area.X), float64(area.Y)
	switch {
	case p < W:
		return "top", X + p
	case p < W+H:
		return "right", Y + (p - W)
	case p < 2*W+H:
		return "bottom", X + W - (p - (W + H))
	default:
		return "left", Y + H - (p - (2*W + H))
	}
}

func notchPerimForPoint(area Rect2D, x, y float64) float64 {
	X, Y := float64(area.X), float64(area.Y)
	W, H := float64(area.Width), float64(area.Height)
	if W <= 0 || H <= 0 {
		return 0
	}
	u := clampFloat((x-X)/W, 0, 1)
	v := clampFloat((y-Y)/H, 0, 1)
	dl, dr := x-X, X+W-x
	dt, db := y-Y, Y+H-y
	// Each corner's linear coordinate matches the edge projections exactly and
	// stays continuous round the corner; bilinear weights keep the whole map
	// continuous through the interior too.
	pTL := dl - dt
	pTR := W + dt - dr
	pBR := W + H + dr - db
	pBL := 2*W + H + db - dl
	wTL := (1 - u) * (1 - v)
	wTR := u * (1 - v)
	wBL := (1 - u) * v
	wBR := u * v
	p := wTL*pTL + wTR*pTR + wBL*pBL + wBR*pBR
	return notchPerimWrap(p, 2*(W+H))
}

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
// notchAlongSpanPx is the pixel travel of along=0..1 on an edge's work area.
func notchAlongSpanPx(edge string, area Rect2D) float64 {
	return notchAlongSpanPxScaled(edge, area, 1)
}

func notchAlongSpanPxScaled(edge string, area Rect2D, scale float64) float64 {
	winW, winH := notchWindowSizeScaled(edge, scale)
	if NotchEdgeIsVertical(edge) {
		return float64(area.Height - winH)
	}
	return float64(area.Width - winW)
}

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

func (a *perchApp) buildNotchBaseSnapshot(now time.Time) (base NotchSnapshot) {
	a.mu.Lock()
	m := a.notchModelLocked(now)
	slots := append([]string(nil), a.cfg.NotchSlots...)
	edge := EffectiveNotchEdge(a.cfg, a.winState)
	weeklyRing := normalizeNotchWeeklyRing(EffectiveNotchWeeklyRing(a.cfg, a.winState))
	weeklyDash := EffectiveNotchWeeklyDashed(a.cfg, a.winState)
	aa := EffectiveNotchAA(a.cfg, a.winState)
	toneSpec := resolveNotchToneSpec(EffectiveNotchColorTransition(a.cfg, a.winState), EffectiveNotchWatchPct(a.cfg, a.winState), EffectiveNotchCriticalPct(a.cfg, a.winState), a.cfg.WarnThresholdPct)
	scale := EffectiveNotchScale(a.cfg, a.winState)
	borderW := EffectiveNotchBorderWidth(a.cfg, a.winState)
	borderColor := EffectiveNotchBorderColor(a.cfg, a.winState)
	borderAlpha := EffectiveNotchBorderOpacity(a.cfg, a.winState)
	a.mu.Unlock()

	cells := buildNotchCells(m, now, toneSpec, notchPal())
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
	return NotchSnapshot{
		Edge:        edge,
		Width:       w,
		Height:      h,
		WeeklyRing:  weeklyRing,
		WeeklyDash:  weeklyDash,
		AA:          aa,
		Accent:      m.Accent,
		Scale:       float32(scale),
		BorderW:     float32(borderW),
		BorderColor: borderColor,
		BorderAlpha: float32(borderAlpha),
		Cells:       cells,
		Lang:        m.Lang,
	}
}

func (a *perchApp) buildNotchSnapshot() (snap NotchSnapshot) {
	now := time.Now()
	adaptiveOff := false
	resetAlertsOff := false
	rt := a.notch
	if rt != nil {
		a.mu.Lock()
		rev := a.stateRev
		adaptiveOff = EffectiveNotchAdaptiveOff(a.cfg, a.winState)
		resetAlertsOff = EffectiveNotchResetAlertsOff(a.cfg, a.winState)
		a.mu.Unlock()
		sec := now.Unix()
		if rt.baseValid && rt.baseRev == rev && rt.baseSec == sec {
			snap = rt.baseSnap
		} else {
			snap = a.buildNotchBaseSnapshot(now)
			rt.baseSnap, rt.baseRev, rt.baseSec, rt.baseValid = snap, rev, sec, true
		}
	} else {
		snap = a.buildNotchBaseSnapshot(now)
	}
	if rt != nil && len(rt.refreshing) > 0 {
		// Refresh turns stamp RefreshAt per snapshot; copy before mutating so
		// the cached base cells and earlier snapshots stay untouched.
		snap.Cells = append([]notchCell(nil), snap.Cells...)
	}
	cells := snap.Cells
	// main-thread runtime state
	if a.notch != nil {
		rt := a.notch
		rt.advanceFold(now)
		rt.advanceGrip(now)
		rt.pruneRefreshing(now)
		if !adaptiveOff && rt.BehindKnown {
			snap.BehindKnown = true
			snap.BehindDark = rt.BehindDark
		}
		hoverTarget := -1
		if !rt.Folded {
			hoverTarget = rt.Hover
		}
		snap.Folded = rt.Folded
		snap.FoldT = rt.FoldT
		snap.GripHover = rt.GripHover
		snap.GripSqueeze = rt.GripSqueeze
		snap.GripSep = rt.GripSep
		snap.Hover = rt.Hover
		snap.PressedRing = -1
		if rt.PressActive && !rt.PressMoved && rt.PressHover >= 0 && rt.PressHover < len(cells) {
			snap.PressedRing = rt.PressHover
		}
		for i := range snap.Cells {
			p := strings.ToLower(strings.TrimSpace(snap.Cells[i].Provider))
			if r := rt.activeRefresh(p, now); r != nil {
				snap.Cells[i].RefreshAt = r.at
			}
		}
		pressed := make([]bool, len(snap.Cells))
		if snap.PressedRing >= 0 && snap.PressedRing < len(pressed) {
			pressed[snap.PressedRing] = true
		}
		snap.CellScale = rt.advanceCellScales(len(snap.Cells), hoverTarget, pressed, now)
		if rt.ResetAlert != nil {
			if resetAlertsOff || rt.Reduced || now.After(rt.ResetAlert.Until) {
				rt.ResetAlert = nil
			} else {
				alert := *rt.ResetAlert
				snap.Alert = &alert
				t := float32(now.Sub(rt.resetAlertAt)) / float32(180*time.Millisecond)
				if t < 0 {
					t = 0
				}
				snap.AlertT = clamp01f(t)
			}
		}
		snap.CardVisible = rt.CardVisible && rt.Hover >= 0 && rt.Hover < len(cells) && !rt.Folded
		snap.Dragging = rt.Dragging
		if rt.Dragging {
			snap.Edge = rt.DragEdge
			snap.Width, snap.Height = NotchWindowSize(rt.DragEdge)
			snap.DragStretch = rt.DragStretch
			snap.DragShift = rt.DragShift
			snap.DragDir = rt.DragDir
		} else if rt.Landing {
			snap.Edge = rt.landEdge
			snap.Width, snap.Height = NotchWindowSize(rt.landEdge)
		}
		if snap.Hover >= 0 && snap.Hover < len(cells) {
			c := cells[snap.Hover]
			notice := ""
			if rt.Notice != "" && now.Before(rt.NoticeUntil) {
				notice = rt.Notice
			}
			snap.Card = notchCard{Title: c.Title, Subtitle: c.Subtitle, Stale: c.StaleText, Error: c.ErrorText, Notice: notice, Notes: c.Notes, Icon: c.Icon, Glyph: c.Glyph, Windows: c.Windows}
		}
		rt.advanceCard(&snap, now)
	}
	return snap
}

// notchViewHash keys the fields that require rebuilding the notch view tree.
// Animation-only fields (grip springs, card glide, ring hover/press springs)
// are intentionally left out: those frames repaint through rt.animSig instead.
func notchViewHash(snap NotchSnapshot) uint64 {
	const (
		offset = 14695981039346656037
		prime  = 1099511628211
	)
	h := uint64(offset)
	writeU := func(v uint64) {
		h ^= v
		h *= prime
	}
	writeS := func(v string) {
		writeU(uint64(len(v)))
		for i := 0; i < len(v); i++ {
			h ^= uint64(v[i])
			h *= prime
		}
	}
	writeF := func(v float32) { writeU(uint64(math.Float32bits(v))) }
	writeB := func(v bool) {
		if v {
			writeU(1)
		} else {
			writeU(0)
		}
	}
	writeIcon := func(icon *providerIconAsset) {
		if icon == nil {
			writeU(0)
			return
		}
		writeU(1)
		writeB(icon.mono)
		writeB(icon.svg != nil)
		writeB(icon.bitmap != nil)
	}
	writeWindows := func(rows []notchCardWindow) {
		writeU(uint64(len(rows)))
		for _, row := range rows {
			writeS(row.Label)
			writeS(row.Group)
			writeS(row.PctText)
			writeS(row.ResetText)
			writeS(row.ValueText)
			writeS(row.UsedText)
			writeF(float32(row.Pct))
			writeB(row.HasBar)
		}
	}
	writeNotes := func(notes []string) {
		writeU(uint64(len(notes)))
		for _, note := range notes {
			writeS(note)
		}
	}

	writeS(snap.Edge)
	writeU(uint64(snap.Width))
	writeU(uint64(snap.Height))
	writeB(snap.Folded)
	if snap.FoldT > 0.001 && snap.FoldT < 0.999 {
		writeF(snap.FoldT)
	} else {
		writeU(0)
	}
	writeB(snap.CardVisible)
	writeB(snap.Dragging)
	writeF(snap.DragStretch)
	writeF(snap.DragShift)
	writeF(snap.DragDir)
	writeS(snap.WeeklyRing)
	writeB(snap.WeeklyDash)
	writeB(snap.BehindKnown)
	writeB(snap.BehindDark)
	writeS(snap.AA)
	writeS(snap.Accent)
	writeF(snap.Scale)
	writeF(snap.BorderW)
	writeS(snap.BorderColor)
	writeF(snap.BorderAlpha)
	writeU(uint64(int64(snap.Hover)))
	writeS(snap.Lang)
	if snap.Alert != nil {
		writeU(1)
		writeS(snap.Alert.Provider)
		writeS(snap.Alert.Title)
		writeS(snap.Alert.Subtitle)
		writeS(snap.Alert.Status)
		writeS(snap.Alert.Next)
		writeIcon(snap.Alert.Icon)
		writeS(snap.Alert.Glyph)
		writeU(uint64(snap.Alert.Until.UnixNano()))
		writeF(snap.AlertT)
	} else {
		writeU(0)
	}
	writeU(uint64(len(snap.Cells)))
	for _, cell := range snap.Cells {
		writeS(cell.Key)
		writeS(cell.Provider)
		writeS(cell.Title)
		writeS(cell.PctText)
		writeF(float32(cell.Pct))
		writeU(uint64(int64(cell.Band)))
		writeB(cell.Stale)
		writeB(cell.HasReading)
		writeF(float32(cell.SecondPct))
		writeU(uint64(int64(cell.SecondBand)))
		writeB(cell.HasSecond)
		if cell.RefreshAt.IsZero() {
			writeU(0)
		} else {
			writeU(uint64(cell.RefreshAt.UnixNano()))
		}
		writeF(float32(cell.Used))
		writeF(float32(cell.SecondUsed))
		writeB(cell.Exhausted)
		writeB(cell.HasPace)
		writeF(cell.PaceTick)
		writeB(cell.PaceUsed)
		writeS(string(cell.PaceZone))
		writeB(cell.PaceDef)
		writeIcon(cell.Icon)
		writeS(cell.Glyph)
		writeWindows(cell.Windows)
		writeNotes(cell.Notes)
		writeS(cell.Subtitle)
		writeS(cell.StaleText)
		writeS(cell.ErrorText)
	}
	card := snap.Card
	writeS(card.Title)
	writeS(card.Subtitle)
	writeS(card.Stale)
	writeS(card.Error)
	writeS(card.Notice)
	writeNotes(card.Notes)
	writeIcon(card.Icon)
	writeS(card.Glyph)
	writeWindows(card.Windows)
	return h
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
	if rt.Reduced {
		rt.cardHover = snap.Hover
		rt.cardTop, rt.cardH = top, h
		rt.cardStart = time.Time{}
		snap.CardTop, snap.CardH = top, h
		return
	}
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
			// Slight overshoot past the target ring before settling, like a soft spring.
			e := cubicBezierEase(t, 0.34, 1.18, 0.62, 1)
			rt.cardTop = rt.cardFrom + (top-rt.cardFrom)*e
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

func notchSmallPct(v float64) string {
	if v <= 0 {
		return "0"
	}
	t := math.Round(v*10) / 10
	if t < 0.1 {
		return "<0.1"
	}
	if t > 99.9 {
		return ">99.9"
	}
	return strconv.FormatFloat(t, 'f', 1, 64)
}

func notchPctNum(usedPct float64) string {
	if usedPct > 0 && usedPct < 1 {
		return notchSmallPct(usedPct)
	}
	return strconv.FormatFloat(math.Round(usedPct), 'f', 0, 64)
}

func notchLeftPctNum(usedPct float64) string {
	if (usedPct > 0 && usedPct < 1) || (usedPct > 99 && usedPct < 100) {
		l := math.Max(0, 100-usedPct)
		if l > 99.9 {
			return ">99.9"
		}
		return notchSmallPct(l)
	}
	return strconv.FormatFloat(math.Max(0, 100-math.Round(usedPct)), 'f', 0, 64)
}

func notchUsedCopy(usedPct float64, showRemaining bool, pace WindowPace, showPace bool, lang string) string {
	u, l := notchPctNum(usedPct), notchLeftPctNum(usedPct)
	var txt string
	if showRemaining {
		if lang == "en" {
			txt = l + "% left · " + u + "% used"
		} else {
			txt = "剩余 " + l + "% · 已用 " + u + "%"
		}
	} else {
		if lang == "en" {
			txt = u + "% used · " + l + "% left"
		} else {
			txt = "已用 " + u + "% · 剩余 " + l + "%"
		}
	}
	if showPace && pace.HasPace {
		points := -pace.DeltaPct // used% ahead of elapsed%
		if points > 0 {
			r := math.Round(points*10) / 10
			d := strconv.FormatFloat(r, 'f', 1, 64)
			if r < 0.1 {
				d = "<0.1"
			} else if math.Abs(r-math.Round(r)) < 1e-9 {
				d = strconv.FormatFloat(r, 'f', 0, 64)
			}
			if lang == "en" {
				txt += " · " + d + "% deficit"
			} else {
				txt += " · " + d + "% 透支"
			}
		}
	}
	return txt
}

func notchDaysApart(from, to time.Time) int {
	a, b := from.Local(), to.Local()
	day := func(t time.Time) time.Time { return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC) }
	return int(math.Round(day(b).Sub(day(a)).Hours() / 24))
}

// notchTimeCache memoizes timestamp parsing within one notch snapshot build:
// reset strings repeat across windows/accounts and across reset-countdown and
// pace calculations.
type notchTimeCache struct {
	keys [16]string
	vals [16]time.Time
	n    int
}

func (c *notchTimeCache) parse(raw string) (time.Time, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return time.Time{}, false
	}
	for i := 0; i < c.n; i++ {
		if c.keys[i] == s {
			return c.vals[i], true
		}
	}
	t, ok := ParseRFC3339(s)
	if ok && c.n < len(c.keys) {
		c.keys[c.n], c.vals[c.n] = s, t
		c.n++
	}
	return t, ok
}

func notchResetCopy(resetsAt string, now time.Time, lang string, forceAbsolute bool) string {
	return notchResetCopyWith(resetsAt, now, lang, forceAbsolute, ParseRFC3339)
}

func notchResetCopyWith(resetsAt string, now time.Time, lang string, forceAbsolute bool, parse func(string) (time.Time, bool)) string {
	t, ok := parse(resetsAt)
	if !ok {
		return ""
	}
	diff := t.Sub(now)
	if diff <= 0 {
		return tr(lang, "正在重置…", "Resetting…")
	}
	if !forceAbsolute {
		min := int(math.Round(diff.Minutes()))
		if min < 60 {
			if min < 1 {
				min = 1
			}
			if lang == "en" {
				return "Resets in " + strconv.Itoa(min) + " min"
			}
			return strconv.Itoa(min) + " 分钟后重置"
		}
	}
	localT := t.Local()
	if notchDaysApart(now, t) >= 7 {
		if lang == "en" {
			return "Resets " + localT.Format("Jan 2")
		}
		return localT.Format("1/2") + " 重置"
	}
	clock := localT.Format("15:04")
	if lang == "en" {
		clock = localT.Format("3:04 PM")
		if diff < 24*time.Hour {
			return "Resets at " + clock
		}
		return "Resets " + localT.Format("Mon") + " " + clock
	}
	if diff < 24*time.Hour {
		return clock + " 重置"
	}
	wd := []string{"周日", "周一", "周二", "周三", "周四", "周五", "周六"}[localT.Weekday()]
	return wd + " " + clock + " 重置"
}

func buildNotchCells(m RenderModel, now time.Time, toneSpec notchToneSpec, pal notchPalette) []notchCell {
	toneFor := func(w QuotaWindow) s.Color {
		used := 0.0
		if w.HasPercentBar() && !w.Unlimited && !w.IsNotReadSinceReset() {
			used = clampFloat(w.ClampedUsed()/100, 0, 1)
		}
		return notchToneColor(used, toneSpec, pal)
	}
	cells := make([]notchCell, 0, len(m.Accounts))
	provCounts := make(map[string]int, len(m.Accounts))
	provKeys := make([]string, len(m.Accounts))
	for i, acc := range m.Accounts {
		key := strings.ToLower(strings.TrimSpace(acc.Provider))
		provKeys[i] = key
		provCounts[key]++
	}
	var times notchTimeCache
	for ai, acc := range m.Accounts {
		cell := notchCell{
			Key:      acc.StableKey(),
			Provider: provKeys[ai],
			Title:    acc.CompactDisplayTitle(),
		}
		sub := accountSubtitleForCount(acc, provCounts[provKeys[ai]])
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
		for _, b := range acc.BalanceSplit {
			txt := strings.TrimSpace(b.Text)
			if txt == "" {
				txt = strings.TrimSpace(b.Error)
			}
			if txt == "" {
				continue
			}
			if label := strings.TrimSpace(b.Label); label != "" {
				if m.Lang == "en" {
					txt = label + ": " + txt
				} else {
					txt = label + "：" + txt
				}
			}
			cell.Notes = append(cell.Notes, txt)
		}
		wins := PrimaryWindows(acc, 4)
		if len(wins) == 0 && strings.TrimSpace(acc.Balance) != "" {
			cell.PctText = "--"
			cell.Band = 0
		}
		showRemaining := m.PercentMode != "used"
		cell.Windows = make([]notchCardWindow, 0, len(wins))
		for i, w := range wins {
			row := notchCardWindow{
				Label:  ShortWindowLabel(w.Name, m.Lang),
				Group:  strings.TrimSpace(w.Pool),
				Band:   notchBand(w, m.WarnThresholdPct, cell.StaleText != ""),
				Tone:   toneFor(w),
				HasBar: w.HasPercentBar(),
			}
			if row.HasBar && m.ShowResetCountdown {
				row.ResetText = notchResetCopyWith(w.ResetsAt, now, m.Lang, m.ResetTimeAbsolute, times.parse)
			}
			pace := computePace(w, now, m.WarnThresholdPct, times.parse)
			if row.HasBar {
				rem := w.ClampedRemaining()
				used := w.ClampedUsed()
				row.Used = clampFloat(used/100, 0, 1)
				val := rem
				pctTxt := notchLeftPctNum(used) + "%"
				if !showRemaining {
					val = used
					pctTxt = notchPctNum(used) + "%"
				}
				row.Pct = val / 100.0
				row.PctText = pctTxt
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
					row.UsedText = notchUsedCopy(used, showRemaining, pace, m.ShowPaceMarks, m.Lang)
				}
			} else {
				row.ValueText = notchWindowValueText(acc, w, m.Lang)
				row.PctText = row.ValueText
			}
			cell.Windows = append(cell.Windows, row)
			if i == 0 {
				cell.HasReading = row.HasBar
				cell.Pct = row.Pct
				cell.Used = row.Used
				cell.PctText = row.PctText
				cell.Band = row.Band
				cell.Tone = row.Tone
				cell.Stale = cell.StaleText != "" || w.IsNotReadSinceReset()
				cell.Exhausted = row.HasBar && !w.Unlimited && !w.IsNotReadSinceReset() && w.ClampedUsed() >= 100
				if cell.PctText == "" {
					cell.PctText = "--"
				}
				if cell.HasReading && !cell.Stale && m.ShowPaceMarks && !w.Unlimited {
					if tick, ok := PaceTickRatio(pace, m.PercentMode); ok {
						cell.HasPace = true
						cell.PaceTick = float32(tick)
						cell.PaceUsed = !showRemaining
						cell.PaceZone = pace.Zone
						if pace.Zone == PaceHot || pace.Zone == PaceWarning {
							if showRemaining {
								cell.PaceDef = float64(cell.PaceTick) > cell.Pct+0.02
							} else {
								cell.PaceDef = cell.Pct > float64(cell.PaceTick)+0.02
							}
						}
					}
				}
			} else if i == 1 && row.HasBar {
				cell.HasSecond = true
				cell.SecondPct = row.Pct
				cell.SecondUsed = row.Used
				cell.SecondBand = row.Band
				cell.SecondTone = row.Tone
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
		return strconv.FormatFloat(*w.Balance, 'f', 2, 64)
	}
	if strings.TrimSpace(acc.Balance) != "" {
		return acc.Balance
	}
	return "--"
}

// --- display helpers (main thread) ---
//
// mygo.Screen.Displays/CursorScreenPoint and Window.Bounds each enumerate all
// monitors (EnumDisplayMonitors + GetMonitorInfo + DPI per monitor). The notch
// poller, animation frames and drag ticks call these many times per second, so
// the display list is cached until OnDisplaysChanged and pixel<->DIP conversion
// mirrors mygo's dipSpace over that cache.

type notchDisplayGeo struct {
	disp               mygo.Display
	pxX, pxY, pxW, pxH int
	dpi                int
	pxOK               bool
}

var (
	notchGeoMu     sync.Mutex
	notchGeoLoaded bool
	notchGeoList   []notchDisplayGeo
)

func notchInvalidateDisplays() {
	notchGeoMu.Lock()
	notchGeoLoaded = false
	notchGeoList = nil
	notchGeoMu.Unlock()
}

func notchGeos() []notchDisplayGeo {
	notchGeoMu.Lock()
	if notchGeoLoaded {
		geos := notchGeoList
		notchGeoMu.Unlock()
		return geos
	}
	notchGeoMu.Unlock()
	ds := mygo.Screen.Displays()
	geos := make([]notchDisplayGeo, len(ds))
	for i, d := range ds {
		g := notchDisplayGeo{disp: d, dpi: int(math.Round(d.ScaleFactor * 96))}
		if g.dpi <= 0 {
			g.dpi = 96
		}
		if x, y, w, h, ok := displayPhysicalBounds(d.ID); ok && w > 0 && h > 0 {
			g.pxX, g.pxY, g.pxW, g.pxH, g.pxOK = x, y, w, h, true
		}
		geos[i] = g
	}
	notchGeoMu.Lock()
	if !notchGeoLoaded {
		notchGeoList = geos
		notchGeoLoaded = true
	}
	out := notchGeoList
	notchGeoMu.Unlock()
	return out
}

func notchDisplayForLabel(label string) mygo.Display {
	geos := notchGeos()
	if label != "" {
		for _, g := range geos {
			if g.disp.Label == label {
				return g.disp
			}
		}
	}
	for _, g := range geos {
		if g.disp.Primary {
			return g.disp
		}
	}
	if len(geos) > 0 {
		return geos[0].disp
	}
	return mygo.Display{WorkArea: mygo.Rectangle{Width: 1920, Height: 1080}, ScaleFactor: 1}
}

// notchNearestDisplay mirrors mygo.Screen.DisplayNearestPoint over cached displays.
func notchNearestDisplay(p mygo.Point) mygo.Display {
	geos := notchGeos()
	if d, ok := notchNearestDisplayIn(geos, p); ok {
		return d
	}
	return mygo.Screen.DisplayNearestPoint(p)
}

func notchNearestDisplayIn(geos []notchDisplayGeo, p mygo.Point) (mygo.Display, bool) {
	best, bestDist := -1, math.Inf(1)
	for i, g := range geos {
		b := g.disp.Bounds
		dx := math.Max(math.Max(float64(b.X-p.X), 0), float64(p.X-(b.X+b.Width)))
		dy := math.Max(math.Max(float64(b.Y-p.Y), 0), float64(p.Y-(b.Y+b.Height)))
		if dist := dx*dx + dy*dy; dist < bestDist {
			best, bestDist = i, dist
		}
	}
	if best < 0 {
		return mygo.Display{}, false
	}
	return geos[best].disp, true
}

func notchFloorDiv(a, b int) int {
	q := a / b
	if a%b != 0 && a < 0 {
		q--
	}
	return q
}

func notchScaled(v, num, den int) int {
	return notchFloorDiv(2*v*num+den, 2*den)
}

// notchPickDisplayPx mirrors mygo's byOverlap ranking: most overlapped first,
// then nearest, ties in the system order.
func notchPickDisplayPx(geos []notchDisplayGeo, x, y, w, h int) int {
	if w < 1 {
		w = 1
	}
	if h < 1 {
		h = 1
	}
	best := -1
	bestArea := int64(-1)
	bestDist := int64(math.MaxInt64)
	for i := range geos {
		g := &geos[i]
		if !g.pxOK {
			continue
		}
		ow := min(x+w, g.pxX+g.pxW) - max(x, g.pxX)
		oh := min(y+h, g.pxY+g.pxH) - max(y, g.pxY)
		var area, dist int64
		if ow > 0 && oh > 0 {
			area = int64(ow) * int64(oh)
		} else {
			dx, dy := int64(max(0, -ow)), int64(max(0, -oh))
			dist = dx*dx + dy*dy
		}
		if area > bestArea || (area == bestArea && dist < bestDist) {
			best, bestArea, bestDist = i, area, dist
		}
	}
	return best
}

func notchDispPointToDIP(geos []notchDisplayGeo, px, py int) (mygo.Point, bool) {
	i := notchPickDisplayPx(geos, px, py, 1, 1)
	if i < 0 {
		return mygo.Point{}, false
	}
	g := geos[i]
	return mygo.Point{
		X: g.disp.Bounds.X + notchFloorDiv((px-g.pxX)*96, g.dpi),
		Y: g.disp.Bounds.Y + notchFloorDiv((py-g.pxY)*96, g.dpi),
	}, true
}

func notchDispRectToDIP(geos []notchDisplayGeo, x, y, w, h int) (mygo.Rectangle, bool) {
	i := notchPickDisplayPx(geos, x, y, w, h)
	if i < 0 {
		return mygo.Rectangle{}, false
	}
	g := geos[i]
	return mygo.Rectangle{
		X:      g.disp.Bounds.X + notchScaled(x-g.pxX, 96, g.dpi),
		Y:      g.disp.Bounds.Y + notchScaled(y-g.pxY, 96, g.dpi),
		Width:  notchScaled(w, 96, g.dpi),
		Height: notchScaled(h, 96, g.dpi),
	}, true
}

func notchCursorScreenPoint() mygo.Point {
	geos := notchGeos()
	if x, y, ok := cursorPhysicalPoint(); ok {
		if p, ok := notchDispPointToDIP(geos, x, y); ok {
			return p
		}
	}
	return mygo.Screen.CursorScreenPoint()
}

func notchWindowBounds(win *mygo.Window) mygo.Rectangle {
	if win != nil && !win.IsDestroyed() {
		geos := notchGeos()
		if x, y, w, h, ok := windowPhysicalBounds(win.NativeHandle()); ok {
			if r, ok := notchDispRectToDIP(geos, x, y, w, h); ok {
				return r
			}
		}
		return win.Bounds()
	}
	return mygo.Rectangle{}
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
		a.notch = &notchRuntime{
			sig:     ui.NewSignalFunc(NotchSnapshot{}, func(NotchSnapshot, NotchSnapshot) bool { return false }),
			animSig: ui.NewSignalFunc(uint64(0), func(uint64, uint64) bool { return false }),
		}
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
			renderNotchView(rt, a.notchCallbacks())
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
	if a.taskbarActive() {
		if rt.WinVisible {
			rt.win.Hide()
			rt.WinVisible = false
		}
		rt.win.SetInputRegion(nil)
		rt.lastInputKey = ""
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
	} else if rt.Landing && rt.landLabel != "" {
		label = rt.landLabel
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

	visible := (!hidden && show != "hide") || rt.ResetAlert != nil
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
	rt.lastSnap = snap
	rt.hasSnap = true
	// Animation-only frames (grip springs, card glide, ring hover/press scale)
	// update a small reactive signal read by Draw/style bindings instead of
	// rebuilding the whole Dynamic subtree through sig.
	h := notchViewHash(snap)
	if !rt.viewValid || h != rt.viewHash || rt.animSig == nil {
		rt.viewHash = h
		rt.viewValid = true
		rt.sig.Set(snap)
	} else {
		rt.animSeq++
		rt.animSig.Set(rt.animSeq)
		rt.win.Invalidate()
	}

	scale := float64(snap.Scale)
	if scale <= 0 {
		scale = 1
	}
	winW, winH := notchWindowSizeScaled(snap.Edge, scale)
	if rt.Dragging {
		winW, winH = notchWindowSizeScaled(rt.DragEdge, scale)
	}
	var area Rect2D
	if rt.Dragging && rt.DragArea.Width > 0 {
		area = rt.DragArea
	} else if rt.Landing && rt.landArea.Width > 0 {
		area = rt.landArea
	} else {
		area = rect2D(notchDisplayForLabel(label).WorkArea)
	}
	along := 0.5
	if rt.Dragging {
		along = rt.DragAlong
		if snap.DragShift != 0 {
			// Slide the window with the stretched pill while keeping the hand's
			// screen position unchanged (drawing shifts by -DragShift).
			c := notchWindowCenterAlong(snap.Edge, along, winW, winH, area) + float64(snap.DragShift)*scale
			along = notchAlongForCenterFree(snap.Edge, c, winW, winH, area)
		}
	} else if rt.Landing {
		along = rt.landAlong
	} else {
		a.mu.Lock()
		al, ok := a.winState.NotchAlong[snap.Edge]
		if !ok {
			al = 0.5
		}
		along = clampFloat(al, 0, 1)
		a.mu.Unlock()
	}
	var x, y int
	if rt.Dragging || rt.Landing {
		x, y = notchBoundsOnFree(snap.Edge, along, winW, winH, area)
	} else {
		x, y = NotchBoundsOn(snap.Edge, along, winW, winH, area)
	}
	b := mygo.Rectangle{X: x, Y: y, Width: winW, Height: winH}
	if !rt.hasLastBnds || rt.lastBounds != b {
		rt.win.SetBounds(b)
		rt.lastBounds = b
		rt.hasLastBnds = true
	}
	rects := notchScaleRects(notchInputRects(snap), snap.Scale)
	key := notchRectsKey(rects)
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
func notchGripAt(edge string, depth, along, pillLen float32) bool {
	cy := notchPillDepthFor(edge) / 2
	return math.Abs(float64(depth-cy)) <= notchGripHot && math.Abs(float64(along-notchGripAlong(pillLen))) <= notchGripHot
}

func notchRectsKey(rects []mygo.Rectangle) string {
	var b strings.Builder
	for _, r := range rects {
		b.WriteString(strconv.Itoa(r.X))
		b.WriteByte(',')
		b.WriteString(strconv.Itoa(r.Y))
		b.WriteByte(',')
		b.WriteString(strconv.Itoa(r.Width))
		b.WriteByte(',')
		b.WriteString(strconv.Itoa(r.Height))
		b.WriteByte(';')
	}
	return b.String()
}

// notchInputRects returns the DIP rectangles (window-relative) that take the mouse.
func notchInputRects(snap NotchSnapshot) []mygo.Rectangle {
	W, H := snap.Width, snap.Height
	edge := snap.Edge
	center := float32(notchLong) / 2
	var alertRects []mygo.Rectangle
	if snap.Alert != nil {
		alertRects = append(alertRects, notchResetAlertRect(snap))
	}
	if snap.Folded {
		// wake band: small pill plus notchWakeBand inward and a little along slack
		return append(alertRects, notchLocalRect(edge, W, H, 0, float32(notchRestDepth+notchWakeBand), center-float32(notchRestLen/2+8), center+float32(notchRestLen/2+8)))
	}
	pillDepth := notchPillDepthFor(edge)
	pillLen, _ := NotchPillLayoutFor(edge, len(snap.Cells))
	if snap.Dragging {
		pc, dl, dd, grip := notchPillDrawGeom(snap, pillLen, pillDepth)
		rects := append(alertRects, notchLocalRect(edge, W, H, 0, dd, pc-dl/2-notchFilletR, pc+dl/2+notchFilletR))
		cy := pillDepth / 2
		rects = append(rects, notchLocalRect(edge, W, H, cy-notchGripHot, cy+notchGripHot, grip-notchGripHot, grip+notchGripHot))
		return rects
	}
	rects := append(alertRects, notchLocalRect(edge, W, H, 0, pillDepth, center-pillLen/2-notchFilletR, center+pillLen/2+notchFilletR))
	// six-dot carry grip at the far end of the pill
	cy := pillDepth / 2
	gripAlong := notchGripAlong(pillLen)
	rects = append(rects, notchLocalRect(edge, W, H, cy-notchGripHot, cy+notchGripHot, gripAlong-notchGripHot, gripAlong+notchGripHot))
	if snap.CardVisible && snap.Hover >= 0 {
		top, ch := notchCardGeom(snap)
		rects = append(rects, notchCardRect(snap))
		// bridge the tail gap so crossing from the pill to the card stays hot
		rects = append(rects, notchLocalRect(edge, W, H, pillDepth, notchCardDepthFor(edge), top, top+ch))
	}
	return rects
}

// notchCardTextLines estimates wrapped line count for a 12px font in the card.
func notchCardTextLines(txt string, units int) int {
	total := 0
	for _, part := range strings.Split(txt, "\n") {
		n := (len([]rune(part)) + units - 1) / units
		if n < 1 {
			n = 1
		}
		total += n
	}
	if total < 1 {
		total = 1
	}
	return total
}

func notchCardHeight(card notchCard) float32 {
	// Mirrors drawNotchCard: codenotch card spacing (padding 16, no column gap;
	// margins live on each block: head mb4, sub/stale mb10, notes mt6, win mt10,
	// g-head mt12, g-box mt6 with 1px border and pb8).
	h := float32(2*notchCardPad) + 20 + 4 // head row + margin-bottom
	if strings.TrimSpace(card.Subtitle) != "" {
		h += 15 + 10
	}
	if strings.TrimSpace(card.Stale) != "" {
		h += 15 + 10
	}
	if strings.TrimSpace(card.Error) != "" {
		h += float32(notchCardTextLines(card.Error, 30))*15 + 2 + 15 + 10
	}
	for _, note := range card.Notes {
		if strings.TrimSpace(note) == "" {
			continue
		}
		h += 6 + float32(notchCardTextLines(note, 30))*18
	}
	if strings.TrimSpace(card.Notice) != "" {
		h += 10 + float32(notchCardTextLines(card.Notice, 34))*15
	}
	cur := ""
	boxOpen := false
	for _, row := range card.Windows {
		if row.Group != cur {
			if boxOpen {
				h += 8 + 1 // g-box padding-bottom + bottom border
				boxOpen = false
			}
			cur = row.Group
			if cur != "" {
				h += 12 + 15 + 6 + 1 // g-head (mt12 + line) + g-box margin-top6 + top border
				boxOpen = true
			}
		}
		h += 10 + 15 // .win margin-top + label row
		if row.HasBar {
			h += 6 + 4 + 4 // track margins + bar height
			if strings.TrimSpace(row.UsedText) != "" {
				h += 14
			}
		} else if strings.TrimSpace(row.PctText) != "" {
			h += 2 + 14
		}
	}
	if boxOpen {
		h += 8 + 1
	}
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
		_, centers := NotchPillLayoutFor(snap.Edge, len(snap.Cells))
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
	return notchCardRectFor(snap, top, size)
}

func notchCardRectFor(snap NotchSnapshot, top, size float32) mygo.Rectangle {
	cardDepth := notchCardDepthFor(snap.Edge)
	if NotchEdgeIsVertical(snap.Edge) {
		return notchLocalRect(snap.Edge, snap.Width, snap.Height, cardDepth, cardDepth+notchCardW, top, top+size)
	}
	return notchLocalRect(snap.Edge, snap.Width, snap.Height, cardDepth, cardDepth+notchCardHeight(snap.Card), top, top+size)
}

const (
	notchAlertTailLen = 32.0
	notchAlertCardH   = 116.0
)

// notchResetAlertRect is the reset card's window rectangle: attached directly
// to the screen edge through a short wedge tail at the notch's centre.
func notchResetAlertRect(snap NotchSnapshot) mygo.Rectangle {
	center := float32(notchLong) / 2
	top := center - notchAlertCardH/2
	return notchLocalRect(snap.Edge, snap.Width, snap.Height, float32(notchAlertTailLen), float32(notchAlertTailLen+notchCardW), top, top+notchAlertCardH)
}

// notchAlertDismissRect is the hit area of the card's dismiss button.
func notchAlertDismissRect(snap NotchSnapshot) mygo.Rectangle {
	center := float32(notchLong) / 2
	top := center - notchAlertCardH/2
	d0 := float32(notchAlertTailLen + 14)
	return notchLocalRect(snap.Edge, snap.Width, snap.Height, d0, d0+30, top+9, top+39)
}

func pointInWindowRect(r mygo.Rectangle, cur Rect2D, bounds mygo.Rectangle) bool {
	px := float32(cur.X - bounds.X)
	py := float32(cur.Y - bounds.Y)
	return px >= float32(r.X) && px < float32(r.X+r.Width) && py >= float32(r.Y) && py < float32(r.Y+r.Height)
}

func pointInAlert(snap NotchSnapshot, wx, wy float32) bool {
	r := notchResetAlertRect(snap)
	return wx >= float32(r.X) && wx < float32(r.X+r.Width) && wy >= float32(r.Y) && wy < float32(r.Y+r.Height)
}

func pointInAlertDismiss(snap NotchSnapshot, wx, wy float32) bool {
	r := notchAlertDismissRect(snap)
	return wx >= float32(r.X) && wx < float32(r.X+r.Width) && wy >= float32(r.Y) && wy < float32(r.Y+r.Height)
}

// notchPillCenterInWindow returns the window coordinates of ring i (or the pill center).
func notchPillCenterInWindow(edge string, W, H int, i, n int) (float32, float32) {
	_, centers := NotchPillLayoutFor(edge, n)
	center := float32(notchLong) / 2
	var along float32 = center
	if i >= 0 && i < len(centers) {
		along = centers[i]
	}
	return notchLocal(edge, W, H, notchPillDepthFor(edge)/2, along)
}

// --- window state transitions ---

func (a *perchApp) dock(edge string, along float64, monitorLabel string) {
	edge = normalizeNotchEdge(edge)
	a.cancelPositionSave()
	a.mu.Lock()
	if a.winState.Docked {
		a.mu.Unlock()
		return
	}
	fromSurfaceSwitch := EffectiveSurface(a.cfg, a.winState) == "notch"
	if a.win != nil && !a.win.IsDestroyed() && !fromSurfaceSwitch {
		b := a.win.Bounds()
		a.winState.HasPosition = true
		a.winState.X = b.X
		a.winState.Y = b.Y
		a.winState.Hidden = a.winState.Hidden || !a.win.IsVisible()
	}
	now := time.Now().UnixMilli()
	a.winState.Docked = true
	a.winState.SurfaceLocal = "notch"
	a.winState.SurfaceOverrideAt = now
	a.winState.NotchEdge = edge
	a.winState.NotchEdgeLocal = edge
	a.winState.NotchOverrideAt = now
	if a.winState.NotchAlong == nil {
		a.winState.NotchAlong = map[string]float64{}
	}
	a.winState.NotchAlong[edge] = clampFloat(along, 0, 1)
	a.winState.NotchMonitor = monitorLabel
	show := EffectiveNotchShow(a.cfg, a.winState)
	a.persistStateLocked()
	a.mu.Unlock()
	a.emitEffectiveOptionsPatch()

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
	a.cancelPositionSave()
	a.mu.Lock()
	if !a.winState.Docked {
		a.mu.Unlock()
		return
	}
	a.winState.Docked = false
	a.winState.Hidden = false
	a.winState.SurfaceLocal = "hud"
	a.winState.SurfaceOverrideAt = time.Now().UnixMilli()
	a.persistStateLocked()
	a.mu.Unlock()
	a.emitEffectiveOptionsPatch()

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
		a.applyTaskbarMode()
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
		disp := notchNearestDisplay(mygo.Point{X: b.X + b.Width/2, Y: b.Y + b.Height/2})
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
	a.emitEffectiveOptionsPatch()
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

// seedNotchStyleLocalLocked snapshots the effective notch style into local
// tray overrides before one field changes, so later tray tweaks keep the
// settings page's values for every other field.
func (a *perchApp) seedNotchStyleLocalLocked() {
	if !notchStyleLocalWins(a.cfg, a.winState) {
		a.winState.NotchWeeklyRing = EffectiveNotchWeeklyRing(a.cfg, a.winState)
		a.winState.NotchWeeklyRingDashed = EffectiveNotchWeeklyDashed(a.cfg, a.winState)
		a.winState.NotchAdaptiveOff = EffectiveNotchAdaptiveOff(a.cfg, a.winState)
		a.winState.NotchAA = EffectiveNotchAA(a.cfg, a.winState)
		a.winState.NotchColorTransition = EffectiveNotchColorTransition(a.cfg, a.winState)
		a.winState.NotchWatchPct = EffectiveNotchWatchPct(a.cfg, a.winState)
		a.winState.NotchCriticalPct = EffectiveNotchCriticalPct(a.cfg, a.winState)
		a.winState.NotchResetAlertsOff = EffectiveNotchResetAlertsOff(a.cfg, a.winState)
		a.winState.NotchResetSoundOff = EffectiveNotchResetSoundOff(a.cfg, a.winState)
		a.winState.NotchScale = EffectiveNotchScale(a.cfg, a.winState)
		bw := EffectiveNotchBorderWidth(a.cfg, a.winState)
		bo := EffectiveNotchBorderOpacity(a.cfg, a.winState)
		a.winState.NotchBorderWidth = &bw
		a.winState.NotchBorderOpacity = &bo
		a.winState.NotchBorderColor = EffectiveNotchBorderColor(a.cfg, a.winState)
	}
	a.winState.NotchStyleAt = time.Now().UnixMilli()
}

func (a *perchApp) setNotchWeeklyRing(mode string) {
	mode = normalizeNotchWeeklyRing(mode)
	a.mu.Lock()
	a.seedNotchStyleLocalLocked()
	a.winState.NotchWeeklyRing = mode
	a.persistStateLocked()
	a.mu.Unlock()
	a.emitEffectiveOptionsPatch()
	mygo.RunOnMain(func() {
		if a.notch != nil {
			a.applyNotch()
		}
	})
}

func (a *perchApp) toggleNotchWeeklyRingDashed() {
	a.mu.Lock()
	a.seedNotchStyleLocalLocked()
	a.winState.NotchWeeklyRingDashed = !a.winState.NotchWeeklyRingDashed
	a.persistStateLocked()
	a.mu.Unlock()
	a.emitEffectiveOptionsPatch()
	mygo.RunOnMain(func() {
		if a.notch != nil {
			a.applyNotch()
		}
	})
}

func (a *perchApp) setNotchAA(mode string) {
	mode = normalizeNotchAA(mode)
	a.mu.Lock()
	a.seedNotchStyleLocalLocked()
	a.winState.NotchAA = mode
	a.persistStateLocked()
	a.mu.Unlock()
	a.emitEffectiveOptionsPatch()
	mygo.RunOnMain(func() {
		if a.notch != nil {
			a.applyNotch()
		}
	})
}

func (a *perchApp) setNotchColorTransition(mode string) {
	mode = normalizeNotchColorTransition(mode)
	a.mu.Lock()
	a.seedNotchStyleLocalLocked()
	a.winState.NotchColorTransition = mode
	a.persistStateLocked()
	a.mu.Unlock()
	a.emitEffectiveOptionsPatch()
	mygo.RunOnMain(func() {
		if a.notch != nil {
			a.applyNotch()
		}
	})
}

func (a *perchApp) setNotchWatchPct(pct int) {
	if pct < 0 {
		pct = 0
	} else if pct > 95 {
		pct = 95
	}
	a.mu.Lock()
	a.seedNotchStyleLocalLocked()
	a.winState.NotchWatchPct = pct
	a.persistStateLocked()
	a.mu.Unlock()
	a.emitEffectiveOptionsPatch()
	mygo.RunOnMain(func() {
		if a.notch != nil {
			a.applyNotch()
		}
	})
}

func (a *perchApp) setNotchCriticalPct(pct int) {
	if pct < 0 {
		pct = 0
	} else if pct > 100 {
		pct = 100
	}
	a.mu.Lock()
	a.seedNotchStyleLocalLocked()
	a.winState.NotchCriticalPct = pct
	a.persistStateLocked()
	a.mu.Unlock()
	a.emitEffectiveOptionsPatch()
	mygo.RunOnMain(func() {
		if a.notch != nil {
			a.applyNotch()
		}
	})
}

func (a *perchApp) toggleNotchResetAlerts() {
	a.mu.Lock()
	a.seedNotchStyleLocalLocked()
	a.winState.NotchResetAlertsOff = !a.winState.NotchResetAlertsOff
	off := a.winState.NotchResetAlertsOff
	a.persistStateLocked()
	a.mu.Unlock()
	a.emitEffectiveOptionsPatch()
	mygo.RunOnMain(func() {
		if a.notch == nil {
			return
		}
		if off && a.notch.ResetAlert != nil {
			a.notch.ResetAlert = nil
		}
		a.applyNotch()
	})
}

func (a *perchApp) toggleNotchResetSound() {
	a.mu.Lock()
	a.seedNotchStyleLocalLocked()
	a.winState.NotchResetSoundOff = !a.winState.NotchResetSoundOff
	a.persistStateLocked()
	a.mu.Unlock()
	a.emitEffectiveOptionsPatch()
	mygo.RunOnMain(func() {
		if a.notch != nil {
			a.applyNotch()
		}
	})
}

func (a *perchApp) toggleNotchAdaptivePill() {
	a.mu.Lock()
	a.seedNotchStyleLocalLocked()
	a.winState.NotchAdaptiveOff = !a.winState.NotchAdaptiveOff
	a.persistStateLocked()
	a.mu.Unlock()
	a.emitEffectiveOptionsPatch()
	mygo.RunOnMain(func() {
		if a.notch != nil {
			a.notch.behindAt = time.Time{}
			a.applyNotch()
		}
	})
}

func (a *perchApp) setNotchScale(scale float64) {
	scale = snapNotchScale(scale)
	a.mu.Lock()
	a.seedNotchStyleLocalLocked()
	a.winState.NotchScale = scale
	a.persistStateLocked()
	a.mu.Unlock()
	a.emitEffectiveOptionsPatch()
	mygo.RunOnMain(func() {
		if a.notch != nil {
			a.notch.hasLastBnds = false
			a.notch.lastInputKey = ""
			a.applyNotch()
		}
	})
}

func (a *perchApp) setNotchBorderWidth(v float64) {
	v = clampNotchNumber(v, 0, 3, 2.5)
	a.mu.Lock()
	a.seedNotchStyleLocalLocked()
	a.winState.NotchBorderWidth = &v
	a.persistStateLocked()
	a.mu.Unlock()
	a.emitEffectiveOptionsPatch()
	mygo.RunOnMain(func() {
		if a.notch != nil {
			a.applyNotch()
		}
	})
}

func (a *perchApp) setNotchBorderOpacity(v float64) {
	v = clampNotchNumber(v, 0, 1, 0.15)
	a.mu.Lock()
	a.seedNotchStyleLocalLocked()
	a.winState.NotchBorderOpacity = &v
	a.persistStateLocked()
	a.mu.Unlock()
	a.emitEffectiveOptionsPatch()
	mygo.RunOnMain(func() {
		if a.notch != nil {
			a.applyNotch()
		}
	})
}

func (a *perchApp) setNotchBorderColor(hex string) {
	hex = normalizeNotchHexColor(hex)
	a.mu.Lock()
	a.seedNotchStyleLocalLocked()
	a.winState.NotchBorderColor = hex
	a.persistStateLocked()
	a.mu.Unlock()
	a.emitEffectiveOptionsPatch()
	mygo.RunOnMain(func() {
		if a.notch != nil {
			a.applyNotch()
		}
	})
}

func (a *perchApp) setNotchMonitor(label string) {
	label = strings.TrimSpace(label)
	a.mu.Lock()
	a.winState.NotchMonitor = label
	a.persistStateLocked()
	a.mu.Unlock()
	mygo.RunOnMain(func() {
		if a.notch != nil {
			a.notch.hasLastBnds = false
			a.notch.lastInputKey = ""
			a.applyNotch()
			a.rebuildTrayMenu()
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
	a.emitEffectiveOptionsPatch()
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

// notchRefresh is one clicked ring's press, mirroring codenotch's refreshing[id]:
// the reading turns for 950ms from the click and the pressed state holds until the
// provider's reading lands (at least PRESS_MIN, at most PRESS_MAX).
type notchRefresh struct {
	at        time.Time
	turnUntil time.Time
	deadline  time.Time
	settleAt  time.Time
}

func (rt *notchRuntime) matchRefresh(provider string, now time.Time) *notchRefresh {
	for k, r := range rt.refreshing {
		if k == provider || strings.HasPrefix(provider, k+"-") {
			return r
		}
	}
	return nil
}

func (rt *notchRuntime) activeRefresh(provider string, now time.Time) *notchRefresh {
	for k, r := range rt.refreshing {
		if !now.Before(r.turnUntil) && (r.settleAt.IsZero() || !now.Before(r.settleAt)) {
			continue
		}
		if k == provider || strings.HasPrefix(provider, k+"-") {
			return r
		}
	}
	return nil
}

func (rt *notchRuntime) markRefreshing(provider string, now time.Time) {
	key := strings.ToLower(strings.TrimSpace(provider))
	if key == "" {
		return
	}
	if rt.refreshing == nil {
		rt.refreshing = map[string]*notchRefresh{}
	}
	if r := rt.matchRefresh(key, now); r != nil && (r.settleAt.IsZero() || now.Before(r.settleAt)) && now.Before(r.deadline) {
		return
	}
	rt.refreshing[key] = &notchRefresh{
		at:        now,
		turnUntil: now.Add(notchTurnDur),
		deadline:  now.Add(notchPressMax),
	}
}

func (rt *notchRuntime) settleRefreshing(provider string, now time.Time) {
	key := strings.ToLower(strings.TrimSpace(provider))
	if key == "" {
		return
	}
	for k, r := range rt.refreshing {
		if (k == key || strings.HasPrefix(key, k+"-")) && r.settleAt.IsZero() {
			s := now
			if min := r.at.Add(notchPressMin); s.Before(min) {
				s = min
			}
			if s.After(r.deadline) {
				s = r.deadline
			}
			r.settleAt = s
		}
	}
}

func (rt *notchRuntime) pruneRefreshing(now time.Time) {
	for k, r := range rt.refreshing {
		if r.settleAt.IsZero() && !now.Before(r.deadline) {
			r.settleAt = r.deadline
		}
		if !r.settleAt.IsZero() && !now.Before(r.settleAt) && !now.Before(r.turnUntil) {
			delete(rt.refreshing, k)
		}
	}
}

func (rt *notchRuntime) isRefreshing(provider string, now time.Time) bool {
	r := rt.matchRefresh(provider, now)
	if r == nil {
		return false
	}
	return r.settleAt.IsZero() || now.Before(r.settleAt)
}

// refreshProgress returns the reading turn's 0..1 progress and whether any
// refresh state (turn or pressed hold) still applies to provider.
func (rt *notchRuntime) refreshProgress(provider string, now time.Time) (float32, bool) {
	r := rt.activeRefresh(provider, now)
	if r == nil {
		return 0, false
	}
	if !now.Before(r.turnUntil) {
		return 1, true
	}
	return clamp01f(float32(now.Sub(r.at)) / float32(notchTurnDur)), true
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
			if rt.animating(time.Now()) {
				a.applyNotch()
			}
		}
		return
	}
	if a.taskbarActive() {
		return
	}
	a.mu.Lock()
	if !a.winState.Docked {
		a.mu.Unlock()
		return
	}
	hidden := a.winState.Hidden
	show := EffectiveNotchShow(a.cfg, a.winState)
	edge := EffectiveNotchEdge(a.cfg, a.winState)
	a.mu.Unlock()
	if (hidden || show == "hide") && rt.ResetAlert == nil {
		return
	}
	now := time.Now()
	rt.Reduced = !systemAnimationsEnabled()
	if rt.ResetAlert != nil && now.After(rt.ResetAlert.Until) {
		rt.ResetAlert = nil
		a.applyNotch()
	}
	if rt.Landing {
		if a.advanceNotchLanding(now) {
			a.applyNotch()
		}
		return
	}
	if rt.Notice != "" && !now.Before(rt.NoticeUntil) {
		rt.Notice = ""
		rt.NoticeUntil = time.Time{}
	}
	behindChanged := false
	if rt.Folded && (rt.behindAt.IsZero() || now.Sub(rt.behindAt) >= notchBehindPoll) {
		rt.behindAt = now
		behindChanged = sampleNotchBackdrop(rt, edge, a.effectiveNotchScale())
	}
	// Fullscreen in front folds the notch as Show-on-hover would, at once.
	rt.FullScreen = foregroundFullScreen(rt.win.NativeHandle())
	animating := rt.animating(now)
	if animating {
		// Keep repainting while the fold, card glide or refresh spinner is in flight.
		defer a.applyNotch()
	}
	cur := notchCursorScreenPoint()
	curR := Rect2D{X: cur.X, Y: cur.Y, Width: 1, Height: 1}

	// Work out which window area the cursor is in using local (depth, along) units.
	// The window only moves in applyNotch, which records the placed DIP bounds;
	// re-reading GetWindowRect every tick would add a syscall for stale info.
	bounds := rt.lastBounds
	if !rt.hasLastBnds {
		bounds = notchWindowBounds(rt.win)
	}
	// While idle, the last painted snapshot already carries the hit-test
	// geometry and cell count: reuse it instead of rebuilding every cell at
	// the poll rate. Any actual hover/fold change below repaints through applyNotch.
	var snap NotchSnapshot
	if !animating && rt.ResetAlert == nil && len(rt.lastSnap.Cells) > 0 {
		snap = rt.lastSnap
	} else {
		snap = a.buildNotchSnapshot()
	}
	if snap.CardVisible {
		if key := notchCardKey(snap.Card); key != rt.cardKey {
			rt.cardKey = key
			a.applyNotch()
		}
	} else {
		rt.cardKey = ""
	}
	depth, along, inside := notchCursorLocalScaled(snap.Edge, bounds, cur, snap.Scale)
	inHot := inside && pointInInputRectsScaled(notchInputRects(snap), curR, bounds, snap.Scale)
	if snap.Alert != nil && pointInWindowRect(notchResetAlertRect(snap), curR, bounds) {
		inHot = false
	}

	if snap.Folded {
		rt.setGripState(false, false, now)
		if inHot {
			rt.setFolded(false, true, now)
			rt.Hover = -1
			rt.CardVisible = false
			rt.LeaveStart = time.Time{}
			a.applyNotch()
		} else if !rt.FullScreen && show == "show" {
			rt.setFolded(false, true, now)
			a.applyNotch()
		} else if behindChanged {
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
		foldLikeHover := show == "hover" || rt.FullScreen
		if foldLikeHover && (rt.FullScreen || now.Sub(rt.LeaveStart) >= notchFoldGrace) {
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
	pillLen, centers := NotchPillLayoutFor(snap.Edge, len(snap.Cells))
	pillDepth := notchPillDepthFor(snap.Edge)
	rt.setGripState(notchGripAt(snap.Edge, depth, along, pillLen), rt.Dragging, now)

	// hovered ring
	hover := -1
	if depth >= 0 && depth <= pillDepth+8 {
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
		pillCenter := float32(notchLong) / 2
		pillStart := pillCenter - pillLen/2 - notchFilletR
		pillEnd := pillCenter + pillLen/2 + notchFilletR
		inPillZone := depth <= pillDepth+8 && along >= pillStart && along <= pillEnd
		inGripZone := notchGripAt(snap.Edge, depth, along, pillLen)
		overCard := depth > pillDepth+8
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

func notchWindowPointLocal(edge string, relX, relY, W, H float32) (depth, along float32, inside bool) {
	inside = relX >= 0 && relY >= 0 && relX <= W && relY <= H
	var x, y float32
	switch edge {
	case "left":
		x, y = relX, relY
	case "top":
		x, y = relY, relX
	case "bottom":
		x, y = H-relY, relX
	default:
		x, y = W-relX, relY
	}
	return x, y, inside
}

func notchCursorLocal(edge string, b mygo.Rectangle, cur mygo.Point) (depth, along float32, inside bool) {
	relX := float32(cur.X - b.X)
	relY := float32(cur.Y - b.Y)
	return notchWindowPointLocal(edge, relX, relY, float32(b.Width), float32(b.Height))
}

// notchCursorLocalScaled maps a screen cursor into base-space notch coords for
// the current Size scale.
func notchCursorLocalScaled(edge string, b mygo.Rectangle, cur mygo.Point, scale float32) (depth, along float32, inside bool) {
	if scale <= 0 {
		scale = 1
	}
	relX := float32(cur.X-b.X) / scale
	relY := float32(cur.Y-b.Y) / scale
	return notchWindowPointLocal(edge, relX, relY, float32(b.Width)/scale, float32(b.Height)/scale)
}

func pointInInputRects(rects []mygo.Rectangle, cur Rect2D, bounds mygo.Rectangle) bool {
	return pointInInputRectsScaled(rects, cur, bounds, 1)
}

func pointInInputRectsScaled(rects []mygo.Rectangle, cur Rect2D, bounds mygo.Rectangle, scale float32) bool {
	if scale <= 0 {
		scale = 1
	}
	px := (float32(cur.X - bounds.X)) / scale
	py := (float32(cur.Y - bounds.Y)) / scale
	for _, r := range rects {
		if px >= float32(r.X) && px < float32(r.X+r.Width) && py >= float32(r.Y) && py < float32(r.Y+r.Height) {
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
	snap := a.buildNotchSnapshot()
	scale := snap.Scale
	if scale <= 0 {
		scale = 1
	}
	wx := ev.Window.X / scale
	wy := ev.Window.Y / scale
	depth, along, _ := notchWindowPointLocal(edge, wx, wy, float32(snap.Width), float32(snap.Height))

	switch ev.Kind {
	case ui.PointerPress:
		if ev.Button != 0 {
			return
		}
		if snap.Alert != nil && pointInAlert(snap, wx, wy) {
			if pointInAlertDismiss(snap, wx, wy) {
				a.dismissNotchResetAlert()
			}
			return
		}
		pillLen, centers := NotchPillLayoutFor(snap.Edge, len(snap.Cells))
		inGrip := notchGripAt(snap.Edge, depth, along, pillLen) && !snap.Folded
		rt.PressActive = true
		rt.PressAlt = ev.Mods&ui.Alt != 0
		rt.PressX = wx
		rt.PressY = wy
		rt.PressMoved = false
		rt.PressHover = -1
		rt.PressOnCard = false
		if depth <= notchPillDepthFor(snap.Edge)+8 {
			best := float32(1e9)
			for i, c := range centers {
				d := float32(math.Abs(float64(along - c)))
				if d < notchRing/2+4 && d < best {
					best = d
					rt.PressHover = i
				}
			}
		}
		if snap.CardVisible && rt.Hover >= 0 && rt.PressHover < 0 {
			r := notchCardRect(snap)
			if wx >= float32(r.X) && wx < float32(r.X+r.Width) &&
				wy >= float32(r.Y) && wy < float32(r.Y+r.Height) {
				rt.PressOnCard = true
			}
		}
		if inGrip {
			a.beginNotchCarry(true)
		}
	case ui.PointerMove:
		if !rt.PressActive || rt.Dragging {
			return
		}
		dx := float64(wx - rt.PressX)
		dy := float64(wy - rt.PressY)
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
			rt.PressMoved = false
			rt.PressOnCard = false
			return
		}
		if rt.PressActive && !rt.PressMoved && ev.Button == 0 && !snap.Folded {
			if rt.PressOnCard && rt.Hover >= 0 && rt.Hover < len(snap.Cells) {
				cell := snap.Cells[rt.Hover]
				rt.PressActive = false
				rt.PressMoved = false
				rt.PressOnCard = false
				a.refreshNotchCell(cell)
				return
			}
			if rt.PressHover >= 0 && rt.PressHover < len(snap.Cells) {
				cell := snap.Cells[rt.PressHover]
				rt.PressActive = false
				rt.PressMoved = false
				a.refreshNotchCell(cell)
				return
			}
		}
		rt.PressActive = false
		rt.PressMoved = false
		rt.PressOnCard = false
	case ui.PointerCancel:
		if rt.Dragging {
			a.endNotchCarry()
		}
		rt.PressActive = false
		rt.PressMoved = false
		rt.PressOnCard = false
	}
}

// refreshNotchCell starts the press-turn refresh for a cell; clicking either a
// ring or its open card (including the error retry area) triggers it.
func (a *perchApp) refreshNotchCell(cell notchCell) {
	if cell.Key == "__empty" || strings.TrimSpace(cell.Provider) == "" {
		return
	}
	if rt := a.notch; rt != nil {
		rt.markRefreshing(cell.Provider, time.Now())
		a.applyNotch()
	}
	go a.refreshProvider(cell.Provider)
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
	scale := EffectiveNotchScale(a.cfg, a.winState)
	a.mu.Unlock()
	disp := notchDisplayForLabel(label)
	cursor := notchCursorScreenPoint()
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
	rt.DragStretch = 0
	rt.DragShift = 0
	rt.DragDir = 0
	rt.dragVel = 0
	rt.dragLastAt = time.Time{}
	rt.DragCells = len(a.buildNotchSnapshot().Cells)
	// The carry keeps the hand where it was relative to the pointer, expressed
	// as a perimeter offset so it survives travelling round corners.
	oldW, oldH := notchWindowSizeScaled(edge, scale)
	center0 := notchWindowCenterAlong(edge, clampFloat(al, 0, 1), oldW, oldH, area)
	handPerim := notchPerimFromEdge(edge, center0, area)
	cursorPerim := notchPerimForPoint(area, float64(cursor.X), float64(cursor.Y))
	rt.dragPerimOff = handPerim - cursorPerim
	rt.dragShownPerim = notchPerimWrap(handPerim, notchPerimLen(area))
	rt.dragPerimVel = 0
	rt.dragSpringAt = time.Time{}
	rt.dragLastAlongPx = center0
	rt.dragLastPos = center0
	rt.DragEdge = edge
	rt.DragAlong = clampFloat(al, 0, 1)
	rt.Landing = false
	rt.hasLastBnds = false
	a.applyNotch()
}

func notchDragStretchState(edge string, n int, vel float64) (stretch, shift, dir float32) {
	if math.Abs(vel) < 1 {
		return 0, 0, 0
	}
	frac := math.Abs(vel) / notchDragStretchSpd
	if frac > 1 {
		frac = 1
	}
	s := float32(notchDragMaxStretch * frac)
	baseLen, _ := NotchPillLayoutFor(edge, n)
	if baseLen <= 0 {
		return 0, 0, 0
	}
	const pillMargin float32 = 2
	const gripMargin float32 = 12
	center := float32(notchLong) / 2
	lowRoom := center - baseLen/2 - pillMargin
	if lowRoom < 0 {
		lowRoom = 0
	}
	highGripRoom := float32(notchLong) - gripMargin - notchGripAlong(baseLen)
	if highGripRoom < 0 {
		highGripRoom = 0
	}
	ext := baseLen * s
	if vel > 0 {
		// Trailing (low) end extends; slide the window negative if the grip end
		// has room, so the hand keeps its screen position.
		dir = 1
		q := ext - lowRoom
		if q < 0 {
			q = 0
		}
		if q > highGripRoom {
			q = highGripRoom
		}
		if ext > lowRoom+q {
			ext = lowRoom + q
			s = ext / baseLen
		}
		shift = -q
	} else {
		// Trailing (high) end extends; sliding the window positive cancels in
		// local coordinates, leaving the grip in place while the low end gains room.
		dir = -1
		if ext > lowRoom {
			ext = lowRoom
			s = ext / baseLen
		}
		shift = ext
	}
	return s, shift, dir
}

func (a *perchApp) notchDragTick() {
	rt := a.notch
	if rt == nil || !rt.Dragging {
		return
	}
	cursor := notchCursorScreenPoint()
	dispD := notchNearestDisplay(cursor)
	disp := dispD.Label
	area := rect2D(dispD.WorkArea)
	prevEdge := rt.DragEdge
	prevShown := rt.DragAlong
	now := time.Now()

	// Follow the cursor's projection on the work-area border with a brisk spring
	// (codenotch FOLLOW .2/.84); wrapping the perimeter carries the hand smoothly
	// round corners and the edge follows where the hand actually is.
	perim := notchPerimLen(area)
	cursorPerim := notchPerimForPoint(area, float64(cursor.X), float64(cursor.Y))
	targetPerim := cursorPerim + rt.dragPerimOff
	if rt.dragSpringAt.IsZero() {
		rt.dragShownPerim = notchPerimWrap(targetPerim, perim)
		rt.dragPerimVel = 0
		rt.dragSpringAt = now
	} else {
		dt := now.Sub(rt.dragSpringAt).Seconds()
		if dt < 0 {
			dt = 0
		}
		if dt > 1.0/30 {
			dt = 1.0 / 30
		}
		rt.dragSpringAt = now
		gap := notchPerimDelta(targetPerim, rt.dragShownPerim, perim)
		if math.Abs(gap) < 0.05 && math.Abs(rt.dragPerimVel) < 1 {
			rt.dragShownPerim = notchPerimWrap(targetPerim, perim)
			rt.dragPerimVel = 0
		} else if dt > 0 {
			moved, v := springStep(gap, rt.dragPerimVel, dt, 0.2, 0.84)
			rt.dragShownPerim = notchPerimWrap(rt.dragShownPerim+moved, perim)
			rt.dragPerimVel = v
		}
	}
	edge, alongScreen := notchPlaceAtPerim(rt.dragShownPerim, area)
	scale := a.effectiveNotchScale()
	w, h := notchWindowSizeScaled(edge, scale)
	along := notchAlongForCenterFree(edge, alongScreen, w, h, area)

	if edge != prevEdge {
		rt.dragVel = 0
		rt.dragLastAt = time.Time{}
		rt.dragLastAlongPx = alongScreen
	} else if !rt.dragLastAt.IsZero() {
		dt := now.Sub(rt.dragLastAt).Seconds()
		if dt > 0 && dt < 0.25 {
			inst := (alongScreen - rt.dragLastAlongPx) / dt
			k := 1 - math.Exp(-dt/0.06)
			rt.dragVel += (inst - rt.dragVel) * k
		}
		rt.dragLastAlongPx = alongScreen
	} else {
		rt.dragLastAlongPx = alongScreen
	}
	rt.dragLastAt = now
	rt.dragLastPos = alongScreen

	prevStretch, prevShift, prevDir := rt.DragStretch, rt.DragShift, rt.DragDir
	rt.DragStretch, rt.DragShift, rt.DragDir = notchDragStretchState(edge, rt.DragCells, rt.dragVel/scale)
	changed := edge != prevEdge || disp != rt.DragLabel || math.Abs(along-rt.DragAlong) > 0.0005 ||
		math.Abs(along-prevShown) > 0.0002 ||
		math.Abs(float64(rt.DragStretch-prevStretch)) > 0.0004 ||
		math.Abs(float64(rt.DragShift-prevShift)) > 0.05 || rt.DragDir != prevDir
	rt.DragEdge = edge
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
	target := clampFloat(rt.DragAlong, 0, 1)
	now := time.Now()
	rt.Dragging = false
	rt.Landing = true
	rt.landEdge = edge
	rt.landLabel = rt.DragLabel
	rt.landArea = rt.DragArea
	rt.landAlong = rt.DragAlong
	rt.landTarget = target
	span := notchAlongSpanPxScaled(edge, rt.DragArea, a.effectiveNotchScale())
	rt.landVel = 0
	if span > 0 {
		sign := 1.0
		if edge == "bottom" || edge == "left" {
			sign = -1
		}
		rt.landVel = rt.dragPerimVel * sign / span
	}
	rt.landLast = now
	rt.DragCells = 0
	rt.DragStretch = 0
	rt.DragShift = 0
	rt.DragDir = 0
	rt.dragVel = 0
	rt.dragLastAt = time.Time{}
	rt.setGripState(false, false, now)
	rt.PressActive = false
	rt.PressMoved = false
	rt.Hover = -1
	rt.CardVisible = false
	rt.cardHover = -2
	rt.hasLastBnds = false
	a.applyNotch()
}

// advanceNotchLanding steps the release spring; once it comes to rest it commits
// the resting edge/along to state and returns false.
func (a *perchApp) advanceNotchLanding(now time.Time) bool {
	rt := a.notch
	if rt == nil || !rt.Landing {
		return false
	}
	if rt.landLast.IsZero() {
		rt.landLast = now
		return true
	}
	dt := now.Sub(rt.landLast).Seconds()
	if dt < 0 {
		dt = 0
	}
	if dt > 1.0/30 {
		dt = 1.0 / 30
	}
	rt.landLast = now
	gap := rt.landTarget - rt.landAlong
	span := notchAlongSpanPxScaled(rt.landEdge, rt.landArea, a.effectiveNotchScale())
	settled := span <= 0 || (math.Abs(gap)*span < 0.3 && math.Abs(rt.landVel)*span < 6)
	if !settled {
		if dt > 0 {
			moved, v := springStep(gap, rt.landVel, dt, 0.3, 0.74)
			rt.landAlong += moved
			rt.landVel = v
		}
		return true
	}
	rt.landAlong = rt.landTarget
	rt.landVel = 0
	rt.Landing = false
	edge := rt.landEdge
	label := rt.landLabel
	a.mu.Lock()
	a.winState.Docked = true
	a.winState.SurfaceLocal = "notch"
	a.winState.SurfaceOverrideAt = time.Now().UnixMilli()
	a.winState.NotchEdge = edge
	a.winState.NotchEdgeLocal = edge
	a.winState.NotchOverrideAt = a.winState.SurfaceOverrideAt
	if a.winState.NotchAlong == nil {
		a.winState.NotchAlong = map[string]float64{}
	}
	a.winState.NotchAlong[edge] = clampFloat(rt.landTarget, 0, 1)
	a.winState.NotchMonitor = label
	show := EffectiveNotchShow(a.cfg, a.winState)
	a.persistStateLocked()
	a.mu.Unlock()
	a.emitEffectiveOptionsPatch()
	rt.setFolded(show == "hover", true, now)
	rt.hasLastBnds = false
	a.applyNotch()
	a.rebuildTrayMenu()
	return false
}

// --- free HUD -> notch docking ---

// maybeDockFromFreeWindow checks whether the free HUD window was dragged against
// a work-area edge and, if so, docks it into notch mode. It runs only after a
// user drag settles; programmatic moves are separated by gen and never dock.
// Must run on the main thread.
func (a *perchApp) maybeDockFromFreeWindow(gen uint64) {
	if a.moveSeq.Load() != gen || a.hudDragging.Load() {
		return
	}
	if a.win == nil || a.win.IsDestroyed() || !a.win.IsVisible() || a.isDocked() {
		return
	}
	a.mu.Lock()
	if a.winState.Locked || a.winState.Docked || EffectiveSurface(a.cfg, a.winState) != "hud" {
		a.mu.Unlock()
		return
	}
	a.mu.Unlock()
	b := a.win.Bounds()
	fb := Rect2D{X: b.X, Y: b.Y, Width: b.Width, Height: b.Height}
	if fb.Width <= 0 || fb.Height <= 0 {
		return
	}
	disp := notchNearestDisplay(mygo.Point{X: b.X + b.Width/2, Y: b.Y + b.Height/2})
	area := rect2D(disp.WorkArea)
	start := Rect2D{
		X:      int(a.hudDragStartX.Load()),
		Y:      int(a.hudDragStartY.Load()),
		Width:  fb.Width,
		Height: fb.Height,
	}
	edge, ok := freeWindowDragDockEdge(start, fb, area)
	if !ok {
		return
	}
	along := notchAlongFromWindow(edge, fb, area)
	a.dock(edge, along, disp.Label)
}

func freeWindowEdgeDistance(fb, area Rect2D, edge string) int {
	switch edge {
	case "left":
		return fb.X - area.X
	case "right":
		return area.X + area.Width - (fb.X + fb.Width)
	case "top":
		return fb.Y - area.Y
	case "bottom":
		return area.Y + area.Height - (fb.Y + fb.Height)
	default:
		return 0
	}
}

// freeWindowDockEdge reports the nearest work-area edge when a free HUD window
// sits within notchDockMargin of it (negative distances mean the window was
// dragged past the edge). It returns an empty edge when the window is clear.
func freeWindowDockEdge(fb, area Rect2D) (string, int) {
	if fb.Width <= 0 || fb.Height <= 0 || area.Width <= 0 || area.Height <= 0 {
		return "", 0
	}
	edge := ""
	minD := 1 << 30
	for _, e := range []string{"left", "right", "top", "bottom"} {
		if d := freeWindowEdgeDistance(fb, area, e); d < minD {
			minD = d
			edge = e
		}
	}
	if minD > notchDockMargin {
		return "", minD
	}
	return edge, minD
}

// freeWindowDragDockEdge decides whether a completed drag should auto-dock.
// Starting inside the snap margin (for example on an undocked card restored
// against the edge) requires moving meaningfully closer to that edge, so a
// click or a small pull away does not immediately re-dock.
func freeWindowDragDockEdge(start, end, area Rect2D) (string, bool) {
	edge, dist := freeWindowDockEdge(end, area)
	if edge == "" {
		return "", false
	}
	startDist := freeWindowEdgeDistance(start, area, edge)
	if startDist <= notchDockMargin && startDist-dist < notchDockApproach {
		return "", false
	}
	return edge, true
}

// notchShortNotice trims an error message to a single short card line.
func notchShortNotice(msg string) string {
	msg = strings.Join(strings.Fields(msg), " ")
	r := []rune(msg)
	if len(r) > 56 {
		return string(r[:55]) + "…"
	}
	return msg
}

// showNotchNotice flashes a transient message at the bottom of the open notch
// card for six seconds (codenotch's notice).
func (a *perchApp) showNotchNotice(msg string) {
	msg = strings.TrimSpace(msg)
	if msg == "" {
		return
	}
	mygo.RunOnMain(func() {
		rt := a.notch
		if rt == nil {
			return
		}
		rt.Notice = msg
		rt.NoticeUntil = time.Now().Add(6 * time.Second)
		if rt.CardVisible {
			a.applyNotch()
		}
	})
}

// showNotchResetAlert shows the reset card (main thread). The card also appears
// while the notch is hidden, matching codenotch's reset_alert window.
func (a *perchApp) showNotchResetAlert(ev ResetAlert) {
	rt := a.notch
	if rt == nil || rt.win == nil || rt.win.IsDestroyed() {
		return
	}
	a.mu.Lock()
	docked := a.winState.Docked
	off := EffectiveNotchResetAlertsOff(a.cfg, a.winState)
	soundOff := EffectiveNotchResetSoundOff(a.cfg, a.winState)
	a.mu.Unlock()
	if !docked || off || a.taskbarActive() || a.currentSurface() != "notch" {
		return
	}
	snap := a.buildNotchSnapshot()
	icon, glyph := notchAlertIcon(snap.Cells, ev.Provider)
	a.showNotchAlertCard(&notchResetAlert{
		Provider: ev.Provider, Title: ev.Title, Subtitle: ev.Subtitle,
		Status: ev.Status, Next: ev.Next, Icon: icon, Glyph: glyph,
	}, notchResetAlertDur, !soundOff)
}

// previewNotchResetAlert shows a sample reset card for the first account.
func (a *perchApp) previewNotchResetAlert() {
	rt := a.notch
	if rt == nil || rt.win == nil || rt.win.IsDestroyed() {
		return
	}
	a.mu.Lock()
	docked := a.winState.Docked
	a.mu.Unlock()
	if !docked || a.taskbarActive() || a.currentSurface() != "notch" {
		return
	}
	snap := a.buildNotchSnapshot()
	provider, title, icon, glyph := "codex", "Codex", (*providerIconAsset)(nil), "C"
	for _, c := range snap.Cells {
		if c.Key == "__empty" {
			continue
		}
		provider, title, icon, glyph = c.Provider, c.Title, c.Icon, c.Glyph
		break
	}
	if strings.TrimSpace(title) == "" {
		title = "Codex"
	}
	a.showNotchAlertCard(&notchResetAlert{
		Provider: provider,
		Title:    tr(snap.Lang, title+" 已重置", title+" renewed"),
		Subtitle: tr(snap.Lang, "5h 限额已重置", "5h limit renewed"),
		Status:   tr(snap.Lang, "额度可用 · 0%", "Quota available · 0%"),
		Next:     tr(snap.Lang, "下次重置 · 2h", "Next reset · 2h"),
		Icon:     icon, Glyph: glyph,
	}, 4*time.Second, false)
}

func notchAlertIcon(cells []notchCell, provider string) (*providerIconAsset, string) {
	provider = strings.ToLower(strings.TrimSpace(provider))
	for _, c := range cells {
		if provider != "" && c.Provider == provider {
			return c.Icon, c.Glyph
		}
	}
	glyph := providerInitial(provider)
	if glyph == "" {
		glyph = "?"
	}
	return nil, glyph
}

func (a *perchApp) showNotchAlertCard(alert *notchResetAlert, dur time.Duration, sound bool) {
	rt := a.notch
	if rt == nil {
		return
	}
	now := time.Now()
	alert.Until = now.Add(dur)
	rt.ResetAlert = alert
	rt.resetAlertAt = now
	a.applyNotch()
	if sound {
		go playAlertSound()
	}
}

func (a *perchApp) dismissNotchResetAlert() {
	rt := a.notch
	if rt == nil || rt.ResetAlert == nil {
		return
	}
	rt.ResetAlert = nil
	a.applyNotch()
}

func (a *perchApp) settleNotchRefresh(provider string) {
	mygo.RunOnMain(func() {
		if a.notch == nil {
			return
		}
		a.notch.settleRefreshing(provider, time.Now())
		a.applyNotch()
	})
}

func (a *perchApp) refreshProvider(provider string) {
	provider = strings.TrimSpace(provider)
	if provider == "" {
		a.triggerManualRefresh()
		return
	}
	if a.fixturePath != "" {
		// fixture runs are hermetic; clicking just republishes the current model
		defer a.settleNotchRefresh(provider)
		a.pushModel(false)
		return
	}
	defer a.settleNotchRefresh(provider)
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
		a.showNotchNotice(tr(a.currentLang(), "刷新失败：", "Refresh failed: ") + notchShortNotice(err.Error()))
		return
	}
	a.stateRev++
	a.rawAccounts = data
	a.connected = true
	a.updatedAt = now
	a.mu.Unlock()
	a.history.Record(data, now)
	a.history.FlushIfDue(now, historyMinFlushGap)
	_ = WriteJSONAtomic(a.indexPath, BuildSanitizedIndex(data, now))
	a.pushModel(true)
}
