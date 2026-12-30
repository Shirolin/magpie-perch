<div align="center">
  <img src="docs/icon.svg" width="88" height="88" alt="Magpie Perch icon" />

  <h1>Magpie Perch</h1>

  <p><b>A native desktop quota HUD for <a href="https://usemagpie.ai">Magpie</a></b></p>
  <p>Keep every subscription, coding plan, and balance key in peripheral vision — never steals focus, zero WebView. Offers a free-floating HUD, an edge notch, a Windows taskbar strip, and a reset calendar across Windows, macOS, and Linux (X11 / XWayland).</p>

  <p>
    <a href="README.md">简体中文</a> | <a href="README.zh-TW.md">繁體中文</a> | <b>English</b> | <a href="README.ja.md">日本語</a> | <a href="README.ko.md">한국어</a>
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

  <p>
    <a href="https://shirolin.github.io/magpie-perch/"><img src="docs/promo/og-image-en.jpg" width="960" alt="Magpie Perch — Perch Quietly. See Every Token." /></a>
  </p>
</div>

---

## Preview

| Glass | Numbers | Rings |
| :---: | :---: | :---: |
| ![Glass](docs/screenshots/glass.png) | ![Numbers](docs/screenshots/numbers.png) | ![Rings](docs/screenshots/rings.png) |

| Tabs | Calendar | Magpie offline |
| :---: | :---: | :---: |
| ![Tabs](docs/screenshots/tabs.png) | ![Calendar](docs/screenshots/calendar.png) | ![Offline](docs/screenshots/offline.png) |

> Screenshots are captured from the sanitized fixture `fixtures/quotas.sample.json`. The theme follows Magpie by default and can also be pinned to Light or Dark in settings.

## At a glance

- **Always visible, never steals focus**: a native non-activating window — clicking, dragging, and opening the context menu never interrupt typing. Hidden from the taskbar, remembers its position, and clamps back on screen when displays change.
- **Three surfaces, four styles**: switch freely between **Free HUD** (Glass / Rings / Numbers / Tabs), **Edge notch**, and **Windows Taskbar strip**, plus a standalone **Reset calendar** for current-cycle timing.
- **Cache-only polling**: background polling requests **only** Magpie's local cache (`GET /v1/magpie/quotas?kept=1`). Only a manual **Refresh now** triggers Magpie's per-provider refresh endpoint.
- **Honest edge states**: errors show “Could not read quota / Unknown” instead of faking 0%; stale snapshots carry a “Stale” pill; `$0.00` stays neutral; `text`, `balance`, `unlimited`, and `credits` windows are rendered as they are.

## Features

| Capability | What it does |
| --- | --- |
| Four HUD styles | **Glass**: Acrylic cards with pace-marked bars, reset countdowns, and click-to-expand details. **Rings**: Magpie-inspired horizontal ring cards with pace verdict and inline burn-down curve. **Numbers**: ultra-compact single-row list with micro window labels and 2 px pace underlines. **Tabs**: CodexBar-style top account tabs with one spacious card at a time. |
| Edge notch | Drag the HUD to a screen edge (or switch from the tray menu) to dock it into a thin ring pill — one ring per account, hover to expand its detail card, click a ring to refresh just that provider. `Alt`+drag the pill or drag the grip dot to move between all four edges, remembering a position per edge and monitor. |
| Taskbar strip (Windows) | Docks a native quota-ring strip into a free gap on the left or right of the Windows taskbar buttons. Hides the free HUD and edge notch while active; hover for details, click to refresh. |
| Reset calendar | Open from the tray or context menu to see a month grid of current cycles: covered days, reset timestamps, pace colors, and simple forecasts (projected run-out day / projected remaining at reset). Computed live with no stored history. |
| Live Acrylic opacity | On Windows 11, window-level `Opacity` stays at `1.0` while the background veil responds to 30%–100%, so DWM never downgrades Acrylic to plain translucency. |
| System tray & native menus | Tray hover tooltip highlights the tightest quota window (e.g. `Perch · ChatGPT 5h 12% left (↻ 2h15m)`). Tray and right-click menus provide manual refresh, reset calendar, surface and style switching, opacity presets, quick account visibility/ordering, position lock, settings, restart, and quit. |
| Sandboxed settings page | Embedded in Magpie's sidebar under **Magpie Perch · Quota HUD**: four groups (**General / Appearance / Accounts / Advanced**), bilingual synonym search, per-setting defaults with one-click reset, destructive actions isolated at the bottom with confirmation, and automatic live saves. |
| Provider icons & bar colors | Reuses and caches each provider's official Magpie logo (`providers:list`) with Logo / Letter / Dot / Off modes and automatic monogram fallback; bars and rings support unified teal or per-provider brand colors. |
| Follows Magpie preferences | Reads Magpie's `settings.json` for language, theme (`system / light / dark`), accent color, UI font, percent mode (`quotaLeft`), poll interval (`trayUsageEvery`), quota alerts (`usageAlert`), and tray account visibility/order (`panelUsageHidden` / `usageOrder`), all overridable per need. |
| Offline reconnect & multi-monitor safe | Displays a dedicated offline card and retries with gentle backoff when Magpie is down; automatically clamps saved coordinates back into the work area after display, resolution, or DPI changes. |
| Clean lifecycle | Watches `stdin EOF` and exits gracefully within tens of milliseconds on plugin disable, uninstall, or Magpie exit — zero orphan processes; a per-state-dir named mutex prevents duplicates. |

## Installation

### From npm (recommended)

```powershell
magpie plugin add magpie-perch
```

Package page: [npmjs.com/package/magpie-perch](https://www.npmjs.com/package/magpie-perch). Also discoverable inside Magpie under **Plugins → Discover**.

### From GitHub

```powershell
magpie plugin add github:Shirolin/magpie-perch
```

Also listed under **Plugins → Discover → Unofficial, on GitHub** (tagged with the `magpie-plugin` topic).

### From a local folder (development / trial)

```powershell
git clone https://github.com/Shirolin/magpie-perch.git
magpie plugin add ./magpie-perch
```

### Isolated `HOME` sandbox (does not touch your real Magpie config)

```powershell
$sandbox = Join-Path $env:TEMP "magpie-sandbox"
New-Item -ItemType Directory -Force "$sandbox\.config" | Out-Null
$env:HOME = $sandbox
$env:USERPROFILE = $sandbox
$env:XDG_CONFIG_HOME = "$sandbox\.config"
$env:LOCALAPPDATA = "$sandbox\AppData\Local"

magpie plugin add ./magpie-perch
magpie plugin list
```

### First run

1. Once enabled, the sidebar **Plugins** group shows **Magpie Perch · Quota HUD**.
2. The floating window appears on your desktop along with a system tray icon; drag it anywhere and its position is remembered automatically.
3. Open the settings page to tune display position, style, opacity, refresh interval, and account visibility — changes apply live without restarting.

Update anytime with `magpie plugin update`.

## Everyday controls

| Action | Result |
| --- | --- |
| Drag with left button | Moves the window and remembers its position (disabled when locked); dropping it at a work-area edge docks it as an edge notch |
| Click a Glass / Rings card | Expands or collapses per-window details and pace breakdown |
| Hover a notch / taskbar ring | Expands that account's detail card; clicking a ring refreshes only that provider |
| `Alt`+drag pill / drag grip dot | Moves the notch along any of the four screen edges and remembers the edge and position |
| Right-click window or card | Opens the native context menu; on a card it also offers show/hide details, hide account, and move up/down |
| Hover the tray icon | Tooltip shows the tightest quota window (e.g. `Perch · ChatGPT 5h 12% left (↻ 2h15m)`) |

**Window context menu**

| Item | Description |
| --- | --- |
| Refresh now | Calls Magpie's per-card refresh endpoint (`POST /v1/magpie/quotas/refresh?provider=...`) concurrently for every distinct provider (including read-when-asked cards), then reads the fresh snapshot; guarded by a lock and shows “Refreshing…” while running |
| Reset calendar… | Opens or closes the current-cycle reset calendar |
| Display position ▸ | Switch between Free HUD, Edge notch, Taskbar left, and Taskbar right |
| HUD style ▸ | Switch between Glass, Rings, Numbers, and Tabs |
| Bar colors ▸ | Switch between Unified teal and Provider brand color |
| Opacity ▸ | `100% (solid)` / `85% (recommended)` / `65% (light)` / `45% (very light)` |
| Sort by tightest quota | Moves the most constrained accounts to the top |
| Show reset time as clock time | Toggles between relative countdowns and exact clock times |
| Show used % / Show remaining % | Quickly toggles the percentage mode |
| Accounts & order ▸ | “Account list follows Magpie” toggle, per-account checkboxes, show all accounts, reset account order |
| Lock position | Prevents accidental dragging |
| Settings… | Opens the settings page |
| Hide to tray | Hides the window; restore via the tray menu's “Show HUD” |
| Restart / Quit | Gracefully restarts or terminates the current helper process |

**Tray menu**: Show/Hide HUD, Refresh now, Reset calendar…, Settings…, Undock to free HUD (when docked), Display position, HUD style, Sort by tightest quota, Edge notch options (visibility / edge / recenter), HUD position, Accounts & order, Restart, Quit.

> Manually hiding, showing, or reordering accounts from the HUD or tray while “Account list follows Magpie” is enabled first snapshots the current layout, turns follow off, and then applies your change — no accounts unexpectedly appear or vanish.

## Settings page

The settings page is organized into **General / Appearance / Accounts / Advanced**. A top search bar matches English and Chinese synonyms; every option displays its default and has a one-click reset. Changes save automatically and apply live.

| Group / option | Range / default | Description |
| --- | --- | --- |
| **General** | | |
| Display position | Free HUD (default) / Edge notch / Taskbar | Where Perch lives (Taskbar is shown on Windows only) |
| Taskbar strip side | Left (default) / Right | Shown only when Display position is set to Taskbar |
| Always on top | On (default) / Off | Keeps the HUD above other windows |
| Percent shown | Use Magpie setting (default) / Remaining / Used | “Use Magpie setting” tracks Magpie's `quotaLeft` switch live |
| Warn threshold | 50%–95% (step 5%), default 80% | Turns amber at the threshold, red when exhausted |
| Quota alert notifications | Use Magpie setting (default) / Off / At threshold / When exhausted | “Use Magpie setting” delegates entirely to Magpie's `usageAlert` notifications |
| **Appearance** | | |
| Theme | Use Magpie setting (default) / Light / Dark | Tracks Magpie's theme by default, or pins the widget independently |
| HUD style | Glass (default) / Rings / Numbers / Tabs | Radio cards with live miniature previews (Free HUD only) |
| Provider icons | Logo (default) / Letter / Dot / Off | Uses each provider's cached Magpie logo with automatic fallback |
| Bar colors | Unified teal (default) / Provider brand color | Unified healthy color or per-provider brand accents |
| Background opacity | 30%–100%, default 85% | Tunes the frosted background veil in real time |
| **Accounts** | | |
| Account list follows Magpie | Off (default) / On | Uses `panelUsageHidden` and `usageOrder`; manual edits snapshot the layout and turn follow off |
| Account visibility & order | Checkbox + ↑ ↓ | One-click “Show all”; “Hide all” requires a second confirmation at the bottom of the list |
| **Advanced (collapsed)** | | |
| Show header | On (default) / Off | Shows or hides the Perch title and refresh clock |
| Show reset countdown | On (default) / Off | Glass style only; turning it off widens the bar |
| Show plan badge | On (default) / Off | Glass style only (e.g. Plus, Pro) |
| Pace marks & burn hints | On (default) / Off | Even-pace tick, deficit gap tint, and time-to-empty estimate |
| Burn-down curve in Rings | On (default) / Off | Rings style only (always shown in expanded details) |
| Notch size | 50%–125% (step 5%), default 100% | Scales the notch pill, rings, icons, and hover cards together |
| Weekly ring | Outside (default) / Inside / Off | Secondary weekly-quota ring around session rings |
| Border thickness | 0–3 px, default 2.5 px | 0 hides the border |
| Border opacity | 0%–100%, default 15% | Automatically disabled when border thickness is 0 |
| Notch rings | All checked by default | Selects which accounts appear as rings in edge notch mode |
| Background refresh interval | Use Magpie setting (default) / 15 / 30 / 45 / 60 / 120s | Polls only the `?kept=1` cached endpoint; “Use Magpie setting” reads `trayUsageEvery` |
| Magpie port | Blank / 0 = Auto (3425) | Reads `gateway.json`, then `settings.json`, then falls back to 3425; invalid input is flagged inline |
| Reset to defaults | Two-step confirm | Isolated in the footer; resets appearance, layout, notifications, account visibility, and advanced options while keeping cached provider logos |

> Magpie rate-limits `magpie.options.set()` to one call per second; the settings page coalesces slider drags with a 1.1 s throttle.

## Data & privacy

- **Loopback-only at runtime**: quota polling and refresh talk only to the local Magpie gateway on `127.0.0.1` — no telemetry, no account uploads. Windows ships the prebuilt binary inside the npm package (zero outbound requests); on macOS and Linux, if the matching platform helper is not present locally, the only outbound request is downloading that version from this repository's GitHub Releases and verifying it against `SHA256SUMS`.
- **Read-only on Magpie config**: reads only `lang`, `theme`, `accent`, `quotaLeft`, `port`, `trayUsageEvery`, `usageOrder`, and `panelUsageHidden` from `~/.config/magpie/settings.json`, plus `addr` from `gateway.json`. Never rewrites Magpie's files.
- **Strict cache vs. live separation**: background polling is 100% `GET /v1/magpie/quotas?kept=1`; only manual **Refresh now** calls `POST /v1/magpie/quotas/refresh?provider=...` before reading the updated cache. Every request is logged to `requests.jsonl` in the state directory for audit.
- **Zero credentials**: never reads or stores emails, API keys, or login tokens; `accounts-index.json` and `knownAccounts` contain display summaries only.
- **Local state directory**: `%LOCALAPPDATA%\magpie-perch` on Windows (platform-standard user data directory on macOS/Linux; override with `MAGPIE_PERCH_STATE_DIR`):
  - `config.json` — declarative preferences written by the plugin shell (hot-reloaded by the helper); `providerLogos` caches icon data URLs from Magpie's `providers:list` (≤ 256 KiB each and total, max 32, svg/png/jpeg/gif/ico only)
  - `state.json` — window position, lock state, hidden flag, and quick menu overrides
  - `accounts-index.json` — sanitized account summaries for the settings page
  - `requests.jsonl` — polling and manual refresh request log
- **No install scripts**: `package.json` has no `postinstall` or other lifecycle scripts.

## Architecture

Two layers with clear separation of concerns:

1. **Plugin shell + sandboxed settings page (Bun / TypeScript + plain HTML/CSS/JS)**
   - [index.ts](index.ts) runs in Magpie's Bun plugin host: resolves or downloads the platform helper, copies it into the state directory by SHA-256 (so file locks never block updates or uninstalls), supervises it with exponential backoff, hot-syncs `plugins.json` options to `config.json`, and guarantees a clean exit on disable, uninstall, or host shutdown.
   - [page/index.html](page/index.html) runs in Magpie's sandboxed iframe (`sandbox="allow-scripts"` + strict CSP, no inline scripts, no `fetch`). It communicates exclusively through `_magpie/bridge.js` (`magpie.options.get()/set()` and `magpie.read("providers:list")`) and adopts `--magpie-*` theme variables. Helper quick actions are reported as stdout JSON lines (`options-patch`), keeping the plugin shell as the single writer of `plugins.json`.
2. **Cross-platform native helper (Go + [MyGo](https://github.com/egoist/mygo))**
   - Source lives in [helper/](helper/) and builds into a single dependency-free native binary (Windows: [bin/magpie-perch-win32-x64.exe](bin/magpie-perch-win32-x64.exe), ~14.5 MB, `CGO_ENABLED=0`, `-tags "mygo_nowebview,mygo_noinspector"`, `-ldflags="-s -w -H=windowsgui"`).
   - Polls Magpie's local gateway directly, enforces single-instance execution per state directory, and exits on `stdin EOF` so no orphan process is left behind.

## Why MyGo (vs. nsh)

**Decision: MyGo (`github.com/egoist/mygo v1.0.0-beta.14`) — pure native UI, zero WebView.**

| Dimension | MyGo (chosen) | nsh (`longbridge/nsh`) |
| --- | --- | --- |
| **Build & single-binary distribution** | On Windows, `CGO_ENABLED=0` pure Go calls Direct3D 11 + DirectComposition via `syscall`, producing a single ~14.5 MB `.exe` with no DLLs, no WebView2, and no MSVC — ideal for bundling in npm | Directory-shaped output (`<name>.exe` + `.zip` JS bundle), requires MSVC; awkward inside an npm package |
| **Frameless / transparent / rounded** | Native `Frameless` + `Transparent` + `CornerRadius` (Win11 `DWMWCP_ROUND`, 8 px system radius) | `transparent` is a Rust creation-time option with a heavier config chain |
| **Always on top & skip taskbar** | Native `Panel` + `AlwaysOnTop` + `SkipTaskbar` (`WS_EX_TOPMOST` + `WS_EX_TOOLWINDOW`) | `level: "floating"` + `skip_taskbar` |
| **No focus steal (core HUD need)** | Native `DisableFocus` (`WS_EX_NOACTIVATE`) across show, click, and drag, plus a `NativeHandle()` (`HWND`) escape hatch | No built-in top-level `DisableFocus` switch; requires patching Win32 extended styles |
| **Acrylic** | `Vibrancy: mygo.VibrancyHUD` maps directly to Win11 system Acrylic (`DWMWA_SYSTEMBACKDROP_TYPE = DWMSBT_TRANSIENTWINDOW`), kept alive while inactive via a light `WM_NCACTIVATE` subclass | Single-view `CreateHostBackdropBrush` forces full-frame repaints |
| **Tray & context menu** | Native `mygo.NewTray` (recovers after Explorer restarts, dynamic tooltip) and Win11 native dark rounded menus | `Tray.set` + `TrackPopupMenuEx` |
| **Prior art** | `jae-jae/magpie-pulse` is built on MyGo | No known Magpie HUD practice |

### Windows 11 notes from testing

1. **Never set window-level `Opacity < 1.0` on an Acrylic window**: `SetOpacity(< 1.0)` adds `WS_EX_LAYERED`, causing DWM to downgrade Acrylic to plain translucency. Perch keeps window `Opacity = 1.0` and adjusts only the background veil alpha.
2. **Corner alignment**: the inner container matches Win11's 8 px system corner radius to eliminate double-line artifacts.
3. **Keeping inactive Acrylic alive**: because a `DisableFocus` window is never activated, the helper subclasses `WM_NCACTIVATE` via `comctl32` `SetWindowSubclass` to retain the active DWM backdrop without stealing keyboard focus.

## Build & test

Requirements: `Go >= 1.27` (pure Go on Windows, no CGO / MSVC), `Bun >= 1.2`.

```powershell
# 1. Build the helper for this machine (optional --os windows|darwin|linux and --arch amd64|arm64)
bun run build:helper

# 2. Run typecheck and all unit tests (Bun plugin contract tests + Go helper tests)
bun run typecheck
bun run test

# 3. Preview the HUD offline with the sanitized fixture
.\bin\magpie-perch-win32-x64.exe --fixture .\fixtures\quotas.sample.json --style glass

# 4. Inspect the npm package contents
npm pack --dry-run
```

The helper also accepts `--config`, `--style`, `--theme`, `--port`, `--state-dir`, `--calendar-open`, `--capture-out` (offscreen capture without stealing focus), `--probe-out`, and `--auto-exit`.

## Release

1. Bump the version in `package.json` and update `CHANGELOG.md`, run `bun run build:helper`, and commit the rebuilt `bin/` binary.
2. Push a version tag matching `package.json` (e.g. `v0.4.3`):

```powershell
git tag v0.4.3
git push origin v0.4.3
```

`.github/workflows/release.yml` validates the tag and runs tests on Windows, builds helpers on Windows / macOS / Linux runners, publishes the npm package with the bundled Windows exe (via npm Trusted Publishing), and uploads all platform binaries plus `SHA256SUMS` to the GitHub Release.

## Project layout

```text
magpie-perch/
├── index.ts                          # Magpie plugin entry (single default export)
├── src/
│   ├── paths.ts                      # Path resolution & sandbox HOME isolation
│   ├── config-sync.ts                # plugins.json state & option/account-index sync
│   ├── helper-fetch.ts               # Non-Windows helper versioned download & SHA-256 check
│   └── supervisor.ts                 # SHA-256 exe copy, backoff supervisor & lifecycle
├── page/                             # Sandboxed settings page (plain HTML/CSS/JS + bridge.js)
├── helper/                           # Cross-platform Go + MyGo helper source and unit tests
├── bin/magpie-perch-win32-x64.exe    # Prebuilt Windows exe (shipped in the package)
├── scripts/build-helper.mjs          # Helper build script
├── fixtures/quotas.sample.json       # Sanitized real /v1/magpie/quotas?kept=1 sample
├── test/plugin.test.ts               # Bun plugin contract & supervisor tests
└── docs/
    ├── icon.svg                      # Plugin icon
    └── screenshots/                  # Glass / Numbers / Rings / Tabs / Calendar / Offline screenshots
```

## Known limitations

- **Platform packaging**: the npm package bundles the Windows (`win32/x64`) exe. macOS (`arm64` / `x64`) and Linux (`x64` / `arm64`) helpers are published on the matching GitHub Release; if `bin/` lacks a binary for the current platform, the plugin downloads it, verifies `SHA256SUMS`, and caches it per version.
- **Linux**: requires GTK 4 (uses Vulkan when a GPU is available and falls back to Cairo/CPU rendering otherwise). X11 / XWayland is the supported path; the plugin defaults `GDK_BACKEND=x11` when unset. Native Wayland cannot reliably provide global pointer coordinates, always-on-top, or edge docking (GNOME lacks layer-shell) and is unsupported. Linux has no system vibrancy, so the HUD falls back to a nearly opaque card.
- **macOS**: runs as an accessory app (no Dock icon). CI applies an ad-hoc signature; Gatekeeper may block a quarantined download until allowed (`xattr -dr com.apple.quarantine`) or notarized in a future release.
- **Windows 10 and RDP**: Windows 10 lacks `DWMWA_SYSTEMBACKDROP_TYPE`, and Windows 11 disables Acrylic by policy in RDP sessions or when transparency effects are off; the HUD gracefully falls back to translucent matte rounded cards.
- **Account list sync timing**: the sandboxed settings page cannot reach the gateway directly, so the helper syncs the sanitized account list into plugin options after first launch; if the list is empty initially, reopen the page after 1–2 seconds.
- **Write throttling**: Magpie allows one `magpie.options.set()` per second; slider drags are coalesced and saved every 1.1 s.
- **Shows only what Magpie holds**: the plugin reads cached/live quotas from the Magpie gateway and never signs in to vendors itself; data freshness depends on Magpie's own polling.

## Troubleshooting

| Symptom | Fix |
| --- | --- |
| Settings page stays on “Waiting for the HUD to sync accounts…” | Wait 1–2 s and reopen the page, or confirm the plugin is enabled and Magpie is running |
| Window shows “Magpie is not running” | Start Magpie; if you use a custom port, set it under “Magpie port” or leave it blank for auto-detection |
| Window disappeared | Right-click the tray icon → “Show HUD”; if it is off-screen, delete `state.json` in the state directory and re-enable the plugin |
| Opacity takes a moment to save | Expected: `magpie.options.set()` is rate-limited and coalesced every 1.1 s |
| No Acrylic on Windows 10 / RDP / Linux | Expected fallback when the host lacks system vibrancy; quota display and controls continue working |
| A helper process survives after disabling | Normally `stdin EOF` exits within tens of milliseconds; otherwise terminate `magpie-perch-*` manually |

## Acknowledgments

- [Magpie](https://usemagpie.ai) — local AI gateway, quota API, and plugin host.
- [egoist/mygo](https://github.com/egoist/mygo) — cross-platform pure Go native UI toolkit (Windows D3D11 / macOS / Linux GTK 4).
- [jae-jae/magpie-pulse](https://github.com/jae-jae/magpie-pulse) — MyGo-based Magpie quota monitor reference.
- [biedongbin/magpie-quota-hud](https://github.com/biedongbin/magpie-quota-hud) — polished Magpie quota HUD, documentation, and interaction reference.
- [hongmaple0820/magpie-plugin-pack](https://github.com/hongmaple0820/magpie-plugin-pack) — Magpie plugin shell and desktop HUD practice reference.

## Sponsorship & Support

If Magpie Perch makes keeping an eye on your quotas a little easier, consider supporting its ongoing maintenance:

- ❤️ **Afdian (爱发电)**: <https://ifdian.net/a/shirolin>
- ☕ **Ko-fi**: <https://ko-fi.com/shirolin>

## Contributing

Issues and pull requests are welcome — see [CONTRIBUTING.md](CONTRIBUTING.md) and the [Code of Conduct](CODE_OF_CONDUCT.md). Please report security issues privately as described in [SECURITY.md](SECURITY.md).

## License

[MIT](LICENSE) © Magpie Perch Contributors
