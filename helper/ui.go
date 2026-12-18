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
	glassWindowWidth   = 312
	numbersWindowWidth = 248
	offlineWindowWidth = 268
	maxWindowHeight    = 560
	winCornerRadius    = 8
)

// RenderModel is an immutable UI snapshot fed into reactive signals so every change
// re-renders cleanly on the main thread without partial-state races.
type RenderModel struct {
	Style              string // "glass" | "numbers"
	Opacity            float64
	WarnThresholdPct   int
	PercentMode        string // effective: "remaining" | "used"
	Lang               string // resolved UI language: "zh" | "en"
	Accent             string // Magpie accent "#rrggbb", or "" for default
	ShowHeader         bool
	ShowResetCountdown bool
	ShowPlanBadge      bool
	Locked             bool
	Connected          bool
	Refreshing         bool
	GatewayPort        int
	UpdatedAt          time.Time
	Now                time.Time
	Accounts           []AccountQuota
	ProviderIconMode   string
	ProviderIcons      *ProviderIconSet
	AccountsFollow     bool
	AccountEntries     []AccountMenuEntry
}

// ComputeWindowSize estimates a snug window size (DIPs) that never clips account cards,
// capping at maxWindowHeight (with inner scrolling enabled when exceeded).
func ComputeWindowSize(m RenderModel) (int, int) {
	headerH := 0
	if m.ShowHeader {
		headerH = 18
	}
	if !m.Connected {
		return offlineWindowWidth, 126 - 18 + headerH
	}
	width := glassWindowWidth
	if m.Style == "numbers" {
		width = numbersWindowWidth
	}
	if len(m.Accounts) == 0 {
		// Empty card: header (~28) + gap + compact card + bottom padding.
		return width, 82 - 18 + headerH
	}
	if m.Style == "numbers" {
		rows := len(m.Accounts)
		// header + vertical padding (~46) + rows*(20) + row gaps (5)
		h := 46 - 18 + headerH + rows*20 + max(0, rows-1)*5
		return numbersWindowWidth, clampInt(h, 66-18+headerH, maxWindowHeight)
	}
	// Glass style
	// top padding + header + header gap + bottom padding (~46)
	h := 46 - 18 + headerH
	for i, a := range m.Accounts {
		if i > 0 {
			h += 7 // gap between cards
		}
		cardH := 31 // card padding + title line
		switch {
		case a.Error != "":
			cardH += 19
		case a.Kind == "balance" && strings.TrimSpace(a.Balance) != "":
			wins := PrimaryWindows(a, 2)
			cardH += len(wins) * 19
			if len(a.BalanceSplit) > 0 && strings.TrimSpace(a.BalanceSplit[0].Label) != "" {
				cardH += 18
			}
		default:
			// Accounts without percentage windows show their status inline in the title row.
			cardH += len(PrimaryWindows(a, 3)) * 19
		}
		h += cardH
	}
	return glassWindowWidth, clampInt(h, 96-18+headerH, maxWindowHeight)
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
	OnRefresh      func()
	OnToggleStyle  func()
	OnSetOpacity   func(float64)
	OnToggleLock   func()
	OnHide         func()
	OnQuit         func()
	OnAccountAction func(AccountAction)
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

		nextStyle := tr(m.Lang, "切换为极简数值样式", "Switch to minimal numbers")
		if m.Style == "numbers" {
			nextStyle = tr(m.Lang, "切换为玻璃样式", "Switch to glass style")
		}
		menu.Item(nextStyle).OnClick(cb.OnToggleStyle)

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
				renderHeader(m)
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
				s.Padding(0, 12, 10, 12),
			).KeepScrollbars(true).ScrollbarStyle(ui.ScrollbarStyle{
				TrackWidth:     12,
				ThumbWidth:     4,
				MaxLengthRatio: 0.45,
				Thumb:          s.LightDark(s.RGBA(0, 0, 0, 0.20), s.RGBA(255, 255, 255, 0.22)),
				Hover:          s.LightDark(s.RGBA(0, 0, 0, 0.34), s.RGBA(255, 255, 255, 0.38)),
				Active:         s.LightDark(s.RGBA(0, 0, 0, 0.48), s.RGBA(255, 255, 255, 0.52)),
			}).ScrollbarInsets(s.Pad(2, 0, 8, 0))
			body.Children(func() {
				if m.Style == "numbers" {
					renderNumbersList(m, cb)
				} else {
					renderGlassCards(m, cb)
				}
			})
		})
	})
}

func renderHeader(m RenderModel) {
	ui.Row().Style(
		s.Width(s.Fill),
		s.Padding(0, 12),
		s.Align(s.Center),
		s.Justify(s.SpaceBetween),
	).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
			// Status dot: green=connected, amber=refreshing, red=offline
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
				s.TextColor(s.LightDark(s.RGBA(18, 22, 30, 0.82), s.RGBA(240, 244, 255, 0.86))),
			)
			if m.Locked {
				ui.Text(tr(m.Lang, "已锁", "Locked")).Style(
					s.FontSize(9),
					s.Padding(1, 5),
					s.Radius(4),
					s.Background(s.LightDark(s.RGBA(0, 0, 0, 0.06), s.RGBA(255, 255, 255, 0.10))),
					s.TextColor(s.LightDark(s.RGBA(20, 24, 34, 0.62), s.RGBA(214, 224, 242, 0.70))),
				)
			}
		})

		rightText := ""
		switch {
		case !m.Connected:
			rightText = tr(m.Lang, "未连接", "Offline")
		case m.Refreshing:
			rightText = tr(m.Lang, "刷新中…", "Refreshing…")
		case !m.UpdatedAt.IsZero():
			rightText = m.UpdatedAt.Local().Format("15:04")
		}
		if rightText != "" {
			ui.Text(rightText).Style(
				s.FontSize(9.5),
				s.FontFeatures("tnum"),
				s.TextColor(s.LightDark(s.RGBA(20, 24, 34, 0.58), s.RGBA(205, 215, 235, 0.62))),
			)
		}
	})
}

func renderOfflineCard(m RenderModel) {
	ui.Box().Style(s.Width(s.Fill), s.Padding(0, 12, 10, 12)).Children(func() {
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
	ui.Box().Style(s.Width(s.Fill), s.Padding(0, 12, 10, 12)).Children(func() {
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

func renderGlassCards(m RenderModel, cb uiCallbacks) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(7)).Children(func() {
		for idx, acct := range m.Accounts {
			a := acct
			cardIdx := idx
			cardTotal := len(m.Accounts)
			ui.Column().Style(
				s.Width(s.Fill),
				s.Gap(5),
				s.Padding(7, 9),
				s.Radius(8),
				s.Background(s.LightDark(s.RGBA(255, 255, 255, 0.50), s.RGBA(255, 255, 255, 0.055))),
				s.BorderWidth(1),
				s.BorderColor(s.LightDark(s.RGBA(0, 0, 0, 0.06), s.RGBA(255, 255, 255, 0.09))),
			).ContextMenu(func(menu *ui.Menu) {
				buildAccountCardMenu(menu, m, cb, a, cardIdx, cardTotal)
			}).Children(func() {
				wins := PrimaryWindows(a, 3)
				// Account title row
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(6)).Children(func() {
					ui.Row().Style(s.Align(s.Center), s.Gap(5), s.Grow(1)).Children(func() {
						providerIconElement(m, a, 15, 6)
						ui.Text(a.DisplayTitle()).Style(
							s.FontSize(11.5),
							s.FontWeight(s.Semibold),
							s.SingleLine(true),
							s.TextColor(s.LightDark(s.RGB(18, 22, 30), s.RGB(244, 247, 255))),
						)
						if plan := strings.TrimSpace(a.Plan); m.ShowPlanBadge && plan != "" && !strings.EqualFold(plan, a.DisplayTitle()) {
							ui.Text(plan).Style(
								s.FontSize(9),
								s.SingleLine(true),
								s.Padding(1, 5),
								s.Radius(4),
								s.Background(s.LightDark(s.RGBA(0, 0, 0, 0.06), s.RGBA(255, 255, 255, 0.09))),
								s.TextColor(s.LightDark(s.RGBA(24, 28, 38, 0.62), s.RGBA(212, 222, 242, 0.68))),
							)
						}
					})

					// Right headline: balance, stale indicator, or empty-window status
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
							age = tr(m.Lang, "旧 · ", "Stale · ") + age
						}
						ui.Text(age).Style(
							s.FontSize(9),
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
					return
				}

				// Windows rows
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
					return
				}

				for _, w := range wins {
					winItem := w
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
						ui.Text(ShortWindowLabel(winItem.Name, m.Lang)).Style(
							s.Width(s.Px(48)),
							s.NoShrink(true),
							s.FontSize(10),
							s.SingleLine(true),
							s.TextColor(s.LightDark(s.RGBA(20, 24, 34, 0.64), s.RGBA(210, 220, 240, 0.66))),
						)

						switch {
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
						default:
							used := winItem.ClampedUsed()
							rem := winItem.ClampedRemaining()
							col := quotaBarColor(used, m.WarnThresholdPct, winItem.Credits)

							// Progress bar: remaining by default, used when the user prefers that
							fillPct := rem
							pctText := fmt.Sprintf("%.0f%%", rem)
							if m.PercentMode == "used" {
								fillPct = used
								pctText = fmt.Sprintf("%.0f%%", used)
							}
							if winItem.Credits && used >= 100 {
								pctText = tr(m.Lang, "赠额", "Bonus")
							}
							ui.Box().Style(
								s.Grow(1),
								s.Height(s.Px(6)),
								s.Radius(3),
								s.Background(s.LightDark(s.RGBA(0, 0, 0, 0.10), s.RGBA(255, 255, 255, 0.12))),
								s.Overflow(s.Clip),
							).Children(func() {
								ui.Box().Style(
									s.Width(s.Percent(float32(fillPct))),
									s.Height(s.Fill),
									s.Radius(3),
									s.Background(col),
								)
							})

							ui.Text(pctText).Style(
								s.Width(s.Px(32)),
								s.NoShrink(true),
								s.TextAlign(s.End),
								s.FontSize(10.5),
								s.FontWeight(s.Semibold),
								s.FontFeatures("tnum"),
								s.TextColor(col),
							)

							if m.ShowResetCountdown {
								rs := FormatResetCountdown(winItem.ResetsAt, m.Now, m.Lang)
								if rs == "" {
									rs = "—"
								}
								ui.Text(rs).Style(
									s.Width(s.Px(60)),
									s.NoShrink(true),
									s.TextAlign(s.End),
									s.FontSize(9.5),
									s.FontFeatures("tnum"),
									s.SingleLine(true),
									s.TextColor(s.LightDark(s.RGBA(20, 24, 34, 0.62), s.RGBA(204, 216, 236, 0.66))),
								)
							}
						}
					})
				}
			})
		}
	})
}

func renderNumbersList(m RenderModel, cb uiCallbacks) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(5)).Children(func() {
		for idx, acct := range m.Accounts {
			a := acct
			rowIdx := idx
			rowTotal := len(m.Accounts)
			ui.Row().Style(
				s.Width(s.Fill),
				s.Align(s.Center),
				s.Justify(s.SpaceBetween),
				s.Padding(2, 4),
				s.Gap(8),
			).ContextMenu(func(menu *ui.Menu) {
				buildAccountCardMenu(menu, m, cb, a, rowIdx, rowTotal)
			}).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(5), s.Grow(1)).Children(func() {
					providerIconElement(m, a, 14, 5)
					ui.Text(a.DisplayTitle()).Style(
						s.FontSize(11),
						s.FontWeight(s.Medium),
						s.SingleLine(true),
						s.TextColor(s.LightDark(s.RGB(20, 24, 32), s.RGB(238, 242, 252))),
					)
				})

				ui.Row().Style(s.Align(s.Center), s.Gap(7), s.NoShrink(true)).Children(func() {
					if strings.TrimSpace(a.Error) != "" {
						ui.Text(tr(m.Lang, "未知", "Unknown")).Style(
							s.FontSize(10.5),
							s.FontWeight(s.Semibold),
							s.TextColor(s.LightDark(s.RGB(168, 96, 20), s.RGB(255, 190, 82))),
						)
						return
					}
					if a.StaleTimestamp() != "" {
						ui.Text(tr(m.Lang, "旧", "Stale")).Style(
							s.FontSize(8.5),
							s.FontWeight(s.Semibold),
							s.Padding(0, 4),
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
						switch {
						case w.Unlimited:
							ui.Text("∞").Style(
								s.FontSize(11.5),
								s.FontWeight(s.Bold),
								s.TextColor(s.LightDark(s.RGB(8, 128, 76), s.RGB(52, 224, 148))),
							)
						case w.Text:
							if strings.TrimSpace(w.Display) != "" {
								ui.Text(w.Display).Style(
									s.FontSize(10),
									s.TextColor(s.LightDark(s.RGB(36, 40, 50), s.RGB(216, 226, 242))),
								)
							}
						default:
							col := quotaBarColor(w.ClampedUsed(), m.WarnThresholdPct, w.Credits)
							pct := w.ClampedRemaining()
							if m.PercentMode == "used" {
								pct = w.ClampedUsed()
							}
							txt := fmt.Sprintf("%.0f%%", pct)
							if w.Credits && w.ClampedUsed() >= 100 {
								txt = tr(m.Lang, "赠", "Bonus")
							}
							ui.Text(txt).Style(
								s.FontSize(11.5),
								s.FontWeight(s.Bold),
								s.FontFeatures("tnum"),
								s.TextColor(col),
							)
						}
					}
				})
			})
		}
	})
}
