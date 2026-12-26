import json
from pathlib import Path
import subprocess
import tempfile
import unittest

RUNNER = Path(__file__).resolve().parents[1] / "contract-verification/run.sh"


class ContractIntegration(unittest.TestCase):
    def test_applied_fixture_and_wrong_expectation(self):
        with tempfile.TemporaryDirectory() as directory:
            root = Path(directory)
            positive = subprocess.run([RUNNER, "--out", root / "good"], capture_output=True, text=True, timeout=45)
            self.assertEqual(positive.returncode, 0, positive.stderr)
            result = json.loads((root / "good/contract-verification.json").read_bytes())
            self.assertEqual(result["observed"]["principal"], "12500000")
            self.assertEqual(result["observed"]["fee"], "100000")
            self.assertEqual(result["counter"], {"before": 0, "after": 1})
            negative = subprocess.run([RUNNER, "--out", root / "bad", "--expect-principal", "12500001"],
                                      capture_output=True, text=True, timeout=45)
            self.assertEqual(negative.returncode, 1)
            self.assertIn("principal: expected 12500001, observed 12500000", negative.stderr)
            self.assertFalse((root / "bad").exists())
            (staged,) = root.glob(".bad.staging-*")
            report = json.loads((staged / "verification.json").read_bytes())
            self.assertEqual(report["validation"], "failed")
            self.assertEqual(report["coverage"], "unknown")

    def test_live_requires_write_approval(self):
        denied = subprocess.run([RUNNER, "--mode", "testnet", "--out", "/unused"],
                                capture_output=True, text=True, timeout=5)
        self.assertNotEqual(denied.returncode, 0)
