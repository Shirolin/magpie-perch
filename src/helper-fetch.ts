import { createHash } from "node:crypto";
import {
  chmodSync,
  existsSync,
  mkdirSync,
  readdirSync,
  readFileSync,
  renameSync,
  rmSync,
  statSync,
  writeFileSync,
} from "node:fs";
import { dirname, join, resolve } from "node:path";
import { helperBinaryName } from "./paths.ts";

export const HELPER_RELEASE_REPO = "Shirolin/magpie-perch";
const SUMS_TIMEOUT_MS = 15_000;
const BINARY_TIMEOUT_MS = 60_000;

export type FetchLike = (
  url: string,
  init?: { signal?: AbortSignal },
) => Promise<{
  ok: boolean;
  status: number;
  arrayBuffer: () => Promise<ArrayBuffer>;
  text: () => Promise<string>;
}>;

export function helperReleaseBase(
  version: string,
  env: NodeJS.ProcessEnv = process.env,
): string {
  const override = String(env.MAGPIE_PERCH_RELEASE_BASE || "").trim().replace(/\/+$/, "");
  if (override) {
    return `${override}/v${version}`;
  }
  return `https://github.com/${HELPER_RELEASE_REPO}/releases/download/v${version}`;
}

export function parseSha256Sums(text: string): Map<string, string> {
  const out = new Map<string, string>();
  for (const raw of text.split(/\r?\n/)) {
    const line = raw.trim();
    if (!line || line.startsWith("#")) continue;
    const match = line.match(/^([0-9a-fA-F]{64})\s+\*?(.+)$/);
    if (!match) continue;
    out.set(match[2].trim(), match[1].toLowerCase());
  }
  return out;
}

export function sha256File(path: string): string {
  return createHash("sha256").update(readFileSync(path)).digest("hex");
}

export function releaseCacheDir(stateDir: string): string {
  return join(stateDir, "bin", "release");
}

export function isCachedReleaseHelper(path: string, stateDir: string): boolean {
  const relDir = resolve(releaseCacheDir(stateDir));
  const resolved = resolve(path);
  return resolved.startsWith(`${relDir}/`) || resolved.startsWith(`${relDir}\\`);
}

function cachedHelperPath(stateDir: string, version: string, name: string): string {
  return join(releaseCacheDir(stateDir), `v${version}`, name);
}

function timeoutInit(ms: number): { signal?: AbortSignal } | undefined {
  if (typeof AbortSignal !== "undefined" && typeof AbortSignal.timeout === "function") {
    return { signal: AbortSignal.timeout(ms) };
  }
  return undefined;
}

function cleanupOldReleaseVersions(stateDir: string, keepDirName: string): void {
  const root = releaseCacheDir(stateDir);
  try {
    for (const entry of readdirSync(root)) {
      if (entry === keepDirName) continue;
      try {
        rmSync(join(root, entry), { recursive: true, force: true });
      } catch {
        /* old instance may still hold handle */
      }
    }
  } catch {
    /* ignore */
  }
}

export async function ensureDownloadedHelper(opts: {
  stateDir: string;
  version: string;
  platform?: NodeJS.Platform;
  arch?: string;
  env?: NodeJS.ProcessEnv;
  fetchFn?: FetchLike;
}): Promise<string> {
  const platform = opts.platform ?? process.platform;
  const name = helperBinaryName(platform, opts.arch ?? process.arch);
  if (!name) {
    throw new Error(`unsupported helper platform ${platform}`);
  }
  const versionDir = `v${opts.version}`;
  const dest = cachedHelperPath(opts.stateDir, opts.version, name);
  if (existsSync(dest)) {
    try {
      if (statSync(dest).size > 0) {
        if (platform !== "win32") chmodSync(dest, 0o755);
        return dest;
      }
    } catch {
      /* re-download if unreadable */
    }
  }

  const fetchFn = opts.fetchFn ?? (fetch as FetchLike);
  const base = helperReleaseBase(opts.version, opts.env);
  const sumsRes = await fetchFn(`${base}/SHA256SUMS`, timeoutInit(SUMS_TIMEOUT_MS));
  if (!sumsRes.ok) {
    throw new Error(`SHA256SUMS download failed (${sumsRes.status})`);
  }
  const expected = parseSha256Sums(await sumsRes.text()).get(name);
  if (!expected) {
    throw new Error(`SHA256SUMS has no entry for ${name}`);
  }

  const binRes = await fetchFn(`${base}/${name}`, timeoutInit(BINARY_TIMEOUT_MS));
  if (!binRes.ok) {
    throw new Error(`${name} download failed (${binRes.status})`);
  }
  const bytes = Buffer.from(await binRes.arrayBuffer());
  const actual = createHash("sha256").update(bytes).digest("hex");
  if (actual !== expected) {
    throw new Error(`${name} SHA-256 mismatch`);
  }

  mkdirSync(dirname(dest), { recursive: true });
  const tmp = `${dest}.${process.pid}.tmp`;
  try {
    writeFileSync(tmp, bytes);
    if (platform !== "win32") chmodSync(tmp, 0o755);
    renameSync(tmp, dest);
  } catch (err) {
    try {
      rmSync(tmp, { force: true });
    } catch {
      /* ignore */
    }
    throw err;
  }

  cleanupOldReleaseVersions(opts.stateDir, versionDir);
  return dest;
}
