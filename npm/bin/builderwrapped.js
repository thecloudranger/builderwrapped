#!/usr/bin/env node
// Launcher for `npx builderwrapped`: runs the builderwrapped binary that matches this
// package's version, downloading and checking it on first use.
//
// BUILDERWRAPPED_BASE_URL  where the release archives are (http(s) or file://, for testing)
// BUILDERWRAPPED_CACHE     cache folder (default ~/.cache/builderwrapped)
"use strict";

const { spawnSync, execFileSync } = require("node:child_process");
const crypto = require("node:crypto");
const fs = require("node:fs");
const os = require("node:os");
const path = require("node:path");
const { fileURLToPath } = require("node:url");

const version = require("../package.json").version;
const OS = { darwin: "darwin", linux: "linux", android: "linux" }[process.platform];
const ARCH = { x64: "amd64", arm64: "arm64" }[process.arch];

function die(msg) {
  process.stderr.write(`builderwrapped: ${msg}\n`);
  process.exit(1);
}

async function get(url) {
  if (url.startsWith("file://")) return fs.readFileSync(fileURLToPath(url));
  const res = await fetch(url);
  if (!res.ok) throw new Error(`${res.status} ${res.statusText} for ${url}`);
  return Buffer.from(await res.arrayBuffer());
}

async function install(dir, bin) {
  const base = (process.env.BUILDERWRAPPED_BASE_URL ||
    `https://github.com/thecloudranger/builderwrapped/releases/download/v${version}`).replace(/\/$/, "");
  const archive = `builderwrapped_${version}_${OS}_${ARCH}.tar.gz`;
  process.stderr.write(`Downloading builderwrapped ${version} for ${OS}/${ARCH}\n`);
  const [data, sums] = await Promise.all([get(`${base}/${archive}`), get(`${base}/checksums.txt`)]);
  const line = sums.toString().split("\n").find((l) => l.trim().split(/\s+/)[1]?.replace(/^\*/, "") === archive);
  if (!line) die(`checksums.txt has no entry for ${archive}`);
  const want = line.trim().split(/\s+/)[0];
  const got = crypto.createHash("sha256").update(data).digest("hex");
  if (got !== want) die(`checksum mismatch for ${archive} (expected ${want}, got ${got}); nothing was installed`);
  fs.mkdirSync(dir, { recursive: true });
  const tmp = fs.mkdtempSync(path.join(dir, ".tmp-"));
  try {
    fs.writeFileSync(path.join(tmp, archive), data);
    execFileSync("tar", ["-xzf", path.join(tmp, archive), "-C", tmp, "builderwrapped"]);
    fs.chmodSync(path.join(tmp, "builderwrapped"), 0o755);
    fs.renameSync(path.join(tmp, "builderwrapped"), bin);
  } finally {
    fs.rmSync(tmp, { recursive: true, force: true });
  }
}

async function main() {
  if (!OS || !ARCH) die(`no build for ${process.platform}/${process.arch} yet (macOS and Linux on amd64 or arm64, including Termux)`);
  if (version === "0.0.0") die("this is the unpublished package; install a released version");
  const root = process.env.BUILDERWRAPPED_CACHE ||
    path.join(process.env.XDG_CACHE_HOME || path.join(os.homedir(), ".cache"), "builderwrapped");
  const dir = path.join(root, version);
  const bin = path.join(dir, "builderwrapped");
  if (!fs.existsSync(bin)) await install(dir, bin);
  const r = spawnSync(bin, process.argv.slice(2), { stdio: "inherit" });
  if (r.error) die(r.error.message);
  process.exit(r.status ?? 1);
}

main().catch((e) => die(e.message));
