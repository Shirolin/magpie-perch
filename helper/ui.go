package main

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	glassWindowWidth   = 328
	ringsWindowWidth   = 358
	numbersWindowWidth = 288
	tabsWindowWidth    = 336
	offlineWindowWidth = 272
	maxWindowHeight    = 760
	winCornerRadius    = 10
)

// RenderModel is an immutable UI snapshot fed into reactive signals so every change
// re-renders cleanly on the main thread without partial-state races.
type RenderModel struct {
	Style              string // "glass" | "rings" | "numbers" | "tabs"
	Surface            string // "hud" | "notch" | "taskbar"
	TaskbarMode        string // "left" | "right" while Surface is "taskbar"
	BarColorMode       string // "status" | "provider"
	Opacity            float64
	WarnThresholdPct   int
	PercentMode        string // effective: "remaining" | "used"
	Lang               string // resolved UI language: "zh" | "en"
	Accent             string // Magpie accent "#rrggbb", or "" for default
	ShowHeader         bool
	ShowResetCountdown bool
	ShowPlanBadge      bool
	ShowPaceMarks      bool
	ShowSparkline      bool
	PrioritySort       bool
	ResetTimeAbsolute  bool
	ExpandedPin        string
	SelectedPin        string
	Locked             bool
	Connected          bool
	Refreshing         bool
	GatewayPort        int
	UpdatedAt          time.Time
	Now                time.Time
	Accounts           []AccountQuota
	History            map[string][]HistoryPoint
	ProviderIconMode   string
	ProviderIcons      *ProviderIconSet
	AccountsFollow     bool
	AccountEntries     []AccountMenuEntry
}

func primaryLimitForStyle(style string) int {
	if style == "numbers" {
		return 3
	}
	return 4
}

func tabsPerRow(n int) int {
	if n <= 0 {
		return 1
	}
	if n <= 4 {
		return n
	}
	return 3
}

func selectedPinFor(accounts []AccountQuota, pin string) string {
	_, key := ResolveSelectedAccount(accounts, pin)
	return key
}

// ResolveSelectedAccount picks the focused tabs-mode account: remembered pin, else last-routed, else first visible.
func ResolveSelectedAccount(accounts []AccountQuota, pin string) (AccountQuota, string) {
	if len(accounts) == 0 {
		return AccountQuota{}, ""
	}
	if pin != "" {
		for _, a := range accounts {
			if a.StableKey() == pin {
				return a, pin
			}
		}
	}
	for _, a := range accounts {
		if a.Last {
			return a, a.StableKey()
		}
	}
	return accounts[0], accounts[0].StableKey()
}

func showsCollapsedRingVerdict(pace WindowPace, showPace bool, stale bool) bool {
	if !showPace || stale || !pace.HasPace {
		return false
	}
	return pace.Zone == PaceHot || pace.Zone == PaceWarning || pace.Zone == PaceSurplus
}

func detailDrawerHeight(a AccountQuota, m RenderModel) int {
	h := 16 // top hairline + padding
	if a.DisplayTitle() != a.CompactDisplayTitle() {
		h += 15
	}
	if strings.TrimSpace(a.Error) != "" {
		h += 16
	}
	if _, pace, ok := MostUrgentWindow(a, m.Now, m.WarnThresholdPct); ok && pace.HasPace {
		h += 48 // 2-col header + 30px chart + gaps
	}
	if _, _, _, ok := FindMonthlyDailyTarget(a, m.Now); ok {
		h += 17
	}
	if FormatAccountCostSummary(a, m.Lang) != "" {
		h += 17
	}
	sec := SecondaryWindows(a, primaryLimitForStyle(m.Style))
	if len(sec) > 0 {
		h += len(sec)*17 + 4
	}
	if hasAccountMetaLine(a, m.Now) {
		h += 16
	}
	if h < 42 {
		h = 42
	}
	return h
}

func hasAccountMetaLine(a AccountQuota, now time.Time) bool {
	if MaskIdentifier(a.User) != "" || strings.TrimSpace(a.LastServedAt) != "" {
		return true
	}
	if a.Resets != nil && a.Resets.Total() > 0 {
		return true
	}
	if t, ok := ParseRFC3339(a.SignInEnds); ok && t.Sub(now) <= 7*24*time.Hour {
		return true
	}
	return false
}

// ComputeWindowSize estimates a snug window size (DIPs) that never clips account cards
// and keeps top and bottom margins balanced across all 3 styles.
func ComputeWindowSize(m RenderModel) (int, int) {
	headerH := 0
	if m.ShowHeader {
		headerH = 26 // 18px header + 8px gap
	}
	if !m.Connected {
		return offlineWindowWidth, 102 + headerH
	}
	width := glassWindowWidth
	switch m.Style {
	case "numbers":
		width = numbersWindowWidth
	case "rings":
		width = ringsWindowWidth
	case "tabs":
		width = tabsWindowWidth
	}
	if len(m.Accounts) == 0 {
		return width, 64 + headerH
	}

	if m.Style == "tabs" {
		// Top pad 10 + bottom pad 10; header and tab strip sit above one spacious card.
		h := 20 + headerH
		n := len(m.Accounts)
		per := tabsPerRow(n)
		rows := (n + per - 1) / per
		h += rows * 24
		if rows > 1 {
			h += (rows - 1) * 4
		}
		h += 8
		a, _ := ResolveSelectedAccount(m.Accounts, m.SelectedPin)
		h += tabsAccountCardHeight(a, m)
		return tabsWindowWidth, clampInt(h, 96+headerH, maxWindowHeight)
	}

	if m.Style == "numbers" {
		// Calibrated so optical bottom inset matches optical top inset (~13.7 DIP) across any row count.
		numHeaderH := 0
		if m.ShowHeader {
			numHeaderH = 23 // ~15px header + 8px gap
		}
		h := 20 + numHeaderH
		for i, a := range m.Accounts {
			if i > 0 {
				h += 1 // actual 1px hairline divider (Gap=0)
			}
			rowH := 29 // Padding(4.5) + Border(1) + micro-meter
			if a.Kind == "balance" && strings.TrimSpace(a.Balance) != "" {
				rowH = 26
			} else if len(PrimaryWindows(a, 3)) == 0 {
				rowH = 26
			}
			h += rowH
			if m.ExpandedPin != "" && a.StableKey() == m.ExpandedPin {
				h += detailDrawerHeight(a, m) - 18
			}
		}
		return numbersWindowWidth, clampInt(h, 52+numHeaderH, maxWindowHeight)
	}

	if m.Style == "rings" {
		h := 22 + headerH
		for i, a := range m.Accounts {
			if i > 0 {
				h += 7
			}
			expanded := m.ExpandedPin != "" && a.StableKey() == m.ExpandedPin
			stale := a.StaleTimestamp() != ""
			wins := PrimaryWindows(a, 4)
			urgentW, urgentPace, hasUrgent := MostUrgentWindow(a, m.Now, m.WarnThresholdPct)

			cardH := 61 // quiet compact ring card: pad(16) + 2 left rows / 39px ring + label
			if a.Error != "" || (len(wins) == 0 && strings.TrimSpace(a.Balance) != "") {
				cardH = 52
			} else if showsCollapsedRingVerdict(urgentPace, m.ShowPaceMarks, stale) || stale {
				cardH += 16
			}
			if AccountSubtitle(a, m.Accounts) != "" {
				cardH += 14
			}
			if !expanded && m.ShowSparkline && hasUrgent && urgentPace.HasPace && urgentW.Name != "" {
				cardH += 23
			}
			if expanded {
				cardH += detailDrawerHeight(a, m)
			}
			h += cardH
		}
		return ringsWindowWidth, clampInt(h, 76+headerH, maxWindowHeight)
	}

	// Glass style
	h := 22 + headerH
	for i, a := range m.Accounts {
		if i > 0 {
			h += 7
		}
		cardH := 33 // Padding(8,10) + title line
		switch {
		case a.Error != "":
			cardH += 19
		case a.Kind == "balance" && strings.TrimSpace(a.Balance) != "":
			wins := PrimaryWindows(a, 2)
			cardH += len(wins) * 19
			if len(a.BalanceSplit) > 0 && strings.TrimSpace(a.BalanceSplit[0].Label) != "" {
				cardH += 17
			}
		default:
			cardH += len(PrimaryWindows(a, 4)) * 19
		}
		if m.ExpandedPin != "" && a.StableKey() == m.ExpandedPin {
			cardH += detailDrawerHeight(a, m)
		}
		h += cardH
	}
	return glassWindowWidth, clampInt(h, 76+headerH, maxWindowHeight)
}

func clampInt(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func providerAccentColor(provider string) s.Color {
	light, dark := providerAccentPalette(provider)
	return s.LightDark(
		s.RGB(light[0], light[1], light[2]),
		s.RGB(dark[0], dark[1], dark[2]),
	)
}

// balanceValueColor keeps positive balances in crisp calm primary ink and zero balances
// muted gray so "$0.00" never reads as healthy and "$12.40" doesn't shout neon green.
func balanceValueColor(balance string) s.Color {
	numeric := strings.TrimSpace(balance)
	numeric = strings.TrimLeft(numeric, "$¥€£₩ ")
	numeric = strings.ReplaceAll(numeric, ",", "")
	if v, err := strconv.ParseFloat(numeric, 64); err == nil && v <= 0 {
		return mutedInkColor()
	}
	return primaryInkColor()
}

func accentColor(hex string) s.Color {
	if r, g, b, ok := parseHexRGB(hex); ok {
		return s.RGB(r, g, b)
	}
	return s.RGB(42, 158, 138) // calm default teal accent
}

func accentTintColor(hex string) s.Color {
	if r, g, b, ok := parseHexRGB(hex); ok {
		return s.LightDark(s.RGBA(r, g, b, 0.13), s.RGBA(r, g, b, 0.20))
	}
	return s.LightDark(s.RGBA(42, 158, 138, 0.13), s.RGBA(42, 158, 138, 0.20))
}

func accentBorderColor(hex string) s.Color {
	r, g, b, ok := parseHexRGB(hex)
	if !ok {
		return s.LightDark(s.RGBA(15, 23, 42, 0.12), s.RGBA(255, 255, 255, 0.10))
	}
	return s.LightDark(s.RGBA(r, g, b, 0.14), s.RGBA(r, g, b, 0.18))
}

func hudMaterialActive() bool {
	ctx := ui.Current()
	if ctx == nil {
		return true
	}
	return ctx.Vibrancy().Get()
}

// glassVeilColor maps user opacity slider (0.30..1.00) to the background veil alpha
// painted over the system material while keeping window-level Opacity = 1.0.
// When MyGo reports no vibrancy (Linux, or transparency turned off), the veil
// becomes nearly opaque so text stays readable.
func glassVeilColor(styleMode string, opacity float64) s.Color {
	t := float32((opacity - 0.30) / 0.70)
	if t < 0 {
		t = 0
	}
	if t > 1 {
		t = 1
	}
	if !hudMaterialActive() {
		if styleMode == "numbers" {
			return s.LightDark(
				s.RGBA(246, 248, 252, 0.94+0.05*t),
				s.RGBA(16, 19, 26, 0.90+0.08*t),
			)
		}
		return s.LightDark(
			s.RGBA(244, 247, 251, 0.94+0.05*t),
			s.RGBA(16, 19, 26, 0.90+0.08*t),
		)
	}
	if styleMode == "numbers" {
		return s.LightDark(
			s.RGBA(246, 248, 252, 0.44+0.52*t),
			s.RGBA(16, 19, 26, 0.42+0.48*t),
		)
	}
	return s.LightDark(
		s.RGBA(244, 247, 251, 0.38+0.57*t),
		s.RGBA(16, 19, 26, 0.34+0.48*t),
	)
}

type uiCallbacks struct {
	OnRefresh           func()
	OnSetStyle          func(string)
	OnSetBarColorMode   func(string)
	OnSetOpacity        func(float64)
	OnTogglePercentMode func()
	OnTogglePriority    func()
	OnToggleResetTime   func()
	OnToggleExpand      func(string)
	OnSelectAccount     func(string)
	OnToggleLock        func()
	OnHide              func()
	OnRestart           func()
	OnQuit              func()
	OnAccountAction     func(AccountAction)
	OnSetSurface        func(string)
	OnOpenCalendar      func()
	OnOpenSettings      func()
}

func buildAccountsMenu(menu *ui.Menu, m RenderModel, cb uiCallbacks) {
	followAction := actionFollowOn
	if m.AccountsFollow {
		followAction = actionFollowOff
	}
	menu.Item(tr(m.Lang, "账号显隐与排序跟随 Magpie", "Account list follows Magpie")).
		Subtitle(tr(m.Lang, "在 HUD 或托盘手动调整会自动关闭", "Manual changes from the HUD or tray turn this off")).
		Checked(m.AccountsFollow).
		OnClick(func() { cb.OnAccountAction(AccountAction{Kind: followAction}) })
	menu.Separator()
	for _, rawEntry := range m.AccountEntries {
		entry := rawEntry
		kind := actionHide
		if !entry.Visible {
			kind = actionShow
		}
		menu.Item(entry.Title).
			Checked(entry.Visible).
			OnClick(func() { cb.OnAccountAction(AccountAction{Kind: kind, Key: entry.Key}) })
	}
	if len(m.AccountEntries) > 0 {
		menu.Separator()
	}
	menu.Item(tr(m.Lang, "显示全部账号", "Show all accounts")).
		OnClick(func() { cb.OnAccountAction(AccountAction{Kind: actionShowAll}) })
	menu.Item(tr(m.Lang, "重置账号顺序", "Reset account order")).
		OnClick(func() { cb.OnAccountAction(AccountAction{Kind: actionResetOrder}) })
}

func buildAccountCardMenu(menu *ui.Menu, m RenderModel, cb uiCallbacks, a AccountQuota, idx, total int) {
	key := a.StableKey()
	title := a.DisplayTitle()
	expandLabel := tr(m.Lang, "展开详情", "Show details")
	if m.ExpandedPin == key {
		expandLabel = tr(m.Lang, "收起详情", "Hide details")
	}
	menu.Item(expandLabel).OnClick(func() { cb.OnToggleExpand(key) })
	menu.Separator()
	menu.Item(tr(m.Lang, "隐藏「"+title+"」", "Hide \""+title+"\"")).
		OnClick(func() { cb.OnAccountAction(AccountAction{Kind: actionHide, Key: key}) })
	menu.Item(tr(m.Lang, "上移", "Move up")).
		Disabled(idx <= 0).
		OnClick(func() { cb.OnAccountAction(AccountAction{Kind: actionMoveUp, Key: key}) })
	menu.Item(tr(m.Lang, "下移", "Move down")).
		Disabled(idx < 0 || idx >= total-1).
		OnClick(func() { cb.OnAccountAction(AccountAction{Kind: actionMoveDown, Key: key}) })
	menu.Separator()
	menu.Submenu(tr(m.Lang, "账号显隐与排序", "Accounts & order"), func(sm *ui.Menu) {
		buildAccountsMenu(sm, m, cb)
	})
}

// applyPerchTooltipStyle paints hover tips with the window's own surface and ink.
func applyPerchTooltipStyle() {
	ui.Current().SetTooltipStyle(s.Of(
		s.Font(uiFontFamily()),
		s.MaxWidth(320),
		s.Padding(6, 10),
		s.Radius(8),
		s.Background(s.LightDark(s.RGBA(255, 255, 255, 0.97), s.RGBA(36, 40, 46, 0.97))),
		s.TextColor(primaryInkColor()),
		s.BorderWidth(1),
		s.BorderColor(s.LightDark(s.RGBA(15, 23, 42, 0.12), s.RGBA(255, 255, 255, 0.16))),
		s.Shadow(s.BoxShadow{Y: 4, Blur: 16, Color: s.RGBA(0, 0, 0, 0.28)}),
	))
}

func renderHUDView(modelSig *ui.Signal[RenderModel], cb uiCallbacks) {
	ctx := ui.Current()
	applyPerchTooltipStyle()
	ctx.Root().Style(s.Background(s.Transparent), s.Width(s.Fill), s.Height(s.Fill), s.Dynamic(func() s.Attr { return s.Font(uiFontFamily()) }))

	container := ui.Column().Style(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.Padding(10, 0, 0, 0),
		s.Gap(8),
		s.Radius(float32(winCornerRadius)),
		s.BorderWidth(1),
		s.Dynamic(func() s.Attr {
			m := modelSig.Get()
			return s.Of(s.Background(glassVeilColor(m.Style, m.Opacity)), s.BorderColor(accentBorderColor(m.Accent)))
		}),
	).ContextMenu(func(menu *ui.Menu) {
		m := modelSig.Peek()
		refreshLabel := tr(m.Lang, "立即刷新", "Refresh now")
		if m.Refreshing {
			refreshLabel = tr(m.Lang, "正在刷新…", "Refreshing…")
		}
		menu.Item(refreshLabel).Disabled(m.Refreshing).OnClick(cb.OnRefresh)
		if cb.OnOpenCalendar != nil {
			menu.Item(tr(m.Lang, "周期日历…", "Reset calendar…")).OnClick(cb.OnOpenCalendar)
		}

		addSurfaceMenu(menu, m.Lang, m.Surface, m.TaskbarMode, func(id string) {
			if cb.OnSetSurface != nil {
				cb.OnSetSurface(id)
			}
		})
		addStyleMenu(menu, m.Lang, m.Style, cb.OnSetStyle)

		menu.Submenu(tr(m.Lang, "进度条配色", "Bar colors"), func(sm *ui.Menu) {
			modes := []struct {
				id, label string
			}{
				{"status", tr(m.Lang, "统一青色", "Unified teal")},
				{"provider", tr(m.Lang, "服务商品牌色", "Provider brand color")},
			}
			for _, mode := range modes {
				item := mode
				sm.Item(item.label).Checked(normalizeBarColorMode(m.BarColorMode) == item.id).OnClick(func() {
					if cb.OnSetBarColorMode != nil {
						cb.OnSetBarColorMode(item.id)
					}
				})
			}
		})

		menu.Submenu(tr(m.Lang, "透明度", "Opacity"), func(sm *ui.Menu) {
			presets := []struct {
				label string
				val   float64
			}{
				{tr(m.Lang, "100%（深沉）", "100% (solid)"), 1.00},
				{tr(m.Lang, "85%（推荐）", "85% (recommended)"), 0.85},
				{tr(m.Lang, "65%（通透）", "65% (light)"), 0.65},
				{tr(m.Lang, "45%（极透）", "45% (very light)"), 0.45},
			}
			for _, p := range presets {
				preset := p
				checked := m.Opacity >= preset.val-0.06 && m.Opacity <= preset.val+0.06
				sm.Item(preset.label).Checked(checked).OnClick(func() { cb.OnSetOpacity(preset.val) })
			}
		})

		menu.Separator()
		menu.Item(tr(m.Lang, "按额度紧张程度排序", "Sort by tightest quota")).Checked(m.PrioritySort).OnClick(cb.OnTogglePriority)
		menu.Item(tr(m.Lang, "重置时间显示为具体时刻", "Show reset time as clock time")).Checked(m.ResetTimeAbsolute).OnClick(cb.OnToggleResetTime)
		pctLabel := tr(m.Lang, "切换为已用比例", "Show used %")
		if m.PercentMode == "used" {
			pctLabel = tr(m.Lang, "切换为剩余比例", "Show remaining %")
		}
		menu.Item(pctLabel).OnClick(cb.OnTogglePercentMode)

		menu.Submenu(tr(m.Lang, "账号显隐与排序", "Accounts & order"), func(sm *ui.Menu) {
			buildAccountsMenu(sm, m, cb)
		})

		menu.Item(tr(m.Lang, "锁定位置", "Lock position")).Checked(m.Locked).OnClick(cb.OnToggleLock)
		menu.Separator()
		if cb.OnOpenSettings != nil {
			menu.Item(tr(m.Lang, "设置…", "Settings…")).OnClick(cb.OnOpenSettings)
		}
		menu.Item(tr(m.Lang, "隐藏到托盘", "Hide to tray")).OnClick(cb.OnHide)
		menu.Item(tr(m.Lang, "重启", "Restart")).OnClick(cb.OnRestart)
		menu.Item(tr(m.Lang, "退出", "Quit")).Danger().OnClick(cb.OnQuit)
	})

	container.DragWindow()

	container.Children(func() {
		ui.Dynamic(func() {
			m := modelSig.Get()
			if m.ShowHeader {
				renderHeader(m, cb)
			}
			if !m.Connected {
				renderOfflineCard(m)
				return
			}
			if len(m.Accounts) == 0 {
				renderEmptyCard(m)
				return
			}

			bottomPad := float32(10)
			if m.Style == "numbers" {
				bottomPad = 6
			}
			body := ui.ScrollView().Style(
				s.Width(s.Fill),
				s.Grow(1),
				s.Padding(0, 11, bottomPad, 11),
			).KeepScrollbars(true).ScrollbarStyle(ui.ScrollbarStyle{
				TrackWidth:     10,
				ThumbWidth:     4,
				MaxLengthRatio: 0.45,
				Thumb:          s.LightDark(s.RGBA(0, 0, 0, 0.16), s.RGBA(255, 255, 255, 0.18)),
				Hover:          s.LightDark(s.RGBA(0, 0, 0, 0.28), s.RGBA(255, 255, 255, 0.30)),
				Active:         s.LightDark(s.RGBA(0, 0, 0, 0.40), s.RGBA(255, 255, 255, 0.42)),
			}).ScrollbarInsets(s.Pad(2, 0, 8, 0))
			body.Children(func() {
				switch m.Style {
				case "numbers":
					renderNumbersList(m, cb)
				case "rings":
					renderRingsCards(m, cb)
				case "tabs":
					renderTabsView(m, cb)
				default:
					renderGlassCards(m, cb)
				}
			})
		})
	})
}

func renderGhostHeaderControl(label string, active bool, accentHex string, tooltip string, onClick func()) {
	bg := s.Transparent
	fg := mutedInkColor()
	if active {
		bg = accentTintColor(accentHex)
		fg = accentColor(accentHex)
	}
	el := ui.Box().Style(
		s.Padding(1, 4.5),
		s.Radius(4),
		s.Background(bg),
		s.Hover(s.Background(s.LightDark(s.RGBA(0, 0, 0, 0.06), s.RGBA(255, 255, 255, 0.09)))),
	).OnClick(func() {
		if onClick != nil {
			onClick()
		}
	}).Children(func() {
		ui.Text(label).Style(
			s.FontSize(fontSizeXS),
			s.FontWeight(s.Medium),
			s.FontFeatures("tnum"),
			s.SingleLine(true),
			s.TextColor(fg),
		)
	})
	if tooltip != "" {
		el.Tooltip(tooltip)
	}
}

func renderHeaderDotSep() {
	ui.Text("·").Style(
		s.FontSize(fontSizeXS),
		s.TextColor(s.LightDark(s.RGBA(24, 28, 38, 0.24), s.RGBA(200, 212, 232, 0.26))),
	)
}

func renderHeader(m RenderModel, cb uiCallbacks) {
	ui.Row().Style(
		s.Width(s.Fill),
		s.Padding(0, 12),
		s.Align(s.Center),
		s.Justify(s.SpaceBetween),
		s.Gap(6),
	).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(5)).Children(func() {
			ink := s.LightDark(s.RGBA(20, 24, 34, 0.84), s.RGBA(236, 240, 248, 0.86))
			// The mark itself carries connection state via its currentColor tint.
			markColor := accentColor(m.Accent)
			if !m.Connected {
				markColor = tokenCrit.color()
			} else if m.Refreshing {
				markColor = tokenWarn.color()
			}
			ui.Icon(perchMarkSVG()).Style(
				s.Width(s.Px(14)),
				s.Height(s.Px(14)),
				s.NoShrink(true),
				s.TextColor(markColor),
			)
			title := tr(m.Lang, "栖木", "Perch")
			if m.Style != "numbers" {
				title = tr(m.Lang, "栖木 · Perch", "Perch · Quota")
			}
			ui.Text(title).Style(
				s.FontSize(fontSizeMD),
				s.FontWeight(s.Semibold),
				s.TextColor(ink),
			)
			if m.Locked {
				ui.Text(tr(m.Lang, "锁", "Lock")).Style(
					s.FontSize(fontSize2XS),
					s.Padding(0.5, 3.5),
					s.Radius(3),
					s.Background(s.LightDark(s.RGBA(0, 0, 0, 0.05), s.RGBA(255, 255, 255, 0.08))),
					s.TextColor(secondaryInkColor()),
				)
			}
		})

		ui.Row().Style(s.Align(s.Center), s.Gap(1.5)).Children(func() {
			if m.Connected && len(m.Accounts) > 0 {
				prioLabel := tr(m.Lang, "全部", "All")
				if m.PrioritySort {
					prioLabel = tr(m.Lang, "优先", "Prio")
				}
				renderGhostHeaderControl(
					prioLabel,
					m.PrioritySort,
					m.Accent,
					tr(m.Lang, "点击切换：按紧迫度优先排序 / 默认顺序", "Toggle priority sort vs default order"),
					cb.OnTogglePriority,
				)
				renderHeaderDotSep()

				modeLabel := tr(m.Lang, "剩余", "Left")
				if m.PercentMode == "used" {
					modeLabel = tr(m.Lang, "已用", "Used")
				}
				renderGhostHeaderControl(
					modeLabel,
					false,
					m.Accent,
					tr(m.Lang, "点击切换剩余/已用比例", "Toggle remaining / used %"),
					cb.OnTogglePercentMode,
				)
			}

			rightText := ""
			rightTip := tr(m.Lang, "点击立即刷新", "Click to refresh now")
			switch {
			case !m.Connected:
				rightText = tr(m.Lang, "未连接", "Offline")
			case m.Refreshing:
				rightText = tr(m.Lang, "刷新中", "Sync…")
			case !m.UpdatedAt.IsZero():
				rightText = FormatAgeShort(m.UpdatedAt.UTC().Format(time.RFC3339), m.Now, m.Lang)
				rightTip = tr(m.Lang, "更新于 ", "Updated ") + m.UpdatedAt.Local().Format("15:04:05") + tr(m.Lang, " · 点击刷新", " · click to refresh")
			}
			if rightText != "" {
				if m.Connected && len(m.Accounts) > 0 {
					renderHeaderDotSep()
				}
				renderGhostHeaderControl(
					rightText,
					false,
					m.Accent,
					rightTip,
					func() {
						if cb.OnRefresh != nil && !m.Refreshing {
							cb.OnRefresh()
						}
					},
				)
			}
		})
	})
}

func renderOfflineCard(m RenderModel) {
	errInk := tokenCrit.color()
	errBg := tokenCrit.tint(0.10, 0.14)
	ui.Box().Style(s.Width(s.Fill), s.Padding(0, 11, 10, 11)).Children(func() {
		ui.Column().Style(
			s.Width(s.Fill),
			s.Padding(14, 14),
			s.Gap(6),
			s.Radius(8),
			s.Align(s.Center),
			s.Background(s.LightDark(s.RGBA(255, 255, 255, 0.80), s.RGBA(255, 255, 255, 0.045))),
			s.BorderWidth(1),
			s.BorderColor(s.LightDark(s.RGBA(15, 23, 42, 0.06), s.RGBA(255, 255, 255, 0.06))),
		).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
				ui.Box().Style(
					s.Width(s.Px(18)),
					s.Height(s.Px(18)),
					s.Radius(9),
					s.Align(s.Center),
					s.Justify(s.Center),
					s.Background(errBg),
				).Children(func() {
					ui.Box().Style(
						s.Width(s.Px(6)),
						s.Height(s.Px(6)),
						s.Radius(3),
						s.Background(errInk),
					)
				})
				ui.Text(tr(m.Lang, "Magpie 未运行", "Magpie is not running")).Style(
					s.FontSize(fontSizeLG),
					s.FontWeight(s.Semibold),
					s.TextColor(primaryInkColor()),
				)
			})
			ui.Text(tr(m.Lang,
				fmt.Sprintf("127.0.0.1:%d · 正在自动重连…", m.GatewayPort),
				fmt.Sprintf("127.0.0.1:%d · reconnecting…", m.GatewayPort))).Style(
				s.FontSize(fontSizeSM),
				s.FontFeatures("tnum"),
				s.TextColor(secondaryInkColor()),
			)
		})
	})
}

func renderEmptyCard(m RenderModel) {
	ui.Box().Style(s.Width(s.Fill), s.Padding(0, 11, 10, 11)).Children(func() {
		ui.Column().Style(
			s.Width(s.Fill),
			s.Padding(12, 12),
			s.Radius(8),
			s.Align(s.Center),
			s.Background(s.LightDark(s.RGBA(255, 255, 255, 0.48), s.RGBA(255, 255, 255, 0.04))),
		).Children(func() {
			ui.Text(tr(m.Lang, "暂无可展示的额度账号", "No quota accounts to show")).Style(
				s.FontSize(fontSizeMD),
				s.TextColor(secondaryInkColor()),
			)
		})
	})
}

func renderResetsBadge(a AccountQuota, now time.Time, lang string) {
	if a.Resets == nil || a.Resets.Total() <= 0 {
		return
	}
	urgent := false
	tip := tr(lang, fmt.Sprintf("可用重置卡：%d 张", a.Resets.Total()), fmt.Sprintf("Banked resets: %d", a.Resets.Total()))
	if exp, ok := ParseRFC3339(a.Resets.ExpiresAt); ok {
		if d := exp.Sub(now); d > 0 && d <= 24*time.Hour {
			urgent = true
			tip += tr(lang, " · "+FormatDurationCompact(d)+"后到期", " · expires in "+FormatDurationCompact(d))
		}
	}
	bg := s.LightDark(s.RGBA(0, 0, 0, 0.05), s.RGBA(255, 255, 255, 0.07))
	fg := secondaryInkColor()
	if urgent {
		bg = s.LightDark(s.RGBA(196, 118, 12, 0.12), s.RGBA(238, 182, 74, 0.16))
		fg = s.LightDark(s.RGB(168, 96, 12), s.RGB(240, 192, 92))
	}
	ui.Row().Style(
		s.Align(s.Center),
		s.Gap(2),
		s.NoShrink(true),
		s.Padding(1, 4),
		s.Radius(4),
		s.Background(bg),
	).Tooltip(tip).Children(func() {
		renderResetIcon(11, fg)
		ui.Text(fmt.Sprintf("%d", a.Resets.Total())).Style(
			s.FontSize(fontSize2XS),
			s.FontWeight(s.Semibold),
			s.FontFeatures("tnum"),
			s.SingleLine(true),
			s.TextColor(fg),
		)
	})
}

// renderWindowTimeSlot renders countdown / exact time / depletion ETA with compact Fluent marks.
func renderWindowTimeSlot(w QuotaWindow, pace WindowPace, m RenderModel, stale bool, onClick func()) {
	muted := mutedInkColor()
	iconKind := "reset" // "reset" | "hourglass" | "none"
	text := "—"
	col := secondaryInkColor()
	tip := ""

	switch {
	case w.IsNotReadSinceReset():
		iconKind = "none"
		text = tr(m.Lang, "已重置", "Reset")
		col = muted
		tip = tr(m.Lang, "窗口已过重置时间，尚未重新读取", "Window reset passed; not read since")
	case !stale && m.ShowPaceMarks && pace.HasPace && pace.Zone == PaceHot && pace.RunsOutIn > 0:
		iconKind = "hourglass"
		text = FormatRunsOutETA(pace.RunsOutIn, m.Lang)
		col = paceAccentColor(PaceHot)
		resetDesc := FormatResetCountdownText(w.ResetsAt, m.Now, m.Lang)
		if resetDesc != "" {
			tip = tr(m.Lang, "按当前速度预计提前耗尽 · 原重置 ", "Projected to run out early · resets in ") + resetDesc
		}
	default:
		if expTxt, ok := FormatExpiryCountdown(w.RunsOutAt, w.ResetsAt, m.Now, m.Lang); ok {
			iconKind = "hourglass"
			text = expTxt
			col = paceAccentColor(PaceWarning)
			tip = tr(m.Lang, "积分包早于重置时间过期", "Credit package expires before reset")
		} else if m.ResetTimeAbsolute {
			iconKind = "none"
			abs := FormatResetAbsolute(w.ResetsAt, m.Now, m.Lang)
			if abs != "" {
				text = abs
				tip = tr(m.Lang, "点击切换为倒计时", "Click for countdown")
			}
		} else {
			rs := FormatResetCountdownText(w.ResetsAt, m.Now, m.Lang)
			if rs != "" {
				text = rs
				tip = tr(m.Lang, "点击切换为绝对时刻", "Click for exact time")
			} else {
				iconKind = "none"
			}
		}
	}

	el := ui.Row().Style(
		s.Width(s.Px(70)),
		s.NoShrink(true),
		s.Align(s.Center),
		s.Justify(s.End),
		s.Gap(3),
		s.Padding(0.5, 2),
		s.Radius(3),
		s.Hover(s.Background(s.LightDark(s.RGBA(0, 0, 0, 0.05), s.RGBA(255, 255, 255, 0.07)))),
	).OnClick(func() {
		if onClick != nil {
			onClick()
		}
	}).Children(func() {
		if iconKind == "hourglass" {
			renderHourglassIcon(11, col)
		} else if iconKind == "reset" {
			renderResetIcon(11, col)
		}
		ui.Text(text).Style(
			s.TextAlign(s.End),
			s.FontSize(fontSizeXS),
			s.FontFeatures("tnum"),
			s.SingleLine(true),
			s.TextColor(col),
		)
	})
	if tip != "" {
		el.Tooltip(tip)
	}
}

// cardSurfaceStyle implements de-boxed surface elevation:
// whisper-light frosted cards on light glass, soft translucent lift on dark glass, subtle hairline when expanded.
func cardSurfaceStyle(m RenderModel, expanded bool) []s.Attr {
	lightBgA := float32(0.76)
	lightHoverA := float32(0.90)
	lightExpA := float32(0.94)
	if hudMaterialActive() {
		t := float32((m.Opacity - 0.30) / 0.70)
		if t < 0 {
			t = 0
		}
		if t > 1 {
			t = 1
		}
		lightBgA = 0.26 + 0.50*t
		lightHoverA = 0.42 + 0.48*t
		lightExpA = 0.56 + 0.38*t
	}
	bg := s.LightDark(s.RGBA(255, 255, 255, lightBgA), s.RGBA(255, 255, 255, 0.045))
	hoverBg := s.LightDark(s.RGBA(255, 255, 255, lightHoverA), s.RGBA(255, 255, 255, 0.072))
	border := s.LightDark(s.RGBA(15, 23, 42, 0.05), s.Transparent)
	borderW := float32(1)
	if expanded {
		bg = s.LightDark(s.RGBA(255, 255, 255, lightExpA), s.RGBA(255, 255, 255, 0.078))
		hoverBg = bg
		border = s.LightDark(s.RGBA(15, 23, 42, 0.11), s.RGBA(255, 255, 255, 0.12))
	}
	return []s.Attr{
		s.Width(s.Fill),
		s.Gap(4.5),
		s.Padding(8, 10, 8, 4),
		s.Radius(8),
		s.Background(bg),
		s.Hover(s.Background(hoverBg)),
		s.BorderWidth(borderW),
		s.BorderColor(border),
	}
}

// renderActiveGutter reserves a fixed 6px left slot (paired with 4px card left padding = 10px total)
// so every provider icon stays on the exact 10px vertical axis while the active account gets a 2.2px pill.
func renderActiveGutter(a AccountQuota, m RenderModel, pillH float32) {
	col := s.Transparent
	if a.Last {
		col = accentColor(m.Accent)
	}
	el := ui.Box().Style(
		s.Width(s.Px(6)),
		s.Height(s.Px(pillH)),
		s.Align(s.Center),
		s.Justify(s.Start),
		s.NoShrink(true),
	).Children(func() {
		ui.Box().Style(
			s.Width(s.Px(2.2)),
			s.Height(s.Px(pillH)),
			s.Radius(1.2),
			s.Background(col),
		)
	})
	if a.Last {
		el.Tooltip(tr(m.Lang, "最近路由账号", "Most recently routed account"))
	}
}

func renderGlassCards(m RenderModel, cb uiCallbacks) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(7)).Children(func() {
		for idx, acct := range m.Accounts {
			a := acct
			cardIdx := idx
			cardTotal := len(m.Accounts)
			pin := a.StableKey()
			expanded := m.ExpandedPin != "" && m.ExpandedPin == pin
			staleStr := a.StaleTimestamp()
			stale := staleStr != ""

			ui.Column().Style(cardSurfaceStyle(m, expanded)...).ContextMenu(func(menu *ui.Menu) {
				buildAccountCardMenu(menu, m, cb, a, cardIdx, cardTotal)
			}).Children(func() {
				wins := PrimaryWindows(a, 4)
				displayName := a.CompactDisplayTitle()

				titleRow := ui.Row().Style(
					s.Width(s.Fill),
					s.Align(s.Center),
					s.Justify(s.SpaceBetween),
					s.Gap(5),
				).OnClick(func() {
					if cb.OnToggleExpand != nil {
						cb.OnToggleExpand(pin)
					}
				}).Children(func() {
					ui.Row().Style(s.Align(s.Center), s.Gap(0), s.Grow(1)).Children(func() {
						renderActiveGutter(a, m, 12)
						ui.Row().Style(s.Align(s.Center), s.Gap(5.5), s.Grow(1)).Children(func() {
							providerIconElement(m, a, 15, 6)
							ui.Text(displayName).Style(
								s.FontSize(fontSizeLG),
								s.FontWeight(s.Semibold),
								s.SingleLine(true),
								s.TextColor(primaryInkColor()),
							)
							if sub := AccountSubtitle(a, m.Accounts); sub != "" {
								ui.Text(sub).Style(
									s.FontSize(fontSizeXS),
									s.SingleLine(true),
									s.TextColor(mutedInkColor()),
								)
							}
							if plan := strings.TrimSpace(a.Plan); m.ShowPlanBadge && plan != "" && !strings.EqualFold(plan, displayName) {
								ui.Text(plan).Style(
									s.FontSize(fontSize2XS),
									s.SingleLine(true),
									s.NoShrink(true),
									s.Padding(0.5, 4.5),
									s.Radius(4),
									s.Background(s.LightDark(s.RGBA(0, 0, 0, 0.05), s.RGBA(255, 255, 255, 0.07))),
									s.TextColor(secondaryInkColor()),
								)
							}
							renderResetsBadge(a, m.Now, m.Lang)
						})
					})

					ui.Row().Style(s.Align(s.Center), s.Gap(5), s.NoShrink(true)).Children(func() {
						if a.Kind == "balance" && strings.TrimSpace(a.Balance) != "" {
							balCol := balanceValueColor(a.Balance)
							if stale {
								balCol = mutedInkColor()
							}
							ui.Text(a.Balance).Style(
								s.FontSize(fontSizeLG),
								s.FontWeight(s.Semibold),
								s.FontFeatures("tnum"),
								s.NoShrink(true),
								s.TextColor(balCol),
							)
						} else if stale {
							age := FormatAgeShort(staleStr, m.Now, m.Lang)
							if age == "" {
								age = tr(m.Lang, "旧数据", "Stale")
							} else {
								age = tr(m.Lang, "旧·", "Stale·") + age
							}
							ui.Text(age).Style(
								s.FontSize(fontSize2XS),
								s.FontFeatures("tnum"),
								s.NoShrink(true),
								s.Padding(0.5, 4),
								s.Radius(4),
								s.Background(s.LightDark(s.RGBA(188, 114, 16, 0.10), s.RGBA(236, 178, 72, 0.13))),
								s.TextColor(s.LightDark(s.RGB(154, 92, 16), s.RGB(236, 186, 86))),
							)
						} else if len(wins) == 0 && strings.TrimSpace(a.Error) == "" {
							ui.Text(tr(m.Lang, "暂无用量窗口", "No usage windows")).Style(
								s.FontSize(fontSizeSM),
								s.SingleLine(true),
								s.NoShrink(true),
								s.TextColor(mutedInkColor()),
							)
						}
						renderChevronIcon(9, expanded, mutedInkColor())
					})
				})
				if a.DisplayTitle() != displayName {
					titleRow.Tooltip(a.DisplayTitle())
				}

				if strings.TrimSpace(a.Error) != "" {
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Padding(0, 0, 0, 6)).Children(func() {
						ui.Text(tr(m.Lang, "无法读取额度", "Could not read quota")).Style(
							s.FontSize(fontSizeSM),
							s.TextColor(mutedInkColor()),
						)
						ui.Text(tr(m.Lang, "未知", "Unknown")).Style(
							s.FontSize(fontSize2XS),
							s.FontWeight(s.Semibold),
							s.Padding(1, 5.5),
							s.Radius(4),
							s.Background(s.LightDark(s.RGBA(168, 96, 20, 0.08), s.RGBA(236, 180, 82, 0.12))),
							s.TextColor(s.LightDark(s.RGB(154, 92, 16), s.RGB(236, 186, 86))),
						)
					})
					if expanded {
						renderAccountDetailDrawer(a, m, stale)
					}
					return
				}

				if len(wins) == 0 {
					if a.Kind == "balance" && strings.TrimSpace(a.Balance) != "" {
						if len(a.BalanceSplit) > 0 && strings.TrimSpace(a.BalanceSplit[0].Label) != "" {
							ui.Box().Style(s.Padding(0, 0, 0, 6)).Children(func() {
								ui.Text(a.BalanceSplit[0].Label).Style(
									s.FontSize(fontSizeXS),
									s.SingleLine(true),
									s.TextColor(mutedInkColor()),
								)
							})
						}
					}
					if expanded {
						renderAccountDetailDrawer(a, m, stale)
					}
					return
				}

				for _, w := range wins {
					winItem := w
					pace := ComputePace(winItem, m.Now, m.WarnThresholdPct)
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(7), s.Padding(0, 0, 0, 6)).Children(func() {
						ui.Text(ShortWindowLabel(winItem.Name, m.Lang)).Style(
							s.Width(s.Px(50)),
							s.NoShrink(true),
							s.FontSize(fontSizeSM),
							s.SingleLine(true),
							s.TextColor(secondaryInkColor()),
						)

						switch {
						case winItem.IsNotReadSinceReset():
							ui.Text(tr(m.Lang, "已重置 · 待重读", "Reset · unread")).Style(
								s.Grow(1),
								s.FontSize(fontSizeSM),
								s.TextColor(mutedInkColor()),
							)
						case winItem.Unlimited:
							ui.Text(tr(m.Lang, "∞ 无限额", "∞ Unlimited")).Style(
								s.Grow(1),
								s.FontSize(fontSizeSM),
								s.TextColor(secondaryInkColor()),
							)
						case winItem.Text:
							txt := strings.TrimSpace(winItem.Display)
							if txt == "" {
								txt = "—"
							}
							ui.Text(txt).Style(
								s.Grow(1),
								s.FontSize(fontSizeSM),
								s.SingleLine(true),
								s.TextColor(primaryInkColor()),
							)
						case winItem.Balance != nil:
							txt := strings.TrimSpace(winItem.BalanceText)
							if txt == "" {
								txt = fmt.Sprintf("%.0f %s", *winItem.Balance, winItem.Unit)
							}
							ui.Text(strings.TrimSpace(txt)).Style(
								s.Grow(1),
								s.FontSize(fontSizeSM),
								s.FontFeatures("tnum"),
								s.TextColor(primaryInkColor()),
							)
						default:
							used := winItem.ClampedUsed()
							rem := winItem.ClampedRemaining()
							barCol := quotaVisualColor(a.Provider, winItem, m.WarnThresholdPct, m.BarColorMode, stale)
							numCol := quotaNumberColor(winItem, m.WarnThresholdPct, stale)

							fillPct := rem
							pctText := fmt.Sprintf("%.0f%%", rem)
							if m.PercentMode == "used" {
								fillPct = used
								pctText = fmt.Sprintf("%.0f%%", used)
							}
							if winItem.Credits && used >= 100 {
								pctText = tr(m.Lang, "赠额", "Bonus")
							}

							renderPaceBar(fillPct, barCol, pace, m.PercentMode, m.ShowPaceMarks, stale, 5.0, s.Grow(1))

							ui.Text(pctText).Style(
								s.Width(s.Px(40)),
								s.MaxLines(1),
								s.NoShrink(true),
								s.TextAlign(s.End),
								s.FontSize(fontSizeMD),
								s.FontWeight(s.Semibold),
								s.FontFeatures("tnum"),
								s.TextColor(numCol),
							)

							if m.ShowResetCountdown {
								renderWindowTimeSlot(winItem, pace, m, stale, cb.OnToggleResetTime)
							}
						}
					})
				}

				if expanded {
					renderAccountDetailDrawer(a, m, stale)
				}
			})
		}
	})
}

func renderMergedResetLine(wins []QuotaWindow, m RenderModel) {
	type resetSeg struct {
		prefix string
		val    string
	}
	var segs []resetSeg
	seen := map[string]bool{}
	for i, w := range wins {
		if i >= 2 || strings.TrimSpace(w.ResetsAt) == "" {
			continue
		}
		var val string
		if m.ResetTimeAbsolute {
			val = FormatResetAbsolute(w.ResetsAt, m.Now, m.Lang)
		} else {
			val = FormatResetCountdownText(w.ResetsAt, m.Now, m.Lang)
		}
		if val == "" || seen[val] {
			continue
		}
		seen[val] = true
		prefix := ""
		if i == 0 && m.ResetTimeAbsolute {
			prefix = tr(m.Lang, "重置 ", "Resets ")
		} else if i > 0 {
			prefix = MicroWindowLabel(w.Name, m.Lang) + " "
		}
		segs = append(segs, resetSeg{prefix: prefix, val: val})
	}
	if len(segs) == 0 {
		return
	}
	muted := mutedInkColor()
	ui.Row().Style(s.Align(s.Center), s.Gap(3)).Children(func() {
		if !m.ResetTimeAbsolute {
			renderResetIcon(10.5, muted)
		}
		for i, seg := range segs {
			if i > 0 {
				ui.Text("·").Style(s.FontSize(fontSizeXS), s.TextColor(muted))
			}
			ui.Text(seg.prefix+seg.val).Style(
				s.FontSize(fontSizeXS),
				s.FontFeatures("tnum"),
				s.SingleLine(true),
				s.TextColor(muted),
			)
		}
	})
}

func renderRingsCards(m RenderModel, cb uiCallbacks) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(7)).Children(func() {
		for idx, acct := range m.Accounts {
			a := acct
			cardIdx := idx
			cardTotal := len(m.Accounts)
			pin := a.StableKey()
			expanded := m.ExpandedPin != "" && m.ExpandedPin == pin
			staleStr := a.StaleTimestamp()
			stale := staleStr != ""
			displayName := a.CompactDisplayTitle()

			ui.Column().Style(cardSurfaceStyle(m, expanded)...).ContextMenu(func(menu *ui.Menu) {
				buildAccountCardMenu(menu, m, cb, a, cardIdx, cardTotal)
			}).Children(func() {
				wins := PrimaryWindows(a, 4)
				urgentW, urgentPace, hasUrgent := MostUrgentWindow(a, m.Now, m.WarnThresholdPct)

				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8)).Children(func() {
					// Left column: clickable title + reset line + conditional pace verdict (only on hot/warning/surplus)
					leftCol := ui.Column().Style(s.Grow(1), s.Gap(2)).OnClick(func() {
						if cb.OnToggleExpand != nil {
							cb.OnToggleExpand(pin)
						}
					}).Children(func() {
						ui.Row().Style(s.Align(s.Center), s.Gap(0)).Children(func() {
							renderActiveGutter(a, m, 12)
							ui.Row().Style(s.Align(s.Center), s.Gap(5)).Children(func() {
								providerIconElement(m, a, 15, 6)
								ui.Text(displayName).Style(
									s.FontSize(fontSizeLG),
									s.FontWeight(s.Semibold),
									s.SingleLine(true),
									s.TextColor(primaryInkColor()),
								)
								if plan := strings.TrimSpace(a.Plan); m.ShowPlanBadge && plan != "" && !strings.EqualFold(plan, displayName) {
									ui.Text(plan).Style(
										s.FontSize(fontSize2XS),
										s.SingleLine(true),
										s.NoShrink(true),
										s.Padding(0.5, 4.5),
										s.Radius(4),
										s.Background(s.LightDark(s.RGBA(0, 0, 0, 0.05), s.RGBA(255, 255, 255, 0.07))),
										s.TextColor(secondaryInkColor()),
									)
								}
								renderResetsBadge(a, m.Now, m.Lang)
							})
						})

						ui.Column().Style(s.Width(s.Fill), s.Gap(2), s.Padding(0, 0, 0, 6)).Children(func() {
							if sub := AccountSubtitle(a, m.Accounts); sub != "" {
								ui.Text(sub).Style(
									s.FontSize(fontSizeXS),
									s.SingleLine(true),
									s.TextColor(mutedInkColor()),
								)
							}

							switch {
							case strings.TrimSpace(a.Error) != "":
								ui.Text(tr(m.Lang, "无法读取额度 · 未知", "Could not read · Unknown")).Style(
									s.FontSize(fontSizeXS),
									s.TextColor(mutedInkColor()),
								)
							case len(wins) == 0 && a.Kind == "balance":
								if len(a.BalanceSplit) > 0 && strings.TrimSpace(a.BalanceSplit[0].Label) != "" {
									ui.Text(a.BalanceSplit[0].Label).Style(
										s.FontSize(fontSizeXS),
										s.SingleLine(true),
										s.TextColor(mutedInkColor()),
									)
								}
							default:
								if m.ShowResetCountdown {
									renderMergedResetLine(wins, m)
								}
								if stale {
									ui.Text(tr(m.Lang, "旧数据 · ", "Stale · ")+FormatAgeShort(staleStr, m.Now, m.Lang)).Style(
										s.FontSize(fontSizeXS),
										s.SingleLine(true),
										s.TextColor(s.LightDark(s.RGB(154, 92, 16), s.RGB(236, 186, 86))),
									)
								} else if showsCollapsedRingVerdict(urgentPace, m.ShowPaceMarks, stale) {
									if summary := FormatPaceVerdictCompact(urgentPace, m.Lang); summary != "" {
										ui.Row().Style(s.Align(s.Center), s.Gap(3)).Children(func() {
											if urgentPace.Zone == PaceHot {
												renderHourglassIcon(11, paceAccentColor(urgentPace.Zone))
											}
											ui.Text(summary).Style(
												s.FontSize(fontSizeXS),
												s.FontWeight(s.Medium),
												s.SingleLine(true),
												s.TextColor(paceAccentColor(urgentPace.Zone)),
											)
										})
									}
								}
							}
						})
					})
					if a.DisplayTitle() != displayName {
						leftCol.Tooltip(a.DisplayTitle())
					}

					// Right side: crisp 2.8px circular rings (or calm balance readout) + aligned disclosure chevron
					ui.Row().Style(s.Align(s.Center), s.Gap(5), s.NoShrink(true)).OnClick(func() {
						if cb.OnToggleExpand != nil {
							cb.OnToggleExpand(pin)
						}
					}).Children(func() {
						if a.Error == "" {
							if a.Kind == "balance" && strings.TrimSpace(a.Balance) != "" && len(wins) == 0 {
								balCol := balanceValueColor(a.Balance)
								if stale {
									balCol = mutedInkColor()
								}
								ui.Text(a.Balance).Style(
									s.FontSize(fontSizeXL),
									s.FontWeight(s.Semibold),
									s.FontFeatures("tnum"),
									s.NoShrink(true),
									s.TextColor(balCol),
								)
							} else if len(wins) > 0 {
								ringSize := float32(39)
								if len(wins) >= 4 {
									ringSize = 35
								}
								ui.Row().Style(s.Align(s.Center), s.Gap(4), s.NoShrink(true)).Children(func() {
									for _, w := range wins {
										winItem := w
										if winItem.Text {
											continue
										}
										pace := ComputePace(winItem, m.Now, m.WarnThresholdPct)
										renderQuotaRing(a.Provider, winItem, pace, m, stale, ringSize)
									}
								})
							}
						}
						renderChevronIcon(8.5, expanded, mutedInkColor())
					})
				})

				if !expanded && m.ShowSparkline && hasUrgent && urgentPace.HasPace {
					hist := m.History[HistoryKey(pin, urgentW.Name)]
					ui.Box().Style(s.Width(s.Fill), s.Padding(0, 0, 0, 6)).Children(func() {
						renderBurndownSparkline(urgentW, urgentPace, hist, m.Now, stale, 18)
					})
				}

				if expanded {
					renderAccountDetailDrawer(a, m, stale)
				}
			})
		}
	})
}

func renderNumbersList(m RenderModel, cb uiCallbacks) {
	dividerCol := s.LightDark(s.RGBA(0, 0, 0, 0.05), s.RGBA(255, 255, 255, 0.05))
	ui.Column().Style(s.Width(s.Fill), s.Gap(0)).Children(func() {
		for idx, acct := range m.Accounts {
			a := acct
			rowIdx := idx
			rowTotal := len(m.Accounts)
			pin := a.StableKey()
			expanded := m.ExpandedPin != "" && m.ExpandedPin == pin
			stale := a.StaleTimestamp() != ""
			displayName := a.CompactDisplayTitle()

			prevExpanded := idx > 0 && m.ExpandedPin != "" && m.Accounts[idx-1].StableKey() == m.ExpandedPin
			if idx > 0 && !expanded && !prevExpanded {
				ui.Box().Style(s.Width(s.Fill), s.Height(s.Px(1)), s.Background(dividerCol))
			}

			rowBg := s.Transparent
			rowBorder := s.Transparent
			if expanded {
				rowBg = s.LightDark(s.RGBA(255, 255, 255, 0.90), s.RGBA(255, 255, 255, 0.072))
				rowBorder = s.LightDark(s.RGBA(15, 23, 42, 0.08), s.RGBA(255, 255, 255, 0.10))
			}

			ui.Column().Style(
				s.Width(s.Fill),
				s.Radius(7),
				s.Padding(4.5, 6, 4.5, 2),
				s.Gap(4),
				s.Background(rowBg),
				s.BorderWidth(1),
				s.BorderColor(rowBorder),
				s.Hover(s.Background(s.LightDark(s.RGBA(15, 23, 42, 0.04), s.RGBA(255, 255, 255, 0.055)))),
			).ContextMenu(func(menu *ui.Menu) {
				buildAccountCardMenu(menu, m, cb, a, rowIdx, rowTotal)
			}).Children(func() {
				ui.Row().Style(
					s.Width(s.Fill),
					s.Align(s.Center),
					s.Justify(s.SpaceBetween),
					s.Gap(6),
				).Children(func() {
					labelRow := ui.Row().Style(s.Align(s.Center), s.Gap(0), s.Grow(1)).OnClick(func() {
						if cb.OnToggleExpand != nil {
							cb.OnToggleExpand(pin)
						}
					}).Children(func() {
						renderActiveGutter(a, m, 11)
						ui.Row().Style(s.Align(s.Center), s.Gap(5), s.Grow(1)).Children(func() {
							providerIconElement(m, a, 14, 5)
							ui.Text(displayName).Style(
								s.FontSize(fontSizeMD),
								s.FontWeight(s.Medium),
								s.SingleLine(true),
								s.TextColor(primaryInkColor()),
							)
						})
					})
					if a.DisplayTitle() != displayName {
						labelRow.Tooltip(a.DisplayTitle())
					}

					colWidth := float32(48)
					rightGap := float32(7)
					if len(PrimaryWindows(a, 3)) >= 3 {
						// 3-window rows use short labels ("5h", "7d"); keep columns narrow so names fit.
						colWidth = 44
					}
					ui.Row().Style(s.Align(s.Center), s.Gap(rightGap), s.NoShrink(true)).Children(func() {
						if strings.TrimSpace(a.Error) != "" {
							ui.Text(tr(m.Lang, "未知", "Unknown")).Style(
								s.FontSize(fontSizeSM),
								s.FontWeight(s.Medium),
								s.TextColor(s.LightDark(s.RGB(154, 92, 16), s.RGB(236, 186, 86))),
							)
							return
						}
						if stale {
							ui.Text(tr(m.Lang, "旧", "Stale")).Style(
								s.FontSize(fontSize2XS),
								s.FontWeight(s.Medium),
								s.Padding(0, 3.5),
								s.Radius(3),
								s.Background(s.LightDark(s.RGBA(188, 114, 16, 0.10), s.RGBA(236, 178, 72, 0.13))),
								s.TextColor(s.LightDark(s.RGB(154, 92, 16), s.RGB(236, 186, 86))),
							)
						}
						if a.Kind == "balance" && strings.TrimSpace(a.Balance) != "" {
							balCol := balanceValueColor(a.Balance)
							if stale {
								balCol = mutedInkColor()
							}
							ui.Text(a.Balance).Style(
								s.FontSize(fontSizeMD),
								s.FontWeight(s.Semibold),
								s.FontFeatures("tnum"),
								s.TextColor(balCol),
							)
							return
						}
						wins := PrimaryWindows(a, 3)
						if len(wins) == 0 {
							ui.Text("—").Style(s.FontSize(fontSizeMD), s.TextColor(mutedInkColor()))
							return
						}
						for _, w := range wins {
							winItem := w
							pace := ComputePace(winItem, m.Now, m.WarnThresholdPct)
							switch {
							case winItem.IsNotReadSinceReset():
								ui.Text("?").Style(
									s.Width(s.Px(34)),
									s.TextAlign(s.Center),
									s.FontSize(fontSizeSM),
									s.FontWeight(s.Semibold),
									s.TextColor(mutedInkColor()),
								)
							case winItem.Unlimited:
								ui.Text("∞").Style(
									s.FontSize(fontSizeLG),
									s.FontWeight(s.Bold),
									s.TextColor(secondaryInkColor()),
								)
							case winItem.Text:
								if strings.TrimSpace(winItem.Display) != "" {
									ui.Text(winItem.Display).Style(
										s.FontSize(fontSizeSM),
										s.TextColor(secondaryInkColor()),
									)
								}
							default:
								barCol := quotaVisualColor(a.Provider, winItem, m.WarnThresholdPct, m.BarColorMode, stale)
								numCol := quotaNumberColor(winItem, m.WarnThresholdPct, stale)
								pct := winItem.ClampedRemaining()
								if m.PercentMode == "used" {
									pct = winItem.ClampedUsed()
								}
								txt := fmt.Sprintf("%.0f%%", pct)
								if winItem.Credits && winItem.ClampedUsed() >= 100 {
									txt = tr(m.Lang, "赠", "+")
								}
								ui.Column().Style(s.Width(s.Px(colWidth)), s.Align(s.Center), s.Gap(1.5), s.NoShrink(true)).Children(func() {
									ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(2)).Children(func() {
										ui.Row().Style(s.Align(s.Center), s.Gap(2)).Children(func() {
											ui.Text(MicroWindowLabel(winItem.Name, m.Lang)).Style(
												s.FontSize(fontSize2XS),
												s.SingleLine(true),
												s.TextColor(mutedInkColor()),
											)
											if !stale && m.ShowPaceMarks && pace.HasPace && (pace.Zone == PaceHot || pace.Zone == PaceSurplus) {
												ui.Box().Style(
													s.Width(s.Px(3.5)),
													s.Height(s.Px(3.5)),
													s.Radius(2),
													s.NoShrink(true),
													s.Background(paceTickColor(pace.Zone)),
												)
											}
										})
										ui.Text(txt).Style(
											s.FontSize(fontSizeSM),
											s.FontWeight(s.Semibold),
											s.FontFeatures("tnum"),
											s.SingleLine(true),
											s.NoShrink(true),
											s.TextColor(numCol),
										)
									})
									renderPaceBar(pct, barCol, pace, m.PercentMode, m.ShowPaceMarks, stale, 2.2, s.Width(s.Fill))
								})
							}
						}
					})
				})

				if expanded {
					renderAccountDetailDrawer(a, m, stale)
				}
			})
		}
	})
}

// renderAccountDetailDrawer implements the CodexBar-inspired progressive-disclosure drawer:
//   - full title (when compact title stripped a parenthetical suffix) & short error reason
//   - 2-column primary window header (left objective fact, right pace verdict) + burn-down chart
//   - monthly daily budget target when applicable
//   - routed cost/tokens summary, secondary/aside windows, and metadata footer.
func renderAccountDetailDrawer(a AccountQuota, m RenderModel, stale bool) {
	dividerCol := s.LightDark(s.RGBA(0, 0, 0, 0.06), s.RGBA(255, 255, 255, 0.08))
	secCol := secondaryInkColor()
	valCol := primaryInkColor()

	ui.Box().Style(s.Width(s.Fill), s.Padding(0, 0, 0, 6)).Children(func() {
		ui.Column().Style(
			s.Width(s.Fill),
			s.Gap(4.5),
			s.Padding(7, 0, 1, 0),
			s.BorderWidth(1, 0, 0, 0),
			s.BorderColor(dividerCol),
		).Children(func() {
			if full := a.DisplayTitle(); full != a.CompactDisplayTitle() {
				ui.Text(full).Style(
					s.FontSize(fontSizeXS),
					s.FontWeight(s.Medium),
					s.SingleLine(true),
					s.TextColor(secCol),
				)
			}

			if errReason := a.ShortErrorReason(m.Lang); errReason != "" {
				ui.Text(errReason).Style(
					s.FontSize(fontSizeXS),
					s.SingleLine(true),
					s.TextColor(s.LightDark(s.RGB(154, 92, 16), s.RGB(236, 186, 86))),
				)
			}

			// 1. Primary window: CodexBar left-fact / right-verdict header + burn-down curve
			if urgentW, urgentPace, ok := MostUrgentWindow(a, m.Now, m.WarnThresholdPct); ok && urgentPace.HasPace {
				ui.Column().Style(s.Width(s.Fill), s.Gap(2.5)).Children(func() {
					leftParts := []string{ShortWindowLabel(urgentW.Name, m.Lang)}
					if m.PercentMode == "used" {
						leftParts = append(leftParts, fmt.Sprintf(tr(m.Lang, "已用 %.0f%%", "%.0f%% used"), urgentW.ClampedUsed()))
					} else {
						leftParts = append(leftParts, fmt.Sprintf(tr(m.Lang, "剩 %.0f%%", "%.0f%% left"), urgentW.ClampedRemaining()))
					}
					if abs := FormatResetAbsolute(urgentW.ResetsAt, m.Now, m.Lang); abs != "" {
						leftParts = append(leftParts, tr(m.Lang, "重置 ", "↻ ")+abs)
					}

					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(6)).Children(func() {
						ui.Text(strings.Join(leftParts, " · ")).Style(
							s.FontSize(fontSizeXS),
							s.FontFeatures("tnum"),
							s.SingleLine(true),
							s.TextColor(secCol),
						)
						if verdict := FormatPaceVerdictCompact(urgentPace, m.Lang); verdict != "" {
							vCol := secCol
							if !stale && (urgentPace.Zone == PaceHot || urgentPace.Zone == PaceWarning || urgentPace.Zone == PaceSurplus) {
								vCol = paceAccentColor(urgentPace.Zone)
							}
							ui.Text(verdict).Style(
								s.FontSize(fontSizeXS),
								s.FontWeight(s.Medium),
								s.FontFeatures("tnum"),
								s.SingleLine(true),
								s.TextColor(vCol),
							)
						}
					})
					hist := m.History[HistoryKey(a.StableKey(), urgentW.Name)]
					renderBurndownSparkline(urgentW, urgentPace, hist, m.Now, stale, 30)
				})
			}

			// 2. CodexBar-style Monthly Daily Target
			if mw, perDay, daysLeft, ok := FindMonthlyDailyTarget(a, m.Now); ok {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
					ui.Text(ShortWindowLabel(mw.Name, m.Lang)+tr(m.Lang, " · 日均预算", " · Daily target")).Style(
						s.FontSize(fontSizeXS),
						s.TextColor(secCol),
					)
					ui.Text(tr(m.Lang,
						fmt.Sprintf("%.1f%%/天 · 余 %d 天", perDay, daysLeft),
						fmt.Sprintf("%.1f%%/day · %dd left", perDay, daysLeft))).Style(
						s.FontSize(fontSizeXS),
						s.FontFeatures("tnum"),
						s.TextColor(valCol),
					)
				})
			}

			// 3. Routed usage / estimated cost from holds or spend
			if costLine := FormatAccountCostSummary(a, m.Lang); costLine != "" {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
					ui.Text(tr(m.Lang, "窗口用量", "Window usage")).Style(s.FontSize(fontSizeXS), s.TextColor(secCol))
					ui.Text(costLine).Style(
						s.FontSize(fontSizeXS),
						s.FontFeatures("tnum"),
						s.SingleLine(true),
						s.TextColor(valCol),
					)
				})
			}

			// 4. Secondary / aside windows
			sec := SecondaryWindows(a, primaryLimitForStyle(m.Style))
			if len(sec) > 0 {
				ui.Column().Style(s.Width(s.Fill), s.Gap(3)).Children(func() {
					for _, sw := range sec {
						item := sw
						ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(6)).Children(func() {
							ui.Text(ShortWindowLabel(item.Name, m.Lang)).Style(
								s.FontSize(fontSizeXS),
								s.SingleLine(true),
								s.TextColor(secCol),
							)
							switch {
							case item.Text && strings.TrimSpace(item.Display) != "":
								ui.Text(item.Display).Style(s.FontSize(fontSizeXS), s.FontWeight(s.Medium), s.TextColor(valCol))
							case item.Unlimited:
								ui.Text(tr(m.Lang, "∞ 无限额", "∞ Unlimited")).Style(s.FontSize(fontSizeXS), s.TextColor(secCol))
							default:
								numCol := quotaNumberColor(item, m.WarnThresholdPct, stale)
								pct := item.ClampedRemaining()
								if m.PercentMode == "used" {
									pct = item.ClampedUsed()
								}
								right := fmt.Sprintf("%.0f%%", pct)
								if strings.TrimSpace(item.Display) != "" {
									right = item.Display + " (" + right + ")"
								}
								if rs := FormatResetCountdownText(item.ResetsAt, m.Now, m.Lang); rs != "" {
									right += " · " + rs
								}
								ui.Text(right).Style(
									s.FontSize(fontSizeXS),
									s.FontFeatures("tnum"),
									s.SingleLine(true),
									s.TextColor(numCol),
								)
							}
						})
					}
				})
			}

			// 5. Metadata footer
			var metaParts []string
			if masked := MaskIdentifier(a.User); masked != "" {
				metaParts = append(metaParts, masked)
			}
			if age := FormatAgeShort(a.LastServedAt, m.Now, m.Lang); age != "" {
				metaParts = append(metaParts, tr(m.Lang, "最近路由 ", "Last routed ")+age)
			}
			if a.Resets != nil && a.Resets.Total() > 0 {
				metaParts = append(metaParts, tr(m.Lang, fmt.Sprintf("重置卡×%d", a.Resets.Total()), fmt.Sprintf("%d resets", a.Resets.Total())))
			}
			if t, ok := ParseRFC3339(a.SignInEnds); ok && t.Sub(m.Now) <= 7*24*time.Hour {
				if t.After(m.Now) {
					metaParts = append(metaParts, tr(m.Lang, "登录 "+FormatDurationCompact(t.Sub(m.Now))+" 后过期", "Sign-in expires in "+FormatDurationCompact(t.Sub(m.Now))))
				} else {
					metaParts = append(metaParts, tr(m.Lang, "登录已过期", "Sign-in expired"))
				}
			}
			if len(metaParts) > 0 {
				ui.Text(strings.Join(metaParts, " · ")).Style(
					s.FontSize(fontSizeXS),
					s.FontFeatures("tnum"),
					s.SingleLine(true),
					s.TextColor(mutedInkColor()),
				)
			}
		})
	})
}

func tabsWindowBlockHeight(w QuotaWindow) int {
	if w.IsNotReadSinceReset() || w.Unlimited || w.Text {
		return 32
	}
	return 48
}

func tabsAccountCardHeight(a AccountQuota, m RenderModel) int {
	// Card chrome: 12px pad ×2 + 1px border ×2 + title/subtitle row.
	h := 54
	if strings.TrimSpace(a.Error) != "" {
		return h + 22
	}
	wins := PrimaryWindows(a, 4)
	for _, w := range wins {
		h += 10 + tabsWindowBlockHeight(w)
	}
	if len(wins) > 0 && m.ShowSparkline {
		if _, pace, ok := MostUrgentWindow(a, m.Now, m.WarnThresholdPct); ok && pace.HasPace {
			h += 10 + 28 // gap + 28px burn-down chart
		}
	}
	if _, _, _, ok := FindMonthlyDailyTarget(a, m.Now); ok {
		h += 10 + 16
	}
	if FormatAccountCostSummary(a, m.Lang) != "" {
		h += 10 + 16
	}
	sec := SecondaryWindows(a, primaryLimitForStyle(m.Style))
	if len(sec) > 0 {
		h += 10 + len(sec)*16
		if len(sec) > 1 {
			h += (len(sec) - 1) * 5
		}
	}
	if hasAccountMetaLine(a, m.Now) {
		h += 10 + 14
	}
	return h
}

func renderTabsView(m RenderModel, cb uiCallbacks) {
	acct, selected := ResolveSelectedAccount(m.Accounts, m.SelectedPin)
	ui.Column().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
		renderTabsStrip(m, cb, selected)
		renderTabsAccountCard(acct, m, cb)
	})
}

func renderTabsStrip(m RenderModel, cb uiCallbacks, selected string) {
	n := len(m.Accounts)
	per := tabsPerRow(n)
	ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
		for start := 0; start < n; start += per {
			end := start + per
			if end > n {
				end = n
			}
			row := append([]AccountQuota(nil), m.Accounts[start:end]...)
			ui.Row().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
				for _, raw := range row {
					a := raw
					pin := a.StableKey()
					active := pin == selected
					bg := s.LightDark(s.RGBA(15, 23, 42, 0.05), s.RGBA(255, 255, 255, 0.05))
					fg := mutedInkColor()
					if active {
						bg = accentTintColor(m.Accent)
						fg = primaryInkColor()
					}
					el := ui.Row().Style(
						s.Grow(1),
						s.Align(s.Center),
						s.Justify(s.Center),
						s.Gap(4),
						s.Padding(5, 6),
						s.Radius(7),
						s.Background(bg),
						s.Hover(s.Background(s.LightDark(s.RGBA(15, 23, 42, 0.08), s.RGBA(255, 255, 255, 0.08)))),
					).OnClick(func() {
						if cb.OnSelectAccount != nil {
							cb.OnSelectAccount(pin)
						}
					}).Children(func() {
						providerIconElement(m, a, 13, 5)
						ui.Text(a.CompactDisplayTitle()).Style(
							s.FontSize(fontSizeXS),
							s.FontWeight(s.Medium),
							s.SingleLine(true),
							s.TextColor(fg),
						)
					})
					el.Tooltip(a.DisplayTitle())
				}
			})
		}
	})
}

func renderTabsAccountCard(a AccountQuota, m RenderModel, cb uiCallbacks) {
	staleStr := a.StaleTimestamp()
	stale := staleStr != ""
	displayName := a.CompactDisplayTitle()
	ui.Column().Style(
		s.Width(s.Fill),
		s.Gap(10),
		s.Padding(12, 12),
		s.Radius(10),
		s.Background(s.LightDark(s.RGBA(255, 255, 255, 0.82), s.RGBA(255, 255, 255, 0.05))),
		s.BorderWidth(1),
		s.BorderColor(s.LightDark(s.RGBA(15, 23, 42, 0.06), s.RGBA(255, 255, 255, 0.07))),
	).ContextMenu(func(menu *ui.Menu) {
		idx := 0
		for i, other := range m.Accounts {
			if other.StableKey() == a.StableKey() {
				idx = i
				break
			}
		}
		buildAccountCardMenu(menu, m, cb, a, idx, len(m.Accounts))
	}).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8)).Children(func() {
			ui.Row().Style(s.Align(s.Center), s.Gap(7), s.Grow(1)).Children(func() {
				providerIconElement(m, a, 18, 6)
				ui.Column().Style(s.Gap(1), s.Grow(1)).Children(func() {
					ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
						ui.Text(displayName).Style(
							s.FontSize(fontSizeXL),
							s.FontWeight(s.Semibold),
							s.SingleLine(true),
							s.TextColor(primaryInkColor()),
						)
						if plan := strings.TrimSpace(a.Plan); m.ShowPlanBadge && plan != "" && !strings.EqualFold(plan, displayName) {
							ui.Text(plan).Style(
								s.FontSize(fontSizeXS),
								s.NoShrink(true),
								s.Padding(1, 5),
								s.Radius(4),
								s.Background(s.LightDark(s.RGBA(0, 0, 0, 0.05), s.RGBA(255, 255, 255, 0.07))),
								s.TextColor(secondaryInkColor()),
							)
						}
						renderResetsBadge(a, m.Now, m.Lang)
					})
					sub := tr(m.Lang, "刚刚更新", "Updated just now")
					if age := FormatAgeShort(a.ReadAt, m.Now, m.Lang); age != "" {
						sub = tr(m.Lang, "更新于 ", "Updated ") + age
					} else if !m.UpdatedAt.IsZero() {
						sub = tr(m.Lang, "更新于 ", "Updated ") + FormatAgeShort(m.UpdatedAt.UTC().Format(time.RFC3339), m.Now, m.Lang)
					}
					if extra := AccountSubtitle(a, m.Accounts); extra != "" {
						sub += " · " + extra
					}
					ui.Text(sub).Style(
						s.FontSize(fontSizeSM),
						s.SingleLine(true),
						s.TextColor(mutedInkColor()),
					)
				})
			})
			if a.Kind == "balance" && strings.TrimSpace(a.Balance) != "" {
				balCol := balanceValueColor(a.Balance)
				if stale {
					balCol = mutedInkColor()
				}
				ui.Text(a.Balance).Style(
					s.FontSize(fontSize2XL),
					s.FontWeight(s.Semibold),
					s.FontFeatures("tnum"),
					s.NoShrink(true),
					s.TextColor(balCol),
				)
			}
		})

		if strings.TrimSpace(a.Error) != "" {
			ui.Text(tr(m.Lang, "无法读取额度 · ", "Could not read quota · ")+a.ShortErrorReason(m.Lang)).Style(
				s.FontSize(fontSizeMD),
				s.TextColor(s.LightDark(s.RGB(154, 92, 16), s.RGB(236, 186, 86))),
			)
			return
		}

		wins := PrimaryWindows(a, 4)
		for _, w := range wins {
			renderTabsWindowBlock(a, w, m, stale, cb)
		}

		if m.ShowSparkline {
			if urgentW, urgentPace, ok := MostUrgentWindow(a, m.Now, m.WarnThresholdPct); ok && urgentPace.HasPace {
				hist := m.History[HistoryKey(a.StableKey(), urgentW.Name)]
				renderBurndownSparkline(urgentW, urgentPace, hist, m.Now, stale, 28)
			}
		}

		if mw, perDay, daysLeft, ok := FindMonthlyDailyTarget(a, m.Now); ok {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
				ui.Text(ShortWindowLabel(mw.Name, m.Lang)+tr(m.Lang, " · 日均预算", " · Daily target")).Style(
					s.FontSize(fontSizeMD),
					s.TextColor(secondaryInkColor()),
				)
				ui.Text(tr(m.Lang,
					fmt.Sprintf("%.1f%%/天 · 余 %d 天", perDay, daysLeft),
					fmt.Sprintf("%.1f%%/day · %dd left", perDay, daysLeft))).Style(
					s.FontSize(fontSizeMD),
					s.FontFeatures("tnum"),
					s.TextColor(primaryInkColor()),
				)
			})
		}

		if costLine := FormatAccountCostSummary(a, m.Lang); costLine != "" {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
				ui.Text(tr(m.Lang, "窗口用量", "Window usage")).Style(s.FontSize(fontSizeMD), s.TextColor(secondaryInkColor()))
				ui.Text(costLine).Style(
					s.FontSize(fontSizeMD),
					s.FontFeatures("tnum"),
					s.SingleLine(true),
					s.TextColor(primaryInkColor()),
				)
			})
		}

		sec := SecondaryWindows(a, primaryLimitForStyle(m.Style))
		if len(sec) > 0 {
			ui.Column().Style(s.Width(s.Fill), s.Gap(5)).Children(func() {
				for _, sw := range sec {
					item := sw
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8)).Children(func() {
						ui.Text(ShortWindowLabel(item.Name, m.Lang)).Style(
							s.FontSize(fontSizeMD),
							s.SingleLine(true),
							s.TextColor(secondaryInkColor()),
						)
						switch {
						case item.Text && strings.TrimSpace(item.Display) != "":
							ui.Text(item.Display).Style(s.FontSize(fontSizeMD), s.FontWeight(s.Medium), s.TextColor(primaryInkColor()))
						case item.Unlimited:
							ui.Text(tr(m.Lang, "∞ 无限额", "∞ Unlimited")).Style(s.FontSize(fontSizeMD), s.TextColor(secondaryInkColor()))
						default:
							numCol := quotaNumberColor(item, m.WarnThresholdPct, stale)
							pct := item.ClampedRemaining()
							if m.PercentMode == "used" {
								pct = item.ClampedUsed()
							}
							right := fmt.Sprintf("%.0f%%", pct)
							if strings.TrimSpace(item.Display) != "" {
								right = item.Display + " (" + right + ")"
							}
							if rs := FormatResetCountdownText(item.ResetsAt, m.Now, m.Lang); rs != "" {
								right += " · " + rs
							}
							ui.Text(right).Style(
								s.FontSize(fontSizeMD),
								s.FontFeatures("tnum"),
								s.SingleLine(true),
								s.TextColor(numCol),
							)
						}
					})
				}
			})
		}

		var metaParts []string
		if masked := MaskIdentifier(a.User); masked != "" {
			metaParts = append(metaParts, masked)
		}
		if age := FormatAgeShort(a.LastServedAt, m.Now, m.Lang); age != "" {
			metaParts = append(metaParts, tr(m.Lang, "最近路由 ", "Last routed ")+age)
		}
		if a.Resets != nil && a.Resets.Total() > 0 {
			metaParts = append(metaParts, tr(m.Lang, fmt.Sprintf("重置卡×%d", a.Resets.Total()), fmt.Sprintf("%d resets", a.Resets.Total())))
		}
		if len(metaParts) > 0 {
			ui.Text(strings.Join(metaParts, " · ")).Style(
				s.FontSize(fontSizeSM),
				s.FontFeatures("tnum"),
				s.SingleLine(true),
				s.TextColor(mutedInkColor()),
			)
		}
	})
}

func renderTabsWindowBlock(a AccountQuota, w QuotaWindow, m RenderModel, stale bool, cb uiCallbacks) {
	pace := ComputePace(w, m.Now, m.WarnThresholdPct)
	ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8)).Children(func() {
			ui.Text(ShortWindowLabel(w.Name, m.Lang)).Style(
				s.FontSize(fontSizeLG),
				s.FontWeight(s.Semibold),
				s.SingleLine(true),
				s.TextColor(primaryInkColor()),
			)
			if m.ShowResetCountdown {
				renderWindowTimeSlot(w, pace, m, stale, cb.OnToggleResetTime)
			}
		})

		switch {
		case w.IsNotReadSinceReset():
			ui.Text(tr(m.Lang, "已重置 · 待重读", "Reset · unread")).Style(s.FontSize(fontSizeMD), s.TextColor(mutedInkColor()))
		case w.Unlimited:
			ui.Text(tr(m.Lang, "∞ 无限额", "∞ Unlimited")).Style(s.FontSize(fontSizeMD), s.TextColor(secondaryInkColor()))
		case w.Text:
			txt := strings.TrimSpace(w.Display)
			if txt == "" {
				txt = "—"
			}
			ui.Text(txt).Style(s.FontSize(fontSizeMD), s.TextColor(primaryInkColor()))
		default:
			used := w.ClampedUsed()
			rem := w.ClampedRemaining()
			barCol := quotaVisualColor(a.Provider, w, m.WarnThresholdPct, m.BarColorMode, stale)
			numCol := quotaNumberColor(w, m.WarnThresholdPct, stale)
			fillPct := rem
			pctText := fmt.Sprintf(tr(m.Lang, "剩 %.0f%%", "%.0f%% left"), rem)
			if m.PercentMode == "used" {
				fillPct = used
				pctText = fmt.Sprintf(tr(m.Lang, "已用 %.0f%%", "%.0f%% used"), used)
			}
			renderPaceBar(fillPct, barCol, pace, m.PercentMode, m.ShowPaceMarks, stale, 6.0, s.Width(s.Fill))
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8)).Children(func() {
				ui.Text(pctText).Style(
					s.FontSize(fontSizeLG),
					s.FontWeight(s.Semibold),
					s.FontFeatures("tnum"),
					s.TextColor(numCol),
				)
				if m.ShowPaceMarks && pace.HasPace && !stale {
					if verdict := FormatPaceVerdictCompact(pace, m.Lang); verdict != "" {
						ui.Text(verdict).Style(
							s.FontSize(fontSizeSM),
							s.SingleLine(true),
							s.TextColor(paceAccentColor(pace.Zone)),
						)
					}
				}
			})
		}
	})
}
