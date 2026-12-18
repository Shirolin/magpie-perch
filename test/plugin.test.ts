import { describe, expect, test } from "bun:test";
import { existsSync, mkdirSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join, resolve } from "node:path";
import * as entryModule from "../index.ts";
import {
  matchesPluginSpec,
  normalizeHelperConfig,
  readPluginEntry,
  syncKnownAccountsToPluginsJson,
} from "../src/config-sync.ts";
import { RestartGuard, stageHelperBinary } from "../src/supervisor.ts";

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
      style: "numbers",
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
      alwaysOnTop: true,
      startHidden: false,
      positionPreset: "free",
      alertMode: "follow",
      accountsFollow: false,
      updatedAt: 12345,
    });

    const custom = normalizeHelperConfig({
      percentMode: "used",
      showHeader: false,
      showResetCountdown: false,
      showPlanBadge: false,
      alwaysOnTop: false,
      startHidden: true,
      positionPreset: "bottom-left",
      alertMode: "warn",
      accountsFollow: true,
    });
    expect(custom.percentMode).toBe("used");
    expect(custom.showHeader).toBe(false);
    expect(custom.showResetCountdown).toBe(false);
    expect(custom.showPlanBadge).toBe(false);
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
});
