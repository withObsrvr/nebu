"""Bounded JSON-RPC replay of named exchanges captured from a real chain."""

from contextlib import contextmanager
from http.server import BaseHTTPRequestHandler, HTTPServer
import json
from threading import Thread


@contextmanager
def replay(exchanges, observed):
    """Serve exact method/params matches once, preserving captured result data."""
    remaining = list(exchanges)

    class Handler(BaseHTTPRequestHandler):
        def log_message(self, *_args):
            pass

        def do_POST(self):
            self.connection.settimeout(3)
            try:
                length = int(self.headers["Content-Length"])
                if not 0 < length <= 16384:
                    raise ValueError("request size")
                request = json.loads(self.rfile.read(length))
                if request["jsonrpc"] != "2.0":
                    raise ValueError("version")
                method = request["method"]
                params = request.get("params", {})
                request_id = request["id"]
                if type(request_id) not in (int, str):
                    raise ValueError("request ID")
            except (KeyError, OSError, TypeError, ValueError):
                self.send_error(400, "Invalid JSON-RPC request")
                return
            for index, (expected_method, expected_params, response) in enumerate(remaining):
                if (method, params) == (expected_method, expected_params):
                    del remaining[index]
                    observed.append({"method": expected_method, "params": expected_params})
                    body = json.dumps({**response, "id": request_id}, separators=(",", ":")).encode()
                    break
            else:
                observed.append({"error": "unexpected request"})
                body = json.dumps({
                    "jsonrpc": "2.0", "id": request_id,
                    "error": {"code": -32602, "message": "Unexpected or repeated fixture request"},
                }).encode()
            self.send_response(200)
            self.send_header("Content-Type", "application/json")
            self.send_header("Content-Length", str(len(body)))
            self.end_headers()
            self.wfile.write(body)

    with HTTPServer(("127.0.0.1", 0), Handler) as server:
        worker = Thread(target=server.serve_forever, kwargs={"poll_interval": 0.05}, daemon=True)
        worker.start()
        try:
            yield f"http://127.0.0.1:{server.server_port}"
        finally:
            server.shutdown()
            worker.join()
