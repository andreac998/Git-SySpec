#!/usr/bin/env node
"use strict";

const { spawnSync } = require("child_process");
const path = require("path");

const PLATFORM_PACKAGES = {
  "darwin-arm64": { pkg: "@git-syspec/darwin-arm64", bin: "git-syspec" },
  "darwin-x64": { pkg: "@git-syspec/darwin-x64", bin: "git-syspec" },
  "linux-arm64": { pkg: "@git-syspec/linux-arm64", bin: "git-syspec" },
  "linux-x64": { pkg: "@git-syspec/linux-x64", bin: "git-syspec" },
  "win32-arm64": { pkg: "@git-syspec/win32-arm64", bin: "git-syspec.exe" },
  "win32-x64": { pkg: "@git-syspec/win32-x64", bin: "git-syspec.exe" }
};

function resolveBinary() {
  const key = `${process.platform}-${process.arch}`;
  const entry = PLATFORM_PACKAGES[key];
  if (!entry) {
    process.stderr.write(
      `git-syspec: unsupported platform ${process.platform}/${process.arch}. Install from source via 'go install github.com/andreac998/Git-SySpec/cmd/git-syspec@latest'.\n`
    );
    process.exit(1);
  }
  try {
    const pkgJsonPath = require.resolve(`${entry.pkg}/package.json`);
    return path.join(path.dirname(pkgJsonPath), "bin", entry.bin);
  } catch (err) {
    process.stderr.write(
      `git-syspec: platform package ${entry.pkg} is not installed (optionalDependencies may have been disabled).\n`
    );
    process.exit(1);
  }
}

const binPath = resolveBinary();
const res = spawnSync(binPath, process.argv.slice(2), { stdio: "inherit" });
if (res.error) {
  process.stderr.write(`git-syspec: failed executing ${binPath}: ${res.error.message}\n`);
  process.exit(1);
}
process.exit(res.status === null ? 1 : res.status);
