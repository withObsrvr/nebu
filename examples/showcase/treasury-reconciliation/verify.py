#!/usr/bin/env python3
"""Reconcile synthetic payment expectations with exact observed DEMOUSD movements."""

import argparse
from collections import Counter, defaultdict
import json
import os
from pathlib import Path
import shutil
import subprocess
import sys

HERE = Path(__file__).resolve().parent
sys.path.insert(0, str(HERE.parent / "common"))
from duck import duckdb, execute
from scenario import processor, run_example
from showcase import PASS, need, run_stage, write_json


def compare_receipt(tools, env, state, record, index, treasury):
    receipt = record["receipt"]
    hash_id = receipt["hash"]
    applied = receipt["applied"]
    need(applied["status"] == "SUCCESS" and applied["txHash"] == hash_id, "missing applied treasury receipt")
    label = f"native-payment-{index}"
    (state["path"] / f"{label}.b64").write_text(applied["envelopeXdr"] + "\n")
    prefix = [tools["stellar"], "--config-dir", Path(env["HOME"]) / "stellar"]
    result = run_stage(label + "-hash", [*prefix, "tx", "hash", "--network-passphrase", PASS],
                       state, env, stdin=f"{label}.b64")
    need(result.read_text().strip() == hash_id, "treasury envelope hash mismatch")
    decoded = run_stage(label, [*prefix, "xdr", "decode", "--input", "single-base64", "--type", "TransactionEnvelope"],
                        state, env, stdin=f"{label}.b64", stdout=f"{label}.json")
    tx = json.loads(decoded.read_bytes())["tx"]["tx"]
    operation, = tx["operations"]
    body = operation["body"]["payment"]
    need(tx["source_account"] == treasury and body["destination"] == record["recipient"] and
         int(body["amount"]) == record["submitted"], "native treasury payment does not match the recorded scenario")
    asset = next(iter(body["asset"].values()))
    need(f"{asset['asset_code'].rstrip(chr(0))}:{asset['issuer']}" == record["asset"], "native payment issuer mismatch")
    return hash_id


def verify(tools, env, state, fixture, scenario, db, require_clean):
    path = state["path"]
    source = scenario["source"]
    model = scenario["records"]
    scope = {key: scenario[key] for key in ("treasury", "asset_code", "issuer")}
    asset = scope["asset_code"] + ":" + scope["issuer"]
    rows = processor(tools, env, state, "token-transfer", "nebu.token_transfer.v1",
                     (source["start"], source["end"]), "transfers.ndjson")
    write_json(path / "scope.json", scope)
    shutil.copyfile(fixture / "expected-payments.csv", path / "expected-payments.csv")
    expected_csv = (HERE / "reconcile.sql").read_text()
    run = execute(db, path, "treasury.duckdb", expected_csv, state, "reconcile")
    (path / "sql.stdout").write_text(run)
    observed = json.loads((path / "reconciliation.json").read_bytes())
    totals = json.loads((path / "totals.json").read_bytes())

    oracle = {}
    aggregate = defaultdict(lambda: [0, 0, 0])
    ignored_alternate = 0
    for i, record in enumerate(model):
        receipt = record["receipt"]
        tx = compare_receipt(tools, env, state, record, i, scope["treasury"]) if receipt else None
        if record["asset"] != asset:
            require = [row for row in rows if row["meta"].get("txHash") == tx and
                       row.get("transfer", {}).get("assetIssuer") == scenario["other_issuer"]]
            need(len(require) == 1, "same-code alternate-issuer movement not observed in raw input")
            ignored_alternate += 1
            continue
        expected, applied = record["expected"], record["submitted"]
        status = "unexpected" if expected is None else "missing" if applied is None else "matched" if applied == expected else "amount_mismatch"
        oracle[(record["reference"], tx)] = (
            status, record["recipient"], str(expected) if expected is not None else None,
            str(applied) if applied is not None else None, str((applied or 0) - (expected or 0)),
        )
        aggregate[status][0] += 1
        aggregate[status][1] += expected or 0
        aggregate[status][2] += applied or 0
    actual = {(r["reference"], r["transaction_hash"]): (r["status"], r["recipient"], r["expected_atomic"],
                                                            r["observed_atomic"], r["delta_atomic"]) for r in observed}
    need(len(actual) == len(observed) and actual == oracle, "reconciliation rows do not match the independent scenario and receipt oracle")
    need(totals == [{"status": status, "count": n, "expected_atomic": str(e),
                     "observed_atomic": str(o), "delta_atomic": str(o - e)}
                    for status, (n, e, o) in sorted(aggregate.items())],
         "reconciliation totals do not match independent exact arithmetic")
    need(ignored_alternate == 1, "fixture must prove alternate issuer exclusion")
    state["checks"]["native_applied_payments_and_exact_reconciliation"] = "passed"
    state["checks"]["same_code_different_issuer_excluded"] = "passed"
    summary = Counter(row["status"] for row in observed)
    if require_clean:
        need(set(summary) == {"matched"}, "required clean reconciliation but found differences")
    print("PASS: " + ", ".join(f"{count} {status}" for status, count in sorted(summary.items())))
    return {
        "coverage": "complete_for_captured_range", "result": "records",
        "filters": scope, "schemas": ["nebu.token_transfer.v1"],
        "oracle": "synthetic internal expectations, applied native envelopes and independent Python integer reconciliation",
        "counts": {"raw_movements": len(rows), "reconciliation_rows": len(observed), **summary},
    }


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--mode", choices=["fixture", "testnet"], default="fixture")
    parser.add_argument("--allow-testnet-writes", action="store_true")
    parser.add_argument("--require-clean", action="store_true")
    parser.add_argument("--bin-dir", type=Path, default=os.environ.get("NEBU_SHOWCASE_BIN_DIR"))
    parser.add_argument("--out", required=True, type=Path)
    args = parser.parse_args()
    if args.bin_dir is None:
        parser.error("set NEBU_SHOWCASE_BIN_DIR or pass --bin-dir")
    if (args.mode == "testnet") != args.allow_testnet_writes:
        parser.error("testnet mode requires --allow-testnet-writes, fixture mode never writes to Testnet")
    try:
        db = duckdb(args.bin_dir)

        def generate(scratch):
            output = scratch / "captured"
            subprocess.run([sys.executable, HERE / "generate.py", "--allow-testnet-writes", "--bin-dir",
                            args.bin_dir, "--out", output], check=True, timeout=700)
            return output

        return run_example(
            "treasury-reconciliation", args.bin_dir, args.out, args.mode, HERE / "fixtures",
            ("token-transfer",),
            lambda *params: verify(*params, db, args.require_clean),
            generate if args.mode == "testnet" else None,
        )
    except (ValueError, OSError) as err:
        print(f"treasury-reconciliation: {err}", file=sys.stderr)
        return 1


if __name__ == "__main__":
    sys.exit(main())
