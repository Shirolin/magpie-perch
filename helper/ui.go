package main

import (
	"fmt"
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
	Style            string // "glass" | "numbers"
	Opacity          float64
	WarnThresholdPct int
	Locked           bool
	Connected        bool
	Refreshing       bool
	GatewayPort      int
	UpdatedAt        time.Time
	Now              time.Time
	Accounts         []AccountQuota
}

// ComputeWindowSize estimates a snug window size (DIPs) that never clips account cards,
// capping at maxWindowHeight (with inner scrolling enabled when exceeded).
func ComputeWindowSize(m RenderModel) (int, int) {
	if !m.Connected {
		return offlineWindowWidth, 126
	}
	if m.Style == "numbers" {
		rows := max(1, len(m.Accounts))
		// header (~24) + vertical padding (20) + gap (8) + rows*(21) + row gaps (5)
		h := 52 + rows*21 + max(0, rows-1)*5
		return numbersWindowWidth, clampInt(h, 92, maxWindowHeight)
	}
	// Glass style
	if len(m.Accounts) == 0 {
		return glassWindowWidth, 114
	}
	// header (~22) + outer padding (20) + header gap (8)
	h := 50
	for i, a := range m.Accounts {
		if i > 0 {
			h += 7 // gap between cards
		}
		cardH := 32 // card padding + title line
		switch {
		case a.Error != "":
			cardH += 19
		case a.Kind == "balance" && strings.TrimSpace(a.Balance) != "":
			wins := PrimaryWindows(a, 2)
			cardH += len(wins) * 19
			if len(a.BalanceSplit) > 0 && strings.TrimSpace(a.BalanceSplit[0].Label) != "" {
				cardH += 16
			}
		default:
			wins := PrimaryWindows(a, 3)
			if len(wins) == 0 {
				cardH += 18
			} else {
				cardH += len(wins) * 20
			}
		}
		h += cardH
	}
	return glassWindowWidth, clampInt(h, 114, maxWindowHeight)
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
	switch strings.ToLower(strings.TrimSpace(provider)) {
	case "claude", "anthropic":
		return s.LightDark(s.RGB(214, 102, 68), s.RGB(240, 138, 102))
	case "codex", "openai", "chatgpt":
		return s.LightDark(s.RGB(16, 156, 112), s.RGB(52, 218, 158))
	case "cursor":
		return s.LightDark(s.RGB(84, 92, 224), s.RGB(132, 144, 255))
	case "openrouter":
		return s.LightDark(s.RGB(124, 77, 226), s.RGB(168, 130, 255))
	case "gemini", "gemini-web", "ai-studio":
		return s.LightDark(s.RGB(38, 124, 232), s.RGB(94, 168, 255))
	case "deepseek":
		return s.LightDark(s.RGB(37, 99, 235), s.RGB(96, 165, 250))
	case "copilot", "github":
		return s.LightDark(s.RGB(72, 84, 102), s.RGB(170, 186, 208))
	case "qoder", "trae-cn", "workbuddy", "workbuddy-ai":
		return s.LightDark(s.RGB(14, 140, 168), s.RGB(56, 198, 226))
	default:
		return s.LightDark(s.RGB(96, 112, 134), s.RGB(148, 166, 190))
	}
}

func quotaBarColor(used float64, warnPct int, credits bool) s.Color {
	if warnPct <= 0 {
		warnPct = 80
	}
	if credits && used >= 100 {
		return s.LightDark(s.RGB(18, 132, 208), s.RGB(82, 186, 255))
	}
	switch {
	case used >= 100:
		return s.LightDark(s.RGB(214, 38, 48), s.RGB(255, 92, 92))
	case used >= float64(warnPct):
		return s.LightDark(s.RGB(196, 118, 0), s.RGB(255, 186, 62))
	default:
		return s.LightDark(s.RGB(14, 152, 94), s.RGB(52, 224, 148))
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
	OnRefresh       func()
	OnToggleStyle   func()
	OnSetOpacity    func(float64)
	OnToggleLock    func()
	OnHide          func()
	OnQuit          func()
}

func renderHUDView(modelSig *ui.Signal[RenderModel], cb uiCallbacks) {
	ctx := ui.Current()
	ctx.Root().Style(s.Background(s.Transparent), s.Width(s.Fill), s.Height(s.Fill))

	container := ui.Column().Style(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.Padding(10, 12),
		s.Gap(8),
		s.Radius(float32(winCornerRadius)),
		s.BorderWidth(1),
		s.BorderColor(s.LightDark(s.RGBA(0, 0, 0, 0.10), s.RGBA(255, 255, 255, 0.15))),
		s.Dynamic(func() s.Attr {
			m := modelSig.Get()
			return s.Background(glassVeilColor(m.Style, m.Opacity))
		}),
	).ContextMenu(func(menu *ui.Menu) {
		m := modelSig.Peek()
		refreshLabel := "立即刷新"
		if m.Refreshing {
			refreshLabel = "正在刷新…"
		}
		menu.Item(refreshLabel).Disabled(m.Refreshing).OnClick(cb.OnRefresh)

		nextStyle := "切换为极简数值样式"
		if m.Style == "numbers" {
			nextStyle = "切换为玻璃样式"
		}
		menu.Item(nextStyle).OnClick(cb.OnToggleStyle)

		menu.Submenu("透明度", func(sm *ui.Menu) {
			presets := []struct {
				label string
				val   float64
			}{
				{"100%（深沉）", 1.00},
				{"85%（推荐）", 0.85},
				{"65%（通透）", 0.65},
				{"45%（极透）", 0.45},
			}
			for _, p := range presets {
				preset := p
				checked := m.Opacity >= preset.val-0.06 && m.Opacity <= preset.val+0.06
				sm.Item(preset.label).Checked(checked).OnClick(func() { cb.OnSetOpacity(preset.val) })
			}
		})

		menu.Item("锁定位置").Checked(m.Locked).OnClick(cb.OnToggleLock)
		menu.Separator()
		menu.Item("隐藏到托盘").OnClick(cb.OnHide)
		menu.Item("退出").Danger().OnClick(cb.OnQuit)
	})

	container.DragWindow()

	container.Children(func() {
		ui.Dynamic(func() {
			m := modelSig.Get()
			renderHeader(m)
			if !m.Connected {
				renderOfflineCard(m)
				return
			}
			if len(m.Accounts) == 0 {
				renderEmptyCard()
				return
			}

			body := ui.ScrollView().Style(
				s.Width(s.Fill),
				s.Grow(1),
			)
			body.Children(func() {
				if m.Style == "numbers" {
					renderNumbersList(m)
				} else {
					renderGlassCards(m)
				}
			})
		})
	})
}

func renderHeader(m RenderModel) {
	ui.Row().Style(
		s.Width(s.Fill),
		s.Align(s.Center),
		s.Justify(s.SpaceBetween),
	).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
			// Status dot: green=connected, amber=refreshing, red=offline
			dotColor := s.LightDark(s.RGB(18, 168, 102), s.RGB(56, 226, 152))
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
			title := "栖木"
			if m.Style != "numbers" {
				title = "栖木 · Perch"
			}
			ui.Text(title).Style(
				s.FontSize(11),
				s.FontWeight(s.Semibold),
				s.TextColor(s.LightDark(s.RGBA(18, 22, 30, 0.80), s.RGBA(240, 244, 255, 0.84))),
			)
			if m.Locked {
				ui.Text("已锁").Style(
					s.FontSize(9),
					s.Padding(1, 5),
					s.Radius(4),
					s.Background(s.LightDark(s.RGBA(0, 0, 0, 0.06), s.RGBA(255, 255, 255, 0.10))),
					s.TextColor(s.LightDark(s.RGBA(20, 24, 34, 0.56), s.RGBA(210, 220, 240, 0.65))),
				)
			}
		})

		rightText := ""
		switch {
		case !m.Connected:
			rightText = "未连接"
		case m.Refreshing:
			rightText = "刷新中…"
		case !m.UpdatedAt.IsZero():
			rightText = m.UpdatedAt.Local().Format("15:04")
		}
		if rightText != "" {
			ui.Text(rightText).Style(
				s.FontSize(9.5),
				s.FontFeatures("tnum"),
				s.TextColor(s.LightDark(s.RGBA(20, 24, 34, 0.52), s.RGBA(205, 215, 235, 0.58))),
			)
		}
	})
}

func renderOfflineCard(m RenderModel) {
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
		ui.Text("Magpie 未运行").Style(
			s.FontSize(12.5),
			s.FontWeight(s.Semibold),
			s.TextColor(s.LightDark(s.RGB(190, 34, 44), s.RGB(255, 118, 118))),
		)
		ui.Text(fmt.Sprintf("127.0.0.1:%d · 正在自动重连…", m.GatewayPort)).Style(
			s.FontSize(10),
			s.FontFeatures("tnum"),
			s.TextColor(s.LightDark(s.RGBA(24, 28, 38, 0.62), s.RGBA(212, 222, 240, 0.64))),
		)
	})
}

func renderEmptyCard() {
	ui.Column().Style(
		s.Width(s.Fill),
		s.Padding(12, 12),
		s.Radius(8),
		s.Align(s.Center),
		s.Background(s.LightDark(s.RGBA(255, 255, 255, 0.42), s.RGBA(255, 255, 255, 0.05))),
	).Children(func() {
		ui.Text("暂无可展示的额度账号").Style(
			s.FontSize(11),
			s.TextColor(s.LightDark(s.RGBA(24, 28, 38, 0.62), s.RGBA(212, 222, 240, 0.64))),
		)
	})
}

func renderGlassCards(m RenderModel) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(7)).Children(func() {
		for _, acct := range m.Accounts {
			a := acct
			ui.Column().Style(
				s.Width(s.Fill),
				s.Gap(5),
				s.Padding(7, 9),
				s.Radius(8),
				s.Background(s.LightDark(s.RGBA(255, 255, 255, 0.50), s.RGBA(255, 255, 255, 0.055))),
				s.BorderWidth(1),
				s.BorderColor(s.LightDark(s.RGBA(0, 0, 0, 0.06), s.RGBA(255, 255, 255, 0.09))),
			).Children(func() {
				// Account title row
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(6)).Children(func() {
					ui.Row().Style(s.Align(s.Center), s.Gap(5), s.Grow(1)).Children(func() {
						ui.Box().Style(
							s.Width(s.Px(6)),
							s.Height(s.Px(6)),
							s.Radius(3),
							s.NoShrink(true),
							s.Background(providerAccentColor(a.Provider)),
						)
						ui.Text(a.DisplayTitle()).Style(
							s.FontSize(11.5),
							s.FontWeight(s.Semibold),
							s.SingleLine(true),
							s.TextColor(s.LightDark(s.RGB(18, 22, 30), s.RGB(244, 247, 255))),
						)
						if plan := strings.TrimSpace(a.Plan); plan != "" && !strings.EqualFold(plan, a.DisplayTitle()) {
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

					// Right headline: balance or stale indicator
					if a.Kind == "balance" && strings.TrimSpace(a.Balance) != "" {
						ui.Text(a.Balance).Style(
							s.FontSize(11.5),
							s.FontWeight(s.Semibold),
							s.FontFeatures("tnum"),
							s.NoShrink(true),
							s.TextColor(s.LightDark(s.RGB(14, 152, 94), s.RGB(52, 224, 148))),
						)
					} else if stale := a.StaleTimestamp(); stale != "" {
						age := FormatAgeShort(stale, m.Now)
						if age == "" {
							age = "旧数据"
						} else {
							age = "旧 · " + age
						}
						ui.Text(age).Style(
							s.FontSize(9),
							s.FontFeatures("tnum"),
							s.NoShrink(true),
							s.Padding(1, 4),
							s.Radius(4),
							s.Background(s.LightDark(s.RGBA(206, 128, 0, 0.12), s.RGBA(255, 190, 64, 0.16))),
							s.TextColor(s.LightDark(s.RGB(178, 102, 0), s.RGB(255, 198, 90))),
						)
					}
				})

				// Error state (unknown != exhausted)
				if strings.TrimSpace(a.Error) != "" {
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween)).Children(func() {
						ui.Text("无法读取额度（未知）").Style(
							s.FontSize(10),
							s.TextColor(s.LightDark(s.RGB(168, 96, 20), s.RGB(255, 186, 92))),
						)
						ui.Text("?").Style(
							s.FontSize(10),
							s.FontWeight(s.Semibold),
							s.Padding(0, 5),
							s.Radius(4),
							s.Background(s.LightDark(s.RGBA(168, 96, 20, 0.10), s.RGBA(255, 186, 92, 0.15))),
							s.TextColor(s.LightDark(s.RGB(168, 96, 20), s.RGB(255, 186, 92))),
						)
					})
					return
				}

				// Windows rows
				wins := PrimaryWindows(a, 3)
				if len(wins) == 0 {
					if a.Kind == "balance" && strings.TrimSpace(a.Balance) != "" {
						if len(a.BalanceSplit) > 0 && strings.TrimSpace(a.BalanceSplit[0].Label) != "" {
							ui.Text(a.BalanceSplit[0].Label).Style(
								s.FontSize(9.5),
								s.SingleLine(true),
								s.TextColor(s.LightDark(s.RGBA(24, 28, 38, 0.50), s.RGBA(200, 212, 232, 0.52))),
							)
						}
					} else {
						ui.Text("暂无用量窗口").Style(
							s.FontSize(10),
							s.TextColor(s.LightDark(s.RGBA(24, 28, 38, 0.48), s.RGBA(200, 212, 232, 0.50))),
						)
					}
					return
				}

				for _, w := range wins {
					winItem := w
					ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
						ui.Text(ShortWindowLabel(winItem.Name)).Style(
							s.Width(s.Px(48)),
							s.NoShrink(true),
							s.FontSize(10),
							s.SingleLine(true),
							s.TextColor(s.LightDark(s.RGBA(20, 24, 34, 0.64), s.RGBA(210, 220, 240, 0.66))),
						)

						switch {
						case winItem.Unlimited:
							ui.Text("∞ 无限额").Style(
								s.Grow(1),
								s.FontSize(10),
								s.TextColor(s.LightDark(s.RGB(14, 152, 94), s.RGB(52, 224, 148))),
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

							// Remaining progress bar
							ui.Box().Style(
								s.Grow(1),
								s.Height(s.Px(6)),
								s.Radius(3),
								s.Background(s.LightDark(s.RGBA(0, 0, 0, 0.10), s.RGBA(255, 255, 255, 0.12))),
								s.Overflow(s.Clip),
							).Children(func() {
								ui.Box().Style(
									s.Width(s.Percent(float32(rem))),
									s.Height(s.Fill),
									s.Radius(3),
									s.Background(col),
								)
							})

							pctText := fmt.Sprintf("%.0f%%", rem)
							if winItem.Credits && used >= 100 {
								pctText = "赠额"
							}
							ui.Text(pctText).Style(
								s.Width(s.Px(32)),
								s.NoShrink(true),
								s.TextAlign(s.End),
								s.FontSize(10.5),
								s.FontWeight(s.Semibold),
								s.FontFeatures("tnum"),
								s.TextColor(col),
							)

							rs := FormatResetCountdown(winItem.ResetsAt, m.Now)
							if rs == "" {
								rs = "—"
							}
							ui.Text(rs).Style(
								s.Width(s.Px(48)),
								s.NoShrink(true),
								s.TextAlign(s.End),
								s.FontSize(9.5),
								s.FontFeatures("tnum"),
								s.SingleLine(true),
								s.TextColor(s.LightDark(s.RGBA(20, 24, 34, 0.54), s.RGBA(200, 212, 232, 0.58))),
							)
						}
					})
				}
			})
		}
	})
}

func renderNumbersList(m RenderModel) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(5)).Children(func() {
		for _, acct := range m.Accounts {
			a := acct
			ui.Row().Style(
				s.Width(s.Fill),
				s.Align(s.Center),
				s.Justify(s.SpaceBetween),
				s.Padding(2, 4),
				s.Gap(8),
			).Children(func() {
				ui.Row().Style(s.Align(s.Center), s.Gap(5), s.Grow(1)).Children(func() {
					ui.Box().Style(
						s.Width(s.Px(5)),
						s.Height(s.Px(5)),
						s.Radius(2.5),
						s.NoShrink(true),
						s.Background(providerAccentColor(a.Provider)),
					)
					ui.Text(a.DisplayTitle()).Style(
						s.FontSize(11),
						s.FontWeight(s.Medium),
						s.SingleLine(true),
						s.TextColor(s.LightDark(s.RGB(20, 24, 32), s.RGB(238, 242, 252))),
					)
				})

				ui.Row().Style(s.Align(s.Center), s.Gap(7), s.NoShrink(true)).Children(func() {
					if strings.TrimSpace(a.Error) != "" {
						ui.Text("未知").Style(
							s.FontSize(10.5),
							s.FontWeight(s.Semibold),
							s.TextColor(s.LightDark(s.RGB(178, 102, 0), s.RGB(255, 190, 82))),
						)
						return
					}
					if a.Kind == "balance" && strings.TrimSpace(a.Balance) != "" {
						ui.Text(a.Balance).Style(
							s.FontSize(11),
							s.FontWeight(s.Semibold),
							s.FontFeatures("tnum"),
							s.TextColor(s.LightDark(s.RGB(14, 152, 94), s.RGB(52, 224, 148))),
						)
						return
					}
					wins := PrimaryWindows(a, 3)
					if len(wins) == 0 {
						ui.Text("—").Style(
							s.FontSize(11),
							s.TextColor(s.LightDark(s.RGBA(20, 24, 32, 0.45), s.RGBA(200, 212, 232, 0.48))),
						)
						return
					}
					for _, w := range wins {
						switch {
						case w.Unlimited:
							ui.Text("∞").Style(
								s.FontSize(11.5),
								s.FontWeight(s.Bold),
								s.TextColor(s.LightDark(s.RGB(14, 152, 94), s.RGB(52, 224, 148))),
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
							txt := fmt.Sprintf("%.0f%%", w.ClampedRemaining())
							if w.Credits && w.ClampedUsed() >= 100 {
								txt = "赠"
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
