import copy
import gzip
import json
import os
from pathlib import Path
import subprocess
import sys
import tempfile
import unittest
from urllib.request import build_opener, ProxyHandler, Request

ROOT = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(ROOT / "common"))

from replay import replay
from showcase import FIXTURE, verify_raw


class ReplayTests(unittest.TestCase):
    def test_replay_rejects_scope_changes_and_repeat(self):
        observed = []
        opener = build_opener(ProxyHandler({}))
        exchange = ("getLedgers", {"startLedger": 24}, {"jsonrpc": "2.0", "id": 2, "result": {"ledgers": []}})
        with replay([exchange], observed) as endpoint:
            def rpc(start):
                body = json.dumps({"jsonrpc": "2.0", "id": 5,
                                   "method": "getLedgers", "params": {"startLedger": start}})
                with opener.open(Request(endpoint, data=body.encode()), timeout=3) as response:
                    return json.load(response)

            self.assertEqual(rpc(25)["error"]["code"], -32602)
            self.assertEqual(rpc(24), {"jsonrpc": "2.0", "id": 5, "result": {"ledgers": []}})
            self.assertEqual(rpc(24)["error"]["code"], -32602)
        self.assertEqual(observed, [
            {"error": "unexpected request"},
            {"method": "getLedgers", "params": {"startLedger": 24}},
            {"error": "unexpected request"},
        ])

    def test_truncated_and_gapped_sources_are_rejected(self):
        with gzip.open(ROOT / "fixtures/testnet-ledgers.rpc.json.gz", "rb") as source:
            response = json.load(source)
        start, end = FIXTURE["start"], FIXTURE["end"]
        with self.assertRaisesRegex(ValueError, "adapter output differs"):
            verify_raw(response, response["result"], b"", start, end)
        gapped = copy.deepcopy(response)
        gapped["result"]["ledgers"].pop()
        with self.assertRaisesRegex(ValueError, "gap"):
            verify_raw(gapped, gapped["result"], b"", start, end)


class RealSmokeTests(unittest.TestCase):
    def test_real_tools_and_no_overwrite(self):
        runner = ROOT / "common/showcase.py"
        env = {**os.environ, "STELLAR_NETWORK": "pubnet", "NEBU_NETWORK": "pubnet",
               "STELLAR_RPC_URL": "http://127.0.0.1:1", "NEBU_RPC_URL": "http://127.0.0.1:1"}
        with tempfile.TemporaryDirectory() as scratch:
            out = Path(scratch) / "result"
            argv = [sys.executable, str(runner), "smoke", "--out", str(out)]
            first = subprocess.run(argv, env=env, capture_output=True, text=True, timeout=45)
            self.assertEqual(first.returncode, 0, first.stderr)
            report = (out / "verification.json").read_bytes()
            self.assertEqual(json.loads(report)["counts"], {"ledgers": 2, "output_rows": 2})
            second = subprocess.run(argv, env=env, capture_output=True, text=True, timeout=45)
            self.assertEqual(second.returncode, 1, second.stderr)
            self.assertIn("output path already exists", second.stderr)
            self.assertEqual((out / "verification.json").read_bytes(), report)


if __name__ == "__main__":
    unittest.main()
