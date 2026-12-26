// English source strings, localized from magpie.theme.lang.
// No page-local language preference or storage.
(function () {
  "use strict";

  const ZH = {
    "Magpie Perch · Quota HUD": "栖木 · 额度悬浮窗",
    "Native floating quota HUD; changes apply live": "原生额度悬浮窗，配置修改后自动热生效",
    "Reading settings…": "正在读取设置…",
    "Floating helper could not start": "悬浮窗未能启动",
    "Perch": "栖木",

    "Appearance": "外观样式",
    "Theme": "明暗主题",
    "Use Magpie setting follows Magpie's light/dark theme; Light or Dark fixes the widget theme": "「跟随 Magpie 设置」沿用 Magpie 的明暗主题；也可指定浅色或深色，让组件主题独立于 Magpie",
    "Light": "浅色",
    "Dark": "深色",
    "Right-click the HUD or tray to switch anytime": "右键悬浮窗或系统托盘也可随时切换",
    "HUD style": "悬浮窗样式",
    "Glass": "玻璃卡片",
    "Windows 11 Acrylic cards, progress bars and reset countdowns": "Win11 Acrylic 毛玻璃卡片、进度条与重置倒计时",
    "Acrylic cards with pace-marked bars, reset countdowns and click-to-expand details": "毛玻璃卡片、带步调刻度进度条、重置倒计时与点击展开详情",
    "Rings": "紧凑圆环",
    "Magpie-inspired horizontal ring cards with pace verdict and inline burn-down curve": "Magpie 风格横向圆环卡片，内置步调结论与消耗曲线",
    "Numbers": "极简微仪表",
    "Ultra-compact single-row list with account names and high-contrast remaining percentages": "超紧凑单行列表，仅保留账号名与高对比剩余百分比",
    "Ultra-compact single-row list with micro window labels and 2px pace underlines": "超紧凑单行列表，自带微周期标与 2px 步调底线",
    "Tabs": "单账号卡",
    "CodexBar-style top tabs with one spacious account card at a time": "类似 CodexBar 的顶部账号 Tab，一次只展开一张更舒展的单账号卡",
    "Provider icons": "服务商图标",
    "Uses each provider's Magpie logo when available; Letter shows the first letter, Dot a colored dot, Off hides icons": "优先使用 Magpie 中各服务商的官方图标；「字母」显示首字母，「圆点」显示彩色圆点，「关闭」不显示图标",
    "Logo": "图标",
    "Letter": "字母",
    "Dot": "圆点",
    "Bar colors": "进度条配色",
    "Bar color mode": "进度条配色",
    "Healthy bars and rings use one calm teal, or each provider's brand color; warning and exhausted states always stand out": "正常状态下的进度条与圆环统一用青色，或按服务商使用品牌色；警戒与耗尽状态始终突出显示",
    "Unified teal": "统一青色",
    "Provider brand color": "服务商品牌色",
    "Background opacity": "背景不透明度",
    "Adjusts how deep the frosted background tint is while keeping system blur": "调节磨砂背景的深浅，系统级模糊保持开启",
    "Warn threshold": "用量警戒阈值",
    "Turns bars and numbers amber at this usage level, and red when exhausted": "用量达到该比例时进度条与数字变为琥珀色，耗尽时变为红色",
    "Percent shown": "百分比显示",
    "Whether numbers and bars show remaining or used quota; Use Magpie setting follows Magpie's \"quota left\" switch": "选择数字与进度条显示剩余额度还是已用额度；「跟随 Magpie 设置」沿用 Magpie 的「剩余优先」开关",
    "Percent display mode": "百分比显示",
    "Use Magpie setting": "跟随 Magpie 设置",
    "Remaining": "剩余",
    "Used": "已用",
    "Show header": "显示顶部标题栏",
    "Shows the Perch title and refresh clock above the accounts": "在账号上方显示「栖木」标题与刷新时间",
    "Show reset countdown": "显示重置倒计时",
    "The \"↻ 2h15m\" column in Glass cards; turning it off widens the bar": "玻璃卡片每行右侧的「↻ 2h15m」；关闭后进度条会变宽",
    "Show plan badge": "显示套餐徽章",
    "Shows the plan pill next to account names in Glass cards (e.g. Plus, Pro)": "在玻璃卡片的账号名旁显示套餐标签（如 Plus、Pro）",
    "Pace marks & burn hints": "步调刻度与消耗提示",
    "Keeps bar and number colors tied to remaining quota, and shows an even-pace tick, deficit gap, and time-to-empty when burning fast": "进度条与数字主色只反映剩余额度；另用匀速刻度、超支缺口与预计耗尽时间提示消耗快慢",
    "Burn-down curve in Rings": "圆环卡片消耗曲线",
    "Draws the actual-vs-even-pace curve at the bottom of compact Rings cards (always visible in expanded details)": "在紧凑圆环卡片底部直接显示实际消耗与匀速参考曲线（展开详情时始终可见）",

    "Window behavior": "窗口行为",
    "Changes take effect immediately": "修改后悬浮窗即时响应",
    "Always on top": "悬浮窗置顶显示",
    "Stays above other windows; when off, clicks can cover it": "始终浮在其他窗口之上；关闭后普通点击可能把它盖住",
    "Start hidden in tray": "启动时隐藏到托盘",
    "Starts the next session hidden; reveal via tray \"Show window\"": "下次启动插件时不弹出悬浮窗，点托盘图标「显示悬浮窗」即可唤出",
    "Initial position": "初始位置",
    "Picking a corner moves the HUD there on the primary screen right away; it stays draggable": "选择角落会立即把悬浮窗移到主屏对应位置；之后仍可自由拖动",
    "Edge notch": "边缘吸附 Notch",
    "Drag the HUD to a screen edge (or right-click the tray icon) to dock it as a thin edge notch with quota rings. Hover a ring to expand its card; click a ring to refresh that provider; Alt+drag the pill or drag the grip dot to move the notch along edges.": "把悬浮窗拖到屏幕边缘（或右键托盘图标）即可吸附为带额度圆环的贴边 Notch。悬停圆环展开卡片，点击圆环刷新对应服务商；按住 Alt 拖动胶囊或拖动远端圆点把手可沿屏幕边缘移动。",
    "Recentre on screen": "重新居中",
    "Show when docked": "吸附后显示方式",
    "Show on hover collapses into a small pill that expands when the pointer approaches": "「悬停显示」会先收成贴边小胶囊，指针靠近时展开",
    "Notch visibility": "Notch 显示方式",
    "Always show": "始终显示",
    "Show on hover": "悬停显示",
    "Docked edge": "吸附边缘",
    "Screen edge the notch attaches to; dragging in notch mode remembers a separate position per edge and monitor": "Notch 所贴的屏幕边缘；在 Notch 模式下拖动会为每条边和每台显示器分别记住位置",
    "Notch edge": "吸附边缘",
    "Right": "右",
    "Left": "左",
    "Top": "上",
    "Bottom": "下",
    "Notch size": "Notch 尺寸",
    "Scales the notch, rings, icons, buttons, and hover cards together in 5% steps": "按 5% 步进统一缩放 Notch 胶囊、圆环、图标、按钮与展开卡片",
    "Border thickness": "边框厚度",
    "Stroke width around the notch pill and expanded card; 0 hides the border": "Notch 胶囊与展开卡片的边框线宽；0 为不显示边框",
    "Border opacity": "边框不透明度",
    "How strong the border renders; the resting pill is drawn slightly brighter than expanded cards": "边框线的明显程度；收起胶囊的边框会略亮于展开卡片",
    "Border color": "边框颜色",
    "Colour used for the notch border and edge highlights": "用于 Notch 边框与边缘高光的颜色",
    "Color transition": "颜色过渡",
    "Hard step switches after watch/critical thresholds; Ramp blends smoothly as usage approaches them": "硬切换在越过警戒/严重阈值时变色；渐变会随着用量逼近阈值平滑过渡",
    "Hard step": "硬切换",
    "Ramp": "渐变",
    "Watch threshold": "警戒阈值",
    "Usage level where the notch shifts to warning color; Auto follows the warn threshold above": "Notch 开始转为警戒色的用量水位；自动则跟随上方的警戒阈值",
    "Critical threshold": "严重阈值",
    "Usage level where the notch turns critical; must sit above the watch threshold": "Notch 转为严重告警色的用量水位，需高于警戒阈值",
    "Auto": "自动",
    "Weekly ring": "周额度环",
    "Shows the weekly quota as a second ring inside or outside the session rings": "在周期圆环的内侧或外侧以副环显示周额度",
    "Inside": "内侧",
    "Outside": "外侧",
    "Dashed weekly ring": "周额度环虚线",
    "Draws the weekly ring with a dashed stroke so it reads apart from session rings": "用虚线绘制周额度环，便于与周期环区分",
    "Adaptive pill": "自适应胶囊",
    "Collapses the resting notch into a compact pill when space gets tight; off keeps the full pill": "空间紧凑时把收起态折叠为小胶囊；关闭后始终保留完整胶囊",
    "Border anti-aliasing": "边框抗锯齿",
    "Quality of edge strokes and curves; SSAA is the balanced default, Ultra is sharpest but costs more": "边缘描边与曲线的抗锯齿质量；SSAA 为平衡默认，Ultra 最锐利但开销更高",
    "Subpixel": "次像素",
    "Vector": "矢量",
    "SSAA": "SSAA",
    "SSAA 8x": "SSAA 8x",
    "Ultra": "极致",
    "Reset notifications": "重置通知",
    "Shows a reset card when a provider's quota window resets": "当服务商额度周期重置时弹出重置提示卡",
    "Reset sound": "重置提示音",
    "Plays a short chime with the reset notification": "重置提醒出现时播放提示音",
    "Display position": "显示位置",
    "Choose where Perch appears: draggable floating cards, a thin strip docked to a screen edge, or a ring strip in the Windows taskbar": "选择栖木出现的位置：可拖动的悬浮卡片、贴屏幕边缘的细条，或 Windows 任务栏中的圆环条",
    "Free HUD": "自由 HUD",
    "Draggable floating cards on the desktop": "可拖动的桌面悬浮卡片",
    "Thin docked strip with quota rings and hover cards": "贴边的细长额度圆环条与悬停卡片",
    "Taskbar": "任务栏",
    "Native strip placed in a free gap on the Windows taskbar": "停靠在 Windows 任务栏空档中的原生圆环条",
    "HUD styles apply only when Display position is Free HUD; switch it above to use them.": "悬浮窗样式只在「显示位置」为自由 HUD 时生效；在上方切换后即可使用。",
    "Dock as edge notch": "收起为贴边 Notch",
    "Back to free HUD": "恢复自由 HUD",
    "Taskbar strip side": "任务栏条位置",
    "Which free gap on the taskbar holds the ring strip. While the taskbar strip is active, the free HUD and edge notch hide; hover a ring for details, click to refresh.": "圆环条放在任务栏按钮的左侧还是右侧空档。启用任务栏条时，自由 HUD 与贴边 Notch 会隐藏；悬停圆环看详情，点击刷新。",
    "Taskbar mode": "任务栏模式",
    "Docks a native strip of quota rings to the Windows taskbar, placed in a free gap on the chosen side of the taskbar buttons; hides the HUD and notch while active. Hover a ring for details, click to refresh.": "把原生额度圆环条挂到 Windows 任务栏上，自动在任务栏按钮左侧或右侧的空档中停靠；启用期间隐藏悬浮窗与贴边 Notch。悬停圆环看详情，点击刷新。",
    "Notch screen": "Notch 屏幕",
    "The monitor used by the docked notch is chosen from the right-click menu on the notch or tray icon (Screen), so it always lists the displays that are currently connected": "Notch 使用的显示器在悬浮窗或托盘图标的右键菜单「屏幕」中选择，因此始终列出当前已连接的显示器",
    "Notch rings": "Notch 圆环账号",
    "Which accounts appear as rings in edge notch mode; check all to show every account": "选择贴边 Notch 模式下以圆环显示的账号；全部勾选即显示所有账号",
    "Initial HUD position": "悬浮窗初始位置",
    "Remember position": "记住位置",
    "Top right": "右上",
    "Top left": "左上",
    "Bottom right": "右下",
    "Bottom left": "左下",

    "Refresh & connection": "刷新与连接",
    "Background refresh interval": "后台刷新间隔",
    "How often Perch checks Magpie's cached data (30–60 s recommended); Use Magpie setting follows Magpie's tray refresh interval. Only \"Refresh now\" queries providers live": "多久检查一次 Magpie 的缓存数据（建议 30–60 秒）；「跟随 Magpie 设置」采用 Magpie 的托盘刷新间隔。只有「立即刷新」会向服务商实时查询",
    "30–60 s recommended; only \"Refresh now\" hits the live endpoint": "建议 30–60 秒；右键「立即刷新」才触发实时接口",
    "Poll interval": "刷新间隔",
    "Magpie port": "Magpie 端口",
    "Leave blank or 0 to read Magpie's own port setting automatically (default 3425)": "留空或填 0 自动读取 Magpie 自己的端口设置（默认 3425）",
    "Auto (3425)": "自动 (3425)",
    "Quota alert notifications": "额度提醒通知",
    "Shows one system notification when a visible account first reaches the warn threshold or runs out. Use Magpie setting leaves alerts to Magpie and adds no notifications": "已显示的账号首次达到警戒阈值或耗尽时弹出一次系统通知，不重复提醒；「跟随 Magpie 设置」则由 Magpie 自己提醒，悬浮窗不再弹通知",
    "Shows a Windows notification when a visible account first crosses the warn threshold or is exhausted, without repeats": "已显示的账号首次达到警戒阈值或耗尽时弹出一次 Windows 系统通知，不重复提醒",
    "Quota alerts": "额度提醒通知",
    "Off": "关闭",
    "At threshold": "达到警戒阈值",
    "On exhaustion": "耗尽时",
    "When exhausted": "耗尽时",

    "Account visibility & order": "账号显隐与排序",
    "Account list follows Magpie": "账号显隐与排序跟随 Magpie",
    "Uses the hidden accounts and card order from Magpie's tray panel; changing visibility or order from the HUD or tray turns this off": "沿用 Magpie 托盘面板中的隐藏账号与卡片顺序；在 HUD 或托盘里手动显示、隐藏或排序会自动关闭此项",
    "Check accounts to show; use ↑ ↓ to reorder (unranked accounts follow)": "勾选需要在悬浮窗展示的账号；用 ↑ ↓ 调整显示顺序（未排序账号排在后面）",
    "Check accounts to show; use ↑ ↓ to reorder (unranked accounts follow). Right-click an account card, the HUD, or the tray icon for quick show/hide/reorder actions": "勾选需要在悬浮窗展示的账号；用 ↑ ↓ 调整显示顺序（未排序账号排在后面）。右键账号卡片、悬浮窗空白处或托盘图标可快速显示、隐藏与排序",
    "Show all": "全部显示",
    "Hide all": "全部隐藏",
    "Waiting for the HUD to sync accounts…": "正在等待悬浮窗同步账号清单…",
    "Drag the HUD to remember its position; the tray tooltip shows the tightest quota window.": "拖动悬浮窗自动记住位置；托盘悬停显示最紧张的额度窗口。",
    "Reset to defaults": "恢复默认设置",
    "Click again to confirm reset": "再次点击确认恢复",

    "Preview mode (Magpie not connected)": "预览模式（未连接 Magpie）",
    "Saving…": "正在保存…",
    "Saved and synced": "已保存并同步",
    "Save failed, retrying later": "保存失败，稍后重试",
    "Offline preview mode": "离线预览模式",
    "Ready": "已就绪",
    "Failed to read settings": "读取设置失败",
    "Balance": "余额",
    "Plan": "套餐",
    "Subscription": "订阅",
    "No accounts synced yet. Make sure Magpie and the HUD are running, then reopen this page to see every account toggle.": "暂未同步到账号列表。请确保 Magpie 与悬浮窗正在运行，重新打开本页即可看到全部账号开关。",
    "Move up ": "上移 ",
    "Move down ": "下移 ",

    "General": "常规",
    "Core behavior: where Perch lives, how numbers read, and when it warns you": "核心行为：栖木显示在哪里、数字如何阅读，以及何时提醒你",
    "Accounts": "账户",
    "Advanced": "高级",
    "Display extras, edge-notch tuning, and refresh/connection options; defaults suit most users": "显示元素、贴边 Notch 细节与刷新/连接选项；默认值适合大多数人",
    "Display elements": "显示元素",
    "Refresh & connection": "刷新与连接",
    "Search settings…": "搜索设置…",
    "Search settings": "搜索设置",
    "No matching settings": "没有匹配的设置项",
    "Default": "默认",
    "Reset this setting": "恢复此项默认值",
    "On": "开启",
    "Glass uses acrylic cards, Rings uses horizontal ring cards, Numbers is an ultra-compact list, and Tabs shows one account card at a time": "玻璃卡片为毛玻璃卡片，紧凑圆环为横向圆环卡片，极简微仪表为超紧凑列表，单账号卡一次只显示一个账号",
    "Right-click the HUD or tray to switch style anytime": "右键悬浮窗或系统托盘也可随时切换样式",
    "Click again to confirm hiding all": "再次点击确认全部隐藏",
    "Port must be between 0 and 65535": "端口必须是 0–65535 之间的整数",
    "Reset: appearance, layout, notifications, account visibility, and advanced options. Cached provider logos are kept.": "恢复范围：外观、布局、通知、账号显隐与高级选项；已缓存的品牌图标会保留。",
  };

  function normalize(value) {
    const lower = String(value || "").toLowerCase();
    return lower === "zh" || lower === "zh-cn" || lower === "zh-hans" || lower === "zh-tw" || lower === "zh-hant" ? "zh" : "en";
  }

  function languageTag(value) {
    const lower = String(value || "").toLowerCase();
    if (lower === "zh-tw" || lower === "zh-hant") return "zh-TW";
    return lang === "zh" ? "zh-CN" : "en";
  }

  let lang = "en";
  const listeners = [];

  function applyTheme(theme) {
    lang = normalize(theme && theme.lang);
    if (typeof document !== "undefined" && document.documentElement) {
      document.documentElement.lang = languageTag(theme && theme.lang);
      document.title = lang === "zh" ? "栖木 · 额度悬浮窗" : "Magpie Perch · Quota HUD";
    }
    listeners.forEach(function (listener) { listener(lang); });
  }

  globalThis.PerchI18n = {
    get lang() { return lang; },
    t: function (text) { return lang === "zh" ? ZH[text] || text : text; },
    onChange: function (listener) {
      if (typeof listener === "function") listeners.push(listener);
    },
  };

  const host = globalThis.magpie;
  applyTheme(host && host.theme);
  if (host) {
    if (host.ready && typeof host.ready.then === "function") host.ready.then(applyTheme).catch(function () {});
    if (typeof host.onTheme === "function") host.onTheme(applyTheme);
  }
})();
