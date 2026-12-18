# Magpie Perch（栖木）

Windows 原生桌面额度悬浮窗插件，面向 [Magpie](https://usemagpie.ai) 本地 AI 网关，为每个订阅、套餐（Coding Plan）与余额 Key 提供常驻桌面的毛玻璃与极简数值悬浮窗。

## 效果预览

| 玻璃样式（Glass） | 极简数值（Numbers） | Magpie 未运行（Offline） |
| :---: | :---: | :---: |
| ![玻璃样式](docs/screenshots/glass.png) | ![极简数值](docs/screenshots/numbers.png) | ![Magpie 未运行](docs/screenshots/offline.png) |

## 功能特性

- **双样式与可调透明度**：玻璃（Windows 11 系统级 Acrylic 毛玻璃 + 进度条 + 重置倒计时）与极简数值（超紧凑百分比列表）；背景不透明度滑杆即时生效且保持系统实时模糊不降级。
- **不抢焦点、置顶、位置记忆与多屏安全**：`DisableFocus`（`WS_EX_NOACTIVATE`）+ `WS_EX_TOPMOST` + `WS_EX_TOOLWINDOW`（不进任务栏），点击与拖动不打断前台输入；拖动位置自动持久化，多显示器拔插或 DPI 变更时自动夹回可见区域。
- **严格区分缓存轮询与手动实时刷新**：后台定时轮询**仅请求** `GET /v1/magpie/quotas?kept=1`，不触发厂商查询；仅右键/托盘手动点击「立即刷新」时才调用 `GET /v1/magpie/quotas`（带并发锁）。
- **诚实展示边界语义**：`text` / `balance` / `unlimited` 窗口不伪造进度条；明确区分「无法读取（未知）」与「已用完（0%）」；`asOf` / `readError` 标注旧数据时间；`credits: true` 区分付费/赠额状态；支持可调警戒阈值配色（默认 ≥80% 琥珀色，100% 红色）。
- **原生右键菜单 & 系统托盘**：右键支持立即刷新、切换样式、透明度预设、锁定位置、隐藏、退出；托盘悬停动态显示当前最紧张的额度窗口。
- **离线自动重连 & 跟随系统主题**：Magpie 未运行时显示明确离线提示并温和退避重连，恢复后自动刷新；全量配色跟随 Windows 深色/浅色模式。

## 架构

双层职责分离：

1. **插件壳 + 沙箱设置页（Bun / TypeScript + 纯 HTML/CSS/JS）**：
   - 入口 [index.ts](index.ts) 在 Magpie Bun plugin host 中运行，负责把预编译单 exe 拷贝到用户状态目录（避免锁定插件包目录影响更新/卸载）、按退避策略守护 helper、同步 `plugins.json` 选项到 `config.json` 实现热更新，以及在插件停用/卸载时确保 helper 优雅退出无残留。
   - 设置页 [page/index.html](page/index.html)（「栖木 · 额度悬浮窗」）严格运行在 Magpie 沙箱 iframe 中，仅通过 `magpie.options.get()/set()` 读写配置（内置 1.1s 限流合并队列），使用 `--magpie-*` 主题变量。
2. **Windows 原生 Helper（Go + `egoist/mygo`）**：
   - 源码位于 [helper/](helper/)，构建产物为单个无外部依赖 `.exe`（[bin/magpie-perch-win32-x64.exe](bin/magpie-perch-win32-x64.exe)，约 `12.4 MB`），直接随 npm 包分发（不依赖 `postinstall` 脚本）。
   - helper 独立轮询 Magpie 本地网关（端口优先取配置覆写，否则只读 `~/.config/magpie/settings.json` 的 `port`，默认 `3425`），并通过 Windows 命名互斥锁保证按状态目录单实例、监听 `stdin EOF` 杜绝孤儿进程。

## 技术选型结论：`MyGo` vs `nsh`

**结论：采用 `MyGo`（`github.com/egoist/mygo v1.0.0-beta.14`，纯原生 UI，无 WebView）。**

### 对比依据

| 维度 | `MyGo`（选定） | `nsh`（`longbridge/nsh`） |
| :--- | :--- | :--- |
| **构建与单 exe 分发** | `CGO_ENABLED=0` 纯 Go 通过 `syscall` 调用 Direct3D 11 + DirectComposition，配合 `-tags "mygo_nowebview,mygo_noinspector"` 直接产出单个 `.exe`（**12.4 MB**），零外部 DLL、零 WebView2 依赖、无需 MSVC，天然适配随 npm 包预编译分发 | Windows 打包产物为目录形态（`<name>.exe` + `.zip` JS bundle），依赖 MSVC 构建，打包塞进 npm 包不如单 exe 干净 |
| **无边框 / 透明 / 圆角** | 原生支持 `Frameless` + `Transparent` + `CornerRadius`（Win11 映射 `DWMWCP_ROUND`，8px 系统圆角） | 支持 `AppOptions::transparent`（Rust 创建期选项），配置链路更重 |
| **置顶 & 不进任务栏** | 原生支持 `Panel: true` + `AlwaysOnTop: true` + `SkipTaskbar: true`（`WS_EX_TOPMOST` + `WS_EX_TOOLWINDOW`） | 支持 `level: "floating"` + `skip_taskbar` |
| **不抢焦点（HUD 核心）** | 原生支持 `DisableFocus: true`（`WS_EX_NOACTIVATE`），显示、点击、拖动全程不抢前景焦点；并提供 `NativeHandle()`（`HWND`）出口 | 顶层窗口无现成 `DisableFocus` 开关，需自改 Win32 扩展样式 |
| **毛玻璃材质** | `Vibrancy: mygo.VibrancyHUD` 直接映射 Win11 系统 Acrylic（`DWMWA_SYSTEMBACKDROP_TYPE = DWMSBT_TRANSIENTWINDOW`），配合轻量 `WM_NCACTIVATE` 子类化保持非激活态 DWM 激活框 | 支持单 View `CreateHostBackdropBrush`，但开启后强制整帧重绘 |
| **托盘 & 右键菜单** | 原生支持 `mygo.NewTray`（Explorer 重启自动恢复、动态 ToolTip）与 Win11 原生深色圆角菜单 | 支持 `Tray.set` 与 `TrackPopupMenuEx` |
| **同类参考** | `jae-jae/magpie-pulse` 即基于 MyGo，模式可对照 | 无已知 Magpie HUD 实践 |

### Windows 11 实测关键细节

1. **避免对 Acrylic 窗口设窗口级 `Opacity < 1.0`**：调用 `SetOpacity(< 1.0)` 会附加 `WS_EX_LAYERED`，导致 Windows 11 DWM 把 Acrylic 降级为普通半透明。本插件保持窗口 `Opacity = 1.0`，改由背景着色层（tint/veil）Alpha 响应透明度滑杆。
2. **圆角对齐**：内层容器圆角对齐 Windows 11 的 `8px` 系统圆角，消除四角双线。
3. **非激活态 Acrylic 保活**：`DisableFocus: true` 窗口从未激活，helper 通过 `comctl32` `SetWindowSubclass` 在 `WM_NCACTIVATE` 保持 DWM 激活框而不抢键盘焦点。

## 安装方法

### 本地文件夹安装（推荐开发/试用）

```powershell
magpie plugin add ./magpie-perch
```

启用后：
- Magpie 侧边栏 Plugins 分组会出现设置页 **「栖木 · 额度悬浮窗」**；
- Windows 桌面会自动弹出悬浮窗并在托盘区显示图标。

### 使用独立 `HOME` 沙盒测试（不触碰真实 Magpie 配置）

```powershell
$sandbox = "D:\tmp\magpie-sandbox"
New-Item -ItemType Directory -Force "$sandbox\.config" | Out-Null
$env:HOME = $sandbox
$env:USERPROFILE = $sandbox
$env:XDG_CONFIG_HOME = "$sandbox\.config"
$env:LOCALAPPDATA = "$sandbox\AppData\Local"

magpie plugin add D:\Project\magpie-perch
magpie plugin list
```

## 构建与测试

环境要求：`Go >= 1.27`（纯 Go，无需 CGO / MSVC）、`Bun >= 1.2`。

```powershell
# 1. 构建 Windows 原生单 exe helper（默认 windows/amd64，可选 --arch arm64）
bun run build:helper

# 2. 运行全部单元测试（Bun 插件契约测试 + Go helper 核心逻辑测试）
bun run test

# 3. 离线使用脱敏真实样本直接调试悬浮窗 UI
.\bin\magpie-perch-win32-x64.exe --fixture .\fixtures\quotas.sample.json --style glass

# 4. 预览 npm 打包文件清单
npm pack --dry-run
```

## 目录结构

```text
magpie-perch/
├── index.ts                          # Magpie 插件入口（仅默认导出插件对象）
├── src/
│   ├── paths.ts                      # 路径解析与沙盒 HOME 隔离
│   ├── config-sync.ts                # plugins.json 启停检测与选项/账号索引同步
│   └── supervisor.ts                 # exe 哈希拷贝防锁、退避守护与生命周期管理
├── page/                             # 沙箱设置页（纯 HTML/CSS/JS + bridge.js）
├── helper/                           # Windows 原生 Go + MyGo helper 源码与单测
├── bin/magpie-perch-win32-x64.exe    # 预编译 Windows 单 exe（随包分发）
├── scripts/build-helper.mjs          # Helper 构建脚本
├── fixtures/quotas.sample.json       # 脱敏真实 /v1/magpie/quotas?kept=1 样本
├── test/plugin.test.ts               # Bun 插件契约与守护测试
└── docs/screenshots/                 # 玻璃 / 极简数值 / 未运行三态截图
```

## 已知限制

- **平台范围**：第一版仅预编译与运行 Windows（`win32/x64`）原生悬浮窗；代码已按 `win32_windows.go` / `win32_other.go` 分层，不阻塞后续扩展 macOS / Linux。
- **Windows 10 与远程桌面（RDP）**：Windows 10 不支持 Win11 `DWMWA_SYSTEMBACKDROP_TYPE`，且 Windows 11 在 RDP 远程会话或关闭系统透明效果时会按系统策略禁用 Acrylic；上述环境下悬浮窗会优雅回退为半透明/半哑光圆角深浅色卡片。
- **设置页账号清单同步时机**：因 Magpie 沙箱设置页无法直连网关，首次启用插件时由 helper 拉取后将脱敏账号清单同步回插件选项；如设置页打开时列表为空，等待 1–2 秒重新打开设置页即可展示全部账号显隐开关。
- **写限流节流**：受 Magpie `magpie.options.set()` 每秒 1 次的限制，拖动透明度或阈值滑杆时设置页会自动以 `1.1s` 节流合并保存。
