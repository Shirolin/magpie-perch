package main

import "github.com/egoist/mygo/ui"

type menuOption struct {
	ID, Zh, En string
}

// Shared option lists keep tray, HUD and notch menus aligned.
var (
	surfaceMenuOptions = []menuOption{
		{"hud", "自由 HUD", "Free HUD"},
		{"notch", "贴边 Notch", "Edge notch"},
		{"taskbar-left", "任务栏左侧", "Taskbar left"},
		{"taskbar-right", "任务栏右侧", "Taskbar right"},
	}
	styleMenuOptions = []menuOption{
		{"glass", "玻璃卡片（步调进度条）", "Glass (pace bars)"},
		{"rings", "紧凑圆环（Magpie 风格）", "Rings (Magpie style)"},
		{"numbers", "极简微仪表（超紧凑）", "Numbers (micro meters)"},
		{"tabs", "单账号卡（顶部 Tab）", "Tabs (single account)"},
	}
	notchShowMenuOptions = []menuOption{
		{"show", "始终显示", "Always show"},
		{"hover", "悬停显示", "Show on hover"},
		{"hide", "隐藏（仅托盘）", "Hide (tray only)"},
	}
	notchEdgeMenuOptions = []menuOption{
		{"right", "右侧", "Right"},
		{"left", "左侧", "Left"},
		{"top", "顶部", "Top"},
		{"bottom", "底部", "Bottom"},
	}
)

func surfaceOptionChecked(id, surface, taskbarMode string) bool {
	switch id {
	case "taskbar-left":
		return surface == "taskbar" && taskbarMode == "left"
	case "taskbar-right":
		return surface == "taskbar" && taskbarMode == "right"
	}
	return surface == id
}

func (a *perchApp) selectSurfaceOption(id string) {
	switch id {
	case "taskbar-left":
		a.setTaskbarModeLocal("left")
	case "taskbar-right":
		a.setTaskbarModeLocal("right")
	default:
		a.setSurface(id)
	}
}

func addSurfaceMenu(menu *ui.Menu, lang, surface, taskbarMode string, onSelect func(string)) {
	menu.Submenu(tr(lang, "显示位置", "Display position"), func(sm *ui.Menu) {
		for _, option := range surfaceMenuOptions {
			opt := option
			sm.Item(tr(lang, opt.Zh, opt.En)).
				Checked(surfaceOptionChecked(opt.ID, surface, taskbarMode)).
				OnClick(func() { onSelect(opt.ID) })
		}
	})
}

func addStyleMenu(menu *ui.Menu, lang, style string, onSet func(string)) {
	menu.Submenu(tr(lang, "悬浮窗样式", "HUD style"), func(sm *ui.Menu) {
		for _, option := range styleMenuOptions {
			opt := option
			sm.Item(tr(lang, opt.Zh, opt.En)).
				Checked(style == opt.ID).
				OnClick(func() {
					if onSet != nil {
						onSet(opt.ID)
					}
				})
		}
	})
}

func addNotchShowMenu(menu *ui.Menu, lang, show string, onSet func(string)) {
	menu.Submenu(tr(lang, "Notch 显示方式", "Notch visibility"), func(sm *ui.Menu) {
		for _, option := range notchShowMenuOptions {
			opt := option
			sm.Item(tr(lang, opt.Zh, opt.En)).
				Checked(show == opt.ID).
				OnClick(func() { onSet(opt.ID) })
		}
	})
}

func addNotchEdgeMenu(menu *ui.Menu, lang, edge string, onSet func(string), onRecentre func()) {
	menu.Submenu(tr(lang, "Notch 贴边位置", "Notch edge"), func(sm *ui.Menu) {
		for _, option := range notchEdgeMenuOptions {
			opt := option
			sm.Item(tr(lang, opt.Zh, opt.En)).
				Checked(edge == opt.ID).
				OnClick(func() { onSet(opt.ID) })
		}
		sm.Separator()
		sm.Item(tr(lang, "重新居中", "Recentre")).OnClick(onRecentre)
	})
}
