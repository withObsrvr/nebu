# Nebu Next baseline and delivery sequence

G0 decision record, 2026-12-26. This records the state before the G1 changes.
“Satisfied” means the named behavior is present, “extend” means an existing
surface should be retained and extended, and “missing” means the inspected
revision has no equivalent. None of these designations certifies a release.

## Revisions and verification

| Repository | Inspected revision | Notes |
|---|---|---|
| Nebu | `6b975b346335b5784f219dc74dd9dc79e766ea89` | Remote main includes PRs 103 and 104. The user's checkout remains on `db70ec6df58752c59fb8bbdf704eea8a03831971`. The baseline build reports `v0.8.1-8-g6b975b3`. |
| Processor registry | `8fafc3deeaff3c049628ad12662ef9f060151e11` | Main matches Nebu's pin `v0.0.0-20261214163202-8fafc3deeaff`. Open PRs [45](https://github.com/withObsrvr/nebu-processor-registry/pull/45) (flat asset shape and issuer filtering) and [21](https://github.com/withObsrvr/nebu-processor-registry/pull/21) (vulnerability scanning) are outside the baseline. |
| Flowctl | `0b53ffdf197875b06f781144274c7588308e469f` | Portable runner, trusted descriptor probes, status observer and bounded delivery. |
| Flow-proto | `cf509a665891d584928e49d7826df2806de7c877` | Flowctl pins v0.1.3. An untracked modernization draft was outside the checked-in baseline. |
| Stellar-extract | `e5906dc4a2c01485db0fd98de35613cc4d6d52d1` (local HEAD), `e0dc585de230d90ddace822b452a4e2c321fa06d` (native replay sources) | The inspected working copies of `native_ledger.go` and `native_changes.go` are untracked at local HEAD and match their blobs in local `origin/main` at `e0dc585`. The native replay comparison is attributed to that revision. Nebu and stellar-extract pin go-stellar-sdk v0.9.0. |

GitHub reported no open PRs in Nebu, Flowctl or Flow-proto at inspection.
Local tools were Go 1.26.12 linux/amd64, just 1.51.0, Nix 2.34.8 and jq
1.8.2. The Ubuntu CI workflow pins just 1.43.1 and gitleaks 8.30.1 and reads
Go from `go.mod`. Separate workflows check API stability, release
configuration, SBOMs, and documentation. Docs smoke uses public network
sources and is separate from the default merge gate.

- Nebu's baseline `just ci` passed, including race/short tests, API
  snapshots, stream ownership and the secret scan. The sandbox initially
  blocked the RPC fixture listener and Go's version-cache write. Re-running
  the unchanged gate with loopback access passed.
- `go test -short ./...` passed in each of token-transfer, contract-events,
  amount-filter and json-file-sink. Flowctl's `go test -short
  ./internal/portable ./internal/runner` passed. Flow-proto's `go test
  -short ./...` compiled its Go packages, which report no test files.
- Built CLI help and captured bare descriptions with a minimal environment.
  Tested the pinned processor binaries from the earlier published-module
  build. No live ledger query, installation from untrusted sources,
  release, or deployment was part of this baseline. Full network tests,
  lint, and a release build were outside this baseline run. The current
  shell has no golangci-lint or Stellar CLI on PATH.
- Replayed a pre-existing public-archive fixture for ledgers 60200000–60200002.
  XDR SHA-256 `7c1345b28bc047cddfb50a02f6833edb2913b927a8af3cc3af4165a06837bec0`.
  Token-transfer produced 2,285 objects and ledger-change-stats produced
  three. Record counts here describe observed output. The fetch test uses
  independently assembled expected concatenated bytes, and the origin
  tests cover multiple ledgers, empty input and a truncated last ledger.
- Seven process-start-to-exit samples per processor on an AMD Ryzen 9
  7940HS, with captured stdout, reported medians of 59.85 ms for
  token-transfer and 46.69 ms for ledger-change-stats. These are warm,
  three-ledger reference measurements. Use a same-toolchain, interleaved
  comparison before deciding whether a regression exceeds the charter's
  target. Peak memory and longer-run throughput still need measurements.

## Compatibility and requirement matrix

| Contract | Status at G0 | What to preserve and what to add |
|---|---|---|
| AN-000 Unix and ownership | Satisfied | Standalone processors and ordinary pipes work. Stable interfaces and snapshots live under `.api/`. Keep orchestration in Flow and Lake certification in Lake. |
| AN-001 execution and CLI | Extend | Existing standalone help, version and bare describe are offline. Nebu has `fetch`, `list`, `describe`, `install`, `new` and legacy `resume`. `fetch` accepts positional inclusive bounds, `--last`, `--follow`, `--mode`, RPC/archive flags and checkpoints. Standard origins own separate ledger flags and XDR stdin/file modes. Transforms/sinks use object NDJSON. Preserve numeric exits 0, 1, 2, 3, 4, 8 and 130. Explicit diagnostics, uniform output-write handling, configurable record limits, machine-readable readiness, and some signal/alias checks remain. |
| AN-001 config and status | Extend | `fetch` resolves endpoint/network as environment, flag, default. Authorization on `--rpc-header` wins over `NEBU_RPC_AUTH`. Origins bind endpoint/network flags and read `NEBU_RPC_AUTH`; `--last` has `NEBU_LAST` fallback. Keep these precedence rules on legacy paths. Explicit-first policy needs a separate compatibility decision. `nebu.status.v1` already has run/component IDs and lifecycle. Processor status and errors need hardening. Network labels inferred from available transaction evidence are weaker than verified network and epoch identity. |
| AN-002 v1 descriptors/schema | Satisfied in part | Retain `--describe-json`, `_schema`, `_nebu_version`, protobuf-derived Draft 2020-12 shapes and the human catalogue in [schemas.html](schemas.html). The v1 shape describes the protobuf payload in proto-backed origins and may omit JSON Schema for map processors. Flag enumeration is incomplete for argv pre-parsers such as token-transfer's `--unified-events`. An absent schema means unknown unless the processor contract supplies that information. |
| AN-002 versioned capabilities | Missing | Negotiate v2 separately from release/schema version. Add typed ports, framing, effects, conditional flags, execution and resource guarantees, digest, semantics and evidence. A v1 descriptor and a declarer's claims have different evidentiary weight. |
| AN-003 registry/discovery/trust | Extend | Root and embedded YAML plus one GitHub registry selected by `NEBU_REGISTRY`, cached by URL, with built-in precedence. `list --json` is a legacy flat list. `describe --json` can execute an installed binary and fall back to catalogue metadata. `install` handles local source, Go modules and checksum-verified prebuilt artifacts. Add immutable JSON index, exact pin/digests, offline metadata inspection without binary execution, search, trust, revocation and locks. Use a separate versioned response for the index. |
| AN-004 existing raw path | Satisfied | Raw fetch writes consecutive self-decoding XDR `LedgerCloseMeta` objects with no extra prefix, delimiter, batch wrapper or network identity. Shared stdin decoder reads records until boundary EOF and rejects incomplete records. Keep framing and name it `stellar.lcm.concatenated-xdr.v1` in new contracts. |
| AN-004 Stellar CLI adapters | Missing | The [manual](https://developers.stellar.org/docs/tools/cli/stellar-cli) and [RPC docs](https://developers.stellar.org/docs/data/apis/rpc/api-reference/methods/getEvents) establish command surfaces, not byte framing. [Stellar CLI v30.1.0](https://github.com/stellar/stellar-cli/releases/tag/v30.1.0) is an upstream release candidate for fixtures. No CLI release is certified by this baseline. Capture pinned 1/many/zero/error responses and independent byte parity at G2. Decoded events and Flow envelopes cannot substitute for raw stdin XDR. |
| AN-005 validation and planning | Extend through reuse | Flow checks portable topology, stage IDs and declared schema edges, and can probe explicitly selected trusted binaries with an empty environment and capped output. It does not prove field semantics, effects, framing or coverage. Add a static Nebu validator/lock using indexed metadata. Flow can consume that contract at handoff. |
| AN-006 evidence and coverage | Extend | Runtime strict/best-effort and coverage count ledger processing problems. Fetch checkpoint v1 records range and last written ledger, and direct file output is synced before checkpoint advance. Flow already has opt-in source/sink delivery receipts and a scoped SQLite commit ledger. Add source identity, epoch, scope, artifact digests and separate execution/coverage/validation/result/publication dimensions. Earlier pipe stages cannot assert sink commit. |
| AN-007 skill and integration | Extend | Packaged `skills/nebu/SKILL.md`, reference, trigger evals and generated public variants exist. Reuse them. Missing offline root `skill` command, fixture-driven conformance labels and blind agent pilot. Thin optional `stellar-nebu` can use documented [PATH plugin discovery](https://developers.stellar.org/docs/tools/cli/plugins). |
| AN-008 governance and semantics | Missing | Registry proto shapes, CAP/SEP references and the Lake model specs supply inputs. No approved portable ontology, binding registry or release workflow was found in the audited repos. Publish optional, versioned context only after steward review. |

### Concrete wire boundaries

| Producer → consumer | G0 verdict | Basis |
|---|---|---|
| `nebu fetch` or captured raw file → proto/generic ledger origin | Compatible | Concatenated XDR read loop and two-ledger byte fixture. Scope and network identity travel independently of the bytes. |
| Token-transfer → amount-filter → JSON file sink | Compatible for documented v1 shape | Origin emits explicit schema ID; amount-filter reads string amounts and flat/nested asset representation; file sink writes objects. Asset code alone covers potentially multiple issuers. |
| Contract-events → amount-filter | Incompatible for amount filtering | A valid JSON object lacks the token-movement variant and unit contract expected by the filter. |
| Stellar CLI ledger JSON → ledger origin | Adapter required | Base64/JSON transport is distinct from the origin's raw framing. Certified CLI versions remain open. |
| Stellar CLI or RPC event observations → ledger origin | Incompatible | Extracted event data cannot reconstruct close meta. A distinct event schema is needed for compatible transforms. |
| Nebu status → Flow portable observer | Compatible v1 | The observer validates schema, run ID and state, and ignores extra JSON fields. Flow-proto's `flow.v1.Envelope` and `flowctl.v1.Event` are separate typed/gRPC contracts. Keep existing protobuf fields and numbering. |
| Nebu local checkpoint or receipt → Lake certification | Incompatible as certification | Acquisition and scoped delivery evidence do not imply certified Lake publication or completeness. |

## Native and semantic overlap

The local LAKE series is available under Downloads. LAKE-002 sections 3
and 7, LAKE-003 lineage and LAKE-004 native-ingestion boundaries are relevant
to the seam. This is a code/contract comparison without approving a binding.

| Area | Existing overlap | Decision |
|---|---|---|
| Native ledger bytes and coordinates | Nebu raw acquisition and stellar-extract native ledger/view extraction share the SDK. Stellar-extract independently records native coordinates and verifies exact XDR where required. | Reuse source/framing in Nebu. Preserve originals and keep canonical extraction in stellar-extract/Lake. |
| Contract events and invocations | Both repos traverse SDK transaction/operation metadata. Nebu v1 publishes its registered JSON shapes and decoded fields. Stellar-extract persists native occurrence and XDR evidence alongside projections. | Preserve different grains and encodings. Compare pinned fixtures before binding or reusing any decoder. |
| Token movements and identity | Registry token-transfer and stellar-extract call SDK token transfer extraction. Nebu `meta.eventId` uses network, ledger, transaction hash and emitted ordinal. LAKE-002 S18 adds scoped network/epoch, extraction/evidence provenance, versioned ordinal and applied-status evidence. | Shared SDK code is evidence of overlap. It does not establish ID equality, native-vs-reconstructed parity or Lake coverage. |
| Asset identity and economic rules | Nebu exposes flat classic asset fields and contract context. LAKE-002 S14/S18 add representation IDs and evidence-backed SAC/classic aliasing. S24 payments and swap metrics require narrower approved evidence. | Keep raw identifiers, exact amount strings and missing-value semantics. Avoid ticker identity, payment inference, or swap double-counting. |

Primary implementation references are [runtime](../pkg/runtime/runner.go),
[origin decode](../pkg/processor/cli/input.go),
[raw fetch and its fixtures](../cmd/nebu/fetch_test.go),
[describe](../pkg/processor/cli/describe.go), [registry](../pkg/registry/registry.go),
[status](STATUS_STREAM.md), [exit codes](EXIT_CODES.md), [stability](STABILITY.md)
and the [packaged skill](../skills/nebu/SKILL.md). Cross-repo references are
Flowctl `internal/portable/{contracts,pipeline,status,delivery}.go`,
Flow-proto `proto/{flow,flowctl}/v1`, and stellar-extract
`{native_ledger,soroban,token_transfers}.go` at the pinned revisions.

## Proposed PR sequence

| PR / gate | Owner and deliverable | Verification and review condition |
|---|---|---|
| 1 / G1 | Nebu. Runtime goldens and compatible structured terminal diagnostics, then remaining signal/output/limit policy work in reviewable changes. | Multi-record/truncated input, stdout isolation, output and status failures, signals, secrets, unchanged exits and status-reader compatibility. |
| 2 / G1 | Nebu and registry. Negotiated v2 schema and generated descriptions for one origin, transform and sink. | v1 byte compatibility, strict manifests, digest and exact flags, accepted/rejected fixture coverage and bounded replay. |
| 3 / G2 | Nebu source plus registry. Optional Stellar CLI ledger adapter. | Pinned captures, independent raw-byte parity, scopes and truncated input. |
| 4 / G2 | Registry and Nebu. Optional event adapter and explicit external NDJSON validation. | Exact values and unknown fields preserved. No invented success, coordinates or coverage. |
| 5 / G2 | Nebu and registry. Immutable metadata index, search/cache and trusted explicit install. | Offline metadata path never executes binaries. Test ambiguity, snapshot age, pin/digest mismatch and revocation. |
| 6 / G3 | Nebu. Static validator, explain and deterministic locks. | Incompatible transport/semantics and effect blockers detected. No scheduling or arbitrary shell execution. |
| 7 / G3 | Nebu and selected sinks. Local evidence, coverage and verifier. | Gaps, zero-output ledgers, crash, partial commits, replay and independent digests. Keep Flow attempt ownership. |
| 8 / G4 | Domain stewards. Versioned ontology subset, fixture-backed bindings and reviewed metrics. | Verify identity/epoch, rules, evidence strength, exact arithmetic and candidate exclusion. |
| 9 / G4 | Nebu/registry and Flow. Canonical skill, optional plugin, conformance/agent pilot and optional locked handoff. | Offline model-free suite, pinned independent pilot, compatibility reports and owner approval before publication. |

G0 leaves three review decisions open: which exact Stellar CLI versions to
capture in G2, which legacy configuration behaviors may acquire opt-in
strict alternatives, and who approves the Lake/ontology bindings. The G1
work can progress offline while those decisions are pending.
