package main

import (
	"bufio"
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

type perchApp struct {
	stateDir     string
	configPath   string
	statePath    string
	indexPath    string
	fixturePath  string
	portFlag     int
	styleFlag    string
	barColorFlag string
	themeFlag    string

	logger *RequestLogger

	mu             sync.Mutex
	cfg            Config
	stateRev       uint64 // bumps when notch/HUD model inputs change
	cfgDigest      string
	cfgFileKey     string
	cfgFileChecked bool
	prefsFileKey   string
	prefsChecked   bool
	winState       WindowState
	rawAccounts    []AccountQuota
	connected      bool
	refreshing     bool
	updatedAt      time.Time
	activePort     int
	client         *QuotasClient
	lastConnLogged *bool
	alertStates    map[string]bool
	resetStates    map[string]resetWindowTrack
	magpiePrefs    MagpiePrefs
	iconSet        *ProviderIconSet
	history        *HistoryStore
	expandedPin    string

	modelSig          *ui.Signal[RenderModel]
	calendarSig       *ui.Signal[CalendarViewState]
	calendarFilterSig *ui.Signal[CalendarFilter]
	win               *mygo.Window
	calendarWin       *mygo.Window
	notch             *notchRuntime
	taskbar           *taskbarRuntime
	tray              *mygo.Tray
	trayMenuSig       string
	trayTip           string
	suppressMv        atomic.Bool
	quitting          atomic.Bool
	restarting        atomic.Bool
	moveTimer         *time.Timer
	moveTimerGen      uint64
	moveMu            sync.Mutex
	moveSeq           atomic.Uint64
	hudDragging       atomic.Bool
	hudDragStartX     atomic.Int64
	hudDragStartY     atomic.Int64
	persistMu         sync.Mutex
	persistPending    *WindowState
	persistBusy       bool
	stdoutMu          sync.Mutex

	ctx            context.Context
	cancel         context.CancelFunc
	manualRefresh  chan struct{}
	keptRefreshNow chan struct{}
	notchPollDur   atomic.Int64
	notchPollWake  chan struct{}
	backdropWorker *notchBackdropWorker
}

func newPerchApp(stateDir, configPath, logPath, fixturePath string, portFlag int, styleFlag, barColorFlag, themeFlag string) *perchApp {
	ctx, cancel := context.WithCancel(context.Background())
	if stateDir == "" {
		stateDir = DefaultStateDir()
	}
	if configPath == "" {
		configPath = filepath.Join(stateDir, "config.json")
	}
	if logPath == "" {
		logPath = filepath.Join(stateDir, "requests.jsonl")
	}

	cfg, digest, _ := LoadConfig(configPath)
	if isHudStyle(styleFlag) {
		cfg.Style = normalizeStyleName(styleFlag)
	}
	if barColorFlag == "status" || barColorFlag == "provider" {
		cfg.BarColorMode = barColorFlag
	}
	st := LoadWindowState(filepath.Join(stateDir, "state.json"))
	// Adopt a settings-page edge change made while the helper was not running, without
	// clobbering an edge the user last set by dragging the notch.
	if cfgEdge := normalizeNotchEdge(cfg.NotchEdge); cfgEdge != normalizeNotchEdge(st.NotchCfgEdge) {
		st.NotchCfgEdge = cfgEdge
		st.NotchEdge = cfgEdge
		st.NotchEdgeLocal = cfgEdge
		if cfg.UpdatedAt > st.NotchOverrideAt {
			st.NotchOverrideAt = cfg.UpdatedAt
		}
	}
	if isHudStyle(styleFlag) {
		st.StyleOverride = ""
	}
	if barColorFlag == "status" || barColorFlag == "provider" {
		st.BarColorOverride = ""
	}

	port := resolvePort(portFlag, cfg.Port)
	logger := NewRequestLogger(logPath)
	prefs := LoadMagpiePrefs(os.Getenv, os.UserHomeDir)
	if themeFlag == "light" || themeFlag == "dark" {
		prefs.Theme = themeFlag
	}
	setUIFontFamily(prefs.UIFontFamily)
	historyPath := filepath.Join(stateDir, "history.json")
	if fixturePath != "" {
		historyPath = "" // keep fixture runs hermetic without touching real history
	}

	a := &perchApp{
		stateDir:       stateDir,
		configPath:     configPath,
		statePath:      filepath.Join(stateDir, "state.json"),
		indexPath:      filepath.Join(stateDir, "accounts-index.json"),
		fixturePath:    fixturePath,
		portFlag:       portFlag,
		styleFlag:      styleFlag,
		barColorFlag:   barColorFlag,
		themeFlag:      themeFlag,
		logger:         logger,
		cfg:            cfg,
		cfgDigest:      digest,
		magpiePrefs:    prefs,
		iconSet:        newProviderIconSet(cfg.ProviderIconMode, cfg.ProviderLogos),
		history:        NewHistoryStore(historyPath),
		winState:       st,
		activePort:     port,
		client:         NewQuotasClient(port, logger),
		ctx:            ctx,
		cancel:         cancel,
		manualRefresh:  make(chan struct{}, 1),
		keptRefreshNow: make(chan struct{}, 1),
		notchPollWake:  make(chan struct{}, 1),
		backdropWorker: newNotchBackdropWorker(),
	}
	a.notchPollDur.Store(int64(notchPollInterval))

	a.modelSig = ui.NewSignalFunc(a.snapshotModelLocked(time.Now()), func(RenderModel, RenderModel) bool {
		return false
	})
	a.calendarSig = ui.NewSignal(initialCalendarViewState(time.Now()))
	a.calendarFilterSig = ui.NewSignal(CalendarFilter{})
	a.notch = &notchRuntime{
		sig: ui.NewSignalFunc(NotchSnapshot{}, func(NotchSnapshot, NotchSnapshot) bool {
			return false
		}),
		animSig: ui.NewSignalFunc(uint64(0), func(uint64, uint64) bool { return false }),
	}
	return a
}

func resolvePort(flagPort, cfgPort int) int {
	if flagPort > 0 && flagPort < 65536 {
		return flagPort
	}
	return DiscoverMagpiePort(cfgPort, os.Getenv, os.UserHomeDir)
}

// displayableAccountsLocked applies Magpie's tray panel rule of dropping
// accounts with no quota data (no windows, balance, or error).
func (a *perchApp) displayableAccountsLocked() []AccountQuota {
	return FilterAccountsWithQuotaData(a.rawAccounts)
}

// visibleAccountsLocked filters/sorts displayable rawAccounts using either the plugin's own account
// preferences or, when accountsFollow is on, Magpie's tray panel hidden list and usage order.
func (a *perchApp) visibleAccountsFrom(accounts []AccountQuota) []AccountQuota {
	if a.cfg.AccountsFollow {
		return FilterAndSortAccountsByProvider(accounts, a.magpiePrefs.PanelUsageHidden, a.magpiePrefs.UsageOrder)
	}
	return FilterAndSortAccounts(accounts, a.cfg.HiddenAccounts, a.cfg.AccountOrder)
}

func (a *perchApp) visibleAccountsLocked() []AccountQuota {
	return a.visibleAccountsFrom(a.displayableAccountsLocked())
}

// notchModelLocked builds only the model fields the notch rings/card read.
// It skips history snapshots, account menu entries and the extra visible-account
// sorts that the HUD model needs.
func (a *perchApp) notchModelLocked(now time.Time) RenderModel {
	visible := a.visibleAccountsLocked()
	if a.winState.PrioritySort {
		visible = SortAccountsByPriority(visible, now, a.cfg.WarnThresholdPct)
	}
	return RenderModel{
		WarnThresholdPct:   a.cfg.WarnThresholdPct,
		PercentMode:        EffectivePercentMode(a.cfg, a.winState, a.magpiePrefs),
		Lang:               resolvedPrefsLang(a.magpiePrefs),
		Accent:             a.magpiePrefs.Accent,
		ShowResetCountdown: a.cfg.ShowResetCountdown,
		ShowPaceMarks:      a.cfg.ShowPaceMarks,
		ResetTimeAbsolute:  a.winState.ResetTimeAbsolute,
		Accounts:           visible,
		ProviderIconMode:   a.cfg.ProviderIconMode,
		ProviderIcons:      a.iconSet,
	}
}

func (a *perchApp) snapshotModelLocked(now time.Time) RenderModel {
	displayable := a.displayableAccountsLocked()
	visible := a.visibleAccountsFrom(displayable)
	selected := selectedPinFor(visible, a.winState.FocusedPin)
	if a.winState.PrioritySort {
		visible = SortAccountsByPriority(visible, now, a.cfg.WarnThresholdPct)
	}
	prefs := AccountPrefs{
		Follow: a.cfg.AccountsFollow,
		Hidden: a.cfg.HiddenAccounts,
		Order:  a.cfg.AccountOrder,
	}
	return RenderModel{
		Style:              EffectiveStyle(a.cfg, a.winState),
		Surface:            EffectiveSurface(a.cfg, a.winState),
		TaskbarMode:        EffectiveTaskbarMode(a.cfg, a.winState),
		BarColorMode:       EffectiveBarColorMode(a.cfg, a.winState),
		Opacity:            EffectiveOpacity(a.cfg, a.winState),
		WarnThresholdPct:   a.cfg.WarnThresholdPct,
		PercentMode:        EffectivePercentMode(a.cfg, a.winState, a.magpiePrefs),
		Lang:               resolvedPrefsLang(a.magpiePrefs),
		Accent:             a.magpiePrefs.Accent,
		ShowHeader:         a.cfg.ShowHeader,
		ShowResetCountdown: a.cfg.ShowResetCountdown,
		ShowPlanBadge:      a.cfg.ShowPlanBadge,
		ShowPaceMarks:      a.cfg.ShowPaceMarks,
		ShowSparkline:      a.cfg.ShowSparkline,
		PrioritySort:       a.winState.PrioritySort,
		ResetTimeAbsolute:  a.winState.ResetTimeAbsolute,
		ExpandedPin:        a.expandedPin,
		SelectedPin:        selected,
		Locked:             a.winState.Locked,
		Connected:          a.connected,
		Refreshing:         a.refreshing,
		GatewayPort:        a.activePort,
		UpdatedAt:          a.updatedAt,
		Now:                now,
		Accounts:           visible,
		History:            a.history.Snapshot(),
		ProviderIconMode:   a.cfg.ProviderIconMode,
		ProviderIcons:      a.iconSet,
		AccountsFollow:     a.cfg.AccountsFollow,
		AccountEntries:     BuildAccountMenuEntries(displayable, prefs, a.magpiePrefs.PanelUsageHidden, a.magpiePrefs.UsageOrder),
	}
}

type helperOptionsPatch struct {
	AccountsFollow        bool     `json:"accountsFollow"`
	HiddenAccounts        []string `json:"hiddenAccounts"`
	AccountOrder          []string `json:"accountOrder"`
	Style                 string   `json:"style"`
	Opacity               float64  `json:"opacity"`
	Surface               string   `json:"surface"`
	TaskbarMode           string   `json:"taskbarMode"`
	NotchShow             string   `json:"notchShow"`
	NotchEdge             string   `json:"notchEdge"`
	NotchScale            float64  `json:"notchScale"`
	NotchWeeklyRing       string   `json:"notchWeeklyRing"`
	NotchWeeklyRingDashed bool     `json:"notchWeeklyRingDashed"`
	NotchAdaptiveOff      bool     `json:"notchAdaptiveOff"`
	NotchAA               string   `json:"notchAA"`
	NotchColorTransition  string   `json:"notchColorTransition"`
	NotchWatchPct         int      `json:"notchWatchPct"`
	NotchCriticalPct      int      `json:"notchCriticalPct"`
	NotchResetAlerts      bool     `json:"notchResetAlerts"`
	NotchResetSound       bool     `json:"notchResetSound"`
	NotchBorderWidth      float64  `json:"notchBorderWidth"`
	NotchBorderOpacity    float64  `json:"notchBorderOpacity"`
	NotchBorderColor      string   `json:"notchBorderColor"`
	UpdatedAt             int64    `json:"updatedAt"`
}

type helperMessage struct {
	Type  string             `json:"type"`
	Patch helperOptionsPatch `json:"patch"`
}

// emitOptionsPatch reports a locally applied quick action to the Bun supervisor,
// which owns writes to Magpie's plugins.json.
func (a *perchApp) emitOptionsPatch(patch helperOptionsPatch) {
	a.stdoutMu.Lock()
	defer a.stdoutMu.Unlock()
	enc := json.NewEncoder(os.Stdout)
	_ = enc.Encode(helperMessage{Type: "options-patch", Patch: patch})
}

// optionsPatchLocked snapshots the effective settings so local tray/notch actions
// stay in sync with plugins.json and the settings page. Caller must hold a.mu.
func (a *perchApp) optionsPatchLocked(updatedAt int64) helperOptionsPatch {
	surface := EffectiveSurface(a.cfg, a.winState)
	taskbarMode := effectiveTaskbarSide(a.cfg, a.winState)
	if surface == "taskbar" {
		taskbarMode = EffectiveTaskbarMode(a.cfg, a.winState)
	}
	return helperOptionsPatch{
		AccountsFollow:        a.cfg.AccountsFollow,
		HiddenAccounts:        nonNilStrings(append([]string(nil), a.cfg.HiddenAccounts...)),
		AccountOrder:          nonNilStrings(append([]string(nil), a.cfg.AccountOrder...)),
		Style:                 EffectiveStyle(a.cfg, a.winState),
		Opacity:               EffectiveOpacity(a.cfg, a.winState),
		Surface:               surface,
		TaskbarMode:           taskbarMode,
		NotchShow:             EffectiveNotchShow(a.cfg, a.winState),
		NotchEdge:             EffectiveNotchEdge(a.cfg, a.winState),
		NotchScale:            EffectiveNotchScale(a.cfg, a.winState),
		NotchWeeklyRing:       EffectiveNotchWeeklyRing(a.cfg, a.winState),
		NotchWeeklyRingDashed: EffectiveNotchWeeklyDashed(a.cfg, a.winState),
		NotchAdaptiveOff:      EffectiveNotchAdaptiveOff(a.cfg, a.winState),
		NotchAA:               EffectiveNotchAA(a.cfg, a.winState),
		NotchColorTransition:  EffectiveNotchColorTransition(a.cfg, a.winState),
		NotchWatchPct:         EffectiveNotchWatchPct(a.cfg, a.winState),
		NotchCriticalPct:      EffectiveNotchCriticalPct(a.cfg, a.winState),
		NotchResetAlerts:      !EffectiveNotchResetAlertsOff(a.cfg, a.winState),
		NotchResetSound:       !EffectiveNotchResetSoundOff(a.cfg, a.winState),
		NotchBorderWidth:      EffectiveNotchBorderWidth(a.cfg, a.winState),
		NotchBorderOpacity:    EffectiveNotchBorderOpacity(a.cfg, a.winState),
		NotchBorderColor:      EffectiveNotchBorderColor(a.cfg, a.winState),
		UpdatedAt:             updatedAt,
	}
}

// emitEffectiveOptionsPatch pushes the current effective settings to the supervisor.
// Local menu actions call it, so the patch carries the time of that change.
func (a *perchApp) emitEffectiveOptionsPatch() {
	a.mu.Lock()
	patch := a.optionsPatchLocked(time.Now().UnixMilli())
	a.mu.Unlock()
	a.emitOptionsPatch(patch)
}

// syncEffectiveOptionsOnStartup writes effective local settings back to the plugin
// options. Startup is not a settings change, so it keeps the stored updatedAt.
// A new timestamp here rewrites plugins.json and makes Magpie restart the plugin host.
func (a *perchApp) syncEffectiveOptionsOnStartup() {
	a.mu.Lock()
	patch := a.optionsPatchLocked(a.cfg.UpdatedAt)
	a.mu.Unlock()
	a.emitOptionsPatch(patch)
}

func (a *perchApp) handleAccountAction(action AccountAction) {
	a.mu.Lock()
	changed := ApplyActionToConfig(&a.cfg, action, a.displayableAccountsLocked(), a.magpiePrefs.PanelUsageHidden, a.magpiePrefs.UsageOrder)
	if !changed {
		a.mu.Unlock()
		return
	}
	a.cfg.UpdatedAt = time.Now().UnixMilli()
	patch := a.optionsPatchLocked(a.cfg.UpdatedAt)
	a.mu.Unlock()
	a.emitOptionsPatch(patch)
	a.pushModel(true)
}

func (a *perchApp) pushModel(resize bool) {
	a.mu.Lock()
	a.stateRev++
	m := a.snapshotModelLocked(time.Now())
	a.mu.Unlock()

	mygo.RunOnMain(func() {
		a.modelSig.Set(m)
		// The HUD key is render-ready; reuse it for the tray menu so the tray
		// signature does not pay for a second snapshot model build.
		if a.tray != nil {
			tip := BuildTrayTooltip(m.Connected, m.Accounts, m.Now, m.Lang)
			if tip != a.trayTip {
				a.trayTip = tip
				a.tray.SetToolTip(tip)
			}
			a.rebuildTrayMenuFor(&m)
		}
		if a.taskbarActive() {
			a.taskbarOnModel()
			return
		}
		if a.isDocked() {
			a.applyNotch()
			return
		}
		if resize && a.win != nil && !a.win.IsDestroyed() {
			w, h := ComputeWindowSize(m)
			cur := a.win.Bounds()
			if cur.Width != w || cur.Height != h {
				a.suppressMv.Store(true)
				a.win.SetSize(w, h)
				nx, ny := a.clampOnCurrentDisplays(true, cur.X, cur.Y, w, h)
				if nx != cur.X || ny != cur.Y {
					a.win.SetPosition(nx, ny)
				}
				a.suppressMv.Store(false)
			}
		}
	})
}

func (a *perchApp) clampOnCurrentDisplays(hasSaved bool, x, y, w, h int) (int, int) {
	displays := mygo.Screen.Displays()
	areas := make([]Rect2D, 0, len(displays))
	for _, d := range displays {
		areas = append(areas, Rect2D{
			X: d.WorkArea.X, Y: d.WorkArea.Y,
			Width: d.WorkArea.Width, Height: d.WorkArea.Height,
		})
	}
	pd := mygo.Screen.PrimaryDisplay()
	primary := Rect2D{
		X: pd.WorkArea.X, Y: pd.WorkArea.Y,
		Width: pd.WorkArea.Width, Height: pd.WorkArea.Height,
	}
	return ClampWindowPosition(hasSaved, x, y, w, h, areas, primary)
}

// presetPosition computes a corner preset position on the primary display work area (main thread only).
func (a *perchApp) presetPosition(preset string, w, h int) (int, int, bool) {
	pd := mygo.Screen.PrimaryDisplay()
	return PresetWindowPosition(preset, w, h, Rect2D{
		X: pd.WorkArea.X, Y: pd.WorkArea.Y,
		Width: pd.WorkArea.Width, Height: pd.WorkArea.Height,
	})
}

func (a *perchApp) persistStateLocked() {
	a.stateRev++
	a.persistStateSnapshot(a.winState)
}

// persistStateSnapshot coalesces state writes in a single worker so a snapshot
// started earlier (for example before undocking) cannot overwrite a later one.
func (a *perchApp) persistStateSnapshot(st WindowState) {
	a.persistMu.Lock()
	a.persistPending = &st
	if a.persistBusy {
		a.persistMu.Unlock()
		return
	}
	a.persistBusy = true
	a.persistMu.Unlock()
	path := a.statePath
	go func() {
		for {
			a.persistMu.Lock()
			p := a.persistPending
			a.persistPending = nil
			if p == nil {
				a.persistBusy = false
				a.persistMu.Unlock()
				return
			}
			next := *p
			a.persistMu.Unlock()
			_ = WriteJSONAtomic(path, next)
		}
	}()
}

func (a *perchApp) schedulePositionSave(x, y int, checkDock bool) {
	a.moveMu.Lock()
	if a.moveTimer != nil {
		a.moveTimer.Stop()
		a.moveTimer = nil
	}
	gen := a.moveSeq.Add(1)
	a.moveTimerGen = gen
	a.moveTimer = time.AfterFunc(350*time.Millisecond, func() {
		a.moveMu.Lock()
		if a.moveTimerGen != gen {
			a.moveMu.Unlock()
			return
		}
		a.moveTimer = nil
		a.moveTimerGen = 0
		a.moveMu.Unlock()
		a.mu.Lock()
		if a.moveSeq.Load() != gen ||
			(checkDock && (a.winState.Docked || EffectiveSurface(a.cfg, a.winState) != "hud")) {
			a.mu.Unlock()
			return
		}
		a.winState.HasPosition = true
		a.winState.X = x
		a.winState.Y = y
		a.persistStateLocked()
		a.mu.Unlock()
		if checkDock {
			mygo.RunOnMain(func() { a.maybeDockFromFreeWindow(gen) })
		}
	})
	a.moveMu.Unlock()
}

// cancelPositionSave drops a pending drag-settle save and auto-dock check.
func (a *perchApp) cancelPositionSave() {
	a.moveMu.Lock()
	a.moveSeq.Add(1)
	a.moveTimerGen = 0
	if a.moveTimer != nil {
		a.moveTimer.Stop()
		a.moveTimer = nil
	}
	a.moveMu.Unlock()
}

// onFreeHudMoveStart runs when the system enters a user move loop on the HUD
// window. Programmatic SetPosition or ShowInactive calls do not enter one, so
// only a real user drag can arm auto-docking.
func (a *perchApp) onFreeHudMoveStart() {
	a.cancelPositionSave()
	a.hudDragging.Store(true)
	if a.win == nil || a.win.IsDestroyed() {
		return
	}
	b := a.win.Bounds()
	a.hudDragStartX.Store(int64(b.X))
	a.hudDragStartY.Store(int64(b.Y))
}

// onFreeHudMoveEnd saves the dragged position and schedules one auto-dock check
// once the user releases the window. Clicking without moving never docks.
func (a *perchApp) onFreeHudMoveEnd() {
	a.hudDragging.Store(false)
	if a.win == nil || a.win.IsDestroyed() {
		return
	}
	b := a.win.Bounds()
	dx := b.X - int(a.hudDragStartX.Load())
	dy := b.Y - int(a.hudDragStartY.Load())
	if dx < 0 {
		dx = -dx
	}
	if dy < 0 {
		dy = -dy
	}
	if dx <= 2 && dy <= 2 {
		return
	}
	a.mu.Lock()
	eligible := !a.winState.Docked && !a.winState.Locked && EffectiveSurface(a.cfg, a.winState) == "hud"
	a.mu.Unlock()
	if !eligible || !a.win.IsVisible() {
		return
	}
	a.schedulePositionSave(b.X, b.Y, true)
}

func (a *perchApp) createWindow() {
	a.mu.Lock()
	m := a.snapshotModelLocked(time.Now())
	hasPos := a.winState.HasPosition
	savedX, savedY := a.winState.X, a.winState.Y
	hidden := a.winState.Hidden || a.cfg.StartHidden || a.winState.Docked || a.taskbarActiveLocked() || EffectiveSurface(a.cfg, a.winState) != "hud"
	locked := a.winState.Locked
	alwaysOnTop := a.cfg.AlwaysOnTop
	preset := a.cfg.PositionPreset
	appliedPreset := a.winState.AppliedPreset
	lang := resolvedPrefsLang(a.magpiePrefs)
	if preset == "free" && appliedPreset != "" {
		a.winState.AppliedPreset = ""
		a.persistStateLocked()
		appliedPreset = ""
	}
	a.mu.Unlock()

	w, h := ComputeWindowSize(m)
	px, py := a.clampOnCurrentDisplays(hasPos, savedX, savedY, w, h)
	if preset != "free" && preset != appliedPreset {
		if x, y, ok := a.presetPosition(preset, w, h); ok {
			px, py = x, y
			a.mu.Lock()
			a.winState.HasPosition = true
			a.winState.X = x
			a.winState.Y = y
			a.winState.AppliedPreset = preset
			a.persistStateLocked()
			a.mu.Unlock()
		}
	}

	cb := uiCallbacks{
		OnRefresh:           a.triggerManualRefresh,
		OnSetStyle:          a.setStyle,
		OnSetBarColorMode:   a.setBarColorMode,
		OnSetOpacity:        a.setLocalOpacity,
		OnTogglePercentMode: a.togglePercentMode,
		OnTogglePriority:    a.togglePrioritySort,
		OnToggleResetTime:   a.toggleResetTimeMode,
		OnToggleExpand:      a.toggleExpandAccount,
		OnSelectAccount:     a.selectFocusedAccount,
		OnToggleLock:        a.toggleLock,
		OnHide:              a.hideWindow,
		OnRestart:           a.requestRestart,
		OnQuit:              a.shutdown,
		OnAccountAction:     a.handleAccountAction,
		OnSetSurface:        a.selectSurfaceOption,
		OnOpenCalendar:      a.toggleCalendar,
		OnOpenSettings:      func() { go a.openNotchSettings() },
	}

	opts := mygo.WindowOptions{
		Title:         tr(lang, "栖木 · Magpie Perch", "Magpie Perch"),
		Width:         w,
		Height:        h,
		Position:      &mygo.Point{X: px, Y: py},
		Hidden:        hidden,
		Frameless:     true,
		Transparent:   true,
		AlwaysOnTop:   alwaysOnTop,
		SkipTaskbar:   true,
		Panel:         true,
		DisableFocus:  true,
		DisableResize: true,
		DisableMove:   locked,
		DisableShadow: false,
		Vibrancy:      mygo.VibrancyHUD,
		CornerRadius:  winCornerRadius,
		Opacity:       1.0, // Always 1.0 to preserve Windows 11 DWM Acrylic blur
		Content: ui.View(func() {
			renderHUDView(a.modelSig, cb)
		}),
	}

	win := mygo.NewWindow(opts)
	win.SetActiveAppearance(true)
	installActiveBackdropSubclass(win.NativeHandle())
	setHudMoveHooks(a.onFreeHudMoveStart, a.onFreeHudMoveEnd)
	setHudMoveIgnore(func() bool { return a.suppressMv.Load() })
	bindHudMoveWindow(win)

	win.OnClose(func(e *mygo.CloseEvent) {
		if !a.quitting.Load() {
			e.PreventDefault()
			a.hideWindow()
		}
	})

	a.win = win
	if a.isDocked() {
		a.ensureNotchWindow()
		a.applyNotch()
	}
	a.applyTaskbarMode()
	a.reconcileStartupSurface()
	a.rebuildTrayMenu()
}

func (a *perchApp) currentLang() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return resolvedPrefsLang(a.magpiePrefs)
}

// rebuildTrayMenu rebuilds the tray menu from the fields it reads, without
// building a full HUD model snapshot. Must run on the main thread.
func (a *perchApp) rebuildTrayMenu() {
	if a.tray == nil {
		return
	}
	a.mu.Lock()
	displayable := a.displayableAccountsLocked()
	m := RenderModel{
		Lang:           resolvedPrefsLang(a.magpiePrefs),
		Style:          EffectiveStyle(a.cfg, a.winState),
		PrioritySort:   a.winState.PrioritySort,
		AccountsFollow: a.cfg.AccountsFollow,
		AccountEntries: BuildAccountMenuEntries(displayable, AccountPrefs{
			Follow: a.cfg.AccountsFollow,
			Hidden: a.cfg.HiddenAccounts,
			Order:  a.cfg.AccountOrder,
		}, a.magpiePrefs.PanelUsageHidden, a.magpiePrefs.UsageOrder),
	}
	a.mu.Unlock()
	a.rebuildTrayMenuFor(&m)
}

// rebuildTrayMenuFor applies the tray menu using the model already built by
// pushModel or rebuildTrayMenu. Must run on the main thread.
func (a *perchApp) rebuildTrayMenuFor(mp *RenderModel) {
	m := *mp
	if a.tray == nil {
		return
	}
	docked := a.isDocked()
	visible := a.win != nil && !a.win.IsDestroyed() && a.win.IsVisible()
	a.mu.Lock()
	notchShow := EffectiveNotchShow(a.cfg, a.winState)
	notchEdge := EffectiveNotchEdge(a.cfg, a.winState)
	taskbarMode := EffectiveTaskbarMode(a.cfg, a.winState)
	surface := EffectiveSurface(a.cfg, a.winState)
	switch surface {
	case "taskbar":
		visible = !a.winState.Hidden
	case "notch":
		visible = a.notch != nil && a.notch.WinVisible && !a.winState.Hidden
	}
	a.mu.Unlock()

	var sig strings.Builder
	sig.WriteString(m.Lang)
	sig.WriteString("|s:" + m.Style)
	sig.WriteString("|sf:" + surface)
	if docked {
		sig.WriteString("|d1|e:" + notchEdge + "|n:" + notchShow)
	} else {
		sig.WriteString("|d0")
	}
	sig.WriteString("|t:" + taskbarMode)
	if m.PrioritySort {
		sig.WriteString("|p1")
	} else {
		sig.WriteString("|p0")
	}
	if visible {
		sig.WriteString("|1")
	} else {
		sig.WriteString("|0")
	}
	if m.AccountsFollow {
		sig.WriteString("|f1")
	} else {
		sig.WriteString("|f0")
	}
	for _, e := range m.AccountEntries {
		sig.WriteString("|")
		sig.WriteString(e.Key)
		if e.Visible {
			sig.WriteString("+")
		} else {
			sig.WriteString("-")
		}
		sig.WriteString(e.Title)
	}
	nextSig := sig.String()
	if nextSig == a.trayMenuSig {
		return
	}
	a.trayMenuSig = nextSig

	toggle := &mygo.MenuItem{
		Label: tr(m.Lang, "隐藏悬浮窗", "Hide HUD"),
		Click: func(*mygo.MenuItem, *mygo.Window) { a.toggleVisible() },
	}
	if !visible {
		toggle.Label = tr(m.Lang, "显示悬浮窗", "Show HUD")
	}
	refresh := &mygo.MenuItem{
		Label: tr(m.Lang, "立即刷新", "Refresh now"),
		Click: func(*mygo.MenuItem, *mygo.Window) { a.triggerManualRefresh() },
	}
	calendarItem := &mygo.MenuItem{
		Label: tr(m.Lang, "周期日历…", "Reset calendar…"),
		Click: func(*mygo.MenuItem, *mygo.Window) { a.toggleCalendar() },
	}
	openSettings := &mygo.MenuItem{
		Label: tr(m.Lang, "设置…", "Settings…"),
		Click: func(*mygo.MenuItem, *mygo.Window) { go a.openNotchSettings() },
	}
	var undockItem *mygo.MenuItem
	if docked && surface == "notch" {
		undockItem = &mygo.MenuItem{
			Label: tr(m.Lang, "取消贴边，改回自由 HUD", "Undock to free HUD"),
			Click: func(*mygo.MenuItem, *mygo.Window) { a.setSurface("hud") },
		}
	}
	styleSub := make([]*mygo.MenuItem, 0, len(styleMenuOptions))
	for _, opt := range styleMenuOptions {
		option := opt
		styleSub = append(styleSub, &mygo.MenuItem{
			Label:   tr(m.Lang, option.Zh, option.En),
			Type:    mygo.MenuItemCheckbox,
			Checked: m.Style == option.ID,
			Click:   func(*mygo.MenuItem, *mygo.Window) { a.setStyle(option.ID) },
		})
	}
	var styleItem *mygo.MenuItem
	if surface == "hud" {
		styleItem = &mygo.MenuItem{
			Label:   tr(m.Lang, "悬浮窗样式", "HUD style"),
			Submenu: styleSub,
		}
	}
	surfaceSub := make([]*mygo.MenuItem, 0, len(surfaceMenuOptions))
	for _, opt := range surfaceMenuOptions {
		option := opt
		surfaceSub = append(surfaceSub, &mygo.MenuItem{
			Label:   tr(m.Lang, option.Zh, option.En),
			Type:    mygo.MenuItemCheckbox,
			Checked: surfaceOptionChecked(option.ID, surface, taskbarMode),
			Click:   func(*mygo.MenuItem, *mygo.Window) { a.selectSurfaceOption(option.ID) },
		})
	}
	surfaceItem := &mygo.MenuItem{
		Label:   tr(m.Lang, "显示位置", "Display position"),
		Submenu: surfaceSub,
	}
	prioItem := &mygo.MenuItem{
		Label:   tr(m.Lang, "按额度紧张程度排序", "Sort by tightest quota"),
		Type:    mygo.MenuItemCheckbox,
		Checked: m.PrioritySort,
		Click:   func(*mygo.MenuItem, *mygo.Window) { a.togglePrioritySort() },
	}
	restart := &mygo.MenuItem{
		Label: tr(m.Lang, "重启", "Restart"),
		Click: func(*mygo.MenuItem, *mygo.Window) { a.requestRestart() },
	}
	quit := &mygo.MenuItem{
		Label: tr(m.Lang, "退出", "Quit"),
		Click: func(*mygo.MenuItem, *mygo.Window) { a.shutdown() },
	}

	followAction := actionFollowOn
	if m.AccountsFollow {
		followAction = actionFollowOff
	}
	sub := []*mygo.MenuItem{
		{
			Label:   tr(m.Lang, "账号显隐与排序跟随 Magpie", "Account list follows Magpie"),
			Type:    mygo.MenuItemCheckbox,
			Checked: m.AccountsFollow,
			Click:   func(*mygo.MenuItem, *mygo.Window) { a.handleAccountAction(AccountAction{Kind: followAction}) },
		},
		mygo.Separator(),
	}
	for _, rawEntry := range m.AccountEntries {
		entry := rawEntry
		kind := actionHide
		if !entry.Visible {
			kind = actionShow
		}
		sub = append(sub, &mygo.MenuItem{
			Label:   entry.Title,
			Type:    mygo.MenuItemCheckbox,
			Checked: entry.Visible,
			Click: func(*mygo.MenuItem, *mygo.Window) {
				a.handleAccountAction(AccountAction{Kind: kind, Key: entry.Key})
			},
		})
	}
	sub = append(sub,
		mygo.Separator(),
		&mygo.MenuItem{
			Label: tr(m.Lang, "显示全部账号", "Show all accounts"),
			Click: func(*mygo.MenuItem, *mygo.Window) { a.handleAccountAction(AccountAction{Kind: actionShowAll}) },
		},
		&mygo.MenuItem{
			Label: tr(m.Lang, "重置账号顺序", "Reset account order"),
			Click: func(*mygo.MenuItem, *mygo.Window) { a.handleAccountAction(AccountAction{Kind: actionResetOrder}) },
		},
	)

	notchShowSub := make([]*mygo.MenuItem, 0, len(notchShowMenuOptions))
	for _, opt := range notchShowMenuOptions {
		option := opt
		notchShowSub = append(notchShowSub, &mygo.MenuItem{
			Label:   tr(m.Lang, option.Zh, option.En),
			Type:    mygo.MenuItemCheckbox,
			Checked: notchShow == option.ID,
			Click:   func(*mygo.MenuItem, *mygo.Window) { a.setNotchShowLocal(option.ID) },
		})
	}
	notchEdgeSub := make([]*mygo.MenuItem, 0, len(notchEdgeMenuOptions)+2)
	for _, opt := range notchEdgeMenuOptions {
		option := opt
		notchEdgeSub = append(notchEdgeSub, &mygo.MenuItem{
			Label:   tr(m.Lang, option.Zh, option.En),
			Type:    mygo.MenuItemCheckbox,
			Checked: notchEdge == option.ID,
			Click:   func(*mygo.MenuItem, *mygo.Window) { a.setNotchEdge(option.ID) },
		})
	}
	notchEdgeSub = append(notchEdgeSub, mygo.Separator(), &mygo.MenuItem{
		Label: tr(m.Lang, "重新居中", "Recenter"),
		Click: func(*mygo.MenuItem, *mygo.Window) { a.recentreNotch() },
	})
	var notchItem *mygo.MenuItem
	if surface == "notch" {
		notchItem = &mygo.MenuItem{
			Label: tr(m.Lang, "贴边 Notch 选项", "Edge notch options"),
			Submenu: []*mygo.MenuItem{
				{
					Label:   tr(m.Lang, "Notch 显示方式", "Notch visibility"),
					Submenu: notchShowSub,
				},
				{
					Label:   tr(m.Lang, "Notch 贴边位置", "Notch edge"),
					Submenu: notchEdgeSub,
				},
			},
		}
	}

	var positionItem *mygo.MenuItem
	if surface == "hud" {
		positionSub := make([]*mygo.MenuItem, 0, 4)
		for _, it := range []struct{ id, zh, en string }{
			{"top-right", "右上", "Top right"},
			{"top-left", "左上", "Top left"},
			{"bottom-right", "右下", "Bottom right"},
			{"bottom-left", "左下", "Bottom left"},
		} {
			entry := it
			positionSub = append(positionSub, &mygo.MenuItem{
				Label: tr(m.Lang, entry.zh, entry.en),
				Click: func(*mygo.MenuItem, *mygo.Window) { a.snapHudToCorner(entry.id) },
			})
		}
		positionItem = &mygo.MenuItem{
			Label:   tr(m.Lang, "悬浮窗位置", "HUD position"),
			Submenu: positionSub,
		}
	}

	trayItems := []*mygo.MenuItem{toggle}
	if undockItem != nil {
		trayItems = append(trayItems, undockItem)
	}
	trayItems = append(trayItems, refresh, calendarItem, surfaceItem)
	if positionItem != nil {
		trayItems = append(trayItems, positionItem)
	}
	if notchItem != nil {
		trayItems = append(trayItems, notchItem)
	}
	if styleItem != nil {
		trayItems = append(trayItems, styleItem)
	}
	trayItems = append(trayItems,
		prioItem,
		mygo.Separator(),
		&mygo.MenuItem{
			Label:   tr(m.Lang, "账号显隐与排序", "Accounts & order"),
			Submenu: sub,
		},
		mygo.Separator(),
		openSettings,
		restart,
		quit,
	)
	a.tray.SetMenu(mygo.NewMenu(trayItems))
}

// updateTrayLabels refreshes tray menu text after Magpie's language preference changes.
func (a *perchApp) updateTrayLabels() {
	a.rebuildTrayMenu()
}

func (a *perchApp) hideWindow() {
	a.cancelPositionSave()
	a.mu.Lock()
	docked := a.winState.Docked
	a.winState.Hidden = true
	a.persistStateLocked()
	a.mu.Unlock()
	if a.taskbarActive() {
		mygo.RunOnMain(func() {
			a.applyTaskbarMode()
			a.rebuildTrayMenu()
		})
		return
	}
	if docked {
		mygo.RunOnMain(func() {
			a.applyNotch()
			a.rebuildTrayMenu()
		})
		return
	}
	if a.win != nil && !a.win.IsDestroyed() {
		a.win.Hide()
	}
	a.rebuildTrayMenu()
}

func (a *perchApp) showWindow() {
	a.mu.Lock()
	docked := a.winState.Docked
	showMode := EffectiveNotchShow(a.cfg, a.winState)
	a.winState.Hidden = false
	a.persistStateLocked()
	a.mu.Unlock()
	if a.taskbarActive() {
		mygo.RunOnMain(func() {
			a.applyTaskbarMode()
			a.rebuildTrayMenu()
		})
		return
	}
	if docked {
		if showMode == "hide" {
			a.setNotchShowLocal("show")
		}
		mygo.RunOnMain(func() {
			a.applyNotch()
			a.rebuildTrayMenu()
		})
		return
	}
	if a.win != nil && !a.win.IsDestroyed() {
		b := a.win.Bounds()
		nx, ny := a.clampOnCurrentDisplays(true, b.X, b.Y, b.Width, b.Height)
		if nx != b.X || ny != b.Y {
			a.suppressMv.Store(true)
			a.win.SetPosition(nx, ny)
			a.suppressMv.Store(false)
		}
		a.win.ShowInactive()
	}
	a.rebuildTrayMenu()
}

func (a *perchApp) toggleVisible() {
	if a.taskbarActive() {
		a.mu.Lock()
		hidden := a.winState.Hidden
		a.mu.Unlock()
		if hidden {
			a.showWindow()
		} else {
			a.hideWindow()
		}
		return
	}
	if a.isDocked() {
		a.mu.Lock()
		hidden := a.winState.Hidden
		a.mu.Unlock()
		if hidden {
			a.showWindow()
		} else {
			a.hideWindow()
		}
		return
	}
	if a.win == nil || a.win.IsDestroyed() {
		return
	}
	if a.win.IsVisible() {
		a.hideWindow()
	} else {
		a.showWindow()
	}
}

func (a *perchApp) setStyle(style string) {
	next := normalizeStyleName(style)
	a.mu.Lock()
	a.winState.StyleOverride = next
	a.winState.OverrideAt = time.Now().UnixMilli()
	a.persistStateLocked()
	a.mu.Unlock()
	a.pushModel(true)
	a.emitEffectiveOptionsPatch()
}

func (a *perchApp) togglePercentMode() {
	a.mu.Lock()
	cur := EffectivePercentMode(a.cfg, a.winState, a.magpiePrefs)
	next := "used"
	if cur == "used" {
		next = "remaining"
	}
	a.winState.PercentOverride = next
	a.winState.OverrideAt = time.Now().UnixMilli()
	a.persistStateLocked()
	a.mu.Unlock()
	a.pushModel(false)
}

func (a *perchApp) setBarColorMode(mode string) {
	next := normalizeBarColorMode(mode)
	a.mu.Lock()
	a.winState.BarColorOverride = next
	a.winState.OverrideAt = time.Now().UnixMilli()
	a.persistStateLocked()
	a.mu.Unlock()
	a.pushModel(false)
}

func (a *perchApp) togglePrioritySort() {
	a.mu.Lock()
	a.winState.PrioritySort = !a.winState.PrioritySort
	a.persistStateLocked()
	a.mu.Unlock()
	a.pushModel(true)
}

func (a *perchApp) toggleResetTimeMode() {
	a.mu.Lock()
	a.winState.ResetTimeAbsolute = !a.winState.ResetTimeAbsolute
	a.persistStateLocked()
	a.mu.Unlock()
	a.pushModel(false)
}

func (a *perchApp) toggleExpandAccount(pin string) {
	a.mu.Lock()
	if a.expandedPin == pin {
		a.expandedPin = ""
	} else {
		a.expandedPin = pin
	}
	a.mu.Unlock()
	a.pushModel(true)
}

func (a *perchApp) selectFocusedAccount(pin string) {
	pin = strings.TrimSpace(pin)
	if pin == "" {
		return
	}
	a.mu.Lock()
	a.winState.FocusedPin = pin
	a.persistStateLocked()
	a.mu.Unlock()
	a.pushModel(true)
}

func (a *perchApp) setLocalOpacity(v float64) {
	if v < 0.30 {
		v = 0.30
	}
	if v > 1.0 {
		v = 1.0
	}
	a.mu.Lock()
	val := v
	a.winState.OpacityOverride = &val
	a.winState.OverrideAt = time.Now().UnixMilli()
	a.persistStateLocked()
	a.mu.Unlock()
	a.pushModel(false)
	a.emitEffectiveOptionsPatch()
}

func (a *perchApp) toggleLock() {
	a.mu.Lock()
	a.winState.Locked = !a.winState.Locked
	locked := a.winState.Locked
	a.persistStateLocked()
	a.mu.Unlock()
	if a.win != nil && !a.win.IsDestroyed() {
		a.win.SetMovable(!locked)
	}
	a.pushModel(false)
}

func (a *perchApp) triggerManualRefresh() {
	select {
	case a.manualRefresh <- struct{}{}:
	default:
	}
}

func (a *perchApp) triggerKeptRefresh() {
	select {
	case a.keptRefreshNow <- struct{}{}:
	default:
	}
}

func (a *perchApp) doFetch(live bool) {
	if a.fixturePath != "" {
		raw, err := os.ReadFile(a.fixturePath)
		if err == nil {
			var env quotasEnvelope
			if json.Unmarshal(raw, &env) == nil {
				now := time.Now()
				a.mu.Lock()
				a.stateRev++
				a.rawAccounts = env.Data
				a.connected = true
				a.refreshing = false
				a.updatedAt = now
				a.mu.Unlock()
				a.history.Record(env.Data, now)
				_ = WriteJSONAtomic(a.indexPath, BuildSanitizedIndex(env.Data, now))
				a.pushModel(true)
				return
			}
		}
		a.mu.Lock()
		a.connected = false
		a.refreshing = false
		a.mu.Unlock()
		a.pushModel(true)
		return
	}

	a.mu.Lock()
	if a.refreshing {
		a.mu.Unlock()
		return
	}
	a.refreshing = true
	client := a.client
	var providers []string
	if live {
		providers = DistinctProviders(a.rawAccounts)
	}
	a.mu.Unlock()

	if live {
		a.pushModel(false)
	}

	var (
		data []AccountQuota
		err  error
	)
	if live {
		data, err = client.RefreshLive(a.ctx, providers)
	} else {
		data, err = client.FetchKept(a.ctx)
	}

	now := time.Now()
	a.mu.Lock()
	a.refreshing = false
	if err != nil {
		wasConnected := a.connected
		a.connected = false
		if a.lastConnLogged == nil || *a.lastConnLogged {
			v := false
			a.lastConnLogged = &v
			fmt.Fprintf(os.Stderr, "[magpie-perch] gateway unreachable on 127.0.0.1:%d, will auto-reconnect\n", a.activePort)
		}
		a.mu.Unlock()
		a.pushModel(wasConnected)
		return
	}

	a.stateRev++
	wasOffline := !a.connected
	prevCount := len(a.rawAccounts)
	a.rawAccounts = data
	a.connected = true
	a.updatedAt = now
	if a.lastConnLogged == nil || !*a.lastConnLogged {
		v := true
		a.lastConnLogged = &v
		fmt.Fprintf(os.Stderr, "[magpie-perch] connected to Magpie on 127.0.0.1:%d (%d accounts)\n", a.activePort, len(data))
	}
	a.mu.Unlock()

	a.history.Record(data, now)
	a.history.FlushIfDue(now, historyMinFlushGap)
	_ = WriteJSONAtomic(a.indexPath, BuildSanitizedIndex(data, now))
	a.pushModel(wasOffline || prevCount != len(data))
	a.evaluateAlerts(data)
}

// evaluateAlerts compares the latest quotas against tracked threshold state and shows
// Windows desktop notifications for newly crossed windows.
func (a *perchApp) evaluateAlerts(accounts []AccountQuota) {
	a.mu.Lock()
	mode := OwnAlertMode(a.cfg.AlertMode)
	warnPct := a.cfg.WarnThresholdPct
	hidden := a.cfg.HiddenAccounts
	accountsForAlerts := accounts
	if a.cfg.AccountsFollow {
		accountsForAlerts = FilterAndSortAccountsByProvider(accounts, a.magpiePrefs.PanelUsageHidden, nil)
		hidden = nil
	}
	prev := a.alertStates
	lang := resolvedPrefsLang(a.magpiePrefs)
	next, alerts := EvaluateQuotaAlerts(prev, accountsForAlerts, hidden, warnPct, mode, lang)
	a.alertStates = next
	resetNext, resetAlerts := EvaluateResetAlerts(a.resetStates, accountsForAlerts, hidden, lang, time.Now())
	a.resetStates = resetNext
	a.mu.Unlock()

	for _, ra := range resetAlerts {
		alert := ra
		mygo.RunOnMain(func() { a.showNotchResetAlert(alert) })
	}

	for _, al := range alerts {
		alert := al
		go func() {
			n := mygo.NewNotification(mygo.NotificationOptions{
				ID:    alert.Key,
				Title: alert.Title,
				Body:  alert.Body,
				Level: mygo.NotificationActive,
			})
			if err := n.Show(); err != nil {
				fmt.Fprintf(os.Stderr, "[magpie-perch] notification failed: %v\n", err)
			}
		}()
	}
}

func fileStamp(path string) string {
	if strings.TrimSpace(path) == "" {
		return ""
	}
	st, err := os.Stat(path)
	if err != nil {
		return ""
	}
	return strconv.FormatInt(st.Size(), 10) + ":" + strconv.FormatInt(st.ModTime().UnixNano(), 10)
}

func (a *perchApp) reloadConfigIfChanged() {
	stamp := fileStamp(a.configPath)
	if a.cfgFileChecked && stamp == a.cfgFileKey {
		return
	}
	a.cfgFileChecked = true
	a.cfgFileKey = stamp
	if stamp == "" {
		return
	}
	cfg, digest, ok := LoadConfig(a.configPath)
	if !ok || digest == "" {
		return
	}
	a.mu.Lock()
	if digest == a.cfgDigest {
		a.mu.Unlock()
		return
	}
	if isHudStyle(a.styleFlag) {
		cfg.Style = normalizeStyleName(a.styleFlag)
	}
	if a.barColorFlag == "status" || a.barColorFlag == "provider" {
		cfg.BarColorMode = a.barColorFlag
	}
	oldCfg := a.cfg
	oldPort := a.activePort
	oldSurface := EffectiveSurface(oldCfg, a.winState)
	oldTaskbarMode := EffectiveTaskbarMode(oldCfg, a.winState)
	oldTheme := a.effectiveTheme()
	a.stateRev++
	a.cfg = cfg
	newTheme := a.effectiveTheme()
	a.iconSet = newProviderIconSet(cfg.ProviderIconMode, cfg.ProviderLogos)
	a.cfgDigest = digest
	newSurface := EffectiveSurface(cfg, a.winState)
	newTaskbarMode := EffectiveTaskbarMode(cfg, a.winState)
	newPort := resolvePort(a.portFlag, cfg.Port)
	portChanged := newPort != oldPort
	if portChanged {
		a.activePort = newPort
		a.client = NewQuotasClient(newPort, a.logger)
	}
	a.mu.Unlock()

	if newTheme != oldTheme {
		mygo.Theme.SetSource(themeSourceFor(newTheme))
	}
	a.applyWindowConfig(oldCfg, cfg)
	if !a.applySurfaceConfig(oldSurface, newSurface) {
		a.applyTaskbarConfig(oldTaskbarMode, newTaskbarMode)
	}
	a.applyNotchConfig(oldCfg, cfg)
	a.pushModel(true)
	if portChanged {
		a.triggerKeptRefresh()
	}
}

// reloadMagpiePrefsIfChanged re-reads Magpie's settings.json and applies language/theme/accent changes live.
func (a *perchApp) reloadMagpiePrefsIfChanged() {
	stamp := magpiePrefsFileStamp(os.Getenv, os.UserHomeDir)
	if a.prefsChecked && stamp == a.prefsFileKey {
		return
	}
	a.prefsChecked = true
	a.prefsFileKey = stamp
	prefs := LoadMagpiePrefs(os.Getenv, os.UserHomeDir)
	if a.themeFlag == "light" || a.themeFlag == "dark" {
		prefs.Theme = a.themeFlag
	}
	a.mu.Lock()
	if prefs.sameAs(a.magpiePrefs) {
		a.mu.Unlock()
		return
	}
	oldTheme := a.effectiveTheme()
	oldLang := resolvedPrefsLang(a.magpiePrefs)
	a.stateRev++
	a.magpiePrefs = prefs
	newTheme := a.effectiveTheme()
	newLang := resolvedPrefsLang(prefs)
	a.mu.Unlock()

	if newTheme != oldTheme {
		mygo.Theme.SetSource(themeSourceFor(newTheme))
	}
	setUIFontFamily(prefs.UIFontFamily)
	if newLang != oldLang {
		mygo.RunOnMain(a.updateTrayLabels)
	}
	a.pushModel(true)
}

// effectiveTheme resolves the active theme: test flag, then the Perch theme
// setting, falling back to Magpie's own theme preference.
func (a *perchApp) effectiveTheme() string {
	return resolveTheme(a.themeFlag, a.cfg.Theme, a.magpiePrefs.Theme)
}

func resolveTheme(flagTheme, cfgTheme, magpieTheme string) string {
	if flagTheme == "light" || flagTheme == "dark" {
		return flagTheme
	}
	if cfgTheme == "light" || cfgTheme == "dark" {
		return cfgTheme
	}
	return magpieTheme
}

func themeSourceFor(theme string) mygo.ThemeSource {
	switch theme {
	case "light":
		return mygo.ThemeLight
	case "dark":
		return mygo.ThemeDark
	default:
		return mygo.ThemeSystem
	}
}

// applyWindowConfig applies imperative window options (always-on-top, corner preset) after a hot reload.
func (a *perchApp) applyWindowConfig(oldCfg, newCfg Config) {
	if oldCfg.AlwaysOnTop != newCfg.AlwaysOnTop {
		top := newCfg.AlwaysOnTop
		mygo.RunOnMain(func() {
			if a.win != nil && !a.win.IsDestroyed() {
				a.win.SetAlwaysOnTop(top)
			}
			if a.notch != nil && a.notch.win != nil && !a.notch.win.IsDestroyed() {
				a.notch.win.SetAlwaysOnTop(top)
			}
			if a.calendarWin != nil && !a.calendarWin.IsDestroyed() {
				a.calendarWin.SetAlwaysOnTop(top)
			}
		})
	}

	a.mu.Lock()
	preset := newCfg.PositionPreset
	curApplied := a.winState.AppliedPreset
	if preset == "free" {
		if curApplied != "" {
			a.winState.AppliedPreset = ""
			a.persistStateLocked()
		}
		a.mu.Unlock()
		return
	}
	if preset == curApplied {
		a.mu.Unlock()
		return
	}
	a.mu.Unlock()

	mygo.RunOnMain(func() {
		if a.win == nil || a.win.IsDestroyed() {
			return
		}
		b := a.win.Bounds()
		x, y, ok := a.presetPosition(preset, b.Width, b.Height)
		if !ok {
			return
		}
		a.suppressMv.Store(true)
		a.win.SetPosition(x, y)
		a.suppressMv.Store(false)
		a.mu.Lock()
		a.winState.HasPosition = true
		a.winState.X = x
		a.winState.Y = y
		a.winState.AppliedPreset = preset
		a.persistStateLocked()
		a.mu.Unlock()
	})
}

// snapHudToCorner moves the free HUD to a primary-screen corner. It is a
// one-time tray action; dragging the HUD afterwards keeps the new position.
func (a *perchApp) snapHudToCorner(preset string) {
	if preset != "top-right" && preset != "top-left" && preset != "bottom-right" && preset != "bottom-left" {
		return
	}
	mygo.RunOnMain(func() {
		if a.win == nil || a.win.IsDestroyed() {
			return
		}
		b := a.win.Bounds()
		x, y, ok := a.presetPosition(preset, b.Width, b.Height)
		if !ok {
			return
		}
		a.suppressMv.Store(true)
		a.win.SetPosition(x, y)
		a.suppressMv.Store(false)
		a.mu.Lock()
		a.winState.HasPosition = true
		a.winState.X = x
		a.winState.Y = y
		a.winState.AppliedPreset = preset
		a.persistStateLocked()
		a.mu.Unlock()
	})
}

func (a *perchApp) runBackgroundLoop() {
	// Immediate initial cached read
	a.doFetch(false)

	offlineBackoff := 3 * time.Second
	nextPollAt := time.Now().Add(a.nextPollDelay(&offlineBackoff))

	lastMono := time.Now()
	lastWall := time.Now().Round(0) // strip monotonic reading for sleep skew detection

	heartbeat := time.NewTicker(1500 * time.Millisecond)
	clockTick := time.NewTicker(30 * time.Second)
	defer heartbeat.Stop()
	defer clockTick.Stop()

	for {
		select {
		case <-a.ctx.Done():
			return

		case <-a.manualRefresh:
			a.doFetch(true)
			nextPollAt = time.Now().Add(a.nextPollDelay(&offlineBackoff))

		case <-a.keptRefreshNow:
			a.doFetch(false)
			nextPollAt = time.Now().Add(a.nextPollDelay(&offlineBackoff))

		case <-clockTick.C:
			// Keep reset countdowns ("↻ 59m") and tray tooltip fresh even between API polls.
			a.pushModel(false)

		case <-heartbeat.C:
			// 1. Hot-reload declarative config.json and Magpie's own settings.json preferences.
			a.reloadConfigIfChanged()
			a.reloadMagpiePrefsIfChanged()

			// 2. Sleep/resume detection: wall-clock jump > 5s beyond monotonic elapsed.
			nowMono := time.Now()
			nowWall := time.Now().Round(0)
			monoDelta := nowMono.Sub(lastMono)
			wallDelta := nowWall.Sub(lastWall)
			lastMono, lastWall = nowMono, nowWall
			if wallDelta-monoDelta > 5*time.Second {
				a.doFetch(false)
				nextPollAt = time.Now().Add(a.nextPollDelay(&offlineBackoff))
				continue
			}

			// 3. Routine poll (ALWAYS ?kept=1) or gentle offline reconnect.
			if nowMono.After(nextPollAt) {
				a.doFetch(false)
				nextPollAt = time.Now().Add(a.nextPollDelay(&offlineBackoff))
			}
		}
	}
}

func (a *perchApp) nextPollDelay(offlineBackoff *time.Duration) time.Duration {
	a.mu.Lock()
	connected := a.connected
	intervalSec := a.cfg.RefreshIntervalSec
	prefs := a.magpiePrefs
	a.mu.Unlock()

	if connected {
		*offlineBackoff = 3 * time.Second
		return time.Duration(ResolveRefreshInterval(intervalSec, prefs)) * time.Second
	}
	d := *offlineBackoff
	next := d + 2*time.Second
	if next > 10*time.Second {
		next = 10 * time.Second
	}
	*offlineBackoff = next
	return d
}

func (a *perchApp) requestRestart() {
	a.restarting.Store(true)
	a.shutdown()
}

func (a *perchApp) shutdown() {
	if !a.quitting.CompareAndSwap(false, true) {
		return
	}
	a.cancel()
	resetBackdropSampler()
	a.history.Flush()
	mygo.RunOnMain(func() {
		a.stopTaskbar()
		if a.tray != nil {
			a.tray.Destroy()
			a.tray = nil
		}
		mygo.App.Quit()
	})
}

const (
	exitAnotherInstance = 3
	exitRestart         = 4
)

func main() {
	stateDir := flag.String("state-dir", "", "persistent state directory (default %LOCALAPPDATA%/magpie-perch)")
	configPath := flag.String("config", "", "path to declarative config.json")
	logPath := flag.String("log-requests", "", "path to JSONL HTTP request log")
	fixturePath := flag.String("fixture", "", "offline quotas fixture JSON path")
	portFlag := flag.Int("port", 0, "override Magpie gateway port")
	styleFlag := flag.String("style", "", "override initial style: glass | rings | numbers | tabs")
	tabFlag := flag.String("tab", "", "optional account pin to focus in tabs style (or 'first')")
	barColorFlag := flag.String("bar-colors", "", "override bar color mode: status | provider")
	themeFlag := flag.String("theme", "", "override UI theme: dark | light")
	expandFlag := flag.String("expand", "", "optional account pin to start expanded (or 'first')")
	stdinEOFExit := flag.Bool("stdin-eof-exit", false, "exit gracefully when stdin closes (used by plugin shell)")
	probeOut := flag.String("probe-out", "", "optional diagnostic Win32 probe output JSON path")
	captureOut := flag.String("capture-out", "", "optional CapturePage PNG output path")
	notchOpen := flag.Int("notch-open", -1, "optional notch ring index to force hover/card open for testing")
	taskbarOpen := flag.Int("taskbar-open", -1, "optional taskbar ring index to force hover/card open for testing")
	calendarOpen := flag.Bool("calendar-open", false, "optional open the reset-calendar window for testing")
	autoExitSec := flag.Float64("auto-exit", 0, "optional auto-exit timer in seconds for testing")
	flag.Parse()

	resolvedStateDir := strings.TrimSpace(*stateDir)
	if resolvedStateDir == "" {
		resolvedStateDir = DefaultStateDir()
	}

	lock, ok := acquireSingleInstance(resolvedStateDir)
	if !ok {
		// Distinct non-zero code: another instance owns this state dir, so the supervisor retries later
		// instead of mistaking this for a user-requested Quit (which exits 0).
		os.Exit(exitAnotherInstance)
	}
	defer lock.Release()

	app := newPerchApp(
		resolvedStateDir,
		strings.TrimSpace(*configPath),
		strings.TrimSpace(*logPath),
		strings.TrimSpace(*fixturePath),
		*portFlag,
		strings.ToLower(strings.TrimSpace(*styleFlag)),
		strings.ToLower(strings.TrimSpace(*barColorFlag)),
		strings.ToLower(strings.TrimSpace(*themeFlag)),
	)

	mygo.Theme.SetSource(themeSourceFor(app.effectiveTheme()))
	mygo.App.SetActivationPolicy(mygo.ActivationPolicyAccessory)

	mygo.App.OnWindowAllClosed(func() {})
	mygo.App.OnBeforeQuit(func(*mygo.QuitEvent) {
		app.quitting.Store(true)
		app.cancel()
		resetBackdropSampler()
		app.history.Flush()
	})

	mygo.App.WhenReady(func() {
		lang := app.currentLang()
		tray, err := mygo.NewTray(mygo.TrayOptions{
			ID:             "magpie-perch",
			Icon:           makeTrayIconPNG(),
			IconIsTemplate: true,
			ToolTip:        tr(lang, "栖木 · 正在连接 Magpie…", "Perch · Connecting to Magpie…"),
		})
		if err == nil {
			app.tray = tray
		}

		app.createWindow()
		app.syncEffectiveOptionsOnStartup()

		// Re-clamp window position whenever monitors are added/removed or DPI changes.
		mygo.Screen.OnDisplaysChanged(func() {
			notchInvalidateDisplays()
			resetBackdropSampler()
			if app.taskbarActive() {
				return
			}
			if app.isDocked() {
				if app.notch != nil {
					app.notch.hasLastBnds = false
				}
				app.applyNotch()
				return
			}
			if app.win == nil || app.win.IsDestroyed() {
				return
			}
			b := app.win.Bounds()
			nx, ny := app.clampOnCurrentDisplays(true, b.X, b.Y, b.Width, b.Height)
			if nx != b.X || ny != b.Y {
				app.suppressMv.Store(true)
				app.win.SetPosition(nx, ny)
				app.suppressMv.Store(false)
				app.schedulePositionSave(nx, ny, false)
			}
		})

		app.startNotchPoller()
		app.startTaskbar()
		go app.runBackgroundLoop()

		if *stdinEOFExit {
			go func() {
				sc := bufio.NewScanner(os.Stdin)
				for sc.Scan() {
					rawFields := strings.Fields(sc.Text())
					if len(rawFields) == 0 {
						continue
					}
					cmd := strings.ToLower(rawFields[0])
					arg := ""
					if len(rawFields) > 1 {
						arg = rawFields[1]
					}
					switch cmd {
					case "refresh":
						app.triggerManualRefresh()
					case "restart":
						app.requestRestart()
						return
					case "quit", "exit":
						app.shutdown()
						return
					case "hide":
						app.handleAccountAction(AccountAction{Kind: actionHide, Key: arg})
					case "show":
						app.handleAccountAction(AccountAction{Kind: actionShow, Key: arg})
					case "moveup":
						app.handleAccountAction(AccountAction{Kind: actionMoveUp, Key: arg})
					case "movedown":
						app.handleAccountAction(AccountAction{Kind: actionMoveDown, Key: arg})
					case "showall":
						app.handleAccountAction(AccountAction{Kind: actionShowAll})
					case "resetorder":
						app.handleAccountAction(AccountAction{Kind: actionResetOrder})
					case "follow":
						kind := actionFollowOn
						lowerArg := strings.ToLower(arg)
						if lowerArg == "off" || lowerArg == "false" || lowerArg == "0" {
							kind = actionFollowOff
						}
						app.handleAccountAction(AccountAction{Kind: kind})
					}
				}
				app.shutdown()
			}()
		}

		if *tabFlag != "" {
			tab := strings.TrimSpace(*tabFlag)
			go func() {
				time.Sleep(550 * time.Millisecond)
				app.mu.Lock()
				vis := app.visibleAccountsLocked()
				if tab == "first" && len(vis) > 0 {
					app.winState.FocusedPin = vis[0].StableKey()
				} else {
					app.winState.FocusedPin = tab
				}
				app.mu.Unlock()
				app.pushModel(true)
			}()
		}

		if *expandFlag != "" {
			exp := strings.TrimSpace(*expandFlag)
			go func() {
				time.Sleep(550 * time.Millisecond)
				app.mu.Lock()
				vis := app.visibleAccountsLocked()
				if exp == "first" && len(vis) > 0 {
					app.expandedPin = vis[0].StableKey()
				} else {
					app.expandedPin = exp
				}
				app.mu.Unlock()
				app.pushModel(true)
			}()
		}

		if *notchOpen >= 0 {
			openIdx := *notchOpen
			go func() {
				time.Sleep(900 * time.Millisecond)
				mygo.RunOnMain(func() {
					if app.notch == nil {
						return
					}
					app.notch.setFolded(false, false, time.Now())
					app.notch.Hover = openIdx
					app.notch.CardVisible = true
					app.notch.cardHover = -2
					app.notch.FoldHoldTill = time.Now().Add(30 * time.Second)
					app.applyNotch()
				})
			}()
		}

		if *taskbarOpen >= 0 {
			openIdx := *taskbarOpen
			go func() {
				deadline := time.Now().Add(5 * time.Second)
				for time.Now().Before(deadline) {
					ready := false
					mygo.RunOnMain(func() {
						if app.taskbarReadyForOpen(openIdx) {
							app.forceTaskbarOpen(openIdx)
							ready = app.taskbarCardOpen()
						}
					})
					if ready {
						return
					}
					time.Sleep(100 * time.Millisecond)
				}
			}()
		}

		if *calendarOpen {
			go func() {
				time.Sleep(700 * time.Millisecond)
				app.toggleCalendar()
			}()
		}

		if *probeOut != "" || *captureOut != "" {
			go func() {
				time.Sleep(1400 * time.Millisecond)
				deadline := time.Now().Add(5 * time.Second)
				for {
					done := false
					mygo.RunOnMain(func() {
						app.mu.Lock()
						m := app.snapshotModelLocked(time.Now())
						app.mu.Unlock()
						if app.taskbarActive() {
							cardPath := ""
							if *captureOut != "" && *taskbarOpen >= 0 {
								cardPath = strings.TrimSuffix(*captureOut, filepath.Ext(*captureOut)) + "-card.png"
							}
							if *probeOut != "" {
								payload := map[string]any{
									"platform":    runtime.GOOS + "/" + runtime.GOARCH,
									"surface":     m.Surface,
									"docked":      app.isDocked(),
									"connected":   m.Connected,
									"accounts":    len(m.Accounts),
									"style":       m.Style,
									"gatewayPort": m.GatewayPort,
									"trayCreated": app.tray != nil,
									"taskbar":     app.taskbarProbe(),
								}
								_ = WriteJSONAtomic(*probeOut, payload)
							}
							if *captureOut == "" {
								done = app.taskbarProbe() != nil
								return
							}
							if err := app.captureTaskbarFiles(*captureOut, cardPath); err == nil {
								if *taskbarOpen < 0 || (cardPath != "" && fileReady(cardPath)) {
									done = true
								}
							}
							return
						}
						target := app.win
						if app.calendarWin != nil && !app.calendarWin.IsDestroyed() && app.calendarWin.IsVisible() {
							target = app.calendarWin
						} else if app.isDocked() && app.notch != nil && app.notch.win != nil && !app.notch.win.IsDestroyed() {
							target = app.notch.win
						}
						if target == nil || target.IsDestroyed() {
							return
						}
						if *probeOut != "" {
							p := probeWindow(target.NativeHandle())
							payload := map[string]any{
								"platform":    runtime.GOOS + "/" + runtime.GOARCH,
								"win32":       p,
								"bounds":      target.Bounds(),
								"surface":     m.Surface,
								"docked":      app.isDocked(),
								"connected":   m.Connected,
								"accounts":    len(m.Accounts),
								"style":       m.Style,
								"gatewayPort": m.GatewayPort,
								"trayCreated": app.tray != nil,
							}
							_ = WriteJSONAtomic(*probeOut, payload)
						}
						if *captureOut != "" {
							if pngBytes, err := target.CapturePage(); err == nil && len(pngBytes) > 0 {
								if err := os.WriteFile(*captureOut, pngBytes, 0o644); err == nil {
									done = true
								}
							}
						} else {
							done = true
						}
					})
					if done {
						if *probeOut != "" && *captureOut == "" {
							go func() {
								t := time.NewTicker(time.Second)
								defer t.Stop()
								for {
									select {
									case <-app.ctx.Done():
										return
									case <-t.C:
										mygo.RunOnMain(func() {
											if !app.taskbarActive() {
												return
											}
											app.mu.Lock()
											m := app.snapshotModelLocked(time.Now())
											app.mu.Unlock()
											payload := map[string]any{
												"platform":    runtime.GOOS + "/" + runtime.GOARCH,
												"surface":     m.Surface,
												"docked":      app.isDocked(),
												"connected":   m.Connected,
												"accounts":    len(m.Accounts),
												"style":       m.Style,
												"gatewayPort": m.GatewayPort,
												"trayCreated": app.tray != nil,
												"taskbar":     app.taskbarProbe(),
											}
											_ = WriteJSONAtomic(*probeOut, payload)
										})
									}
								}
							}()
						}
						if *captureOut != "" && *autoExitSec > 0 {
							go app.shutdown()
						}
						return
					}
					if time.Now().After(deadline) {
						return
					}
					time.Sleep(150 * time.Millisecond)
				}
			}()
		}

		if *autoExitSec > 0 {
			go func() {
				time.Sleep(time.Duration(*autoExitSec * float64(time.Second)))
				app.shutdown()
			}()
		}
	})

	if err := mygo.App.Run(); err != nil {
		fmt.Fprintf(os.Stderr, "[magpie-perch] fatal: %v\n", err)
		os.Exit(1)
	}
	if app.restarting.Load() {
		lock.Release()
		if *stdinEOFExit {
			// The plugin supervisor relaunches the helper; a self-spawn here would race its mutex.
			os.Exit(exitRestart)
		}
		if err := relaunchHelper(); err != nil {
			fmt.Fprintf(os.Stderr, "[magpie-perch] restart failed: %v\n", err)
			os.Exit(1)
		}
	}
}

func fileReady(path string) bool {
	st, err := os.Stat(path)
	return err == nil && st.Size() > 0
}
