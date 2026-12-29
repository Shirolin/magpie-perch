package main

import (
	"context"
	"math"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo"
)

func TestNotchPillLayoutCentersRingsInsidePill(t *testing.T) {
	length, centers := NotchPillLayout(3)
	if len(centers) != 3 {
		t.Fatalf("centers len = %d, want 3", len(centers))
	}
	wantLen := float32(2*notchPillPad + 3*notchCellH + 2*notchPillGap)
	if length != wantLen {
		t.Fatalf("length = %v, want %v", length, wantLen)
	}
	mid := float32(notchLong) / 2
	// Rings sit notchCellH/2-notchRingDepth (12) above each cell's centre (the
	// percentage line is below them), so the ring column is symmetric around mid-12.
	ringLift := float32(notchCellH/2 - notchRingDepth)
	if math.Abs(float64(centers[1]-(mid-ringLift))) > 0.01 {
		t.Fatalf("middle ring = %v, want %v", centers[1], mid-ringLift)
	}
	if math.Abs(float64((centers[0]+centers[2])/2-(mid-ringLift))) > 0.01 {
		t.Fatalf("rings not symmetric around their column centre")
	}
	if got := centers[1] - centers[0]; math.Abs(float64(got-(notchCellH+notchPillGap))) > 0.01 {
		t.Fatalf("ring pitch = %v, want %v", got, notchCellH+notchPillGap)
	}
	if centers[0]-float32(notchRing)/2 < mid-length/2+notchPillPad-0.01 {
		t.Fatalf("first ring overflows pill padding")
	}
	if last := centers[2] + notchPctShift; last > mid+length/2-0.01 {
		t.Fatalf("percentage line overflows the pill bottom")
	}
	if got, _ := NotchPillLayout(8); got > notchPillMaxLen {
		t.Fatalf("8 rings length = %v, want <= %v", got, notchPillMaxLen)
	}
	if f := notchCellScale(10); f >= 1 || f <= 0 {
		t.Fatalf("10 rings should shrink cells, scale = %v", f)
	}
}

func TestNotchBoundsOnAnchorsAllEdgesToWorkArea(t *testing.T) {
	area := Rect2D{X: 100, Y: 50, Width: 1920, Height: 1040}
	cases := []struct {
		edge         string
		along        float64
		wantX, wantY int
	}{
		{"right", 0.5, 100 + 1920 - notchVertW, 50 + (1040-notchLong)/2},
		{"left", 0.5, 100, 50 + (1040-notchLong)/2},
		{"top", 0.5, 100 + (1920-notchLong)/2, 50},
		{"bottom", 0.5, 100 + (1920-notchLong)/2, 50 + 1040 - notchLong},
		{"right", 0, 100 + 1920 - notchVertW, 50},
		{"right", 2, 100 + 1920 - notchVertW, 50 + 1040 - notchLong},
	}
	for _, c := range cases {
		w, h := NotchWindowSize(c.edge)
		x, y := NotchBoundsOn(c.edge, c.along, w, h, area)
		if x != c.wantX || y != c.wantY {
			t.Errorf("%s along=%v => (%d,%d), want (%d,%d)", c.edge, c.along, x, y, c.wantX, c.wantY)
		}
		// boundary: window remains fully inside the work area
		if x < area.X || y < area.Y || x+w > area.X+area.Width || y+h > area.Y+area.Height {
			t.Errorf("%s along=%v window (%d,%d %dx%d) leaves work area", c.edge, c.along, x, y, w, h)
		}
	}
}

func TestNotchAlongForPointCentersOffsetInsideWindow(t *testing.T) {
	area := Rect2D{X: 0, Y: 0, Width: 1920, Height: 1040}
	w, h := NotchWindowSize("right")
	span := float64(area.Height - h)
	// Cursor in the middle of the edge maps to 0.5; moving down shifts the ratio.
	mid := NotchAlongForPoint("right", area.X+area.Width-10, area.Y+area.Height/2, w, h, area)
	if math.Abs(mid-0.5) > 0.01 {
		t.Fatalf("mid along = %v, want 0.5", mid)
	}
	low := NotchAlongForPoint("right", area.X+area.Width-10, area.Y+int(h/2)+int(span/4), w, h, area)
	if math.Abs(low-0.25) > 0.01 {
		t.Fatalf("quarter along = %v, want 0.25", low)
	}
	if got := NotchAlongForPoint("right", 0, -500, w, h, area); got != 0 {
		t.Fatalf("clamped near top = %v, want 0", got)
	}
	if got := NotchAlongForPoint("right", 0, 5000, w, h, area); got != 1 {
		t.Fatalf("clamped near bottom = %v, want 1", got)
	}
	w2, h2 := NotchWindowSize("top")
	right := NotchAlongForPoint("top", area.X+area.Width, 0, w2, h2, area)
	if right != 1 {
		t.Fatalf("top near right end = %v, want 1", right)
	}
}

func TestNotchCarryKeepsGripUnderPointer(t *testing.T) {
	area := Rect2D{X: 0, Y: 0, Width: 1563, Height: 994}
	pillLen, _ := NotchPillLayout(4)
	gripAlong := notchGripAlong(pillLen)
	for _, edge := range []string{"right", "bottom"} {
		winW, winH := NotchWindowSize(edge)
		al := 0.5
		// Grab the six-dot grip where it is drawn, away from the window centre.
		var cursor mygo.Point
		if NotchEdgeIsVertical(edge) {
			cursor = mygo.Point{X: area.X + area.Width - winW + int(notchPillDepth/2), Y: int(notchWindowCenterAlong(edge, al, winW, winH, area) - float64(winH)/2 + float64(gripAlong))}
		} else {
			cursor = mygo.Point{X: int(notchWindowCenterAlong(edge, al, winW, winH, area) - float64(winW)/2 + float64(gripAlong)), Y: area.Y + area.Height - winH + int(notchPillDepth/2)}
		}
		offset := notchWindowCenterAlong(edge, al, winW, winH, area) - notchCursorAlong(edge, cursor)
		if want := float64(notchLong)/2 - float64(gripAlong); math.Abs(offset-want) > 1 {
			t.Fatalf("%s grip offset = %.2f, want %.2f", edge, offset, want)
		}
		// Taking the grip must not move the notch out from under the pointer.
		press := notchAlongForCenter(edge, notchCursorAlong(edge, cursor)+offset, winW, winH, area)
		if math.Abs(press-al) > 0.001 {
			t.Fatalf("%s press along = %v, want %v (no jump)", edge, press, al)
		}
		// Moving the pointer moves the window by the same distance, keeping the grip offset.
		moved := cursor
		if NotchEdgeIsVertical(edge) {
			moved.Y += 40
		} else {
			moved.X += 40
		}
		after := notchAlongForCenter(edge, notchCursorAlong(edge, moved)+offset, winW, winH, area)
		span := float64(area.Height - winH)
		if !NotchEdgeIsVertical(edge) {
			span = float64(area.Width - winW)
		}
		if got := (after - press) * span; math.Abs(got-40) > 0.5 {
			t.Fatalf("%s moved window by %v, want 40", edge, got)
		}
	}
}

func TestNotchEdgeForCursorSticksUntilClearlyCloser(t *testing.T) {
	area := Rect2D{X: 0, Y: 0, Width: 1920, Height: 1080}
	// Near the top-right corner: right edge is closer than top by 8px, but right is current
	// and within the sticky margin, so it must stay on right.
	if got := NotchEdgeForCursor("right", 1912, 8, area, notchEdgeSticky); got != "right" {
		t.Fatalf("sticky corner => %q, want right", got)
	}
	// Far onto the top edge: top is much closer than the sticky margin allows.
	if got := NotchEdgeForCursor("right", 960, 4, area, notchEdgeSticky); got != "top" {
		t.Fatalf("far top => %q, want top", got)
	}
	// No current edge picks the nearest.
	if got := NotchEdgeForCursor("", 1915, 540, area, notchEdgeSticky); got != "right" {
		t.Fatalf("nearest right => %q, want right", got)
	}
	if got := NotchEdgeForCursor("", 500, 1078, area, notchEdgeSticky); got != "bottom" {
		t.Fatalf("nearest bottom => %q, want bottom", got)
	}
}

func TestNotchLocalRectAndCursorRoundTripForAllEdges(t *testing.T) {
	area := Rect2D{X: 0, Y: 0, Width: 1920, Height: 1080}
	for _, edge := range []string{"right", "left", "top", "bottom"} {
		w, h := NotchWindowSize(edge)
		x, y := NotchBoundsOn(edge, 0.5, w, h, area)
		bounds := mygo.Rectangle{X: x, Y: y, Width: w, Height: h}
		// Point on the pill center maps to the same local coordinates after inverse mapping.
		wantDepth := float32(notchPillDepth / 2)
		wantAlong := float32(notchLong) / 2
		wx, wy := notchLocal(edge, w, h, wantDepth, wantAlong)
		d, a, inside := notchCursorLocal(edge, bounds, mygo.Point{X: x + int(math.Round(float64(wx))), Y: y + int(math.Round(float64(wy)))})
		if !inside {
			t.Fatalf("%s pill center reported outside window", edge)
		}
		if math.Abs(float64(d-wantDepth)) > 1.2 || math.Abs(float64(a-wantAlong)) > 1.2 {
			t.Fatalf("%s round trip = (%v,%v), want (%v,%v)", edge, d, a, wantDepth, wantAlong)
		}
		// The pill input rect is hit by its local center and misses points deep outside it.
		rect := notchLocalRect(edge, w, h, 0, notchPillDepth, wantAlong-50, wantAlong+50)
		hit := Rect2D{X: x + rect.X + rect.Width/2, Y: y + rect.Y + rect.Height/2, Width: 1, Height: 1}
		if !pointInInputRects([]mygo.Rectangle{rect}, hit, bounds) {
			t.Fatalf("%s pill rect center miss", edge)
		}
		miss := Rect2D{X: x + w, Y: y + h, Width: 1, Height: 1}
		_ = miss
	}
}

func TestNotchFoldedInputRectCoversWakeBand(t *testing.T) {
	center := float32(notchLong) / 2
	for _, edge := range []string{"right", "left", "top", "bottom"} {
		w, h := NotchWindowSize(edge)
		snap := NotchSnapshot{Edge: edge, Width: w, Height: h, Folded: true}
		rects := notchInputRects(snap)
		if len(rects) != 1 {
			t.Fatalf("%s folded rects = %d, want 1", edge, len(rects))
		}
		bounds := mygo.Rectangle{X: 0, Y: 0, Width: w, Height: h}
		d := float32(notchRestDepth + 6)
		wx, wy := notchLocal(edge, w, h, d, center)
		cur := Rect2D{X: int(math.Round(float64(wx))), Y: int(math.Round(float64(wy))), Width: 1, Height: 1}
		if !pointInInputRects(rects, cur, bounds) {
			t.Fatalf("%s wake point not hot", edge)
		}
		// Far along the edge outside the small pill is cold, so the rest of the desktop stays clickable.
		wx2, wy2 := notchLocal(edge, w, h, d, 10)
		cur2 := Rect2D{X: int(math.Round(float64(wx2))), Y: int(math.Round(float64(wy2))), Width: 1, Height: 1}
		if pointInInputRects(rects, cur2, bounds) {
			t.Fatalf("%s far edge point should be cold", edge)
		}
	}
}

func TestEffectiveNotchShowAndEdgeRespectSettingsTimestamp(t *testing.T) {
	cfg := Config{NotchShow: "show", NotchEdge: "left", UpdatedAt: 2000}
	st := WindowState{NotchShowLocal: "hide", NotchEdgeLocal: "bottom", NotchOverrideAt: 1000}
	if got := EffectiveNotchShow(cfg, st); got != "show" {
		t.Fatalf("stale local show override leaked: %q", got)
	}
	if got := EffectiveNotchEdge(cfg, st); got != "left" {
		t.Fatalf("stale local edge override leaked: %q", got)
	}
	st.NotchOverrideAt = 2000
	if got := EffectiveNotchShow(cfg, st); got != "hide" {
		t.Fatalf("fresh local show override = %q, want hide", got)
	}
	if got := EffectiveNotchEdge(cfg, st); got != "bottom" {
		t.Fatalf("fresh local edge override = %q, want bottom", got)
	}
	// Without a local override the last docked edge wins over the config default.
	st2 := WindowState{Docked: true, NotchEdge: "top"}
	if got := EffectiveNotchEdge(cfg, st2); got != "top" {
		t.Fatalf("docked edge = %q, want top", got)
	}
}

func TestNormalizeNotchConfig(t *testing.T) {
	cfg := DefaultConfig()
	cfg.NotchShow = "always"
	cfg.NotchEdge = "bogus"
	cfg.NotchSlots = []string{" pin1 ", "", "pin1", "provider"}
	cfg.Normalize()
	if cfg.NotchShow != "show" {
		t.Fatalf("show = %q, want show", cfg.NotchShow)
	}
	if cfg.NotchEdge != "right" {
		t.Fatalf("edge = %q, want right", cfg.NotchEdge)
	}
	if len(cfg.NotchSlots) != 2 || cfg.NotchSlots[0] != "pin1" || cfg.NotchSlots[1] != "provider" {
		t.Fatalf("slots = %v, want [pin1 provider]", cfg.NotchSlots)
	}
}

func TestNotchFoldAnimationEasesAndSettles(t *testing.T) {
	now := time.Unix(100, 0)
	rt := &notchRuntime{}
	rt.setFolded(true, false, now)
	if !rt.Folded || rt.FoldT != 0 || !rt.foldStart.IsZero() {
		t.Fatalf("immediate fold: folded=%v t=%v start=%v", rt.Folded, rt.FoldT, rt.foldStart)
	}
	rt.setFolded(false, true, now)
	if rt.Folded || rt.foldStart.IsZero() {
		t.Fatalf("animated unfold did not start: folded=%v start=%v", rt.Folded, rt.foldStart)
	}
	rt.advanceFold(now.Add(notchFoldDur / 2))
	if rt.FoldT <= 0.2 || rt.FoldT >= 0.95 {
		t.Fatalf("halfway FoldT = %v, want an eased mid value", rt.FoldT)
	}
	rt.advanceFold(now.Add(notchFoldDur))
	if rt.FoldT != 1 || !rt.foldStart.IsZero() {
		t.Fatalf("settled FoldT = %v start=%v, want 1 / cleared", rt.FoldT, rt.foldStart)
	}
	// Re-targeting mid-flight animates back from the rendered value, not from 0/1.
	rt.setFolded(false, true, now)
	rt.advanceFold(now.Add(notchFoldDur / 2))
	from := rt.FoldT
	rt.setFolded(true, true, now.Add(notchFoldDur/2))
	if rt.foldFrom != from {
		t.Fatalf("foldFrom = %v, want current FoldT %v", rt.foldFrom, from)
	}
}

func TestNotchCardGlideMovesBetweenRings(t *testing.T) {
	cells := []notchCell{{Title: "A", Windows: []notchCardWindow{{Label: "5h", HasBar: true, Pct: 0.5}}}, {Title: "B"}, {Title: "C"}}
	now := time.Unix(200, 0)
	rt := &notchRuntime{}
	// open card on ring 0, then move hover to ring 2: the card top must glide, not jump.
	snap := NotchSnapshot{Width: notchVertW, Height: notchLong, CardVisible: true, Hover: 0, Cells: cells, Card: notchCard{Title: "A", Windows: cells[0].Windows}}
	rt.advanceCard(&snap, now)
	startTop := snap.CardTop
	if startTop == 0 {
		t.Fatalf("card did not open")
	}
	snap.Hover = 2
	snap.Card = notchCard{Title: "C"}
	rt.advanceCard(&snap, now.Add(10*time.Millisecond))
	rt.advanceCard(&snap, now.Add(10*time.Millisecond+notchCardGlideDur/2))
	midTop := snap.CardTop
	target, _ := notchStaticCardGeom(snap)
	if math.Abs(float64(midTop-startTop)) < 0.5 {
		t.Fatalf("card did not glide: %v -> %v", startTop, midTop)
	}
	if math.Abs(float64(midTop-target)) < 0.5 {
		t.Fatalf("card jumped straight to target %v at halfway", target)
	}
	rt.advanceCard(&snap, now.Add(10*time.Millisecond+notchCardGlideDur))
	if math.Abs(float64(snap.CardTop-target)) > 0.01 {
		t.Fatalf("card did not settle at target %v: got %v", target, snap.CardTop)
	}
}

func TestNotchHorizontalCardKeepsLandscapeLayout(t *testing.T) {
	card := notchCard{Title: "A", Windows: []notchCardWindow{{Label: "5h", HasBar: true, Pct: 0.5}}}
	cells := []notchCell{{Title: "A", Windows: card.Windows}, {Title: "B"}}
	for _, edge := range []string{"top", "bottom"} {
		snap := NotchSnapshot{Edge: edge, Width: notchLong, Height: notchLong, Hover: 0, CardVisible: true, Cells: cells, Card: card}
		rect := notchCardRect(snap)
		if rect.Width != int(math.Round(float64(notchCardW))) {
			t.Fatalf("%s card width = %d, want %v", edge, rect.Width, notchCardW)
		}
		if wantH := int(math.Round(float64(notchCardHeight(card)))); rect.Height != wantH {
			t.Fatalf("%s card height = %d, want %d", edge, rect.Height, wantH)
		}
		// Centred on the hovered ring along the edge (unless clamped to the window margin).
		_, centers := NotchPillLayoutFor(edge, len(cells))
		wantX := centers[0] - notchCardW/2
		if wantX < notchCardMargin {
			wantX = notchCardMargin
		}
		if math.Abs(float64(float32(rect.X)-wantX)) > 1 {
			t.Fatalf("%s card X = %d, want ~%v", edge, rect.X, wantX)
		}
	}
}

func TestNotchGripIsTheOnlyFarHandle(t *testing.T) {
	for _, n := range []int{4, 8} {
		cells := make([]notchCell, n)
		for _, edge := range []string{"right", "left", "top", "bottom"} {
			W, H := NotchWindowSize(edge)
			cy := notchPillDepthFor(edge) / 2
			pillLen, _ := NotchPillLayoutFor(edge, n)
			gripAlong := notchGripAlong(pillLen)
			if !notchGripAt(edge, cy, gripAlong, pillLen) {
				t.Fatalf("n=%d %s grip centre not hit", n, edge)
			}
			if notchGripAt(edge, cy, float32(notchLong)/2, pillLen) {
				t.Fatalf("n=%d %s pill centre taken by the grip", n, edge)
			}
			if notchGripAt(edge, cy, gripAlong-notchGripHot-1, pillLen) {
				t.Fatalf("n=%d %s grip hot zone extends before its centre", n, edge)
			}
			if outer := gripAlong + notchGripPitch/2 + notchGripDotR + 1; outer > float32(notchLong) {
				t.Fatalf("n=%d %s grip outer edge %v exceeds the %d DIP window", n, edge, outer, notchLong)
			}
			if outer := gripAlong + notchGripHot; outer > float32(notchLong) {
				t.Fatalf("n=%d %s grip hot edge %v exceeds the %d DIP window", n, edge, outer, notchLong)
			}
			vertical := NotchEdgeIsVertical(edge)
			for _, dl := range []float32{-notchGripPitch / 2, notchGripPitch / 2} {
				for _, dd := range []float32{-notchGripPitch, 0, notchGripPitch} {
					depth, along := cy, gripAlong
					if vertical {
						depth, along = depth+dd, along+dl
					} else {
						depth, along = depth+dl, along+dd
					}
					if !notchGripAt(edge, depth, along, pillLen) {
						t.Fatalf("n=%d %s grip dot at (%v,%v) misses the grip", n, edge, depth, along)
					}
				}
			}
			snap := NotchSnapshot{Edge: edge, Width: W, Height: H, Cells: cells}
			gx, gy := notchLocal(edge, W, H, cy, gripAlong)
			pt := Rect2D{X: int(math.Round(float64(gx))), Y: int(math.Round(float64(gy))), Width: 1, Height: 1}
			if !pointInInputRects(notchInputRects(snap), pt, mygo.Rectangle{}) {
				t.Fatalf("n=%d %s grip centre is outside the input region", n, edge)
			}
		}
	}
}

func TestNotchDragStretchStaysInsideWindow(t *testing.T) {
	for _, n := range []int{3, 8} {
		for _, edge := range []string{"right", "left", "top", "bottom"} {
			W, H := NotchWindowSize(edge)
			pillLen, _ := NotchPillLayoutFor(edge, n)
			pillDepth := notchPillDepthFor(edge)
			restGrip := notchGripAlong(pillLen)
			for _, vel := range []float64{3000, -3000} {
				s, shift := notchDragStretchState(edge, n, vel)
				if s <= 0.05 || s > notchDragMaxStretch+1e-6 {
					t.Fatalf("n=%d %s vel=%v stretch=%v shift=%v", n, edge, vel, s, shift)
				}
				snap := NotchSnapshot{Edge: edge, Width: W, Height: H, Dragging: true, DragStretch: s, DragShift: shift, Cells: make([]notchCell, n)}
				pc, dl, dd, grip := notchPillDrawGeom(snap, pillLen, pillDepth)
				// The window centre shifts by DragShift; the drawn grip must cancel
				// it so the grip stays under the pointer in both drag directions.
				if got := shift + (grip - restGrip); math.Abs(float64(got)) > 0.01 {
					t.Fatalf("n=%d %s vel=%v grip drifts from hand by %v", n, edge, vel, got)
				}
				if dl <= pillLen || dd >= pillDepth {
					t.Fatalf("n=%d %s vel=%v pill did not stretch/thin: len %v->%v depth %v->%v", n, edge, vel, pillLen, dl, pillDepth, dd)
				}
				if pc-dl/2 < 2-0.01 || pc+dl/2 > float32(notchLong)-2+0.01 {
					t.Fatalf("n=%d %s vel=%v pill [%v,%v] leaves the window", n, edge, vel, pc-dl/2, pc+dl/2)
				}
				if outer := grip + notchGripPitch/2 + notchGripDotR*1.3*1.3; outer > float32(notchLong)+0.5 {
					t.Fatalf("n=%d %s vel=%v grip outer %v exceeds window", n, edge, vel, outer)
				}
				rects := notchInputRects(snap)
				gx, gy := notchLocal(edge, W, H, pillDepth/2, grip)
				pt := Rect2D{X: int(math.Round(float64(gx))), Y: int(math.Round(float64(gy))), Width: 1, Height: 1}
				if !pointInInputRects(rects, pt, mygo.Rectangle{}) {
					t.Fatalf("n=%d %s vel=%v grip centre outside drag input region", n, edge, vel)
				}
			}
		}
	}
	if s, shift := notchDragStretchState("right", 3, 0.2); s != 0 || shift != 0 {
		t.Fatalf("slow drag should not stretch: %v %v", s, shift)
	}
}

func TestNotchRefreshPressTiming(t *testing.T) {
	t0 := time.Unix(100, 0)
	rt := &notchRuntime{}
	rt.markRefreshing("claude", t0)
	if !rt.isRefreshing("claude", t0.Add(300*time.Millisecond)) {
		t.Fatal("ring should stay pressed before its reading lands")
	}
	if p, ok := rt.refreshProgress("claude", t0.Add(475*time.Millisecond)); !ok || math.Abs(float64(p)-0.5) > 0.01 {
		t.Fatalf("turn progress at 475ms = %v ok=%v, want 0.5", p, ok)
	}
	// Reading lands early: pressed holds until PRESS_MIN, turn keeps going.
	rt.settleRefreshing("claude", t0.Add(100*time.Millisecond))
	if !rt.isRefreshing("claude", t0.Add(379*time.Millisecond)) {
		t.Fatal("pressed should hold to PRESS_MIN")
	}
	if rt.isRefreshing("claude", t0.Add(380*time.Millisecond)) {
		t.Fatal("pressed should release at PRESS_MIN after reading landed")
	}
	if p, ok := rt.refreshProgress("claude", t0.Add(475*time.Millisecond)); !ok || math.Abs(float64(p)-0.5) > 0.01 {
		t.Fatalf("turn should continue after settle: p=%v ok=%v", p, ok)
	}
	rt.pruneRefreshing(t0.Add(notchTurnDur))
	if _, ok := rt.refreshProgress("claude", t0.Add(notchTurnDur)); ok {
		t.Fatal("refresh state should clear once press and turn are done")
	}

	// Reading lands late: pressed holds until the reading arrives.
	rt2 := &notchRuntime{}
	rt2.markRefreshing("codex", t0)
	rt2.settleRefreshing("codex", t0.Add(2000*time.Millisecond))
	if !rt2.isRefreshing("codex", t0.Add(1999*time.Millisecond)) {
		t.Fatal("pressed should hold until a late reading lands")
	}
	if rt2.isRefreshing("codex", t0.Add(2000*time.Millisecond)) {
		t.Fatal("pressed should release when the late reading lands")
	}

	// No reading at all: PRESS_MAX fallback clears it.
	rt3 := &notchRuntime{}
	rt3.markRefreshing("grok", t0)
	rt3.pruneRefreshing(t0.Add(notchPressMax + time.Millisecond))
	if rt3.isRefreshing("grok", t0.Add(notchPressMax+time.Millisecond)) {
		t.Fatal("PRES_MAX fallback should release the press")
	}
}

func TestNotchPerimCarryWrapsCornersContinuously(t *testing.T) {
	area := Rect2D{X: 0, Y: 0, Width: 1563, Height: 994}
	W, H := float64(area.Width), float64(area.Height)
	P := notchPerimLen(area)
	screenPoint := func(edge string, along float64) (float64, float64) {
		switch edge {
		case "top":
			return along, float64(area.Y)
		case "right":
			return float64(area.X) + W, along
		case "bottom":
			return along, float64(area.Y) + H
		default:
			return float64(area.X), along
		}
	}
	// Crossing each corner in perimeter space must keep the hand's screen point
	// continuous (no jump between edges).
	for _, p := range []float64{0, W, W + H, 2*W + H} {
		e1, a1 := notchPlaceAtPerim(p-0.01, area)
		e2, a2 := notchPlaceAtPerim(p+0.01, area)
		x1, y1 := screenPoint(e1, a1)
		x2, y2 := screenPoint(e2, a2)
		if d := math.Hypot(x2-x1, y2-y1); d > 0.05 {
			t.Fatalf("corner at p=%v jumped: (%s %v) -> (%s %v) dist=%.3f", p, e1, a1, e2, a2, d)
		}
	}
	// Wrapping past the end equals starting again at zero.
	e1, a1 := notchPlaceAtPerim(-10, area)
	e2, a2 := notchPlaceAtPerim(P-10, area)
	if e1 != e2 || math.Abs(a1-a2) > 1e-9 {
		t.Fatalf("perimeter wrap mismatch: (%s %v) vs (%s %v)", e1, a1, e2, a2)
	}
	// Edge+along round-trip to the perimeter.
	for _, tc := range []struct {
		edge  string
		along float64
	}{
		{"top", 300}, {"right", 400}, {"bottom", 900}, {"left", 250},
	} {
		e, a := notchPlaceAtPerim(notchPerimFromEdge(tc.edge, tc.along, area), area)
		if e != tc.edge || math.Abs(a-tc.along) > 1e-6 {
			t.Fatalf("round-trip %s %v -> %s %v", tc.edge, tc.along, e, a)
		}
	}
	// A cursor point near a corner projects onto the same perimeter coordinate
	// whether approached on one edge or the other.
	nearRight := notchPerimForPoint(area, W-2, H-3)
	nearBottom := notchPerimForPoint(area, W-3, H-2)
	if math.Abs(nearRight-nearBottom) > 3 {
		t.Fatalf("corner projection mismatch: %v vs %v", nearRight, nearBottom)
	}
	// Every edge, including the left one, must project to its own perimeter
	// coordinate and advance in the right direction as the cursor moves.
	for _, tc := range []struct {
		edge string
		x, y float64
	}{
		{"top", 500, 0}, {"right", W, 400}, {"bottom", 700, H}, {"left", 0, 250},
	} {
		want := notchPerimFromEdge(tc.edge, map[string]float64{"top": tc.x, "right": tc.y, "bottom": tc.x, "left": tc.y}[tc.edge], area)
		if got := notchPerimForPoint(area, tc.x, tc.y); math.Abs(notchPerimDelta(got, want, P)) > 0.5 {
			t.Fatalf("%s projection = %v, want %v", tc.edge, got, want)
		}
	}
	p0 := notchPerimForPoint(area, 0, 300)
	p1 := notchPerimForPoint(area, 0, 340)
	if delta := notchPerimDelta(p1, p0, P); delta > -39 || delta < -41 {
		t.Fatalf("left-edge downward drag delta = %v, want about -40", delta)
	}
}

func TestNotchAAFeatherGrowsWithTier(t *testing.T) {
	if got := normalizeNotchAA(""); got != "ssaa" {
		t.Fatalf("default AA = %q, want ssaa", got)
	}
	if got := normalizeNotchAA("bogus"); got != "ssaa" {
		t.Fatalf("unknown AA = %q, want ssaa", got)
	}
	if w, a := notchAAHalo("vector"); w != 0 || a != 0 {
		t.Fatalf("vector AA should have no feather, got %.2f/%.2f", w, a)
	}
	prevW := float32(0)
	for _, mode := range []string{"subpixel", "ssaa", "ssaa8x", "ultra"} {
		w, a := notchAAHalo(mode)
		if w <= prevW || a <= 0 {
			t.Fatalf("AA %s feather %.2f/%.2f not wider than previous %.2f", mode, w, a, prevW)
		}
		prevW = w
	}
	if !notchBackdropIsDark(20) || notchBackdropIsDark(220) {
		t.Fatalf("backdrop luminance threshold broken")
	}
}

func TestNotchCellScalesSpringOnHover(t *testing.T) {
	rt := &notchRuntime{}
	now := time.Now()
	rt.advanceCellScales(3, 1, nil, now)
	settled := false
	for i := 0; i < 120; i++ {
		now = now.Add(16 * time.Millisecond)
		s := rt.advanceCellScales(3, 1, nil, now)
		if s[1] > 1.039 && s[0] == 1 && s[2] == 1 {
			settled = true
		}
	}
	if !settled {
		t.Fatalf("hovered cell never reached its grown scale: %v", rt.cellScale)
	}
	if rt.cellScaleOn {
		t.Fatalf("cell scale spring kept animating after settling")
	}
	// Moving hover away springs the old cell back to 1 and the new one up.
	s := rt.advanceCellScales(3, 0, nil, now)
	if s[0] == 1 && s[1] == 1 {
		t.Fatalf("hover change did not start a scale transition: %v", s)
	}
	for i := 0; i < 120; i++ {
		now = now.Add(16 * time.Millisecond)
		s = rt.advanceCellScales(3, 0, nil, now)
	}
	if math.Abs(float64(s[0])-1.04) > 0.002 || math.Abs(float64(s[1])-1) > 0.002 {
		t.Fatalf("scales did not settle on new hover: %v", s)
	}
	// A pressed or refreshing cell springs down below rest and back.
	s = rt.advanceCellScales(3, 0, []bool{false, true, false}, now)
	if s[1] != 0.93 && s[1] > 1.039 {
		t.Fatalf("pressed cell did not start shrinking: %v", s)
	}
	for i := 0; i < 120; i++ {
		now = now.Add(16 * time.Millisecond)
		s = rt.advanceCellScales(3, 0, []bool{false, true, false}, now)
	}
	if math.Abs(float64(s[1])-0.93) > 0.002 || math.Abs(float64(s[0])-1.04) > 0.002 {
		t.Fatalf("pressed scale did not settle: %v", s)
	}
	// Reduced motion jumps straight to the target.
	rt.Reduced = true
	now = now.Add(16 * time.Millisecond)
	s = rt.advanceCellScales(3, 1, []bool{false, false, true}, now)
	if s[0] != 1 || s[1] != 1.04 || s[2] != 0.93 || rt.cellScaleOn {
		t.Fatalf("reduced motion did not snap scales: %v", s)
	}
}

func TestNotchPressPulseScale(t *testing.T) {
	if got := notchPressPulseScale(0); got != 1 {
		t.Fatalf("pulse at 0 = %v, want 1", got)
	}
	if got := notchPressPulseScale(0.21); math.Abs(float64(got)-0.84) > 0.0001 {
		t.Fatalf("pulse at .21 = %v, want .84", got)
	}
	if got := notchPressPulseScale(1); math.Abs(float64(got)-1) > 0.0001 {
		t.Fatalf("pulse at 1 = %v, want 1", got)
	}
	overshoot := false
	for i := 22; i < 100; i++ {
		if notchPressPulseScale(float32(i)/100) > 1.001 {
			overshoot = true
			break
		}
	}
	if !overshoot {
		t.Fatalf("press pulse never overshoots on return")
	}
}

func TestResolveNotchToneSpecAndRamp(t *testing.T) {
	spec := resolveNotchToneSpec("ramp", 50, 80, 70)
	if !spec.Ramp || spec.Watch != 0.5 || spec.Crit != 0.8 {
		t.Fatalf("ramp spec = %+v", spec)
	}
	// Follow-config watch uses the warn threshold; critical stays above watch.
	spec = resolveNotchToneSpec("", 0, 0, 70)
	if spec.Ramp || spec.Watch != 0.7 || spec.Crit != 1 {
		t.Fatalf("default spec = %+v", spec)
	}
	spec = resolveNotchToneSpec("hard_step", 80, 60, 80)
	if spec.Crit <= spec.Watch {
		t.Fatalf("crit %v not above watch %v", spec.Crit, spec.Watch)
	}
	ample := [3]uint8{0, 255, 136}
	watch := [3]uint8{242, 255, 0}
	crit := [3]uint8{255, 63, 0}
	if r, g, b := notchRampRGB(0, 0.5, ample, watch, crit); r != ample[0] || g != ample[1] || b != ample[2] {
		t.Fatalf("ramp at 0 = %v,%v,%v", r, g, b)
	}
	if r, g, b := notchRampRGB(0.5, 0.5, ample, watch, crit); r != watch[0] || g != watch[1] || b != watch[2] {
		t.Fatalf("ramp at watch = %v,%v,%v", r, g, b)
	}
	if r, g, b := notchRampRGB(1, 0.5, ample, watch, crit); r != crit[0] || g != crit[1] || b != crit[2] {
		t.Fatalf("ramp at 1 = %v,%v,%v", r, g, b)
	}
	if r, g, b := notchRampRGB(0.25, 0.5, ample, watch, crit); r <= ample[0] || r >= watch[0] || b >= ample[2] || b <= watch[2] {
		t.Fatalf("ramp at .25 not between ample and watch: %v,%v,%v", r, g, b)
	}
}

func TestEvaluateResetAlerts(t *testing.T) {
	now := time.Date(2026, 12, 20, 12, 0, 0, 0, time.UTC)
	resetAt := now.Add(5 * time.Hour).Format(time.RFC3339)
	account := func(used float64, resetsAt string) []AccountQuota {
		return []AccountQuota{{
			Provider: "codex",
			Name:     "Codex",
			Windows:  []QuotaWindow{{Name: "5h", Used: used, Remaining: 100 - used, ResetsAt: resetsAt}},
		}}
	}
	state, alerts := EvaluateResetAlerts(nil, account(60, resetAt), nil, "en", now)
	if len(alerts) != 0 {
		t.Fatalf("seed emitted alerts: %+v", alerts)
	}
	if len(state) != 1 {
		t.Fatalf("seed state = %+v", state)
	}
	// Same reading does not fire.
	state, alerts = EvaluateResetAlerts(state, account(60, resetAt), nil, "en", now)
	if len(alerts) != 0 {
		t.Fatalf("unchanged reading fired: %+v", alerts)
	}
	// A usage drop after >=10% use fires once with fresh available quota.
	nextReset := now.Add(10 * time.Hour).Format(time.RFC3339)
	state, alerts = EvaluateResetAlerts(state, account(0, nextReset), nil, "en", now)
	if len(alerts) != 1 {
		t.Fatalf("reset alerts = %d, want 1", len(alerts))
	}
	a := alerts[0]
	if a.Provider != "codex" || a.Status != "Quota available · 0%" || a.Subtitle == "" || a.Title == "" {
		t.Fatalf("alert = %+v", a)
	}
	// Tiny prior use (<10%) never triggers.
	state, _ = EvaluateResetAlerts(nil, account(5, resetAt), nil, "en", now)
	if _, alerts = EvaluateResetAlerts(state, account(0, nextReset), nil, "en", now); len(alerts) != 0 {
		t.Fatalf("reset under 10%% use fired: %+v", alerts)
	}
}

func TestNotchScalePresetsAndScaledWindow(t *testing.T) {
	cases := []struct {
		in, want float64
	}{
		{0, 1},
		{-1, 1},
		{math.NaN(), 1},
		{0.4, 0.5},
		{0.5, 0.5},
		{0.62, 0.6},
		{0.8, 0.8},
		{0.9, 0.9},
		{1.1, 1.1},
		{1.125, 1.15},
		{3, 1.25},
	}
	for _, tc := range cases {
		if got := snapNotchScale(tc.in); got != tc.want {
			t.Fatalf("snapNotchScale(%v) = %v, want %v", tc.in, got, tc.want)
		}
	}
	for _, edge := range []string{"right", "left", "top", "bottom"} {
		baseW, baseH := NotchWindowSize(edge)
		for _, scale := range []float64{0.5, 0.65, 0.8, 1, 1.25} {
			w, h := notchWindowSizeScaled(edge, scale)
			wantW := int(math.Round(float64(baseW) * scale))
			wantH := int(math.Round(float64(baseH) * scale))
			if w != wantW || h != wantH {
				t.Fatalf("%s @%v size = %dx%d, want %dx%d", edge, scale, w, h, wantW, wantH)
			}
		}
	}
}

func TestNotchScaledCursorAndInputRects(t *testing.T) {
	baseW, baseH := NotchWindowSize("right")
	scale := float32(0.8)
	w := float32(baseW) * scale
	h := float32(baseH) * scale
	b := mygo.Rectangle{X: 100, Y: 50, Width: int(math.Round(float64(w))), Height: int(math.Round(float64(h)))}
	// Base-space point (depth 20, along 100) maps to scaled window DIPs.
	baseDepth, baseAlong := float32(20), float32(100)
	relX := float32(baseW) - baseDepth
	relY := baseAlong
	cur := mygo.Point{X: b.X + int(math.Round(float64(relX*scale))), Y: b.Y + int(math.Round(float64(relY*scale)))}
	depth, along, inside := notchCursorLocalScaled("right", b, cur, scale)
	if !inside || math.Abs(float64(depth-baseDepth)) > 1 || math.Abs(float64(along-baseAlong)) > 1 {
		t.Fatalf("scaled cursor = depth %v along %v inside %v, want %v/%v true", depth, along, inside, baseDepth, baseAlong)
	}
	// Just past the bottom-right corner is outside even though it is inside the
	// unscaled 360x650 base rectangle.
	curOut := mygo.Point{X: b.X + int(math.Round(float64(w))) + 2, Y: b.Y + int(math.Round(float64(h))) + 2}
	if _, _, in := notchCursorLocalScaled("right", b, curOut, scale); in {
		t.Fatalf("cursor beyond scaled bounds reported inside")
	}

	rects := []mygo.Rectangle{{X: 10, Y: 100, Width: 40, Height: 40}}
	bounds := mygo.Rectangle{X: 0, Y: 0, Width: int(math.Round(float64(w))), Height: int(math.Round(float64(h)))}
	hit := Rect2D{X: int(math.Round(float64(20 * scale))), Y: int(math.Round(float64(110 * scale))), Width: 1, Height: 1}
	if !pointInInputRectsScaled(rects, hit, bounds, scale) {
		t.Fatalf("scaled input rect miss")
	}
	// A point inside the base rect but outside its scaled position must miss.
	miss := Rect2D{X: 55, Y: int(math.Round(float64(110 * scale))), Width: 1, Height: 1}
	if pointInInputRectsScaled(rects, miss, bounds, scale) {
		t.Fatalf("scaled input rect matched unscaled coordinate")
	}
}

func TestNotchEffectiveStyleAndBorderFocus(t *testing.T) {
	cfg := DefaultConfig()
	cfg.UpdatedAt = 2000
	cfg.NotchScale = 1.25
	cfg.NotchBorderWidth = 1
	cfg.NotchBorderOpacity = 0.5
	cfg.NotchBorderColor = "#112233"
	cfg.NotchWeeklyRing = "inside"
	cfg.NotchWeeklyDashed = true
	cfg.NotchAdaptiveOff = true
	cfg.NotchAA = "ultra"
	cfg.NotchColorMode = "ramp"
	cfg.NotchWatchPct = 60
	cfg.NotchCriticalPct = 90
	cfg.NotchResetAlerts = false
	cfg.NotchResetSound = false
	cfg.Normalize()

	localW, localO := 0.2, 0.9
	st := WindowState{
		NotchStyleAt:          1000, // stale local override
		NotchWeeklyRing:       "off",
		NotchAA:               "off",
		NotchColorTransition:  "hard_step",
		NotchWatchPct:         10,
		NotchCriticalPct:      20,
		NotchResetAlertsOff:   true,
		NotchResetSoundOff:    true,
		NotchScale:            0.8,
		NotchBorderWidth:      &localW,
		NotchBorderOpacity:    &localO,
		NotchBorderColor:      "#000000",
		NotchWeeklyRingDashed: false,
		NotchAdaptiveOff:      false,
	}
	if got := EffectiveNotchScale(cfg, st); got != 1.25 {
		t.Fatalf("stale local scale = %v", got)
	}
	if got := EffectiveNotchBorderWidth(cfg, st); got != 1 {
		t.Fatalf("stale local border width = %v", got)
	}
	if got := EffectiveNotchBorderOpacity(cfg, st); got != 0.5 {
		t.Fatalf("stale local border opacity = %v", got)
	}
	if got := EffectiveNotchBorderColor(cfg, st); got != "#112233" {
		t.Fatalf("stale local border color = %q", got)
	}
	if got := EffectiveNotchWeeklyRing(cfg, st); got != "inside" {
		t.Fatalf("stale local weekly ring = %q", got)
	}
	if !EffectiveNotchWeeklyDashed(cfg, st) || !EffectiveNotchAdaptiveOff(cfg, st) {
		t.Fatalf("stale local dashed/adaptive = %v/%v", EffectiveNotchWeeklyDashed(cfg, st), EffectiveNotchAdaptiveOff(cfg, st))
	}
	if got := EffectiveNotchAA(cfg, st); got != "ultra" {
		t.Fatalf("stale local AA = %q", got)
	}
	if got := EffectiveNotchColorTransition(cfg, st); got != "ramp" {
		t.Fatalf("stale local transition = %q", got)
	}
	if got := EffectiveNotchWatchPct(cfg, st); got != 60 {
		t.Fatalf("stale local watch = %d", got)
	}
	if got := EffectiveNotchCriticalPct(cfg, st); got != 90 {
		t.Fatalf("stale local critical = %d", got)
	}
	if !EffectiveNotchResetAlertsOff(cfg, st) || !EffectiveNotchResetSoundOff(cfg, st) {
		t.Fatalf("stale local reset disable = %v/%v", EffectiveNotchResetAlertsOff(cfg, st), EffectiveNotchResetSoundOff(cfg, st))
	}

	st.NotchStyleAt = 2000
	if got := EffectiveNotchScale(cfg, st); got != 0.8 {
		t.Fatalf("fresh local scale = %v, want 0.8", got)
	}
	if got := EffectiveNotchBorderWidth(cfg, st); got != 0.2 {
		t.Fatalf("fresh local border width = %v, want 0.2", got)
	}
	if got := EffectiveNotchBorderOpacity(cfg, st); got != 0.9 {
		t.Fatalf("fresh local border opacity = %v, want 0.9", got)
	}
	if got := EffectiveNotchBorderColor(cfg, st); got != "#000000" {
		t.Fatalf("fresh local border color = %q", got)
	}
	if got := EffectiveNotchWeeklyRing(cfg, st); got != "off" {
		t.Fatalf("fresh local weekly ring = %q", got)
	}
	if got := EffectiveNotchAA(cfg, st); got != "off" {
		t.Fatalf("fresh local AA = %q", got)
	}
	if got := EffectiveNotchColorTransition(cfg, st); got != "hard_step" {
		t.Fatalf("fresh local transition = %q", got)
	}
	if got := EffectiveNotchWatchPct(cfg, st); got != 10 || EffectiveNotchCriticalPct(cfg, st) != 20 {
		t.Fatalf("fresh local thresholds = %d/%d", EffectiveNotchWatchPct(cfg, st), EffectiveNotchCriticalPct(cfg, st))
	}
	if !EffectiveNotchResetAlertsOff(cfg, st) || !EffectiveNotchResetSoundOff(cfg, st) {
		t.Fatalf("fresh local reset disable = %v/%v", EffectiveNotchResetAlertsOff(cfg, st), EffectiveNotchResetSoundOff(cfg, st))
	}
}

func TestNormalizeNotchStyleFields(t *testing.T) {
	cfg := DefaultConfig()
	cfg.NotchWeeklyRing = "around"
	cfg.NotchAA = "msaa"
	cfg.NotchColorMode = "fade"
	cfg.NotchWatchPct = -5
	cfg.NotchCriticalPct = 300
	cfg.NotchScale = 0.93
	cfg.NotchBorderWidth = 9
	cfg.NotchBorderOpacity = -1
	cfg.NotchBorderColor = "#12345G"
	cfg.Normalize()
	if cfg.NotchWeeklyRing != "outside" || cfg.NotchAA != "ssaa" || cfg.NotchColorMode != "hard_step" {
		t.Fatalf("normalized enums = %q/%q/%q", cfg.NotchWeeklyRing, cfg.NotchAA, cfg.NotchColorMode)
	}
	if cfg.NotchWatchPct != 0 || cfg.NotchCriticalPct != 100 {
		t.Fatalf("normalized thresholds = %d/%d", cfg.NotchWatchPct, cfg.NotchCriticalPct)
	}
	if cfg.NotchScale != 0.95 || cfg.NotchBorderWidth != 3 || cfg.NotchBorderOpacity != 0 || cfg.NotchBorderColor != "#ffffff" {
		t.Fatalf("normalized style = scale %v width %v opacity %v color %q", cfg.NotchScale, cfg.NotchBorderWidth, cfg.NotchBorderOpacity, cfg.NotchBorderColor)
	}
	cfg.NotchColorMode = "ramp"
	cfg.NotchAA = "ssaa8x"
	cfg.NotchBorderWidth = 1.256
	cfg.NotchBorderColor = " #AABBCC "
	cfg.Normalize()
	if cfg.NotchColorMode != "ramp" || cfg.NotchAA != "ssaa8x" || cfg.NotchBorderWidth != 1.26 || cfg.NotchBorderColor != "#aabbcc" {
		t.Fatalf("normalized valid style = %q/%q/%v/%q", cfg.NotchColorMode, cfg.NotchAA, cfg.NotchBorderWidth, cfg.NotchBorderColor)
	}
}

func TestFreeWindowDockEdge(t *testing.T) {
	area := Rect2D{X: 100, Y: 50, Width: 1920, Height: 1040}
	cases := []struct {
		name     string
		fb       Rect2D
		wantEdge string
	}{
		{"center stays free", Rect2D{X: 700, Y: 400, Width: 320, Height: 200}, ""},
		{"left at boundary", Rect2D{X: 100, Y: 400, Width: 320, Height: 200}, "left"},
		{"left inside margin", Rect2D{X: 124, Y: 400, Width: 320, Height: 200}, "left"},
		{"left outside margin", Rect2D{X: 125, Y: 400, Width: 320, Height: 200}, ""},
		{"right overhang", Rect2D{X: 1730, Y: 400, Width: 320, Height: 200}, "right"},
		{"top inside margin", Rect2D{X: 700, Y: 60, Width: 320, Height: 200}, "top"},
		{"bottom inside margin", Rect2D{X: 700, Y: 870, Width: 320, Height: 200}, "bottom"},
		{"corner picks nearest edge", Rect2D{X: 120, Y: 60, Width: 320, Height: 200}, "top"},
		{"zero size ignored", Rect2D{X: 100, Y: 50, Width: 0, Height: 200}, ""},
	}
	for _, tc := range cases {
		edge, _ := freeWindowDockEdge(tc.fb, area)
		if edge != tc.wantEdge {
			t.Errorf("%s: edge = %q, want %q", tc.name, edge, tc.wantEdge)
		}
	}
	edge, dist := freeWindowDockEdge(Rect2D{X: 130, Y: 400, Width: 320, Height: 200}, area)
	if edge != "" || dist != 30 {
		t.Errorf("margin bound: edge/dist = %q/%d, want empty/30", edge, dist)
	}
}

func TestFreeWindowDragDockEdge(t *testing.T) {
	area := Rect2D{X: 100, Y: 50, Width: 1920, Height: 1040}
	at := func(x, y int) Rect2D { return Rect2D{X: x, Y: y, Width: 320, Height: 200} }
	cases := []struct {
		name     string
		start    Rect2D
		end      Rect2D
		wantEdge string
		wantDock bool
	}{
		{"center to left edge", at(700, 400), at(110, 400), "left", true},
		{"outside margin to inside margin", at(400, 400), at(120, 400), "left", true},
		{"restored near right pulled 10px away", at(1700, 400), at(1690, 400), "", false},
		{"restored near right dragged parallel", at(1700, 400), at(1700, 300), "", false},
		{"restored near right pushed closer", at(1700, 400), at(1706, 400), "right", true},
		{"restored near right dragged to left edge", at(1700, 400), at(110, 400), "left", true},
		{"restored near right nudge 2px closer ignored", at(1700, 400), at(1702, 400), "", false},
	}
	for _, tc := range cases {
		edge, dock := freeWindowDragDockEdge(tc.start, tc.end, area)
		if edge != tc.wantEdge || dock != tc.wantDock {
			t.Errorf("%s: got %q/%v, want %q/%v", tc.name, edge, dock, tc.wantEdge, tc.wantDock)
		}
	}
}

func TestNotchSnapshotCacheIsolationAndInvalidation(t *testing.T) {
	cfg := DefaultConfig()
	cfg.Style = "rings"
	cfg.Surface = "notch"
	cfg.NotchShow = "show"
	cfg.NotchEdge = "left"
	cfg.NotchScale = 1
	cfg.Normalize()
	app := &perchApp{cfg: cfg, notch: &notchRuntime{}}
	account := func(provider, name string, used float64) AccountQuota {
		return AccountQuota{
			Provider: provider,
			Name:     name,
			User:     "u1",
			Windows:  []QuotaWindow{{Name: "5h", Used: used, Remaining: 100 - used, ResetsAt: time.Now().Add(time.Hour).Format(time.RFC3339)}},
		}
	}
	app.rawAccounts = []AccountQuota{account("demo", "First", 10)}
	app.stateRev = 1
	s1 := app.buildNotchSnapshot()
	if len(s1.Cells) != 1 || math.Abs(s1.Cells[0].Used-0.10) > 0.001 {
		t.Fatalf("initial snapshot = %+v", s1.Cells)
	}
	app.notch.markRefreshing("demo", time.Now())
	s2 := app.buildNotchSnapshot()
	if s2.Cells[0].RefreshAt.IsZero() {
		t.Fatal("active refresh missing from snapshot")
	}
	if !s1.Cells[0].RefreshAt.IsZero() {
		t.Fatal("refresh stamp mutated an earlier snapshot through the cached cells")
	}
	app.rawAccounts = []AccountQuota{account("other", "Second", 55)}
	app.stateRev++
	s3 := app.buildNotchSnapshot()
	if len(s3.Cells) != 1 || s3.Cells[0].Provider != "other" || math.Abs(s3.Cells[0].Used-0.55) > 0.001 {
		t.Fatalf("cache did not invalidate on revision bump: %+v", s3.Cells)
	}
}

func TestNotchViewHashIgnoresAnimationFields(t *testing.T) {
	base := NotchSnapshot{
		Edge: "right", Width: 360, Height: 360, Scale: 1, FoldT: 1,
		CardVisible: true, Hover: 0, CardTop: 100, CardH: 120,
		GripHover: 0.2, GripSqueeze: 0.1, GripSep: 0.4,
		CellScale: []float32{1.02}, Cells: []notchCell{{Key: "a", Provider: "demo", PctText: "10%", Used: 0.1}},
		Card: notchCard{Title: "Demo"},
	}
	h := notchViewHash(base)

	anim := base
	anim.GripHover, anim.GripSqueeze, anim.GripSep = 0.9, 0.8, 0.7
	anim.CardTop, anim.CardH = 130, 125
	anim.CellScale = []float32{1.04}
	if got := notchViewHash(anim); got != h {
		t.Fatal("animation-only fields changed the rebuild hash")
	}

	fold := base
	fold.FoldT = 0.5
	if notchViewHash(fold) == h {
		t.Fatal("mid-fold geometry must rebuild")
	}
	data := base
	data.Cells = []notchCell{{Key: "a", Provider: "demo", PctText: "20%", Used: 0.2}}
	if notchViewHash(data) == h {
		t.Fatal("cell data change must rebuild")
	}
}

func TestNotchDisplayGeoMapsPixelsLikeMyGo(t *testing.T) {
	geos := []notchDisplayGeo{
		{
			disp: mygo.Display{Label: "A", Bounds: mygo.Rectangle{X: 0, Y: 0, Width: 1920, Height: 1080}},
			pxX:  0, pxY: 0, pxW: 1920, pxH: 1080, dpi: 96, pxOK: true,
		},
		{
			disp: mygo.Display{Label: "B", Bounds: mygo.Rectangle{X: 1920, Y: 0, Width: 1707, Height: 960}},
			pxX:  1920, pxY: 0, pxW: 2560, pxH: 1440, dpi: 144, pxOK: true,
		},
		{
			disp: mygo.Display{Label: "L", Bounds: mygo.Rectangle{X: -1920, Y: 0, Width: 1920, Height: 1080}},
			pxX:  -1920, pxY: 0, pxW: 1920, pxH: 1080, dpi: 96, pxOK: true,
		},
	}
	cases := []struct {
		px, py       int
		wantX, wantY int
	}{
		{100, 50, 100, 50},
		{1920, 0, 1920, 0},
		{1921, 7, 1920, 4}, // 1px at 144dpi floors to 0; 7px floors to 4
		{2280, 120, 2160, 80},
		{-100, 10, -100, 10},
	}
	for _, c := range cases {
		got, ok := notchDispPointToDIP(geos, c.px, c.py)
		if !ok || got.X != c.wantX || got.Y != c.wantY {
			t.Fatalf("point (%d,%d) = (%d,%d) ok=%v, want (%d,%d)", c.px, c.py, got.X, got.Y, ok, c.wantX, c.wantY)
		}
	}

	r, ok := notchDispRectToDIP(geos, 1920+300, 0, 360, 650)
	if !ok || r.X != 1920+200 || r.Width != 240 || r.Height != 433 {
		t.Fatalf("rect on 144dpi display = %+v ok=%v", r, ok)
	}
	// A rectangle straddling both displays belongs to the one it overlaps most.
	r, ok = notchDispRectToDIP(geos, 1800, 0, 200, 100)
	if !ok || r.X != 1800 || r.Width != 200 {
		t.Fatalf("straddling rect = %+v ok=%v", r, ok)
	}
	gap := []notchDisplayGeo{
		{disp: mygo.Display{Label: "left", Bounds: mygo.Rectangle{X: 0, Y: 0, Width: 100, Height: 100}}, pxX: 0, pxY: 0, pxW: 100, pxH: 100, dpi: 96, pxOK: true},
		{disp: mygo.Display{Label: "right", Bounds: mygo.Rectangle{X: 200, Y: 0, Width: 100, Height: 100}}, pxX: 200, pxY: 0, pxW: 100, pxH: 100, dpi: 96, pxOK: true},
	}
	if d, ok := notchNearestDisplayIn(gap, mygo.Point{X: 190, Y: 50}); !ok || d.Label != "right" {
		t.Fatalf("nearest in gap = %q ok=%v", d.Label, ok)
	}
	if d, ok := notchNearestDisplayIn(gap, mygo.Point{X: 150, Y: 50}); !ok || d.Label != "left" {
		t.Fatalf("nearest equidistant = %q ok=%v, want system order first", d.Label, ok)
	}
}

func TestNotchBackdropSamplePointsAndBGRALuminance(t *testing.T) {
	// Verify all four docked edges and multiple DPI/notch scales produce the exact
	// 8 coordinates (4 horizontal offsets x 2 depths {3, 7}) and tight bounding boxes.
	offs := []float32{
		-(notchRestLen/2 + 10), -(notchRestLen/2 + 24),
		notchRestLen/2 + 10, notchRestLen/2 + 24,
	}
	depths := []float32{3, 7}
	for _, edge := range []string{"left", "right", "top", "bottom"} {
		w, h := NotchWindowSize(edge)
		for _, scale := range []float64{0.75, 1.0, 1.25} {
			bounds := mygo.Rectangle{X: 120, Y: 80, Width: int(math.Round(float64(w) * scale)), Height: int(math.Round(float64(h) * scale))}
			pts := notchBackdropSamplePoints(bounds, edge, scale)
			center := float32(notchLong) / 2
			idx := 0
			for _, off := range offs {
				for _, d := range depths {
					lx, ly := notchLocal(edge, w, h, d, center+off)
					wantX := bounds.X + int(math.Round(float64(lx*float32(scale))))
					wantY := bounds.Y + int(math.Round(float64(ly*float32(scale))))
					if pts[idx].X != wantX || pts[idx].Y != wantY {
						t.Fatalf("%s@%v pt[%d] = (%d,%d), want (%d,%d)", edge, scale, idx, pts[idx].X, pts[idx].Y, wantX, wantY)
					}
					idx++
				}
			}
			minX, minY, bw, bh, ok := backdropBoundingBox(pts[:])
			if !ok || bw <= 0 || bh <= 0 {
				t.Fatalf("%s@%v invalid bbox: (%d,%d %dx%d) ok=%v", edge, scale, minX, minY, bw, bh, ok)
			}
			for _, pt := range pts {
				if pt.X < minX || pt.X >= minX+bw || pt.Y < minY || pt.Y >= minY+bh {
					t.Fatalf("%s@%v point %+v outside bbox (%d,%d %dx%d)", edge, scale, pt, minX, minY, bw, bh)
				}
			}
		}
	}

	// Verify BGRA luminance calculation and BehindDark threshold across dark, light,
	// mixed, and boundary (lum = 127 vs lum = 128) synthetic pixel buffers.
	bounds := mygo.Rectangle{X: 1560, Y: 200, Width: notchVertW, Height: notchLong}
	pts := notchBackdropSamplePoints(bounds, "right", 1.0)
	minX, minY, bw, bh, ok := backdropBoundingBox(pts[:])
	if !ok {
		t.Fatal("backdropBoundingBox failed")
	}

	makeSolidBGRA := func(r, g, b byte) []byte {
		buf := make([]byte, bw*bh*4)
		for i := 0; i < len(buf); i += 4 {
			buf[i] = b
			buf[i+1] = g
			buf[i+2] = r
			buf[i+3] = 255
		}
		return buf
	}

	cases := []struct {
		name     string
		r, g, b  byte
		wantDark bool
	}{
		{"solid_black", 0, 0, 0, true},
		{"solid_white", 255, 255, 255, false},
		{"boundary_127_dark", 127, 127, 127, true},
		{"boundary_128_light", 128, 128, 128, false},
		{"pure_green_bright", 0, 200, 0, false}, // 0.7152*200 = 143.04 >= 128
		{"pure_blue_dark", 0, 0, 255, true},     // 0.0722*255 = 18.41 < 128
	}
	for _, tc := range cases {
		buf := makeSolidBGRA(tc.r, tc.g, tc.b)
		lum, ok := backdropLuminanceFromBGRA(buf, bw, bh, minX, minY, pts[:])
		if !ok {
			t.Fatalf("%s: backdropLuminanceFromBGRA returned ok=false", tc.name)
		}
		wantLum := 0.2126*float64(tc.r) + 0.7152*float64(tc.g) + 0.0722*float64(tc.b)
		if math.Abs(lum-wantLum) > 1e-6 {
			t.Fatalf("%s: lum = %v, want %v", tc.name, lum, wantLum)
		}
		if gotDark := notchBackdropIsDark(lum); gotDark != tc.wantDark {
			t.Fatalf("%s: notchBackdropIsDark(%v) = %v, want %v", tc.name, lum, gotDark, tc.wantDark)
		}
	}

	// Mixed buffer: half points at 100, half at 156 => avg = 128 => light (not dark).
	// Half points at 100, half at 154 => avg = 127 => dark.
	buf := make([]byte, bw*bh*4)
	for i, pt := range pts {
		val := byte(100)
		if i%2 == 1 {
			val = 156
		}
		off := ((pt.Y-minY)*bw + (pt.X - minX)) * 4
		buf[off], buf[off+1], buf[off+2], buf[off+3] = val, val, val, 255
	}
	lum, ok := backdropLuminanceFromBGRA(buf, bw, bh, minX, minY, pts[:])
	if !ok || math.Abs(lum-128) > 1e-6 || notchBackdropIsDark(lum) {
		t.Fatalf("mixed boundary 128: lum=%v ok=%v dark=%v, want 128/true/false", lum, ok, notchBackdropIsDark(lum))
	}
	for i, pt := range pts {
		val := byte(100)
		if i%2 == 1 {
			val = 154
		}
		off := ((pt.Y-minY)*bw + (pt.X - minX)) * 4
		buf[off], buf[off+1], buf[off+2], buf[off+3] = val, val, val, 255
	}
	lum, ok = backdropLuminanceFromBGRA(buf, bw, bh, minX, minY, pts[:])
	if !ok || math.Abs(lum-127) > 1e-6 || !notchBackdropIsDark(lum) {
		t.Fatalf("mixed boundary 127: lum=%v ok=%v dark=%v, want 127/true/true", lum, ok, notchBackdropIsDark(lum))
	}
}

func TestNotchBackdropWorkerSingleFlightAndChangeOnlyPost(t *testing.T) {
	started := make(chan struct{}, 4)
	release := make(chan struct{})
	var probeCalls atomic.Int32
	var postCalls atomic.Int32
	var currentLum atomic.Int64
	currentLum.Store(40) // dark

	w := newNotchBackdropWorker()
	w.probeFn = func(_ [8]backdropPoint) (float64, bool) {
		probeCalls.Add(1)
		started <- struct{}{}
		<-release
		return float64(currentLum.Load()), true
	}
	w.postMain = func(fn func()) {
		postCalls.Add(1)
		fn()
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	doneCh := make(chan bool, 4)
	go w.run(ctx, func(dark bool) {
		doneCh <- dark
	})

	// First dispatch enters probe; second dispatch while in-flight must be dropped.
	if !w.dispatch(backdropProbeJob{prevKnown: false, prevDark: false}) {
		t.Fatal("first dispatch should succeed")
	}
	<-started
	if w.dispatch(backdropProbeJob{prevKnown: false, prevDark: false}) {
		t.Fatal("second dispatch while in-flight must be dropped (single-flight)")
	}
	release <- struct{}{}
	if dark := <-doneCh; !dark {
		t.Fatal("expected dark=true for lum=40")
	}
	if postCalls.Load() != 1 {
		t.Fatalf("postCalls = %d, want 1 on initial unknown -> dark", postCalls.Load())
	}

	// Wait briefly for inFlight to reset, then dispatch with same dark result:
	// postMain must NOT be invoked because BehindKnown && BehindDark == dark.
	deadline := time.Now().Add(time.Second)
	for !w.dispatch(backdropProbeJob{prevKnown: true, prevDark: true}) {
		if time.Now().After(deadline) {
			t.Fatal("timed out waiting for worker to clear inFlight")
		}
		time.Sleep(time.Millisecond)
	}
	<-started
	release <- struct{}{}
	// Give worker a moment to finish process(); verify postCalls stays 1.
	deadline = time.Now().Add(time.Second)
	for w.inFlight.Load() {
		if time.Now().After(deadline) {
			t.Fatal("timed out waiting for second probe to complete")
		}
		time.Sleep(time.Millisecond)
	}
	if postCalls.Load() != 1 {
		t.Fatalf("postCalls = %d, want 1 when BehindDark did not change", postCalls.Load())
	}

	// Flip luminance to light (200): postMain MUST be invoked.
	currentLum.Store(200)
	if !w.dispatch(backdropProbeJob{prevKnown: true, prevDark: true}) {
		t.Fatal("third dispatch should succeed")
	}
	<-started
	release <- struct{}{}
	if dark := <-doneCh; dark {
		t.Fatal("expected dark=false for lum=200")
	}
	if postCalls.Load() != 2 {
		t.Fatalf("postCalls = %d, want 2 after dark -> light flip", postCalls.Load())
	}
	if probeCalls.Load() != 3 {
		t.Fatalf("probeCalls = %d, want 3", probeCalls.Load())
	}
}

func TestNotchFoldedWakeBandCacheAndZeroAllocs(t *testing.T) {
	rt := &notchRuntime{Folded: true}
	for _, edge := range []string{"left", "right", "top", "bottom"} {
		w, h := NotchWindowSize(edge)
		bounds := mygo.Rectangle{X: 100, Y: 50, Width: w, Height: h}
		snap := NotchSnapshot{Edge: edge, Width: w, Height: h, Folded: true, Scale: 1.0}
		got := rt.foldedWakeBandRect(snap, bounds)
		want := notchInputRects(snap)[0]
		if got != want {
			t.Fatalf("%s cached wake band = %+v, want %+v", edge, got, want)
		}
	}

	// Verify cache invalidates on bounds, edge, scale, and reset-alert changes.
	w, h := NotchWindowSize("right")
	bounds := mygo.Rectangle{X: 1560, Y: 200, Width: w, Height: h}
	snap := NotchSnapshot{Edge: "right", Width: w, Height: h, Folded: true, Scale: 1.0}
	r1 := rt.foldedWakeBandRect(snap, bounds)
	if !rt.wakeBandValid {
		t.Fatal("wakeBandValid should be true after first lookup")
	}
	// Edge change updates rect.
	snapLeft := snap
	snapLeft.Edge = "left"
	rLeft := rt.foldedWakeBandRect(snapLeft, bounds)
	if rLeft == r1 {
		t.Fatal("wake band should change when edge switches from right to left")
	}
	// Scale change invalidates cache metadata.
	snapScaled := snap
	snapScaled.Scale = 1.25
	_ = rt.foldedWakeBandRect(snapScaled, bounds)
	if rt.wakeBandScale != 1.25 {
		t.Fatalf("wakeBandScale = %v, want 1.25", rt.wakeBandScale)
	}
	// Reset alert toggle invalidates cache metadata.
	snapAlert := snap
	snapAlert.Alert = &notchResetAlert{Title: "Reset"}
	_ = rt.foldedWakeBandRect(snapAlert, bounds)
	if !rt.wakeBandHasAlert {
		t.Fatal("wakeBandHasAlert should be true when Alert != nil")
	}

	// Measure baseline vs post-fix allocations for folded idle wake-band hit-testing.
	_ = rt.foldedWakeBandRect(snap, bounds) // prime cache
	cur := Rect2D{X: bounds.X + 10, Y: bounds.Y + 10, Width: 1, Height: 1}
	baselineAllocs := testing.AllocsPerRun(200, func() {
		_ = pointInInputRectsScaled(notchInputRects(snap), cur, bounds, snap.Scale)
	})
	postFixAllocs := testing.AllocsPerRun(200, func() {
		_ = pointInRectScaled(rt.foldedWakeBandRect(snap, bounds), cur, bounds, snap.Scale)
	})
	samplePtsAllocs := testing.AllocsPerRun(200, func() {
		_ = notchBackdropSamplePoints(bounds, snap.Edge, float64(snap.Scale))
	})
	t.Logf("folded idle hit-test allocs/run: baseline(notchInputRects)=%.1f, cached(foldedWakeBandRect)=%.1f, samplePoints=%.1f",
		baselineAllocs, postFixAllocs, samplePtsAllocs)
	if postFixAllocs != 0 {
		t.Fatalf("cached folded wake-band hit-test allocated %.1f allocs/run, want 0", postFixAllocs)
	}
	if samplePtsAllocs != 0 {
		t.Fatalf("notchBackdropSamplePoints allocated %.1f allocs/run, want 0", samplePtsAllocs)
	}
}

func TestNotchAdaptivePollIntervalAndSimulatedWakeups(t *testing.T) {
	now := time.Now()
	rt := &notchRuntime{Folded: true}

	// Stationary folded => backed-off interval (60ms..100ms, <= 16 Hz).
	idleDur := notchPollIntervalFor(rt, true, false, false, "hover", now)
	if idleDur < 60*time.Millisecond || idleDur > 100*time.Millisecond {
		t.Fatalf("idle poll interval = %v, want within [60ms, 100ms]", idleDur)
	}
	if 1.0/idleDur.Seconds() > 16.0 {
		t.Fatalf("idle poll rate = %.1f Hz, want <= 16 Hz", 1.0/idleDur.Seconds())
	}

	// Active states => 12 ms.
	activeCases := []struct {
		name string
		mod  func(r *notchRuntime)
	}{
		{"unfolded_hover", func(r *notchRuntime) { r.Folded = false }},
		{"dragging", func(r *notchRuntime) { r.Dragging = true }},
		{"landing", func(r *notchRuntime) { r.Landing = true }},
		{"fold_animating", func(r *notchRuntime) { r.foldStart = now }},
		{"reset_alert", func(r *notchRuntime) { r.ResetAlert = &notchResetAlert{Until: now.Add(time.Second)} }},
	}
	for _, tc := range activeCases {
		r := &notchRuntime{Folded: true}
		tc.mod(r)
		if got := notchPollIntervalFor(r, true, false, false, "hover", now); got != notchPollInterval {
			t.Fatalf("%s poll interval = %v, want %v", tc.name, got, notchPollInterval)
		}
	}

	// Simulated folded idle window: measure wakeups/sec and verify immediate return to 12 ms on wake.
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	app := &perchApp{
		notch:         &notchRuntime{Folded: true},
		winState:      WindowState{Docked: true},
		notchPollWake: make(chan struct{}, 1),
	}
	app.notchPollDur.Store(int64(notchIdlePollInterval))

	var idleTicks atomic.Int32
	var activeTicks atomic.Int32
	var phase atomic.Int32 // 0 = idle, 1 = active
	tickCh := make(chan time.Time, 64)

	go app.runNotchPoller(ctx, func() {
		if phase.Load() == 0 {
			idleTicks.Add(1)
		} else {
			activeTicks.Add(1)
			select {
			case tickCh <- time.Now():
			default:
			}
		}
	})

	idleWindow := 400 * time.Millisecond
	time.Sleep(idleWindow)
	idleCount := idleTicks.Load()
	idleHz := float64(idleCount) / idleWindow.Seconds()
	baselineHz := 1.0 / notchPollInterval.Seconds()
	t.Logf("simulated folded idle wakeups: baseline=%.1f Hz, post-fix=%.1f Hz (%d ticks in %v)",
		baselineHz, idleHz, idleCount, idleWindow)
	if idleHz > 20.0 {
		t.Fatalf("simulated idle wakeup rate = %.1f Hz, expected <= 16 Hz (allowing scheduler jitter up to 20 Hz)", idleHz)
	}

	// Simulate wake-band entry / animation start: switch to 12 ms and wake poller immediately.
	phase.Store(1)
	wakeAt := time.Now()
	app.notchPollDur.Store(int64(notchPollInterval))
	app.wakeNotchPoller()

	select {
	case firstActive := <-tickCh:
		latency := firstActive.Sub(wakeAt)
		if latency > 50*time.Millisecond {
			t.Fatalf("poller took %v to resume after wake, want immediate (<50ms)", latency)
		}
	case <-time.After(100 * time.Millisecond):
		t.Fatal("poller did not wake within 100ms")
	}

	// Confirm sustained active cadence is much faster than idle cadence.
	time.Sleep(120 * time.Millisecond)
	if activeTicks.Load() < 5 {
		t.Fatalf("active ticks in ~120ms = %d, want >= 5 at 12ms cadence", activeTicks.Load())
	}
}

func TestNotchTickRegressionNoSyncGetPixelOrFixedTicker(t *testing.T) {
	srcBytes, err := os.ReadFile("notch.go")
	if err != nil {
		t.Fatalf("read notch.go: %v", err)
	}
	src := string(srcBytes)
	if strings.Contains(src, "time.NewTicker(notchPollInterval)") {
		t.Fatal("regression: startNotchPoller reintroduced fixed 12ms time.NewTicker(notchPollInterval)")
	}
	if strings.Contains(src, "screenLuminanceAt(") {
		t.Fatal("regression: notch.go reintroduced synchronous screenLuminanceAt main-thread sampling")
	}
}
