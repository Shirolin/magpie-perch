package main

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

const (
	calendarVisibleLanes  = 8
	calendarDayNumHeight  = 17
	calendarWeekBottom    = 7
	calendarWeekHeight    = 122
	calendarMaxLaneHeight = 18
	calendarLaneGap       = 3
	// Approximate width of one day column, used only to decide how much text fits in a bar.
	calendarDayWidthPx  = 122
	calendarDetailWidth = 326
	// Width, in days, that a short tail at the start of a week needs for its window abbreviation.
	calendarTailSpan = 0.5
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

func calendarSelectedFromState(st CalendarViewState, now time.Time) time.Time {
	if t, err := time.ParseInLocation("2006-01-02", strings.TrimSpace(st.Selected), now.Location()); err == nil {
		return t
	}
	return calendarDayStart(now.In(now.Location()))
}

func calendarSelectDay(calSig *ui.Signal[CalendarViewState], day time.Time) {
	calSig.Set(CalendarViewState{Month: day.Format("2006-01"), Selected: calendarDateKey(day)})
}

// calendarShiftMonth moves the view by delta months and keeps the selected
// day-of-month, clamped to the length of the target month.
func calendarShiftMonth(calSig *ui.Signal[CalendarViewState], delta int, now time.Time) {
	calSig.Update(func(st CalendarViewState) CalendarViewState {
		loc := now.Location()
		next := calendarMonthFromState(st, now).AddDate(0, delta, 0)
		day := calendarSelectedFromState(st, now).Day()
		last := time.Date(next.Year(), next.Month()+1, 0, 0, 0, 0, 0, loc).Day()
		if day > last {
			day = last
		}
		sel := time.Date(next.Year(), next.Month(), day, 0, 0, 0, 0, loc)
		return CalendarViewState{Month: next.Format("2006-01"), Selected: calendarDateKey(sel)}
	})
}

func calendarMonthTitle(t time.Time, lang string) string {
	switch lang {
	case "en":
		return t.Format("January 2006")
	case "ko":
		return fmt.Sprintf("%d년 %d월", t.Year(), int(t.Month()))
	default:
		return fmt.Sprintf("%d年%d月", t.Year(), int(t.Month()))
	}
}

func calendarDayTitle(d time.Time, lang string) string {
	switch lang {
	case "en":
		return d.Format("Monday, January 2")
	case "zh-TW":
		weekdays := [...]string{"日", "一", "二", "三", "四", "五", "六"}
		return fmt.Sprintf("%d月%d日 週%s", int(d.Month()), d.Day(), weekdays[d.Weekday()])
	case "ja":
		weekdays := [...]string{"日", "月", "火", "水", "木", "金", "土"}
		return fmt.Sprintf("%d月%d日 (%s)", int(d.Month()), d.Day(), weekdays[d.Weekday()])
	case "ko":
		weekdays := [...]string{"일", "월", "화", "수", "목", "금", "토"}
		return fmt.Sprintf("%d월 %d일 (%s)", int(d.Month()), d.Day(), weekdays[d.Weekday()])
	default:
		weekdays := [...]string{"日", "一", "二", "三", "四", "五", "六"}
		return fmt.Sprintf("%d月%d日 周%s", int(d.Month()), d.Day(), weekdays[d.Weekday()])
	}
}

func calendarShortDate(t time.Time, lang string) string {
	if lang == "en" {
		return t.Format("Jan 2")
	}
	return fmt.Sprintf("%d/%d", int(t.Month()), t.Day())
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
		return tr(lang, "数据陈旧，不预测", "Stale, no forecast")
	}
	if !cw.HasPrediction {
		return ""
	}
	if !cw.PredictedOutAt.IsZero() {
		t := cw.PredictedOutAt.In(now.Location())
		if calendarSameDate(t, now.In(now.Location())) {
			return trf(lang, "预计今天 %s 耗尽", "Est. out today %s", t.Format("15:04"))
		}
		if lang == "en" {
			return "Est. out " + t.Format("Jan 2 15:04")
		}
		return trf(lang, "预计 %d/%d %s 耗尽", "Est. out %d/%d %s", int(t.Month()), t.Day(), t.Format("15:04"))
	}
	if cw.ProjectedRemaining <= 0 {
		return tr(lang, "预计重置前用完", "Est. runs out before reset")
	}
	return trf(lang,
		"预计重置时剩 %.0f%%",
		"Est. %.0f%% left at reset",
		cw.ProjectedRemaining)
}

func calendarPaceLabel(cw CalendarWindow, lang string) string {
	if cw.Stale {
		return tr(lang, "陈旧", "Stale")
	}
	switch cw.Pace.Zone {
	case PaceSurplus:
		return tr(lang, "富余", "Surplus")
	case PaceOnTrack:
		return tr(lang, "正常", "On track")
	case PaceWarning:
		return tr(lang, "偏快", "Tight")
	case PaceHot:
		return tr(lang, "将耗尽", "Running out")
	case PaceDepleted:
		return tr(lang, "已耗尽", "Depleted")
	}
	return ""
}

func calendarPaceColor(cw CalendarWindow) s.Color {
	if cw.Stale {
		return mutedInkColor()
	}
	switch cw.Pace.Zone {
	case PaceDepleted:
		return tokenCrit.color()
	case PaceSurplus, PaceWarning, PaceHot:
		return paceAccentColor(cw.Pace.Zone)
	case PaceOnTrack:
		return paceAccentColor(PaceOnTrack)
	}
	return secondaryInkColor()
}

// calendarPercentText follows the user's remaining/used preference and names which one it shows.
func calendarPercentText(cw CalendarWindow, m RenderModel) string {
	if m.PercentMode == "used" {
		return trf(m.Lang, "已用 %.0f%%", "%.0f%% used", cw.Used)
	}
	return trf(m.Lang, "剩 %.0f%%", "%.0f%% left", cw.Remaining)
}

func calendarNumberColor(cw CalendarWindow, m RenderModel) s.Color {
	if cw.Stale {
		return mutedInkColor()
	}
	if cw.Remaining <= 0 || cw.Pace.Zone == PaceDepleted {
		return tokenCrit.color()
	}
	if cw.Used >= float64(max(m.WarnThresholdPct, 1)) {
		return tokenWarn.color()
	}
	return primaryInkColor()
}

func calendarWindowTitle(cw CalendarWindow, lang string) string {
	return cw.AccountName + " · " + ShortWindowLabel(cw.WindowName, lang)
}

func calendarDayTooltip(m RenderModel, day CalendarDay) string {
	if len(day.Active) == 0 {
		return ""
	}
	lines := []string{calendarDayTitle(day.Date, m.Lang)}
	for _, cw := range calendarSortedWindows(day.Active) {
		lines = append(lines, calendarWindowTitle(cw, m.Lang), calendarPercentText(cw, m), calendarDayResetLine(cw, day, m))
		if p := calendarPredictionText(cw, m.Now, m.Lang); p != "" {
			lines = append(lines, p)
		}
	}
	return strings.Join(lines, "\n")
}

func calendarDayResetLine(cw CalendarWindow, day CalendarDay, m RenderModel) string {
	loc := m.Now.Location()
	if calendarSameDate(cw.ResetsAt.In(loc), day.Date) {
		return tr(m.Lang, "重置 ", "Resets ") + cw.ResetsAt.In(loc).Format("15:04")
	}
	return tr(m.Lang, "重置 ", "Resets ") + calendarResetText(cw.ResetsAt, m.Now, m.Lang)
}

func calendarTipPredictionColor(cw CalendarWindow) s.Color {
	if cw.Stale {
		return mutedInkColor()
	}
	switch cw.Pace.Zone {
	case PaceWarning, PaceHot, PaceDepleted:
		return calendarPaceColor(cw)
	}
	return secondaryInkColor()
}

func styleCalendarTip(tip ui.Element, minWidth float32) {
	tip.Style(
		s.Font(uiFontFamily()),
		s.Direction(s.Vertical),
		s.MinWidth(s.Px(minWidth)),
		s.MaxWidth(s.Px(300)),
		s.Padding(9, 11),
		s.Gap(8),
		s.Radius(8),
		s.Background(s.LightDark(s.RGBA(255, 255, 255, 0.97), s.RGBA(36, 40, 46, 0.97))),
		s.BorderWidth(1),
		s.BorderColor(s.LightDark(s.RGBA(15, 23, 42, 0.12), s.RGBA(255, 255, 255, 0.16))),
		s.Shadow(s.BoxShadow{Y: 4, Blur: 16, Color: s.RGBA(0, 0, 0, 0.28)}),
	)
}

func bindCalendarDayTooltip(el ui.Element, m RenderModel, day CalendarDay) {
	text := calendarDayTooltip(m, day)
	if text == "" {
		return
	}
	ui.TooltipBase(el, text, func(tip ui.Element) {
		styleCalendarTip(tip, 220)
		ui.Text(calendarDayTitle(day.Date, m.Lang)).Style(
			s.FontSize(fontSizeLG),
			s.FontWeight(s.Semibold),
			s.TextColor(primaryInkColor()),
		)
		for _, cw := range calendarSortedWindows(day.Active) {
			renderCalendarCycleTip(m, day, cw)
		}
	})
}

func renderCalendarCycleTip(m RenderModel, day CalendarDay, cw CalendarWindow) {
	ui.Column().Style(s.Width(s.Fill), s.Gap(2)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(10)).Children(func() {
			ui.Text(calendarWindowTitle(cw, m.Lang)).Style(
				s.Shrink(1),
				s.FontSize(fontSizeLG),
				s.FontWeight(s.Medium),
				s.SingleLine(true),
				s.TextColor(primaryInkColor()),
			)
			ui.Row().Style(s.Grow(1))
			ui.Text(calendarPercentText(cw, m)).Style(
				s.NoShrink(true),
				s.FontSize(fontSizeLG),
				s.FontWeight(s.Semibold),
				s.FontFeatures("tnum"),
				s.TextColor(calendarNumberColor(cw, m)),
			)
		})
		ui.Text(calendarDayResetLine(cw, day, m)).Style(
			s.FontSize(fontSizeSM),
			s.FontFeatures("tnum"),
			s.TextColor(secondaryInkColor()),
		)
		if p := calendarPredictionText(cw, m.Now, m.Lang); p != "" {
			ui.Text(p).Style(
				s.FontSize(fontSizeSM),
				s.TextColor(calendarTipPredictionColor(cw)),
			)
		}
	})
}

func bindCalendarCycleTooltip(el ui.Element, m RenderModel, cw CalendarWindow) {
	title := calendarWindowTitle(cw, m.Lang)
	span := calendarCycleSpanText(cw, m)
	ui.TooltipBase(el, title+"\n"+span, func(tip ui.Element) {
		styleCalendarTip(tip, 0)
		ui.Text(title).Style(
			s.FontSize(fontSizeLG),
			s.FontWeight(s.Medium),
			s.TextColor(primaryInkColor()),
		)
		ui.Text(span).Style(
			s.FontSize(fontSizeSM),
			s.FontFeatures("tnum"),
			s.TextColor(secondaryInkColor()),
		)
	})
}

// calendarLayout is the vertical size of the cycle lanes in one week. Fewer
// lanes get taller bars and wider gaps; every week keeps the same height.
type calendarLayout struct {
	Lanes  int
	Height float32
	Gap    float32
	Font   float32
}

func calendarLayoutFor(cal CalendarMonth) calendarLayout {
	lanes := 1
	for _, cw := range cal.Windows {
		if cw.Lane+1 > lanes {
			lanes = cw.Lane + 1
		}
	}
	if lanes > calendarVisibleLanes {
		lanes = calendarVisibleLanes
	}
	gap := float32(calendarLaneGap)
	if lanes >= 7 {
		gap = 2
	}
	area := float32(calendarWeekHeight - calendarDayNumHeight - calendarWeekBottom)
	height := (area - float32(lanes-1)*gap) / float32(lanes)
	if height > calendarMaxLaneHeight {
		height = calendarMaxLaneHeight
	}
	font := float32(fontSizeXS)
	if height >= 15 {
		font = fontSizeSM
	}
	return calendarLayout{Lanes: lanes, Height: height, Gap: gap, Font: font}
}

// calendarProviderFill tints the provider accent used by the HUD so one
// provider keeps the same colour on every surface.
func calendarProviderFill(provider string, alphaLight, alphaDark float32) s.Color {
	light, dark := providerAccentPalette(provider)
	return s.LightDark(
		s.RGBA(light[0], light[1], light[2], alphaLight),
		s.RGBA(dark[0], dark[1], dark[2], alphaDark),
	)
}

// renderCalendarView is the root view of the standalone reset-calendar window.
func renderCalendarView(modelSig *ui.Signal[RenderModel], calSig *ui.Signal[CalendarViewState], filterSig *ui.Signal[CalendarFilter], onClose, onRefresh func()) {
	ctx := ui.Current()
	applyPerchTooltipStyle()
	ctx.Root().Style(s.Background(s.Transparent), s.Width(s.Fill), s.Height(s.Fill), s.Dynamic(func() s.Attr { return s.Font(uiFontFamily()) }))
	ui.Dynamic(func() {
		m := modelSig.Get()
		st := calSig.Get()
		filter := filterSig.Get()
		renderCalendarContent(m, st, calSig, filter, filterSig, onClose, onRefresh)
	})
}

func handleCalendarKey(k ui.KeyEvent, m RenderModel, st CalendarViewState, calSig *ui.Signal[CalendarViewState], onClose func()) bool {
	if k.Mods != 0 {
		return false
	}
	sel := calendarSelectedFromState(st, m.Now)
	switch k.Key {
	case ui.KeyEscape:
		if onClose != nil {
			onClose()
		}
		return true
	case ui.KeyLeft:
		calendarSelectDay(calSig, sel.AddDate(0, 0, -1))
	case ui.KeyRight:
		calendarSelectDay(calSig, sel.AddDate(0, 0, 1))
	case ui.KeyUp:
		calendarSelectDay(calSig, sel.AddDate(0, 0, -7))
	case ui.KeyDown:
		calendarSelectDay(calSig, sel.AddDate(0, 0, 7))
	case ui.KeyPageUp:
		calendarShiftMonth(calSig, -1, m.Now)
	case ui.KeyPageDown:
		calendarShiftMonth(calSig, 1, m.Now)
	case ui.KeyT, ui.KeyHome:
		calSig.Set(initialCalendarViewState(m.Now))
	default:
		return false
	}
	return true
}

func renderCalendarContent(m RenderModel, st CalendarViewState, calSig *ui.Signal[CalendarViewState], filter CalendarFilter, filterSig *ui.Signal[CalendarFilter], onClose, onRefresh func()) {
	monthTime := calendarMonthFromState(st, m.Now)
	all := BuildCalendarMonth(m.Accounts, m.Now, monthTime, m.WarnThresholdPct)
	// The grid hides five-hour cycles unless the filter shows them; the detail keeps them.
	cal := FilterCalendarMonth(all, filter, false)
	detail := FilterCalendarMonth(all, filter, true)
	layout := calendarLayoutFor(cal)

	root := ui.Column().Style(
		s.Width(s.Fill),
		s.Height(s.Fill),
		s.Padding(10, 14, 10, 14),
		s.Gap(6),
		s.Radius(float32(winCornerRadius)),
		s.BorderWidth(1),
		s.Background(glassVeilColor("glass", m.Opacity)),
		s.BorderColor(accentBorderColor(m.Accent)),
	)
	root.OnKey(func(k ui.KeyEvent) bool {
		return handleCalendarKey(k, m, st, calSig, onClose)
	})
	root.Children(func() {
		renderCalendarHeader(m, monthTime, calSig, onClose, onRefresh)
		if !m.Connected {
			ui.Column().Style(s.Width(s.Fill), s.Grow(1), s.Align(s.Center), s.Justify(s.Center), s.Gap(4)).Children(func() {
				ui.Text(tr(m.Lang, "Magpie 未运行", "Magpie is not running")).Style(
					s.FontSize(fontSizeXL), s.FontWeight(s.Medium), s.TextColor(primaryInkColor()))
				ui.Text(tr(m.Lang, "启动 Magpie 后，这里会显示各订阅的当前周期", "Start Magpie to see each subscription's current cycles")).Style(
					s.FontSize(fontSizeSM), s.TextColor(mutedInkColor()))
			})
			return
		}
		ui.Row().Style(s.Width(s.Fill), s.Grow(1), s.Gap(12)).Children(func() {
			ui.Column().Style(s.Grow(1), s.Basis(s.Px(0)), s.Height(s.Fill), s.Gap(5)).Children(func() {
				renderCalendarWeekdayRow(m.Lang)
				renderCalendarGrid(m, cal, st, calSig, layout)
				renderCalendarLegend(m)
			})
			renderCalendarDetail(m, all, detail, st, filter, filterSig)
		})
	})
}

func renderCalendarHeader(m RenderModel, month time.Time, calSig *ui.Signal[CalendarViewState], onClose, onRefresh func()) {
	header := ui.Row().Style(
		s.Width(s.Fill),
		s.Align(s.Center),
		s.Justify(s.SpaceBetween),
		s.Gap(8),
	).DragWindow()
	header.Children(func() {
		ui.Column().Style(s.Gap(2)).Children(func() {
			ui.Text(tr(m.Lang, "周期日历", "Reset calendar")).Style(
				s.FontSize(fontSize2XL),
				s.FontWeight(s.Semibold),
				s.TextColor(primaryInkColor()),
			)
			ui.Text(tr(m.Lang, "各订阅当前周期覆盖的日期和重置时间", "Current cycle dates and reset times for each subscription")).Style(
				s.FontSize(fontSizeSM),
				s.TextColor(mutedInkColor()),
			)
		})
		ui.Row().Style(s.Align(s.Center), s.Gap(6)).Children(func() {
			ui.Row().Style(
				s.Align(s.Center),
				s.Gap(2),
				s.Padding(2, 2),
				s.Radius(8),
				s.Background(s.LightDark(s.RGBA(15, 23, 42, 0.04), s.RGBA(255, 255, 255, 0.05))),
			).Children(func() {
				renderCalendarNavButton(calendarIconPrev, tr(m.Lang, "上个月（PageUp）", "Previous month (PageUp)"), 26, 26, func() {
					calendarShiftMonth(calSig, -1, m.Now)
				})
				ui.Row().Style(s.Width(s.Px(124)), s.Justify(s.Center)).Children(func() {
					ui.Text(calendarMonthTitle(month, m.Lang)).Style(
						s.FontSize(fontSizeXL),
						s.FontWeight(s.Semibold),
						s.FontFeatures("tnum"),
						s.TextAlign(s.Center),
						s.SingleLine(true),
						s.TextColor(primaryInkColor()),
					)
				})
				renderCalendarNavButton(calendarIconNext, tr(m.Lang, "下个月（PageDown）", "Next month (PageDown)"), 26, 26, func() {
					calendarShiftMonth(calSig, 1, m.Now)
				})
			})
			viewingToday := month.Year() == m.Now.In(m.Now.Location()).Year() && month.Month() == m.Now.In(m.Now.Location()).Month()
			renderCalendarTextButton(tr(m.Lang, "今天", "Today"), tr(m.Lang, "回到今天（T）", "Jump to today (T)"), viewingToday, m, func() {
				calSig.Set(initialCalendarViewState(m.Now))
			})
			renderCalendarRefreshButton(m, onRefresh)
			renderCalendarNavButton(calendarIconClose, tr(m.Lang, "关闭（Esc）", "Close (Esc)"), 28, 30, onClose)
		})
	})
}

func renderCalendarRefreshButton(m RenderModel, onRefresh func()) {
	tip := tr(m.Lang, "立即刷新", "Refresh now")
	iconCol := secondaryInkColor()
	if m.Refreshing {
		tip = tr(m.Lang, "正在刷新…", "Refreshing…")
		iconCol = mutedInkColor()
	} else if !m.UpdatedAt.IsZero() {
		tip += tr(m.Lang, " · 更新于 ", " · Updated ") + m.UpdatedAt.Local().Format("15:04:05")
	}
	el := ui.Box().Style(
		s.Width(s.Px(30)),
		s.Height(s.Px(30)),
		s.Radius(8),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Cursor(s.CursorPointer),
		s.Background(s.LightDark(s.RGBA(15, 23, 42, 0.04), s.RGBA(255, 255, 255, 0.05))),
		s.Hover(s.Background(s.LightDark(s.RGBA(0, 0, 0, 0.07), s.RGBA(255, 255, 255, 0.10)))),
	).OnClick(func() {
		if onRefresh != nil && !m.Refreshing {
			onRefresh()
		}
	}).Children(func() {
		renderResetIcon(14, iconCol)
	})
	el.Tooltip(tip)
	el.Label(tip)
}

type calendarNavIcon int

const (
	calendarIconPrev calendarNavIcon = iota
	calendarIconNext
	calendarIconClose
)

func renderCalendarNavButton(icon calendarNavIcon, tip string, width, height float32, onClick func()) {
	el := ui.Box().Style(
		s.Width(s.Px(width)),
		s.Height(s.Px(height)),
		s.Radius(6),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Cursor(s.CursorPointer),
		s.Background(s.Transparent),
		s.Hover(s.Background(s.LightDark(s.RGBA(0, 0, 0, 0.07), s.RGBA(255, 255, 255, 0.10)))),
	).OnClick(func() {
		if onClick != nil {
			onClick()
		}
	}).Children(func() {
		renderCalendarNavIcon(icon, secondaryInkColor())
	})
	if tip != "" {
		el.Tooltip(tip)
		el.Label(tip)
	}
}

// renderCalendarNavIcon draws the month arrows and the close mark as strokes
// centered on the icon box. The text glyphs ‹, › and × sit low in their line box.
func renderCalendarNavIcon(icon calendarNavIcon, col s.Color) {
	const size = 12
	ui.Box().Style(s.Width(s.Px(size)), s.Height(s.Px(size)), s.NoShrink(true)).Draw(func(p *ui.Painter, r ui.Rect) {
		cx := r.X + r.W/2
		cy := r.Y + r.H/2
		path := &ui.Path{}
		switch icon {
		case calendarIconClose:
			const d = 2.5
			path.MoveTo(cx-d, cy-d).LineTo(cx+d, cy+d)
			path.MoveTo(cx+d, cy-d).LineTo(cx-d, cy+d)
		case calendarIconNext:
			path.MoveTo(cx-1.2, cy-2.1).LineTo(cx+1.4, cy).LineTo(cx-1.2, cy+2.1)
		default:
			path.MoveTo(cx+1.2, cy-2.1).LineTo(cx-1.4, cy).LineTo(cx+1.2, cy+2.1)
		}
		path.Cap(ui.RoundCap)
		p.StrokePath(path, 1.25, col)
	})
}

func renderCalendarTextButton(label, tip string, active bool, m RenderModel, onClick func()) {
	bg := s.LightDark(s.RGBA(15, 23, 42, 0.04), s.RGBA(255, 255, 255, 0.05))
	col := secondaryInkColor()
	if active {
		bg = accentTintColor(m.Accent)
		col = accentColor(m.Accent)
	}
	el := ui.Box().Style(
		s.Height(s.Px(30)),
		s.Padding(0, 12),
		s.Radius(8),
		s.Align(s.Center),
		s.Justify(s.Center),
		s.Cursor(s.CursorPointer),
		s.Background(bg),
		s.Hover(s.Background(s.LightDark(s.RGBA(0, 0, 0, 0.07), s.RGBA(255, 255, 255, 0.10)))),
	).OnClick(func() {
		if onClick != nil {
			onClick()
		}
	}).Children(func() {
		ui.Text(label).Style(
			s.FontSize(fontSizeLG),
			s.FontWeight(s.Medium),
			s.SingleLine(true),
			s.TextColor(col),
		)
	})
	if tip != "" {
		el.Tooltip(tip)
	}
}

func renderCalendarWeekdayRow(lang string) {
	var labels []string
	switch lang {
	case "en":
		labels = []string{"Mon", "Tue", "Wed", "Thu", "Fri", "Sat", "Sun"}
	case "zh-TW":
		labels = []string{"週一", "週二", "週三", "週四", "週五", "週六", "週日"}
	case "ja":
		labels = []string{"月", "火", "水", "木", "金", "土", "日"}
	case "ko":
		labels = []string{"월", "화", "수", "목", "금", "토", "일"}
	default:
		labels = []string{"周一", "周二", "周三", "周四", "周五", "周六", "周日"}
	}
	ui.Row().Style(s.Width(s.Fill), s.Padding(0, 1)).Children(func() {
		for i, label := range labels {
			l := label
			col := secondaryInkColor()
			if i >= 5 {
				col = mutedInkColor()
			}
			ui.Row().Style(s.Grow(1), s.Basis(s.Px(0)), s.Justify(s.Center)).Children(func() {
				ui.Text(l).Style(
					s.FontSize(fontSizeSM),
					s.FontWeight(s.Medium),
					s.TextColor(col),
				)
			})
		}
	})
}

func renderCalendarGrid(m RenderModel, cal CalendarMonth, st CalendarViewState, calSig *ui.Signal[CalendarViewState], layout calendarLayout) {
	ui.Column().Style(
		s.Width(s.Fill),
		s.Radius(10),
		s.BorderWidth(1),
		s.BorderColor(tokenLine.color()),
		s.Overflow(s.Clip),
		s.Background(s.LightDark(s.RGBA(255, 255, 255, 0.35), s.RGBA(255, 255, 255, 0.018))),
	).Children(func() {
		for wi, week := range cal.Weeks {
			renderCalendarWeek(m, week, wi == len(cal.Weeks)-1, st, calSig, layout)
		}
	})
}

func renderCalendarWeek(m RenderModel, week []CalendarDay, last bool, st CalendarViewState, calSig *ui.Signal[CalendarViewState], layout calendarLayout) {
	row := ui.Box().Style(
		s.Width(s.Fill),
		s.Height(s.Px(calendarWeekHeight)),
		s.NoShrink(true),
		s.Position(s.Relative),
		s.Overflow(s.Clip),
	)
	row.Children(func() {
		ui.Row().Style(
			s.Position(s.Absolute), s.Left(s.Px(0)), s.Top(s.Px(0)), s.Right(s.Px(0)), s.Bottom(s.Px(0)),
		).Children(func() {
			for di, day := range week {
				d := day
				key := calendarDateKey(d.Date)
				renderCalendarDayCell(m, d, st.Selected == key, di == len(week)-1, last, layout, func() {
					calendarSelectDay(calSig, d.Date)
				})
			}
		})
		// The selected-day outline sits under the cycle bars so it does not cut through their labels.
		ui.Box().Style(
			s.Position(s.Absolute), s.Left(s.Px(0)), s.Top(s.Px(0)), s.Right(s.Px(0)), s.Bottom(s.Px(0)),
		).IgnoreInput(true).Children(func() {
			for di, day := range week {
				if st.Selected != calendarDateKey(day.Date) {
					continue
				}
				left := float32(di) / 7 * 100
				ui.Box().Style(
					s.Position(s.Absolute),
					s.Left(s.Percent(left)),
					s.Width(s.Percent(100.0/7)),
					s.Top(s.Px(0)),
					s.Bottom(s.Px(0)),
					s.BorderWidth(2),
					s.BorderColor(accentColor(m.Accent)),
					s.Radius(2),
				).IgnoreInput(true)
			}
		})
		// Cycle bars span the whole week so a label can use every day the cycle covers.
		// Each lane is its own clipped row in normal flow, so neighbouring lanes stay apart.
		ui.Column().Style(
			s.Position(s.Absolute), s.Left(s.Px(0)), s.Top(s.Px(calendarDayNumHeight)), s.Right(s.Px(0)),
			s.Gap(layout.Gap),
			s.Overflow(s.Clip),
		).IgnoreInput(true).Children(func() {
			for lane := 0; lane < layout.Lanes; lane++ {
				ln := lane
				ui.Box().Style(
					s.Width(s.Fill),
					s.Height(s.Px(layout.Height)),
					s.NoShrink(true),
					s.Position(s.Relative),
					s.Overflow(s.Clip),
				).Children(func() {
					renderCalendarWeekBars(m, week, ln, layout)
				})
			}
		})
	})
}

func renderCalendarDayCell(m RenderModel, day CalendarDay, selected bool, lastCol, lastRow bool, layout calendarLayout, onSelect func()) {
	bg := s.Transparent
	if !day.InMonth {
		bg = s.LightDark(s.RGBA(15, 23, 42, 0.025), s.RGBA(0, 0, 0, 0.16))
	} else if day.Date.Weekday() == time.Saturday || day.Date.Weekday() == time.Sunday {
		bg = s.LightDark(s.RGBA(15, 23, 42, 0.018), s.RGBA(255, 255, 255, 0.014))
	}
	if selected {
		bg = accentTintColor(m.Accent)
	}

	el := ui.Column().Style(
		s.Grow(1),
		s.Basis(s.Px(0)),
		s.Height(s.Fill),
		s.Background(bg),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(s.LightDark(s.RGBA(0, 0, 0, 0.035), s.RGBA(255, 255, 255, 0.045)))),
	)
	if selected {
		el.Style(s.Hover(s.Background(accentTintColor(m.Accent))))
	}
	line := tokenLine.color()
	el.Draw(func(p *ui.Painter, r ui.Rect) {
		if !lastCol {
			p.Line(r.X+r.W-0.5, r.Y, r.X+r.W-0.5, r.Y+r.H, 1, line)
		}
		if !lastRow {
			p.Line(r.X, r.Y+r.H-0.5, r.X+r.W, r.Y+r.H-0.5, 1, line)
		}
	})
	el.OnClick(func() {
		if onSelect != nil {
			onSelect()
		}
	})

	dayNumCol := primaryInkColor()
	if !day.InMonth {
		dayNumCol = mutedInkColor()
	}
	hidden := 0
	for _, cw := range day.Active {
		if cw.Lane >= layout.Lanes {
			hidden++
		}
	}
	predictedHidden := false
	for _, cw := range day.Predicted {
		if cw.Lane >= layout.Lanes {
			predictedHidden = true
		}
	}

	el.Children(func() {
		ui.Row().Style(
			s.Width(s.Fill),
			s.Height(s.Px(calendarDayNumHeight)),
			s.Padding(0, 8, 0, 9),
			s.Align(s.Center),
			s.Gap(4),
		).Children(func() {
			if day.Today {
				ui.Box().Style(
					s.Width(s.Px(15)),
					s.Height(s.Px(14)),
					s.Radius(7),
					s.Align(s.Center),
					s.Justify(s.Center),
					s.Background(accentColor(m.Accent)),
				).Children(func() {
					ui.Text(fmt.Sprintf("%d", day.Date.Day())).Style(
						s.FontSize(fontSizeSM),
						s.FontWeight(s.Semibold),
						s.FontFeatures("tnum"),
						s.TextColor(s.RGB(255, 255, 255)),
					)
				})
			} else {
				ui.Text(fmt.Sprintf("%d", day.Date.Day())).Style(
					s.FontSize(fontSizeSM),
					s.FontWeight(s.Medium),
					s.FontFeatures("tnum"),
					s.Padding(0, 0, 0, 3),
					s.TextColor(dayNumCol),
				)
			}
			if predictedHidden {
				renderHourglassIcon(10, paceAccentColor(PaceHot))
			}
			ui.Row().Style(s.Grow(1))
			if hidden > 0 {
				ui.Text(fmt.Sprintf("+%d", hidden)).Style(
					s.FontSize(fontSizeSM),
					s.FontWeight(s.Medium),
					s.FontFeatures("tnum"),
					s.TextColor(secondaryInkColor()),
				)
			}
			if len(day.Resets) > 0 && hiddenResets(day, layout.Lanes) {
				renderResetIcon(10, secondaryInkColor())
			}
		})
	})
	bindCalendarDayTooltip(el, m, day)
}

func hiddenResets(day CalendarDay, lanes int) bool {
	for _, cw := range day.Resets {
		if cw.Lane >= lanes {
			return true
		}
	}
	return false
}

type calendarSegment struct {
	Window         CalendarWindow
	Start, End     float64 // in days from the start of the week, within [0, 7]
	StartsHere     bool
	EndsHere       bool
	NowAt          float64 // position of now in the same units; outside [Start, End] when not crossed
	PredictedAt    float64
	HasPredictedAt bool
	Continues      bool // the cycle began in an earlier week
}

func calendarDaysBetween(from, to time.Time) int {
	a := time.Date(from.Year(), from.Month(), from.Day(), 0, 0, 0, 0, time.UTC)
	b := time.Date(to.Year(), to.Month(), to.Day(), 0, 0, 0, 0, time.UTC)
	return int(b.Sub(a).Hours() / 24)
}

func calendarWeekFraction(t, weekStart time.Time) float64 {
	t = t.In(weekStart.Location())
	days := calendarDaysBetween(weekStart, t)
	secs := t.Hour()*3600 + t.Minute()*60 + t.Second()
	return float64(days) + float64(secs)/86400
}

func calendarWeekSegments(week []CalendarDay, windows []CalendarWindow, now time.Time, lanes int) []calendarSegment {
	if len(week) == 0 {
		return nil
	}
	weekStart := calendarDayStart(week[0].Date)
	var segs []calendarSegment
	for _, cw := range windows {
		if cw.Lane >= lanes {
			continue
		}
		start := calendarWeekFraction(cw.StartAt, weekStart)
		end := calendarWeekFraction(cw.ResetsAt, weekStart)
		if cw.ResetOnly {
			// Only the reset is known: draw a marker chip that stays inside the reset day.
			dayStart := math.Floor(end)
			start = dayStart + 0.04
			end = min(dayStart+0.96, 7)
		}
		if end <= 0 || start >= 7 || end < start || (end == start && !cw.ResetOnly) {
			continue
		}
		if cw.ResetOnly && (calendarWeekFraction(cw.ResetsAt, weekStart) < 0 || calendarWeekFraction(cw.ResetsAt, weekStart) >= 7) {
			continue
		}
		seg := calendarSegment{
			Window:     cw,
			Start:      max(start, 0),
			End:        min(end, 7),
			StartsHere: start >= 0,
			EndsHere:   end <= 7,
			NowAt:      calendarWeekFraction(now, weekStart),
		}
		if !cw.PredictedOutAt.IsZero() {
			p := calendarWeekFraction(cw.PredictedOutAt, weekStart)
			if p >= seg.Start && p <= seg.End && p >= 0 && p < 7 {
				seg.PredictedAt = p
				seg.HasPredictedAt = true
			}
		}
		segs = append(segs, seg)
	}
	return segs
}

func renderCalendarWeekBars(m RenderModel, week []CalendarDay, lane int, layout calendarLayout) {
	seen := map[int]bool{}
	var windows []CalendarWindow
	for _, day := range week {
		for _, cw := range day.Active {
			if cw.Lane == lane && !seen[cw.Index] {
				seen[cw.Index] = true
				windows = append(windows, cw)
			}
		}
	}
	segs := calendarWeekSegments(week, windows, m.Now, layout.Lanes)
	for i, seg := range segs {
		seg.Continues = seg.Start == 0 && !seg.StartsHere
		// A short tail at the start of a week is widened, when its lane is free,
		// so that it can show the window abbreviation.
		if seg.Continues && seg.EndsHere && seg.End-seg.Start < calendarTailSpan {
			limit := 7.0
			for j, other := range segs {
				if j != i && other.Start >= seg.End && other.Start < limit {
					limit = other.Start
				}
			}
			seg.End = min(calendarTailSpan, limit)
		}
		renderCalendarSegment(m, seg, layout)
	}
}

func renderCalendarSegment(m RenderModel, seg calendarSegment, layout calendarLayout) {
	cw := seg.Window
	start, end := seg.Start, seg.End
	// Short cycles (for example a 5-hour window) become a chip that fills most of
	// the day they fall in, so their icon and name stay readable.
	if !cw.ResetOnly && seg.EndsHere && seg.StartsHere && end-start < 0.9 && math.Floor(start) == math.Floor(end-1e-9) {
		dayStart := math.Floor(start)
		start = dayStart + 0.04
		end = min(dayStart+0.96, 7)
	}
	const minSpan = 0.2
	if end-start < minSpan && !(seg.Continues && seg.EndsHere) {
		dayEnd := float64(int(start) + 1)
		end = min(start+minSpan, max(dayEnd, end))
		if end > 7 {
			end = 7
			start = max(0, end-minSpan)
		}
	}
	leftPct := float32(start / 7 * 100)
	widthPct := float32((end - start) / 7 * 100)
	pxWidth := (end - start) * calendarDayWidthPx

	bar := ui.Row().Style(
		s.Position(s.Absolute),
		s.Left(s.Percent(leftPct)),
		s.Width(s.Percent(widthPct)),
		s.Top(s.Px(0)),
		s.Height(s.Px(layout.Height)),
		s.Align(s.Center),
		s.Padding(0, 3, 0, 4),
		s.Gap(3),
		s.Overflow(s.Clip),
	)

	fillFuture := calendarProviderFill(cw.Provider, 0.26, 0.32)
	fillPast := calendarProviderFill(cw.Provider, 0.11, 0.13)
	accent := providerAccentColor(cw.Provider)
	if cw.Stale {
		fillFuture = calendarProviderFill(cw.Provider, 0.13, 0.16)
		fillPast = calendarProviderFill(cw.Provider, 0.06, 0.07)
	}
	insetL, insetR := float32(0), float32(0)
	if seg.StartsHere && !cw.ResetOnly {
		insetL = 2
	}
	if seg.EndsHere {
		insetR = 2
	}
	radius := float32(4)
	nowAt := seg.NowAt
	spanStart, spanEnd := start, end
	bar.Draw(func(p *ui.Painter, r ui.Rect) {
		x0 := r.X + insetL
		x1 := r.X + r.W - insetR
		if x1-x0 < 1 {
			return
		}
		rect := ui.Rect{X: x0, Y: r.Y, W: x1 - x0, H: r.H}
		rl, rr := radius, radius
		if !seg.StartsHere {
			rl = 0
		}
		if !seg.EndsHere {
			rr = 0
		}
		drawPart := func(part ui.Rect, col s.Color) {
			if part.W <= 0 {
				return
			}
			p.Clip(part, 0, func() {
				ext := ui.Rect{X: rect.X, Y: rect.Y, W: rect.W, H: rect.H}
				if rl == 0 {
					ext.X -= radius
					ext.W += radius
				}
				if rr == 0 {
					ext.W += radius
				}
				p.Fill(ext, col, radius)
			})
		}
		span := spanEnd - spanStart
		switch {
		case cw.ResetOnly:
			drawPart(rect, fillFuture)
		case span <= 0 || nowAt >= spanEnd:
			drawPart(rect, fillPast)
		case nowAt <= spanStart:
			drawPart(rect, fillFuture)
		default:
			cut := rect.X + rect.W*float32((nowAt-spanStart)/span)
			drawPart(ui.Rect{X: rect.X, Y: rect.Y, W: cut - rect.X, H: rect.H}, fillPast)
			drawPart(ui.Rect{X: cut, Y: rect.Y, W: rect.X + rect.W - cut, H: rect.H}, fillFuture)
		}
		if seg.StartsHere && !cw.ResetOnly {
			p.Fill(ui.Rect{X: x0, Y: r.Y + 2, W: 2.5, H: r.H - 4}, accent, 1.25)
		}
		if seg.EndsHere {
			p.Fill(ui.Rect{X: x1 - 2, Y: r.Y + 1, W: 2, H: r.H - 2}, accent, 1)
		}
		if cw.Stale {
			// A dashed outline marks stale readings while the bar keeps its provider color.
			p.StrokeDashed(ui.Rect{X: x0, Y: r.Y + 0.5, W: x1 - x0, H: r.H - 1}, accent, radius, 1)
		}
	})

	textCol := primaryInkColor()
	showIcon := pxWidth >= 18
	showReset := seg.EndsHere && pxWidth >= 32
	showPace := seg.EndsHere && !cw.Stale && pxWidth >= 60 && calendarPaceNeedsMark(cw)
	// Reserve room for padding, the icon, the pace mark, and the reset icon before choosing a label.
	available := pxWidth - 9
	if showIcon {
		available -= 12
	}
	if seg.StartsHere && !cw.ResetOnly {
		available -= 3
	}
	if showReset {
		available -= 12
	}
	if showPace {
		available -= 9
	}
	label := calendarBarLabel(cw, available, seg.Continues, m.Lang)
	iconSize := float32(9)
	if layout.Height >= 15 {
		iconSize = 10
	}
	bar.Children(func() {
		if seg.StartsHere && !cw.ResetOnly {
			ui.Box().Style(s.Width(s.Px(3)), s.NoShrink(true))
		}
		if showIcon {
			providerIconElement(m, AccountQuota{Provider: cw.Provider}, iconSize, 5)
		}
		if label != "" {
			ui.Text(label).Style(
				s.FontSize(layout.Font),
				s.FontWeight(s.Medium),
				s.SingleLine(true),
				s.NoShrink(true),
				s.TextColor(textCol),
			)
		}
		ui.Row().Style(s.Grow(1))
		if showPace {
			ui.Box().Style(
				s.Width(s.Px(6)),
				s.Height(s.Px(6)),
				s.Radius(3),
				s.NoShrink(true),
				s.Background(calendarPaceColor(cw)),
			)
		}
		if showReset {
			renderResetIcon(iconSize, accent)
		}
	})

	if seg.HasPredictedAt {
		pos := float32((seg.PredictedAt - start) / (end - start) * 100)
		if end > start {
			ui.Box().Style(
				s.Position(s.Absolute),
				s.Left(s.Percent(leftPct+widthPct*pos/100)),
				s.Top(s.Px(0)),
				s.Width(s.Px(11)),
				s.Height(s.Px(layout.Height)),
				s.Align(s.Center),
				s.Justify(s.Center),
				s.Radius(3),
				s.Background(s.LightDark(s.RGBA(255, 244, 240, 0.92), s.RGBA(48, 24, 22, 0.92))),
			).Children(func() {
				renderHourglassIcon(9, paceAccentColor(PaceHot))
			})
		}
	}
}

// calendarTextWidth estimates the width of 9px medium text.
func calendarTextWidth(text string) float64 {
	w := 0.0
	for _, r := range text {
		switch {
		case r >= 0x2E80:
			w += 9
		case r == ' ':
			w += 2.6
		case r >= 'A' && r <= 'Z':
			w += 6
		case r == 'i' || r == 'l' || r == 'I' || r == '.' || r == '·':
			w += 2.8
		default:
			w += 5
		}
	}
	return w
}

// calendarPaceNeedsMark reports whether a cycle's pace deserves a mark on its bar.
func calendarPaceNeedsMark(cw CalendarWindow) bool {
	if !cw.Pace.HasPace && cw.Pace.Zone != PaceDepleted {
		return false
	}
	switch cw.Pace.Zone {
	case PaceWarning, PaceHot, PaceDepleted:
		return true
	}
	return cw.Remaining <= 0
}

// calendarBarLabel picks the longest label that fits the space left on a cycle bar.
// A part that continues from an earlier week uses the compact window name.
func calendarBarLabel(cw CalendarWindow, available float64, continues bool, lang string) string {
	account := calendarCompactAccount(cw.AccountName)
	micro := MicroWindowLabel(cw.WindowName, lang)
	short := account
	switch strings.ToLower(account) {
	case "antigravity":
		short = "AG"
	case "workbuddy ai":
		short = "WB AI"
	case "workbuddy":
		short = "WB"
	case "opencode go":
		short = "OC Go"
	case "openrouter":
		short = "OR"
	}
	withWindow := func(name, window string) string {
		if strings.EqualFold(strings.TrimSpace(name), strings.TrimSpace(window)) {
			return name
		}
		return name + " " + window
	}
	candidates := []string{
		withWindow(account, ShortWindowLabel(cw.WindowName, lang)),
		withWindow(account, micro),
		withWindow(short, micro),
		micro,
	}
	if continues {
		candidates = candidates[1:]
	}
	for _, label := range candidates {
		if calendarTextWidth(label) <= available {
			return label
		}
	}
	return ""
}

func calendarCompactAccount(name string) string {
	for _, sep := range []string{" (", "（"} {
		if i := strings.Index(name, sep); i > 0 {
			return strings.TrimSpace(name[:i])
		}
	}
	return name
}

func calendarLegendText(text string) {
	ui.Text(text).Style(s.FontSize(fontSizeSM), s.SingleLine(true), s.TextColor(secondaryInkColor()))
}

func renderCalendarLegend(m RenderModel) {
	staleCol := providerAccentColor("agy-tui")
	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(14), s.Padding(1, 2, 0, 2)).Children(func() {
		ui.Row().Style(s.Align(s.Center), s.Gap(5)).Children(func() {
			ui.Box().Style(s.Width(s.Px(12)), s.Height(s.Px(8)), s.Radius(2), s.Background(calendarProviderFill("codex", 0.10, 0.12)))
			ui.Box().Style(s.Width(s.Px(18)), s.Height(s.Px(8)), s.Radius(2), s.Background(calendarProviderFill("codex", 0.28, 0.34)))
			calendarLegendText(tr(m.Lang, "浅色为已过去，颜色区分服务商", "Faded part has passed; color marks the provider"))
		})
		ui.Row().Style(s.Align(s.Center), s.Gap(4)).Children(func() {
			ui.Box().Style(
				s.Width(s.Px(22)),
				s.Height(s.Px(9)),
				s.Radius(2),
				s.Background(calendarProviderFill("agy-tui", 0.13, 0.16)),
			).Draw(func(p *ui.Painter, r ui.Rect) {
				p.StrokeDashed(r, staleCol, 2, 1)
			})
			calendarLegendText(tr(m.Lang, "虚线为陈旧", "Dashed: stale"))
		})
		ui.Row().Style(s.Align(s.Center), s.Gap(4)).Children(func() {
			renderResetIcon(11, secondaryInkColor())
			calendarLegendText(tr(m.Lang, "重置", "Reset"))
		})
		ui.Row().Style(s.Align(s.Center), s.Gap(3)).Children(func() {
			ui.Box().Style(s.Width(s.Px(6)), s.Height(s.Px(6)), s.Radius(3), s.Background(paceAccentColor(PaceWarning)))
			ui.Box().Style(s.Width(s.Px(6)), s.Height(s.Px(6)), s.Radius(3), s.Background(paceAccentColor(PaceHot)))
			ui.Box().Style(s.Width(s.Px(6)), s.Height(s.Px(6)), s.Radius(3), s.Background(tokenCrit.color()))
			calendarLegendText(tr(m.Lang, "偏快、将耗尽、已耗尽", "Tight, running out, depleted"))
		})
		ui.Row().Style(s.Align(s.Center), s.Gap(4)).Children(func() {
			renderHourglassIcon(11, paceAccentColor(PaceHot))
			calendarLegendText(tr(m.Lang, "预计耗尽", "Est. runs out"))
		})
		ui.Row().Style(s.Grow(1))
		ui.Text(tr(m.Lang, "方向键选择日期", "Arrow keys select a day")).Style(
			s.FontSize(fontSizeSM), s.SingleLine(true), s.TextColor(mutedInkColor()))
	})
}

func calendarSortedWindows(list []CalendarWindow) []CalendarWindow {
	out := append([]CalendarWindow(nil), list...)
	sort.SliceStable(out, func(i, j int) bool {
		if !out[i].ResetsAt.Equal(out[j].ResetsAt) {
			return out[i].ResetsAt.Before(out[j].ResetsAt)
		}
		return calendarWindowTitle(out[i], "") < calendarWindowTitle(out[j], "")
	})
	return out
}

func renderCalendarFilterButton(label string, active bool, onClick func()) ui.Element {
	bg := s.LightDark(s.RGBA(15, 23, 42, 0.05), s.RGBA(255, 255, 255, 0.06))
	border := tokenLine.color()
	col := secondaryInkColor()
	if active {
		bg = s.LightDark(s.RGBA(15, 23, 42, 0.10), s.RGBA(255, 255, 255, 0.12))
		col = primaryInkColor()
	}
	return ui.Row().Style(
		s.Height(s.Px(26)),
		s.Padding(0, 9),
		s.Align(s.Center),
		s.Gap(5),
		s.Radius(7),
		s.BorderWidth(1),
		s.BorderColor(border),
		s.Background(bg),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(s.LightDark(s.RGBA(0, 0, 0, 0.08), s.RGBA(255, 255, 255, 0.12)))),
	).OnClick(onClick).Children(func() {
		ui.Text(label).Style(
			s.FontSize(fontSizeSM),
			s.FontWeight(s.Medium),
			s.SingleLine(true),
			s.TextColor(col),
		)
	})
}

func renderCalendarProviderOption(label, provider string, checked bool, onClick func()) {
	ui.Row().Style(
		s.Width(s.Fill),
		s.Height(s.Px(28)),
		s.Padding(0, 6),
		s.Align(s.Center),
		s.Gap(8),
		s.Radius(6),
		s.Cursor(s.CursorPointer),
		s.Hover(s.Background(s.LightDark(s.RGBA(0, 0, 0, 0.05), s.RGBA(255, 255, 255, 0.08)))),
	).OnClick(onClick).Children(func() {
		box := ui.Box().Style(
			s.Width(s.Px(14)),
			s.Height(s.Px(14)),
			s.Radius(4),
			s.NoShrink(true),
			s.Align(s.Center),
			s.Justify(s.Center),
			s.BorderWidth(1),
			s.BorderColor(s.LightDark(s.RGBA(15, 23, 42, 0.30), s.RGBA(255, 255, 255, 0.32))),
		)
		if checked {
			box.Style(s.Background(providerAccentColor(providerOrDefault(provider))), s.BorderColor(s.Transparent))
		}
		box.Children(func() {
			if checked {
				ui.Text("✓").Style(s.FontSize(fontSizeSM), s.FontWeight(s.Bold), s.TextColor(s.RGB(255, 255, 255)))
			}
		})
		if provider != "" {
			ui.Box().Style(
				s.Width(s.Px(8)),
				s.Height(s.Px(8)),
				s.Radius(4),
				s.NoShrink(true),
				s.Background(providerAccentColor(provider)),
			)
		}
		ui.Text(label).Style(
			s.FontSize(fontSizeMD),
			s.SingleLine(true),
			s.TextColor(primaryInkColor()),
		)
	})
}

func providerOrDefault(provider string) string {
	if provider == "" {
		return "codex"
	}
	return provider
}

func renderCalendarFilters(m RenderModel, all CalendarMonth, filter CalendarFilter, filterSig *ui.Signal[CalendarFilter]) {
	ids, names := calendarProviders(all)
	selected := filter.providerList()
	providerLabel := tr(m.Lang, "全部服务商", "All providers")
	if len(selected) == 1 {
		if name, ok := names[selected[0]]; ok {
			providerLabel = name
		}
	} else if len(selected) > 1 {
		providerLabel = trf(m.Lang, "已选 %d 个", "%d selected", len(selected))
	}

	ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
		shortLabel := tr(m.Lang, "显示 5 小时周期", "Show 5-hour cycles")
		if filter.ShowShort {
			shortLabel = "✓ " + shortLabel
		}
		renderCalendarFilterButton(shortLabel, filter.ShowShort, func() {
			filterSig.Update(func(f CalendarFilter) CalendarFilter {
				f.ShowShort = !f.ShowShort
				return f
			})
		}).Tooltip(tr(m.Lang, "在月历网格中显示 5 小时周期；右侧明细始终列出当天的 5 小时窗口", "Show 5-hour cycles in the month grid. The day details always list that day's 5-hour windows."))

		if len(ids) < 2 {
			return
		}
		anchor := renderCalendarFilterButton(providerLabel+" ▾", len(selected) > 0, func() {
			filterSig.Update(func(f CalendarFilter) CalendarFilter {
				f.MenuOpen = !f.MenuOpen
				return f
			})
		})
		menuOpen := ui.NewSignal(filter.MenuOpen)
		ui.Effect(func() {
			open := menuOpen.Get()
			if open != filterSig.Peek().MenuOpen {
				filterSig.Update(func(f CalendarFilter) CalendarFilter {
					f.MenuOpen = open
					return f
				})
			}
		})
		ui.Popover(anchor, menuOpen, func(panel ui.Element) {
			panel.Style(
				s.Width(s.Px(190)),
				s.Padding(5),
				s.Gap(1),
				s.Background(s.LightDark(s.RGB(250, 251, 253), s.RGB(32, 36, 44))),
				s.BorderColor(tokenLine.color()),
			)
			ui.Dynamic(func() {
				current := filterSig.Get()
				renderCalendarProviderOption(tr(m.Lang, "全部", "All"), "", current.Providers == "", func() {
					filterSig.Update(func(f CalendarFilter) CalendarFilter {
						f.Providers = ""
						return f
					})
				})
				for _, id := range ids {
					id := id
					checked := current.Providers == "" || current.allowsProvider(id)
					renderCalendarProviderOption(names[id], id, checked, func() {
						filterSig.Update(func(f CalendarFilter) CalendarFilter {
							return f.toggleProvider(id, ids)
						})
					})
				}
			})
		})
	})
}

func renderCalendarDetail(m RenderModel, all, cal CalendarMonth, st CalendarViewState, filter CalendarFilter, filterSig *ui.Signal[CalendarFilter]) {
	day, ok := calendarSelectedDay(cal, st.Selected)
	unfilteredDay, _ := calendarSelectedDay(FilterCalendarMonth(all, CalendarFilter{}, true), st.Selected)
	ui.Column().Style(
		s.Width(s.Px(calendarDetailWidth)),
		s.NoShrink(true),
		s.Height(s.Fill),
		s.Gap(6),
		s.Padding(12, 0, 10, 0),
		s.Radius(10),
		s.Background(s.LightDark(s.RGBA(255, 255, 255, 0.45), s.RGBA(255, 255, 255, 0.03))),
		s.BorderWidth(1),
		s.BorderColor(tokenLine.color()),
	).Children(func() {
		if !cal.HasData {
			ui.Column().Style(s.Width(s.Fill), s.Padding(0, 12), s.Gap(6)).Children(func() {
				ui.Text(tr(m.Lang, "本月没有当前周期", "No current cycles in this month")).Style(
					s.FontSize(fontSizeLG), s.FontWeight(s.Medium), s.TextColor(primaryInkColor()))
				ui.Text(tr(m.Lang, "日历只显示正在进行、且带重置时间的额度周期。切换到其他月份可以查看跨月的周期。", "The calendar only shows cycles in progress that have a reset time. Switch months to see cycles that cross into another month.")).Style(
					s.FontSize(fontSizeSM), s.TextColor(mutedInkColor()))
			})
			return
		}
		title := tr(m.Lang, "选择日期", "Select a day")
		if ok {
			title = calendarDayTitle(day.Date, m.Lang)
			if day.Today {
				title += tr(m.Lang, " · 今天", " · Today")
			}
		}
		ui.Column().Style(s.Width(s.Fill), s.Gap(2), s.Padding(0, 12, 4, 12)).Children(func() {
			ui.Text(title).Style(s.FontSize(fontSizeXL), s.FontWeight(s.Semibold), s.TextColor(primaryInkColor()))
			summary := tr(m.Lang, "按重置时间排序", "Sorted by reset time")
			if ok && len(day.Active) > 0 {
				summary = trf(m.Lang, "%d 个周期", "%d cycles", len(day.Active))
				if len(day.Resets) > 0 {
					summary += trf(m.Lang, " · %d 个当天重置", " · %d reset this day", len(day.Resets))
				}
				summary += tr(m.Lang, " · 按重置时间排序", " · sorted by reset time")
			} else if ok {
				summary = ""
			}
			if summary != "" {
				ui.Text(summary).Style(s.FontSize(fontSizeSM), s.TextColor(mutedInkColor()))
			}
		})
		ui.Box().Style(s.Width(s.Fill), s.Padding(0, 12)).Children(func() {
			renderCalendarFilters(m, all, filter, filterSig)
		})
		if !ok || len(day.Active) == 0 {
			ui.Column().Style(s.Width(s.Fill), s.Padding(0, 12), s.Gap(4)).Children(func() {
				if filter.Providers != "" && len(unfilteredDay.Active) > 0 {
					ui.Text(tr(m.Lang, "当前筛选下这一天没有周期", "No cycles on this day with the current filter")).Style(
						s.FontSize(fontSizeSM), s.TextColor(secondaryInkColor()))
					ui.Row().Style(s.Padding(4, 0, 0, 0)).Children(func() {
						renderCalendarFilterButton(tr(m.Lang, "恢复默认筛选", "Reset filters"), false, func() {
							filterSig.Set(CalendarFilter{})
						})
					})
					return
				}
				msg := tr(m.Lang, "这一天不在任何当前周期内", "No current cycle covers this day")
				ui.Text(msg).Style(s.FontSize(fontSizeSM), s.TextColor(secondaryInkColor()))
				if next, found := calendarNextReset(cal.Windows, day.Date, ok); found {
					ui.Text(trf(m.Lang,
						"之后最近的重置：%s，%s",
						"Next reset after this day: %s, %s",
						calendarWindowTitle(next, m.Lang), calendarResetText(next.ResetsAt, m.Now, m.Lang),
					)).Style(s.FontSize(fontSizeSM), s.TextColor(mutedInkColor()))
				}
			})
			return
		}
		sv := ui.ScrollView().Style(
			s.Width(s.Fill),
			s.Grow(1),
			s.Padding(2, 12, 0, 12),
		).ScrollbarStyle(ui.ScrollbarStyle{
			TrackWidth:     12,
			ThumbWidth:     4,
			MaxLengthRatio: 0.45,
			Thumb:          s.LightDark(s.RGBA(0, 0, 0, 0.16), s.RGBA(255, 255, 255, 0.18)),
			Hover:          s.LightDark(s.RGBA(0, 0, 0, 0.28), s.RGBA(255, 255, 255, 0.30)),
			Active:         s.LightDark(s.RGBA(0, 0, 0, 0.40), s.RGBA(255, 255, 255, 0.42)),
		}).ScrollbarInsets(s.Pad(0, 0, 8, 0))
		sv.Children(func() {
			for i, cw := range calendarSortedWindows(day.Active) {
				renderCalendarDetailRow(m, day, cw, i > 0)
			}
		})
	})
}

// calendarNextReset finds the earliest current-cycle reset after the given day.
func calendarNextReset(windows []CalendarWindow, day time.Time, ok bool) (CalendarWindow, bool) {
	if !ok {
		return CalendarWindow{}, false
	}
	after := calendarDayStart(day).AddDate(0, 0, 1)
	var best CalendarWindow
	found := false
	for _, cw := range windows {
		if cw.ResetsAt.Before(after) {
			continue
		}
		if !found || cw.ResetsAt.Before(best.ResetsAt) {
			best = cw
			found = true
		}
	}
	return best, found
}

func calendarCycleSpanText(cw CalendarWindow, m RenderModel) string {
	loc := m.Now.Location()
	if cw.ResetOnly {
		return tr(m.Lang, "起点未知", "Start unknown")
	}
	// The reset time is already shown on the line above, so this line names only the start.
	start := cw.StartAt.In(loc)
	return trf(m.Lang,
		"始于 %s %s",
		"Starts %s %s",
		calendarShortDate(start, m.Lang), start.Format("15:04"))
}

func renderCalendarDetailRow(m RenderModel, day CalendarDay, cw CalendarWindow, divider bool) {
	row := ui.Column().Style(s.Width(s.Fill), s.Padding(8, 0, 8, 0), s.Gap(4))
	if divider {
		line := tokenLine.color()
		row.Draw(func(p *ui.Painter, r ui.Rect) {
			p.Line(r.X, r.Y, r.X+r.W, r.Y, 1, line)
		})
	}
	resetsToday := calendarSameDate(cw.ResetsAt.In(m.Now.Location()), day.Date)
	bindCalendarCycleTooltip(row, m, cw)
	row.Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(6)).Children(func() {
			providerIconElement(m, AccountQuota{Provider: cw.Provider}, 15, 6)
			ui.Text(cw.AccountName).Style(
				s.Shrink(1),
				s.FontSize(fontSizeLG),
				s.FontWeight(s.Medium),
				s.SingleLine(true),
				s.TextColor(primaryInkColor()),
			)
			ui.Row().Style(
				s.Padding(0, 6),
				s.Radius(5),
				s.NoShrink(true),
				s.Background(calendarProviderFill(cw.Provider, 0.12, 0.16)),
			).Children(func() {
				ui.Text(ShortWindowLabel(cw.WindowName, m.Lang)).Style(
					s.FontSize(fontSizeSM),
					s.SingleLine(true),
					s.TextColor(secondaryInkColor()),
				)
			})
			ui.Row().Style(s.Grow(1))
			if label := calendarPaceLabel(cw, m.Lang); label != "" {
				ui.Text(label).Style(
					s.FontSize(fontSizeSM),
					s.FontWeight(s.Medium),
					s.SingleLine(true),
					s.NoShrink(true),
					s.TextColor(calendarPaceColor(cw)),
				)
			}
		})

		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(8)).Children(func() {
			fillPct := cw.Remaining
			if m.PercentMode == "used" {
				fillPct = cw.Used
			}
			barCol := quotaVisualColor(cw.Provider, QuotaWindow{Used: cw.Used, Remaining: cw.Remaining}, m.WarnThresholdPct, m.BarColorMode, cw.Stale)
			ui.Box().Style(s.Grow(1), s.Basis(s.Px(0))).Children(func() {
				renderPaceBar(fillPct, barCol, cw.Pace, m.PercentMode, m.ShowPaceMarks && !cw.Stale, cw.Stale, 5, s.Width(s.Fill))
			})
			ui.Text(calendarPercentText(cw, m)).Style(
				s.Width(s.Px(62)),
				s.NoShrink(true),
				s.TextAlign(s.End),
				s.FontSize(fontSizeMD),
				s.FontWeight(s.Semibold),
				s.FontFeatures("tnum"),
				s.TextColor(calendarNumberColor(cw, m)),
			)
		})

		ui.Row().Style(s.Width(s.Fill), s.Align(s.Center), s.Gap(4)).Children(func() {
			iconCol := secondaryInkColor()
			if resetsToday {
				iconCol = providerAccentColor(cw.Provider)
			}
			renderResetIcon(11, iconCol)
			ui.Text(calendarResetText(cw.ResetsAt, m.Now, m.Lang)).Style(
				s.FontSize(fontSizeSM),
				s.FontFeatures("tnum"),
				s.SingleLine(true),
				s.NoShrink(true),
				s.TextColor(primaryInkColor()),
			)
			countdown := FormatResetCountdownText(cw.ResetsAt.Format(time.RFC3339), m.Now, m.Lang)
			ui.Text(trf(m.Lang, "%s 后", "in %s", countdown)).Style(
				s.FontSize(fontSizeSM),
				s.FontFeatures("tnum"),
				s.SingleLine(true),
				s.NoShrink(true),
				s.TextColor(mutedInkColor()),
			)
			ui.Row().Style(s.Grow(1))
			if p := calendarPredictionText(cw, m.Now, m.Lang); p != "" && !cw.Stale {
				col := secondaryInkColor()
				if !cw.PredictedOutAt.IsZero() {
					col = paceAccentColor(PaceHot)
				}
				if cw.Stale {
					col = mutedInkColor()
				}
				ui.Text(p).Style(s.FontSize(fontSizeSM), s.SingleLine(true), s.Shrink(1), s.TextColor(col))
			}
		})

		ui.Row().Style(s.Width(s.Fill)).Children(func() {
			ui.Text(calendarCycleSpanText(cw, m)).Style(
				s.FontSize(fontSizeSM),
				s.FontFeatures("tnum"),
				s.SingleLine(true),
				s.TextColor(mutedInkColor()),
			)
		})
	})
}
