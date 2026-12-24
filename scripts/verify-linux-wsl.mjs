#!/usr/bin/env bun
import { spawnSync } from "node:child_process";
import { mkdirSync, readFileSync, statSync } from "node:fs";
import { dirname, join, resolve } from "node:path";
import { fileURLToPath } from "node:url";

const root = resolve(dirname(fileURLToPath(import.meta.url)), "..");
const helperDir = join(root, "helper");
const outDir = join(root, ".tmp", "linux-verify");
const binPath = join(outDir, "magpie-perch-linux-x64");

const args = new Set(process.argv.slice(2));
const guiMode = args.has("--gui");

mkdirSync(outDir, { recursive: true });

console.log("[verify:linux] Cross-compiling linux/amd64 helper into .tmp/linux-verify...");
const build = spawnSync(
  "go",
  [
    "build",
    "-tags",
    "mygo_nowebview,mygo_noinspector",
    "-ldflags=-s -w",
    "-o",
    binPath,
    ".",
  ],
  {
    cwd: helperDir,
    stdio: "inherit",
    env: {
      ...process.env,
      CGO_ENABLED: "0",
      GOOS: "linux",
      GOARCH: "amd64",
    },
  },
);
if (build.status !== 0) {
  process.exit(build.status ?? 1);
}

const wslRoot = root
  .replace(/\\/g, "/")
  .replace(/^([A-Za-z]):/, (_, d) => `/mnt/${d.toLowerCase()}`);

const script = guiMode
  ? [
      "set -e",
      `cd "${wslRoot}"`,
      "chmod +x .tmp/linux-verify/magpie-perch-linux-x64",
      'echo "[verify:linux] Launching live Linux window via WSLg (close window or Ctrl+C to exit)..."',
      'GDK_BACKEND=x11 .tmp/linux-verify/magpie-perch-linux-x64 --fixture fixtures/quotas.sample.json --state-dir /tmp/perch-wsl-gui --style glass',
    ].join("; ")
  : [
      "set -e",
      `cd "${wslRoot}"`,
      "chmod +x .tmp/linux-verify/magpie-perch-linux-x64",
      'GDK_BACKEND=x11 dbus-run-session -- xvfb-run -a -s "-screen 0 1920x1080x24" .tmp/linux-verify/magpie-perch-linux-x64 --fixture fixtures/quotas.sample.json --state-dir /tmp/perch-wsl-hud --style glass --probe-out .tmp/linux-verify/probe.json --capture-out .tmp/linux-verify/hud.png --auto-exit 8',
      'GDK_BACKEND=x11 dbus-run-session -- xvfb-run -a -s "-screen 0 1920x1080x24" .tmp/linux-verify/magpie-perch-linux-x64 --fixture fixtures/quotas.sample.json --state-dir /tmp/perch-wsl-cal --calendar-open --capture-out .tmp/linux-verify/calendar.png --auto-exit 8',
    ].join("; ");

const run = spawnSync("wsl", ["-e", "bash", "-lc", script], { stdio: "inherit" });
if (run.status !== 0) {
  process.exit(run.status ?? 1);
}

if (!guiMode) {
  const probePath = join(outDir, "probe.json");
  const hudPath = join(outDir, "hud.png");
  const calPath = join(outDir, "calendar.png");
  const probe = JSON.parse(readFileSync(probePath, "utf8"));
  const hudSize = statSync(hudPath).size;
  const calSize = statSync(calPath).size;
  if (!probe.connected || !(probe.accounts && probe.accounts > 0) || !(probe.bounds?.Width && probe.bounds.Width > 0) || hudSize === 0 || calSize === 0) {
    console.error("[verify:linux] Smoke check failed:", { probe, hudSize, calSize });
    process.exit(1);
  }
  console.log(
    `[verify:linux] OK (${probe.platform}) | accounts=${probe.accounts} | bounds=${probe.bounds.Width}x${probe.bounds.Height} | tray=${probe.trayCreated}`,
  );
  console.log(`[verify:linux] Artifacts:\n  ${hudPath}\n  ${calPath}\n  ${probePath}`);
}
