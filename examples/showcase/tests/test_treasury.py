import json
import os
from pathlib import Path
import shutil
import subprocess
import tempfile
import unittest

ROOT = Path(__file__).resolve().parents[1]
DEMO = ROOT / "treasury-reconciliation"


class TreasuryIntegration(unittest.TestCase):
    def test_real_reconciliation_and_duplicate_detection(self):
        with tempfile.TemporaryDirectory() as directory:
            scratch = Path(directory)
            out = scratch / "result"
            result = subprocess.run([DEMO / "run.sh", "--out", out], capture_output=True, text=True, timeout=45)
            self.assertEqual(result.returncode, 0, result.stderr)
            self.assertEqual(json.loads((out / "totals.json").read_bytes()),
                             json.loads((DEMO / "expected/totals.json").read_bytes()))
            duplicate = scratch / "duplicate"
            duplicate.mkdir()
            for name in ("scope.json", "expected-payments.csv", "transfers.ndjson"):
                shutil.copyfile(out / name, duplicate / name)
            scope = json.loads((out / "scope.json").read_bytes())
            rows = (out / "transfers.ndjson").read_bytes().splitlines()
            def scoped(raw):
                transfer = json.loads(raw).get("transfer", {})
                return (transfer.get("from"), transfer.get("assetIssuer")) == (scope["treasury"], scope["issuer"])
            row = next(raw for raw in rows if scoped(raw))
            with (duplicate / "transfers.ndjson").open("ab") as target:
                target.write(row + b"\n")
            sql = (DEMO / "reconcile.sql").read_text()
            binary = Path(os.environ["NEBU_SHOWCASE_BIN_DIR"]) / "duckdb"
            rejected = subprocess.run([binary, "-batch", "-bail", "test.duckdb"], input=sql, cwd=duplicate,
                                      capture_output=True, text=True, timeout=20)
            self.assertNotEqual(rejected.returncode, 0)
            self.assertIn("duplicate", rejected.stderr.lower())


if __name__ == "__main__":
    unittest.main()
