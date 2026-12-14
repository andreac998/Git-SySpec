#!/usr/bin/env node
"use strict";

/**
 * Generates the 6 immutable platform-specific @git-syspec/<os>-<arch> npm packages
 * from a GoReleaser/build dist directory without any postinstall network downloads.
 *
 * Usage:
 *   node packaging/npm/scripts/generate-platform-packages.js --version 0.3.0 --dist dist --out dist/npm
 */
const fs = require("fs");
const path = require("path");

const TARGETS = [
  { os: "linux", cpu: "x64", goOs: "linux", goArch: "amd64", bin: "git-syspec" },
  { os: "linux", cpu: "arm64", goOs: "linux", goArch: "arm64", bin: "git-syspec" },
  { os: "darwin", cpu: "x64", goOs: "darwin", goArch: "amd64", bin: "git-syspec" },
  { os: "darwin", cpu: "arm64", goOs: "darwin", goArch: "arm64", bin: "git-syspec" },
  { os: "win32", cpu: "x64", goOs: "windows", goArch: "amd64", bin: "git-syspec.exe" },
  { os: "win32", cpu: "arm64", goOs: "windows", goArch: "arm64", bin: "git-syspec.exe" }
];

function argValue(flag, fallback) {
  const idx = process.argv.indexOf(flag);
  if (idx >= 0 && idx + 1 < process.argv.length) return process.argv[idx + 1];
  return fallback;
}

function mkdirp(dir) {
  if (fs.existsSync(dir)) return;
  mkdirp(path.dirname(dir));
  fs.mkdirSync(dir);
}

const version = argValue("--version", "0.3.0");
const distDir = path.resolve(argValue("--dist", "dist"));
const outDir = path.resolve(argValue("--out", path.join(distDir, "npm")));
const licensePath = path.resolve("LICENSE");

for (const t of TARGETS) {
  const pkgName = `@git-syspec/${t.os}-${t.cpu}`;
  const pkgDir = path.join(outDir, `${t.os}-${t.cpu}`);
  const binDir = path.join(pkgDir, "bin");
  mkdirp(binDir);

  const candidateSrc = path.join(distDir, `${t.goOs}_${t.goArch}`, t.bin);
  if (!fs.existsSync(candidateSrc)) {
    throw new Error(`Missing built binary for ${pkgName}: expected ${candidateSrc}`);
  }
  const dstBin = path.join(binDir, t.bin);
  fs.copyFileSync(candidateSrc, dstBin);
  if (t.os !== "win32") {
    fs.chmodSync(dstBin, 0o755);
  }
  fs.copyFileSync(licensePath, path.join(pkgDir, "LICENSE"));

  const pkgJson = {
    name: pkgName,
    version,
    description: `Prebuilt native binary for git-syspec (${t.os}/${t.cpu})`,
    license: "MIT",
    author: "Andrea Cozzolino",
    repository: {
      type: "git",
      url: "https://github.com/andreac998/Git-SySpec.git"
    },
    os: [t.os],
    cpu: [t.cpu],
    files: [`bin/${t.bin}`, "LICENSE"]
  };
  fs.writeFileSync(path.join(pkgDir, "package.json"), JSON.stringify(pkgJson, null, 2) + "\n", "utf8");
  console.log(`Generated ${pkgName}@${version} -> ${pkgDir}`);
}
