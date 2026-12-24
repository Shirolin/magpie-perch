import {
  mkdirSync,
  readFileSync,
  realpathSync,
  renameSync,
  rmSync,
  writeFileSync,
} from "node:fs";
import { basename, dirname, join, resolve } from "node:path";
import { PACKAGE_NAME, resolveMagpieConfigDir } from "./paths.ts";

export interface KnownAccount {
  pin: string;
  provider: string;
  name: string;
  plan?: string;
  kind: string;
}

export type ThemeMode = "follow" | "light" | "dark";
export type HudStyle = "glass" | "rings" | "numbers" | "tabs";
export type BarColorMode = "status" | "provider";
export type PercentMode = "follow" | "remaining" | "used";
export type PositionPreset = "free" | "top-right" | "top-left" | "bottom-right" | "bottom-left";
export type AlertMode = "off" | "follow" | "warn" | "critical";
export type ProviderIconMode = "logo" | "monogram" | "dot" | "off";
export type NotchShow = "show" | "hover" | "hide";
export type NotchEdge = "right" | "left" | "top" | "bottom";
export type DisplaySurface = "hud" | "notch" | "taskbar";
export type TaskbarMode = "off" | "left" | "right";
export type NotchWeeklyRing = "off" | "inside" | "outside";
export type NotchColorTransition = "hard_step" | "ramp";
export type NotchAA = "off" | "subpixel" | "vector" | "ssaa" | "ssaa8x" | "ultra";

export interface ProviderLogo {
  src: string;
  mono?: boolean;
}

export const THEME_MODES: readonly ThemeMode[] = ["follow", "light", "dark"];
export const HUD_STYLES: readonly HudStyle[] = ["glass", "rings", "numbers", "tabs"];
export const BAR_COLOR_MODES: readonly BarColorMode[] = ["status", "provider"];
export const POSITION_PRESETS: readonly PositionPreset[] = [
  "free",
  "top-right",
  "top-left",
  "bottom-right",
  "bottom-left",
];
export const ALERT_MODES: readonly AlertMode[] = ["off", "follow", "warn", "critical"];
export const PERCENT_MODES: readonly PercentMode[] = ["follow", "remaining", "used"];
export const PROVIDER_ICON_MODES: readonly ProviderIconMode[] = ["logo", "monogram", "dot", "off"];
export const NOTCH_SHOWS: readonly NotchShow[] = ["show", "hover", "hide"];
export const NOTCH_EDGES: readonly NotchEdge[] = ["right", "left", "top", "bottom"];
export const DISPLAY_SURFACES: readonly DisplaySurface[] = ["hud", "notch", "taskbar"];
export const TASKBAR_MODES: readonly TaskbarMode[] = ["off", "left", "right"];

const MAX_ICON_SRC_CHARS = 256 << 10;
const MAX_LOGO_BYTES = 256 << 10;
const MAX_LOGO_COUNT = 32;

export function sanitizeProviderLogos(raw: unknown): Record<string, ProviderLogo> {
  const out: Record<string, ProviderLogo> = {};
  if (!raw || typeof raw !== "object" || Array.isArray(raw)) return out;
  const entries = Object.entries(raw as Record<string, unknown>);
  entries.sort(([a], [b]) => a.localeCompare(b));
  let used = 0;
  for (const [rawKey, value] of entries) {
    if (Object.keys(out).length >= MAX_LOGO_COUNT) break;
    const key = rawKey.trim().toLowerCase();
    if (!key || !/^[a-z0-9._-]+$/.test(key)) continue;
    if (!value || typeof value !== "object") continue;
    const src = (value as { src?: unknown }).src;
    if (typeof src !== "string" || !/^data:image\/(svg\+xml|png|jpeg|gif|x-icon|vnd\.microsoft\.icon);base64,/.test(src)) continue;
    if (src.length > MAX_ICON_SRC_CHARS || used + src.length > MAX_LOGO_BYTES) continue;
    const logo: ProviderLogo = { src };
    if ((value as { mono?: unknown }).mono === true) logo.mono = true;
    out[key] = logo;
    used += src.length;
  }
  return out;
}

export interface PluginOptions {
  theme?: ThemeMode;
  style?: HudStyle;
  barColorMode?: BarColorMode;
  opacity?: number;
  refreshIntervalSec?: number;
  warnThresholdPct?: number;
  port?: number;
  hiddenAccounts?: string[];
  accountOrder?: string[];
  percentMode?: PercentMode;
  showHeader?: boolean;
  showResetCountdown?: boolean;
  showPlanBadge?: boolean;
  showPaceMarks?: boolean;
  showSparkline?: boolean;
  alwaysOnTop?: boolean;
  startHidden?: boolean;
  positionPreset?: PositionPreset;
  alertMode?: AlertMode;
  accountsFollow?: boolean;
  providerIconMode?: ProviderIconMode;
  providerLogos?: Record<string, ProviderLogo>;
  notchShow?: NotchShow;
  notchSlots?: string[];
  notchEdge?: NotchEdge;
  surface?: DisplaySurface;
  taskbarMode?: TaskbarMode;
  notchRecentreAt?: number;
  notchWeeklyRing?: NotchWeeklyRing;
  notchWeeklyRingDashed?: boolean;
  notchAdaptiveOff?: boolean;
  notchAA?: NotchAA;
  notchColorTransition?: NotchColorTransition;
  notchWatchPct?: number;
  notchCriticalPct?: number;
  notchResetAlerts?: boolean;
  notchResetSound?: boolean;
  notchScale?: number;
  notchBorderWidth?: number;
  notchBorderOpacity?: number;
  notchBorderColor?: string;
  knownAccounts?: KnownAccount[];
  helperError?: string;
  updatedAt?: number;
  [key: string]: unknown;
}

export interface HelperConfig {
  theme: ThemeMode;
  style: HudStyle;
  barColorMode: BarColorMode;
  opacity: number;
  refreshIntervalSec: number;
  warnThresholdPct: number;
  port: number;
  hiddenAccounts: string[];
  accountOrder: string[];
  percentMode: PercentMode;
  showHeader: boolean;
  showResetCountdown: boolean;
  showPlanBadge: boolean;
  showPaceMarks: boolean;
  showSparkline: boolean;
  alwaysOnTop: boolean;
  startHidden: boolean;
  positionPreset: PositionPreset;
  alertMode: AlertMode;
  accountsFollow: boolean;
  providerIconMode: ProviderIconMode;
  providerLogos: Record<string, ProviderLogo>;
  notchShow: NotchShow;
  notchSlots: string[];
  notchEdge: NotchEdge;
  surface: DisplaySurface;
  taskbarMode: TaskbarMode;
  notchRecentreAt: number;
  notchWeeklyRing: NotchWeeklyRing;
  notchWeeklyRingDashed: boolean;
  notchAdaptiveOff: boolean;
  notchAA: NotchAA;
  notchColorTransition: NotchColorTransition;
  notchWatchPct: number;
  notchCriticalPct: number;
  notchResetAlerts: boolean;
  notchResetSound: boolean;
  notchScale: number;
  notchBorderWidth: number;
  notchBorderOpacity: number;
  notchBorderColor: string;
  updatedAt: number;
}

export type PluginLifecycleState = "on" | "off" | "absent" | "unknown";

export interface PluginEntrySnapshot {
  state: PluginLifecycleState;
  options: PluginOptions;
}

function normPath(p: string): string {
  let out: string;
  try {
    out = realpathSync(p);
  } catch {
    out = resolve(p);
  }
  return process.platform === "win32" ? out.toLowerCase() : out;
}

function readPackageNameAt(dir: string): string {
  try {
    const raw = JSON.parse(readFileSync(join(dir, "package.json"), "utf8"));
    return typeof raw?.name === "string" ? raw.name : "";
  } catch {
    return "";
  }
}

export function matchesPluginSpec(
  spec: unknown,
  pluginRoot: string,
  env: NodeJS.ProcessEnv = process.env,
): boolean {
  if (typeof spec !== "string" || !spec.trim()) return false;
  let value = spec.trim();

  if (value === PACKAGE_NAME || value === `npm:${PACKAGE_NAME}`) return true;
  if (value.startsWith(`${PACKAGE_NAME}@`)) return true;
  if (value.startsWith("npm:")) {
    const stripped = value.slice(4).replace(/@[^@/]+$/, "");
    if (stripped === PACKAGE_NAME) return true;
  }
  if (value.startsWith("github:")) {
    const tail = value.slice("github:".length).replace(/^\/+/, "").split("#")[0].split("/").pop() || "";
    const clean = tail.replace(/\.git$/i, "");
    return clean === PACKAGE_NAME || clean === basename(pluginRoot);
  }
  if (/^https?:\/\//i.test(value)) return false;

  const candidates = value.startsWith("file:") ? [value.slice(5), value] : [value];
  const here = normPath(pluginRoot);
  const magpiePluginsDir = join(resolveMagpieConfigDir(env), "plugins");

  for (const c of candidates) {
    for (const base of [process.cwd(), magpiePluginsDir, pluginRoot]) {
      const target = normPath(resolve(base, c));
      if (target === here || readPackageNameAt(target) === PACKAGE_NAME) {
        return true;
      }
    }
  }
  return false;
}

export function readPluginEntry(
  pluginRoot: string,
  env: NodeJS.ProcessEnv = process.env,
): PluginEntrySnapshot {
  const pluginsFile = join(resolveMagpieConfigDir(env), "plugins.json");
  let raw: string;
  try {
    raw = readFileSync(pluginsFile, "utf8");
  } catch {
    return { state: "unknown", options: {} };
  }

  let parsed: { plugins?: Array<{ spec?: unknown; off?: boolean; options?: PluginOptions }> };
  try {
    parsed = JSON.parse(raw);
  } catch {
    return { state: "unknown", options: {} };
  }

  if (!Array.isArray(parsed?.plugins)) {
    return { state: "unknown", options: {} };
  }

  const matched = parsed.plugins.filter((entry) => matchesPluginSpec(entry?.spec, pluginRoot, env));
  if (matched.length === 0) {
    return { state: "absent", options: {} };
  }

  const here = normPath(pluginRoot);
  const exact = matched.filter((entry) => {
    if (typeof entry?.spec !== "string") return false;
    const rawSpec = entry.spec.startsWith("file:") ? entry.spec.slice(5) : entry.spec;
    return normPath(resolve(rawSpec)) === here;
  });
  const chosen = exact.length > 0 ? exact : matched;
  const active = chosen.find((e) => e?.off !== true);
  if (!active) {
    return { state: "off", options: (chosen[0]?.options && typeof chosen[0].options === "object") ? chosen[0].options : {} };
  }
  return {
    state: "on",
    options: (active.options && typeof active.options === "object") ? active.options : {},
  };
}

export function normalizeHelperConfig(options: PluginOptions = {}, fallbackUpdatedAt = 0): HelperConfig {
  const rawStyle = typeof options.style === "string" ? options.style.trim().toLowerCase() : "";
  const style: HudStyle =
    rawStyle === "numbers" || rawStyle === "minimal"
      ? "numbers"
      : rawStyle === "rings" || rawStyle === "ring"
        ? "rings"
        : rawStyle === "tabs" || rawStyle === "tab" || rawStyle === "codex"
          ? "tabs"
          : "glass";
  const rawTheme = typeof options.theme === "string" ? options.theme.trim().toLowerCase() : "";
  const theme: ThemeMode = THEME_MODES.includes(rawTheme as ThemeMode) ? (rawTheme as ThemeMode) : "follow";
  const rawBarColor = typeof options.barColorMode === "string" ? options.barColorMode.trim().toLowerCase() : "";
  const barColorMode: BarColorMode = rawBarColor === "provider" || rawBarColor === "brand" ? "provider" : "status";

  let opacity = Number(options.opacity);
  if (!Number.isFinite(opacity) || opacity <= 0) opacity = 0.85;
  opacity = Math.max(0.3, Math.min(1.0, Math.round(opacity * 100) / 100));

  let refreshIntervalSec = Number(options.refreshIntervalSec);
  if (!Number.isFinite(refreshIntervalSec) || refreshIntervalSec <= 0) {
    refreshIntervalSec = 0; // 0 = follow Magpie's trayUsageEvery
  } else {
    refreshIntervalSec = Math.max(10, Math.min(300, Math.round(refreshIntervalSec)));
  }

  let warnThresholdPct = Number(options.warnThresholdPct);
  if (!Number.isFinite(warnThresholdPct) || warnThresholdPct <= 0) warnThresholdPct = 80;
  warnThresholdPct = Math.max(50, Math.min(99, Math.round(warnThresholdPct)));

  let port = Number(options.port);
  if (!Number.isInteger(port) || port < 0 || port >= 65536) port = 0;

  const hiddenAccounts = Array.isArray(options.hiddenAccounts)
    ? options.hiddenAccounts.filter((v): v is string => typeof v === "string" && v.trim().length > 0)
    : [];

  const accountOrder = Array.isArray(options.accountOrder)
    ? options.accountOrder.filter((v): v is string => typeof v === "string" && v.trim().length > 0)
    : [];

  const updatedAt =
    typeof options.updatedAt === "number" && Number.isFinite(options.updatedAt) && options.updatedAt > 0
      ? Math.floor(options.updatedAt)
      : fallbackUpdatedAt;

  const percentMode: PercentMode = PERCENT_MODES.includes(options.percentMode as PercentMode)
    ? (options.percentMode as PercentMode)
    : "follow";
  const showHeader = options.showHeader !== false;
  const showResetCountdown = options.showResetCountdown !== false;
  const showPlanBadge = options.showPlanBadge !== false;
  const showPaceMarks = options.showPaceMarks !== false;
  const showSparkline = options.showSparkline !== false;
  const alwaysOnTop = options.alwaysOnTop !== false;
  const startHidden = options.startHidden === true;
  const positionPreset: PositionPreset = POSITION_PRESETS.includes(options.positionPreset as PositionPreset)
    ? (options.positionPreset as PositionPreset)
    : "free";
  const alertMode: AlertMode = ALERT_MODES.includes(options.alertMode as AlertMode)
    ? (options.alertMode as AlertMode)
    : "follow";
  const accountsFollow = options.accountsFollow === true;
  const providerIconMode: ProviderIconMode = PROVIDER_ICON_MODES.includes(
    options.providerIconMode as ProviderIconMode,
  )
    ? (options.providerIconMode as ProviderIconMode)
    : "logo";
  const providerLogos = sanitizeProviderLogos(options.providerLogos);
  const rawNotchShow = typeof options.notchShow === "string" ? options.notchShow.trim().toLowerCase() : "";
  const notchShow: NotchShow =
    rawNotchShow === "show" || rawNotchShow === "always"
      ? "show"
      : rawNotchShow === "hide" || rawNotchShow === "hidden"
        ? "hide"
        : "hover";
  const notchSlots = Array.isArray(options.notchSlots)
    ? Array.from(
        new Set(
          options.notchSlots
            .filter((v): v is string => typeof v === "string")
            .map((v) => v.trim())
            .filter((v) => v.length > 0),
        ),
      )
    : [];
  const rawNotchEdge = typeof options.notchEdge === "string" ? options.notchEdge.trim().toLowerCase() : "";
  const notchEdge: NotchEdge = NOTCH_EDGES.includes(rawNotchEdge as NotchEdge)
    ? (rawNotchEdge as NotchEdge)
    : "right";
  const rawTaskbarMode = typeof options.taskbarMode === "string" ? options.taskbarMode.trim().toLowerCase() : "";
  const parsedTaskbarMode: TaskbarMode = TASKBAR_MODES.includes(rawTaskbarMode as TaskbarMode)
    ? (rawTaskbarMode as TaskbarMode)
    : "off";
  const rawSurface = typeof options.surface === "string" ? options.surface.trim().toLowerCase() : "";
  const surface: DisplaySurface = DISPLAY_SURFACES.includes(rawSurface as DisplaySurface)
    ? (rawSurface as DisplaySurface)
    : parsedTaskbarMode !== "off"
      ? "taskbar"
      : "hud";
  const taskbarMode: TaskbarMode =
    surface === "taskbar" && parsedTaskbarMode === "off" ? "left" : parsedTaskbarMode;
  let notchRecentreAt = Number(options.notchRecentreAt);
  if (!Number.isFinite(notchRecentreAt) || notchRecentreAt < 0) notchRecentreAt = 0;
  notchRecentreAt = Math.floor(notchRecentreAt);
  const rawWeekly = typeof options.notchWeeklyRing === "string" ? options.notchWeeklyRing.trim().toLowerCase() : "";
  const notchWeeklyRing: NotchWeeklyRing =
    rawWeekly === "off" || rawWeekly === "inside" || rawWeekly === "outside" ? rawWeekly : "outside";
  const notchWeeklyRingDashed = options.notchWeeklyRingDashed === true;
  const notchAdaptiveOff = options.notchAdaptiveOff === true;
  const rawAA = typeof options.notchAA === "string" ? options.notchAA.trim().toLowerCase() : "";
  const notchAA: NotchAA =
    rawAA === "off" || rawAA === "subpixel" || rawAA === "vector" || rawAA === "ssaa8x" || rawAA === "ultra"
      ? rawAA
      : "ssaa";
  const notchColorTransition: NotchColorTransition =
    typeof options.notchColorTransition === "string" && options.notchColorTransition.trim().toLowerCase() === "ramp"
      ? "ramp"
      : "hard_step";
  let notchWatchPct = Number(options.notchWatchPct);
  if (!Number.isFinite(notchWatchPct)) notchWatchPct = 0;
  notchWatchPct = Math.max(0, Math.min(95, Math.round(notchWatchPct)));
  let notchCriticalPct = Number(options.notchCriticalPct);
  if (!Number.isFinite(notchCriticalPct)) notchCriticalPct = 0;
  notchCriticalPct = Math.max(0, Math.min(100, Math.round(notchCriticalPct)));
  const notchResetAlerts = options.notchResetAlerts !== false;
  const notchResetSound = options.notchResetSound !== false;
  let notchScale = Number(options.notchScale);
  if (!Number.isFinite(notchScale) || notchScale <= 0) notchScale = 1;
  notchScale = Math.round(Math.max(0.5, Math.min(1.25, notchScale)) * 20) / 20;
  let notchBorderWidth = Number(options.notchBorderWidth);
  if (!Number.isFinite(notchBorderWidth)) notchBorderWidth = 2.5;
  notchBorderWidth = Math.round(Math.max(0, Math.min(3, notchBorderWidth)) * 100) / 100;
  let notchBorderOpacity = Number(options.notchBorderOpacity);
  if (!Number.isFinite(notchBorderOpacity)) notchBorderOpacity = 0.15;
  notchBorderOpacity = Math.round(Math.max(0, Math.min(1, notchBorderOpacity)) * 100) / 100;
  const rawBorderColor = typeof options.notchBorderColor === "string" ? options.notchBorderColor.trim().toLowerCase() : "";
  const notchBorderColor = /^#[0-9a-f]{6}$/.test(rawBorderColor) ? rawBorderColor : "#ffffff";

  return {
    theme,
    style,
    barColorMode,
    opacity,
    refreshIntervalSec,
    warnThresholdPct,
    port,
    hiddenAccounts,
    accountOrder,
    percentMode,
    showHeader,
    showResetCountdown,
    showPlanBadge,
    showPaceMarks,
    showSparkline,
    alwaysOnTop,
    startHidden,
    positionPreset,
    alertMode,
    accountsFollow,
    providerIconMode,
    providerLogos,
    notchShow,
    notchSlots,
    notchEdge,
    surface,
    taskbarMode,
    notchRecentreAt,
    notchWeeklyRing,
    notchWeeklyRingDashed,
    notchAdaptiveOff,
    notchAA,
    notchColorTransition,
    notchWatchPct,
    notchCriticalPct,
    notchResetAlerts,
    notchResetSound,
    notchScale,
    notchBorderWidth,
    notchBorderOpacity,
    notchBorderColor,
    updatedAt,
  };
}

export function writeJsonAtomic(filePath: string, payload: unknown): void {
  mkdirSync(dirname(filePath), { recursive: true });
  const content = JSON.stringify(payload, null, 2) + "\n";
  const tmpPath = `${filePath}.${process.pid}.tmp`;
  writeFileSync(tmpPath, content, { encoding: "utf8", mode: 0o600 });
  try {
    renameSync(tmpPath, filePath);
  } catch {
    try {
      rmSync(tmpPath, { force: true });
    } catch {
      /* ignore */
    }
    writeFileSync(filePath, content, { encoding: "utf8", mode: 0o600 });
  }
}

/**
 * Syncs sanitized accounts-index.json (written by the helper) into this plugin's
 * `options.knownAccounts` inside plugins.json ONLY when the account list changes,
 * enabling the sandboxed HTML settings page to render real account visibility toggles.
 */
export function syncKnownAccountsToPluginsJson(
  indexPath: string,
  pluginRoot: string,
  env: NodeJS.ProcessEnv = process.env,
): boolean {
  let indexRaw: string;
  try {
    indexRaw = readFileSync(indexPath, "utf8");
  } catch {
    return false;
  }

  let indexObj: { accounts?: KnownAccount[] };
  try {
    indexObj = JSON.parse(indexRaw);
  } catch {
    return false;
  }

  if (!Array.isArray(indexObj?.accounts)) return false;
  const sanitized: KnownAccount[] = indexObj.accounts
    .filter((a) => a && typeof a.pin === "string" && a.pin.trim().length > 0)
    .map((a) => ({
      pin: String(a.pin).trim(),
      provider: String(a.provider || "").trim(),
      name: String(a.name || a.provider || "").trim(),
      ...(a.plan ? { plan: String(a.plan).trim() } : {}),
      kind: String(a.kind || "subscription").trim(),
    }));

  const pluginsFile = join(resolveMagpieConfigDir(env), "plugins.json");
  let pluginsDoc: { plugins?: Array<{ spec?: unknown; off?: boolean; options?: PluginOptions }>; [k: string]: unknown };
  try {
    pluginsDoc = JSON.parse(readFileSync(pluginsFile, "utf8"));
  } catch {
    return false;
  }
  if (!Array.isArray(pluginsDoc?.plugins)) return false;

  const entry = pluginsDoc.plugins.find((e) => e?.off !== true && matchesPluginSpec(e?.spec, pluginRoot, env));
  if (!entry) return false;

  const existing = Array.isArray(entry.options?.knownAccounts) ? entry.options.knownAccounts : [];
  if (JSON.stringify(existing) === JSON.stringify(sanitized)) {
    return false;
  }

  entry.options = {
    ...(entry.options && typeof entry.options === "object" ? entry.options : {}),
    knownAccounts: sanitized,
  };
  writeJsonAtomic(pluginsFile, pluginsDoc);
  return true;
}

/**
 * Merges a quick-action patch emitted by the native helper into this plugin's options
 * inside plugins.json. Keeps the Bun supervisor as the single writer so the helper never
 * races Magpie's own plugins.json updates.
 */
export function patchPluginOptions(
  pluginRoot: string,
  patch: unknown,
  env: NodeJS.ProcessEnv = process.env,
): boolean {
  if (!patch || typeof patch !== "object" || Array.isArray(patch)) return false;
  const src = patch as Record<string, unknown>;
  const normalized = normalizeHelperConfig(src as PluginOptions);
  const clean: PluginOptions = {};
  if (typeof src.accountsFollow === "boolean") clean.accountsFollow = src.accountsFollow;
  if (Array.isArray(src.hiddenAccounts)) {
    clean.hiddenAccounts = src.hiddenAccounts.filter(
      (v): v is string => typeof v === "string" && v.trim().length > 0,
    );
  }
  if (Array.isArray(src.accountOrder)) {
    clean.accountOrder = src.accountOrder.filter(
      (v): v is string => typeof v === "string" && v.trim().length > 0,
    );
  }
  const has = (key: string) => Object.prototype.hasOwnProperty.call(src, key);
  if (has("theme")) clean.theme = normalized.theme;
  if (has("style")) clean.style = normalized.style;
  if (has("opacity")) clean.opacity = normalized.opacity;
  if (has("surface")) clean.surface = normalized.surface;
  if (has("taskbarMode")) clean.taskbarMode = normalized.taskbarMode;
  if (has("notchShow")) clean.notchShow = normalized.notchShow;
  if (has("notchEdge")) clean.notchEdge = normalized.notchEdge;
  if (has("notchScale")) clean.notchScale = normalized.notchScale;
  if (has("notchWeeklyRing")) clean.notchWeeklyRing = normalized.notchWeeklyRing;
  if (has("notchWeeklyRingDashed")) clean.notchWeeklyRingDashed = normalized.notchWeeklyRingDashed;
  if (has("notchAdaptiveOff")) clean.notchAdaptiveOff = normalized.notchAdaptiveOff;
  if (has("notchAA")) clean.notchAA = normalized.notchAA;
  if (has("notchColorTransition")) clean.notchColorTransition = normalized.notchColorTransition;
  if (has("notchWatchPct")) clean.notchWatchPct = normalized.notchWatchPct;
  if (has("notchCriticalPct")) clean.notchCriticalPct = normalized.notchCriticalPct;
  if (has("notchResetAlerts")) clean.notchResetAlerts = normalized.notchResetAlerts;
  if (has("notchResetSound")) clean.notchResetSound = normalized.notchResetSound;
  if (has("notchBorderWidth")) clean.notchBorderWidth = normalized.notchBorderWidth;
  if (has("notchBorderOpacity")) clean.notchBorderOpacity = normalized.notchBorderOpacity;
  if (has("notchBorderColor")) clean.notchBorderColor = normalized.notchBorderColor;
  if (typeof src.updatedAt === "number" && Number.isFinite(src.updatedAt) && src.updatedAt > 0) {
    clean.updatedAt = Math.floor(src.updatedAt);
  }
  if (Object.keys(clean).length === 0) return false;

  const pluginsFile = join(resolveMagpieConfigDir(env), "plugins.json");
  let pluginsDoc: { plugins?: Array<{ spec?: unknown; off?: boolean; options?: PluginOptions }>; [k: string]: unknown };
  try {
    pluginsDoc = JSON.parse(readFileSync(pluginsFile, "utf8"));
  } catch {
    return false;
  }
  if (!Array.isArray(pluginsDoc?.plugins)) return false;

  const entry = pluginsDoc.plugins.find((e) => e?.off !== true && matchesPluginSpec(e?.spec, pluginRoot, env));
  if (!entry) return false;

  const previous = entry.options && typeof entry.options === "object" ? entry.options : {};
  const next = { ...previous, ...clean };
  // updatedAt only records when settings changed. A patch that changes nothing else
  // must not rewrite plugins.json, because Magpie restarts the plugin host on that write.
  const before = { ...normalizeHelperConfig(previous), updatedAt: 0 };
  const after = { ...normalizeHelperConfig(next), updatedAt: 0 };
  if (JSON.stringify(before) === JSON.stringify(after)) {
    return false;
  }
  entry.options = next;
  writeJsonAtomic(pluginsFile, pluginsDoc);
  return true;
}

/**
 * Persists or clears a fatal helper startup diagnostic in plugins.json so the
 * sandboxed settings page can explain why no floating window appeared.
 * No-ops (zero disk writes) when the stored value is already up to date.
 */
export function syncHelperErrorToPluginsJson(
  errorMessage: string | null,
  pluginRoot: string,
  env: NodeJS.ProcessEnv = process.env,
): boolean {
  const next = typeof errorMessage === "string" ? errorMessage.trim().slice(0, 600) : "";
  const pluginsFile = join(resolveMagpieConfigDir(env), "plugins.json");
  let pluginsDoc: { plugins?: Array<{ spec?: unknown; off?: boolean; options?: PluginOptions }>; [k: string]: unknown };
  try {
    pluginsDoc = JSON.parse(readFileSync(pluginsFile, "utf8"));
  } catch {
    return false;
  }
  if (!Array.isArray(pluginsDoc?.plugins)) return false;

  const entry = pluginsDoc.plugins.find((e) => e?.off !== true && matchesPluginSpec(e?.spec, pluginRoot, env));
  if (!entry) return false;

  const previous = entry.options && typeof entry.options === "object" ? entry.options : {};
  const existing = typeof previous.helperError === "string" ? previous.helperError.trim() : "";
  if (existing === next) {
    return false;
  }

  const updated: PluginOptions = { ...previous };
  if (next) {
    updated.helperError = next;
  } else {
    delete updated.helperError;
  }
  entry.options = updated;
  writeJsonAtomic(pluginsFile, pluginsDoc);
  return true;
}
