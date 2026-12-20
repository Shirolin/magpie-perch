package main

import (
	"math"
	"testing"
)

func TestTaskbarLayoutCentersAndShrinks(t *testing.T) {
	cells := []notchCell{
		{Key: "a", PctText: "85%"},
		{Key: "b", PctText: "52%"},
		{Key: "c", PctText: "--"},
	}
	slots := taskbarLayout(cells, 500, 78, 1.75, 1, "outside")
	if len(slots) != 3 {
		t.Fatalf("slots = %d, want 3", len(slots))
	}
	if slots[0].X != 0 || math.Abs(float64(slots[2].X+slots[2].Width-500)) > 0.01 {
		t.Fatalf("outer edges = %v..%v, want 0..500", slots[0].X, slots[2].X+slots[2].Width)
	}
	for i := 1; i < len(slots); i++ {
		if math.Abs(float64(slots[i].X-(slots[i-1].X+slots[i-1].Width))) > 0.01 {
			t.Fatalf("slot %d does not share boundary with previous", i)
		}
	}
	for _, s := range slots {
		if s.CenterY != 39 {
			t.Fatalf("CenterY = %v, want 39", s.CenterY)
		}
	}
	// Natural unit at 1.75x is 1.0 (BOX*1.75/56); the 78px height leaves room for the 55u track.
	if math.Abs(float64(slots[0].Unit)-1.0) > 0.01 || math.Abs(float64(slots[0].Font)-21.0) > 0.01 {
		t.Fatalf("unit/font = %v/%v, want 1/21", slots[0].Unit, slots[0].Font)
	}

	// Narrow free gap shrinks everything uniformly without dropping accounts.
	narrow := taskbarLayout(cells, 160, 78, 1.75, 1, "outside")
	if len(narrow) != 3 {
		t.Fatalf("narrow slots = %d, want 3", len(narrow))
	}
	if narrow[0].Unit >= slots[0].Unit || narrow[0].Font >= slots[0].Font {
		t.Fatalf("narrow unit/font = %v/%v, expected shrink from %v/%v", narrow[0].Unit, narrow[0].Font, slots[0].Unit, slots[0].Font)
	}
	if narrow[0].X != 0 || narrow[2].X+narrow[2].Width != 160 {
		t.Fatalf("narrow edges = %v..%v, want 0..160", narrow[0].X, narrow[2].X+narrow[2].Width)
	}
	if got := taskbarSlotAt(narrow, 10, 39, 78); got != 0 {
		t.Fatalf("slot at left = %d, want 0", got)
	}
	if got := taskbarSlotAt(narrow, 10, -1, 78); got != -1 {
		t.Fatalf("slot above strip = %d, want -1", got)
	}
}

func TestTaskbarContentWidthAndWeeklyExtent(t *testing.T) {
	plain := []notchCell{{Key: "a", PctText: "100%"}}
	weekly := []notchCell{{Key: "a", PctText: "100%", HasSecond: true}}
	if taskbarExtentFor(weekly, "outside") != taskbarOutsideExtent {
		t.Fatalf("outside weekly extent = %v", taskbarExtentFor(weekly, "outside"))
	}
	if taskbarExtentFor(weekly, "inside") != taskbarTrackExtent {
		t.Fatalf("inside weekly extent = %v", taskbarExtentFor(weekly, "inside"))
	}
	if taskbarExtentFor(plain, "outside") != taskbarTrackExtent {
		t.Fatalf("plain extent = %v", taskbarExtentFor(plain, "outside"))
	}
	w1 := taskbarContentWidth(plain, 78, 1.75, 1, "outside")
	w2 := taskbarContentWidth(plain, 78, 1.75, 1.25, "outside")
	if !(w1 > 0) || !(w2 > w1) {
		t.Fatalf("widths = %v, %v; want w2 > w1 > 0", w1, w2)
	}
	if got := taskbarContentWidth(plain, 78, 1.75, 1, "outside"); got != math.Ceil(w1) {
		t.Fatalf("content width = %v, want ceil %v", got, w1)
	}
	if taskbarContentWidth(nil, 78, 1.75, 1, "outside") != 0 || taskbarContentWidth(plain, 0, 1.75, 1, "outside") != 0 {
		t.Fatalf("empty input should have zero width")
	}
	if got, want := taskbarTextWidth("100%", 12), (3*0.5552+0.8403)*12; math.Abs(got-want) > 1e-9 {
		t.Fatalf("text width = %v, want %v", got, want)
	}
	if taskbarCellText(notchCell{PctText: "  "}) != "--" {
		t.Fatalf("empty cell text should fall back to --")
	}
}

func TestTaskbarUsageColorHardStepAndRamp(t *testing.T) {
	hard := func(used float64, dark bool) [3]uint8 {
		return taskbarUsageColor(used, false, 0.8, 1.0, dark)
	}
	if got := hard(0.5, true); got != [3]uint8{0, 255, 136} {
		t.Fatalf("dark ample = %v", got)
	}
	if got := hard(0.8, true); got != [3]uint8{242, 255, 0} {
		t.Fatalf("dark warn = %v", got)
	}
	if got := hard(1.0, false); got != [3]uint8{255, 63, 0} {
		t.Fatalf("light critical = %v", got)
	}
	if got := hard(0.5, false); got != [3]uint8{0, 163, 86} {
		t.Fatalf("light ample = %v", got)
	}
	mid := taskbarUsageColor(0.4, true, 0.8, 1.0, true)
	if math.Abs(float64(mid[0])-121) > 1 || math.Abs(float64(mid[1])-255) > 1 || math.Abs(float64(mid[2])-68) > 1 {
		t.Fatalf("ramp midpoint = %v, want ~[121 255 68]", mid)
	}
	if got := taskbarUsageColor(math.NaN(), true, 0.8, 1.0, true); got != [3]uint8{0, 255, 136} {
		t.Fatalf("NaN usage = %v, want ample", got)
	}
}

func TestTaskbarFreePositionLeftRightAndDebounce(t *testing.T) {
	bar := taskbarRect{0, 1740, 2736, 1824}
	// Centered taskbar icons + tray leave only the large left gap.
	centered := []taskbarRect{{889, 1740, 1738, 1824}, {1840, 1740, 2736, 1824}}
	if _, ok := taskbarFreePosition(bar, centered, true, 400, 14, 175); ok {
		t.Fatalf("right gap must be rejected when shorter than minimum")
	}
	pos, ok := taskbarFreePosition(bar, centered, false, 400, 14, 175)
	if !ok {
		t.Fatalf("left gap missing")
	}
	if pos.Left != 14 || pos.Right != 414 || pos.Top != 1743 || pos.Bottom != 1821 {
		t.Fatalf("left pos = %+v", pos)
	}
	// Wanted wider than the gap clips to it.
	wide, ok := taskbarFreePosition(bar, centered, false, 2000, 14, 175)
	if !ok || wide.Left != 14 || wide.Right != 875 {
		t.Fatalf("wide left = %+v, ok=%v", wide, ok)
	}

	// Left-aligned taskbar buttons leave a trailing right-side gap.
	leftAligned := []taskbarRect{{0, 1740, 600, 1824}, {2300, 1740, 2736, 1824}}
	right, ok := taskbarFreePosition(bar, leftAligned, true, 500, 14, 175)
	if !ok || right.Right != 2286 || right.Right-right.Left != 500 || right.Left < 1368 {
		t.Fatalf("right pos = %+v, ok=%v", right, ok)
	}

	// Negative multi-monitor origin still resolves relative coordinates.
	negBar := taskbarRect{-1920, 1740, 0, 1824}
	negOcc := []taskbarRect{{-1040, 1740, -500, 1824}}
	neg, ok := taskbarFreePosition(negBar, negOcc, false, 300, 14, 175)
	if !ok || neg.Left != -1906 || neg.Right != -1606 {
		t.Fatalf("negative left = %+v, ok=%v", neg, ok)
	}

	// Previous placement is kept while still free and same width.
	prev, ok := taskbarFreePosition(bar, centered, false, 400, 14, 175)
	if !ok {
		t.Fatalf("prev gap missing")
	}
	kept, ok := taskbarRefreshPosition(bar, centered, true, prev, true, false, 400, 14, 175)
	if !ok || kept != prev {
		t.Fatalf("refresh should keep prev: got %+v ok=%v, want %+v", kept, ok, prev)
	}
	if kept, ok := taskbarRefreshPosition(bar, nil, false, prev, true, false, 400, 14, 175); !ok || kept != prev {
		t.Fatalf("missing UIA reading should preserve prev: %+v ok=%v", kept, ok)
	}
	// An icon occupying the previous spot forces relocation.
	movedOcc := append(append([]taskbarRect{}, centered...), taskbarRect{100, 1740, 150, 1824})
	moved, ok := taskbarRefreshPosition(bar, movedOcc, true, prev, true, false, 400, 14, 175)
	if !ok || moved.Left != 164 || moved.Right != 564 {
		t.Fatalf("occupied prev should shift past the icon gap: prev=%+v moved=%+v", prev, moved)
	}
}

func TestTaskbarFullscreenGateHelpers(t *testing.T) {
	if !taskbarShellSurface("Progman", "") || !taskbarShellSurface("Shell_TrayWnd", "") {
		t.Fatalf("shell classes should be exempt")
	}
	if !taskbarShellSurface("XamlExplorerHostIslandWindow", "explorer.exe") {
		t.Fatalf("explorer XAML islands should be exempt")
	}
	if taskbarShellSurface("Chrome_WidgetWin_1", "chrome.exe") {
		t.Fatalf("browser is not a shell surface")
	}
	monitor := taskbarRect{0, 0, 2736, 1824}
	if taskbarClientCoversMonitor(taskbarRect{0, 0, 2000, 1824}, monitor) {
		t.Fatalf("partial width must not count as covering")
	}
	if !taskbarClientCoversMonitor(taskbarRect{-1, 0, 2737, 1824}, monitor) {
		t.Fatalf("fullscreen client should cover monitor")
	}
}

func TestTaskbarModeNormalizationAndOverride(t *testing.T) {
	if normalizeTaskbarMode("LEFT") != "left" || normalizeTaskbarMode("right") != "right" || normalizeTaskbarMode("") != "off" || normalizeTaskbarMode("bogus") != "off" {
		t.Fatalf("normalizeTaskbarMode mapping broken")
	}
	cfg := Config{TaskbarMode: "left", UpdatedAt: 200}
	if got := EffectiveTaskbarMode(cfg, WindowState{}); got != "left" {
		t.Fatalf("cfg mode = %q, want left", got)
	}
	if got := EffectiveTaskbarMode(cfg, WindowState{TaskbarModeLocal: "right", TaskbarOverrideAt: 250}); got != "right" {
		t.Fatalf("newer local override = %q, want right", got)
	}
	if got := EffectiveTaskbarMode(cfg, WindowState{TaskbarModeLocal: "off", TaskbarOverrideAt: 250}); got != "off" {
		t.Fatalf("newer local off = %q, want off", got)
	}
	if got := EffectiveTaskbarMode(cfg, WindowState{TaskbarModeLocal: "right", TaskbarOverrideAt: 100}); got != "left" {
		t.Fatalf("stale local override = %q, want cfg left", got)
	}
	if got := taskbarGlyphLetter("codex"); got != "Cx" {
		t.Fatalf("codex letter = %q", got)
	}
	if got := taskbarGlyphLetter("claude"); got != "C" {
		t.Fatalf("claude letter = %q", got)
	}
}
