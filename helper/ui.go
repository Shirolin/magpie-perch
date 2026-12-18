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
	glassWindowWidth   = 324
	ringsWindowWidth   = 346
	numbersWindowWidth = 286
	offlineWindowWidth = 268
	maxWindowHeight    = 640
	winCornerRadius    = 8
)

// RenderModel is an immutable UI snapshot fed into reactive signals so every change
// re-renders cleanly on the main thread without partial-state races.
type RenderModel struct {
	Style              string // "glass" | "rings" | "numbers"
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

func detailDrawerHeight(a AccountQuota, m RenderModel) int {
	h := 16 // top divider + padding
	if _, pace, ok := MostUrgentWindow(a, m.Now, m.WarnThresholdPct); ok && pace.HasPace {
		h += 56 // sparkline label + 36px chart + gap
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

// ComputeWindowSize estimates a snug window size (DIPs) that never clips account cards,
// capping at maxWindowHeight (with inner scrolling enabled when exceeded).
func ComputeWindowSize(m RenderModel) (int, int) {
	headerH := 0
	if m.ShowHeader {
		headerH = 22
	}
	if !m.Connected {
		return offlineWindowWidth, 128 - 22 + headerH
	}
	width := glassWindowWidth
	switch m.Style {
	case "numbers":
		width = numbersWindowWidth
	case "rings":
		width = ringsWindowWidth
	}
	if len(m.Accounts) == 0 {
		return width, 86 - 22 + headerH
	}

	if m.Style == "numbers" {
		h := 28 + headerH
		for i, a := range m.Accounts {
			if i > 0 {
				h += 4
			}
			h += 29
			if m.ExpandedPin != "" && a.StableKey() == m.ExpandedPin {
				h += detailDrawerHeight(a, m) + 4
			}
		}
		return numbersWindowWidth, clampInt(h, 74-22+headerH, maxWindowHeight)
	}

	if m.Style == "rings" {
		h := 28 + headerH
		for i, a := range m.Accounts {
			if i > 0 {
				h += 7
			}
			expanded := m.ExpandedPin != "" && a.StableKey() == m.ExpandedPin
			wins := PrimaryWindows(a, 4)
			cardH := 64
			if a.Error != "" || (len(wins) == 0 && strings.TrimSpace(a.Balance) != "") {
				cardH = 48
			}
			if AccountSubtitle(a, m.Accounts) != "" {
				cardH += 13
			}
			if !expanded && m.ShowSparkline {
				if _, pace, ok := MostUrgentWindow(a, m.Now, m.WarnThresholdPct); ok && pace.HasPace {
					cardH += 25
				}
			}
			if expanded {
				cardH += detailDrawerHeight(a, m)
			}
			h += cardH
		}
		return ringsWindowWidth, clampInt(h, 102-22+headerH, maxWindowHeight)
	}

	// Glass style
	h := 28 + headerH
	for i, a := range m.Accounts {
		if i > 0 {
			h += 7
		}
		cardH := 32 // card padding + title line
		switch {
		case a.Error != "":
			cardH += 20
		case a.Kind == "balance" && strings.TrimSpace(a.Balance) != "":
			wins := PrimaryWindows(a, 2)
			cardH += len(wins) * 20
			if len(a.BalanceSplit) > 0 && strings.TrimSpace(a.BalanceSplit[0].Label) != "" {
				cardH += 18
			}
		default:
			cardH += len(PrimaryWindows(a, 4)) * 20
		}
		if m.ExpandedPin != "" && a.StableKey() == m.ExpandedPin {
			cardH += detailDrawerHeight(a, m)
		}
		h += cardH
	}
	return glassWindowWidth, clampInt(h, 98-22+headerH, maxWindowHeight)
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

// balanceValueColor keeps positive credit balances green while zero/depleted
// balances stay neutral so a "$0.00" wallet never reads as healthy.
func balanceValueColor(balance string) s.Color {
	numeric := strings.TrimSpace(balance)
	numeric = strings.TrimLeft(numeric, "$¥€£₩ ")
	numeric = strings.ReplaceAll(numeric, ",", "")
	if v, err := strconv.ParseFloat(numeric, 64); err == nil && v <= 0 {
		return s.LightDark(s.RGBA(20, 24, 34, 0.62), s.RGBA(206, 216, 236, 0.66))
	}
	return s.LightDark(s.RGB(8, 128, 76), s.RGB(52, 224, 148))
}

func accentColor(hex string) s.Color {
	if r, g, b, ok := parseHexRGB(hex); ok {
		return s.RGB(r, g, b)
	}
	return s.RGB(13, 148, 136) // Magpie's default teal accent
}

func accentTintColor(hex string) s.Color {
	if r, g, b, ok := parseHexRGB(hex); ok {
		return s.LightDark(s.RGBA(r, g, b, 0.14), s.RGBA(r, g, b, 0.22))
	}
	return s.LightDark(s.RGBA(13, 148, 136, 0.14), s.RGBA(13, 148, 136, 0.24))
}

func accentBorderColor(hex string) s.Color {
	r, g, b, ok := parseHexRGB(hex)
	if !ok {
		return s.LightDark(s.RGBA(0, 0, 0, 0.10), s.RGBA(255, 255, 255, 0.15))
	}
	return s.LightDark(s.RGBA(r, g, b, 0.32), s.RGBA(r, g, b, 0.46))
}

func quotaBarColor(used float64, warnPct int, credits bool) s.Color {
	if warnPct <= 0 {
		warnPct = 80
	}
	if credits && used >= 100 {
		return s.LightDark(s.RGB(10, 106, 176), s.RGB(82, 186, 255))
	}
	switch {
	case used >= 100:
		return s.LightDark(s.RGB(214, 38, 48), s.RGB(255, 92, 92))
	case used >= float64(warnPct):
		return s.LightDark(s.RGB(164, 94, 0), s.RGB(255, 186, 62))
	default:
		return s.LightDark(s.RGB(8, 128, 76), s.RGB(52, 224, 148))
	}
}

// glassVeilColor maps user opacity slider (0.30..1.00) to the background veil alpha
// painted over Windows 11 Acrylic while keeping window-level Opacity = 1.0 so DWM never
// disables Acrylic blur.
func glassVeilColor(styleMode string, opacity float64) s.Color {
	t := float32((opacity - 0.30) / 0.70)
	if t < 0 {
		t = 0
	}
	if t > 1 {
		t = 1
	}
	if styleMode == "numbers" {
		return s.LightDark(
			s.RGBA(248, 250, 254, 0.34+0.54*t),
			s.RGBA(16, 19, 27, 0.28+0.58*t),
		)
	}
	return s.LightDark(
		s.RGBA(248, 250, 255, 0.22+0.56*t),
		s.RGBA(16, 19, 27, 0.16+0.56*t),
	)
}

type uiCallbacks struct {
	OnRefresh           func()
	OnSetStyle          func(string)
	OnToggleStyle       func()
	OnSetOpacity        func(float64)
	OnTogglePercentMode func()
	OnTogglePriority    func()
	OnToggleResetTime   func()
	OnToggleExpand      func(string)
	OnToggleLock        func()
	OnHide              func()
	OnQuit              func()
	OnAccountAction     func(AccountAction)
}

func buildAccountsMenu(menu *ui.Menu, m RenderModel, cb uiCallbacks) {
	followAction := actionFollowOn
	if m.AccountsFollow {
		followAction = actionFollowOff
	}
	menu.Item(tr(m.Lang, "跟随 Magpie 托盘面板", "Follow Magpie tray panel")).
		Subtitle(tr(m.Lang, "手动调整会自动取消跟随", "Manual changes turn Follow off")).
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

func renderHUDView(modelSig *ui.Signal[RenderModel], cb uiCallbacks) {
	ctx := ui.Current()
	ctx.Root().Style(s.Background(s.Transparent), s.Width(s.Fill), s.Height(s.Fill))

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

		menu.Submenu(tr(m.Lang, "外观样式", "Style"), func(sm *ui.Menu) {
			styles := []struct {
				id, label string
			}{
				{"glass", tr(m.Lang, "玻璃卡片（步调进度条）", "Glass (pace bars)")},
				{"rings", tr(m.Lang, "紧凑圆环（Magpie 风格）", "Rings (Magpie style)")},
				{"numbers", tr(m.Lang, "极简微仪表（超紧凑）", "Numbers (micro meters)")},
			}
			for _, st := range styles {
				item := st
				sm.Item(item.label).Checked(m.Style == item.id).OnClick(func() {
					if cb.OnSetStyle != nil {
						cb.OnSetStyle(item.id)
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
		menu.Item(tr(m.Lang, "优先关注排序", "Priority sort")).Checked(m.PrioritySort).OnClick(cb.OnTogglePriority)
		menu.Item(tr(m.Lang, "显示绝对重置时间", "Absolute reset time")).Checked(m.ResetTimeAbsolute).OnClick(cb.OnToggleResetTime)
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
		menu.Item(tr(m.Lang, "隐藏到托盘", "Hide to tray")).OnClick(cb.OnHide)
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

			body := ui.ScrollView().Style(
				s.Width(s.Fill),
				s.Grow(1),
				s.Padding(0, 11, 10, 11),
			).KeepScrollbars(true).ScrollbarStyle(ui.ScrollbarStyle{
				TrackWidth:     10,
				ThumbWidth:     4,
				MaxLengthRatio: 0.45,
				Thumb:          s.LightDark(s.RGBA(0, 0, 0, 0.20), s.RGBA(255, 255, 255, 0.22)),
				Hover:          s.LightDark(s.RGBA(0, 0, 0, 0.34), s.RGBA(255, 255, 255, 0.38)),
				Active:         s.LightDark(s.RGBA(0, 0, 0, 0.48), s.RGBA(255, 255, 255, 0.52)),
			}).ScrollbarInsets(s.Pad(2, 0, 8, 0))
			body.Children(func() {
				switch m.Style {
				case "numbers":
					renderNumbersList(m, cb)
				case "rings":
					renderRingsCards(m, cb)
				default:
					renderGlassCards(m, cb)
				}
			})
		})
	})
}

func renderHeaderPill(label string, active bool, accentHex string, tooltip string, onClick func()) {
	bg := s.LightDark(s.RGBA(0, 0, 0, 0.055), s.RGBA(255, 255, 255, 0.08))
	fg := s.LightDark(s.RGBA(20, 24, 34, 0.68), s.RGBA(210, 222, 242, 0.72))
	if active {
		bg = accentTintColor(accentHex)
		fg = accentColor(accentHex)
	}
	el := ui.Box().Style(
		s.Padding(1.5, 5.5),
		s.Radius(4),
		s.Background(bg),
		s.Hover(s.Background(s.LightDark(s.RGBA(0, 0, 0, 0.10), s.RGBA(255, 255, 255, 0.15)))),
	).OnClick(func() {
		if onClick != nil {
			onClick()
		}
	}).Children(func() {
		ui.Text(label).Style(
			s.FontSize(9),
			s.FontWeight(s.Medium),
			s.SingleLine(true),
			s.TextColor(fg),
		)
	})
	if tooltip != "" {
		el.Tooltip(tooltip)
	}
}

func renderHeader(m RenderModel, cb uiCallbacks) {
	ui.Row().Style(
		s.Width(s.Fill),
		s.Padding(0, 11),
		s.Align(s.Center),
		s.Justify(s.SpaceBetween),
		s.Gap(6),
	).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
			dotColor := accentColor(m.Accent)
			if !m.Connected {
				dotColor = s.LightDark(s.RGB(214, 48, 58), s.RGB(255, 96, 96))
			} else if m.Refreshing {
				dotColor = s.LightDark(s.RGB(206, 128, 0), s.RGB(255, 190, 64))
			}
			ui.Box().Style(
				s.Width(s.Px(6)),
				s.Height(s.Px(6)),
				s.Radius(3),
				s.Background(dotColor),
			)
			title := tr(m.Lang, "栖木", "Perch")
			if m.Style != "numbers" {
				title = tr(m.Lang, "栖木 · Perch", "Perch · Quota")
			}
			ui.Text(title).Style(
				s.FontSize(11),
				s.FontWeight(s.Semibold),
				s.TextColor(s.LightDark(s.RGBA(18, 22, 30, 0.86), s.RGBA(240, 244, 255, 0.88))),
			)
			if m.Locked {
				ui.Text(tr(m.Lang, "锁", "Lock")).Style(
					s.FontSize(8.5),
					s.Padding(1, 4),
					s.Radius(3),
					s.Background(s.LightDark(s.RGBA(0, 0, 0, 0.06), s.RGBA(255, 255, 255, 0.10))),
					s.TextColor(s.LightDark(s.RGBA(20, 24, 34, 0.62), s.RGBA(214, 224, 242, 0.70))),
				)
			}
		})

		ui.Row().Style(s.Align(s.Center), s.Gap(4)).Children(func() {
			if m.Connected && len(m.Accounts) > 0 {
				prioLabel := tr(m.Lang, "全部", "All")
				if m.PrioritySort {
					prioLabel = tr(m.Lang, "优先", "Prio")
				}
				renderHeaderPill(
					prioLabel,
					m.PrioritySort,
					m.Accent,
					tr(m.Lang, "点击切换：按紧迫度优先排序 / 默认顺序", "Toggle priority sort vs default order"),
					cb.OnTogglePriority,
				)

				modeLabel := tr(m.Lang, "剩余", "Left")
				if m.PercentMode == "used" {
					modeLabel = tr(m.Lang, "已用", "Used")
				}
				renderHeaderPill(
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
				el := ui.Box().Style(
					s.Padding(1.5, 3),
					s.Radius(4),
					s.Hover(s.Background(s.LightDark(s.RGBA(0, 0, 0, 0.06), s.RGBA(255, 255, 255, 0.10)))),
				).OnClick(func() {
					if cb.OnRefresh != nil && !m.Refreshing {
						cb.OnRefresh()
					}
				}).Children(func() {
					ui.Text(rightText).Style(
						s.FontSize(9),
						s.FontFeatures("tnum"),
						s.SingleLine(true),
						s.TextColor(s.LightDark(s.RGBA(20, 24, 34, 0.58), s.RGBA(205, 215, 235, 0.64))),
					)
				})
				el.Tooltip(rightTip)
			}
		})
	})
}

func renderOfflineCard(m RenderModel) {
	ui.Box().Style(s.Width(s.Fill), s.Padding(0, 11, 10, 11)).Children(func() {
		ui.Column().Style(
			s.Width(s.Fill),
			s.Padding(12, 12),
			s.Gap(4),
			s.Radius(8),
			s.Align(s.Center),
			s.Background(s.LightDark(s.RGBA(255, 255, 255, 0.48), s.RGBA(255, 255, 255, 0.06))),
			s.BorderWidth(1),
			s.BorderColor(s.LightDark(s.RGBA(214, 48, 58, 0.22), s.RGBA(255, 96, 96, 0.24))),
		).Children(func() {
			ui.Text(tr(m.Lang, "Magpie 未运行", "Magpie is not running")).Style(
				s.FontSize(12.5),
				s.FontWeight(s.Semibold),
				s.TextColor(s.LightDark(s.RGB(190, 34, 44), s.RGB(255, 118, 118))),
			)
			ui.Text(tr(m.Lang,
				fmt.Sprintf("127.0.0.1:%d · 正在自动重连…", m.GatewayPort),
				fmt.Sprintf("127.0.0.1:%d · reconnecting…", m.GatewayPort))).Style(
				s.FontSize(10),
				s.FontFeatures("tnum"),
				s.TextColor(s.LightDark(s.RGBA(24, 28, 38, 0.62), s.RGBA(212, 222, 240, 0.64))),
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
			s.Background(s.LightDark(s.RGBA(255, 255, 255, 0.42), s.RGBA(255, 255, 255, 0.05))),
		).Children(func() {
			ui.Text(tr(m.Lang, "暂无可展示的额度账号", "No quota accounts to show")).Style(
				s.FontSize(11),
				s.TextColor(s.LightDark(s.RGBA(24, 28, 38, 0.62), s.RGBA(212, 222, 240, 0.64))),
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
	bg := s.LightDark(s.RGBA(0, 0, 0, 0.06), s.RGBA(255, 255, 255, 0.09))
	fg := s.LightDark(s.RGBA(24, 28, 38, 0.68), s.RGBA(206, 220, 242, 0.78))
	if urgent {
		bg = s.LightDark(s.RGBA(206, 128, 0, 0.14), s.RGBA(255, 190, 64, 0.20))
		fg = s.LightDark(s.RGB(162, 90, 6), s.RGB(255, 196, 86))
	}
	ui.Text(fmt.Sprintf("↻%d", a.Resets.Total())).Style(
		s.FontSize(8.5),
		s.FontWeight(s.Semibold),
		s.FontFeatures("tnum"),
		s.SingleLine(true),
		s.NoShrink(true),
		s.Padding(1, 4),
		s.Radius(4),
		s.Background(bg),
		s.TextColor(fg),
	).Tooltip(tip)
}

func formatWindowTimeSlot(w QuotaWindow, pace WindowPace, m RenderModel) (text string, col s.Color, tip string) {
	muted := s.LightDark(s.RGBA(20, 24, 34, 0.62), s.RGBA(204, 216, 236, 0.66))
	if w.IsNotReadSinceReset() {
		return tr(m.Lang, "已重置", "Reset"), muted, tr(m.Lang, "窗口已过重置时间，尚未重新读取", "Window reset passed; not read since")
	}
	if m.ShowPaceMarks && pace.HasPace && pace.Zone == PaceHot && pace.RunsOutIn > 0 {
		hotCol := s.LightDark(s.RGB(214, 38, 48), s.RGB(255, 108, 108))
		resetDesc := FormatResetCountdown(w.ResetsAt, m.Now, m.Lang)
		if resetDesc != "" {
			tip = tr(m.Lang, "按当前速度预计提前耗尽 · 原重置 ", "Projected to run out early · resets ") + resetDesc
		}
		return FormatRunsOutETA(pace.RunsOutIn, m.Lang), hotCol, tip
	}
	if expTxt, ok := FormatExpiryCountdown(w.RunsOutAt, w.ResetsAt, m.Now, m.Lang); ok {
		warnCol := s.LightDark(s.RGB(164, 94, 0), s.RGB(255, 190, 74))
		return expTxt, warnCol, tr(m.Lang, "积分包早于重置时间过期", "Credit package expires before reset")
	}
	if m.ResetTimeAbsolute {
		abs := FormatResetAbsolute(w.ResetsAt, m.Now, m.Lang)
		if abs == "" {
			return "—", muted, ""
		}
		return abs, muted, tr(m.Lang, "点击切换为倒计时", "Click for countdown")
	}
	rs := FormatResetCountdown(w.ResetsAt, m.Now, m.Lang)
	if rs == "" {
		return "—", muted, ""
	}
	return rs, muted, tr(m.Lang, "点击切换为绝对时刻", "Click for exact time")
}

func cardSurfaceStyle(a AccountQuota, m RenderModel, expanded bool) []s.Attr {
	bg := s.LightDark(s.RGBA(255, 255, 255, 0.52), s.RGBA(255, 255, 255, 0.055))
	border := s.LightDark(s.RGBA(0, 0, 0, 0.06), s.RGBA(255, 255, 255, 0.09))
	if expanded {
		bg = s.LightDark(s.RGBA(255, 255, 255, 0.66), s.RGBA(255, 255, 255, 0.085))
		border = accentBorderColor(m.Accent)
	} else if a.Last {
		border = accentBorderColor(m.Accent)
	}
	return []s.Attr{
		s.Width(s.Fill),
		s.Gap(5),
		s.Padding(7, 9),
		s.Radius(8),
		s.Background(bg),
		s.BorderWidth(1),
		s.BorderColor(border),
	}
}

func renderActiveAccentEdge(a AccountQuota, m RenderModel) {
	if !a.Last {
		return
	}
	ui.Box().Style(
		s.Width(s.Px(2.5)),
		s.Height(s.Px(12)),
		s.Radius(1.5),
		s.NoShrink(true),
		s.Background(accentColor(m.Accent)),
	).Tooltip(tr(m.Lang, "最近路由账号", "Most recently routed account"))
}

func renderGlassCards(m RenderModel, cb uiCallbacks) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(7)).Children(func() {
		for idx, acct := range m.Accounts {
			a := acct
			cardIdx := idx
			cardTotal := len(m.Accounts)
			pin := a.StableKey()
			expanded := m.ExpandedPin != "" && m.ExpandedPin == pin

			ui.Column().Style(cardSurfaceStyle(a, m, expanded)...).ContextMenu(func(menu *ui.Menu) {
				buildAccountCardMenu(menu, m, cb, a, cardIdx, cardTotal)
			}).Children(func() {
				wins := PrimaryWindows(a, 4)

				// Clickable account title row (toggles detail drawer without blocking drag elsewhere)
				ui.Row().Style(
					s.Width(s.Fill),
					s.Align(s.Center),
					s.Justify(s.SpaceBetween),
					s.Gap(5),
				).OnClick(func() {
					if cb.OnToggleExpand != nil {
						cb.OnToggleExpand(pin)
					}
				}).Children(func() {
					ui.Row().Style(s.Align(s.Center), s.Gap(5), s.Grow(1)).Children(func() {
						renderActiveAccentEdge(a, m)
						providerIconElement(m, a, 15, 6)
						ui.Text(a.DisplayTitle()).Style(
							s.FontSize(11.5),
							s.FontWeight(s.Semibold),
							s.SingleLine(true),
							s.TextColor(s.LightDark(s.RGB(18, 22, 30), s.RGB(244, 247, 255))),
						)
						if sub := AccountSubtitle(a, m.Accounts); sub != "" {
							ui.Text(sub).Style(
								s.FontSize(9),
								s.SingleLine(true),
								s.TextColor(s.LightDark(s.RGBA(24, 28, 38, 0.54), s.RGBA(198, 210, 232, 0.58))),
							)
						}
						if plan := strings.TrimSpace(a.Plan); m.ShowPlanBadge && plan != "" && !strings.EqualFold(plan, a.DisplayTitle()) {
							ui.Text(plan).Style(
								s.FontSize(8.5),
								s.SingleLine(true),
								s.NoShrink(true),
								s.Padding(1, 5),
								s.Radius(4),
								s.Background(s.LightDark(s.RGBA(0, 0, 0, 0.06), s.RGBA(255, 255, 255, 0.09))),
								s.TextColor(s.LightDark(s.RGBA(24, 28, 38, 0.62), s.RGBA(212, 222, 242, 0.68))),
							)
						}
						renderResetsBadge(a, m.Now, m.Lang)
					})

					ui.Row().Style(s.Align(s.Center), s.Gap(4), s.NoShrink(true)).Children(func() {
						if a.Kind == "balance" && strings.TrimSpace(a.Balance) != "" {
							ui.Text(a.Balance).Style(
								s.FontSize(11.5),
								s.FontWeight(s.Semibold),
								s.FontFeatures("tnum"),
								s.NoShrink(true),
								s.TextColor(balanceValueColor(a.Balance)),
							)
						} else if stale := a.StaleTimestamp(); stale != "" {
							age := FormatAgeShort(stale, m.Now, m.Lang)
							if age == "" {
								age = tr(m.Lang, "旧数据", "Stale")
							} else {
								age = tr(m.Lang, "旧·", "Stale·") + age
							}
							ui.Text(age).Style(
								s.FontSize(8.5),
								s.FontFeatures("tnum"),
								s.NoShrink(true),
								s.Padding(1, 4),
								s.Radius(4),
								s.Background(s.LightDark(s.RGBA(206, 128, 0, 0.12), s.RGBA(255, 190, 64, 0.16))),
								s.TextColor(s.LightDark(s.RGB(152, 86, 12), s.RGB(255, 198, 90))),
							)
						} else if len(wins) == 0 && strings.TrimSpace(a.Error) == "" {
							ui.Text(tr(m.Lang, "暂无用量窗口", "No usage windows")).Style(
								s.FontSize(9.5),
								s.SingleLine(true),
								s.NoShrink(true),
								s.TextColor(s.LightDark(s.RGBA(24, 28, 38, 0.62), s.RGBA(200, 212, 232, 0.62))),
							)
						}

						chev := "›"
						if expanded {
							chev = "▾"
						}
						ui.Text(chev).Style(
							s.FontSize(10),
							s.NoShrink(true),
							s.TextColor(s.LightDark(s.RGBA(24, 28, 38, 0.36), s.RGBA(200, 214, 238, 0.40))),
						)
					})
				})

				// Error state (unknown != exhausted)
				if strings.TrimSpace(a.Error) != "" {
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
						ui.Text(tr(m.Lang, "无法读取额度", "Could not read quota")).Style(
							s.FontSize(10),
							s.TextColor(s.LightDark(s.RGB(152, 86, 12), s.RGB(255, 186, 92))),
						)
						ui.Text(tr(m.Lang, "未知", "Unknown")).Style(
							s.FontSize(9),
							s.FontWeight(s.Semibold),
							s.Padding(1, 6),
							s.Radius(4),
							s.Background(s.LightDark(s.RGBA(168, 96, 20, 0.10), s.RGBA(255, 186, 92, 0.15))),
							s.TextColor(s.LightDark(s.RGB(152, 86, 12), s.RGB(255, 186, 92))),
						)
					})
					if expanded {
						renderAccountDetailDrawer(a, m, cb)
					}
					return
				}

				if len(wins) == 0 {
					if a.Kind == "balance" && strings.TrimSpace(a.Balance) != "" {
						if len(a.BalanceSplit) > 0 && strings.TrimSpace(a.BalanceSplit[0].Label) != "" {
							ui.Text(a.BalanceSplit[0].Label).Style(
								s.FontSize(9.5),
								s.SingleLine(true),
								s.TextColor(s.LightDark(s.RGBA(24, 28, 38, 0.60), s.RGBA(200, 212, 232, 0.60))),
							)
						}
					}
					if expanded {
						renderAccountDetailDrawer(a, m, cb)
					}
					return
				}

				for _, w := range wins {
					winItem := w
					pace := ComputePace(winItem, m.Now, m.WarnThresholdPct)
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
						ui.Text(ShortWindowLabel(winItem.Name, m.Lang)).Style(
							s.Width(s.Px(50)),
							s.NoShrink(true),
							s.FontSize(10),
							s.SingleLine(true),
							s.TextColor(s.LightDark(s.RGBA(20, 24, 34, 0.66), s.RGBA(210, 220, 240, 0.68))),
						)

						switch {
						case winItem.IsNotReadSinceReset():
							ui.Text(tr(m.Lang, "已重置 · 待重读", "Reset · unread")).Style(
								s.Grow(1),
								s.FontSize(9.5),
								s.TextColor(s.LightDark(s.RGBA(24, 28, 38, 0.56), s.RGBA(196, 210, 232, 0.60))),
							)
						case winItem.Unlimited:
							ui.Text(tr(m.Lang, "∞ 无限额", "∞ Unlimited")).Style(
								s.Grow(1),
								s.FontSize(10),
								s.TextColor(s.LightDark(s.RGB(8, 128, 76), s.RGB(52, 224, 148))),
							)
						case winItem.Text:
							txt := strings.TrimSpace(winItem.Display)
							if txt == "" {
								txt = "—"
							}
							ui.Text(txt).Style(
								s.Grow(1),
								s.FontSize(10),
								s.SingleLine(true),
								s.TextColor(s.LightDark(s.RGB(32, 36, 46), s.RGB(224, 232, 245))),
							)
						case winItem.Balance != nil:
							txt := strings.TrimSpace(winItem.BalanceText)
							if txt == "" {
								txt = fmt.Sprintf("%.0f %s", *winItem.Balance, winItem.Unit)
							}
							ui.Text(strings.TrimSpace(txt)).Style(
								s.Grow(1),
								s.FontSize(10),
								s.FontFeatures("tnum"),
								s.TextColor(s.LightDark(s.RGB(8, 128, 76), s.RGB(52, 224, 148))),
							)
						default:
							used := winItem.ClampedUsed()
							rem := winItem.ClampedRemaining()
							col := quotaSmartColor(winItem, pace, m.WarnThresholdPct, m.ShowPaceMarks)

							fillPct := rem
							pctText := fmt.Sprintf("%.0f%%", rem)
							if m.PercentMode == "used" {
								fillPct = used
								pctText = fmt.Sprintf("%.0f%%", used)
							}
							if winItem.Credits && used >= 100 {
								pctText = tr(m.Lang, "赠额", "Bonus")
							}

							renderPaceBar(fillPct, col, pace, m.PercentMode, m.ShowPaceMarks, 6, s.Grow(1))

							ui.Text(pctText).Style(
								s.Width(s.Px(33)),
								s.NoShrink(true),
								s.TextAlign(s.End),
								s.FontSize(10.5),
								s.FontWeight(s.Semibold),
								s.FontFeatures("tnum"),
								s.TextColor(col),
							)

							if m.ShowResetCountdown {
								ts, tCol, tTip := formatWindowTimeSlot(winItem, pace, m)
								timeEl := ui.Box().Style(
									s.Width(s.Px(64)),
									s.NoShrink(true),
									s.Align(s.End),
									s.Radius(3),
									s.Hover(s.Background(s.LightDark(s.RGBA(0, 0, 0, 0.05), s.RGBA(255, 255, 255, 0.08)))),
								).OnClick(func() {
									if cb.OnToggleResetTime != nil {
										cb.OnToggleResetTime()
									}
								}).Children(func() {
									ui.Text(ts).Style(
										s.TextAlign(s.End),
										s.FontSize(9.5),
										s.FontFeatures("tnum"),
										s.SingleLine(true),
										s.TextColor(tCol),
									)
								})
								if tTip != "" {
									timeEl.Tooltip(tTip)
								}
							}
						}
					})
				}

				if expanded {
					renderAccountDetailDrawer(a, m, cb)
				}
			})
		}
	})
}

func formatMergedResetLine(wins []QuotaWindow, m RenderModel) string {
	var parts []string
	seen := map[string]bool{}
	for i, w := range wins {
		if i >= 2 || strings.TrimSpace(w.ResetsAt) == "" {
			continue
		}
		var val string
		if m.ResetTimeAbsolute {
			val = FormatResetAbsolute(w.ResetsAt, m.Now, m.Lang)
		} else {
			val = FormatResetCountdown(w.ResetsAt, m.Now, m.Lang)
		}
		if val == "" || seen[val] {
			continue
		}
		seen[val] = true
		if i == 0 {
			if m.ResetTimeAbsolute {
				parts = append(parts, tr(m.Lang, "重置 ", "Resets ")+val)
			} else {
				parts = append(parts, val)
			}
		} else {
			parts = append(parts, MicroWindowLabel(w.Name, m.Lang)+" "+val)
		}
	}
	return strings.Join(parts, " · ")
}

func renderRingsCards(m RenderModel, cb uiCallbacks) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(7)).Children(func() {
		for idx, acct := range m.Accounts {
			a := acct
			cardIdx := idx
			cardTotal := len(m.Accounts)
			pin := a.StableKey()
			expanded := m.ExpandedPin != "" && m.ExpandedPin == pin

			ui.Column().Style(cardSurfaceStyle(a, m, expanded)...).ContextMenu(func(menu *ui.Menu) {
				buildAccountCardMenu(menu, m, cb, a, cardIdx, cardTotal)
			}).Children(func() {
				wins := PrimaryWindows(a, 4)
				urgentW, urgentPace, hasUrgent := MostUrgentWindow(a, m.Now, m.WarnThresholdPct)

				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(8)).Children(func() {
					// Left column: clickable title + meta + reset line + pace verdict
					ui.Column().Style(s.Grow(1), s.Gap(2.5)).OnClick(func() {
						if cb.OnToggleExpand != nil {
							cb.OnToggleExpand(pin)
						}
					}).Children(func() {
						ui.Row().Style(s.Align(s.Center), s.Gap(5)).Children(func() {
							renderActiveAccentEdge(a, m)
							providerIconElement(m, a, 15, 6)
							ui.Text(a.DisplayTitle()).Style(
								s.FontSize(11.5),
								s.FontWeight(s.Semibold),
								s.SingleLine(true),
								s.TextColor(s.LightDark(s.RGB(18, 22, 30), s.RGB(244, 247, 255))),
							)
							if plan := strings.TrimSpace(a.Plan); m.ShowPlanBadge && plan != "" && !strings.EqualFold(plan, a.DisplayTitle()) {
								ui.Text(plan).Style(
									s.FontSize(8.5),
									s.SingleLine(true),
									s.NoShrink(true),
									s.Padding(1, 4.5),
									s.Radius(4),
									s.Background(s.LightDark(s.RGBA(0, 0, 0, 0.06), s.RGBA(255, 255, 255, 0.09))),
									s.TextColor(s.LightDark(s.RGBA(24, 28, 38, 0.62), s.RGBA(212, 222, 242, 0.68))),
								)
							}
							renderResetsBadge(a, m.Now, m.Lang)
							chev := "›"
							if expanded {
								chev = "▾"
							}
							ui.Text(chev).Style(
								s.FontSize(9.5),
								s.NoShrink(true),
								s.TextColor(s.LightDark(s.RGBA(24, 28, 38, 0.36), s.RGBA(200, 214, 238, 0.40))),
							)
						})

						if sub := AccountSubtitle(a, m.Accounts); sub != "" {
							ui.Text(sub).Style(
								s.FontSize(9),
								s.SingleLine(true),
								s.TextColor(s.LightDark(s.RGBA(24, 28, 38, 0.54), s.RGBA(198, 210, 232, 0.58))),
							)
						}

						switch {
						case strings.TrimSpace(a.Error) != "":
							ui.Text(tr(m.Lang, "无法读取额度 · 未知", "Could not read · Unknown")).Style(
								s.FontSize(9.5),
								s.TextColor(s.LightDark(s.RGB(152, 86, 12), s.RGB(255, 186, 92))),
							)
						case len(wins) == 0 && a.Kind == "balance":
							if len(a.BalanceSplit) > 0 && strings.TrimSpace(a.BalanceSplit[0].Label) != "" {
								ui.Text(a.BalanceSplit[0].Label).Style(
									s.FontSize(9.5),
									s.SingleLine(true),
									s.TextColor(s.LightDark(s.RGBA(24, 28, 38, 0.58), s.RGBA(200, 212, 232, 0.60))),
								)
							}
						default:
							if m.ShowResetCountdown {
								if rl := formatMergedResetLine(wins, m); rl != "" {
									ui.Text(rl).Style(
										s.FontSize(9),
										s.FontFeatures("tnum"),
										s.SingleLine(true),
										s.TextColor(s.LightDark(s.RGBA(20, 24, 34, 0.60), s.RGBA(202, 214, 236, 0.64))),
									)
								}
							}
							if hasUrgent && m.ShowPaceMarks && urgentPace.HasPace {
								if summary := FormatPaceSummary(urgentPace, m.Lang); summary != "" {
									ui.Text(summary).Style(
										s.FontSize(9),
										s.FontWeight(s.Medium),
										s.SingleLine(true),
										s.TextColor(quotaSmartColor(urgentW, urgentPace, m.WarnThresholdPct, true)),
									)
								}
							} else if stale := a.StaleTimestamp(); stale != "" {
								ui.Text(tr(m.Lang, "旧数据 · ", "Stale · ") + FormatAgeShort(stale, m.Now, m.Lang)).Style(
									s.FontSize(9),
									s.SingleLine(true),
									s.TextColor(s.LightDark(s.RGB(152, 86, 12), s.RGB(255, 198, 90))),
								)
							}
						}
					})

					// Right side: crisp circular rings (or balance readout)
					if a.Error == "" {
						if a.Kind == "balance" && strings.TrimSpace(a.Balance) != "" && len(wins) == 0 {
							ui.Text(a.Balance).Style(
								s.FontSize(13),
								s.FontWeight(s.Bold),
								s.FontFeatures("tnum"),
								s.NoShrink(true),
								s.TextColor(balanceValueColor(a.Balance)),
							)
						} else if len(wins) > 0 {
							ringSize := float32(40)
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
									renderQuotaRing(winItem, pace, m, ringSize)
								}
							})
						}
					}
				})

				// Compact inline burn-down sparkline when collapsed (matches Magpie native tray panel)
				if !expanded && m.ShowSparkline && hasUrgent && urgentPace.HasPace {
					hist := m.History[HistoryKey(pin, urgentW.Name)]
					renderBurndownSparkline(urgentW, urgentPace, hist, m.Now, 22)
				}

				if expanded {
					renderAccountDetailDrawer(a, m, cb)
				}
			})
		}
	})
}

func renderNumbersList(m RenderModel, cb uiCallbacks) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
		for idx, acct := range m.Accounts {
			a := acct
			rowIdx := idx
			rowTotal := len(m.Accounts)
			pin := a.StableKey()
			expanded := m.ExpandedPin != "" && m.ExpandedPin == pin

			rowBg := s.Transparent
			if expanded {
				rowBg = s.LightDark(s.RGBA(255, 255, 255, 0.56), s.RGBA(255, 255, 255, 0.08))
			}

			ui.Column().Style(
				s.Width(s.Fill),
				s.Radius(6),
				s.Padding(3, 5),
				s.Gap(4),
				s.Background(rowBg),
				s.Hover(s.Background(s.LightDark(s.RGBA(0, 0, 0, 0.04), s.RGBA(255, 255, 255, 0.06)))),
			).ContextMenu(func(menu *ui.Menu) {
				buildAccountCardMenu(menu, m, cb, a, rowIdx, rowTotal)
			}).Children(func() {
				ui.Row().Style(
					s.Width(s.Fill),
					s.Align(s.Center),
					s.Justify(s.SpaceBetween),
					s.Gap(6),
				).Children(func() {
					// Left clickable account label (toggles detail drawer)
					ui.Row().Style(s.Align(s.Center), s.Gap(5), s.Grow(1)).OnClick(func() {
						if cb.OnToggleExpand != nil {
							cb.OnToggleExpand(pin)
						}
					}).Children(func() {
						renderActiveAccentEdge(a, m)
						providerIconElement(m, a, 14, 5)
						ui.Text(a.DisplayTitle()).Style(
							s.FontSize(11),
							s.FontWeight(s.Medium),
							s.SingleLine(true),
							s.TextColor(s.LightDark(s.RGB(20, 24, 32), s.RGB(238, 242, 252))),
						)
					})

					// Right micro-dashboard cells
					ui.Row().Style(s.Align(s.Center), s.Gap(7), s.NoShrink(true)).Children(func() {
						if strings.TrimSpace(a.Error) != "" {
							ui.Text(tr(m.Lang, "未知", "Unknown")).Style(
								s.FontSize(10),
								s.FontWeight(s.Semibold),
								s.TextColor(s.LightDark(s.RGB(168, 96, 20), s.RGB(255, 190, 82))),
							)
							return
						}
						if a.StaleTimestamp() != "" {
							ui.Text(tr(m.Lang, "旧", "Stale")).Style(
								s.FontSize(8),
								s.FontWeight(s.Semibold),
								s.Padding(0, 3.5),
								s.Radius(3),
								s.Background(s.LightDark(s.RGBA(206, 128, 0, 0.12), s.RGBA(255, 190, 64, 0.16))),
								s.TextColor(s.LightDark(s.RGB(152, 86, 12), s.RGB(255, 198, 90))),
							)
						}
						if a.Kind == "balance" && strings.TrimSpace(a.Balance) != "" {
							ui.Text(a.Balance).Style(
								s.FontSize(11),
								s.FontWeight(s.Semibold),
								s.FontFeatures("tnum"),
								s.TextColor(balanceValueColor(a.Balance)),
							)
							return
						}
						wins := PrimaryWindows(a, 3)
						if len(wins) == 0 {
							ui.Text("—").Style(
								s.FontSize(11),
								s.TextColor(s.LightDark(s.RGBA(20, 24, 32, 0.58), s.RGBA(200, 212, 232, 0.56))),
							)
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
									s.FontSize(10.5),
									s.FontWeight(s.Semibold),
									s.TextColor(s.LightDark(s.RGBA(24, 28, 38, 0.54), s.RGBA(198, 210, 232, 0.58))),
								)
							case winItem.Unlimited:
								ui.Text("∞").Style(
									s.FontSize(11.5),
									s.FontWeight(s.Bold),
									s.TextColor(s.LightDark(s.RGB(8, 128, 76), s.RGB(52, 224, 148))),
								)
							case winItem.Text:
								if strings.TrimSpace(winItem.Display) != "" {
									ui.Text(winItem.Display).Style(
										s.FontSize(9.5),
										s.TextColor(s.LightDark(s.RGB(36, 40, 50), s.RGB(216, 226, 242))),
									)
								}
							default:
								col := quotaSmartColor(winItem, pace, m.WarnThresholdPct, m.ShowPaceMarks)
								pct := winItem.ClampedRemaining()
								if m.PercentMode == "used" {
									pct = winItem.ClampedUsed()
								}
								txt := fmt.Sprintf("%.0f%%", pct)
								if winItem.Credits && winItem.ClampedUsed() >= 100 {
									txt = tr(m.Lang, "赠", "+")
								}
								ui.Column().Style(s.Width(s.Px(44)), s.Align(s.Center), s.Gap(1.5), s.NoShrink(true)).Children(func() {
									ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(2)).Children(func() {
										ui.Text(MicroWindowLabel(winItem.Name, m.Lang)).Style(
											s.FontSize(7.5),
											s.SingleLine(true),
											s.TextColor(s.LightDark(s.RGBA(20, 24, 34, 0.50), s.RGBA(196, 210, 234, 0.54))),
										)
										ui.Text(txt).Style(
											s.FontSize(10),
											s.FontWeight(s.Bold),
											s.FontFeatures("tnum"),
											s.SingleLine(true),
											s.TextColor(col),
										)
									})
									renderPaceBar(pct, col, pace, m.PercentMode, m.ShowPaceMarks, 2.2, s.Width(s.Fill))
								})
							}
						}
					})
				})

				if expanded {
					renderAccountDetailDrawer(a, m, cb)
				}
			})
		}
	})
}

// renderAccountDetailDrawer renders the progressive-disclosure inline detail drawer
// (burn-down chart, routed cost/tokens summary, secondary/aside windows, and account metadata).
func renderAccountDetailDrawer(a AccountQuota, m RenderModel, cb uiCallbacks) {
	dividerCol := s.LightDark(s.RGBA(0, 0, 0, 0.08), s.RGBA(255, 255, 255, 0.10))
	mutedCol := s.LightDark(s.RGBA(20, 24, 34, 0.62), s.RGBA(202, 214, 236, 0.66))
	valCol := s.LightDark(s.RGB(24, 28, 38), s.RGB(232, 238, 250))

	ui.Column().Style(
		s.Width(s.Fill),
		s.Gap(5),
		s.Padding(6, 2, 1, 2),
		s.BorderWidth(1, 0, 0, 0),
		s.BorderColor(dividerCol),
	).Children(func() {
		// 1. Burn-down pace chart for the most urgent paced window
		if urgentW, urgentPace, ok := MostUrgentWindow(a, m.Now, m.WarnThresholdPct); ok && urgentPace.HasPace {
			ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
					ui.Text(ShortWindowLabel(urgentW.Name, m.Lang) + " · " + tr(m.Lang, "消耗步调", "Burn pace")).Style(
						s.FontSize(9),
						s.FontWeight(s.Medium),
						s.TextColor(mutedCol),
					)
					if sum := FormatPaceSummary(urgentPace, m.Lang); sum != "" {
						ui.Text(sum).Style(
							s.FontSize(9),
							s.FontWeight(s.Medium),
							s.TextColor(quotaSmartColor(urgentW, urgentPace, m.WarnThresholdPct, true)),
						)
					}
				})
				hist := m.History[HistoryKey(a.StableKey(), urgentW.Name)]
				renderBurndownSparkline(urgentW, urgentPace, hist, m.Now, 36)
			})
		}

		// 2. Routed usage / estimated cost from holds or spend
		if costLine := FormatAccountCostSummary(a, m.Lang); costLine != "" {
			ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
				ui.Text(tr(m.Lang, "窗口用量", "Window usage")).Style(s.FontSize(9), s.TextColor(mutedCol))
				ui.Text(costLine).Style(
					s.FontSize(9),
					s.FontFeatures("tnum"),
					s.SingleLine(true),
					s.TextColor(valCol),
				)
			})
		}

		// 3. Secondary / aside windows (e.g. Cursor Grok Bot, Free usage +$70.74, WorkBuddy credit breakdown)
		sec := SecondaryWindows(a, primaryLimitForStyle(m.Style))
		if len(sec) > 0 {
			ui.Column().Style(s.Width(s.Fill), s.Gap(3)).Children(func() {
				for _, sw := range sec {
					item := sw
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(6)).Children(func() {
						ui.Text(ShortWindowLabel(item.Name, m.Lang)).Style(
							s.FontSize(9),
							s.SingleLine(true),
							s.TextColor(mutedCol),
						)
						switch {
						case item.Text && strings.TrimSpace(item.Display) != "":
							ui.Text(item.Display).Style(s.FontSize(9), s.FontWeight(s.Medium), s.TextColor(valCol))
						case item.Unlimited:
							ui.Text(tr(m.Lang, "∞ 无限额", "∞ Unlimited")).Style(
								s.FontSize(9),
								s.TextColor(s.LightDark(s.RGB(8, 128, 76), s.RGB(52, 224, 148))),
							)
						default:
							pace := ComputePace(item, m.Now, m.WarnThresholdPct)
							col := quotaSmartColor(item, pace, m.WarnThresholdPct, m.ShowPaceMarks)
							pct := item.ClampedRemaining()
							if m.PercentMode == "used" {
								pct = item.ClampedUsed()
							}
							right := fmt.Sprintf("%.0f%%", pct)
							if strings.TrimSpace(item.Display) != "" {
								right = item.Display + " (" + right + ")"
							}
							if rs := FormatResetCountdown(item.ResetsAt, m.Now, m.Lang); rs != "" {
								right += " · " + rs
							}
							ui.Text(right).Style(
								s.FontSize(9),
								s.FontFeatures("tnum"),
								s.SingleLine(true),
								s.TextColor(col),
							)
						}
					})
				}
			})
		}

		// 4. Metadata footer: masked account, last served, sign-in expiry, reset card expiry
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
				s.FontSize(8.5),
				s.FontFeatures("tnum"),
				s.SingleLine(true),
				s.TextColor(mutedCol),
			)
		}
	})
}
