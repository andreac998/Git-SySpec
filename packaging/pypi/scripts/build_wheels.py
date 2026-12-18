#!/usr/bin/env python3
"""Build PEP-427 platform-specific wheels bundling prebuilt native git-syspec binaries.

Supports both GoReleaser v2 dist layout (`dist/git-syspec_<os>_<arch>*`) and flat
(`dist/<os>_<arch>`). Zero third-party dependencies (stdlib only).

Usage:
  python3 packaging/pypi/scripts/build_wheels.py --version 1.0.1 --dist dist --out dist/wheels
"""

from __future__ import annotations

import argparse
import base64
import hashlib
from pathlib import Path
import re
import zipfile

TARGETS = [
    ("linux", "amd64", "git-syspec", "manylinux_2_17_x86_64.manylinux2014_x86_64"),
    ("linux", "arm64", "git-syspec", "manylinux_2_17_aarch64.manylinux2014_aarch64"),
    ("darwin", "amd64", "git-syspec", "macosx_10_15_x86_64"),
    ("darwin", "arm64", "git-syspec", "macosx_11_0_arm64"),
    ("windows", "amd64", "git-syspec.exe", "win_amd64"),
    ("windows", "arm64", "git-syspec.exe", "win_arm64"),
]


def _record_hash(data: bytes) -> str:
    digest = hashlib.sha256(data).digest()
    return "sha256=" + base64.urlsafe_b64encode(digest).rstrip(b"=").decode("ascii")


def _find_binary(dist_dir: Path, go_os: str, go_arch: str, bin_name: str) -> Path:
    flat = dist_dir / f"{go_os}_{go_arch}" / bin_name
    if flat.exists():
        return flat
    prefix = f"git-syspec_{go_os}_{go_arch}"
    if dist_dir.exists():
        for entry in sorted(dist_dir.iterdir()):
            if entry.is_dir() and (entry.name == prefix or entry.name.startswith(prefix + "_")):
                cand = entry / bin_name
                if cand.exists():
                    return cand
    raise FileNotFoundError(f"Missing binary for {go_os}/{go_arch} ({bin_name}) under {dist_dir}")


def build_wheel(version: str, go_os: str, go_arch: str, bin_name: str, plat_tag: str, dist_dir: Path, out_dir: Path) -> Path:
    bin_src = _find_binary(dist_dir, go_os, go_arch, bin_name)
    init_src = Path("packaging/pypi/git_syspec/__init__.py")
    license_src = Path("LICENSE")
    readme_src = Path("README.md")

    dist_info = f"git_syspec-{version}.dist-info"
    wheel_name = f"git_syspec-{version}-py3-none-{plat_tag}.whl"
    out_dir.mkdir(parents=True, exist_ok=True)
    wheel_path = out_dir / wheel_name

    init_code = re.sub(
        r'__version__\s*=\s*"[^"]+"',
        f'__version__ = "{version}"',
        init_src.read_text(encoding="utf-8"),
        count=1,
    ).encode("utf-8")

    blob_base = f"https://github.com/andreac998/Git-SySpec/blob/v{version}/"
    raw_base = f"https://raw.githubusercontent.com/andreac998/Git-SySpec/v{version}/"
    readme_text = readme_src.read_text(encoding="utf-8")
    readme_text = readme_text.replace('src="assets/', f'src="{raw_base}assets/')
    readme_text = re.sub(r'href="(?!https?://|#|mailto:)([^"]+)"', rf'href="{blob_base}\1"', readme_text)
    readme_text = re.sub(r'\]\((?!https?://|#|mailto:)([^)]+)\)', rf']({blob_base}\1)', readme_text)

    metadata = (
        "Metadata-Version: 2.1\n"
        "Name: git-syspec\n"
        f"Version: {version}\n"
        "Summary: Git-native, language-agnostic CLI extension for syncing canonical specs with code repos (1:N)\n"
        "Home-page: https://github.com/andreac998/Git-SySpec\n"
        "Author: Andrea Cozzolino\n"
        "License: MIT\n"
        "Project-URL: Repository, https://github.com/andreac998/Git-SySpec\n"
        "Project-URL: Issues, https://github.com/andreac998/Git-SySpec/issues\n"
        "Project-URL: Releases, https://github.com/andreac998/Git-SySpec/releases\n"
        "Keywords: git,syspec,specs,drift,cli,mcp,agent-skills,antigravity,claude-code,vscode,pi,omp,agentic-coding,agents-md,spec-driven-development\n"
        "Requires-Python: >=3.8\n"
        "Description-Content-Type: text/markdown\n\n"
        + readme_text
    ).encode("utf-8")

    tag_lines = "".join(f"Tag: py3-none-{pt}\n" for pt in plat_tag.split("."))
    wheel_meta = (
        "Wheel-Version: 1.0\n"
        "Generator: git-syspec-build-wheels\n"
        "Root-Is-Purelib: false\n"
        + tag_lines
    ).encode("utf-8")

    entry_points = b"[console_scripts]\ngit-syspec = git_syspec:main\n"

    entries: list[tuple[str, bytes, int]] = [
        ("git_syspec/__init__.py", init_code, 0o644),
        (f"git_syspec/bin/{bin_name}", bin_src.read_bytes(), 0o755),
        (f"{dist_info}/LICENSE", license_src.read_bytes(), 0o644),
        (f"{dist_info}/METADATA", metadata, 0o644),
        (f"{dist_info}/WHEEL", wheel_meta, 0o644),
        (f"{dist_info}/entry_points.txt", entry_points, 0o644),
    ]

    records: list[str] = []
    with zipfile.ZipFile(wheel_path, "w", compression=zipfile.ZIP_DEFLATED) as zf:
        for arcname, payload, mode in entries:
            zi = zipfile.ZipInfo(arcname)
            zi.external_attr = (mode & 0xFFFF) << 16
            zf.writestr(zi, payload)
            records.append(f"{arcname},{_record_hash(payload)},{len(payload)}")

        record_name = f"{dist_info}/RECORD"
        records.append(f"{record_name},,")
        zf.writestr(record_name, ("\n".join(records) + "\n").encode("utf-8"))

    return wheel_path


def main() -> None:
    parser = argparse.ArgumentParser()
    parser.add_argument("--version", default="1.0.1")
    parser.add_argument("--dist", default="dist")
    parser.add_argument("--out", default="dist/wheels")
    args = parser.parse_args()

    dist_dir = Path(args.dist).resolve()
    out_dir = Path(args.out).resolve()
    for go_os, go_arch, bin_name, plat_tag in TARGETS:
        whl = build_wheel(args.version, go_os, go_arch, bin_name, plat_tag, dist_dir, out_dir)
        print(f"Built wheel: {whl}")


if __name__ == "__main__":
    main()
