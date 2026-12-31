#!/usr/bin/env python3
"""Generate disposable, bounded Testnet fixture transactions for D1 and D3."""

import argparse
import hashlib
import json
from pathlib import Path
import re
import sys
import tempfile

sys.path.insert(0, str(Path(__file__).resolve().parents[1] / "common"))
from showcase import doctor, need, write_json
from testnet import Testnet


def atomic_balance(account):
    values = [row["balance"] for row in account["balances"] if row["asset_type"] == "native"]
    value, = values
    integer, fraction = value.split(".")
    need(integer.isdecimal() and len(fraction) == 7 and fraction.isdecimal(), "unexpected Horizon XLM scale")
    return str(int(integer) * 10_000_000 + int(fraction))


def run(network, wasm, destination, index_capture):
    payer, merchant, fee_recipient = (network.fund(person) for person in ("payer", "merchant", "fee"))
    asset = network.cli(["contract", "id", "asset", "--asset", "native"])
    need(re.fullmatch(r"C[A-Z2-7]{55}", asset), "unexpected native SAC address")
    # Deploy from the exact reviewable local Wasm. The CLI may upload and
    # deploy in two submissions, so reserve both against the cap.
    network.reserve_transaction(2)
    contract = network.cli(["contract", "deploy", "--source-account", "payer", "--wasm", wasm])
    need(re.fullmatch(r"C[A-Z2-7]{55}", contract), "unexpected deployed contract ID")

    def counter():
        value = json.loads(network.cli(["contract", "invoke", "--id", contract, "--source-account", "payer",
                                       "--send=no", "--", "count"]))
        need(type(value) is int and value >= 0, "counter view returned an invalid value")
        return value

    def balances():
        return {address: atomic_balance(network.account(address)) for address in (payer, merchant, fee_recipient)}

    principal, fee = 12_500_000, 100_000

    def pay(reference):
        args = ["contract", "invoke", "--id", contract, "--source-account", "payer", "--send=yes",
                "--", "pay", "--reference", reference, "--payer", payer, "--merchant", merchant,
                "--fee-recipient", fee_recipient, "--asset", asset, "--principal", str(principal), "--fee", str(fee)]
        network.reserve_transaction()
        submission = {}
        with network.traced_submission(submission) as endpoint:
            invoked = network.cli(args, endpoint=endpoint)
        tx = submission.get("hash", "")
        return {"reference": reference, "hash": tx, "applied": network.applied(tx),
                "cli_return": json.loads(invoked)}

    before, pre_balances = counter(), balances()
    need(before == 0, "fresh contract counter was not zero")
    payment = pay("case1")
    after, post_balances = counter(), balances()
    need(after == 1, "applied payment did not advance the counter")
    need(int(post_balances[merchant]) - int(pre_balances[merchant]) == principal and
         int(post_balances[fee_recipient]) - int(pre_balances[fee_recipient]) == fee,
         "Horizon balance observations do not match the payment plan")
    ledger = payment["applied"]["ledger"]
    state = network.capture(ledger, ledger, destination)
    scenario = {
        "contract_id": contract, "asset": asset, "payer": payer, "merchant": merchant, "fee_recipient": fee_recipient,
        "wasm_sha256": hashlib.sha256(wasm.read_bytes()).hexdigest(),
        "network": "testnet", "reference": "case1", "principal_atomic": str(principal), "fee_atomic": str(fee),
        "payment": payment, "source": state, "balance_before": pre_balances, "balance_after": post_balances,
        "counter_before": before, "counter_after": after,
    }
    write_json(destination / "scenario.json", scenario)
    print(f"D1 captured Testnet ledger {ledger}, applied transaction {payment['hash']}")

    if index_capture is not None:
        payments = [payment, pay("case2"), pay("case2")]
        end = payments[-1]["applied"]["ledger"]
        source = network.capture(ledger, end, index_capture, max_ledgers=12)
        write_json(index_capture / "scenario.json", {
            "network": "testnet", "contract_id": contract, "asset": asset,
            "wasm_sha256": scenario["wasm_sha256"], "payments": payments, "source": source,
            "principal_atomic": str(principal), "fee_atomic": str(fee),
        })
        print(f"D3 captured {len(payments)} applied invocations in Testnet ledgers {ledger}–{end}")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--allow-testnet-writes", action="store_true", required=True)
    parser.add_argument("--bin-dir", type=Path, required=True)
    parser.add_argument("--wasm", type=Path, required=True)
    parser.add_argument("--out", type=Path, required=True)
    parser.add_argument("--index-capture", type=Path)
    args = parser.parse_args()
    try:
        need(args.wasm.is_file(), "build the pinned Wasm before funding Testnet identities")
        for destination in filter(None, [args.out, args.index_capture]):
            need(not destination.exists() and not destination.is_symlink(), "fixture output path must be unused")
            need(destination.parent.is_dir(), "fixture output parent does not exist")
        with tempfile.TemporaryDirectory(prefix="nebu-showcase-testnet-") as scratch:
            home = Path(scratch)
            config = home / "stellar"
            config.mkdir()
            (config / "config.toml").write_text("[settings]\ndotenv_parent_resolution = false\n")
            tools, _ = doctor(args.bin_dir, home)
            network = Testnet(tools["stellar"], home, funded_limit=3, transaction_limit=5)
            try:
                run(network, args.wasm.resolve(), args.out, args.index_capture)
            except (OSError, ValueError, KeyError, IndexError) as error:
                debug = home / "last-cli-error.log"
                if debug.is_file():
                    # The CLI was invoked only with disposable aliases and public identities.
                    print(debug.read_text()[:1800], file=sys.stderr)
                raise error
    except (OSError, ValueError, KeyError, IndexError) as err:
        print(f"D1 generation failed: {err}", file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())
