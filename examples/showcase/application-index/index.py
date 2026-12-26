#!/usr/bin/env python3
"""Build and independently verify a bounded local Soroban event index."""

import argparse
from collections import Counter
import json
import os
from pathlib import Path
import subprocess
import sys

HERE = Path(__file__).resolve().parent
sys.path.insert(0, str(HERE.parent / "common"))
sys.path.insert(0, str(HERE.parent / "contract-verification"))
from duck import duckdb, execute
from replay import replay
from scenario import processor, run_example
from showcase import PASS, digest, ndjson, need, run_stage, write_json
from testnet import rpc
from verify import decode, paid_events, parse_payout


def write_rows(path, rows):
    path.write_text("".join(json.dumps(row, separators=(",", ":")) + "\n" for row in rows))


def capture_page(directory):
    """Called only after the explicit Testnet generator completed the scoped writes."""
    scenario = json.loads((directory / "scenario.json").read_bytes())
    scope = scenario["source"]
    query = {"startLedger": scope["start"], "endLedger": scope["end"] + 1,
             "filters": [{"type": "contract", "contractIds": [scenario["contract_id"]], "topics": []}],
             "pagination": {"limit": 12}, "xdrFormat": "base64"}
    network, info = rpc("getNetwork")
    need(info["passphrase"] == PASS and info["protocolVersion"] == 30, "Testnet event endpoint identity changed")
    raw, page = rpc("getEvents", query)
    need(len(page["events"]) == len(scenario["payments"]) and
         all(scope["start"] <= e["ledger"] <= scope["end"] for e in page["events"]), "unexpected live event page")
    (directory / "network.rpc.json").write_bytes(network)
    (directory / "events.rpc.json").write_bytes(raw)
    write_json(directory / "events-request.json", query)


def event_page(tools, env, state, fixture, scenario):
    path = state["path"]
    capture = json.loads((fixture / "events.rpc.json").read_bytes())
    network = json.loads((fixture / "network.rpc.json").read_bytes())
    request = json.loads((fixture / "events-request.json").read_bytes())
    expected = capture["result"]["events"]
    need(network["result"]["passphrase"] == PASS and network["result"]["protocolVersion"] == 30,
         "captured RPC event source identity mismatch")
    need(request["startLedger"] == scenario["source"]["start"] and
         request["endLedger"] == scenario["source"]["end"] + 1 and request["xdrFormat"] == "base64" and
         request["filters"] == [{"type": "contract", "contractIds": [scenario["contract_id"]], "topics": []}] and
         0 < len(expected) <= request["pagination"]["limit"] <= 12,
         "RPC event capture request is outside the declared scope")
    need(all(request["startLedger"] <= row["ledger"] < request["endLedger"] and
             row["contractId"] == scenario["contract_id"] for row in expected), "RPC event page contains an unexpected event")
    served = {field: request[field] for field in ("startLedger", "filters")}
    served["pagination"] = {"limit": len(expected)}
    observed = []
    with replay([("getNetwork", {}, network), ("getEvents", served, capture)], observed) as url:
        cli = run_stage("stellar-events", [
            tools["stellar"], "--config-dir", Path(env["HOME"]) / "stellar", "--no-cache",
            "events", "--start-ledger", str(request["startLedger"]), "--count", str(len(expected)),
            "--output", "json", "--type", "contract", "--id", scenario["contract_id"],
            "--rpc-url", url, "--network-passphrase", PASS,
        ], state, env, stdout="rpc-cli.ndjson")
    # The pinned CLI may attempt a continuation after reaching its displayed
    # limit. The fixture sends a defined RPC error and permits no extra reads.
    need(observed[:2] == [{"method": "getNetwork", "params": {}}, {"method": "getEvents", "params": served}]
         and observed[2:] in ([], [{"error": "unexpected request"}]), "unexpected CLI event acquisition")
    need(ndjson(cli) == expected, "CLI changed the captured event objects")
    output = ndjson(run_stage("event-adapter", [
        tools["stellar-event-adapter"], "--input-format", "stellar-cli-events-json-v1",
        "--network", "testnet", "--chain-epoch", scenario["source"]["chain_epoch"],
    ], state, env, stdin="rpc-cli.ndjson", stdout="rpc-events.ndjson"))
    need([row["event"] for row in output] == expected and all(
        row["_schema"] == "nebu.rpc_contract_event.v1" and row["coverage"] == "unknown" and
        row["identity"]["chain_epoch"] == scenario["source"]["chain_epoch"] for row in output
    ), "event adapter changed the RPC evidence or coverage")
    write_json(path / "rpc-source.json", {"capture_request": request, "replay_requests": observed,
                                         "cursor": capture["result"]["cursor"], "coverage": "unknown"})
    write_rows(path / "rpc-index.ndjson", [
        {"source_event_id": row["event"]["id"], "ledger": row["event"]["ledger"],
         "tx_hash": row["event"]["txHash"], "contract_id": row["event"]["contractId"],
         "coverage": row["coverage"], "topic_xdr": row["event"]["topic"],
         "value_xdr": row["event"]["value"], "evidence": row}
        for row in output
    ])
    state["checks"]["rpc_page_preserved_with_unknown_coverage"] = "passed"
    return expected


def verify(tools, env, state, fixture, scenario, db):
    path = state["path"]
    scope = scenario["source"]
    bounds = scope["start"], scope["end"]
    discover = run_stage("nebu-capabilities", [tools["nebu"], "capabilities", "compatible", "stellar-ledger-adapter"],
                         state, env, stdout="capabilities.json")
    need(json.loads(discover.read_bytes())["result"]["candidates"], "no declared G2 ledger consumer")
    raw = processor(tools, env, state, "contract-events", "nebu.contract_events.v1", bounds, "all-events.ndjson")
    transfers = processor(tools, env, state, "token-transfer", "nebu.token_transfer.v1", bounds, "all-transfers.ndjson")
    selected = [row for row in raw if row["contractId"] == scenario["contract_id"] and row["eventType"] == "paid"]
    need(len(selected) == len(scenario["payments"]) and len(selected) < len(raw), "event scope did not isolate the expected applications")
    reference_counts = Counter()
    projected = []
    for i, payment in enumerate(scenario["payments"]):
        tx, receipt = payment["hash"], payment["applied"]
        need(receipt["status"] == "SUCCESS" and receipt["txHash"] == tx, "missing applied receipt for indexed event")
        native = decode(tools, env, state, "TransactionMeta", receipt["resultMetaXdr"], f"native-meta-{i}")
        event, = paid_events(native)
        need(event["contract_id"] == scenario["contract_id"], "native paid event belongs to another contract")
        payload = parse_payout(event["body"]["v0"])
        need(payload["reference"] == payment["reference"] and payload["principal"] == scenario["principal_atomic"]
             and payload["fee"] == scenario["fee_atomic"], "native event payload differs from the applied scenario")
        row, = [x for x in selected if x["transactionHash"] == tx]
        need(row["inSuccessfulTx"] is True and row["type"] == "CONTRACT" and row["ledgerSequence"] == receipt["ledger"],
             "index must contain only applied events tied to receipts")
        data = decode(tools, env, state, "ScVal", row["dataXdr"], f"event-data-{i}")
        need(data == event["body"]["v0"]["data"] and row["topicDecoded"] == [{"symbolValue": "paid"}, {"symbolValue": "v1"}],
             "processor event differs from native applied XDR")
        moves = [x["transfer"] for x in transfers if x["meta"].get("txHash") == tx and
                 x["meta"].get("inSuccessfulTx") is True and x.get("transfer")]
        need(len(moves) == 2 and sorted(m["amount"] for m in moves) ==
             sorted([payload["principal"], payload["fee"]]), "alternative processor disagrees with payment amounts")
        network_id = digest(PASS.encode())
        identity = ":".join(map(str, [network_id, scope["chain_epoch"], row["ledgerSequence"], tx,
                                      row["operationIndex"], row["eventIndex"]]))
        projected.append({
            "network_id": network_id, "chain_epoch": scope["chain_epoch"], "ledger": row["ledgerSequence"],
            "tx_hash": tx, "contract_id": row["contractId"], "source_event_id": identity, "event_type": "paid:v1",
            "reference": payload["reference"], "principal_atomic": payload["principal"], "fee_atomic": payload["fee"],
            "applied": True, "source_capture_sha256": scope["rpc_sha256"],
            "topic_xdr": row["topicXdr"], "value_xdr": row["dataXdr"], "evidence": row,
        })
        reference_counts[payload["reference"]] += 1
    need(len({row["source_event_id"] for row in projected}) == len(projected), "duplicate native source occurrence")
    page = event_page(tools, env, state, fixture, scenario)
    reference = {row["tx_hash"]: row for row in projected}
    need(len(page) == len(reference) and {r["txHash"] for r in page} == set(reference),
         "event page and native oracle have different transaction sets")
    for row in page:
        full = reference[row["txHash"]]
        need((row["ledger"], row["contractId"], row["topic"], row["value"]) ==
             (full["ledger"], full["contract_id"], full["topic_xdr"], full["value_xdr"]),
             "shared event fields differ between full ledger and RPC evidence")
    write_rows(path / "events.ndjson", projected)
    execute(db, path, "app.duckdb", (HERE / "index.sql").read_text(), state, "index")
    reopened = execute(db, path, "app.duckdb", """
.mode json
SELECT count(*) AS differing FROM (
    (SELECT * FROM contract_events EXCEPT ALL SELECT * FROM read_parquet('events.parquet'))
    UNION ALL
    (SELECT * FROM read_parquet('events.parquet') EXCEPT ALL SELECT * FROM contract_events)
);
SELECT count(*) AS rows FROM rpc_events WHERE coverage='unknown';
""", state, "reopen")
    need([json.loads(line) for line in reopened.splitlines()] ==
         [[{"differing": 0}], [{"rows": len(page)}]], "reopened database or Parquet differs")
    expected = [{"reference": r, "payments": n, "principal_atomic": str(n * int(scenario["principal_atomic"])),
                 "fee_atomic": str(n * int(scenario["fee_atomic"]))} for r, n in sorted(reference_counts.items())]
    need(json.loads((path / "query-results.json").read_bytes()) == expected, "SQL results differ from native event oracle")
    state["checks"]["native_events_and_reopened_parquet"] = "passed"
    print(f"PASS: {len(projected)} applied events, {len(page)} RPC observations, verified DuckDB and Parquet")
    return {"coverage": "complete_for_captured_range", "result": "records", "rpc_coverage": "unknown",
            "oracle": "native applied receipts, exact shared RPC values and logical database/Parquet comparison",
            "filters": {"contract": scenario["contract_id"], "event_type": "paid:v1"},
            "counts": {"contract_events": len(projected), "rpc_events": len(page), "all_events": len(raw),
                       "alternate_processor_movements": len(transfers)},
            "schemas": ["nebu.contract_events.v1", "nebu.rpc_contract_event.v1"]}


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--mode", choices=["fixture", "testnet"], default="fixture")
    parser.add_argument("--allow-testnet-writes", action="store_true")
    parser.add_argument("--wasm", type=Path)
    parser.add_argument("--bin-dir", type=Path, default=os.environ.get("NEBU_SHOWCASE_BIN_DIR"))
    parser.add_argument("--out", type=Path, required=True)
    args = parser.parse_args()
    if args.bin_dir is None:
        parser.error("set NEBU_SHOWCASE_BIN_DIR or pass --bin-dir")
    if args.mode == "testnet" and not (args.allow_testnet_writes and args.wasm and args.wasm.is_file()):
        parser.error("testnet requires explicit write approval and the built --wasm")
    if args.mode == "fixture" and args.allow_testnet_writes:
        parser.error("fixture mode never writes on chain")

    def generate(scratch):
        target = scratch / "index-source"
        subprocess.run([sys.executable, HERE.parent / "contract-verification/generate.py",
                        "--allow-testnet-writes", "--bin-dir", args.bin_dir, "--wasm", args.wasm.resolve(),
                        "--out", scratch / "contract-source", "--index-capture", target], check=True, timeout=700)
        capture_page(target)
        return target

    try:
        db = duckdb(args.bin_dir)
        return run_example("application-index", args.bin_dir, args.out, args.mode, HERE / "fixtures",
                           ("contract-events", "token-transfer"), lambda *params: verify(*params, db),
                           generate if args.mode == "testnet" else None)
    except (OSError, ValueError) as err:
        print(f"application-index: {err}", file=sys.stderr)
        return 1


if __name__ == "__main__":
    sys.exit(main())
