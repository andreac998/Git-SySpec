"""Thin PyPI wrapper delegating execution to the bundled native git-syspec binary."""

from __future__ import annotations

import os
import subprocess
import sys
from pathlib import Path

__version__ = "1.0.1"


def _binary_path() -> Path:
    exe = "git-syspec.exe" if os.name == "nt" else "git-syspec"
    return Path(__file__).resolve().parent / "bin" / exe


def main() -> None:
    bin_path = _binary_path()
    if not bin_path.exists():
        sys.stderr.write(
            f"git-syspec: bundled binary missing at {bin_path}. "
            "Reinstall a platform wheel or build from source.\n"
        )
        raise SystemExit(1)

    res = subprocess.run([str(bin_path), *sys.argv[1:]], check=False)
    raise SystemExit(res.returncode)
