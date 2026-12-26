#!/usr/bin/env python3
"""Replay and independently verify the ShowcasePayment transaction."""

import argparse
import json
import os
from pathlib import Path
import subprocess
import sys

HERE = Path(__file__).resolve().parent
sys.path.insert(0, str(HERE.parent / "common"))
from scenario import processor, run_example
from showcase import PASS, need, run_stage, write_json


def decode(tools, env, state, kind, value, label):
    (state["path"] / f"{label}.xdr.b64").write_text(value + "\n")
    result = run_stage(label, [tools["stellar"], "--config-dir", Path(env["HOME"]) / "stellar",
                               "xdr", "decode", "--type", kind, "--input", "single-base64"],
                       state, env, stdin=f"{label}.xdr.b64", stdout=f"{label}.json")
    return json.loads(result.read_bytes())


def paid_events(native):
    return [event for op in native["v4"]["operations"] for event in op["events"]
            if event["type"] == "contract"
            and event["body"]["v0"]["topics"] == [{"symbol": "paid"}, {"symbol": "v1"}]]


def parse_payout(body):
    result = {}
    for field in body["data"]["map"]:
        key = field["key"]["symbol"]
        need(key not in result and len(field["val"]) == 1, "ambiguous paid event payload")
        result[key] = next(iter(field["val"].values()))
    return result


def checks(tools, env, state, _fixture, scenario, expected_principal):
    scope, payment = scenario["source"], scenario["payment"]
    tx, receipt = payment["hash"], payment["applied"]
    ledger = receipt["ledger"]
    need(receipt["status"] == "SUCCESS" and receipt["txHash"] == tx and scope["start"] <= ledger <= scope["end"],
         "missing applied receipt for the scoped transaction")
    (state["path"] / "envelope.xdr.b64").write_text(receipt["envelopeXdr"] + "\n")
    hash_file = run_stage("tx-hash", [
        tools["stellar"], "--config-dir", Path(env["HOME"]) / "stellar",
        "tx", "hash", "--network-passphrase", PASS,
    ], state, env, stdin="envelope.xdr.b64")
    need(hash_file.read_text().strip() == tx, "applied envelope differs from the expected transaction hash")
    result = decode(tools, env, state, "TransactionResult", receipt["resultXdr"], "applied-result")
    need("tx_success" in result["result"] and int(result["fee_charged"]) > 0, "native transaction result disagrees")
    state["checks"]["applied_receipt_and_envelope_hash"] = "passed"
    native = decode(tools, env, state, "TransactionMeta", receipt["resultMetaXdr"], "applied-meta")
    expected = {
        "reference": scenario["reference"], "payer": scenario["payer"], "merchant": scenario["merchant"],
        "fee_recipient": scenario["fee_recipient"], "asset": scenario["asset"],
        "principal": expected_principal, "fee": scenario["fee_atomic"],
    }
    native_paid = paid_events(native)
    need(len(native_paid) == 1 and native_paid[0]["contract_id"] == scenario["contract_id"], "missing native paid event")
    actual = parse_payout(native_paid[0]["body"]["v0"])
    for key, value in expected.items():
        need(actual.get(key) == value, f"{key}: expected {value}, observed {actual.get(key)}")
    need(set(actual) == set(expected), "unexpected paid payload field")
    state["checks"]["native_paid_event_and_exact_amounts"] = "passed"

    bounds = (scope["start"], scope["end"])
    transfers = processor(tools, env, state, "token-transfer", "nebu.token_transfer.v1", bounds, "transfers.ndjson")
    events = processor(tools, env, state, "contract-events", "nebu.contract_events.v1", bounds, "events.ndjson")
    paid = [row for row in events if row["contractId"] == scenario["contract_id"] and row["transactionHash"] == tx
            and row["type"] == "CONTRACT" and row["topicDecoded"] == [{"symbolValue": "paid"}, {"symbolValue": "v1"}]]
    need(len(paid) == 1 and paid[0]["inSuccessfulTx"] is True and paid[0]["ledgerSequence"] == ledger,
         "missing applied Nebu paid event")
    rendered = decode(tools, env, state, "ScVal", paid[0]["dataXdr"], "projected-paid")
    need(rendered == native_paid[0]["body"]["v0"]["data"], "Nebu paid event differs from applied metadata")
    scoped = [row for row in transfers if row["meta"].get("txHash") == tx]
    accounts = {expected["payer"], expected["merchant"], expected["fee_recipient"]}
    moves = [row for row in scoped if "transfer" in row and
             accounts.intersection({row["transfer"]["from"], row["transfer"]["to"]})]
    for row in scoped:
        for variant in ("mint", "burn", "clawback"):
            movement = row.get(variant, {})
            need(not accounts.intersection({movement.get("from"), movement.get("to")}),
                 f"unexpected {variant} affecting a scenario account")
    intended = {
        (expected["payer"], expected["merchant"], expected["principal"]),
        (expected["payer"], expected["fee_recipient"], expected["fee"]),
    }
    need(len(moves) == 2 and all(
        row["meta"].get("inSuccessfulTx") is True and row["meta"]["ledgerSequence"] == ledger and
        row["transfer"]["assetType"] == "native" and row["transfer"]["assetCode"] == "XLM" and
        not row["transfer"]["assetIssuer"] for row in moves
    ), "unexpected scoped movement or asset")
    need({(row["transfer"]["from"], row["transfer"]["to"], row["transfer"]["amount"]) for row in moves} == intended,
         "Nebu observed movements differ from the expected payer, recipients or amounts")
    need(len({row["meta"]["eventId"] for row in moves}) == 2 and len(scoped) < len(transfers),
         "missing distinct movement identities or unrelated fixture activity")
    state["checks"]["nebu_paid_and_scoped_movements"] = "passed"
    before, after = scenario["balance_before"], scenario["balance_after"]
    for person, field in [("merchant", "principal"), ("fee_recipient", "fee")]:
        address = expected[person]
        need(int(after[address]) - int(before[address]) == int(expected[field]), "independent recipient balance mismatch")
    need(scenario["counter_after"] - scenario["counter_before"] == 1 and payment["cli_return"] == scenario["counter_after"],
         "counter delta differs from applied call result")
    state["checks"]["independent_recipient_balances_and_counter"] = "passed"
    write_json(state["path"] / "contract-verification.json", {
        "transaction": tx, "contract": scenario["contract_id"], "ledger": ledger, "asset": "test XLM",
        "unit": "atomic", "decimals": 7, "expected": expected, "observed": actual,
        "counter": {"before": scenario["counter_before"], "after": scenario["counter_after"]},
        "network_fee_atomic": result["fee_charged"], "status": "pass",
    })
    print(f"PASS: {expected['principal']} principal + {expected['fee']} service fee (atomic test XLM), counter +1")
    return {
        "coverage": "complete_for_captured_range", "result": "records",
        "filters": {"transaction": tx, "owned_accounts": sorted(accounts), "asset": "native XLM"},
        "oracle": "applied receipt, native event XDR and independent Horizon recipient balances and counter",
        "counts": {"raw_movements": len(transfers), "scoped_movements": len(moves), "raw_events": len(events), "paid_events": len(paid)},
        "schemas": ["nebu.token_transfer.v1", "nebu.contract_events.v1"],
    }


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--mode", choices=["fixture", "testnet"], default="fixture")
    parser.add_argument("--allow-testnet-writes", action="store_true")
    parser.add_argument("--wasm", type=Path)
    parser.add_argument("--bin-dir", type=Path, default=os.environ.get("NEBU_SHOWCASE_BIN_DIR"))
    parser.add_argument("--out", type=Path, required=True)
    parser.add_argument("--expect-principal", help="Override the expected atomic amount for a negative assertion")
    args = parser.parse_args()
    if args.bin_dir is None:
        parser.error("set NEBU_SHOWCASE_BIN_DIR or pass --bin-dir")
    if args.mode == "testnet" and not (args.allow_testnet_writes and args.wasm and args.wasm.is_file()):
        parser.error("testnet requires --allow-testnet-writes and a locally built --wasm")
    if args.mode == "fixture" and args.allow_testnet_writes:
        parser.error("write approval is valid only with --mode testnet")

    def generate(scratch):
        target = scratch / "captured"
        subprocess.run([sys.executable, HERE / "generate.py", "--allow-testnet-writes",
                        "--bin-dir", args.bin_dir, "--wasm", args.wasm.resolve(), "--out", target],
                       check=True, timeout=600)
        return target

    def verify(tools, env, state, fixture, scenario):
        return checks(tools, env, state, fixture, scenario, args.expect_principal or scenario["principal_atomic"])

    try:
        return run_example("contract-verification", args.bin_dir, args.out, args.mode, HERE / "fixtures",
                           ("token-transfer", "contract-events"), verify,
                           generate if args.mode == "testnet" else None)
    except (OSError, ValueError) as err:
        print(f"contract-verification: {err}", file=sys.stderr)
        return 1


if __name__ == "__main__":
    sys.exit(main())
