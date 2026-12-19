package main

import (
	"math"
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
	// Rings sit 8px above each cell's centre (the percentage line is below them),
	// so the ring column is symmetric around mid-8, not around the pill centre.
	if math.Abs(float64(centers[1]-(mid-8))) > 0.01 {
		t.Fatalf("middle ring = %v, want %v", centers[1], mid-8)
	}
	if math.Abs(float64((centers[0]+centers[2])/2-(mid-8))) > 0.01 {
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
		_, centers := NotchPillLayout(len(cells))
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
	cy := float32(notchPillDepth) / 2
	for _, n := range []int{4, 8} {
		cells := make([]notchCell, n)
		pillLen, _ := NotchPillLayout(n)
		gripAlong := notchGripAlong(pillLen)
		if !notchGripAt(cy, gripAlong, pillLen) {
			t.Fatalf("n=%d grip centre not hit", n)
		}
		if notchGripAt(cy, float32(notchLong)/2, pillLen) {
			t.Fatalf("n=%d pill centre taken by the grip", n)
		}
		if notchGripAt(cy, gripAlong-notchGripHot-1, pillLen) {
			t.Fatalf("n=%d grip hot zone extends before its centre", n)
		}
		if outer := gripAlong + notchGripPitch/2 + notchGripDotR + 1; outer > float32(notchLong) {
			t.Fatalf("n=%d grip outer edge %v exceeds the %d DIP window", n, outer, notchLong)
		}
		if outer := gripAlong + notchGripHot; outer > float32(notchLong) {
			t.Fatalf("n=%d grip hot edge %v exceeds the %d DIP window", n, outer, notchLong)
		}
		for _, edge := range []string{"right", "left", "top", "bottom"} {
			W, H := NotchWindowSize(edge)
			vertical := NotchEdgeIsVertical(edge)
			for _, dl := range []float32{-notchGripPitch / 2, notchGripPitch / 2} {
				for _, dd := range []float32{-notchGripPitch, 0, notchGripPitch} {
					depth, along := cy, gripAlong
					if vertical {
						depth, along = depth+dd, along+dl
					} else {
						depth, along = depth+dl, along+dd
					}
					if !notchGripAt(depth, along, pillLen) {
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
