# Stellar CLI interoperability

Build the optional adapters from the Nebu source checkout. The adapters read
stdin, write data to stdout and report errors on stderr. Nebu and its
processors can still run independently of Stellar CLI.

```bash
go install ./cmd/nebu ./cmd/stellar-ledger-adapter ./cmd/stellar-event-adapter
go install ./examples/processors/ledger-change-stats/cmd/ledger-change-stats
go install ./examples/processors/ledger-change-stats/cmd/ledger-change-filter
go install ./examples/processors/ledger-change-stats/cmd/ledger-change-file
```

## Raw ledger pipeline

This offline pipeline starts from the captured output of the pinned Stellar
CLI v30.1.0 binary. It stages data until the captured range has validated,
then processes it with the existing origin, transform and sink. The source
identity and epoch label are explicit. Substitute a freshly confirmed
identity, anchored epoch and inclusive range when accepting a new capture.

```bash
set -euo pipefail
scratch=$(mktemp -d)
gzip -dc internal/stellarinterop/testdata/ledger-many.json.gz > "$scratch/capture.json"
stellar-ledger-adapter --input-format stellar-cli-ledger-json-v1 \
  --network mainnet --chain-epoch public-archive-fixture \
  --expect-start 60200000 --expect-end 60200002 \
  --evidence-file "$scratch/receipt.json" \
  < "$scratch/capture.json" > "$scratch/ledgers.xdr"

ledger-change-stats --network pubnet --on-ledger-error strict < "$scratch/ledgers.xdr" \
  | ledger-change-filter --min-ledger 60200001 \
  | ledger-change-file --out "$scratch/result.ndjson"

jq -e '.status == "complete" and .records == 3' "$scratch/receipt.json"
jq -r '.ledgerSequence' "$scratch/result.ndjson"
```

The capture came from
`stellar ledger fetch 60200000 --limit 3 --output json --xdr-format xdr`
against a local RPC fixture. `json-formatted` also works. The default
`--xdr-format json` produces a different projection and is rejected. The
adapter checks base64, full XDR consumption, LCM header equality, ledger
header hash, close time, inclusive range and inter-ledger hash linkage. It
compares envelope hashes against transaction processing hashes with the
specified network passphrase on nonempty ledgers. Empty ledgers carry no
such transaction evidence. This check establishes consistency with the
supplied network on checked records. Network endpoint provenance and epoch
must come from separate evidence.

The adapter forwards the exact source bytes in
[`stellar.lcm.concatenated-xdr.v1`](LEDGER_TRANSPORT.md). An optional receipt
records the emitted digest, byte and record counts, expected range, observed
source bounds and cursor, network check count, and completion status.
`complete` means every requested ledger in that capture passed the checks.
Gaps, duplicates, incomplete pages and extra records fail. Byte ceilings
default to 16 MiB for decoded LCM and 64 MiB for the JSON capture. Capture in
smaller batches for larger ranges.

Stdout can contain a prefix if a later record or output fails. Keep
`pipefail` enabled. Treat a missing receipt, a partial receipt, or any
nonzero stage exit as a failed run and discard the staged result. A receipt
path must be writable and unused. Diagnostics and receipts travel separately
from the raw byte stream.

## Event pipeline

The `stellar events --output json` capture is a separate NDJSON source. The
adapter emits `nebu.rpc_contract_event.v1`, with the original object under
`event`. It validates base64 ScVal XDR present in `topic` or `value`.
Known fixtures preserve 64-bit and 128-bit values without conversion
through JSON floating point. The adapter rejects human text and decoded
value projections outside the pinned contract.

```bash
stellar-event-adapter --input-format stellar-cli-events-json-v1 \
  --network mainnet --chain-epoch synthetic-fixture \
  < internal/stellarinterop/testdata/events-varied.stdout \
  | jq -c 'select(.event.type == "contract")'
```

The envelope preserves missing fields, explicit nulls, source IDs, booleans
and unknown source fields. In pinned CLI output the RPC pagination cursor
and response bounds are absent. Keep request parameters alongside captures
when they matter. Coverage stays `unknown`, including for an empty response.
This schema carries source-scoped evidence. Send event output to event-aware
consumers, which can use `event.contractId`, `event.txHash`, and other
present source fields. The event adapter assigns neither an operation index
nor a canonical economic interpretation.

## Metadata-only discovery

```bash
nebu capabilities search 'ledger' --kind adapter
nebu capabilities describe stellar-ledger-adapter --release 0.1.0
nebu capabilities compatible stellar-ledger-adapter
nebu capabilities schema nebu.rpc_contract_event.v1
```

These commands return JSON from the versioned
[capability snapshot](../internal/capabilityindex/snapshot.json). The
compatibility query compares declared ports, including the schema digest
where one exists. Binary LCM ports reference the pinned Stellar SDK/XDR
contract and carry a null JSON Schema digest. Full composition validation,
including identity configuration and effects, requires more evidence.

You can supply a snapshot obtained separately using `--snapshot FILE
--snapshot-digest sha256:HEX`. The pin is the SHA-256 of the exact file
bytes. Manifest and schema digests use compact JSON with sorted object keys
and Go JSON escaping. The loader checks snapshot, manifest and schema
digests before returning results, refuses duplicate ID/release pairs and
conflicting schema definitions, and excludes revoked entries. The response
includes the publication timestamp. An `unverified` entry is a metadata
declaration. Artifact provenance and install authorization are outside
this interface. Discovery performs no network reads, installation or
processor invocation. Legacy `nebu list` and `nebu describe` retain their
existing behavior.

The snapshot can be reproduced with
`python3 scripts/generate-capability-snapshot.py`. See the
[G2 verification report](NEBU_AN_G2_VERIFICATION.md) for the captures,
checks and certification limits.

A reviewer can inspect the same publication from an immutable source
revision. Obtain the commit and snapshot checksum from the review evidence,
download just the metadata, and pass the expected checksum independently
to Nebu.

```bash
curl --fail --silent --show-error --max-time 15 \
  "https://raw.githubusercontent.com/withObsrvr/nebu/$COMMIT/internal/capabilityindex/snapshot.json" \
  -o "$scratch/snapshot.json"
nebu capabilities --snapshot "$scratch/snapshot.json" --snapshot-digest "$SNAPSHOT_SHA" \
  describe stellar-ledger-adapter --release 0.1.0
```

To stage and verify the matching binaries from a clean source checkout,
run `scripts/stage-g2-artifacts.sh /absolute/new/staging-directory`. The
script verifies the bundled snapshot, portable checksum inventory, v2
descriptors and end-to-end pipeline. Staging is separate from discovery.

Browse the [Stellar CLI examples](examples/index.html) for independently verified fixture workflows.
