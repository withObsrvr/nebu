#!/usr/bin/env python3
"""Generate the scoped DEMOUSD reconciliation scenario on public Testnet."""

import argparse
import csv
from pathlib import Path
import sys
import tempfile

sys.path.insert(0, str(Path(__file__).resolve().parents[1] / "common"))
from showcase import doctor, need, write_json
from testnet import Testnet


def generate(network, destination):
    names = ("issuer", "other-issuer", "treasury", "merchant-a", "merchant-b", "merchant-c")
    accounts = {name: network.fund(name) for name in names}
    asset = "DEMOUSD:" + accounts["issuer"]
    alternate = "DEMOUSD:" + accounts["other-issuer"]

    def submit(command):
        network.reserve_transaction()
        submission = {}
        with network.traced_submission(submission) as endpoint:
            network.cli(command, endpoint=endpoint)
        tx = submission.get("hash", "")
        return {"hash": tx, "applied": network.applied(tx)}

    for account, line in [
        ("treasury", asset), ("merchant-a", asset), ("merchant-b", asset), ("merchant-c", asset),
        ("treasury", alternate), ("merchant-a", alternate),
    ]:
        submit(["tx", "new", "change-trust", "--source-account", account, "--line", line])

    def pay(sender, recipient, value, issued_asset):
        return submit(["tx", "new", "payment", "--source-account", sender,
                       "--destination", accounts[recipient], "--asset", issued_asset,
                       "--amount", str(value)])

    pay("issuer", "treasury", 2_000_000_000, asset)
    pay("other-issuer", "treasury", 100_000_000, alternate)

    examples = [
        ("INV-001", "merchant-a", 1_250_000_000, 1_250_000_000, asset),
        ("INV-002", "merchant-b", 500_000_000, 500_000_000, asset),
        ("INV-003", "merchant-c", 240_000_000, None, asset),
        ("INV-004", "merchant-b", 100_000_000, 90_000_000, asset),
        (None, "merchant-a", None, 70_000_000, asset),
        (None, "merchant-a", None, 30_000_000, alternate),
    ]
    records = []
    for reference, recipient, expected, observed, issued_asset in examples:
        receipt = pay("treasury", recipient, observed, issued_asset) if observed is not None else None
        records.append({"reference": reference, "recipient": accounts[recipient], "expected": expected,
                        "submitted": observed, "asset": issued_asset, "receipt": receipt})

    applied = [r["receipt"]["applied"]["ledger"] for r in records if r["receipt"]]
    source = network.capture(min(applied), max(applied), destination)
    write_json(destination / "scenario.json", {
        "network": "testnet", "source": source, "asset_code": "DEMOUSD",
        "issuer": accounts["issuer"], "other_issuer": accounts["other-issuer"],
        "treasury": accounts["treasury"], "records": records,
    })
    with (destination / "expected-payments.csv").open("w", newline="") as file:
        out = csv.writer(file, lineterminator="\n")
        out.writerow(["reference", "recipient", "amount_atomic", "transaction_hash"])
        for row in records:
            if row["reference"]:
                out.writerow([row["reference"], row["recipient"], row["expected"],
                              row["receipt"]["hash"] if row["receipt"] else ""])
    print(f"D2 captured Testnet ledgers {min(applied)}–{max(applied)} with five applied payment receipts")


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument("--allow-testnet-writes", action="store_true", required=True)
    parser.add_argument("--bin-dir", type=Path, required=True)
    parser.add_argument("--out", type=Path, required=True)
    args = parser.parse_args()
    try:
        need(not args.out.exists() and not args.out.is_symlink() and args.out.parent.is_dir(),
             "fixture output must be unused and have an existing parent")
        with tempfile.TemporaryDirectory(prefix="nebu-showcase-treasury-") as scratch:
            home = Path(scratch)
            (home / "stellar").mkdir()
            (home / "stellar/config.toml").write_text("[settings]\ndotenv_parent_resolution = false\n")
            tools, _ = doctor(args.bin_dir, home)
            network = Testnet(tools["stellar"], home, funded_limit=6, transaction_limit=13)
            generate(network, args.out)
    except (ValueError, OSError, KeyError) as err:
        print(f"D2 generation failed: {err}", file=sys.stderr)
        return 1
    return 0


if __name__ == "__main__":
    sys.exit(main())
