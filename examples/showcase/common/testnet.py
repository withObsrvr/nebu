"""Explicitly bounded public Testnet access for opt-in showcase generation."""

from contextlib import contextmanager
from http.server import BaseHTTPRequestHandler, HTTPServer
from threading import Thread

import base64
import hashlib
import json
from pathlib import Path
import re
import os
import shutil
import subprocess
import time
from urllib.parse import urlencode

from showcase import PASS, isolated_env, need


RPC = "https://soroban-testnet.stellar.org"
HORIZON = "https://horizon-testnet.stellar.org"
FRIENDBOT = "https://friendbot.stellar.org"
HEX64 = re.compile(r"[0-9a-f]{64}\Z")


def fetch(url, data=None, ceiling=24 << 20):
    curl = shutil.which("curl")
    need(curl is not None, "curl is required for an approved live capture")
    args = [curl, "-q", "--fail", "--silent", "--show-error", "--proto", "=https",
            "--max-time", "15", "--max-filesize", str(ceiling), "--noproxy", "*"]
    if data is not None:
        args += ["-H", "Content-Type: application/json", "--data-binary", "@-"]
    result = subprocess.run([*args, url], input=data or b"", capture_output=True,
                            env={"PATH": os.defpath}, timeout=18, check=False)
    need(result.returncode == 0 and len(result.stdout) <= ceiling,
         f"bounded public Testnet request failed ({result.returncode})")
    return result.stdout


def rpc(method, params=None):
    request = {"jsonrpc": "2.0", "id": 1, "method": method}
    if params is not None:
        request["params"] = params
    raw = fetch(RPC, json.dumps(request).encode())
    result = json.loads(raw)
    need("error" not in result and "result" in result, f"Testnet RPC failed: {method}")
    return raw, result["result"]


class Testnet:
    def __init__(self, stellar, home, funded_limit, transaction_limit):
        self.stellar = stellar
        self.home = home
        self.funded_limit = funded_limit
        self.transaction_limit = transaction_limit
        self.funded = 0
        self.submitted = 0
        self.env = isolated_env(home)
        self.config = home / "stellar"
        self.config.mkdir(exist_ok=True)
        (self.config / "config.toml").write_text("[settings]\ndotenv_parent_resolution = false\n")
        self.assert_network()
        health = rpc("getHealth")[1]
        self.anchor = int(health["latestLedger"]) - 1
        self.anchor_hash = self.header()["hash"]
        need(HEX64.fullmatch(self.anchor_hash), "invalid Testnet anchor")
        headers = rpc("getLedgers", {"startLedger": self.anchor, "pagination": {"limit": 1}, "xdrFormat": "base64"})[1]
        need([(r["sequence"], r["hash"]) for r in headers["ledgers"]] == [(self.anchor, self.anchor_hash)],
             "RPC and Horizon disagree on the Testnet epoch anchor")

    def assert_network(self):
        actual = rpc("getNetwork")[1]
        need(actual["passphrase"] == PASS and actual["protocolVersion"] == 30, "Testnet identity or protocol mismatch")

    def header(self):
        header = json.loads(fetch(f"{HORIZON}/ledgers/{self.anchor}"))
        need(header["sequence"] == self.anchor, "Horizon anchor ledger mismatch")
        return header

    @property
    def epoch(self):
        return f"testnet-anchor-{self.anchor}-{self.anchor_hash}"

    def confirm_epoch(self):
        self.assert_network()
        need(self.header()["hash"] == self.anchor_hash, "Testnet epoch changed")

    def cli(self, args, *, stdin=None, network=True, endpoint=RPC):
        argv = [self.stellar, "--config-dir", self.config, "--no-cache", *args]
        if network:
            network_flags = ["--rpc-url", endpoint, "--network-passphrase", PASS]
            if "--" in argv:
                split = argv.index("--")
                argv[split:split] = network_flags
            else:
                argv.extend(network_flags)
        result = subprocess.run(
            argv, input=stdin or "", capture_output=True, text=True,
            cwd=self.home, env=self.env, timeout=55, check=False,
        )
        if result.returncode != 0:
            # Do not echo the signing configuration or diagnostic payloads to the fixture.
            (self.home / "last-cli-error.log").write_text(result.stderr)
            raise ValueError(f"stellar {' '.join(map(str, args[:3]))} exited {result.returncode}")
        return result.stdout.strip()

    def fund(self, name):
        need(self.funded < self.funded_limit, "disposable Testnet funding budget reached")
        self.cli(["keys", "generate", name], network=False)
        address = self.cli(["keys", "address", name], network=False)
        need(re.fullmatch(r"G[A-Z2-7]{55}", address), "invalid disposable public account")
        self.funded += 1
        event = json.loads(fetch(f"{FRIENDBOT}?{urlencode({'addr': address})}"))
        need(event.get("successful") is True or isinstance(event.get("hash"), str), "Friendbot did not return a funding result")
        self.account(address)
        return address

    def account(self, address):
        need(re.fullmatch(r"G[A-Z2-7]{55}", address), "invalid public account")
        account = json.loads(fetch(f"{HORIZON}/accounts/{address}"))
        need(account["account_id"] == address, "account response identity mismatch")
        return account

    def reserve_transaction(self, count=1):
        need(self.submitted + count <= self.transaction_limit, "Testnet submission budget reached")
        self.confirm_epoch()
        self.submitted += count

    def apply(self, unsigned, signer):
        self.reserve_transaction()
        signed = self.cli(["tx", "sign", "--sign-with-key", signer], stdin=unsigned)
        base64.b64decode(signed, validate=True)
        tx = self.cli(["tx", "hash"], stdin=signed)
        need(HEX64.fullmatch(tx), "invalid CLI transaction hash")
        self.cli(["tx", "send"], stdin=signed)
        return tx, self.applied(tx)

    @contextmanager
    def traced_submission(self, submission):
        """Allow one CLI submission and the bounded read/simulation calls it needs."""
        allowed = {"getNetwork", "getLatestLedger", "getHealth", "getLedgerEntries",
                   "simulateTransaction", "sendTransaction", "getTransaction"}
        calls = []
        sent = False

        class Handler(BaseHTTPRequestHandler):
            def log_message(self, *_args):
                pass

            def do_POST(self):
                nonlocal sent
                self.connection.settimeout(3)
                try:
                    size = int(self.headers["Content-Length"])
                    need(0 < size <= 256 << 10, "CLI request size")
                    raw = self.rfile.read(size)
                    request = json.loads(raw)
                    method = request["method"]
                    need(method in allowed and len(calls) < 24, "unexpected CLI request")
                    calls.append(method)
                    if method == "sendTransaction":
                        need(not sent, "CLI attempted a second submission")
                        sent = True
                    payload = fetch(RPC, raw)
                    response = json.loads(payload)
                    if method == "sendTransaction":
                        result = response.get("result", {})
                        tx = result.get("hash", "")
                        if HEX64.fullmatch(tx):
                            submission["hash"] = tx
                            submission["status"] = result["status"]
                except (KeyError, OSError, ValueError):
                    self.send_error(400, "Testnet submission trace rejected the request")
                    return
                self.send_response(200)
                self.send_header("Content-Type", "application/json")
                self.send_header("Content-Length", str(len(payload)))
                self.end_headers()
                self.wfile.write(payload)

        with HTTPServer(("127.0.0.1", 0), Handler) as server:
            worker = Thread(target=server.serve_forever, kwargs={"poll_interval": 0.05}, daemon=True)
            worker.start()
            try:
                yield f"http://127.0.0.1:{server.server_port}"
            finally:
                server.shutdown()
                worker.join()

    def applied(self, tx):
        need(HEX64.fullmatch(tx), "missing submitted transaction hash")
        for _ in range(10):
            _, result = rpc("getTransaction", {"hash": tx})
            if result["status"] != "NOT_FOUND":
                need(result["status"] == "SUCCESS" and result.get("resultXdr"), "transaction was not applied successfully")
                if "txHash" in result:
                    need(result["txHash"] == tx, "applied receipt hash mismatch")
                return result
            time.sleep(1)
        raise ValueError("applied transaction receipt was unavailable")

    def capture(self, start, end, directory: Path, max_ledgers=16):
        self.confirm_epoch()
        need(self.anchor <= start <= end and end - start < max_ledgers, "capture range exceeds Testnet scope")
        query = {"startLedger": start, "pagination": {"limit": end - start + 1}, "xdrFormat": "base64"}
        data, capture = rpc("getLedgers", query)
        need([r["sequence"] for r in capture["ledgers"]] == list(range(start, end + 1)), "incomplete Testnet capture")
        raw = b"".join(base64.b64decode(row["metadataXdr"], validate=True) for row in capture["ledgers"])
        directory.mkdir(exist_ok=False)
        (directory / "ledger.rpc.json").write_bytes(data)
        return {"rpc_sha256": hashlib.sha256(data).hexdigest(), "lcm_sha256": hashlib.sha256(raw).hexdigest(),
                "start": start, "end": end, "chain_epoch": self.epoch, "anchor": self.anchor,
                "anchor_hash": self.anchor_hash, "request": query}
