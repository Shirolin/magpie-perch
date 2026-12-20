package main

import (
	"math"
	"strings"
	"time"

	"github.com/egoist/mygo"
)

// Taskbar strip geometry and layout mirror codenotch's taskbar_model: each
// account is one compact ring in the notch's 56-unit box, followed by its
// percentage figure. The strip's height is the taskbar minus the 3 px margin
// left on each side by the placement solver.
const (
	taskbarUnits          = 56.0
	taskbarTrackExtent    = 55.0
	taskbarOutsideExtent  = 64.4
	taskbarBox            = 32.0
	taskbarFont           = 12.0
	taskbarTextGap        = 6.0 * taskbarUnits / 44.0
	taskbarCellGap        = 14.0 * taskbarUnits / 44.0
	taskbarFallbackWidth  = 100.0 // DIP when no cell has a figure yet
	taskbarContentPollMs  = 500
	taskbarLayoutPollMs   = 2000
	taskbarUIAFailedPoll  = 500
	taskbarSettleMs       = 300
	taskbarLayoutRetryMs  = 1000
	taskbarStripVSpaceDip = 3.0
)

// Taskbar watcher status codes reported in the tray menu when the strip is not visible.
const (
	tbWatchOK int32 = iota
	tbWatchHidden
	tbWatchBarMissing
	tbWatchDesktopHidden
	tbWatchUIAMissing
	tbWatchUIAFailed
	tbWatchNoGap
)

func taskbarWatchStatusText(lang string, code int32) string {
	switch code {
	case tbWatchHidden:
		return tr(lang, "状态：悬浮窗已隐藏", "Status: HUD hidden")
	case tbWatchBarMissing:
		return tr(lang, "状态：找不到任务栏", "Status: taskbar not found")
	case tbWatchDesktopHidden:
		return tr(lang, "状态：桌面当前不可见", "Status: desktop not visible")
	case tbWatchUIAMissing:
		return tr(lang, "状态：UIA 不可用，无法定位空档", "Status: UI Automation unavailable")
	case tbWatchUIAFailed:
		return tr(lang, "状态：UIA 读取任务栏失败", "Status: UI Automation read failed")
	case tbWatchNoGap:
		return tr(lang, "状态：任务栏没有空档", "Status: no free gap on taskbar")
	}
	return ""
}

type taskbarSnapshot struct {
	Mode        string
	Scale       float64
	WeeklyRing  string
	WeeklyDash  bool
	Ramp        bool
	Watch, Crit float64
	AA          string
	BorderW     float64
	BorderAlpha float64
	BorderColor string
	Cells       []notchCell
	Lang        string
}

// taskbarSlot is one laid-out cell in physical client pixels.
type taskbarSlot struct {
	Index   int
	X       float32
	Width   float32
	CenterX float32
	CenterY float32
	Unit    float32
	TextX   float32
	Font    float32
}

// taskbarRect uses inclusive-exclusive screen coordinates (right/bottom exclusive).
type taskbarRect struct {
	Left, Top, Right, Bottom int
}

func (r taskbarRect) width() int  { return r.Right - r.Left }
func (r taskbarRect) height() int { return r.Bottom - r.Top }

func (r taskbarRect) contains(x, y int) bool {
	return x >= r.Left && x < r.Right && y >= r.Top && y < r.Bottom
}

func (a *perchApp) taskbarActiveLocked() bool {
	return EffectiveTaskbarMode(a.cfg, a.winState) != "off"
}

// taskbarStatus reads the effective mode and runtime visibility for the
// watcher thread.
func (a *perchApp) taskbarStatus() (mode string, hidden bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	return EffectiveTaskbarMode(a.cfg, a.winState), a.winState.Hidden
}

// buildTaskbarSnapshot builds the current strip frame from the app's cached
// model. It may be called from the watcher thread or the main thread.
func (a *perchApp) buildTaskbarSnapshot() taskbarSnapshot {
	now := time.Now()
	a.mu.Lock()
	m := a.snapshotModelLocked(now)
	slots := append([]string(nil), a.cfg.NotchSlots...)
	mode := EffectiveTaskbarMode(a.cfg, a.winState)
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
		cells = []notchCell{{Key: "__empty", Title: tr(m.Lang, "暂无额度", "No quota"), PctText: "--"}}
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
	return taskbarSnapshot{
		Mode:        mode,
		Scale:       scale,
		WeeklyRing:  weeklyRing,
		WeeklyDash:  weeklyDash,
		Ramp:        toneSpec.Ramp,
		Watch:       toneSpec.Watch,
		Crit:        toneSpec.Crit,
		AA:          aa,
		BorderW:     borderW,
		BorderAlpha: borderAlpha,
		BorderColor: borderColor,
		Cells:       cells,
		Lang:        m.Lang,
	}
}

// taskbarGlyphLetter mirrors codenotch's built-in fallback letters.
func taskbarGlyphLetter(provider string) string {
	switch strings.ToLower(strings.TrimSpace(provider)) {
	case "claude":
		return "C"
	case "codex":
		return "Cx"
	case "glm":
		return "Z.ai"
	case "deepseek":
		return "DS"
	case "opencode":
		return "OC"
	case "commandcode":
		return "CC"
	case "cursor":
		return "Cu"
	case "grok":
		return "Gk"
	case "copilot":
		return "Cp"
	case "gemini":
		return "Ag"
	case "qoder":
		return "Q"
	case "mistral":
		return "M"
	case "workbuddy":
		return "Wb"
	default:
		if g := providerInitial(provider); g != "?" && g != "" {
			return g
		}
		return "?"
	}
}

// taskbarTextAdvance mirrors Segoe UI Semibold advances used to size the strip.
func taskbarTextAdvance(r rune) float64 {
	switch {
	case r >= '0' && r <= '9':
		return 0.5552
	case r == '%':
		return 0.8403
	case r == '.':
		return 0.2412
	case r == '~' || r == '<' || r == '>':
		return 0.6943
	case r == '…':
		return 0.8135
	default:
		return 1.0
	}
}

func taskbarTextWidth(text string, font float64) float64 {
	total := 0.0
	for _, r := range text {
		total += taskbarTextAdvance(r)
	}
	return total * font
}

func taskbarCellText(c notchCell) string {
	if t := strings.TrimSpace(c.PctText); t != "" {
		return t
	}
	return "--"
}

func taskbarHasOutsideWeekly(cells []notchCell, weeklyRing string) bool {
	if normalizeNotchWeeklyRing(weeklyRing) != "outside" {
		return false
	}
	for _, c := range cells {
		if c.HasSecond {
			return true
		}
	}
	return false
}

func taskbarExtentFor(cells []notchCell, weeklyRing string) float64 {
	if taskbarHasOutsideWeekly(cells, weeklyRing) {
		return taskbarOutsideExtent
	}
	return taskbarTrackExtent
}

func taskbarCellWidth(c notchCell, unit, font, extent float64) float64 {
	return (extent+taskbarTextGap)*unit + taskbarTextWidth(taskbarCellText(c), font)
}

func taskbarRowWidth(cells []notchCell, unit, font, extent float64) float64 {
	total := 0.0
	for _, c := range cells {
		total += taskbarCellWidth(c, unit, font, extent) + taskbarCellGap*unit
	}
	return total
}

// taskbarContentWidth returns the physical width needed to show every cell at
// the taskbar's natural size.
func taskbarContentWidth(cells []notchCell, height, dpiScale, snapScale float64, weeklyRing string) float64 {
	if len(cells) == 0 || !(height > 0) || math.IsNaN(height) || math.IsInf(height, 0) {
		return 0
	}
	if math.IsNaN(dpiScale) || math.IsInf(dpiScale, 0) || dpiScale <= 0 {
		dpiScale = 1
	}
	if dpiScale < 0.5 {
		dpiScale = 0.5
	} else if dpiScale > 8 {
		dpiScale = 8
	}
	if snapScale <= 0 || math.IsNaN(snapScale) || math.IsInf(snapScale, 0) {
		snapScale = 1
	}
	visual := dpiScale * snapNotchScale(snapScale)
	extent := taskbarExtentFor(cells, weeklyRing)
	unit := math.Min(taskbarBox*visual/taskbarUnits, height/extent)
	font := taskbarFont * visual
	return math.Ceil(taskbarRowWidth(cells, unit, font, extent))
}

// taskbarLayout packs cells centered inside width, shrinking every cell
// uniformly when the free gap is narrower than the natural row.
func taskbarLayout(cells []notchCell, width, height, dpiScale, snapScale float64, weeklyRing string) []taskbarSlot {
	if len(cells) == 0 || !(width > 0) || !(height > 0) || math.IsNaN(width) || math.IsInf(width, 0) ||
		math.IsNaN(height) || math.IsInf(height, 0) {
		return nil
	}
	if math.IsNaN(dpiScale) || math.IsInf(dpiScale, 0) || dpiScale <= 0 {
		dpiScale = 1
	}
	if dpiScale < 0.5 {
		dpiScale = 0.5
	} else if dpiScale > 8 {
		dpiScale = 8
	}
	if snapScale <= 0 || math.IsNaN(snapScale) || math.IsInf(snapScale, 0) {
		snapScale = 1
	}
	visual := dpiScale * snapNotchScale(snapScale)
	extent := taskbarExtentFor(cells, weeklyRing)
	unit := math.Min(taskbarBox*visual/taskbarUnits, height/extent)
	font := taskbarFont * visual
	wanted := taskbarRowWidth(cells, unit, font, extent)
	if wanted > width {
		fit := width / wanted
		unit *= fit
		font *= fit
	}
	gap := taskbarCellGap * unit
	left := math.Max(width-taskbarRowWidth(cells, unit, font, extent), 0)/2 + gap/2
	lefts := make([]float64, len(cells))
	for i, c := range cells {
		lefts[i] = left
		left += taskbarCellWidth(c, unit, font, extent) + gap
	}
	edges := make([]float64, len(cells)+1)
	for i := range cells {
		edges[i] = lefts[i] - gap/2
	}
	edges[0] = 0
	edges[len(cells)] = width
	slots := make([]taskbarSlot, len(cells))
	for i := range cells {
		l := lefts[i]
		slots[i] = taskbarSlot{
			Index:   i,
			X:       float32(edges[i]),
			Width:   float32(edges[i+1] - edges[i]),
			CenterX: float32(l + extent*unit/2),
			CenterY: float32(height / 2),
			Unit:    float32(unit),
			TextX:   float32(l + (extent+taskbarTextGap)*unit),
			Font:    float32(font),
		}
	}
	return slots
}

// taskbarSlotAt returns the cell containing physical client point (x, y).
func taskbarSlotAt(slots []taskbarSlot, x, y, height float32) int {
	if math.IsNaN(float64(x)) || math.IsNaN(float64(y)) || y < 0 || y >= height {
		return -1
	}
	for i := range slots {
		s := &slots[i]
		if x >= s.X && x < s.X+s.Width {
			return s.Index
		}
	}
	return -1
}

// taskbarUsageColor matches codenotch's usage_color: hard steps at the
// watch/critical limits, or a continuous ramp between them.
func taskbarUsageColor(used float64, ramp bool, watch, crit float64, dark bool) [3]uint8 {
	if math.IsNaN(used) || math.IsInf(used, 0) {
		used = 0
	}
	used = clampFloat(used, 0, 1)
	if math.IsNaN(watch) || math.IsInf(watch, 0) {
		watch = 0.8
	}
	watch = clampFloat(watch, 0.01, 0.99)
	if math.IsNaN(crit) || math.IsInf(crit, 0) {
		crit = 1
	}
	crit = clampFloat(crit, watch+0.01, 1)
	ample := [3]uint8{0, 163, 86}
	warn := [3]uint8{176, 136, 0}
	if dark {
		ample = [3]uint8{0, 255, 136}
		warn = [3]uint8{242, 255, 0}
	}
	critical := [3]uint8{255, 63, 0}
	if !ramp {
		switch {
		case used >= crit:
			return critical
		case used >= watch:
			return warn
		default:
			return ample
		}
	}
	var a, b [3]uint8
	var t float64
	if used < watch {
		a, b, t = ample, warn, used/watch
	} else {
		a, b, t = warn, critical, (used-watch)/(1-watch)
	}
	var out [3]uint8
	for i := 0; i < 3; i++ {
		out[i] = uint8(math.Round(float64(a[i]) + (float64(b[i])-float64(a[i]))*t))
	}
	return out
}

// taskbarShellSurface reports whether a foreground window/process is part of
// the Windows shell and therefore must not hide the taskbar strip.
func taskbarShellSurface(class, process string) bool {
	switch class {
	case "Progman", "WorkerW", "Shell_TrayWnd", "Shell_SecondaryTrayWnd", "NotifyIconOverflowWindow":
		return true
	}
	switch strings.ToLower(process) {
	case "startmenuexperiencehost.exe", "searchhost.exe", "searchapp.exe", "shellexperiencehost.exe":
		return true
	}
	return process == "explorer.exe" && (class == "XamlExplorerHostIslandWindow" || class == "MultitaskingViewFrame")
}

func taskbarClientCoversMonitor(client, monitor taskbarRect) bool {
	return client.Left <= monitor.Left+1 && client.Top <= monitor.Top+1 &&
		client.Right >= monitor.Right-1 && client.Bottom >= monitor.Bottom-1
}

// taskbarFreePosition finds the first gap wide enough on the chosen side of the
// taskbar's midpoint; occupied rectangles are inflated by gap and clipped to bar.
func taskbarFreePosition(bar taskbarRect, occupied []taskbarRect, right bool, wanted, gap, minimum int) (taskbarRect, bool) {
	if bar.width() < minimum || bar.height() <= 0 || bar.height() > bar.width() {
		return taskbarRect{}, false
	}
	blocks := make([][2]int, 0, len(occupied))
	for _, r := range occupied {
		if r.Bottom <= bar.Top || r.Top >= bar.Bottom || r.Right <= bar.Left || r.Left >= bar.Right {
			continue
		}
		l := r.Left - gap
		if l < bar.Left {
			l = bar.Left
		}
		s := r.Right + gap
		if s > bar.Right {
			s = bar.Right
		}
		blocks = append(blocks, [2]int{l, s})
	}
	// insertion sort keeps this dependency-free and deterministic.
	for i := 1; i < len(blocks); i++ {
		for j := i; j > 0 && blocks[j][0] < blocks[j-1][0]; j-- {
			blocks[j], blocks[j-1] = blocks[j-1], blocks[j]
		}
	}
	type span struct{ left, stop int }
	gaps := make([]span, 0, len(blocks)+1)
	edge := bar.Left + gap
	for _, b := range blocks {
		if b[0]-edge >= minimum {
			gaps = append(gaps, span{edge, b[0]})
		}
		if b[1] > edge {
			edge = b[1]
		}
	}
	if bar.Right-gap-edge >= minimum {
		gaps = append(gaps, span{edge, bar.Right - gap})
	}
	middle := bar.Left + bar.width()/2
	filtered := gaps[:0]
	for _, g := range gaps {
		if right {
			if g.left < middle {
				g.left = middle
			}
		} else {
			if g.stop > middle {
				g.stop = middle
			}
		}
		if g.stop-g.left >= minimum {
			filtered = append(filtered, g)
		}
	}
	gaps = filtered
	if len(gaps) == 0 {
		return taskbarRect{}, false
	}
	var chosen span
	if right {
		chosen = gaps[len(gaps)-1]
	} else {
		chosen = gaps[0]
	}
	width := wanted
	if width > chosen.stop-chosen.left {
		width = chosen.stop - chosen.left
	}
	x := chosen.left
	if right {
		x = chosen.stop - width
	}
	return taskbarRect{Left: x, Right: x + width, Top: bar.Top + int(taskbarStripVSpaceDip), Bottom: bar.Bottom - int(taskbarStripVSpaceDip)}, true
}

func taskbarPositionStillFree(bar taskbarRect, occupied []taskbarRect, pos taskbarRect, gap int) bool {
	if pos.Left < bar.Left+gap || pos.Right > bar.Right-gap ||
		pos.Top != bar.Top+int(taskbarStripVSpaceDip) || pos.Bottom != bar.Bottom-int(taskbarStripVSpaceDip) {
		return false
	}
	for _, r := range occupied {
		if r.Bottom > bar.Top && r.Top < bar.Bottom && r.Right+gap > pos.Left && r.Left-gap < pos.Right {
			return false
		}
	}
	return true
}

// taskbarRefreshPosition keeps a still-free previous placement to avoid
// jitter when UIA reports overlapping transient children.
func taskbarRefreshPosition(bar taskbarRect, occupied []taskbarRect, hasOccupied bool, previous taskbarRect, hasPrevious bool, right bool, wanted, gap, minimum int) (taskbarRect, bool) {
	if !hasOccupied {
		return previous, hasPrevious
	}
	candidate, ok := taskbarFreePosition(bar, occupied, right, wanted, gap, minimum)
	if hasPrevious && ok && previous.width() == candidate.width() && taskbarPositionStillFree(bar, occupied, previous, gap) {
		return previous, true
	}
	return candidate, ok
}

// applyTaskbarConfig reacts to declarative config hot-reloads that flip the
// effective taskbar mode.
func (a *perchApp) applyTaskbarConfig(oldMode, newMode string) {
	if oldMode == newMode {
		return
	}
	mygo.RunOnMain(func() { a.applyTaskbarMode() })
}

// setTaskbarModeLocal toggles the strip from the tray or notch menu and
// persists the override in helper-owned state. Turning it off returns to the
// remembered edge notch when one was active, otherwise to the free HUD.
func (a *perchApp) setTaskbarModeLocal(mode string) {
	mode = normalizeTaskbarMode(mode)
	a.mu.Lock()
	now := time.Now().UnixMilli()
	docked := a.winState.Docked
	wasActive := EffectiveSurface(a.cfg, a.winState) == "taskbar"
	if mode == "off" {
		a.mu.Unlock()
		if !wasActive {
			return
		}
		if docked {
			a.setSurface("notch")
		} else {
			a.setSurface("hud")
		}
		return
	}
	a.winState.TaskbarModeLocal = mode
	a.winState.TaskbarOverrideAt = now
	a.persistStateLocked()
	a.mu.Unlock()
	if !wasActive {
		a.setSurface("taskbar")
		return
	}
	mygo.RunOnMain(func() {
		a.applyTaskbarMode()
		a.rebuildTrayMenu()
	})
	a.emitEffectiveOptionsPatch()
}
