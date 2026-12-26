"""Explicit use of the pinned official DuckDB binary for local artifacts."""

import os
from pathlib import Path
import subprocess

from showcase import LOCK, digest, need


def duckdb(bin_dir):
    binary = (bin_dir / "duckdb").resolve()
    need(binary.is_file() and os.access(binary, os.X_OK), "install the pinned DuckDB CLI")
    need(digest(binary.read_bytes()) == LOCK["duckdb"]["executable_sha256"], "DuckDB checksum mismatch")
    return binary


def execute(binary, path, database, sql, state, label):
    with (path / f"{label}.stderr").open("xb") as stderr:
        result = subprocess.run(
            [binary, "-batch", "-bail", "-init", "/dev/null", database],
            cwd=path, env={"HOME": str(path), "PATH": os.defpath}, input=sql,
            stdout=subprocess.PIPE, stderr=stderr, text=True, timeout=30, check=False,
        )
    state["stages"][label] = result.returncode
    need(result.returncode == 0, f"DuckDB {label} failed")
    return result.stdout
