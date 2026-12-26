import json
from pathlib import Path
import subprocess
import tempfile
import unittest

RUNNER = Path(__file__).resolve().parents[1] / "application-index/run.sh"


class IndexIntegration(unittest.TestCase):
    def test_distinct_paths_and_duplicate_valued_payments(self):
        with tempfile.TemporaryDirectory() as directory:
            out = Path(directory) / "index"
            run = subprocess.run([RUNNER, "--out", out], capture_output=True, text=True, timeout=45)
            self.assertEqual(run.returncode, 0, run.stderr)
            self.assertTrue((out / "app.duckdb").is_file())
            self.assertTrue((out / "events.parquet").is_file())
            summary = json.loads((out / "query-results.json").read_bytes())
            self.assertEqual([r["payments"] for r in summary], [1, 2])
            independent_page = [json.loads(line) for line in (out / "rpc-events.ndjson").read_bytes().splitlines()]
            self.assertEqual(len({r["event"]["id"] for r in independent_page}), 3)
            self.assertTrue(all(r["coverage"] == "unknown" for r in independent_page))
