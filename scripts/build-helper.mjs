#!/usr/bin/env bun
import { spawnSync } from "node:child_process";
import { createHash } from "node:crypto";
import { mkdirSync, readFileSync, rmSync, statSync } from "node:fs";
import { dirname, join, resolve } from "node:path";
import { fileURLToPath } from "node:url";

const root = resolve(dirname(fileURLToPath(import.meta.url)), "..");
const helperDir = join(root, "helper");
const binDir = join(root, "bin");

const args = process.argv.slice(2);
let arch = "amd64";
for (let i = 0; i < args.length; i++) {
  if (args[i] === "--arch" && args[i + 1]) {
    arch = args[i + 1];
    i++;
  }
}

const archToNode = arch === "arm64" ? "arm64" : "x64";
const outFile = join(binDir, `magpie-perch-win32-${archToNode}.exe`);
const resourceFile = join(helperDir, `rsrc_windows_${arch}.syso`);
mkdirSync(binDir, { recursive: true });

// rsrc turns app.ico into a .syso the Go linker picks up beside the package
// sources; it runs on the host, so only -arch follows the target.
console.log(`[build:helper] Embedding app.ico (${arch})`);
const rsrc = spawnSync(
  "go",
  ["run", "github.com/akavel/rsrc@v0.10.2", "-ico", "app.ico", "-arch", arch, "-o", resourceFile],
  { cwd: helperDir, stdio: "inherit" },
);
if (rsrc.error) {
  console.error(`[build:helper] Failed to invoke go for rsrc: ${rsrc.error.message}`);
  process.exit(1);
}
if (rsrc.status !== 0) {
  process.exit(rsrc.status ?? 1);
}

console.log(`[build:helper] Building windows/${arch} -> ${outFile}`);
const start = Date.now();
let res;
try {
  res = spawnSync(
    "go",
    [
      "build",
      "-tags",
      "mygo_nowebview,mygo_noinspector",
      "-ldflags=-s -w -H=windowsgui",
      "-o",
      outFile,
      ".",
    ],
    {
      cwd: helperDir,
      stdio: "inherit",
      env: {
        ...process.env,
        CGO_ENABLED: "0",
        GOOS: "windows",
        GOARCH: arch,
      },
    },
  );
} finally {
  rmSync(resourceFile, { force: true });
}

if (res.error) {
  console.error(`[build:helper] Failed to invoke go: ${res.error.message}`);
  process.exit(1);
}
if (res.status !== 0) {
  process.exit(res.status ?? 1);
}

const size = statSync(outFile).size;
const sha256 = createHash("sha256").update(readFileSync(outFile)).digest("hex");
const elapsed = ((Date.now() - start) / 1000).toFixed(2);
console.log(
  `[build:helper] Done in ${elapsed}s | ${(size / (1024 * 1024)).toFixed(2)} MB | sha256=${sha256.slice(0, 16)}…`,
);
