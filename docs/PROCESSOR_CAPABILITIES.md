# Processor capability manifests

The G1 reference pipeline includes three standalone executables.

| Processor | Input | Output |
|---|---|---|
| `ledger-change-stats` | Raw [Stellar ledger XDR](LEDGER_TRANSPORT.md) | `nebu.ledger_change_stats.v1` NDJSON |
| `ledger-change-filter` | `nebu.ledger_change_stats.v1` NDJSON | Same schema and digest for records selected by the ledger threshold |
| `ledger-change-file` | `nebu.ledger_change_stats.v1` NDJSON | New local JSONL file (no stdout data) |

Build them from the root with
`go build -o bin/ ./examples/processors/ledger-change-stats/cmd/...`.
Each supports `--describe-json --manifest-version 2`. Either argument order
and `--manifest-version=2` work. Bare `--describe-json` and explicit version
1 give the same v1 document. An unsupported version, or requesting a version
without `--describe-json`, is a usage error. Descriptor invocations bypass
the sink's required destination flag and have no execution side effects.

The [Draft 2020-12 schema](schemas/processor-capability-v2.schema.json)
describes the reference contract. A manifest version, processor release,
linked SDK, event schema and framing are separate identifiers.
The v2 wire schema covers the protobuf payload and the existing
`_schema`, `_nebu_version` and `network` fields. The old v1 descriptor uses
its original payload schema. Typed references require all the declared
ledger/count fields as unsigned 32-bit JSON integer tokens. NDJSON extension
fields are carried through with exact JSON number tokens. The manifest
declares the transform's same-as-input mapping and the sink's explicit
destination and file-close boundary. A failed sink can leave a partial file
and will refuse to overwrite it.

The output schema digest hashes the compact Go `encoding/json.Marshal`
serialization of `schema_definition` with SHA-256. Object keys sort
recursively by name, standard Go JSON string escaping applies, and there
is no trailing newline. This codec applies to the emitted JSON-safe schema
metadata. It does not define canonical event hashes or artifact attestation.

Flags come from Cobra. Safe static defaults can be included as strings in
Cobra's syntax. Known environment fallback names are included without their
values. `--max-record-bytes` is opt-in for these reference helpers and is
advertised in v2. Its absence from v1 preserves the prior description
contract. Raw XDR uses the legacy decoder when the option is zero. NDJSON
records are measured without their line ending. The reference transform
defaults to 65,536 bytes and the sink defaults to 10 MiB. Explicit zero
selects the corresponding legacy scanner behavior.

Unverified protocol or runtime ranges are `unknown`. A missing default
record limit or a non-JSON input schema digest is `null`. An identity
requirement does not imply the imported bytes establish that identity.
Conformance refs locate tests and imply no release attestation. Side-effect
declarations describe the executable and do not authorize its invocation.

The selector belongs to opted-in processors. Legacy callers, including
Flow's trusted v1 reader, retain the same bare v1 protocol. New remote
discovery will resolve metadata without invoking processors. Publishing a
trusted index, storing evidence and approving ontology/Lake bindings are
later gates.
