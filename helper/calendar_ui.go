package main

import (
	"fmt"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// CalendarViewState holds the month and selected day shown by the calendar
// window. Both are local-time keys so the state is comparable for ui.Signal.
type CalendarViewState struct {
	Month    string // "2006-01"
	Selected string // "2006-01-02"
}

func initialCalendarViewState(now time.Time) CalendarViewState {
	local := now.Local()
	return CalendarViewState{
		Month:    local.Format("2006-01"),
		Selected: calendarDateKey(local),
	}
}

func calendarMonthFromState(st CalendarViewState, now time.Time) time.Time {
	loc := now.Location()
	if t, err := time.ParseInLocation("2006-01", strings.TrimSpace(st.Month), loc); err == nil {
		return t
	}
	local := now.In(loc)
	return time.Date(local.Year(), local.Month(), 1, 0, 0, 0, 0, loc)
}

func calendarShiftMonth(calSig *ui.Signal[CalendarViewState], delta int, now time.Time) {
	calSig.Update(func(st CalendarViewState) CalendarViewState {
		next := calendarMonthFromState(st, now).AddDate(0, delta, 0)
		return CalendarViewState{Month: next.Format("2006-01")}
	})
}

func calendarMonthTitle(t time.Time, lang string) string {
	if lang == "en" {
		return t.Format("January 2006")
	}
	return fmt.Sprintf("%d年%d月", t.Year(), int(t.Month()))
}

func calendarDayTitle(d time.Time, lang string) string {
	if lang == "en" {
		return d.Format("Mon, Jan 2, 2006")
	}
	weekdays := [...]string{"日", "一", "二", "三", "四", "五", "六"}
	return fmt.Sprintf("%d月%d日 周%s", int(d.Month()), d.Day(), weekdays[d.Weekday()])
}

func calendarSelectedDay(cal CalendarMonth, key string) (CalendarDay, bool) {
	for _, week := range cal.Weeks {
		for _, day := range week {
			if calendarDateKey(day.Date) == key {
				return day, true
			}
		}
	}
	return CalendarDay{}, false
}

func calendarResetText(t time.Time, now time.Time, lang string) string {
	tt := t.In(now.Location())
	if calendarSameDate(tt, now.In(now.Location())) {
		return tr(lang, "今天 ", "Today ") + tt.Format("15:04")
	}
	tomorrow := now.In(now.Location()).AddDate(0, 0, 1)
	if calendarSameDate(tt, tomorrow) {
		return tr(lang, "明天 ", "Tomorrow ") + tt.Format("15:04")
	}
	if lang == "en" {
		return tt.Format("Jan 2 15:04")
	}
	return fmt.Sprintf("%d/%d %s", int(tt.Month()), tt.Day(), tt.Format("15:04"))
}

func calendarPredictionText(cw CalendarWindow, now time.Time, lang string) string {
	if cw.Stale {
		return tr(lang, "数据陈旧 · 不预测", "Stale · no forecast")
	}
	if !cw.HasPrediction {
		return ""
	}
	if !cw.PredictedOutAt.IsZero() {
		t := cw.PredictedOutAt.In(now.Location())
		if calendarSameDate(t, now.In(now.Location())) {
			return tr(lang, "预计今天 "+t.Format("15:04")+" 耗尽", "Est. out today "+t.Format("15:04"))
		}
		if lang == "en" {
			return "Est. out " + t.Format("Jan 2 15:04")
		}
		return fmt.Sprintf("预计 %d/%d %s 耗尽", int(t.Month()), t.Day(), t.Format("15:04"))
	}
	if cw.ProjectedRemaining <= 0 {
		return tr(lang, "预计重置前用完", "Est. runs out before reset")
	}
	return tr(lang,
		fmt.Sprintf("预计重置时剩 %.0f%%", cw.ProjectedRemaining),
		fmt.Sprintf("Est. %.0f%% left at reset", cw.ProjectedRemaining))
}

func calendarTextColor(cw CalendarWindow) s.Color {
	if cw.Stale {
		return mutedInkColor()
	}
	switch cw.Pace.Zone {
	case PaceSurplus, PaceOnTrack, PaceWarning, PaceHot, PaceDepleted:
		return paceAccentColor(cw.Pace.Zone)
	}
	return secondaryInkColor()
}

func calendarMarkerLabel(cw CalendarWindow, lang string) string {
	return fmt.Sprintf("%s %.0f%%", MicroWindowLabel(cw.WindowName, lang), cw.Remaining)
}

func calendarDayTooltip(m RenderModel, day CalendarDay) string {
	if len(day.Active) == 0 {
		return ""
	}
	loc := m.Now.Location()
	lines := make([]string, 0, len(day.Active))
	for _, cw := range day.Active {
		line := fmt.Sprintf("%s · %s · %s %.0f%%",
			cw.AccountName, ShortWindowLabel(cw.WindowName, m.Lang),
			tr(m.Lang, "剩", "left"), cw.Remaining)
		if calendarSameDate(cw.ResetsAt.In(loc), day.Date) {
			line += " · " + tr(m.Lang, "重置 ", "resets ") + calendarResetText(cw.ResetsAt, m.Now, m.Lang)
		}
		if p := calendarPredictionText(cw, m.Now, m.Lang); p != "" {
			line += " · " + p
		}
		lines = append(lines, line)
	}
	return strings.Join(lines, "\n")
}

// renderCalendarView is the root view of the standalone reset-calendar window.
func renderCalendarView(modelSig *ui.Signal[RenderModel], calSig *ui.Signal[CalendarViewState], onClose func()) {
	ctx := ui.Current()
	ctx.Root().Style(s.Background(s.Transparent), s.Width(s.Fill), s.Height(s.Fill))
	ui.Dynamic(func() {
		m := modelSig.Get()
		st := calSig.Get()
		renderCalendarContent(m, st, calSig, onClose)
	})
}

func renderCalendarContent(m RenderModel, st CalendarViewState, calSig *ui.Signal[CalendarViewState], onClose func()) {
	monthTime := calendarMonthFromState(st, m.Now)
	cal := BuildCalendarMonth(m.Accounts, m.Now, monthTime, m.WarnThresholdPct)

	root := ui.Column().Style(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.Padding(12, 14, 12, 14),
		s.Gap(8),
		s.Radius(float32(winCornerRadius)),
		s.BorderWidth(1),
		s.Background(glassVeilColor("glass", m.Opacity)),
		s.BorderColor(accentBorderColor(m.Accent)),
	)
	root.OnKey(func(k ui.KeyEvent) bool {
		if k.Key == ui.KeyEscape {
			if onClose != nil {
				onClose()
			}
			return true
		}
		return false
	})
	root.Children(func() {
		renderCalendarHeader(m, cal.Month, calSig, onClose)
		if !m.Connected {
			ui.Text(tr(m.Lang, "Magpie 未运行，无法读取当前周期", "Magpie is not running; no current cycles to show")).Style(
				s.FontSize(10),
				s.TextColor(mutedInkColor()),
			)
			return
		}
		if !cal.HasData {
			ui.Text(tr(m.Lang, "当前没有可显示的周期数据（需要带重置时间的百分比窗口）", "No current cycles to show (needs percentage windows with a reset time)")).Style(
				s.FontSize(10),
				s.TextColor(mutedInkColor()),
			)
		}
		renderCalendarWeekdayRow(m.Lang)
		renderCalendarGrid(m, cal, st, calSig)
		renderCalendarLegend(m.Lang)
		renderCalendarDetail(m, cal, st)
	})
}

func renderCalendarHeader(m RenderModel, month time.Time, calSig *ui.Signal[CalendarViewState], onClose func()) {
	ui.Row().Style(
		s.Width(s.Fill),
		s.Align(s.Center),
		s.Justify(s.SpaceBetween),
		s.Gap(8),
	).Children(func() {
		ui.Column().Style(s.Gap(1)).Children(func() {
			ui.Text(tr(m.Lang, "周期日历", "Reset calendar")).Style(
				s.FontSize(16),
				s.FontWeight(s.Semibold),
				s.TextColor(primaryInkColor()),
			)
			ui.Text(tr(m.Lang, "仅显示当前周期与下一次重置", "Current cycles and next resets only")).Style(
				s.FontSize(9.5),
				s.TextColor(mutedInkColor()),
			)
		})
		ui.Row().Style(s.Align(s.Center), s.Gap(4)).Children(func() {
			renderCalendarNavButton("‹", tr(m.Lang, "上个月", "Previous month"), func() {
				calendarShiftMonth(calSig, -1, m.Now)
			})
			ui.Row().Style(s.Width(s.Px(118)), s.Justify(s.Center)).Children(func() {
				ui.Text(calendarMonthTitle(month, m.Lang)).Style(
					s.FontSize(13),
					s.FontWeight(s.Medium),
					s.FontFeatures("tnum"),
					s.TextAlign(s.Center),
					s.SingleLine(true),
					s.TextColor(primaryInkColor()),
				)
			})
			renderCalendarNavButton("›", tr(m.Lang, "下个月", "Next month"), func() {
				calendarShiftMonth(calSig, 1, m.Now)
			})
			renderCalendarNavButton(tr(m.Lang, "今天", "Today"), tr(m.Lang, "回到今天", "Jump to today"), func() {
				calSig.Set(initialCalendarViewState(m.Now))
			})
			renderCalendarNavButton("×", tr(m.Lang, "关闭", "Close"), onClose)
		})
	})
}

func renderCalendarNavButton(label, tip string, onClick func()) {
	el := ui.Box().Style(
		s.Padding(2, 8),
		s.Radius(5),
		s.Background(s.Transparent),
		s.Hover(s.Background(s.LightDark(s.RGBA(0, 0, 0, 0.06), s.RGBA(255, 255, 255, 0.09)))),
	).OnClick(func() {
		if onClick != nil {
			onClick()
		}
	}).Children(func() {
		ui.Text(label).Style(
			s.FontSize(11),
			s.FontWeight(s.Medium),
			s.SingleLine(true),
			s.TextColor(secondaryInkColor()),
		)
	})
	if tip != "" {
		el.Tooltip(tip)
	}
}

func renderCalendarWeekdayRow(lang string) {
	labels := []string{"一", "二", "三", "四", "五", "六", "日"}
	if lang == "en" {
		labels = []string{"Mon", "Tue", "Wed", "Thu", "Fri", "Sat", "Sun"}
	}
	ui.Row().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
		for _, label := range labels {
			l := label
			ui.Row().Style(s.Grow(1), s.Justify(s.Center)).Children(func() {
				ui.Text(l).Style(
					s.FontSize(9.5),
					s.FontWeight(s.Medium),
					s.TextColor(mutedInkColor()),
				)
			})
		}
	})
}

func renderCalendarGrid(m RenderModel, cal CalendarMonth, st CalendarViewState, calSig *ui.Signal[CalendarViewState]) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
		for _, week := range cal.Weeks {
			ui.Row().Style(s.Width(s.Fill), s.Gap(4)).Children(func() {
				for _, day := range week {
					d := day
					key := calendarDateKey(d.Date)
					renderCalendarDayCell(m, d, st.Selected == key, func() {
						calSig.Update(func(CalendarViewState) CalendarViewState {
							return CalendarViewState{Month: d.Date.Format("2006-01"), Selected: key}
						})
					})
				}
			})
		}
	})
}

func renderCalendarDayCell(m RenderModel, day CalendarDay, selected bool, onSelect func()) {
	bg := s.Transparent
	border := s.Transparent
	if day.InMonth {
		bg = s.LightDark(s.RGBA(255, 255, 255, 0.55), s.RGBA(255, 255, 255, 0.045))
		border = s.LightDark(s.RGBA(15, 23, 42, 0.06), s.RGBA(255, 255, 255, 0.07))
	}
	if day.Today {
		bg = accentTintColor(m.Accent)
	}
	if selected {
		bg = accentTintColor(m.Accent)
		border = accentColor(m.Accent)
	}
	dayNumCol := primaryInkColor()
	if !day.InMonth {
		dayNumCol = mutedInkColor()
	}

	el := ui.Column().Style(
		s.Grow(1),
		s.Height(s.Px(64)),
		s.Padding(4, 5, 4, 5),
		s.Gap(2),
		s.Radius(6),
		s.Background(bg),
		s.BorderWidth(1),
		s.BorderColor(border),
		s.Hover(s.Background(s.LightDark(s.RGBA(0, 0, 0, 0.04), s.RGBA(255, 255, 255, 0.07)))),
	).OnClick(func() {
		if onSelect != nil {
			onSelect()
		}
	})
	el.Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(2)).Children(func() {
			ui.Text(fmt.Sprintf("%d", day.Date.Day())).Style(
				s.FontSize(10),
				s.FontWeight(s.Medium),
				s.FontFeatures("tnum"),
				s.TextColor(dayNumCol),
			)
			if len(day.Predicted) > 0 {
				renderHourglassIcon(9, paceAccentColor(PaceHot))
			}
		})
		if len(day.Active) > 0 {
			ui.Row().Style(s.Width(s.Fill), s.Gap(2), s.Align(s.Center)).Children(func() {
				for i, cw := range day.Active {
					if i >= 4 {
						break
					}
					ui.Box().Style(
						s.Width(s.Px(10)),
						s.Height(s.Px(3)),
						s.Radius(1.5),
						s.Background(providerAccentColor(cw.Provider)),
					)
				}
			})
		}
		if len(day.Resets) > 0 {
			for i, cw := range day.Resets {
				if i >= 2 {
					break
				}
				row := cw
				ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(2)).Children(func() {
					providerIconElement(m, AccountQuota{Provider: row.Provider}, 9, 4)
					ui.Text(calendarMarkerLabel(row, m.Lang)).Style(
						s.FontSize(7.8),
						s.FontFeatures("tnum"),
						s.SingleLine(true),
						s.TextColor(calendarTextColor(row)),
					)
				})
			}
			if len(day.Resets) > 2 {
				ui.Text(fmt.Sprintf("+%d", len(day.Resets)-2)).Style(
					s.FontSize(7.5),
					s.TextColor(mutedInkColor()),
				)
			}
		}
	})
	if tip := calendarDayTooltip(m, day); tip != "" {
		el.Tooltip(tip)
	}
}

func renderCalendarLegend(lang string) {
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10), s.Padding(2, 0, 0, 0)).Children(func() {
		items := []struct {
			zone   PaceZone
			zh, en string
		}{
			{PaceSurplus, "富余（可放心用）", "Surplus"},
			{PaceOnTrack, "正常", "On track"},
			{PaceWarning, "偏快", "Tight"},
			{PaceHot, "将耗尽", "Hot"},
			{PaceDepleted, "已耗尽", "Depleted"},
		}
		for _, item := range items {
			it := item
			ui.Row().Style(s.Align(s.Center), s.Gap(3)).Children(func() {
				ui.Box().Style(
					s.Width(s.Px(6)),
					s.Height(s.Px(6)),
					s.Radius(3),
					s.Background(paceAccentColor(it.zone)),
				)
				ui.Text(tr(lang, it.zh, it.en)).Style(s.FontSize(8.5), s.TextColor(mutedInkColor()))
			})
		}
		ui.Row().Style(s.Align(s.Center), s.Gap(3)).Children(func() {
			renderHourglassIcon(9, paceAccentColor(PaceHot))
			ui.Text(tr(lang, "预计耗尽", "Est. out")).Style(s.FontSize(8.5), s.TextColor(mutedInkColor()))
		})
	})
}

func renderCalendarDetail(m RenderModel, cal CalendarMonth, st CalendarViewState) {
	day, ok := calendarSelectedDay(cal, st.Selected)
	ui.Column().Style(
		s.Width(s.Fill),
		s.Height(s.Px(130)),
		s.Gap(4),
		s.Padding(6, 0, 0, 0),
		s.BorderWidth(0),
	).Children(func() {
		title := tr(m.Lang, "点击日期查看当前周期", "Select a day to inspect current cycles")
		if ok {
			title = calendarDayTitle(day.Date, m.Lang)
			if day.Today {
				title += tr(m.Lang, " · 今天", " · Today")
			}
		}
		ui.Text(title).Style(
			s.FontSize(11),
			s.FontWeight(s.Medium),
			s.TextColor(primaryInkColor()),
		)
		if !ok {
			ui.Text(tr(m.Lang, "日历只展示正在进行的周期", "The calendar only shows cycles currently in progress")).Style(
				s.FontSize(9),
				s.TextColor(mutedInkColor()),
			)
			return
		}
		if len(day.Active) == 0 {
			ui.Text(tr(m.Lang, "当天没有当前周期覆盖", "No current cycle covers this day")).Style(
				s.FontSize(9.5),
				s.TextColor(mutedInkColor()),
			)
			return
		}
		sv := ui.ScrollView().Style(s.Width(s.Fill), s.Grow(1)).KeepScrollbars(true)
		sv.Children(func() {
			for _, cw := range day.Active {
				renderCalendarDetailRow(m, day, cw)
			}
		})
	})
}

func renderCalendarDetailRow(m RenderModel, day CalendarDay, cw CalendarWindow) {
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6), s.Padding(3, 0)).Children(func() {
		providerIconElement(m, AccountQuota{Provider: cw.Provider}, 13, 5)
		ui.Text(cw.AccountName).Style(
			s.FontSize(10),
			s.FontWeight(s.Medium),
			s.SingleLine(true),
			s.TextColor(primaryInkColor()),
		)
		ui.Text(ShortWindowLabel(cw.WindowName, m.Lang)).Style(
			s.FontSize(9.5),
			s.SingleLine(true),
			s.NoShrink(true),
			s.TextColor(secondaryInkColor()),
		)
		ui.Row().Style(s.Grow(1))
		ui.Text(fmt.Sprintf("%.0f%%", cw.Remaining)).Style(
			s.FontSize(10),
			s.FontWeight(s.Semibold),
			s.FontFeatures("tnum"),
			s.NoShrink(true),
			s.TextColor(calendarTextColor(cw)),
		)
		ui.Text(tr(m.Lang, "重置 ", "↻ ")+calendarResetText(cw.ResetsAt, m.Now, m.Lang)).Style(
			s.FontSize(9),
			s.FontFeatures("tnum"),
			s.SingleLine(true),
			s.NoShrink(true),
			s.TextColor(secondaryInkColor()),
		)
		if p := calendarPredictionText(cw, m.Now, m.Lang); p != "" {
			ui.Text("· "+p).Style(
				s.FontSize(9),
				s.SingleLine(true),
				s.NoShrink(true),
				s.TextColor(calendarTextColor(cw)),
			)
		}
		if calendarSameDate(cw.ResetsAt.In(m.Now.Location()), day.Date) {
			renderResetIcon(10, secondaryInkColor())
		}
	})
}
