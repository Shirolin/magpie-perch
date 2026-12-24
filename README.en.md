<div align="center">
  <img src="docs/icon.svg" width="88" height="88" alt="Magpie Perch icon" />

  <h1>Magpie Perch</h1>

  <p><b>A native floating quota HUD plugin for <a href="https://usemagpie.ai">Magpie</a></b></p>
  <p>Keeps every subscription, coding plan and balance key on your desktop — never steals focus, zero WebView. Runs on Windows, macOS and Linux (X11 / XWayland).</p>

  <p>
    <a href="README.md">简体中文</a> | <b>English</b>
  </p>

  <p>
    <a href="https://www.npmjs.com/package/magpie-perch"><img src="https://img.shields.io/npm/v/magpie-perch?style=flat-square&label=version&color=blue" alt="npm version" /></a>
    <a href="https://www.npmjs.com/package/magpie-perch"><img src="https://img.shields.io/npm/dm/magpie-perch?style=flat-square&label=downloads%2Fmonth" alt="npm downloads" /></a>
    <img src="https://img.shields.io/badge/Magpie-plugin-8b5cf6?style=flat-square" alt="Magpie plugin" />
    <img src="https://img.shields.io/badge/Platform-Windows%20%7C%20macOS%20%7C%20Linux-0078d7?style=flat-square" alt="Platform" />
    <img src="https://img.shields.io/badge/Go-1.27-00add8?style=flat-square&logo=go&logoColor=white" alt="Go" />
    <img src="https://img.shields.io/badge/UI-MyGo%20(no%20WebView)-34e094?style=flat-square" alt="MyGo" />
    <img src="https://img.shields.io/badge/License-MIT-yellow?style=flat-square" alt="License" />
  </p>
</div>

---

## Preview

| Glass | Numbers | Magpie offline |
| :---: | :---: | :---: |
| ![Glass](docs/screenshots/glass.png) | ![Numbers](docs/screenshots/numbers.png) | ![Offline](docs/screenshots/offline.png) |

> Screenshots use the sanitized fixture `fixtures/quotas.sample.json`; the palette follows the Windows light/dark theme automatically.

## The 10-second pitch

- **Always visible, never steals focus**: `WS_EX_NOACTIVATE` window — clicking, dragging and the context menu never interrupt typing; hidden from the taskbar; position is remembered and clamped back on screen when monitors change.
- **Several styles, live opacity**: Windows 11 Acrylic cards with progress bars and reset countdowns (Glass), compact rings, an ultra-compact percentage list (Numbers), or CodexBar-style top tabs with one spacious account card. The opacity slider only tunes the background veil, keeping real-time system blur intact.
- **Cache-only polling**: background polling requests **only** `GET /v1/magpie/quotas?kept=1`; only a manual **Refresh now** calls Magpie's refresh endpoint `POST /v1/magpie/quotas/refresh` (plus per-card refreshes for providers Magpie reads only when asked, such as agy-cli / agy-tui) and then reads the fresh snapshot.
- **Honest states**: errors show “unknown” instead of faking 0%; stale data gets a “stale” pill; `$0.00` is neutral-colored; `text` / `balance` / `unlimited` / `credits` windows are rendered as they are.

## Features

| Capability | What it does |
| --- | --- |
| Several styles | **Glass**: Acrylic cards, per-window progress bars, reset countdowns. **Rings**: compact horizontal ring cards. **Numbers**: one compact row per account. **Tabs**: top account tabs with one spacious card at a time. |
| Edge notch | Drag the HUD to a screen edge (or use the tray menu) to collapse it into a thin edge pill with one quota ring per account; hover a ring for its detail card. `Alt`+drag the pill or drag the grip dot to move it between edges, remembering a position per edge and monitor. |
| Live opacity | Window-level `Opacity` stays at `1.0`; the background veil responds to 30%–100%, so Win11 never downgrades Acrylic to plain translucency. |
| System tray | Hover tooltip shows the tightest quota window (e.g. `栖木 · ChatGPT 5h 剩 12% (↻ 2h15m)`); menu toggles visibility, manual refresh, style, HUD corner placement, an account visibility & order submenu, restart, and quit. |
| Native context menu | Refresh now, switch style, opacity presets (100% / 85% / 65% / 45%), account visibility & order (right-click a card to hide that account or move it up/down), lock position, hide to tray, restart, quit. |
| Reset calendar | Opened from the tray or context menu: a month grid showing only current cycles and their next reset — covered days, reset days, pace colors, and simple forecasts from the existing pace logic (projected run-out day / projected remaining at reset). No history is stored. |
| Settings page | Sandboxed “Magpie Perch” page with four groups (General / Appearance / Accounts / Advanced), a top search box with English/Chinese synonyms, per-setting defaults and one-click reset, danger actions sunk to the bottom with confirmation, and automatic live saves; UI copy follows Magpie’s interface language (EN/ZH). |
| Provider icons | Reuses each provider’s official Magpie logo (read from `providers:list` and cached) so every account card/row pairs an icon with text; icon mode: Logo (default) / Letter badge / colored Dot / Off, falling back to a letter badge when a logo is missing or unusable. |
| Personal display | Switch between remaining/used percentages and progress-bar fill; hide the header, reset countdowns or plan badges for a cleaner look. |
| Window & alerts | Always-on-top can be turned off; the docked notch remembers its dragged position and the tray menu can recentre it; get a Windows notification when a visible account first crosses the warn threshold or is exhausted (no repeats). |
| Account ordering | Reorder accounts with ↑ ↓ in the settings page; applies live together with visibility toggles. The HUD and tray context menus also offer quick hide/show/reorder actions. |
| Offline & reconnect | Shows a dedicated “Magpie is not running” card and retries with gentle backoff; recovers automatically when Magpie returns. |
| Multi-monitor safe | Saved position is clamped back into the current work area after display, resolution or DPI changes. |
| Follows Magpie preferences | Reads Magpie `settings.json`: percent mode follows “show remaining” (`quotaLeft`, overridable); poll interval can follow the tray usage refresh interval (`trayUsageEvery`); quota alerts can be delegated to Magpie’s own `usageAlert` notifications (the HUD stays silent); account visibility/order can follow the tray panel hidden list and Usage page order (`panelUsageHidden` / `usageOrder`). HUD language, theme (`system / light / dark`) and accent (border + status dot) follow Magpie too. Light-mode contrast is tuned separately. |
| Clean lifecycle | On plugin disable/uninstall or Magpie exit, the helper sees `stdin EOF` and exits gracefully within tens of milliseconds; a per-state-dir named mutex prevents duplicates. |

## Installation

### From npm (recommended)

```powershell
magpie plugin add magpie-perch
```

Package page: [npmjs.com/package/magpie-perch](https://www.npmjs.com/package/magpie-perch). Magpie's plugin market (Plugins → Discover) also finds it by name or keywords.

### From GitHub

```powershell
magpie plugin add github:Shirolin/magpie-perch
```

It also appears under **Plugins → Discover → Unofficial, on GitHub** (the repository carries the `magpie-plugin` topic).

### From a local folder (development / trial)

```powershell
git clone https://github.com/Shirolin/magpie-perch.git
magpie plugin add ./magpie-perch
```

### Isolated `HOME` sandbox (does not touch your real Magpie config)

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

### First run

1. Once enabled, the sidebar **Plugins** group shows the page **Magpie Perch · Quota HUD**.
2. The floating window appears on the desktop and the tray icon shows up; drag it anywhere — the position is saved automatically.
3. Open the settings page to adjust style, opacity, poll interval and account visibility; changes apply live without restarting.

Update the plugin with `magpie plugin update`.

## Using the window

| Action | Result |
| --- | --- |
| Drag with left button | Moves the window and remembers its position (disabled while locked); dropping it at a work-area edge docks it as a notch |
| Hover a notch ring | Expands that account's detail card; clicking a ring refreshes only that provider |
| `Alt`+drag / drag the grip dot | Moves the notch along any of the four edges and remembers the edge and position |
| Right-click the window or a card | Opens the native context menu; on a card it can also hide that account or move it up/down |
| Hover the tray icon | Tooltip shows the tightest quota window |

**Context menu**

| Item | Description |
| --- | --- |
| Refresh now | Calls Magpie's per-card refresh endpoint `POST /v1/magpie/quotas/refresh?provider=...` concurrently for every distinct provider (including read-when-asked cards such as agy-tui), then reads the fresh snapshot (guarded by a lock; shows “refreshing…” and disables while running) |
| Switch style | Temporarily overrides Glass ↔ Numbers, stored separately from the settings page option |
| Edge notch ▸ | Dock as edge notch / back to free HUD, visibility (always / hover / hide), docked edge, and recentre |
| Opacity ▸ | `100%`, `85%` (recommended), `65%`, `45%` |
| Account visibility & order ▸ | “Follow Magpie tray panel” toggle, per-account visibility checkboxes, show all accounts, reset account order |
| Lock position | Prevents accidental dragging |
| Hide to tray | Hides the window; restore via the tray menu |
| Restart | Gracefully ends the current helper and lets the plugin launch it again; a standalone helper relaunches itself |
| Quit | Ends this helper process (it restarts next time the plugin is enabled) |

**Tray menu**: show/hide window, refresh now, switch style (Glass / Rings / Numbers / Tabs), an account visibility & order submenu, restart, quit.

> Manually hiding/showing/reordering from the HUD or tray while “Follow Magpie” is on first snapshots the currently displayed layout, turns follow off, and then applies the change — no accounts unexpectedly appear or vanish. Turning “Follow Magpie tray panel” off also takes a snapshot first.

## Settings page

The page is split into **General / Appearance / Accounts / Advanced**. A top search box matches English and Chinese synonyms; every setting shows its default and has a one-click reset. Changes save automatically and apply live.

| Group / option | Range / default | Description |
| --- | --- | --- |
| **General** | | |
| Display surface | Free HUD (default) / Edge notch / Taskbar | Where Perch lives |
| Taskbar side | Left (default) / Right | Only shown when the Taskbar surface is active |
| Always on top | On (default) / Off | Keeps the HUD above other windows |
| Percent mode | Follow Magpie (default) / Remaining / Used | “Follow Magpie” tracks Magpie’s `quotaLeft` switch live |
| Warn threshold | 50%–95% (step 5%), default 80% | Turns amber at the threshold, red at 100% |
| Quota alerts | Follow Magpie (default) / Off / At threshold / On exhaustion | Follow Magpie delegates entirely to Magpie’s own `usageAlert` notifications |
| **Appearance** | | |
| Theme | Follow Magpie (default) / Light / Dark | Follows Magpie’s theme setting; Light or Dark sets the widget theme independently of Magpie |
| Style | Glass (default) / Rings / Numbers / Tabs | Radio cards with live miniature previews |
| Provider icons | Logo (default) / Letter / Dot / Off | Reuses each provider’s official Magpie logo (cached for the HUD) |
| Bar colors | Calm teal (default) / Provider brand | Unified healthy color or per-provider brand accents |
| Background opacity | 30%–100%, default 85% | Applies to the background veil in real time |
| **Accounts** | | |
| Follow Magpie tray panel | Off (default) / On | Uses `panelUsageHidden` and `usageOrder`; manual edits snapshot the layout then turn follow off |
| Account visibility & order | Checkbox + ↑ ↓ | Show all is one click; Hide all requires a second confirmation and sits at the bottom of the list |
| **Advanced (collapsed)** | | |
| Show header | On (default) / Off | Hides the title and refresh clock |
| Show reset countdown | On (default) / Off | Glass style only |
| Show plan badge | On (default) / Off | Glass style only |
| Pace marks & burn-rate hints | On (default) / Off | Even-pace tick, deficit gap tint and depletion ETA |
| Inline burn-down curve | On (default) / Off | Rings style only |
| Notch size | 50%–125%, default 100% | Scales the docked notch, rings, icons and cards together |
| Weekly ring | Outside (default) / Inside / Off | Secondary weekly-quota ring |
| Notch border thickness | 0–3 px, default 2.5 px | 0 hides the border |
| Notch border opacity | 0%–100%, default 15% | Disabled automatically when thickness is 0 |
| Notch rings | All checked by default | Which accounts appear as rings; all checked means every account |
| Cache poll interval | Follow Magpie (default) / 15 / 30 / 45 / 60 / 120 s | Only requests the `?kept=1` cached endpoint; Follow Magpie reads `trayUsageEvery` |
| Magpie gateway port | Blank / 0 = auto (default) | Reads `gateway.json`, then `settings.json`, then 3425; invalid input is reported inline |
| Reset to defaults | Two-step confirm | Isolated in the footer; resets appearance, layout, notifications, account visibility and advanced options while keeping cached provider logos |

> `magpie.options.set()` accepts one call per second; the settings page coalesces slider changes with a 1.1 s throttle.

## Data & privacy

- **Loopback only**: talks only to the local Magpie gateway on `127.0.0.1`; no outbound requests, no telemetry, no account uploads.
- **Never rewrites Magpie config**: `~/.config/magpie/settings.json` is only read for `lang` / `theme` / `accent` / `quotaLeft` / `port` / `trayUsageEvery` / `usageOrder` / `panelUsageHidden`, and `gateway.json` only for `addr`.
- **Cache vs live strictly separated**: background polling is 100% `GET /v1/magpie/quotas?kept=1`; only manual refresh calls `POST /v1/magpie/quotas/refresh?provider=...` per distinct provider and then reads the kept snapshot. Every request is recorded in `requests.jsonl` inside the state directory for audit.
- **No credentials**: never reads or stores emails, API keys or tokens; the `accounts-index.json` / `knownAccounts` synced to the settings page contains display summaries only.
- **Local state directory**: `%LOCALAPPDATA%\magpie-perch` by default (override with `MAGPIE_PERCH_STATE_DIR`):
  - `config.json` — declarative preferences written by the plugin shell (hot-reloaded by the helper); `providerLogos` caches icon data URLs from Magpie’s `providers:list` (≤256 KiB each and in total, max 32, svg/png/jpeg/gif/ico only)
  - `state.json` — window position, lock, hidden flag and quick menu overrides
  - `accounts-index.json` — sanitized account summaries for the settings page
  - `requests.jsonl` — polling / manual refresh request log
- **No install scripts**: `package.json` has no `postinstall`; the prebuilt exe ships in the package.

## Architecture

Two layers with separate responsibilities:

1. **Plugin shell + sandboxed settings page (Bun / TypeScript + plain HTML/CSS/JS)**
   - [index.ts](index.ts) runs in Magpie’s Bun plugin host: copies the prebuilt exe into the state directory by SHA-256 (so updates/uninstalls are never blocked by a file lock), supervises the helper with exponential backoff, hot-syncs `plugins.json` options to `config.json`, and guarantees a graceful helper exit on disable/uninstall/host exit.
   - [page/index.html](page/index.html) runs in Magpie’s sandboxed iframe (`sandbox="allow-scripts"` + strict CSP, no inline scripts, no `fetch`); it talks only through `_magpie/bridge.js` (`magpie.options.get()/set()` for settings and `magpie.read("providers:list")` for the icon cache) and styles itself with `--magpie-*` theme variables. Helper quick actions are reported as stdout JSON lines (`options-patch`); the plugin shell stays the single writer of `plugins.json` and syncs `config.json`.
2. **Native Windows helper (Go + [MyGo](https://github.com/egoist/mygo))**
   - Source in [helper/](helper/); the build is a single dependency-free exe ([bin/magpie-perch-win32-x64.exe](bin/magpie-perch-win32-x64.exe), ~14.4 MB, `CGO_ENABLED=0`, `-tags "mygo_nowebview,mygo_noinspector"`, `-ldflags="-s -w -H=windowsgui"`).
   - The helper polls Magpie’s local gateway itself, uses a per-state-dir Windows named mutex for single-instance safety and watches `stdin EOF` so it never lingers as an orphan.

## Why MyGo (vs nsh)

**Decision: MyGo (`github.com/egoist/mygo v1.0.0-beta.14`) — pure native UI, no WebView.**

| Dimension | MyGo (chosen) | nsh (`longbridge/nsh`) |
| --- | --- | --- |
| **Build & single-exe distribution** | `CGO_ENABLED=0` pure Go calling Direct3D 11 + DirectComposition via `syscall`; produces one 14.4 MB `.exe` with no DLLs, no WebView2 and no MSVC — ideal for shipping prebuilt inside an npm package | Directory-shaped output (`<name>.exe` + `.zip` JS bundle), needs MSVC; awkward inside an npm package |
| **Frameless / transparent / rounded** | Native `Frameless` + `Transparent` + `CornerRadius` (Win11 `DWMWCP_ROUND`, 8 px system radius) | `transparent` is a Rust creation-time option; heavier config chain |
| **Always on top & no taskbar** | Native `Panel` + `AlwaysOnTop` + `SkipTaskbar` (`WS_EX_TOPMOST` + `WS_EX_TOOLWINDOW`) | `level: "floating"` + `skip_taskbar` |
| **No focus steal (core HUD need)** | Native `DisableFocus` (`WS_EX_NOACTIVATE`) across show/click/drag, plus `NativeHandle()` (`HWND`) escape hatch | No built-in top-level `DisableFocus` switch; requires patching Win32 extended styles |
| **Acrylic** | `Vibrancy: mygo.VibrancyHUD` maps to Win11 system Acrylic (`DWMWA_SYSTEMBACKDROP_TYPE = DWMSBT_TRANSIENTWINDOW`), kept alive while inactive via a light `WM_NCACTIVATE` subclass | Single-view `CreateHostBackdropBrush` forces full-frame repaint |
| **Tray & context menu** | Native `mygo.NewTray` (auto-recovers after Explorer restarts, dynamic tooltip) and Win11 native dark rounded menus | `Tray.set` + `TrackPopupMenuEx` |
| **Prior art** | `jae-jae/magpie-pulse` is built with MyGo | No known Magpie HUD practice |

### Windows 11 notes from testing

1. **Never set window-level `Opacity < 1.0` on an Acrylic window**: `SetOpacity(< 1.0)` adds `WS_EX_LAYERED`, which makes DWM downgrade Acrylic to plain translucency. The window stays at `Opacity = 1.0`; the background veil alpha handles the opacity slider.
2. **Corner alignment**: the inner container uses the same 8 px radius as the Win11 system corner to avoid double lines.
3. **Keeping inactive Acrylic alive**: since a `DisableFocus` window is never activated, the helper subclasses `WM_NCACTIVATE` via `comctl32` `SetWindowSubclass` to keep the DWM frame without stealing keyboard focus.

## Build & test

Requirements: `Go >= 1.27` (pure Go, no CGO / MSVC), `Bun >= 1.2`.

```powershell
# 1. Build the helper for this machine (optional --os windows|darwin|linux and --arch amd64|arm64)
bun run build:helper

# 2. Run all unit tests (Bun plugin contract tests + Go helper logic tests)
bun run test

# 3. Preview the HUD offline with the sanitized fixture
.\bin\magpie-perch-win32-x64.exe --fixture .\fixtures\quotas.sample.json --style glass

# 4. Inspect the npm package contents
npm pack --dry-run
```

The helper also accepts `--config`, `--style`, `--port`, `--state-dir`, `--capture-out` (offscreen capture without stealing focus) and `--auto-exit`.

## Release

1. Update the version in `package.json` and `CHANGELOG.md`, run `bun run build:helper`, and commit the rebuilt `bin/` binary.
2. Push a version tag matching `package.json`:

```powershell
git tag v0.2.1
git push origin v0.2.1
```

`.github/workflows/release.yml` verifies the version and runs tests on Windows, builds helpers on Windows / macOS / Linux runners, packs the Windows exe into npm (Trusted Publishing; bind this repository and `release.yml` in the npm package settings) and uploads every platform binary plus `SHA256SUMS` to the GitHub Release.

## Project layout

```text
magpie-perch/
├── index.ts                          # Magpie plugin entry (single default export)
├── src/
│   ├── paths.ts                      # Path resolution & sandbox HOME isolation
│   ├── config-sync.ts                # plugins.json state & option/account-index sync
│   └── supervisor.ts                 # SHA-256 exe copy, backoff supervisor & lifecycle
├── page/                             # Sandboxed settings page (plain HTML/CSS/JS + bridge.js)
├── helper/                           # Native Go + MyGo helper source and unit tests
├── bin/magpie-perch-win32-x64.exe    # Prebuilt Windows exe (shipped in the package)
├── scripts/build-helper.mjs          # Helper build script
├── fixtures/quotas.sample.json       # Sanitized real /v1/magpie/quotas?kept=1 sample
├── test/plugin.test.ts               # Bun plugin contract & supervisor tests
└── docs/
    ├── icon.svg                      # Plugin icon
    └── screenshots/                  # Glass / Numbers / Offline screenshots
```

## Known limitations

- **Platform**: the npm package still ships the Windows (`win32/x64`) exe. macOS (arm64 / x64) and Linux (x64 / arm64) helpers are published on the matching GitHub Release; if `bin/` has no binary for the current platform, the plugin downloads it and checks `SHA256SUMS`.
- **Linux**: needs GTK 4 (uses Vulkan when a GPU is available and falls back to Cairo/CPU rendering otherwise). X11 / XWayland is the supported path; the plugin sets `GDK_BACKEND=x11` when that variable is unset. Native Wayland cannot reliably provide global pointer position, always-on-top or edge docking (GNOME has no layer-shell) and is unsupported. Linux has no system vibrancy, so the HUD falls back to a nearly opaque card.
- **macOS**: the helper runs as an accessory app (no Dock icon). CI applies an ad-hoc signature; Gatekeeper may block a downloaded binary that carries a quarantine flag until it is allowed or later notarized.
- **Windows 10 and RDP**: Windows 10 lacks `DWMWA_SYSTEMBACKDROP_TYPE`, and Windows 11 disables Acrylic by policy in RDP sessions or when transparency effects are off; the HUD gracefully falls back to translucent matte rounded cards.
- **Account list sync timing**: the sandboxed page cannot reach the gateway, so the helper syncs the sanitized account list back into plugin options after first launch; if the list is empty when the page opens, reopen it after 1–2 seconds.
- **Write throttling**: Magpie allows one `magpie.options.set()` per second; slider drags are coalesced and saved every 1.1 s.
- **Shows only what Magpie holds**: the plugin reads cached/live quotas from the Magpie gateway and never signs in to vendors itself; data freshness depends on Magpie’s own vendor polling.

## Troubleshooting

| Symptom | Fix |
| --- | --- |
| Settings page says it is waiting for the account list | Wait 1–2 s and reopen the page, or confirm the plugin is enabled and Magpie is running |
| Window shows “Magpie is not running” | Start Magpie; if you use a custom port, set it on the settings page or leave it blank for auto-detection |
| Window disappeared | Tray icon → Show window; if it is off-screen, delete `state.json` in the state directory and re-enable the plugin |
| Opacity takes a moment to save | Expected: `magpie.options.set()` is rate-limited and coalesced every 1.1 s |
| No Acrylic on Windows 10 / RDP | Expected system fallback; quota display and interaction keep working |
| A helper process survives after disabling | Normally `stdin EOF` exits within tens of milliseconds; otherwise end `magpie-perch-*.exe` in Task Manager |

## Acknowledgments

- [Magpie](https://usemagpie.ai) — local AI gateway, quota API and plugin host.
- [egoist/mygo](https://github.com/egoist/mygo) — pure Go native Windows UI toolkit (Direct3D 11 / DirectComposition).
- [jae-jae/magpie-pulse](https://github.com/jae-jae/magpie-pulse) — MyGo-based Magpie quota monitor reference.
- [biedongbin/magpie-quota-hud](https://github.com/biedongbin/magpie-quota-hud) — polished Magpie quota HUD, documentation and interaction reference.
- [hongmaple0820/magpie-plugin-pack](https://github.com/hongmaple0820/magpie-plugin-pack) — Magpie plugin shell and desktop HUD practice reference.

## Sponsorship & Support

If Magpie Perch makes checking your quotas a little easier, consider supporting the developer's continued maintenance:

- ❤️ **Afdian (爱发电)**: <https://ifdian.net/a/shirolin>
- ☕ **Ko-fi**: <https://ko-fi.com/shirolin>

## License

[MIT](LICENSE) © Magpie Perch Contributors
