"""Shared pinned processor, captured source, and output handling for D1–D3."""

import gzip
import json
import os
from pathlib import Path
import shutil
import subprocess
import tempfile
import time

from replay import replay
from showcase import (
    LOCK, PASS, ROOT, digest, doctor, file_evidence, isolated_env, ndjson, need,
    run_stage, verify_raw, write_json,
)


def registry_tools(bin_dir, names, home):
    binaries = {}
    go = shutil.which("go")
    for name in names:
        binary = (bin_dir / name).resolve()
        info = subprocess.check_output(
            [go, "version", "-m", binary], cwd=home, env={**isolated_env(home), "GOTOOLCHAIN": "local"},
            text=True, timeout=5,
        )
        lines = {tuple(line.strip().split("\t")) for line in info.splitlines()[1:]}
        package = f"github.com/withObsrvr/nebu-processor-registry/processors/{name}/cmd/{name}"
        need(("path", package) in lines and
             ("build", "vcs.revision=" + LOCK["registry"]["commit"]) in lines and
             ("build", "vcs.modified=false") in lines, f"wrong pinned registry build for {name}")
        data = subprocess.check_output(
            [binary, "--describe-json"], cwd=home, env=isolated_env(home), timeout=5,
        )
        golden = ROOT / "fixtures/contracts" / f"{name}.descriptor.json"
        need(json.loads(data) == json.loads(golden.read_bytes()), f"{name} v1 descriptor drift")
        binaries[name] = binary
    return binaries


def read_capture(directory, name="ledger.rpc.json"):
    plain = directory / name
    if plain.is_file():
        with plain.open("rb") as handle:
            raw = handle.read((24 << 20) + 1)
    else:
        with gzip.open(directory / (name + ".gz"), "rb") as handle:
            raw = handle.read((24 << 20) + 1)
    need(len(raw) <= 24 << 20, "scenario capture exceeds 24 MiB")
    return raw


def acquire(tools, env, state, scenario_dir, source):
    path = state["path"]
    data = read_capture(scenario_dir)
    need(digest(data) == source["rpc_sha256"], "scenario capture checksum mismatch")
    (path / "rpc-response.json").write_bytes(data)
    response = json.loads(data)
    start, end = source["start"], source["end"]
    request = {"startLedger": start, "pagination": {"limit": end - start + 1}, "xdrFormat": "base64"}
    need(source["request"] == request and 0 <= end - start < 16, "invalid recorded range")
    calls = []
    config = Path(env["HOME"]) / "stellar"
    with replay([("getLedgers", request, response)], calls) as url:
        stdout = run_stage("stellar", [
            tools["stellar"], "--config-dir", config, "--no-cache", "ledger", "fetch", str(start),
            "--limit", str(end - start + 1), "--output", "json", "--xdr-format", "xdr",
            "--rpc-url", url, "--network-passphrase", PASS,
        ], state, env, stdout="ledger.json")
    need(calls == [{"method": "getLedgers", "params": request}], "unexpected fixture requests")
    raw = run_stage("adapter", [
        tools["stellar-ledger-adapter"], "--input-format", "stellar-cli-ledger-json-v1", "--network", "testnet",
        "--chain-epoch", source["chain_epoch"], "--expect-start", str(start), "--expect-end", str(end),
        "--evidence-file", path / "adapter.json",
    ], state, env, stdin="ledger.json", stdout="ledgers.xdr")
    verify_raw(response, json.loads(stdout.read_bytes()), raw.read_bytes(), start, end, source["lcm_sha256"])
    adapter = json.loads((path / "adapter.json").read_bytes())
    need(adapter["status"] == "complete" and adapter["network_id"] == digest(PASS.encode()) and
         adapter["chain_epoch"] == source["chain_epoch"], "adapter did not validate Testnet scope")
    write_json(path / "source-manifest.json", {
        **source, "network": "testnet", "network_id": digest(PASS.encode()),
        "identity_basis": "Public Testnet RPC and independent Horizon header anchor at capture",
        "scope": {"requested": [start, end], "observed": [adapter["first"], adapter["last"]]},
        "headers": [{"sequence": r["sequence"], "hash": r["hash"]} for r in response["result"]["ledgers"]],
        "framing": "stellar.lcm.concatenated-xdr.v1", "lcm": file_evidence(raw),
    })
    state["checks"]["captured_range_and_raw_byte_parity"] = "passed"
    return adapter["records"]


def processor(tools, env, state, name, schema, bounds, output):
    rows = ndjson(run_stage(name, [tools[name], "--network", "testnet", "--on-ledger-error", "strict", "-"],
                           state, env, stdin="ledgers.xdr", stdout=output))
    for row in rows:
        ledger = row.get("ledgerSequence") if "meta" not in row else row["meta"].get("ledgerSequence")
        need(row.get("_schema") == schema and row.get("network") == "testnet" and
             isinstance(ledger, int) and bounds[0] <= ledger <= bounds[1],
             f"{name} emitted outside the expected schema or source scope")
    return rows


def run_example(example, bin_dir, out, mode, default_fixture, names, verify, generate=None):
    need(not out.exists() and not out.is_symlink(), "output directory already exists")
    stage = Path(tempfile.mkdtemp(prefix=f".{out.name}.staging-", dir=out.absolute().parent))
    state = {"path": stage, "stages": {}, "checks": {}}
    started = time.monotonic()
    report = {
        "_schema": "nebu.showcase.verification.v1", "example": example, "mode": mode,
        "coverage": "unknown", "execution": "failed", "validation": "failed", "result": "unknown",
        "pins": LOCK, "warnings": ["Coverage refers only to the captured source and documented filters."],
    }
    try:
        with tempfile.TemporaryDirectory(prefix="nebu-showcase-home-") as scratch:
            home = Path(scratch)
            config = home / "stellar"
            config.mkdir()
            (config / "config.toml").write_text("[settings]\ndotenv_parent_resolution = false\n")
            tools, _ = doctor(bin_dir, home)
            tools.update(registry_tools(bin_dir, names, home))
            fixture = default_fixture if generate is None else generate(Path(scratch))
            scenario = json.loads((fixture / "scenario.json").read_bytes())
            write_json(stage / "scenario.json", scenario)
            ledgers = acquire(tools, isolated_env(home), state, fixture, scenario["source"])
            report.update(verify(tools, isolated_env(home), state, fixture, scenario))
            report["counts"]["captured_ledgers"] = ledgers
        report.update(execution="success", validation="passed")
        status = 0
    except (OSError, KeyError, ValueError, IndexError, subprocess.SubprocessError) as err:
        os.sys.stderr.write(f"{example}: {err}\nFailed staging retained at {stage}\n")
        report["error"] = str(err)
        status = 1
    report.update(stage_exit_codes=state["stages"], checks=state["checks"], seconds=round(time.monotonic() - started, 3),
                  artifacts={p.name: file_evidence(p) for p in sorted(stage.iterdir()) if p.is_file()})
    write_json(stage / "verification.json", report)
    if status == 0:
        out.mkdir(mode=0o700)
        stage.replace(out)
    return status
