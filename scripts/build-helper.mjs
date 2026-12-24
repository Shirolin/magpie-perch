#!/usr/bin/env bun
import { spawnSync } from "node:child_process";
import { createHash } from "node:crypto";
import { chmodSync, mkdirSync, readFileSync, rmSync, statSync } from "node:fs";
import { dirname, join, resolve } from "node:path";
import { fileURLToPath } from "node:url";

const root = resolve(dirname(fileURLToPath(import.meta.url)), "..");
const helperDir = join(root, "helper");
const binDir = join(root, "bin");

const args = process.argv.slice(2);
let arch = process.arch === "arm64" ? "arm64" : "amd64";
let goos = process.platform === "darwin" ? "darwin" : process.platform === "linux" ? "linux" : "windows";
for (let i = 0; i < args.length; i++) {
  if (args[i] === "--arch" && args[i + 1]) {
    arch = args[i + 1] === "x64" ? "amd64" : args[i + 1];
    i++;
  } else if (args[i] === "--os" && args[i + 1]) {
    const raw = args[i + 1];
    goos = raw === "win32" ? "windows" : raw;
    i++;
  }
}

if (goos !== "windows" && goos !== "darwin" && goos !== "linux") {
  console.error(`[build:helper] unsupported --os ${goos}`);
  process.exit(1);
}
if (arch !== "amd64" && arch !== "arm64") {
  console.error(`[build:helper] unsupported --arch ${arch}`);
  process.exit(1);
}

const nodeArch = arch === "arm64" ? "arm64" : "x64";
const nodeOs = goos === "windows" ? "win32" : goos;
const ext = goos === "windows" ? ".exe" : "";
const outFile = join(binDir, `magpie-perch-${nodeOs}-${nodeArch}${ext}`);
const resourceFile = join(helperDir, `rsrc_windows_${arch}.syso`);
mkdirSync(binDir, { recursive: true });

if (goos === "windows") {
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
}

const ldflags = goos === "windows" ? "-s -w -H=windowsgui" : "-s -w";
console.log(`[build:helper] Building ${goos}/${arch} -> ${outFile}`);
const start = Date.now();
let res;
try {
  res = spawnSync(
    "go",
    [
      "build",
      "-tags",
      "mygo_nowebview,mygo_noinspector",
      `-ldflags=${ldflags}`,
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
        GOOS: goos,
        GOARCH: arch,
      },
    },
  );
} finally {
  if (goos === "windows") {
    rmSync(resourceFile, { force: true });
  }
}

if (res.error) {
  console.error(`[build:helper] Failed to invoke go: ${res.error.message}`);
  process.exit(1);
}
if (res.status !== 0) {
  process.exit(res.status ?? 1);
}

if (goos !== "windows") {
  chmodSync(outFile, 0o755);
}

if (goos === "darwin" && process.platform === "darwin") {
  console.log(`[build:helper] Ad-hoc signing ${outFile}`);
  const sign = spawnSync("codesign", ["-s", "-", "--force", outFile], { stdio: "inherit" });
  if (sign.status !== 0) {
    process.exit(sign.status ?? 1);
  }
}

const size = statSync(outFile).size;
const sha256 = createHash("sha256").update(readFileSync(outFile)).digest("hex");
const elapsed = ((Date.now() - start) / 1000).toFixed(2);
console.log(
  `[build:helper] Done in ${elapsed}s | ${(size / (1024 * 1024)).toFixed(2)} MB | sha256=${sha256.slice(0, 16)}…`,
);
