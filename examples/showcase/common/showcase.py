#!/usr/bin/env python3
"""D0 doctor and captured-chain transport smoke. Never signs transactions."""

import argparse
import base64
import gzip
from hashlib import sha256
import json
import os
from pathlib import Path
import platform
import shutil
import subprocess
import sys
import tempfile
import time

from replay import replay


ROOT = Path(__file__).resolve().parent.parent
LOCK = json.loads((ROOT / "versions.lock.json").read_text())
FIXTURE = LOCK["d0_fixture"]
PASS = "Test SDF Network ; September 2015"
TOOLS = {
    "nebu": "cmd/nebu",
    "stellar-ledger-adapter": "cmd/stellar-ledger-adapter",
    "stellar-event-adapter": "cmd/stellar-event-adapter",
    "ledger-change-stats": "examples/processors/ledger-change-stats/cmd/ledger-change-stats",
}


def digest(data):
    return sha256(data).hexdigest()


def need(condition, message):
    if not condition:
        raise ValueError(message)


def write_json(path, value):
    path.write_text(json.dumps(value, indent=2) + "\n", encoding="utf-8")


def file_evidence(path):
    data = path.read_bytes()
    return {"sha256": digest(data), "bytes": len(data)}


def isolated_env(home):
    env = {"HOME": str(home), "XDG_CONFIG_HOME": str(home), "PATH": os.defpath, "LC_ALL": "C"}
    # NixOS may need the libraries for the official generic Linux executable.
    if "NEBU_SHOWCASE_STELLAR_LIBRARY_PATH" in os.environ:
        env["LD_LIBRARY_PATH"] = os.environ["NEBU_SHOWCASE_STELLAR_LIBRARY_PATH"]
    return env


def doctor(bin_dir, home):
    need((platform.system(), platform.machine()) == ("Linux", "x86_64"), "D0 tested platform is Linux x86_64")
    tools = {name: (bin_dir / name).resolve() for name in ["stellar", *TOOLS]}
    for name, binary in tools.items():
        need(binary.is_file() and os.access(binary, os.X_OK), f"missing executable: {name} in {bin_dir}")
    pin = LOCK["stellar_cli"]
    need(file_evidence(tools["stellar"])["sha256"] == pin["executable_sha256"], "Stellar CLI checksum mismatch")
    version = subprocess.check_output(
        [tools["stellar"], "--config-dir", home / "stellar", "--no-cache", "--version"], cwd=home, env=isolated_env(home), text=True, timeout=5,
    ).splitlines()[0]
    need(version == f"stellar {pin['version']} ({pin['revision']})", "Stellar CLI version mismatch")

    # Inspect the Go executable's read-only build information. Do not execute
    # processors during dependency checking or registry discovery.
    go = shutil.which("go")
    need(go is not None, "Go is required to verify pinned Nebu build metadata")
    for name, package in TOOLS.items():
        info = subprocess.check_output(
            [go, "version", "-m", tools[name]], cwd=home,
            env={**isolated_env(home), "GOTOOLCHAIN": "local"}, text=True, timeout=5,
        )
        lines = info.splitlines()
        parts = {tuple(line.strip().split("\t")) for line in lines[1:]}
        commit = LOCK["nebu"]["commit"]
        need(lines[0].endswith(": " + LOCK["nebu"]["go"]) and
             ("path", "github.com/withObsrvr/nebu/" + package) in parts and
             ("build", "vcs.revision=" + commit) in parts and
             ("build", "vcs.modified=false") in parts,
             f"{name} requires a clean build of merged G2 commit {commit} with {LOCK['nebu']['go']}")
    return tools, version


def run_stage(name, args, state, env, *, stdin=None, stdout=None):
    out = state["path"] / (stdout or f"{name}.stdout")
    log = state["path"] / f"{name}.stderr"
    try:
        with out.open("xb") as output, log.open("xb") as stderr:
            if stdin is None:
                result = subprocess.run(args, stdin=subprocess.DEVNULL, stdout=output, stderr=stderr,
                                        cwd=env["HOME"], env=env, timeout=30, check=False)
            else:
                with (state["path"] / stdin).open("rb") as source:
                    result = subprocess.run(args, stdin=source, stdout=output, stderr=stderr,
                                            cwd=env["HOME"], env=env, timeout=30, check=False)
        state["stages"][name] = result.returncode
        need(result.returncode == 0, f"{name} exited {result.returncode}")
    except subprocess.TimeoutExpired as err:
        state["stages"][name] = "timeout"
        raise ValueError(f"{name} exceeded 30 seconds") from err
    return out


def ndjson(path):
    return [json.loads(line) for line in path.read_bytes().splitlines()]


def verify_raw(response, capture, raw, start, end, expected_sha=None):
    rows = response["result"]["ledgers"]
    # v30.1.0's JSON serializer inserts null for the two unused JSON-XDR
    # projections. Every supplied RPC value must still compare exactly.
    compared = []
    for cli_row, rpc_row in zip(capture["ledgers"], rows, strict=True):
        compared.append({
            key: value for key, value in cli_row.items()
            if not (key in {"headerJson", "metadataJson"} and value is None and key not in rpc_row)
        })
    need({**capture, "ledgers": compared} == response["result"], "CLI changed the recorded RPC payload")
    need([row["sequence"] for row in rows] == list(range(start, end + 1)), "captured ledger range has a gap")
    expected = b"".join(base64.b64decode(row["metadataXdr"], validate=True) for row in rows)
    need(digest(expected) == (expected_sha or FIXTURE["lcm_sha256"]), "fixture XDR oracle mismatch")
    need(raw == expected, "adapter output differs from captured metadata bytes")


def smoke(tools, home, state):
    env = isolated_env(home)
    stage = state["path"]
    config = home / "stellar"
    path = ROOT / "fixtures/testnet-ledgers.rpc.json.gz"
    with gzip.open(path, "rb") as source:
        rpc = source.read((8 << 20) + 1)
    need(digest(rpc) == FIXTURE["rpc_response_sha256"], "RPC capture checksum mismatch")
    response = json.loads(rpc)
    start, end = FIXTURE["start"], FIXTURE["end"]
    request = {"startLedger": start, "pagination": {"limit": end - start + 1}, "xdrFormat": "base64"}
    calls = []
    with replay([("getLedgers", request, response)], calls) as url:
        capture = run_stage("stellar", [
            tools["stellar"], "--config-dir", config, "--no-cache", "ledger", "fetch",
            str(start), "--limit", str(end - start + 1), "--output", "json", "--xdr-format", "xdr",
            "--rpc-url", url, "--network-passphrase", PASS,
        ], state, env, stdout="ledger.json")
    need(calls == [{"method": "getLedgers", "params": request}], "unexpected fixture requests")
    state["checks"]["recorded_rpc_request"] = "passed"
    raw = run_stage("adapter", [
        tools["stellar-ledger-adapter"], "--input-format", "stellar-cli-ledger-json-v1",
        "--network", "testnet", "--chain-epoch", FIXTURE["chain_epoch"],
        "--expect-start", str(start), "--expect-end", str(end), "--evidence-file", stage / "adapter.json",
    ], state, env, stdin="ledger.json", stdout="ledgers.xdr")
    verify_raw(response, json.loads(capture.read_bytes()), raw.read_bytes(), start, end)
    state["checks"]["captured_range_and_raw_byte_parity"] = "passed"
    adapter = json.loads((stage / "adapter.json").read_bytes())
    need(adapter["network_id"] == FIXTURE["network_id"] and adapter["chain_epoch"] == FIXTURE["chain_epoch"] and
         adapter["network_checked_ledgers"] == end - start + 1 and adapter["status"] == "complete",
         "adapter identity or range evidence mismatch")

    discovery = run_stage("nebu", [
        tools["nebu"], "capabilities", "describe", "stellar-ledger-adapter", "--release", "0.1.0",
    ], state, env, stdout="capability.json")
    index = json.loads(discovery.read_bytes())
    need(index["snapshot_digest"] == "sha256:" + LOCK["nebu"]["snapshot_sha256"], "wrong capability snapshot")
    manifest = index["result"]["manifest"]
    need(manifest["outputs"][0]["framing"] == "stellar.lcm.concatenated-xdr.v1", "unexpected declared framing")

    records = run_stage("origin", [
        tools["ledger-change-stats"], "--network", "testnet", "--on-ledger-error", "strict",
    ], state, env, stdin="ledgers.xdr", stdout="ledger-stats.ndjson")
    rows = ndjson(records)
    need([row["ledgerSequence"] for row in rows] == list(range(start, end + 1)) and
         all(row["_schema"] == "nebu.ledger_change_stats.v1" and row["network"] == "testnet" for row in rows),
         "unexpected origin schema, network or record range")
    state["checks"]["processor_schema_identity_and_bounds"] = "passed"

    write_json(stage / "source-manifest.json", {
        "provider": "public Stellar Testnet RPC, G2 traced capture", "capture_date_utc": "2026-12-26", "mode": "fixture",
        "rpc_response_sha256": FIXTURE["rpc_response_sha256"], "rpc_calls": calls,
        "headers": [{"sequence": row["sequence"], "hash": row["hash"]} for row in response["result"]["ledgers"]],
        "identity_basis": "G2 Testnet passphrase and Horizon header anchor; replay is loopback-only",
        "network_id": FIXTURE["network_id"], "chain_epoch": FIXTURE["chain_epoch"],
        "requested": [start, end], "observed": [rows[0]["ledgerSequence"], rows[-1]["ledgerSequence"]],
        "lcm": file_evidence(raw),
    })
    return {
        "coverage": "complete_for_captured_range", "result": "records",
        "schemas": {"output": "nebu.ledger_change_stats.v1", "adapter_manifest": index["result"]["manifest_digest"]},
        "counts": {"ledgers": adapter["records"], "output_rows": len(rows)},
        "requested_range": [start, end], "observed_range": [rows[0]["ledgerSequence"], rows[-1]["ledgerSequence"]],
    }


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("action", choices=["doctor", "smoke"])
    parser.add_argument("--bin-dir", type=Path, default=os.environ.get("NEBU_SHOWCASE_BIN_DIR"))
    parser.add_argument("--out", type=Path, help="unused output directory for smoke results")
    args = parser.parse_args()
    if args.action == "smoke" and args.out is None:
        parser.error("smoke requires --out NEW_DIR")
    if args.bin_dir is None:
        parser.error("set NEBU_SHOWCASE_BIN_DIR or pass --bin-dir")
    stage = None
    state = {"stages": {}, "checks": {}}
    report = {
        "_schema": "nebu.showcase.verification.v1", "example": "d0-smoke", "mode": "fixture",
        "pins": LOCK, "oracle": "g2-traced-testnet-v1", "coverage": "unknown",
        "execution": "failed", "validation": "failed", "result": "unknown",
        "warnings": ["Coverage applies only to the captured range and reference processor."],
    }
    started = time.monotonic()
    try:
        with tempfile.TemporaryDirectory(prefix="nebu-showcase-home-") as scratch:
            home = Path(scratch)
            config = home / "stellar"
            config.mkdir()
            (config / "config.toml").write_text("[settings]\ndotenv_parent_resolution = false\n")
            tools, version = doctor(args.bin_dir, home)
            if args.action == "doctor":
                print(f"{version}; Nebu {LOCK['nebu']['commit']}; Linux x86_64")
                return 0
            out = args.out.absolute()
            need(not out.exists() and not out.is_symlink(), "output path already exists")
            stage = Path(tempfile.mkdtemp(prefix=f".{out.name}.staging-", dir=out.parent))
            state["path"] = stage
            report.update(smoke(tools, home, state))
            report.update(execution="success", validation="passed")
        report.update(
            stage_exit_codes=state["stages"], checks=state["checks"], seconds=round(time.monotonic() - started, 3),
            artifacts={p.name: file_evidence(p) for p in sorted(stage.iterdir())},
        )
        write_json(stage / "verification.json", report)
        out.mkdir(mode=0o700)
        stage.replace(out)
        print(f"PASS: {report['counts']['ledgers']} captured Testnet ledgers, "
              f"{report['counts']['output_rows']} verified reference rows")
        return 0
    except (OSError, KeyError, ValueError, subprocess.SubprocessError) as err:
        if stage is not None and stage.is_dir():
            report.update(execution="failed", validation="failed", result="unknown", coverage="unknown",
                          stage_exit_codes=state["stages"], checks=state["checks"], error=str(err))
            write_json(stage / "verification.json", report)
            print(f"Failed staging retained at {stage}", file=sys.stderr)
        print(f"showcase: {err}", file=sys.stderr)
        return 1


if __name__ == "__main__":
    sys.exit(main())
