# Changelog

## 0.4.4

- Full 5-language localization (en / zh / zh-TW / ja / ko).
- Clearer settings and menu labels.
- Pin `magpie.icon` to the `v0.4.3` tag URL so Magpie's URL-keyed icon cache refreshes for existing installs.

## 0.4.3

- Speed up taskbar HUD rendering: premultiplied BGRA8 canvas, covered pixels only, cached text masks and a reused static strip layer keep animation ticks cheap.
- Scope taskbar Codex activity to the live turn so a newer item on another turn cannot hide waiting or busy state.
- Keep the calendar day-detail scrollbar in its gutter instead of covering remaining percentages and pace labels.

## 0.4.2

- Sync local right-click `opacity` changes back through `options-patch` so subsequent quick actions no longer revert HUD opacity to the settings page value.
- Scale light-theme HUD veil and inner card alpha with the opacity slider when system vibrancy is active, while keeping high-opacity fallback on Linux and non-vibrant hosts.

## 0.4.1

- Cache downloaded platform helpers per version (`bin/release/v<version>/`) with atomic writes, fetch timeouts and old-version cleanup so subsequent launches and restarts work completely offline without double-copying.
- Stop crash-loop retries immediately on deterministic environment failures (Linux missing GTK 4 / missing display, macOS instant `SIGKILL`) and show an actionable diagnostic banner in the settings page until the helper starts cleanly.

## 0.4.0

- Helper runs on macOS and Linux (X11 / XWayland) as well as Windows. The settings page hides the Windows-only taskbar surface off Windows.
- Missing platform helpers download from the matching GitHub Release and are checked against `SHA256SUMS`. The npm package still ships the Windows x64 exe.
- HUD glass falls back to a nearly opaque veil when MyGo reports no vibrancy. macOS helpers run as accessory apps (no Dock icon).

## 0.3.0

- New icon family: color app icon, monochrome `currentColor` page icon, template tray PNG and a multi-size Windows icon embedded into the helper exe at build time.
- The HUD and settings headers show the monochrome perch mark; the HUD mark takes the connection state color (accent / refreshing / offline) instead of a separate status dot.
- HUD and taskbar typography follow Magpie's configured UI font family.

## 0.2.0

- Unified design tokens and typography across the HUD, notch, taskbar, calendar and settings page, with one font family and an 8–18 px size ramp.
- Added the `theme` setting (`follow` / `light` / `dark`) to the settings page and plugin config sync.
- Added the current-cycle reset calendar and hover tooltips.
- Removed legacy color aliases and dead notch/taskbar code; shared the GUI test helper build.

## 0.1.0

- Initial public release: native Windows Acrylic quota HUD with Glass, Rings, Numbers and Tabs styles, tray menu, multi-monitor placement and settings page.
