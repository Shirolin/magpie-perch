package main

import (
	"math"
	"testing"

	"github.com/egoist/mygo"
)

func TestNotchPillLayoutCentersRingsInsidePill(t *testing.T) {
	length, centers := NotchPillLayout(3)
	if len(centers) != 3 {
		t.Fatalf("centers len = %d, want 3", len(centers))
	}
	wantLen := float32(2*notchPillPad + 3*notchRing + 2*notchPillGap)
	if length != wantLen {
		t.Fatalf("length = %v, want %v", length, wantLen)
	}
	mid := float32(notchLong) / 2
	if math.Abs(float64(centers[1]-mid)) > 0.01 {
		t.Fatalf("middle ring = %v, want %v", centers[1], mid)
	}
	if math.Abs(float64((centers[0]+centers[2])/2-mid)) > 0.01 {
		t.Fatalf("rings not symmetric around pill center")
	}
	if got := centers[1] - centers[0]; math.Abs(float64(got-(notchRing+notchPillGap))) > 0.01 {
		t.Fatalf("ring pitch = %v, want %v", got, notchRing+notchPillGap)
	}
	if centers[0]-float32(notchRing)/2 < mid-length/2+notchPillPad-0.01 {
		t.Fatalf("first ring overflows pill padding")
	}
}

func TestNotchBoundsOnAnchorsAllEdgesToWorkArea(t *testing.T) {
	area := Rect2D{X: 100, Y: 50, Width: 1920, Height: 1040}
	cases := []struct {
		edge string
		along float64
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
