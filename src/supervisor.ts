import { spawn, type ChildProcess } from "node:child_process";
import { createHash } from "node:crypto";
import {
  chmodSync,
  copyFileSync,
  existsSync,
  mkdirSync,
  readdirSync,
  readFileSync,
  rmSync,
} from "node:fs";
import { join } from "node:path";
import {
  normalizeHelperConfig,
  patchPluginOptions,
  readPluginEntry,
  syncHelperErrorToPluginsJson,
  syncKnownAccountsToPluginsJson,
  writeJsonAtomic,
  type HelperConfig,
  type PluginEntrySnapshot,
  type PluginOptions,
} from "./config-sync.ts";
import {
  ensureDownloadedHelper,
  isCachedReleaseHelper,
  type FetchLike,
} from "./helper-fetch.ts";
import {
  getPluginRoot,
  resolveBundledHelperPath,
  resolveStateDir,
} from "./paths.ts";

export interface BackoffPolicy {
  baseMs: number;
  maxMs: number;
  maxCrashesInWindow: number;
  windowMs: number;
  stableResetMs: number;
}

export const DEFAULT_BACKOFF: BackoffPolicy = {
  baseMs: 1000,
  maxMs: 30_000,
  maxCrashesInWindow: 5,
  windowMs: 60_000,
  stableResetMs: 60_000,
};

/**
 * Computes exponential restart backoff and stops restarting once crash storms exceed budget.
 */
export class RestartGuard {
  private crashes: number[] = [];
  private consecutive = 0;

  constructor(private readonly policy: BackoffPolicy = DEFAULT_BACKOFF) {}

  recordExit(nowMs: number, runDurationMs: number): number | null {
    if (runDurationMs >= this.policy.stableResetMs) {
      this.consecutive = 0;
      this.crashes = [];
    }
    const cutoff = nowMs - this.policy.windowMs;
    this.crashes = this.crashes.filter((t) => t >= cutoff);
    this.crashes.push(nowMs);
    if (this.crashes.length > this.policy.maxCrashesInWindow) {
      return null;
    }
    const delay = Math.min(this.policy.maxMs, this.policy.baseMs * (1 << Math.min(this.consecutive, 6)));
    this.consecutive++;
    return delay;
  }

  reset(): void {
    this.crashes = [];
    this.consecutive = 0;
  }
}

function stagedHelperName(hash: string, bundledPath: string): string {
  return bundledPath.toLowerCase().endsWith(".exe")
    ? `magpie-perch-${hash}.exe`
    : `magpie-perch-${hash}`;
}

function isStagedHelperName(file: string): boolean {
  return file.startsWith("magpie-perch-") && !file.includes(".tmp") && (file.endsWith(".exe") || !file.includes("."));
}

/**
 * Copies the bundled helper into the user state dir keyed by SHA-256 so running the
 * helper never locks files inside Magpie's plugin install directory during updates/removal.
 */
export function stageHelperBinary(bundledExe: string, stateDir: string): string {
  const hash = createHash("sha256").update(readFileSync(bundledExe)).digest("hex").slice(0, 12);
  const binCacheDir = join(stateDir, "bin");
  mkdirSync(binCacheDir, { recursive: true });
  const targetName = stagedHelperName(hash, bundledExe);
  const targetPath = join(binCacheDir, targetName);

  if (!existsSync(targetPath)) {
    const tmpPath = `${targetPath}.${process.pid}.tmp`;
    copyFileSync(bundledExe, tmpPath);
    try {
      rmSync(targetPath, { force: true });
    } catch {
      /* ignore */
    }
    copyFileSync(tmpPath, targetPath);
    rmSync(tmpPath, { force: true });
  }
  if (process.platform !== "win32") {
    try {
      chmodSync(targetPath, 0o755);
    } catch {
      /* ignore */
    }
  }

  // Best-effort cleanup of older staged binaries
  try {
    for (const file of readdirSync(binCacheDir)) {
      if (file !== targetName && isStagedHelperName(file)) {
        try {
          rmSync(join(binCacheDir, file), { force: true });
        } catch {
          /* old instance may still hold lock */
        }
      }
    }
  } catch {
    /* ignore */
  }

  return targetPath;
}

function readPluginVersion(pluginRoot: string): string {
  try {
    const pkg = JSON.parse(readFileSync(join(pluginRoot, "package.json"), "utf8")) as { version?: string };
    return typeof pkg.version === "string" ? pkg.version.trim() : "";
  } catch {
    return "";
  }
}

export function diagnoseFatalHelperExit(opts: {
  platform?: NodeJS.Platform;
  code: number | null;
  signal: NodeJS.Signals | null;
  runMs: number;
  stderr: string;
  exePath?: string;
}): string | null {
  const platform = opts.platform ?? process.platform;
  const err = opts.stderr.toLowerCase();
  if (platform === "linux") {
    if (/libgtk-4|gtk-4\.so/.test(err)) {
      return [
        "Missing GTK 4 runtime (libgtk-4.so.1). Install it and re-enable the plugin:",
        "Ubuntu/Debian: sudo apt install libgtk-4-1",
        "Fedora: sudo dnf install gtk4",
        "Arch: sudo pacman -S gtk4",
      ].join("\n");
    }
    if (/cannot open display|failed to initialize gtk|no display/.test(err)) {
      return "No X11/XWayland display found (DISPLAY is unavailable). Run inside a desktop session with X11 or XWayland.";
    }
  }
  if (platform === "darwin" && opts.signal === "SIGKILL" && opts.runMs < 3000) {
    const target = opts.exePath || "magpie-perch-darwin";
    return [
      "macOS blocked the helper binary (SIGKILL). If it was quarantined, run:",
      `xattr -d com.apple.quarantine "${target}"`,
      "or allow it in System Settings → Privacy & Security.",
    ].join("\n");
  }
  return null;
}

export interface SupervisorOptions {
  pluginRoot?: string;
  env?: NodeJS.ProcessEnv;
  initialOptions?: PluginOptions;
  startupDelayMs?: number;
  pollIntervalMs?: number;
  backoff?: BackoffPolicy;
  spawnFn?: typeof spawn;
  readEntryFn?: (root: string, env: NodeJS.ProcessEnv) => PluginEntrySnapshot;
  logFn?: (msg: string) => void;
  fetchFn?: FetchLike;
  ensureHelperFn?: (pluginRoot: string, stateDir: string) => Promise<string | null>;
}

export class HelperSupervisor {
  private readonly pluginRoot: string;
  private readonly env: NodeJS.ProcessEnv;
  private readonly stateDir: string;
  private readonly configPath: string;
  private readonly indexPath: string;
  private readonly startupDelayMs: number;
  private readonly pollIntervalMs: number;
  private readonly guard: RestartGuard;
  private readonly spawnFn: typeof spawn;
  private readonly readEntryFn: (root: string, env: NodeJS.ProcessEnv) => PluginEntrySnapshot;
  private readonly logFn: (msg: string) => void;
  private readonly fetchFn?: FetchLike;
  private readonly ensureHelperFn?: (pluginRoot: string, stateDir: string) => Promise<string | null>;

  private child: ChildProcess | null = null;
  private startedAt = 0;
  private stopped = false;
  private startTimer: ReturnType<typeof setTimeout> | null = null;
  private restartTimer: ReturnType<typeof setTimeout> | null = null;
  private stableTimer: ReturnType<typeof setTimeout> | null = null;
  private pollTimer: ReturnType<typeof setInterval> | null = null;
  private lastConfigJson = "";
  private stagedExe: string | null = null;
  private launching = false;

  constructor(opts: SupervisorOptions = {}) {
    this.pluginRoot = opts.pluginRoot ?? getPluginRoot();
    this.env = opts.env ?? process.env;
    this.stateDir = resolveStateDir(this.env);
    this.configPath = join(this.stateDir, "config.json");
    this.indexPath = join(this.stateDir, "accounts-index.json");
    this.startupDelayMs = opts.startupDelayMs ?? 400;
    this.pollIntervalMs = opts.pollIntervalMs ?? 1500;
    this.guard = new RestartGuard(opts.backoff ?? DEFAULT_BACKOFF);
    this.spawnFn = opts.spawnFn ?? spawn;
    this.readEntryFn = opts.readEntryFn ?? readPluginEntry;
    this.logFn = opts.logFn ?? ((m) => console.error(`[magpie-perch] ${m}`));
    this.fetchFn = opts.fetchFn;
    this.ensureHelperFn = opts.ensureHelperFn;

    if (opts.initialOptions) {
      this.writeConfigIfChanged(normalizeHelperConfig(opts.initialOptions, Date.now()));
    }
  }

  getStateDir(): string {
    return this.stateDir;
  }

  getConfigPath(): string {
    return this.configPath;
  }

  isRunning(): boolean {
    return this.child !== null && this.child.exitCode === null && !this.child.killed;
  }

  start(): void {
    if (this.stopped) return;
    void this.beginStart();
  }

  private async resolveHelperPath(): Promise<string | null> {
    if (this.ensureHelperFn) {
      return this.ensureHelperFn(this.pluginRoot, this.stateDir);
    }
    const bundled = resolveBundledHelperPath(this.pluginRoot);
    if (bundled) return bundled;
    const version = readPluginVersion(this.pluginRoot);
    if (!version) {
      this.logFn("package.json version missing; cannot download helper.");
      return null;
    }
    try {
      this.logFn(`Downloading helper for ${process.platform}/${process.arch} from GitHub Release v${version}…`);
      return await ensureDownloadedHelper({
        stateDir: this.stateDir,
        version,
        env: this.env,
        fetchFn: this.fetchFn,
      });
    } catch (err) {
      const msg = (err as Error).message;
      this.logFn(`Failed to download helper: ${msg}`);
      this.reportHelperError(
        `Failed to download helper for ${process.platform}/${process.arch} (v${version}): ${msg}. Check network/proxy access to GitHub Releases.`,
      );
      return null;
    }
  }

  private resolveLaunchBinary(resolved: string): string {
    if (isCachedReleaseHelper(resolved, this.stateDir)) {
      return resolved;
    }
    return stageHelperBinary(resolved, this.stateDir);
  }

  private reportHelperError(message: string): void {
    try {
      syncHelperErrorToPluginsJson(message, this.pluginRoot, this.env);
    } catch {
      /* best effort */
    }
  }

  private clearHelperError(): void {
    try {
      syncHelperErrorToPluginsJson(null, this.pluginRoot, this.env);
    } catch {
      /* best effort */
    }
  }

  private async beginStart(): Promise<void> {
    if (this.stopped) return;

    const bundled = await this.resolveHelperPath();
    if (this.stopped) return;
    if (!bundled) {
      this.logFn(`No helper binary found for ${process.platform}/${process.arch}; settings page remains active.`);
      return;
    }

    // Write initial config immediately from plugins.json if available
    const snap = this.readEntryFn(this.pluginRoot, this.env);
    if (snap.state === "off" || snap.state === "absent") {
      this.logFn(`Plugin state is "${snap.state}"; not launching helper.`);
      return;
    }
    this.writeConfigIfChanged(normalizeHelperConfig(snap.options, Date.now()));

    try {
      this.stagedExe = this.resolveLaunchBinary(bundled);
    } catch (err) {
      this.logFn(`Failed to stage helper binary: ${(err as Error).message}`);
      return;
    }

    // Delay spawn briefly so short-lived CLI hosts (`magpie quota`, `magpie plugin list`) exit before spawning a window.
    this.startTimer = setTimeout(() => {
      this.startTimer = null;
      if (this.stopped) return;
      this.launchHelper();
      this.startPollLoop();
    }, this.startupDelayMs);
    this.startTimer.unref?.();
  }

  private writeConfigIfChanged(cfg: HelperConfig): void {
    const comparable = JSON.stringify({ ...cfg, updatedAt: 0 });
    if (comparable === this.lastConfigJson) return;
    this.lastConfigJson = comparable;
    try {
      writeJsonAtomic(this.configPath, cfg);
    } catch (err) {
      this.logFn(`Failed to write config.json: ${(err as Error).message}`);
    }
  }

  private launchHelper(): void {
    void this.launchHelperAsync();
  }

  private async launchHelperAsync(): Promise<void> {
    if (this.launching) return;
    this.launching = true;
    try {
      await this.launchHelperLocked();
    } finally {
      this.launching = false;
    }
  }

  private async launchHelperLocked(): Promise<void> {
    // Re-stage on every launch so a rebuilt bundled helper is picked up by a plain helper restart.
    const bundled = await this.resolveHelperPath();
    if (bundled) {
      try {
        this.stagedExe = this.resolveLaunchBinary(bundled);
      } catch (err) {
        this.logFn(`Failed to stage helper binary: ${(err as Error).message}`);
      }
    }
    if (this.stopped || !this.stagedExe) return;
    if (this.isRunning()) return;

    const args = [
      "--state-dir",
      this.stateDir,
      "--config",
      this.configPath,
      "--stdin-eof-exit",
    ];

    const env = { ...this.env };
    if (process.platform === "linux" && !String(env.GDK_BACKEND || "").trim()) {
      env.GDK_BACKEND = "x11";
    }

    this.startedAt = Date.now();
    const child = this.spawnFn(this.stagedExe, args, {
      stdio: ["pipe", "pipe", "pipe"],
      windowsHide: true,
      env,
    });
    this.child = child;

    // The helper emits one JSON object per line for quick actions it applied locally
    // (account visibility/order/follow changes). The supervisor is the single writer of plugins.json.
    let stdoutBuf = "";
    child.stdout?.on("data", (chunk: Buffer) => {
      stdoutBuf += chunk.toString("utf8");
      if (stdoutBuf.length > 256 << 10) stdoutBuf = stdoutBuf.slice(-(64 << 10));
      let nl = stdoutBuf.indexOf("\n");
      while (nl >= 0) {
        const line = stdoutBuf.slice(0, nl).trim();
        stdoutBuf = stdoutBuf.slice(nl + 1);
        if (line) this.handleHelperLine(line);
        nl = stdoutBuf.indexOf("\n");
      }
    });

    let stderrTail = "";
    child.stderr?.on("data", (chunk: Buffer) => {
      const text = chunk.toString("utf8").trim();
      if (text) {
        stderrTail = (stderrTail ? `${stderrTail}\n${text}` : text).slice(-4096);
        this.logFn(`helper: ${text}`);
      }
    });

    if (this.stableTimer) clearTimeout(this.stableTimer);
    this.stableTimer = setTimeout(() => {
      this.stableTimer = null;
      if (!this.stopped && this.child === child && child.exitCode === null) {
        this.clearHelperError();
      }
    }, 3000);
    this.stableTimer.unref?.();

    child.on("error", (err) => {
      this.logFn(`helper spawn error: ${err.message}`);
    });

    child.on("exit", (code, signal) => {
      if (this.stableTimer) {
        clearTimeout(this.stableTimer);
        this.stableTimer = null;
      }
      if (this.child === child) {
        this.child = null;
      }
      if (this.stopped) return;

      // Exit code 0 means the user chose Quit in the tray/context menu.
      if (code === 0) {
        return;
      }
      // Exit code 4 means the user asked to restart; relaunch immediately and leave the crash budget alone.
      if (code === 4) {
        this.logFn("helper requested restart; relaunching.");
        this.launchHelper();
        return;
      }
      // Exit code 3 means another helper still owns the state-dir mutex (e.g. during a plugin host reload);
      // retry shortly without counting it against the crash budget.
      if (code === 3) {
        this.logFn("another helper instance is already running; retrying shortly.");
        this.restartTimer = setTimeout(() => {
          this.restartTimer = null;
          if (!this.stopped) this.launchHelper();
        }, 1200);
        this.restartTimer.unref?.();
        return;
      }

      const runMs = Date.now() - this.startedAt;
      const fatal = diagnoseFatalHelperExit({
        code,
        signal,
        runMs,
        stderr: stderrTail,
        exePath: this.stagedExe ?? undefined,
      });
      if (fatal) {
        this.logFn(`fatal helper environment error; stopping restart attempts:\n${fatal}`);
        this.reportHelperError(fatal);
        return;
      }

      const delay = this.guard.recordExit(Date.now(), runMs);
      if (delay === null) {
        this.logFn(`helper crashed repeatedly (last code=${code ?? signal}); stopping restart attempts.`);
        const detail = stderrTail ? ` (${stderrTail.split("\n").pop()})` : "";
        this.reportHelperError(`Helper exited repeatedly (code=${code ?? signal})${detail}.`);
        return;
      }
      this.logFn(`helper exited abnormally (code=${code ?? signal}); restarting in ${delay}ms.`);
      this.restartTimer = setTimeout(() => {
        this.restartTimer = null;
        if (!this.stopped) this.launchHelper();
      }, delay);
      this.restartTimer.unref?.();
    });
  }

  private handleHelperLine(line: string): void {
    let msg: { type?: unknown; patch?: unknown };
    try {
      msg = JSON.parse(line);
    } catch {
      this.logFn(`helper: ${line}`);
      return;
    }
    if (msg?.type !== "options-patch") return;
    this.clearHelperError();
    try {
      const changed = patchPluginOptions(this.pluginRoot, msg.patch, this.env);
      if (changed) {
        const snap = this.readEntryFn(this.pluginRoot, this.env);
        if (snap.state === "on") {
          this.writeConfigIfChanged(normalizeHelperConfig(snap.options, Date.now()));
        }
      }
    } catch (err) {
      this.logFn(`failed to apply helper options patch: ${(err as Error).message}`);
    }
  }

  private startPollLoop(): void {
    if (this.pollTimer) return;
    this.pollTimer = setInterval(() => {
      if (this.stopped) return;
      const snap = this.readEntryFn(this.pluginRoot, this.env);
      if (snap.state === "off" || snap.state === "absent") {
        this.logFn(`Plugin state changed to "${snap.state}"; stopping helper.`);
        this.stop();
        return;
      }
      if (snap.state === "on") {
        this.writeConfigIfChanged(normalizeHelperConfig(snap.options, Date.now()));
        try {
          syncKnownAccountsToPluginsJson(this.indexPath, this.pluginRoot, this.env);
        } catch {
          /* best effort */
        }
      }
    }, this.pollIntervalMs);
    this.pollTimer.unref?.();
  }

  stop(): void {
    if (this.stopped) return;
    this.stopped = true;

    if (this.startTimer) {
      clearTimeout(this.startTimer);
      this.startTimer = null;
    }
    if (this.restartTimer) {
      clearTimeout(this.restartTimer);
      this.restartTimer = null;
    }
    if (this.stableTimer) {
      clearTimeout(this.stableTimer);
      this.stableTimer = null;
    }
    if (this.pollTimer) {
      clearInterval(this.pollTimer);
      this.pollTimer = null;
    }

    const child = this.child;
    this.child = null;
    if (!child || child.exitCode !== null) return;

    // Closing stdin triggers the helper's graceful shutdown (~50ms, cleans up tray icon).
    try {
      child.stdin?.end();
    } catch {
      /* ignore */
    }

    const killTimer = setTimeout(() => {
      if (child.exitCode === null) {
        try {
          child.kill("SIGKILL");
        } catch {
          /* ignore */
        }
      }
    }, 1500);
    killTimer.unref?.();
  }
}
