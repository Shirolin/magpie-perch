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

export type PercentMode = "follow" | "remaining" | "used";
export type PositionPreset = "free" | "top-right" | "top-left" | "bottom-right" | "bottom-left";
export type AlertMode = "off" | "follow" | "warn" | "critical";

export const POSITION_PRESETS: readonly PositionPreset[] = [
  "free",
  "top-right",
  "top-left",
  "bottom-right",
  "bottom-left",
];
export const ALERT_MODES: readonly AlertMode[] = ["off", "follow", "warn", "critical"];
export const PERCENT_MODES: readonly PercentMode[] = ["follow", "remaining", "used"];

export interface PluginOptions {
  style?: "glass" | "numbers";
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
  alwaysOnTop?: boolean;
  startHidden?: boolean;
  positionPreset?: PositionPreset;
  alertMode?: AlertMode;
  accountsFollow?: boolean;
  knownAccounts?: KnownAccount[];
  updatedAt?: number;
  [key: string]: unknown;
}

export interface HelperConfig {
  style: "glass" | "numbers";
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
  alwaysOnTop: boolean;
  startHidden: boolean;
  positionPreset: PositionPreset;
  alertMode: AlertMode;
  accountsFollow: boolean;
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
  const style = options.style === "numbers" ? "numbers" : "glass";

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
  const alwaysOnTop = options.alwaysOnTop !== false;
  const startHidden = options.startHidden === true;
  const positionPreset: PositionPreset = POSITION_PRESETS.includes(options.positionPreset as PositionPreset)
    ? (options.positionPreset as PositionPreset)
    : "free";
  const alertMode: AlertMode = ALERT_MODES.includes(options.alertMode as AlertMode)
    ? (options.alertMode as AlertMode)
    : "follow";
  const accountsFollow = options.accountsFollow === true;

  return {
    style,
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
    alwaysOnTop,
    startHidden,
    positionPreset,
    alertMode,
    accountsFollow,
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
