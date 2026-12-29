import { describe, expect, test } from "bun:test";
import { EventEmitter } from "node:events";
import { createHash } from "node:crypto";
import { existsSync, mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";
import { PassThrough } from "node:stream";
import * as entryModule from "../index.ts";
import {
  matchesPluginSpec,
  normalizeHelperConfig,
  patchPluginOptions,
  readPluginEntry,
  syncHelperErrorToPluginsJson,
  syncKnownAccountsToPluginsJson,
} from "../src/config-sync.ts";
import { ensureDownloadedHelper, isCachedReleaseHelper, parseSha256Sums } from "../src/helper-fetch.ts";
import { helperBinaryName, resolveBundledHelperPath } from "../src/paths.ts";
import {
  diagnoseFatalHelperExit,
  HelperSupervisor,
  RestartGuard,
  stageHelperBinary,
} from "../src/supervisor.ts";

const PLUGIN_ROOT = resolve(import.meta.dir, "..");

describe("Magpie plugin contract", () => {
  test("index.ts exports ONLY default plugin object (no stray helper functions)", () => {
    const keys = Object.keys(entryModule);
    expect(keys).toEqual(["default"]);
    expect(entryModule.default.id).toBe("magpie-perch");
    expect(typeof entryModule.default.server).toBe("function");
  });

  test("package.json declares magpie.page and has no install scripts", () => {
    const pkg = JSON.parse(readFileSync(join(PLUGIN_ROOT, "package.json"), "utf8"));
    expect(pkg.name).toBe("magpie-perch");
    expect(pkg.magpie?.page?.file).toBe("page/index.html");
    expect(pkg.magpie?.page?.titles?.zh).toBe("栖木 · 额度悬浮窗");
    expect(pkg.scripts?.postinstall).toBeUndefined();
    expect(pkg.scripts?.install).toBeUndefined();
    expect(pkg.files).toContain("bin/magpie-perch-win32-x64.exe");
    expect(pkg.magpie?.permissions).toContain("providers:list");
  });

  test("sandboxed settings page obeys Magpie CSP (no inline scripts, no fetch, no web storage)", () => {
    const html = readFileSync(join(PLUGIN_ROOT, "page/index.html"), "utf8");
    const js = readFileSync(join(PLUGIN_ROOT, "page/app.js"), "utf8");
    const i18nJs = readFileSync(join(PLUGIN_ROOT, "page/i18n.js"), "utf8");

    expect(html).toContain('<script src="_magpie/bridge.js"></script>');
    expect(html).toContain('<script src="i18n.js"></script>');
    expect(html).toContain('<script src="app.js" defer></script>');
    // Every <script> tag must have src="..." and empty inline body
    const scriptTags = html.match(/<script[\s\S]*?<\/script>/gi) ?? [];
    expect(scriptTags.length).toBe(3);
    for (const tag of scriptTags) {
      expect(tag).toMatch(/^<script\s+[^>]*src="[^"]+"[^>]*><\/script>$/i);
    }

    for (const source of [js, i18nJs]) {
      expect(source).not.toMatch(/\bfetch\s*\(/);
      expect(source).not.toMatch(/\bWebSocket\b/);
      expect(source).not.toMatch(/\bsessionStorage\b/);
      expect(source).not.toMatch(/\blocalStorage\b/);
    }
    expect(js).toContain("options.get");
    expect(js).toContain("options.set");
    // Localization follows magpie.theme.lang rather than page-local storage
    expect(i18nJs).toContain("magpie.theme.lang");
    expect(i18nJs).toContain("onTheme");
  });

  test("settings hero inlines page/icon.svg so the mark works under sandbox CSP", () => {
    const html = readFileSync(join(PLUGIN_ROOT, "page/index.html"), "utf8");
    const icon = readFileSync(join(PLUGIN_ROOT, "page/icon.svg"), "utf8");
    const squash = (s: string) => s.replace(/\s+/g, " ").trim();
    const source = icon.match(/<g\b[\s\S]*<\/g>/)?.[0];
    const inline = html.match(/<svg class="brand-mark"[\s\S]*?<\/svg>/)?.[0];
    expect(source).toBeTruthy();
    expect(inline).toBeTruthy();
    expect(squash(inline!)).toContain(squash(source!));
  });

  test("settings page uses accessible contrast tokens, native confirm dialog, and status live regions", () => {
    const html = readFileSync(join(PLUGIN_ROOT, "page/index.html"), "utf8");
    const css = readFileSync(join(PLUGIN_ROOT, "page/style.css"), "utf8");
    const js = readFileSync(join(PLUGIN_ROOT, "page/app.js"), "utf8");

    expect(html).toContain('<dialog id="confirm-dialog"');
    expect(html).toContain('aria-labelledby="confirm-title"');
    expect(html).toContain('aria-describedby="confirm-message"');
    expect(html).toContain('id="action-status"');
    expect(html).toContain('role="status"');

    expect(css).toContain("--accent-fg:");
    expect(css).toContain("--danger-soft:");
    expect(css).toContain("--border-control:");
    expect(css).toContain("var(--accent-fg)");
    expect(css).toContain("var(--border-control)");
    expect(css).toContain("var(--danger-soft)");

    expect(js).toContain("showModal");
    expect(js).not.toContain("hideAllTimer");
    expect(js).not.toContain("resetTimer");
    expect(js).not.toMatch(/setTimeout\([^)]*3500/);
  });

  test("segmented controls expose initial aria-pressed and unclipped outer focus ring", () => {
    const html = readFileSync(join(PLUGIN_ROOT, "page/index.html"), "utf8");
    const css = readFileSync(join(PLUGIN_ROOT, "page/style.css"), "utf8");
    const js = readFileSync(join(PLUGIN_ROOT, "page/app.js"), "utf8");

    const segButtons = html.match(/<button\b[^>]*\bclass="seg-btn"[^>]*>/g) ?? [];
    expect(segButtons.length).toBe(27);
    for (const btn of segButtons) {
      expect(btn).toContain('aria-pressed="false"');
    }

    const segGroupBlock = css.match(/\.seg-group\s*\{[^}]*\}/)?.[0] ?? "";
    expect(segGroupBlock).not.toContain("overflow: hidden");
    expect(css).toMatch(/\.seg-btn:first-child\s*\{[^}]*border-top-left-radius:/);
    expect(css).toMatch(/\.seg-btn:last-child\s*\{[^}]*border-top-right-radius:/);
    const focusVisibleBlock = css.match(/\.seg-btn:focus-visible\s*\{[^}]*\}/)?.[0] ?? "";
    expect(focusVisibleBlock).toContain("position: relative");
    expect(focusVisibleBlock).toContain("z-index: 1");
    expect(focusVisibleBlock).toContain("outline-offset: 2px");
    expect(focusVisibleBlock).toContain("box-shadow:");

    expect(js).toContain("function syncSegmentedGroup(");
    expect(js).toContain('"aria-pressed"');
  });
});

describe("config-sync & plugins.json lifecycle", () => {
  test("matchesPluginSpec handles npm name, pinned version, github, and local path", () => {
    expect(matchesPluginSpec("magpie-perch", PLUGIN_ROOT)).toBe(true);
    expect(matchesPluginSpec("magpie-perch@0.1.0", PLUGIN_ROOT)).toBe(true);
    expect(matchesPluginSpec("npm:magpie-perch", PLUGIN_ROOT)).toBe(true);
    expect(matchesPluginSpec("github:someone/magpie-perch#main", PLUGIN_ROOT)).toBe(true);
    expect(matchesPluginSpec(PLUGIN_ROOT, PLUGIN_ROOT)).toBe(true);
    expect(matchesPluginSpec("other-plugin", PLUGIN_ROOT)).toBe(false);
  });

  test("readPluginEntry distinguishes on, off, absent, and unknown", () => {
    const tmp = mkdtempSync(join(tmpdir(), "perch-test-"));
    try {
      const env = { XDG_CONFIG_HOME: tmp } as NodeJS.ProcessEnv;
      const magpieDir = join(tmp, "magpie");
      mkdirSync(magpieDir, { recursive: true });
      const pluginsPath = join(magpieDir, "plugins.json");

      // Missing -> unknown
      expect(readPluginEntry(PLUGIN_ROOT, env).state).toBe("unknown");

      // Enabled
      writeFileSync(pluginsPath, JSON.stringify({
        plugins: [{ spec: PLUGIN_ROOT, options: { style: "numbers", opacity: 0.72 } }],
      }));
      const onSnap = readPluginEntry(PLUGIN_ROOT, env);
      expect(onSnap.state).toBe("on");
      expect(onSnap.options.style).toBe("numbers");

      // Switched off
      writeFileSync(pluginsPath, JSON.stringify({
        plugins: [{ spec: PLUGIN_ROOT, off: true, options: { style: "numbers" } }],
      }));
      expect(readPluginEntry(PLUGIN_ROOT, env).state).toBe("off");

      // Removed -> absent
      writeFileSync(pluginsPath, JSON.stringify({
        plugins: [{ spec: "some-other-plugin" }],
      }));
      expect(readPluginEntry(PLUGIN_ROOT, env).state).toBe("absent");
    } finally {
      rmSync(tmp, { recursive: true, force: true });
    }
  });

  test("normalizeHelperConfig clamps out-of-range inputs safely", () => {
    const cfg = normalizeHelperConfig({
      style: "numbers",
      opacity: 0.1,
      refreshIntervalSec: 3,
      warnThresholdPct: 120,
      port: -5,
      hiddenAccounts: ["codex/demo-1", "", 42 as unknown as string],
    }, 12345);
    expect(cfg).toEqual({
      theme: "follow",
      style: "numbers",
      barColorMode: "status",
      opacity: 0.3,
      refreshIntervalSec: 10,
      warnThresholdPct: 99,
      port: 0,
      hiddenAccounts: ["codex/demo-1"],
      accountOrder: [],
      percentMode: "follow",
      showHeader: true,
      showResetCountdown: true,
      showPlanBadge: true,
      showPaceMarks: true,
      showSparkline: true,
      alwaysOnTop: true,
      startHidden: false,
      positionPreset: "free",
      alertMode: "follow",
      accountsFollow: false,
      providerIconMode: "logo",
      providerLogos: {},
      notchShow: "hover",
      notchSlots: [],
      notchEdge: "right",
      notchRecentreAt: 0,
      notchWeeklyRing: "outside",
      notchWeeklyRingDashed: false,
      notchAdaptiveOff: false,
      notchAA: "ssaa",
      notchColorTransition: "hard_step",
      notchWatchPct: 0,
      notchCriticalPct: 0,
      notchResetAlerts: true,
      notchResetSound: true,
      notchScale: 1,
      notchBorderWidth: 2.5,
      notchBorderOpacity: 0.15,
      notchBorderColor: "#ffffff",
      surface: "hud",
      taskbarMode: "off",
      updatedAt: 12345,
    });

    const custom = normalizeHelperConfig({
      theme: "dark",
      style: "rings",
      barColorMode: "provider",
      percentMode: "used",
      showHeader: false,
      showResetCountdown: false,
      showPlanBadge: false,
      showPaceMarks: false,
      showSparkline: false,
      alwaysOnTop: false,
      startHidden: true,
      positionPreset: "bottom-left",
      alertMode: "warn",
      accountsFollow: true,
    });
    expect(custom.theme).toBe("dark");
    expect(normalizeHelperConfig({ theme: "light" }).theme).toBe("light");
    expect(normalizeHelperConfig({ theme: "auto" as never }).theme).toBe("follow");
    expect(normalizeHelperConfig({}).theme).toBe("follow");
    expect(custom.style).toBe("rings");
    expect(normalizeHelperConfig({ style: "tabs" }).style).toBe("tabs");
    expect(normalizeHelperConfig({ style: "codex" as never }).style).toBe("tabs");
    expect(normalizeHelperConfig({ taskbarMode: "left" }).taskbarMode).toBe("left");
    expect(normalizeHelperConfig({ taskbarMode: "left" }).surface).toBe("taskbar");
    expect(normalizeHelperConfig({ taskbarMode: "right" }).taskbarMode).toBe("right");
    expect(normalizeHelperConfig({ taskbarMode: "top" as never }).taskbarMode).toBe("off");
    expect(normalizeHelperConfig({ surface: "notch", taskbarMode: "left" }).surface).toBe("notch");
    expect(normalizeHelperConfig({ surface: "hud", taskbarMode: "left" }).surface).toBe("hud");
    expect(normalizeHelperConfig({ surface: "taskbar" }).taskbarMode).toBe("left");
    expect(custom.barColorMode).toBe("provider");
    expect(custom.percentMode).toBe("used");
    expect(custom.showHeader).toBe(false);
    expect(custom.showResetCountdown).toBe(false);
    expect(custom.showPlanBadge).toBe(false);
    expect(custom.showPaceMarks).toBe(false);
    expect(custom.showSparkline).toBe(false);
    expect(custom.alwaysOnTop).toBe(false);
    expect(custom.startHidden).toBe(true);
    expect(custom.positionPreset).toBe("bottom-left");
    expect(custom.alertMode).toBe("warn");
    expect(custom.accountsFollow).toBe(true);

    const bogus = normalizeHelperConfig({
      percentMode: "elapsed" as never,
      positionPreset: "center" as never,
      alertMode: "always" as never,
    });
    expect(bogus.percentMode).toBe("follow");
    expect(normalizeHelperConfig({ percentMode: "follow" }).percentMode).toBe("follow");
    const defaults = normalizeHelperConfig({});
    expect(defaults.percentMode).toBe("follow");
    expect(defaults.refreshIntervalSec).toBe(0);
    expect(defaults.alertMode).toBe("follow");
    expect(defaults.accountsFollow).toBe(false);
    expect(bogus.positionPreset).toBe("free");
    expect(bogus.alertMode).toBe("follow");
    expect(bogus.showHeader).toBe(true);
    expect(bogus.alwaysOnTop).toBe(true);
    expect(bogus.providerIconMode).toBe("logo");
    expect(bogus.providerLogos).toEqual({});
  });

  test("notch settings normalize defaults, aliases, and slot lists", () => {
    const defaults = normalizeHelperConfig({});
    expect(defaults.notchShow).toBe("hover");
    expect(defaults.notchEdge).toBe("right");
    expect(defaults.notchSlots).toEqual([]);
    expect(defaults.notchRecentreAt).toBe(0);

    const shown = normalizeHelperConfig({
      notchShow: "always" as never,
      notchEdge: "LEFT" as never,
      notchSlots: [" pin-a ", "", "pin-a", "codex", 42 as never],
      notchRecentreAt: 1730000000123.7,
    });
    expect(shown.notchShow).toBe("show");
    expect(shown.notchEdge).toBe("left");
    expect(shown.notchSlots).toEqual(["pin-a", "codex"]);
    expect(shown.notchRecentreAt).toBe(1730000000123);

    const bogus = normalizeHelperConfig({
      notchShow: "sometimes" as never,
      notchEdge: "diagonal" as never,
      notchSlots: "pin-a" as never,
      notchRecentreAt: -5,
    });
    expect(bogus.notchShow).toBe("hover");
    expect(bogus.notchEdge).toBe("right");
    expect(bogus.notchSlots).toEqual([]);
    expect(bogus.notchRecentreAt).toBe(0);
    expect(normalizeHelperConfig({ notchShow: "hidden" as never }).notchShow).toBe("hide");

    const notchBogus = normalizeHelperConfig({
      notchWeeklyRing: "around" as never,
      notchAA: "msaa" as never,
      notchColorTransition: "fade" as never,
      notchScale: 9,
      notchBorderWidth: 99,
      notchBorderOpacity: -1,
      notchBorderColor: "#12345g",
      notchWatchPct: 500,
      notchCriticalPct: -3,
      notchResetAlerts: false,
      notchResetSound: false,
    });
    expect(notchBogus.notchWeeklyRing).toBe("outside");
    expect(notchBogus.notchAA).toBe("ssaa");
    expect(notchBogus.notchColorTransition).toBe("hard_step");
    expect(notchBogus.notchScale).toBe(1.25);
    expect(notchBogus.notchBorderWidth).toBe(3);
    expect(notchBogus.notchBorderOpacity).toBe(0);
    expect(notchBogus.notchBorderColor).toBe("#ffffff");
    expect(notchBogus.notchWatchPct).toBe(95);
    expect(notchBogus.notchCriticalPct).toBe(0);
    expect(notchBogus.notchResetAlerts).toBe(false);
    expect(notchBogus.notchResetSound).toBe(false);

    const notchCustom = normalizeHelperConfig({
      notchWeeklyRing: "inside",
      notchWeeklyRingDashed: true,
      notchAdaptiveOff: true,
      notchAA: "ultra",
      notchColorTransition: "ramp",
      notchScale: 0.63,
      notchBorderWidth: 1.25,
      notchBorderOpacity: 0.4,
      notchBorderColor: "#AABBCC",
      notchWatchPct: 60,
      notchCriticalPct: 85,
    });
    expect(notchCustom.notchWeeklyRing).toBe("inside");
    expect(notchCustom.notchWeeklyRingDashed).toBe(true);
    expect(notchCustom.notchAdaptiveOff).toBe(true);
    expect(notchCustom.notchAA).toBe("ultra");
    expect(notchCustom.notchColorTransition).toBe("ramp");
    expect(notchCustom.notchScale).toBe(0.65);
    expect(notchCustom.notchBorderWidth).toBe(1.25);
    expect(notchCustom.notchBorderOpacity).toBe(0.4);
    expect(notchCustom.notchBorderColor).toBe("#aabbcc");
    expect(notchCustom.notchWatchPct).toBe(60);
    expect(notchCustom.notchCriticalPct).toBe(85);
  });

  test("provider icon settings are sanitized and size-capped", () => {
    const svg = "data:image/svg+xml;base64,PHN2Zy8+";
    const cfg = normalizeHelperConfig({
      providerIconMode: "monogram",
      providerLogos: {
        Codex: { src: svg, mono: true },
        cursor: { src: "data:image/png;base64,AAAA" },
        evil: { src: "javascript:alert(1)" },
        "bad key": { src: svg },
        empty: { src: "" },
      },
    });
    expect(cfg.providerIconMode).toBe("monogram");
    expect(Object.keys(cfg.providerLogos).sort()).toEqual(["codex", "cursor"]);
    expect(cfg.providerLogos.codex).toEqual({ src: svg, mono: true });
    expect(cfg.providerLogos.cursor).toEqual({ src: "data:image/png;base64,AAAA" });

    const bogusMode = normalizeHelperConfig({ providerIconMode: "emoji" as never });
    expect(bogusMode.providerIconMode).toBe("logo");

    const oversized = normalizeHelperConfig({
      providerLogos: {
        big: { src: "data:image/png;base64," + "A".repeat(300 * 1024) },
        small: { src: svg },
      },
    });
    expect(Object.keys(oversized.providerLogos)).toEqual(["small"]);
  });

  test("syncKnownAccountsToPluginsJson updates only when changed and preserves other plugins", () => {
    const tmp = mkdtempSync(join(tmpdir(), "perch-sync-"));
    try {
      const env = { XDG_CONFIG_HOME: tmp } as NodeJS.ProcessEnv;
      const magpieDir = join(tmp, "magpie");
      mkdirSync(magpieDir, { recursive: true });
      const pluginsPath = join(magpieDir, "plugins.json");
      const indexPath = join(tmp, "accounts-index.json");

      writeFileSync(pluginsPath, JSON.stringify({
        plugins: [
          { spec: "other-plugin", options: { keep: true } },
          { spec: PLUGIN_ROOT, options: { style: "glass" } },
        ],
      }));
      writeFileSync(indexPath, JSON.stringify({
        updatedAt: "2026-12-18T00:00:00Z",
        accounts: [
          { pin: "codex/demo-1", provider: "codex", name: "ChatGPT", plan: "plus", kind: "subscription" },
        ],
      }));

      // First sync writes
      expect(syncKnownAccountsToPluginsJson(indexPath, PLUGIN_ROOT, env)).toBe(true);
      // Second identical sync is a no-op
      expect(syncKnownAccountsToPluginsJson(indexPath, PLUGIN_ROOT, env)).toBe(false);

      const saved = JSON.parse(readFileSync(pluginsPath, "utf8"));
      expect(saved.plugins[0]).toEqual({ spec: "other-plugin", options: { keep: true } });
      expect(saved.plugins[1].options.style).toBe("glass");
      expect(saved.plugins[1].options.knownAccounts).toHaveLength(1);
      expect(saved.plugins[1].options.knownAccounts[0].pin).toBe("codex/demo-1");
    } finally {
      rmSync(tmp, { recursive: true, force: true });
    }
  });

  test("patchPluginOptions merges helper quick-action patches and ignores unknown fields", () => {
    const tmp = mkdtempSync(join(tmpdir(), "perch-patch-"));
    try {
      const env = { XDG_CONFIG_HOME: tmp } as NodeJS.ProcessEnv;
      const magpieDir = join(tmp, "magpie");
      mkdirSync(magpieDir, { recursive: true });
      const pluginsPath = join(magpieDir, "plugins.json");
      writeFileSync(pluginsPath, JSON.stringify({
        plugins: [
          { spec: "other-plugin", options: { keep: true } },
          {
            spec: PLUGIN_ROOT,
            options: {
              style: "numbers",
              providerIconMode: "logo",
              providerLogos: { codex: { src: "data:image/svg+xml;base64,PHN2Zy8+" } },
              accountsFollow: true,
            },
          },
        ],
      }));

      expect(patchPluginOptions(PLUGIN_ROOT, {
        accountsFollow: false,
        hiddenAccounts: ["openrouter/demo-1", "", 42],
        accountOrder: ["codex/demo-1"],
        style: "glass",
        surface: "taskbar",
        taskbarMode: "right",
        notchScale: 1.25,
        bogusField: "ignored",
        updatedAt: 123456789,
      }, env)).toBe(true);

      const saved = JSON.parse(readFileSync(pluginsPath, "utf8"));
      expect(saved.plugins[0]).toEqual({ spec: "other-plugin", options: { keep: true } });
      const opts = saved.plugins[1].options;
      expect(opts.style).toBe("glass");
      expect(opts.surface).toBe("taskbar");
      expect(opts.taskbarMode).toBe("right");
      expect(opts.notchScale).toBe(1.25);
      expect(opts.bogusField).toBeUndefined();
      expect(opts.providerLogos.codex.src).toBe("data:image/svg+xml;base64,PHN2Zy8+");
      expect(opts.accountsFollow).toBe(false);
      expect(opts.hiddenAccounts).toEqual(["openrouter/demo-1"]);
      expect(opts.accountOrder).toEqual(["codex/demo-1"]);
      expect(opts.updatedAt).toBe(123456789);

      expect(patchPluginOptions(PLUGIN_ROOT, { nothing: true }, env)).toBe(false);
      expect(patchPluginOptions(PLUGIN_ROOT, null, env)).toBe(false);

      const beforeTimestampOnly = readFileSync(pluginsPath, "utf8");
      expect(patchPluginOptions(PLUGIN_ROOT, {
        ...opts,
        updatedAt: 987654321,
      }, env)).toBe(false);
      expect(readFileSync(pluginsPath, "utf8")).toBe(beforeTimestampOnly);

      expect(patchPluginOptions(PLUGIN_ROOT, {
        style: "rings",
        updatedAt: 987654322,
      }, env)).toBe(true);
      const changed = JSON.parse(readFileSync(pluginsPath, "utf8")).plugins[1].options;
      expect(changed.style).toBe("rings");
      expect(changed.updatedAt).toBe(987654322);
    } finally {
      rmSync(tmp, { recursive: true, force: true });
    }
  });
});

describe("RestartGuard & binary staging", () => {
  test("exponential backoff caps retries to prevent crash loops and resets after stable run", () => {
    const g = new RestartGuard({
      baseMs: 1000,
      maxMs: 8000,
      maxCrashesInWindow: 4,
      windowMs: 60_000,
      stableResetMs: 60_000,
    });

    expect(g.recordExit(10_000, 500)).toBe(1000);
    expect(g.recordExit(12_000, 500)).toBe(2000);
    expect(g.recordExit(15_000, 500)).toBe(4000);
    expect(g.recordExit(20_000, 500)).toBe(8000);
    // 5th crash inside 60s window stops restarting
    expect(g.recordExit(29_000, 500)).toBeNull();

    // After running stably for >= 60s, backoff resets to baseMs
    expect(g.recordExit(100_000, 70_000)).toBe(1000);
  });

  test("stageHelperBinary copies binary into state dir and cleans older versions", () => {
    const tmp = mkdtempSync(join(tmpdir(), "perch-stage-"));
    try {
      const fakeBin = join(tmp, "source.exe");
      const stateDir = join(tmp, "state");
      mkdirSync(join(stateDir, "bin"), { recursive: true });
      writeFileSync(join(stateDir, "bin", "magpie-perch-oldhash000000.exe"), "old");
      writeFileSync(fakeBin, "fake-pe-binary-content");

      const staged = stageHelperBinary(fakeBin, stateDir);
      expect(existsSync(staged)).toBe(true);
      expect(readFileSync(staged, "utf8")).toBe("fake-pe-binary-content");
      expect(existsSync(join(stateDir, "bin", "magpie-perch-oldhash000000.exe"))).toBe(false);
    } finally {
      rmSync(tmp, { recursive: true, force: true });
    }
  });

  test("helperBinaryName covers Windows, macOS and Linux", () => {
    expect(helperBinaryName("win32", "x64")).toBe("magpie-perch-win32-x64.exe");
    expect(helperBinaryName("darwin", "arm64")).toBe("magpie-perch-darwin-arm64");
    expect(helperBinaryName("linux", "x64")).toBe("magpie-perch-linux-x64");
    expect(helperBinaryName("aix", "x64")).toBeNull();
  });

  test("resolveBundledHelperPath finds a local darwin helper when present", () => {
    const tmp = mkdtempSync(join(tmpdir(), "perch-bin-"));
    try {
      mkdirSync(join(tmp, "bin"), { recursive: true });
      writeFileSync(join(tmp, "bin", "magpie-perch-darwin-arm64"), "darwin-helper");
      expect(resolveBundledHelperPath(tmp, "darwin", "arm64")).toBe(join(tmp, "bin", "magpie-perch-darwin-arm64"));
    } finally {
      rmSync(tmp, { recursive: true, force: true });
    }
  });

  test("ensureDownloadedHelper verifies SHA256SUMS, reuses versioned cache offline, and cleans older versions", async () => {
    const tmp = mkdtempSync(join(tmpdir(), "perch-dl-"));
    const payload = Buffer.from("fake-darwin-helper");
    const digest = createHash("sha256").update(payload).digest("hex");
    const name = "magpie-perch-darwin-arm64";
    let calls = 0;
    try {
      const oldDir = join(tmp, "bin", "release", "v0.3.0");
      mkdirSync(oldDir, { recursive: true });
      writeFileSync(join(oldDir, name), "stale-old-helper");

      const staged = await ensureDownloadedHelper({
        stateDir: tmp,
        version: "0.4.0",
        platform: "darwin",
        arch: "arm64",
        env: { MAGPIE_PERCH_RELEASE_BASE: "https://mirror.example.test/releases/download/" },
        fetchFn: async (url: string) => {
          calls++;
          expect(url.startsWith("https://mirror.example.test/releases/download/v0.4.0/")).toBe(true);
          if (url.endsWith("/SHA256SUMS")) {
            return {
              ok: true,
              status: 200,
              arrayBuffer: async () => new ArrayBuffer(0),
              text: async () => `${digest}  ${name}\n`,
            };
          }
          return {
            ok: true,
            status: 200,
            arrayBuffer: async () => payload.buffer.slice(payload.byteOffset, payload.byteOffset + payload.byteLength),
            text: async () => payload.toString("utf8"),
          };
        },
      });
      expect(calls).toBe(2);
      expect(isCachedReleaseHelper(staged, tmp)).toBe(true);
      expect(readFileSync(staged, "utf8")).toBe("fake-darwin-helper");
      expect(existsSync(oldDir)).toBe(false);
      expect(parseSha256Sums(`${digest}  ${name}\n`).get(name)).toBe(digest);

      // Subsequent launches must use the cached binary offline without hitting fetchFn.
      const offline = await ensureDownloadedHelper({
        stateDir: tmp,
        version: "0.4.0",
        platform: "darwin",
        arch: "arm64",
        fetchFn: async () => {
          throw new Error("should not fetch when versioned cache exists");
        },
      });
      expect(offline).toBe(staged);
    } finally {
      rmSync(tmp, { recursive: true, force: true });
    }
  });

  test("diagnoseFatalHelperExit identifies missing GTK 4, missing display, and macOS SIGKILL", () => {
    const gtk = diagnoseFatalHelperExit({
      platform: "linux",
      code: 1,
      signal: null,
      runMs: 120,
      stderr: "[magpie-perch] fatal: dlopen libgtk-4.so.1: cannot open shared object file",
    });
    expect(gtk).toContain("libgtk-4-1");
    expect(gtk).toContain("sudo apt install libgtk-4-1");

    const noDisplay = diagnoseFatalHelperExit({
      platform: "linux",
      code: 1,
      signal: null,
      runMs: 120,
      stderr: "Gtk-WARNING: cannot open display:",
    });
    expect(noDisplay).toContain("X11/XWayland");

    const macSigkill = diagnoseFatalHelperExit({
      platform: "darwin",
      code: null,
      signal: "SIGKILL",
      runMs: 80,
      stderr: "",
      exePath: "/tmp/magpie-perch-darwin-arm64",
    });
    expect(macSigkill).toContain("xattr -d com.apple.quarantine");

    expect(
      diagnoseFatalHelperExit({
        platform: "darwin",
        code: null,
        signal: "SIGKILL",
        runMs: 10_000,
        stderr: "",
      }),
    ).toBeNull();
  });

  test("syncHelperErrorToPluginsJson writes only on change and clears cleanly", () => {
    const tmp = mkdtempSync(join(tmpdir(), "perch-err-sync-"));
    const pluginRoot = join(tmp, "plugin");
    const magpieDir = join(tmp, "magpie");
    mkdirSync(magpieDir, { recursive: true });
    const pluginsPath = join(magpieDir, "plugins.json");
    writeFileSync(
      pluginsPath,
      JSON.stringify({ plugins: [{ spec: pluginRoot, options: { style: "glass" } }] }),
    );
    const env = { XDG_CONFIG_HOME: tmp } as NodeJS.ProcessEnv;
    try {
      // Clearing when absent is a no-op (zero writes).
      expect(syncHelperErrorToPluginsJson(null, pluginRoot, env)).toBe(false);

      expect(syncHelperErrorToPluginsJson("Missing GTK 4", pluginRoot, env)).toBe(true);
      expect(syncHelperErrorToPluginsJson("Missing GTK 4", pluginRoot, env)).toBe(false);
      let saved = JSON.parse(readFileSync(pluginsPath, "utf8"));
      expect(saved.plugins[0].options.helperError).toBe("Missing GTK 4");
      expect(saved.plugins[0].options.style).toBe("glass");

      expect(syncHelperErrorToPluginsJson(null, pluginRoot, env)).toBe(true);
      expect(syncHelperErrorToPluginsJson(null, pluginRoot, env)).toBe(false);
      saved = JSON.parse(readFileSync(pluginsPath, "utf8"));
      expect("helperError" in saved.plugins[0].options).toBe(false);
    } finally {
      rmSync(tmp, { recursive: true, force: true });
    }
  });
});

function fakeHelperChild() {
  const child: any = new EventEmitter();
  child.stdin = new PassThrough();
  child.stdout = new PassThrough();
  child.stderr = new PassThrough();
  child.exitCode = null;
  child.killed = false;
  child.kill = () => {
    child.killed = true;
  };
  return child;
}

describe("HelperSupervisor restart", () => {
  test("relaunches after a user restart and stays stopped after quit", async () => {
    const tmp = mkdtempSync(join(tmpdir(), "perch-restart-"));
    const pluginRoot = join(tmp, "plugin");
    const stateDir = join(tmp, "state");
    const magpieDir = join(tmp, "magpie");
    mkdirSync(join(pluginRoot, "bin"), { recursive: true });
    mkdirSync(magpieDir, { recursive: true });
    const binName = helperBinaryName()!;
    writeFileSync(join(pluginRoot, "bin", binName), "fake-helper-exe");
    writeFileSync(join(magpieDir, "plugins.json"), JSON.stringify({
      plugins: [{ spec: pluginRoot, options: { style: "glass" } }],
    }));

    const children: any[] = [];
    const spawnedPaths: string[] = [];
    const env = { XDG_CONFIG_HOME: tmp, MAGPIE_PERCH_STATE_DIR: stateDir } as NodeJS.ProcessEnv;
    const supervisor = new HelperSupervisor({
      pluginRoot,
      env,
      startupDelayMs: 0,
      pollIntervalMs: 60_000,
      spawnFn: ((exe: string) => {
        spawnedPaths.push(exe);
        const child = fakeHelperChild();
        children.push(child);
        return child;
      }) as any,
    });

    try {
      supervisor.start();
      await new Promise((r) => setTimeout(r, 80));
      expect(children.length).toBe(1);

      // A rebuilt bundled helper must be staged by a plain user restart, without a plugin reload.
      writeFileSync(join(pluginRoot, "bin", binName), "fake-helper-exe-v2");
      children[0].exitCode = 4;
      children[0].emit("exit", 4, null);
      await new Promise((r) => setTimeout(r, 80));
      expect(children.length).toBe(2);
      expect(spawnedPaths[1]).not.toBe(spawnedPaths[0]);
      expect(readFileSync(spawnedPaths[1], "utf8")).toBe("fake-helper-exe-v2");
      expect(supervisor.isRunning()).toBe(true);

      children[1].exitCode = 0;
      children[1].emit("exit", 0, null);
      await new Promise((r) => setTimeout(r, 80));
      expect(children.length).toBe(2);
      expect(supervisor.isRunning()).toBe(false);
    } finally {
      supervisor.stop();
      rmSync(tmp, { recursive: true, force: true });
    }
  });
});

describe("HelperSupervisor quick-action patches", () => {
  test("applies options-patch lines from helper stdout into plugins.json and config.json", async () => {
    const tmp = mkdtempSync(join(tmpdir(), "perch-supervisor-"));
    const pluginRoot = join(tmp, "plugin");
    const stateDir = join(tmp, "state");
    const magpieDir = join(tmp, "magpie");
    mkdirSync(join(pluginRoot, "bin"), { recursive: true });
    mkdirSync(magpieDir, { recursive: true });
    const binName = helperBinaryName()!;
    writeFileSync(join(pluginRoot, "bin", binName), "fake-helper-exe");
    const pluginsPath = join(magpieDir, "plugins.json");
    writeFileSync(pluginsPath, JSON.stringify({
      plugins: [{
        spec: pluginRoot,
        options: { style: "glass", accountsFollow: true, hiddenAccounts: [], accountOrder: [] },
      }],
    }));

    const child: any = new EventEmitter();
    child.stdin = new PassThrough();
    child.stdout = new PassThrough();
    child.stderr = new PassThrough();
    child.exitCode = null;
    child.killed = false;
    child.kill = () => {
      child.killed = true;
    };

    const env = { XDG_CONFIG_HOME: tmp, MAGPIE_PERCH_STATE_DIR: stateDir } as NodeJS.ProcessEnv;
    const supervisor = new HelperSupervisor({
      pluginRoot,
      env,
      startupDelayMs: 0,
      pollIntervalMs: 60_000,
      spawnFn: (() => child) as any,
    });

    try {
      supervisor.start();
      await new Promise((r) => setTimeout(r, 80));

      const patch = {
        accountsFollow: false,
        opacity: 0.45,
        hiddenAccounts: ["openrouter/demo-1"],
        accountOrder: ["cursor/demo-1", "codex/demo-1"],
        updatedAt: 777000,
      };
      child.stdout.write(JSON.stringify({ type: "options-patch", patch }) + "\n");
      await new Promise((r) => setTimeout(r, 30));

      const savedPlugins = JSON.parse(readFileSync(pluginsPath, "utf8"));
      const opts = savedPlugins.plugins[0].options;
      expect(opts.accountsFollow).toBe(false);
      expect(opts.opacity).toBe(0.45);
      expect(opts.hiddenAccounts).toEqual(["openrouter/demo-1"]);
      expect(opts.accountOrder).toEqual(["cursor/demo-1", "codex/demo-1"]);

      const helperCfg = JSON.parse(readFileSync(join(stateDir, "config.json"), "utf8"));
      expect(helperCfg.accountsFollow).toBe(false);
      expect(helperCfg.opacity).toBe(0.45);
      expect(helperCfg.hiddenAccounts).toEqual(["openrouter/demo-1"]);
      expect(helperCfg.accountOrder).toEqual(["cursor/demo-1", "codex/demo-1"]);
      expect(helperCfg.providerIconMode).toBe("logo");
    } finally {
      supervisor.stop();
      rmSync(tmp, { recursive: true, force: true });
    }
  });
});

describe("5-language i18n coverage (en / zh / zh-TW / ja / ko)", () => {
  const ROOT = join(import.meta.dir, "..");
  const LOCALES = ["en", "zh", "zh-TW", "ja", "ko"] as const;

  test("package.json metadata and READMEs cover all 5 languages", () => {
    const pkg = JSON.parse(readFileSync(join(ROOT, "package.json"), "utf8"));
    for (const loc of LOCALES) {
      expect(typeof pkg.magpie.summary[loc]).toBe("string");
      expect(pkg.magpie.summary[loc].trim().length).toBeGreaterThan(10);
      expect(typeof pkg.magpie.page.titles[loc]).toBe("string");
      expect(pkg.magpie.page.titles[loc].trim().length).toBeGreaterThan(3);
    }
    for (const file of ["README.md", "README.zh-TW.md", "README.en.md", "README.ja.md", "README.ko.md"]) {
      expect(existsSync(join(ROOT, file))).toBe(true);
    }
  });

  test("page/i18n.js normalizes all 5 locales and covers every settings page key", () => {
    const i18nSrc = readFileSync(join(ROOT, "page", "i18n.js"), "utf8");
    const fakeGlobal: Record<string, any> = {};
    new Function("globalThis", i18nSrc)(fakeGlobal);
    const i18n = fakeGlobal.PerchI18n;
    expect(i18n).toBeDefined();
    expect(i18n.locales).toEqual(["en", "zh", "zh-TW", "ja", "ko"]);

    expect(i18n.normalize("en-US")).toBe("en");
    expect(i18n.normalize("zh-CN")).toBe("zh");
    expect(i18n.normalize("zh-Hans")).toBe("zh");
    expect(i18n.normalize("zh-TW")).toBe("zh-TW");
    expect(i18n.normalize("zh-HK")).toBe("zh-TW");
    expect(i18n.normalize("zh-Hant")).toBe("zh-TW");
    expect(i18n.normalize("ja-JP")).toBe("ja");
    expect(i18n.normalize("ko-KR")).toBe("ko");

    const html = readFileSync(join(ROOT, "page", "index.html"), "utf8");
    const js = readFileSync(join(ROOT, "page", "app.js"), "utf8");
    const decode = (s: string) =>
      s.replace(/&quot;/g, '"').replace(/&amp;/g, "&").replace(/&lt;/g, "<").replace(/&gt;/g, ">");
    const keys = new Set<string>();
    for (const attr of ["data-i18n", "data-i18n-placeholder", "data-i18n-aria-label", "data-default"]) {
      const re = new RegExp(attr + '="([^"]+)"', "g");
      let m: RegExpExecArray | null;
      while ((m = re.exec(html)) !== null) {
        const v = decode(m[1]);
        if (attr === "data-default" && /^[0-9.]+(%|px)$/.test(v)) continue;
        keys.add(v);
      }
    }
    for (const re of [/\bt\(\s*("(?:\\.|[^"\\])*")\s*\)/g, /setStatus\(\s*("(?:\\.|[^"\\])*")/g]) {
      let m: RegExpExecArray | null;
      while ((m = re.exec(js)) !== null) keys.add(JSON.parse(m[1]));
    }
    expect(keys.size).toBeGreaterThan(100);

    for (const loc of ["zh", "zh-TW", "ja", "ko"] as const) {
      const dict = i18n.dicts[loc];
      expect(dict).toBeDefined();
      const missing: string[] = [];
      for (const k of keys) {
        if (typeof dict[k] !== "string" || dict[k].trim() === "") missing.push(k);
      }
      expect(missing).toEqual([]);
    }
  });
});
