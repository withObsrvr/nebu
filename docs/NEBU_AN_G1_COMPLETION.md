# Nebu Next G1 completion report

G1 closes the reference runtime and processor capability work accepted after
[G0](NEBU_AN_BASELINE.md). It is ready for review on the feature branch. The
existing release policy and [public stability commitments](STABILITY.md)
continue to apply. No release or production change was made.

## Final compatibility matrix

| Surface | G1 result | Evidence |
|---|---|---|
| Legacy processor descriptions | Bare `--describe-json` retains v1 bytes for the existing ledger origin. Explicit v1 returns the same bytes. The new reference executables each have v1 goldens. V2 is opt-in. | Compiled executable comparisons in `TestProcessorContracts` and `TestReferencePipeline`. |
| V2 ledger origin | Raw ledger input and versioned NDJSON output. Manifest declares input requirements, flags, execution conditions, effects and unknown limits. | `ledger-change-stats` golden, inline output schema validation and raw replay. |
| V2 transform | Typed NDJSON input and same output schema. It selects by sequence and preserves exact extension number tokens. | `ledger-change-filter` golden, matching schema digest, selection and exact-number tests. |
| V2 sink | Typed input, no stdout data, explicit local file destination and file-close completion. Existing files are refused. | `ledger-change-file` golden, matching digest, empty stdout, output failure and alias tests. |
| Raw ledger stream | `stellar.lcm.concatenated-xdr.v1` documents the existing byte stream. No prefix or wire change. | Existing fetch byte parity tests, decoded two-record fixture, exact byte-limit and truncated-last-record cases. |
| Runtime failures and cancellation | Output failure stops the origin even when upstream stdin stays open. Existing CLI exit meanings apply, including 130 on caught interruption and Unix SIGPIPE on a closed stdout pipe. | Real subprocesses, `/dev/full`, closed stdout pipe, SIGINT/SIGTERM, and one terminal record or an explicit missing-terminal outcome. |
| Record budgets | Reference processors offer bounded reads. Legacy wrappers and their scanner defaults retain their existing behavior. | Exact-boundary XDR and CRLF NDJSON, oversized input, explicit large valid JSON record, typed diagnostics. |
| Config and secrets | Legacy environment/flag precedence remains. Structured status reports fixed messages and codes. V2 declares safe defaults and environment names only. | Precedence tests, credential-shaped sentinel exclusion, no status-file creation during introspection. |
| Flow and APIs | Flow's v1 observer accepts the additive terminal code. Existing delivery receipts, status identities and protobufs retain their meaning. | G0 Flow suites, extra actual-stream decoder check, stable API snapshots. |
| Extension and discovery | Local reference executables are optional. No external executable probing was added to capability discovery. | G1 changes are confined to Nebu. G2 remote capability lookup must be metadata-only. |

## Test and replay evidence

`just ci` passed, including race/short tests, API snapshots, toolchain,
stream ownership and secret scan. The executable contract tests build
references from this checkout. They exercise schema validation, output and
status isolation, malformed input and subprocess cancellation without
Stellar CLI or a live Stellar endpoint. Linux exercises actual closed-pipe
and output-error cases. G0's registry and Flow compatibility evidence
continues to apply to the same pinned revisions.

Replay used the prior public-archive fixture for ledgers 60200000–60200002.
It made no network requests. The origin produced three records, and its
stdout matched the G0 build byte-for-byte at the same build stamp. The
pipeline selected ledgers 60200001 and 60200002. The terminal file matched
the corresponding G0 rows as canonical compact JSON objects. All three
stages wrote separate status files. Sink stdout was empty.

```bash
set -o pipefail
ledger-change-stats --quiet --status-file "$scratch/origin.ndjson" - < "$fixture" |
  ledger-change-filter --quiet --status-file "$scratch/filter.ndjson" --min-ledger 60200001 |
  ledger-change-file --quiet --status-file "$scratch/sink.ndjson" --out "$scratch/result.jsonl"
```

| Artifact | SHA-256 |
|---|---|
| Captured XDR fixture | `7c1345b28bc047cddfb50a02f6833edb2913b927a8af3cc3af4165a06837bec0` |
| Identical G0/G1 origin stdout | `6aa4d5004a2ac74c8298f39cea578a199303d6b9bfe8ae38f8ff5d9aef6eb5e6` |
| Filtered sink file | `9cd9ca50576d1a130bde1a06b5be28b12fae6f5e29a387ed1171c754c11e3036` |

The bench uses the same fixture, Go 1.26.12 and build stamp on the G0
machine. Fifteen interleaved samples per build gave these medians.

| Metric | G0 | G1 |
|---|---:|---:|
| Bare v1 describe | 11.83 ms | 11.40 ms |
| Piped three-ledger replay | 46.86 ms | 48.18 ms |
| Peak RSS during replay | 56,420 KiB | 56,192 KiB |

The median piped replay was 2.8% slower in this bounded sample. Longer
histories and release artifacts need separate measurements.

## Remaining limits and next gates

- V2 reference contracts are declarations for three compiled examples.
  Registry-wide migration, immutable artifact pins, attestation and trust
  selection remain G2 work. Preserve the existing v1 descriptor protocol.
- Existing ledger helpers and external executables retain legacy best-effort
  behavior. Additional diagnostic categories, configurable RPC budgets and
  richer progress counters require broader rollout. A missing terminal record
  remains unknown. A terminal success is not a coverage receipt.
- The file sink is local and intentionally small in scope. Failed runs can
  leave partial output. It provides no sync, transactional publication or
  exactly-once promise. Enterprise delivery and portable verification stay
  with the later evidence contract and Flow boundaries.
- Keep legacy configuration precedence. An explicit-first mode requires an
  opt-in interface and documented migration before adoption.
- G2 starts with Stellar CLI **v30.1.0** captures and independent native-byte
  comparisons. An upstream version pin alone is not interoperability
  certification. Metadata-only discovery is required for remote selection.
- Ontology definitions and Lake semantic bindings are evidence-backed
  proposals. Initial domain steward approval is required before treating a
  definition or binding as governed.

The [replay rows](evidence/g1/replay.ndjson), [benchmark output](evidence/g1/benchmark.json), and [merge-gate log](evidence/g1/ci.log.txt) are included for review. The log records the accepted implementation at commit `2f95300`.
