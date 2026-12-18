#!/usr/bin/env node
"use strict";

/**
 * Generates the 6 immutable platform-specific @git-syspec/<os>-<arch> npm packages
 * from either GoReleaser v2 dist layout (`dist/git-syspec_<os>_<arch>*`) or flat
 * (`dist/<os>_<arch>`) without any postinstall network downloads.
 *
 * Optionally copies and stamps the root wrapper package (`git-syspec`) when --out-root is given.
 *
 * Usage:
 *   node packaging/npm/scripts/generate-platform-packages.js --version 1.0.0 --dist dist --out dist/npm [--out-root dist/npm/git-syspec]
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

function findBinary(distDir, goOs, goArch, binName) {
  // 1. Flat layout: dist/<os>_<arch>/<bin>
  const flat = path.join(distDir, `${goOs}_${goArch}`, binName);
  if (fs.existsSync(flat)) return flat;

  // 2. GoReleaser v2 layout: dist/git-syspec_<os>_<arch>[_v1|_v8.0]/<bin>
  if (fs.existsSync(distDir)) {
    const prefix = `git-syspec_${goOs}_${goArch}`;
    for (const entry of fs.readdirSync(distDir)) {
      if (entry === prefix || entry.startsWith(prefix + "_")) {
        const cand = path.join(distDir, entry, binName);
        if (fs.existsSync(cand)) return cand;
      }
    }
  }
  return null;
}

const version = argValue("--version", "1.0.0");
const distDir = path.resolve(argValue("--dist", "dist"));
const outDir = path.resolve(argValue("--out", path.join(distDir, "npm")));
const outRoot = argValue("--out-root", "");
const licensePath = path.resolve("LICENSE");

for (const t of TARGETS) {
  const pkgName = `@git-syspec/${t.os}-${t.cpu}`;
  const pkgDir = path.join(outDir, `${t.os}-${t.cpu}`);
  const binDir = path.join(pkgDir, "bin");
  mkdirp(binDir);

  const srcBin = findBinary(distDir, t.goOs, t.goArch, t.bin);
  if (!srcBin) {
    throw new Error(`Missing built binary for ${pkgName} in ${distDir}`);
  }
  const dstBin = path.join(binDir, t.bin);
  fs.copyFileSync(srcBin, dstBin);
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
      url: "git+https://github.com/andreac998/Git-SySpec.git"
    },
    os: [t.os],
    cpu: [t.cpu],
    files: [`bin/${t.bin}`, "LICENSE"]
  };
  fs.writeFileSync(path.join(pkgDir, "package.json"), JSON.stringify(pkgJson, null, 2) + "\n", "utf8");
  console.log(`Generated ${pkgName}@${version} -> ${pkgDir}`);
}

function rewriteReadmeForRegistry(raw, ver) {
  const ref = `v${ver}`;
  const rawBase = `https://raw.githubusercontent.com/andreac998/Git-SySpec/${ref}/`;
  const blobBase = `https://github.com/andreac998/Git-SySpec/blob/${ref}/`;
  return raw
    .replace(/src="assets\/([^"]+)"/g, `src="${rawBase}assets/$1"`)
    .replace(/href="(?!https?:\/\/|#|mailto:)([^"]+)"/g, `href="${blobBase}$1"`)
    .replace(/\]\((?!https?:\/\/|#|mailto:)([^)]+)\)/g, `](${blobBase}$1)`);
}

if (outRoot) {
  const rootDir = path.resolve(outRoot);
  mkdirp(path.join(rootDir, "bin"));
  const srcRoot = path.resolve("packaging/npm/git-syspec");
  const rootPkg = JSON.parse(fs.readFileSync(path.join(srcRoot, "package.json"), "utf8"));
  rootPkg.version = version;
  for (const key of Object.keys(rootPkg.optionalDependencies || {})) {
    rootPkg.optionalDependencies[key] = version;
  }
  fs.writeFileSync(path.join(rootDir, "package.json"), JSON.stringify(rootPkg, null, 2) + "\n", "utf8");
  fs.copyFileSync(path.join(srcRoot, "bin", "git-syspec.js"), path.join(rootDir, "bin", "git-syspec.js"));
  fs.copyFileSync(licensePath, path.join(rootDir, "LICENSE"));
  const readmePath = path.resolve("README.md");
  if (fs.existsSync(readmePath)) {
    const readmeContent = rewriteReadmeForRegistry(fs.readFileSync(readmePath, "utf8"), version);
    fs.writeFileSync(path.join(rootDir, "README.md"), readmeContent, "utf8");
  }
  console.log(`Stamped root wrapper git-syspec@${version} -> ${rootDir}`);
}
