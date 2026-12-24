import { createHash } from "node:crypto";
import {
  chmodSync,
  existsSync,
  mkdirSync,
  readFileSync,
  writeFileSync,
} from "node:fs";
import { join } from "node:path";
import { helperBinaryName } from "./paths.ts";

export const HELPER_RELEASE_REPO = "Shirolin/magpie-perch";

export type FetchLike = (url: string) => Promise<{
  ok: boolean;
  status: number;
  arrayBuffer: () => Promise<ArrayBuffer>;
  text: () => Promise<string>;
}>;

export function helperReleaseBase(version: string): string {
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

function cachedHelperPath(stateDir: string, name: string): string {
  return join(stateDir, "bin", "release", name);
}

export async function ensureDownloadedHelper(opts: {
  stateDir: string;
  version: string;
  platform?: NodeJS.Platform;
  arch?: string;
  fetchFn?: FetchLike;
}): Promise<string> {
  const platform = opts.platform ?? process.platform;
  const name = helperBinaryName(platform, opts.arch ?? process.arch);
  if (!name) {
    throw new Error(`unsupported helper platform ${platform}`);
  }
  const dest = cachedHelperPath(opts.stateDir, name);
  const fetchFn = opts.fetchFn ?? (fetch as FetchLike);
  const base = helperReleaseBase(opts.version);
  const sumsRes = await fetchFn(`${base}/SHA256SUMS`);
  if (!sumsRes.ok) {
    throw new Error(`SHA256SUMS download failed (${sumsRes.status})`);
  }
  const expected = parseSha256Sums(await sumsRes.text()).get(name);
  if (!expected) {
    throw new Error(`SHA256SUMS has no entry for ${name}`);
  }
  if (existsSync(dest) && sha256File(dest) === expected) {
    if (platform !== "win32") chmodSync(dest, 0o755);
    return dest;
  }

  const binRes = await fetchFn(`${base}/${name}`);
  if (!binRes.ok) {
    throw new Error(`${name} download failed (${binRes.status})`);
  }
  const bytes = Buffer.from(await binRes.arrayBuffer());
  const actual = createHash("sha256").update(bytes).digest("hex");
  if (actual !== expected) {
    throw new Error(`${name} SHA-256 mismatch`);
  }
  mkdirSync(join(opts.stateDir, "bin", "release"), { recursive: true });
  writeFileSync(dest, bytes);
  if (platform !== "win32") chmodSync(dest, 0o755);
  return dest;
}
