import { existsSync } from "node:fs";
import { homedir } from "node:os";
import { dirname, join, resolve } from "node:path";
import { fileURLToPath } from "node:url";

export const PACKAGE_NAME = "magpie-perch";

export function getPluginRoot(): string {
  return resolve(dirname(fileURLToPath(import.meta.url)), "..");
}

export function resolveHomeDir(env: NodeJS.ProcessEnv = process.env): string {
  const candidate = (env.HOME || env.USERPROFILE || "").trim();
  return candidate ? resolve(candidate) : homedir();
}

export function resolveMagpieConfigDir(env: NodeJS.ProcessEnv = process.env): string {
  const xdg = (env.XDG_CONFIG_HOME || "").trim();
  if (xdg) {
    return join(resolve(xdg), "magpie");
  }
  return join(resolveHomeDir(env), ".config", "magpie");
}

/**
 * Resolves the helper's persistent state directory outside the plugin package directory,
 * while staying isolated when running Magpie under a sandboxed HOME / XDG_CONFIG_HOME.
 */
export function resolveStateDir(env: NodeJS.ProcessEnv = process.env): string {
  const explicit = (env.MAGPIE_PERCH_STATE_DIR || "").trim();
  if (explicit) {
    return resolve(explicit);
  }
  const xdg = (env.XDG_CONFIG_HOME || "").trim();
  if (xdg) {
    return join(resolve(xdg), PACKAGE_NAME);
  }
  const home = resolveHomeDir(env);
  const localAppData = (env.LOCALAPPDATA || "").trim();
  if (localAppData) {
    const normLocal = resolve(localAppData).toLowerCase();
    const normHome = home.toLowerCase();
    if (normLocal.startsWith(normHome)) {
      return join(resolve(localAppData), PACKAGE_NAME);
    }
  }
  return join(home, ".config", PACKAGE_NAME);
}

export function helperNodeArch(arch: string = process.arch): "arm64" | "x64" {
  return arch === "arm64" ? "arm64" : "x64";
}

export function helperBinaryName(
  platform: NodeJS.Platform = process.platform,
  arch: string = process.arch,
): string | null {
  if (platform !== "win32" && platform !== "darwin" && platform !== "linux") {
    return null;
  }
  const ext = platform === "win32" ? ".exe" : "";
  return `magpie-perch-${platform}-${helperNodeArch(arch)}${ext}`;
}

export function resolveBundledHelperPath(
  pluginRoot: string = getPluginRoot(),
  platform: NodeJS.Platform = process.platform,
  arch: string = process.arch,
): string | null {
  const exact = helperBinaryName(platform, arch);
  if (!exact) {
    return null;
  }
  const fallback = helperBinaryName(platform, "x64");
  const candidates = [exact];
  if (fallback && fallback !== exact) {
    candidates.push(fallback);
  }
  for (const name of candidates) {
    const p = join(pluginRoot, "bin", name);
    if (existsSync(p)) {
      return p;
    }
  }
  return null;
}
