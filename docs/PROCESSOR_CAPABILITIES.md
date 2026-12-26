# Processor capability manifest pilot

The G1 pilot is opt-in on `ledger-change-stats`. Run
`ledger-change-stats --describe-json --manifest-version 2` for capabilities.
Either argument order and `--manifest-version=2` work.
Bare `--describe-json` and explicit version 1 return the existing description.
An unsupported version, or a version requested without `--describe-json`,
is a usage error. The version selector never starts processing. It takes no
credentials and creates no status file.

The [Draft 2020-12 schema](schemas/processor-capability-v2.schema.json)
describes the pilot. Manifest version is distinct from processor release,
linked SDK version, output event schema and transport framing. The
`stellar.lcm.concatenated-xdr.v1` input is a sequence of raw XDR
LedgerCloseMeta records with no structural wrapper. The output uses one JSON
object per line, with the existing event schema, version and network fields.
The protobuf-derived output schema includes those wire metadata fields in v2.
The v1 schema document still describes the protobuf payload.

The output schema digest hashes the compact Go `encoding/json.Marshal`
serialization of `schema_definition` with SHA-256. Object keys sort
recursively by name, standard Go JSON string escaping applies, and there
is no trailing newline. The inline schema uses JSON-safe numbers. This
pilot codec applies to the emitted schema metadata. Canonical event hashing,
general-purpose metadata normalization and artifact attestation are separate
contracts.

This is a local declaration from the selected binary. It declares typed
flags using the same Cobra registrations as v1. Defaults are omitted from
v2 in this pilot because some are environment-derived. Unverified protocol
or runtime ranges are `unknown`, and a missing measured record limit or
non-JSON input schema digest is `null`. Identity lists conditions for
verification. The XDR stream itself supplies no chain epoch. The manifest
identifies configured output effects and does not authorize them.

The selector is confined to opted-in processors. Existing consumers such as
`nebu describe` and Flow's trusted v1 probes still request the same bare v1
document. A central v2 index, pinned artifact validation, and descriptors for
transforms and sinks remain later G1/G2 work. The pilot must not be used as
proof of source coverage, semantic certification or processor trust.

## Verification of the pilot

The offline executable test builds the real origin, compares v1 and v2
goldens, validates the manifest and emitted records against JSON Schema,
checks the schema digest, and rejects an invalid manifest and an event
missing its schema ID. It exercises two synthetic XDR ledgers and a
truncated second ledger. The latter retains exit 1 and records
`TRUNCATED_STREAM`. An additional local check fed the new failure stream
to Flowctl's existing portable observer, which accepted the v1 status
records including the additively coded terminal.

On the [G0 archive fixture](NEBU_AN_BASELINE.md#revisions-and-verification),
baseline and candidate `ledger-change-stats --quiet -` produced identical
stdout (three records, SHA-256
`6aa4d5004a2ac74c8298f39cea578a199303d6b9bfe8ae38f8ff5d9aef6eb5e6`).
Both tools used Go 1.26.12 and the same `g1-parity` build stamp. Fifteen
interleaved samples per build on the G0 machine gave these medians.

| Measurement | G0 | G1 pilot |
|---|---:|---:|
| Bare describe wall time | 10.81 ms | 11.29 ms |
| Three-ledger process wall time | 45.45 ms | 45.19 ms |
| Peak resident set in three-ledger run | 56,676 KiB | 55,488 KiB |

This short local comparison covers startup and one warm bounded workload.
Longer workloads, backpressure and platform acceptance are still required
before G1 closes.
