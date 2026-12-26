#!/usr/bin/env bash
# Offline verification against captured v30.1.0 output.
set -euo pipefail
cd "$(dirname "$0")/../.."
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
fixtures=internal/stellarinterop/testdata

bin=${NEBU_INTEROP_BIN_DIR:-"$tmp"}
if [[ -z ${NEBU_INTEROP_BIN_DIR:-} ]]; then
  go build -o "$bin/nebu" ./cmd/nebu
  go build -o "$bin/stellar-ledger-adapter" ./cmd/stellar-ledger-adapter
  go build -o "$bin/stellar-event-adapter" ./cmd/stellar-event-adapter
  go build -o "$bin/ledger-change-stats" ./examples/processors/ledger-change-stats/cmd/ledger-change-stats
  go build -o "$bin/ledger-change-filter" ./examples/processors/ledger-change-stats/cmd/ledger-change-filter
  go build -o "$bin/ledger-change-file" ./examples/processors/ledger-change-stats/cmd/ledger-change-file
else
  (cd "$bin" && sha256sum --strict -c SHA256SUMS)
  cmp "$bin/snapshot.json" internal/capabilityindex/snapshot.json
fi

gzip -dc "$fixtures/ledger-many.json.gz" > "$tmp/capture.json"
gzip -dc "$fixtures/archive.xdr.gz" > "$tmp/archive.xdr"
"$bin/stellar-ledger-adapter" --input-format stellar-cli-ledger-json-v1 \
  --network mainnet --chain-epoch public-archive-fixture \
  --expect-start 60200000 --expect-end 60200002 --evidence-file "$tmp/receipt.json" \
  < "$tmp/capture.json" > "$tmp/adapted.xdr"
cmp "$tmp/archive.xdr" "$tmp/adapted.xdr"
pipeline() {
  "$bin/ledger-change-stats" --network pubnet --on-ledger-error strict \
    | "$bin/ledger-change-filter" --min-ledger 60200001 \
    | "$bin/ledger-change-file" --out "$1"
}
pipeline "$tmp/direct.ndjson" < "$tmp/archive.xdr"
pipeline "$tmp/adapted.ndjson" < "$tmp/adapted.xdr"
cmp "$tmp/direct.ndjson" "$tmp/adapted.ndjson"
cmp <(jq -cS 'del(._nebu_version)' docs/evidence/g1/replay.ndjson) <(jq -cS 'del(._nebu_version)' "$tmp/adapted.ndjson")
test "$(wc -l < "$tmp/adapted.ndjson")" -eq 2
jq -e '.status == "complete" and .records == 3 and .network_checked_ledgers == 3' "$tmp/receipt.json" >/dev/null

# A CLI producer error fails the pipeline even if a downstream tool exits zero.
if (exit 1) | "$bin/stellar-ledger-adapter" --input-format stellar-cli-ledger-json-v1 \
  --network testnet --chain-epoch fixture --expect-start 1 --expect-end 1 \
  > "$tmp/error.xdr" 2> "$tmp/error.stderr"; then
  echo "adapter unexpectedly accepted empty upstream response" >&2
  exit 1
fi
test ! -s "$tmp/error.xdr"
test -s "$tmp/error.stderr"

"$bin/stellar-event-adapter" --input-format stellar-cli-events-json-v1 \
  --network mainnet --chain-epoch synthetic-fixture \
  < "$fixtures/events-varied.stdout" > "$tmp/events.ndjson"
jq -e -s 'length == 3 and all(.[]; .coverage == "unknown") and .[2].event.inSuccessfulContractCall == false' \
  "$tmp/events.ndjson" >/dev/null

"$bin/nebu" capabilities describe stellar-ledger-adapter --release 0.1.0 > "$tmp/adapter.json"
"$bin/nebu" capabilities compatible stellar-ledger-adapter > "$tmp/compatible.json"
"$bin/nebu" capabilities schema nebu.rpc_contract_event.v1 > "$tmp/schema.json"
jq -e '.result.manifest.id == "nebu.stellar-ledger-adapter"' "$tmp/adapter.json" >/dev/null
jq -e '.result.candidates[].manifest.id == "nebu.ledger-change-stats"' "$tmp/compatible.json" >/dev/null
jq -e '.result.schema_digest | startswith("sha256:")' "$tmp/schema.json" >/dev/null

# Explicitly verify trusted, locally built reference descriptors against the publication.
for processor in ledger-change-stats ledger-change-filter ledger-change-file stellar-ledger-adapter stellar-event-adapter; do
  "$bin/$processor" --describe-json --manifest-version 2 | jq -Sc . > "$tmp/compiled.json"
  "$bin/nebu" capabilities describe "$processor" --release 0.1.0 \
    | jq -Sc '.result.manifest' > "$tmp/indexed.json"
  cmp "$tmp/compiled.json" "$tmp/indexed.json"
done

# Discovery still works with an empty PATH and never invokes a matching binary.
mkdir "$tmp/untrusted" "$tmp/empty"
printf '#!/bin/sh\ntouch "%s"\nexit 98\n' "$tmp/untrusted-ran" > "$tmp/untrusted/stellar-ledger-adapter"
chmod +x "$tmp/untrusted/stellar-ledger-adapter"
PATH="$tmp/untrusted:$PATH" "$bin/nebu" capabilities describe stellar-ledger-adapter >/dev/null
PATH="$tmp/empty" "$bin/nebu" capabilities describe stellar-ledger-adapter >/dev/null
test ! -e "$tmp/untrusted-ran"

# Verify signal delivery while an inherited pipe is actually blocked.
python3 - "$bin" "$tmp/capture.json" "$fixtures/events-varied.stdout" <<'PYTEST'
import pathlib
import select
import signal
import subprocess
import sys
import tempfile
import time

root = pathlib.Path(sys.argv[1])
ledger, events = map(pathlib.Path, sys.argv[2:])
commands = (
    ([root / "stellar-ledger-adapter", "--input-format", "stellar-cli-ledger-json-v1",
      "--expect-start", "60200000", "--expect-end", "60200002"], ledger.read_bytes()),
    ([root / "stellar-event-adapter", "--input-format", "stellar-cli-events-json-v1"],
     events.read_bytes() * 2000),
)
for command, blocked_input in commands:
    command += ["--network", "mainnet", "--chain-epoch", "fixture"]
    with tempfile.TemporaryFile() as input_file:
        input_file.write(blocked_input)
        input_file.seek(0)
        for reading in (True, False):
            with subprocess.Popen(command, stdin=subprocess.PIPE if reading else input_file,
                                  stdout=subprocess.PIPE, stderr=subprocess.PIPE) as proc:
                try:
                    if reading:
                        time.sleep(0.1)
                    elif not select.select([proc.stdout], [], [], 5)[0]:
                        raise AssertionError("adapter did not write")
                    if proc.poll() is not None:
                        raise AssertionError("adapter was expected to be blocked")
                    proc.send_signal(signal.SIGTERM)
                    if proc.wait(timeout=5) != -signal.SIGTERM:
                        raise AssertionError("adapter did not terminate on SIGTERM")
                finally:
                    if proc.poll() is None:
                        proc.kill()
                        proc.wait()
PYTEST

echo "Stellar CLI capture replay, event evidence and metadata discovery passed"
