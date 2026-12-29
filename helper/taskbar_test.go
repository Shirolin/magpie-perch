//go:build windows

package main

import (
	"math"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
	"unsafe"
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
	if got := hard(0.5, true); got != tokenOK.rgb(true) {
		t.Fatalf("dark ample = %v", got)
	}
	if got := hard(0.8, true); got != tokenWarn.rgb(true) {
		t.Fatalf("dark warn = %v", got)
	}
	if got := hard(1.0, false); got != tokenCrit.rgb(false) {
		t.Fatalf("light critical = %v", got)
	}
	if got := hard(0.5, false); got != tokenOK.rgb(false) {
		t.Fatalf("light ample = %v", got)
	}
	mid := taskbarUsageColor(0.4, true, 0.8, 1.0, true)
	want := [3]uint8{152, 187, 118}
	if math.Abs(float64(int(mid[0])-int(want[0]))) > 1 || math.Abs(float64(int(mid[1])-int(want[1]))) > 1 || math.Abs(float64(int(mid[2])-int(want[2]))) > 1 {
		t.Fatalf("ramp midpoint = %v, want ~%v", mid, want)
	}
	if got := taskbarUsageColor(math.NaN(), true, 0.8, 1.0, true); got != tokenOK.rgb(true) {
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
	if normalizeSurface("NOTCH") != "notch" || normalizeSurface(" taskbar ") != "taskbar" || normalizeSurface("bogus") != "hud" {
		t.Fatalf("normalizeSurface mapping broken")
	}
	if got := EffectiveTaskbarMode(Config{Surface: "hud", TaskbarMode: "left", UpdatedAt: 200}, WindowState{}); got != "off" {
		t.Fatalf("hud surface taskbar mode = %q, want off", got)
	}
	wantTaskbarSide := "left"
	if runtime.GOOS != "windows" {
		wantTaskbarSide = "off"
	}
	if got := EffectiveTaskbarMode(Config{Surface: "taskbar", TaskbarMode: "off", UpdatedAt: 200}, WindowState{}); got != wantTaskbarSide {
		t.Fatalf("taskbar surface default side = %q, want %s", got, wantTaskbarSide)
	}
	wantTaskbar := "taskbar"
	if runtime.GOOS != "windows" {
		wantTaskbar = "notch"
	}
	if got := EffectiveSurface(Config{Surface: "taskbar", UpdatedAt: 200}, WindowState{Docked: true}); got != wantTaskbar {
		t.Fatalf("taskbar surface with remembered notch = %q, want %s", got, wantTaskbar)
	}
	if got := EffectiveSurface(Config{TaskbarMode: "off", UpdatedAt: 200}, WindowState{Docked: true}); got != "notch" {
		t.Fatalf("legacy docked surface = %q, want notch", got)
	}
	if got := EffectiveSurface(Config{Surface: "hud", TaskbarMode: "left", UpdatedAt: 100}, WindowState{SurfaceLocal: "notch", SurfaceOverrideAt: 150}); got != "notch" {
		t.Fatalf("newer local surface = %q, want notch", got)
	}
	if got := EffectiveSurface(Config{Surface: "hud", UpdatedAt: 200}, WindowState{TaskbarModeLocal: "left", TaskbarOverrideAt: 150}); got != "hud" {
		t.Fatalf("stale legacy taskbar override = %q, want hud", got)
	}
	if got := taskbarGlyphLetter("codex"); got != "Cx" {
		t.Fatalf("codex letter = %q", got)
	}
	if got := taskbarGlyphLetter("claude"); got != "C" {
		t.Fatalf("claude letter = %q", got)
	}
}

func TestTaskbarPointerReleasesMatchPressedAccount(t *testing.T) {
	var in tbPointerState
	in.pressed = "claude@home"
	if got := in.releaseLeft("claude@work"); got != "" {
		t.Fatalf("release on another account = %q", got)
	}
	in.pressed = "claude@home"
	if got := in.releaseLeft("claude@home"); got != "claude@home" {
		t.Fatalf("matching release = %q", got)
	}
	if got := in.releaseLeft("claude@home"); got != "" {
		t.Fatalf("second release must not refresh twice, got %q", got)
	}
	in.rightPressed = "claude@home"
	in.rightDown = true
	if in.releaseRight("claude@work") {
		t.Fatalf("right release on another account should not open settings")
	}
	if in.releaseRight("claude@home") {
		t.Fatalf("stale right press must not open settings")
	}
	in.rightPressed = "claude@home"
	in.rightDown = true
	if !in.releaseRight("claude@home") {
		t.Fatalf("matching right release should open settings")
	}
	// A right click on empty strip space (no account either side) counts.
	in.rightPressed = ""
	in.rightDown = true
	if !in.releaseRight("") {
		t.Fatalf("right click on empty space should open settings")
	}
	in.pressed = "claude@home"
	in.rightPressed = "codex@work"
	in.rightDown = true
	in.reset()
	if in.pressed != "" || in.rightPressed != "" || in.rightDown {
		t.Fatalf("reset should clear held pointer state: %+v", in)
	}
}

func TestTaskbarCardWheelScrollClampsToOverflow(t *testing.T) {
	if got := tbCardWheelScroll(0, 0, -120, 1.5); got != 0 {
		t.Fatalf("card without overflow should not scroll, got %d", got)
	}
	if got := tbCardWheelScroll(0, 300, -120, 1.5); got != 72 {
		t.Fatalf("wheel down should scroll by 48 CSS px, got %d", got)
	}
	if got := tbCardWheelScroll(0, 300, 120, 1.5); got != 0 {
		t.Fatalf("wheel up at top should clamp to 0, got %d", got)
	}
	if got := tbCardWheelScroll(280, 300, -120, 1.5); got != 300 {
		t.Fatalf("wheel down at bottom should clamp to max, got %d", got)
	}
	if got := tbCardWheelScroll(200, 300, 120, 1.5); got != 128 {
		t.Fatalf("wheel up should move toward top, got %d", got)
	}
}

func TestTaskbarCardScrollShiftsRenderedContent(t *testing.T) {
	rows := make([]notchCardWindow, 0, 24)
	for i := 0; i < 24; i++ {
		rows = append(rows, notchCardWindow{
			Label:     "Allowance",
			ResetText: "12/25",
			PctText:   "40%",
			UsedText:  "剩余 60% · 已用 40%",
			Pct:       0.4,
			Used:      0.4,
			HasBar:    true,
		})
	}
	cell := notchCell{Key: "tall", Provider: "openrouter", Title: "Tall card", PctText: "40%", Windows: rows}
	snap := taskbarSnapshot{Mode: "left", Scale: 1.5, WeeklyRing: "outside", Watch: 0.2, Crit: 0.1, Cells: []notchCell{cell}}
	rt := &taskbarRuntime{snap: snap, text: newTbTextEngine(), dark: true, dpi: 1, cardIdx: 0, icons: tbIconCache{}}
	defer rt.text.release()
	w, fullH := taskbarCardSize(snap, cell, rt.dpi, rt.text)
	viewH := fullH * 3 / 4
	rt.cardMaxScroll = fullH - viewH
	tail := int(math.Round(notchTailLen * 1.5))
	rt.cardScroll = 0
	top := renderTaskbarCard(rt, w, viewH+tail, false, float64(w)/2)
	rt.cardScroll = 72
	shifted := renderTaskbarCard(rt, w, viewH+tail, false, float64(w)/2)
	diff := 0
	for i := range top.px {
		if top.px[i] != shifted.px[i] {
			diff++
		}
	}
	if diff == 0 {
		t.Fatalf("scrolling should shift the card content (full=%d view=%d)", fullH, viewH)
	}
	// The scrollbar lives in the trailing padding; its thumb moves with scroll.
	barX := int(math.Round(float64(w) - 8.5*1.5))
	barDiff := 0
	for y := 0; y < viewH+tail; y++ {
		i := (y*w + barX) * 4
		if top.px[i] != shifted.px[i] || top.px[i+3] != shifted.px[i+3] {
			barDiff++
		}
	}
	if barDiff == 0 {
		t.Fatalf("scrollbar thumb should move when the card scrolls")
	}
}

func TestTaskbarCardHeaderWrapsLongTitle(t *testing.T) {
	te := newTbTextEngine()
	defer te.release()
	short := notchCell{Title: "Short"}
	long := notchCell{Title: strings.Repeat("Very long account title ", 4)}
	hs := tbCardHeightForWidth(short, 369, 1.5, te)
	hl := tbCardHeightForWidth(long, 369, 1.5, te)
	if hl <= hs {
		t.Fatalf("long title should wrap and grow the card: short=%d long=%d", hs, hl)
	}
	if got := tbCardHeaderHeight("Short", 369-48, 1.5, te); got != tbCardHeaderRowH(1.5) {
		t.Fatalf("single-line header height changed: %v", got)
	}
}

func TestTaskbarTraceBusyStates(t *testing.T) {
	body := []byte(`{"routes":[
		{"provider":"workbuddy","done":false},
		{"provider":"codex","done":true},
		{"provider":"","done":false,"tries":[{"id":"opencode-go","done":false}]},
		{"provider":"cursor"}
	]}`)
	states := parseTraceWorkStates(body)
	if len(states) != 2 || states["workbuddy"] != "busy" || states["opencode-go"] != "busy" {
		t.Fatalf("states = %#v, want workbuddy and opencode-go busy", states)
	}
	if parseTraceWorkStates([]byte(`{"routes":[{"provider":"codex","done":true}]}`)) != nil {
		t.Fatal("completed routes should leave every cell idle")
	}
}

func TestTaskbarActivitySpinAndPulse(t *testing.T) {
	if got := tbActivitySpin(0); got != 0 {
		t.Fatalf("spin at 0 = %v", got)
	}
	if got := tbActivitySpin(0.15); math.Abs(got-1.0/12.0) > 1e-9 {
		t.Fatalf("spin at 0.15 = %v, want 1/12", got)
	}
	if got := tbActivitySpin(1.2 + 0.6); math.Abs(got-0.5) > 1e-9 {
		t.Fatalf("spin at 1.8 = %v, want 0.5", got)
	}
	if got := tbActivityPulse(0); got != 1 {
		t.Fatalf("pulse at 0 = %v, want 1", got)
	}
	if got := tbActivityPulse(1.1 * 0.5); math.Abs(float64(got)-0.25) > 1e-6 {
		t.Fatalf("pulse halfway = %v, want 0.25", got)
	}
	if got := tbActivityPulse(1.1 * 0.25); math.Abs(float64(got)-0.625) > 1e-6 {
		t.Fatalf("pulse quarter = %v, want 0.625", got)
	}
}

func TestTaskbarActivityRingRendersBusyAndWaiting(t *testing.T) {
	oldNow := timeNow
	timeNow = func() time.Time { return time.Unix(0, 0) }
	defer func() { timeNow = oldNow }()
	snap := taskbarSnapshot{
		Scale: 1, WeeklyRing: "off", Watch: 0.8, Crit: 1,
		Cells: []notchCell{{Key: "a", Provider: "workbuddy", PctText: "50%", Pct: 0.5, Used: 0.5, HasReading: true}},
	}
	rt := &taskbarRuntime{snap: snap, dpi: 1, dark: true}
	idle := renderTaskbarStrip(rt, 140, 78)
	rt.workStates = map[string]string{"workbuddy": "busy"}
	busy := renderTaskbarStrip(rt, 140, 78)
	rt.workStates = map[string]string{"workbuddy": "waiting"}
	waiting := renderTaskbarStrip(rt, 140, 78)
	diff := func(a, b *tbCanvas) int {
		n := 0
		for i := range a.px {
			if a.px[i] != b.px[i] {
				n++
			}
		}
		return n
	}
	if diff(idle, busy) == 0 {
		t.Fatal("busy state did not draw an activity arc")
	}
	if diff(idle, waiting) == 0 {
		t.Fatal("waiting state did not draw an activity ring")
	}
	if diff(busy, waiting) == 0 {
		t.Fatal("busy and waiting should differ in shape and colour")
	}
}

func TestTaskbarCursorComposerWaitingAndBusy(t *testing.T) {
	waiting := tbParseCursorHeaders([]string{
		`{"composerId":"a","unfinishedRunAt":1797770000000}`,
		`{"composerId":"b","hasBlockingPendingActions":true}`,
	})
	if waiting["cursor"] != "waiting" {
		t.Fatalf("blocked composer should win: %#v", waiting)
	}
	busy := tbParseCursorHeaders([]string{
		`{"composerId":"a","unfinishedRunAt":1797770000000}`,
		`{"composerId":"b"}`,
		`{"hasBlockingPendingActions":true}`,
	})
	if busy["cursor"] != "busy" {
		t.Fatalf("unfinished run should be busy: %#v", busy)
	}
	if tbParseCursorHeaders([]string{`{"composerId":"idle"}`}) != nil {
		t.Fatal("idle composers should stay idle")
	}
}

func TestTaskbarCodexTurnFreshnessAndWaiting(t *testing.T) {
	now := int64(1_797_770_000_000)
	if got := tbParseCodexTurnState(strconv.FormatInt((now-30_000)/1000, 10), "", "", now); got != "busy" {
		t.Fatalf("fresh turn = %q, want busy", got)
	}
	if got := tbParseCodexTurnState(strconv.FormatInt((now-60_000)/1000, 10), strconv.FormatInt(now-5*60_000, 10), "agentMessage", now); got != "busy" {
		t.Fatalf("recently active turn = %q, want busy", got)
	}
	if got := tbParseCodexTurnState(strconv.FormatInt((now-11*60_000)/1000, 10), strconv.FormatInt(now-11*60_000, 10), "agentMessage", now); got != "" {
		t.Fatalf("stale turn = %q, want idle", got)
	}
	if got := tbParseCodexTurnState(strconv.FormatInt((now-60_000)/1000, 10), strconv.FormatInt(now-1_000, 10), "commandExecutionApproval", now); got != "waiting" {
		t.Fatalf("approval item = %q, want waiting", got)
	}
	if got := tbParseCodexTurnState(strconv.FormatInt((now-60_000)/1000, 10), strconv.FormatInt(now-1_000, 10), "permission_request", now); got != "waiting" {
		t.Fatalf("permission item = %q, want waiting", got)
	}
}

func TestTaskbarMergeWorkStatesWaitingWins(t *testing.T) {
	got := mergeWorkStates(map[string]string{"Cursor": "waiting"}, map[string]string{"cursor": "busy", "workbuddy": "busy"})
	if got["cursor"] != "waiting" || got["workbuddy"] != "busy" {
		t.Fatalf("merged = %#v", got)
	}
	if mergeWorkStates(nil, nil) != nil {
		t.Fatal("empty states should be nil")
	}
}

func TestTaskbarSQLiteLocalStores(t *testing.T) {
	dir := t.TempDir()
	cursorPath := dir + `\state.vscdb`
	db, err := tbSQLiteOpen(cursorPath, false)
	if err != nil {
		t.Skipf("winsqlite3 unavailable: %v", err)
	}
	if err := db.exec(`CREATE TABLE composerHeaders (value TEXT, isArchived INTEGER, recency INTEGER)`); err != nil {
		db.close()
		t.Fatal(err)
	}
	if err := db.exec(`INSERT INTO composerHeaders VALUES ('{"composerId":"c1","hasPendingPlan":true}', 0, 2), ('{"composerId":"c2","unfinishedRunAt":123}', 0, 1)`); err != nil {
		db.close()
		t.Fatal(err)
	}
	db.close()
	states, err := tbCursorWorkStates(cursorPath)
	if err != nil || states["cursor"] != "waiting" {
		t.Fatalf("cursor states = %#v err=%v, want waiting", states, err)
	}

	codexPath := dir + `\thread_history_1.sqlite`
	db, err = tbSQLiteOpen(codexPath, false)
	if err != nil {
		t.Fatal(err)
	}
	if err := db.exec(`CREATE TABLE thread_turns (thread_id TEXT, turn_id TEXT, started_at INTEGER, status TEXT)`); err != nil {
		db.close()
		t.Fatal(err)
	}
	if err := db.exec(`CREATE TABLE thread_items (thread_id TEXT, turn_id TEXT, created_at_ms INTEGER, item_type TEXT)`); err != nil {
		db.close()
		t.Fatal(err)
	}
	now := time.UnixMilli(1_797_770_000_000)
	started := now.Add(-30 * time.Second).Unix()
	if err := db.exec(`INSERT INTO thread_turns VALUES ('t1', 'u-live', ` + strconv.FormatInt(started, 10) + `, 'inProgress')`); err != nil {
		db.close()
		t.Fatal(err)
	}
	if err := db.exec(`INSERT INTO thread_items VALUES ('t1', 'u-live', ` + strconv.FormatInt(now.Add(-time.Second).UnixMilli(), 10) + `, 'requestUserInput')`); err != nil {
		db.close()
		t.Fatal(err)
	}
	// A newer item on another turn of the same thread must not hide the live turn.
	if err := db.exec(`INSERT INTO thread_items VALUES ('t1', 'u-old', ` + strconv.FormatInt(now.UnixMilli(), 10) + `, 'agentMessage')`); err != nil {
		db.close()
		t.Fatal(err)
	}
	db.close()
	states, err = tbCodexWorkStates(codexPath, now)
	if err != nil || states["codex"] != "waiting" {
		t.Fatalf("codex states = %#v err=%v, want waiting", states, err)
	}
}

func tbMaxChannelDelta(a, b *tbCanvas) int {
	maxd := 0
	for i := range a.px {
		d := int(a.px[i]) - int(b.px[i])
		if d < 0 {
			d = -d
		}
		if d > maxd {
			maxd = d
		}
	}
	return maxd
}

func tbSlowFillRoundRect(c *tbCanvas, x, y, w, h, radius float64, col tbColor, alpha float32) {
	x0 := int(math.Floor(x - 1))
	x1 := int(math.Ceil(x + w + 1))
	y0 := int(math.Floor(y - 1))
	y1 := int(math.Ceil(y + h + 1))
	if x0 < 0 {
		x0 = 0
	}
	if y0 < 0 {
		y0 = 0
	}
	if x1 >= c.w {
		x1 = c.w - 1
	}
	if y1 >= c.h {
		y1 = c.h - 1
	}
	for py := y0; py <= y1; py++ {
		fy := float64(py) + 0.5
		for px := x0; px <= x1; px++ {
			fx := float64(px) + 0.5
			sdf := tbRoundRectSDF(fx, fy, x, y, w, h, radius)
			if cov := tbClampF01(float32(0.5 - sdf)); cov > 0 {
				c.blend(px, py, col, cov, alpha)
			}
		}
	}
}

func tbSlowStrokeRoundRect(c *tbCanvas, x, y, w, h, radius, width float64, col tbColor, alpha float32) {
	x0 := int(math.Floor(x - width - 1))
	x1 := int(math.Ceil(x + w + width + 1))
	y0 := int(math.Floor(y - width - 1))
	y1 := int(math.Ceil(y + h + width + 1))
	if x0 < 0 {
		x0 = 0
	}
	if y0 < 0 {
		y0 = 0
	}
	if x1 >= c.w {
		x1 = c.w - 1
	}
	if y1 >= c.h {
		y1 = c.h - 1
	}
	for py := y0; py <= y1; py++ {
		fy := float64(py) + 0.5
		for px := x0; px <= x1; px++ {
			fx := float64(px) + 0.5
			sdf := tbRoundRectSDF(fx, fy, x, y, w, h, radius)
			if cov := tbClampF01(float32(width/2 - math.Abs(sdf) + 0.5)); cov > 0 {
				c.blend(px, py, col, cov, alpha)
			}
		}
	}
}

func tbSlowFillPolygon(c *tbCanvas, poly [][2]float64, col tbColor, alpha float32) {
	minX, maxX := poly[0][0], poly[0][0]
	minY, maxY := poly[0][1], poly[0][1]
	for _, p := range poly[1:] {
		if p[0] < minX {
			minX = p[0]
		}
		if p[0] > maxX {
			maxX = p[0]
		}
		if p[1] < minY {
			minY = p[1]
		}
		if p[1] > maxY {
			maxY = p[1]
		}
	}
	x0 := int(math.Floor(minX))
	x1 := int(math.Ceil(maxX))
	y0 := int(math.Floor(minY))
	y1 := int(math.Ceil(maxY))
	if x0 < 0 {
		x0 = 0
	}
	if y0 < 0 {
		y0 = 0
	}
	if x1 >= c.w {
		x1 = c.w - 1
	}
	if y1 >= c.h {
		y1 = c.h - 1
	}
	const n = 3
	for y := y0; y <= y1; y++ {
		for x := x0; x <= x1; x++ {
			hits := 0
			for sy := 0; sy < n; sy++ {
				py := float64(y) + (float64(sy)+0.5)/n
				for sx := 0; sx < n; sx++ {
					px := float64(x) + (float64(sx)+0.5)/n
					if tbPointInPolygon(px, py, poly) {
						hits++
					}
				}
			}
			if hits > 0 {
				c.blend(x, y, col, float32(hits)/float32(n*n), alpha)
			}
		}
	}
}

func TestTaskbarRasterMatchesSlowReference(t *testing.T) {
	col := tbColor{40, 180, 90}
	fast := newTbCanvas(120, 90)
	slow := newTbCanvas(120, 90)
	fast.fillRoundRect(8.5, 6.25, 70, 40, 9, col, 0.85)
	tbSlowFillRoundRect(slow, 8.5, 6.25, 70, 40, 9, col, 0.85)
	if d := tbMaxChannelDelta(fast, slow); d > 1 {
		t.Fatalf("fillRoundRect delta %d", d)
	}

	fast = newTbCanvas(120, 90)
	slow = newTbCanvas(120, 90)
	fast.strokeRoundRect(10, 8, 80, 50, 10, 2.25, col, 1)
	tbSlowStrokeRoundRect(slow, 10, 8, 80, 50, 10, 2.25, col, 1)
	if d := tbMaxChannelDelta(fast, slow); d > 1 {
		t.Fatalf("strokeRoundRect delta %d", d)
	}

	fast = newTbCanvas(90, 90)
	slow = newTbCanvas(90, 90)
	spans := tbDashedSpans(28, 1, 1)
	fast.strokeArcs(45, 45, 28, 1.2, spans, false, col, 0.85)
	// Slow arc path: same coverage math as the previous renderer, blended with
	// the current integer canvas so the comparison isolates geometry.
	cx, cy, radius, halfW := 45.0, 45.0, 28.0, 1.2
	outer := radius + halfW + 1
	x0 := int(math.Floor(cx - outer))
	x1 := int(math.Ceil(cx + outer))
	y0 := int(math.Floor(cy - outer))
	y1 := int(math.Ceil(cy + outer))
	for y := y0; y <= y1; y++ {
		dy := float64(y) + 0.5 - cy
		for x := x0; x <= x1; x++ {
			dx := float64(x) + 0.5 - cx
			d := math.Hypot(dx, dy)
			radial := float32(halfW + 0.5 - math.Abs(d-radius))
			if radial <= 0 {
				continue
			}
			if radial > 1 {
				radial = 1
			}
			ang := math.Atan2(dx, -dy) / (2 * math.Pi)
			if ang < 0 {
				ang += 1
			}
			cov := float32(0)
			for _, a := range spans {
				if a.Sweep <= 0 {
					continue
				}
				off := math.Mod(ang-a.Start+1, 1)
				if off > a.Sweep {
					continue
				}
				dpx := math.Min(off, a.Sweep-off) * 2 * math.Pi * radius
				ac := tbClampF01(float32(dpx + 0.5))
				if v := radial * ac; v > cov {
					cov = v
				}
			}
			if cov > 0 {
				slow.blend(x, y, col, cov, 0.85)
			}
		}
	}
	if d := tbMaxChannelDelta(fast, slow); d > 1 {
		t.Fatalf("dashed strokeArcs delta %d", d)
	}

	fast = newTbCanvas(80, 70)
	slow = newTbCanvas(80, 70)
	poly := tbTailPolygon(40, 48, 1, 1)
	fast.fillPolygon(poly, col, 1)
	tbSlowFillPolygon(slow, poly, col, 1)
	if d := tbMaxChannelDelta(fast, slow); d > 1 {
		t.Fatalf("fillPolygon delta %d", d)
	}
}

func TestTaskbarWatchReassertSkipsFullLayout(t *testing.T) {
	oldRunOnMain := tbRunOnMain
	oldIsWindow := tbIsWindowFn
	oldSetWindowPos := tbSetWindowPosFn
	oldSystemDark := tbSystemDarkFn
	defer func() {
		tbRunOnMain = oldRunOnMain
		tbIsWindowFn = oldIsWindow
		tbSetWindowPosFn = oldSetWindowPos
		tbSystemDarkFn = oldSystemDark
	}()

	tbRunOnMain = func(fn func()) { fn() }
	tbIsWindowFn = func(hwnd uintptr) bool { return hwnd == 0x101 || hwnd == 0x202 }

	var darkCalls int
	tbSystemDarkFn = func() bool {
		darkCalls++
		return true
	}

	type swpCall struct {
		hwnd, insertAfter uintptr
		x, y, cx, cy      int32
		flags             uintptr
	}
	var swpCalls []swpCall
	tbSetWindowPosFn = func(hwnd, insertAfter uintptr, x, y, cx, cy int32, flags uintptr) {
		swpCalls = append(swpCalls, swpCall{hwnd, insertAfter, x, y, cx, cy, flags})
	}

	var applyCalls, renderCalls, cardCalls int
	rt := &taskbarRuntime{
		visible:     true,
		stripHwnd:   0x101,
		stripParent: 0x999,
		cardHwnd:    0x202,
		cardVisible: true,
		glideEpoch:  7,
		testApplyLayout: func(tbLayoutMsg) {
			applyCalls++
		},
		testRenderStrip: func() {
			renderCalls++
		},
		testShowCard: func() {
			cardCalls++
		},
	}

	msg := tbLayoutMsg{
		enabled: true,
		parent:  0x999,
		width:   320,
		height:  48,
		dpi:     1.5,
	}
	var lastMsg tbLayoutMsg
	var hasLastMsg bool
	var sentAt time.Time
	t0 := time.Date(2026, 12, 28, 12, 0, 0, 0, time.UTC)

	// Initial message dispatches full layout.
	if got := rt.dispatchWatchMsg(msg, &lastMsg, &hasLastMsg, &sentAt, t0); got != tbWatchActionLayout {
		t.Fatalf("initial action = %v, want layout", got)
	}
	if applyCalls != 1 || len(swpCalls) != 0 {
		t.Fatalf("after initial layout: applyCalls=%d swpCalls=%d", applyCalls, len(swpCalls))
	}

	// Unchanged message before 1.0s dispatches nothing.
	if got := rt.dispatchWatchMsg(msg, &lastMsg, &hasLastMsg, &sentAt, t0.Add(500*time.Millisecond)); got != tbWatchActionNone {
		t.Fatalf("sub-second action = %v, want none", got)
	}
	if applyCalls != 1 || len(swpCalls) != 0 {
		t.Fatalf("after sub-second tick: applyCalls=%d swpCalls=%d", applyCalls, len(swpCalls))
	}

	// Unchanged message at >= 1.0s dispatches lightweight reassertZOrder only.
	if got := rt.dispatchWatchMsg(msg, &lastMsg, &hasLastMsg, &sentAt, t0.Add(time.Second)); got != tbWatchActionReassert {
		t.Fatalf("1s action = %v, want reassert", got)
	}
	if applyCalls != 1 {
		t.Fatalf("reassert must not call applyLayout: applyCalls=%d", applyCalls)
	}
	if darkCalls != 0 || renderCalls != 0 || cardCalls != 0 {
		t.Fatalf("reassert must skip dark/render/card: dark=%d render=%d card=%d", darkCalls, renderCalls, cardCalls)
	}
	if rt.glideEpoch != 7 {
		t.Fatalf("reassert must not interrupt glide animation: glideEpoch=%d", rt.glideEpoch)
	}
	if len(swpCalls) != 2 {
		t.Fatalf("swpCalls = %d, want 2 (strip + card)", len(swpCalls))
	}
	wantStripFlags := uintptr(tbSWPNoMove | tbSWPNoSize | tbSWPNoActivate | tbSWPShowWindow)
	if swpCalls[0].hwnd != 0x101 || swpCalls[0].insertAfter != tbHWNDTop || swpCalls[0].flags != wantStripFlags {
		t.Fatalf("strip SetWindowPos = %+v, want hwnd=0x101 top flags=0x%x", swpCalls[0], wantStripFlags)
	}
	wantCardFlags := uintptr(tbSWPNoMove | tbSWPNoSize | tbSWPNoActivate)
	if swpCalls[1].hwnd != 0x202 || swpCalls[1].insertAfter != tbHWNDTopmost || swpCalls[1].flags != wantCardFlags {
		t.Fatalf("card SetWindowPos = %+v, want hwnd=0x202 topmost flags=0x%x", swpCalls[1], wantCardFlags)
	}

	// Disabled unchanged message never re-asserts.
	disabled := tbLayoutMsg{enabled: false}
	if got := rt.dispatchWatchMsg(disabled, &lastMsg, &hasLastMsg, &sentAt, t0.Add(2*time.Second)); got != tbWatchActionLayout {
		t.Fatalf("disabled transition action = %v, want layout", got)
	}
	if got := rt.dispatchWatchMsg(disabled, &lastMsg, &hasLastMsg, &sentAt, t0.Add(5*time.Second)); got != tbWatchActionNone {
		t.Fatalf("disabled idle action = %v, want none", got)
	}
}

func TestTaskbarReassertFallsBackToApplyLayout(t *testing.T) {
	oldIsWindow := tbIsWindowFn
	oldSetWindowPos := tbSetWindowPosFn
	defer func() {
		tbIsWindowFn = oldIsWindow
		tbSetWindowPosFn = oldSetWindowPos
	}()

	var swpCalls int
	tbSetWindowPosFn = func(hwnd, insertAfter uintptr, x, y, cx, cy int32, flags uintptr) {
		swpCalls++
	}

	msg := tbLayoutMsg{enabled: true, parent: 0x999, width: 320, height: 48, dpi: 1.5}

	cases := []struct {
		name     string
		setup    func(rt *taskbarRuntime)
		isWin    bool
		wantFall bool
	}{
		{
			name: "stopped returns immediately",
			setup: func(rt *taskbarRuntime) {
				rt.stopped.Store(true)
			},
			isWin:    false,
			wantFall: false,
		},
		{
			name: "not visible delegates to applyLayout",
			setup: func(rt *taskbarRuntime) {
				rt.visible = false
			},
			isWin:    true,
			wantFall: true,
		},
		{
			name: "zero stripHwnd delegates to applyLayout",
			setup: func(rt *taskbarRuntime) {
				rt.stripHwnd = 0
			},
			isWin:    true,
			wantFall: true,
		},
		{
			name: "changed parent delegates to applyLayout",
			setup: func(rt *taskbarRuntime) {
				rt.stripParent = 0x888
			},
			isWin:    true,
			wantFall: true,
		},
		{
			name:     "invalid stripHwnd delegates to applyLayout",
			setup:    func(rt *taskbarRuntime) {},
			isWin:    false,
			wantFall: true,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			swpCalls = 0
			applyCalls := 0
			tbIsWindowFn = func(uintptr) bool { return tc.isWin }
			rt := &taskbarRuntime{
				visible:     true,
				stripHwnd:   0x101,
				stripParent: 0x999,
				testApplyLayout: func(m tbLayoutMsg) {
					applyCalls++
					if m != msg {
						t.Fatalf("fallback msg = %+v, want %+v", m, msg)
					}
				},
			}
			tc.setup(rt)
			rt.reassertZOrder(msg)
			wantApply := 0
			if tc.wantFall {
				wantApply = 1
			}
			if applyCalls != wantApply {
				t.Fatalf("applyCalls = %d, want %d", applyCalls, wantApply)
			}
			if swpCalls != 0 {
				t.Fatalf("swpCalls = %d, want 0", swpCalls)
			}
		})
	}
}

func TestTaskbarSettingChangeRefreshesTheme(t *testing.T) {
	oldSystemDark := tbSystemDarkFn
	defer func() { tbSystemDarkFn = oldSystemDark }()

	darkValue := false
	darkCalls := 0
	tbSystemDarkFn = func() bool {
		darkCalls++
		return darkValue
	}

	var renderCalls, cardCalls int
	const stripHwnd = uintptr(0x501)
	const cardHwnd = uintptr(0x502)
	rt := &taskbarRuntime{
		visible:     true,
		stripHwnd:   stripHwnd,
		cardHwnd:    cardHwnd,
		dark:        false,
		cardVisible: false,
		testRenderStrip: func() {
			renderCalls++
		},
		testShowCard: func() {
			cardCalls++
		},
	}
	tbWindows.Store(stripHwnd, rt)
	tbWindows.Store(cardHwnd, rt)
	defer tbWindows.Delete(stripHwnd)
	defer tbWindows.Delete(cardHwnd)

	// Non-theme setting change is ignored without querying the registry.
	envPtr := tbUTF16("Environment")
	tbWindowProc(cardHwnd, tbWMSettingChange, 0, uintptr(unsafe.Pointer(envPtr)))
	runtime.KeepAlive(envPtr)
	if darkCalls != 0 || renderCalls != 0 || cardCalls != 0 {
		t.Fatalf("Environment change should be ignored: dark=%d render=%d card=%d", darkCalls, renderCalls, cardCalls)
	}

	// Message to stripHwnd is ignored; only top-level cardHwnd handles WM_SETTINGCHANGE.
	colorPtr := tbUTF16("ImmersiveColorSet")
	tbWindowProc(stripHwnd, tbWMSettingChange, 0, uintptr(unsafe.Pointer(colorPtr)))
	if darkCalls != 0 || renderCalls != 0 || cardCalls != 0 {
		t.Fatalf("stripHwnd WM_SETTINGCHANGE should be ignored: dark=%d render=%d card=%d", darkCalls, renderCalls, cardCalls)
	}

	// Same theme does not trigger redraw.
	tbWindowProc(cardHwnd, tbWMSettingChange, 0, uintptr(unsafe.Pointer(colorPtr)))
	if darkCalls != 1 || renderCalls != 0 || cardCalls != 0 {
		t.Fatalf("unchanged theme should not redraw: dark=%d render=%d card=%d", darkCalls, renderCalls, cardCalls)
	}

	// Switching to dark updates rt.dark and redraws strip (card is hidden).
	darkValue = true
	tbWindowProc(cardHwnd, tbWMSettingChange, 0, uintptr(unsafe.Pointer(colorPtr)))
	runtime.KeepAlive(colorPtr)
	if !rt.dark || darkCalls != 2 || renderCalls != 1 || cardCalls != 0 {
		t.Fatalf("dark switch with hidden card: dark=%v calls=%d render=%d card=%d", rt.dark, darkCalls, renderCalls, cardCalls)
	}

	// Switching back to light with lParam == 0 and visible card redraws both strip and card.
	rt.cardVisible = true
	darkValue = false
	tbWindowProc(cardHwnd, tbWMSettingChange, 0, 0)
	if rt.dark || darkCalls != 3 || renderCalls != 2 || cardCalls != 1 {
		t.Fatalf("light switch with visible card: dark=%v calls=%d render=%d card=%d", rt.dark, darkCalls, renderCalls, cardCalls)
	}
}
