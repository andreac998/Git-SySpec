#!/usr/bin/env node
"use strict";

/**
 * Generates a concrete Homebrew formula from packaging/homebrew/git-syspec.rb
 * using real SHA-256 checksums parsed from SHA256SUMS.
 *
 * Usage:
 *   node packaging/homebrew/scripts/generate-formula.js --version 0.4.1 --sums dist/SHA256SUMS --out dist/Formula/git-syspec.rb
 */
const fs = require("fs");
const path = require("path");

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

const version = argValue("--version", "0.4.1").replace(/^v/, "");
const sumsPath = path.resolve(argValue("--sums", "dist/SHA256SUMS"));
const templatePath = path.resolve(argValue("--template", "packaging/homebrew/git-syspec.rb"));
const outPath = path.resolve(argValue("--out", "dist/Formula/git-syspec.rb"));

const sumsRaw = fs.readFileSync(sumsPath, "utf8");
const byFile = {};
for (const line of sumsRaw.split(/\r?\n/)) {
  const trimmed = line.trim();
  if (!trimmed) continue;
  const parts = trimmed.split(/\s+/);
  if (parts.length >= 2) {
    byFile[parts[1]] = parts[0];
  }
}

const needed = {
  REPLACE_WITH_DARWIN_ARM64_SHA256: `git-syspec_${version}_darwin_arm64.tar.gz`,
  REPLACE_WITH_DARWIN_AMD64_SHA256: `git-syspec_${version}_darwin_amd64.tar.gz`,
  REPLACE_WITH_LINUX_ARM64_SHA256: `git-syspec_${version}_linux_arm64.tar.gz`,
  REPLACE_WITH_LINUX_AMD64_SHA256: `git-syspec_${version}_linux_amd64.tar.gz`
};

let formula = fs.readFileSync(templatePath, "utf8");
formula = formula.replace(/version\s+"[^"]+"/, `version "${version}"`);

for (const [placeholder, archive] of Object.entries(needed)) {
  const hash = byFile[archive];
  if (!hash || !/^[0-9a-f]{64}$/i.test(hash)) {
    throw new Error(`Missing or invalid SHA-256 for ${archive} in ${sumsPath}`);
  }
  formula = formula.replace(placeholder, hash.toLowerCase());
}

if (formula.includes("REPLACE_WITH_")) {
  throw new Error("Unreplaced SHA-256 placeholders remain in generated Homebrew formula");
}

mkdirp(path.dirname(outPath));
fs.writeFileSync(outPath, formula, "utf8");
console.log(`Generated Homebrew formula v${version} -> ${outPath}`);
