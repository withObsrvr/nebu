# NEBU-AN Gate G2 verification

G2 implements the optional raw ledger adapter, the separately typed
event adapter, and a metadata-only capability index. The G1 runtime,
processor and compatibility work is in [PR #105](https://github.com/withObsrvr/nebu/pull/105).
The G2 changes build on that branch. The supported release is Stellar CLI v30.1.0. The byte-parity guarantee is
exact preservation of LCM supplied in one captured response. Independent
archive bytes and a traced live response both passed this gate. Separate
live reads of the same range can return different metadata bytes.

## Compatibility matrix

| Surface | Verified | Scope |
| --- | --- | --- |
| Stellar CLI ledger v30.1.0 `--output json` and `json-formatted` with `--xdr-format xdr` | Exact bytes for 1 and 3 archived ledgers. Pinned CLI to adapter ingestion of two Testnet ledgers. | CLI v30.1.0 Linux x86-64 only. Older and newer binaries and projections remain unverified. |
| Ledger boundaries, identity and failures | SDK reads the expected sequence at each archive boundary. Strict checks for unexpected sequence, gap, duplicate, truncated or extra JSON/XDR, invalid base64, missing range, network and epoch mismatches, byte limits and write failures. | Caller supplies the epoch. A passphrase check uses transaction hashes on nonempty ledgers. |
| Existing concatenated LCM origin and file pipeline | Archive origin/transform/sink replay matched its independent raw-archive path. Two Testnet origin records matched across separate captures when using the explicit Testnet passphrase. | Existing processor validation and behavior are unchanged. |
| Stellar CLI events v30.1.0 `--output json` | NDJSON capture of system and failed contract events. Same-valued events retained their different source IDs. Raw wide u64 and i128 ScVals preserved. | Loopback fixtures and eight live Testnet contract events. Coverage and cross-source identity are unknown. Human raw mode and decoded value projections are outside the contract. |
| Versioned metadata-only lookup | Five v2 manifests, SHA-256 validation of snapshot, manifests and available JSON Schemas, lookup/search and declared port checks. Empty PATH and sentinel executable tests passed. The five staged adapter and G1 reference manifests matched the indexed descriptors. | Unverified tier. Schema/framing compatibility is a declaration. Published binary matching, trusted artifact installation and attestation are unverified. |
| Existing Nebu CLI, Flow, v1 descriptors and registry | G1 and G2 regression gate and API snapshots. | All three additions are opt-in. No ontology or Lake definitions adopted. |

## Reproduction and evidence

Run `just ci` and `tests/integration/stellar_cli_interop.sh` from the
checkout. The [CI log](evidence/g2/ci.log.txt) covers implementation
commit `ebaa71d`. The expanded [integration run](evidence/g2/integration.log.txt)
also checks the indexed descriptors against locally built references.
The integration test builds Nebu, both adapters and the G1 reference
processors, checks byte parity before replay, checks three input ledgers
and two staged sink records, then exercises event evidence and metadata
discovery. The [reference pipeline](STELLAR_CLI_INTEROP.md) shows the same
workflow using the saved stdout from the real pinned CLI executable.
[Capture data and provenance](../internal/stellarinterop/testdata/README.md)
and [archive origin replay](evidence/g2/archive-replay.ndjson) are available
for independent review.

The installed registry `token-transfer` build
`v0.0.0-20261214141509-5a14cf9d1b00` ran with `--network testnet` against
both the traced raw RPC bytes and the adapter output. Both produced 149
identical rows, SHA-256
`9ac330399943862fe39d8c12ca9472597a45e8f7918a117587c0ad8b790e8779`.

| Comparison | SHA-256 of the concatenated raw bytes | Result |
| --- | --- | --- |
| Archived LCM and ledger adapter, 60200000–60200002 | `7c1345b28bc047cddfb50a02f6833edb2913b927a8af3cc3af4165a06837bec0` | Exact match |
| Traced Testnet RPC response, its Stellar CLI stdout and adapter output, 6458381–6458382 | `0ea06e2fb47a2bf0f5fd1af263e33c1507a9ff916ad56a8462e9d859f3774efe` | Exact match |
| Direct Stellar CLI request for the same Testnet range | `76ddf082f3d8c96d9da68ff0c4b4f8ca5d869faca01c1f4fdb1d412140046b4b` | Same headers and strict origin output |
| Two separate direct RPC requests for the same Testnet range | `6d48ae48dd59e7353f1c31b877a7afd6642e86ac7478e1ddbe5f8a33dce73e78` | These two reads agreed with each other and differed from the direct CLI request |

On 2026-12-26, public Testnet RPC reported the official Testnet passphrase
and Protocol 30. Horizon independently returned both ledger hashes. The
first ledger at 20:06:05 UTC anchors the verification scope as
`testnet-anchor-6458381-68894fefbc187c24301cb6ba0a8dc0f26172775c05873f879ff2b1d11dff5231`.
Only ledgers 6458381–6458382 were requested for XDR. No keys, paid endpoint,
network writes, or live mainnet reads were used.

The separately fetched XDR variants share sequence numbers and header
hashes. XDR inspection found different diagnostic event values and
different ordering of some ledger-entry changes. In the traced request,
the exact RPC response was captured before forwarding it to Stellar CLI.
Independent Python base64 decoding of that response agreed with the
adapter. This verifies byte preservation for a captured response. The
root cause of the differences between separate reads is unconfirmed.
[RPC and Horizon comparison](evidence/g2/testnet.json),
[direct CLI receipt](evidence/g2/testnet-direct-cli-receipt.json) and
[Testnet downstream rows](evidence/g2/testnet-replay.ndjson) record the evidence.

## Bounded live event verification

The same Testnet epoch anchor was reconfirmed before the event read. The
pinned Stellar CLI ran with `--start-ledger 6458381 --count 8 --type contract
--output json`. Its request went through a loopback trace that enforced a
single upstream event request, added exclusive `endLedger: 6458383`, and
asked public Testnet RPC for base64 XDR. The trace refused a follow-up
request, so the capture remained bounded.

The eight event objects returned by RPC matched the CLI objects and the
adapter's nested event objects exactly. All eight were from ledger 6458381,
so reaching the count limit establishes no range coverage. The RPC cursor
was retained in the trace evidence. The CLI omitted the page cursor and
bounds. Neither RPC nor CLI supplied `inSuccessfulContractCall` on this
page. The adapter preserved that absence and emitted `coverage: unknown`.

The [fixture directory](../internal/stellarinterop/testdata/) contains the
actual CLI request, bounded RPC request, raw RPC reply and CLI stdout.
`TestTracedTestnetEvents` compares the RPC fixture to the adapter's output.

## Artifact verification

`scripts/stage-g2-artifacts.sh` builds the checkout into an empty output
directory and binds the snapshot and Linux x86-64 executables to the source
commit in a checksum inventory. It verifies the inventory before running
the staged binaries and compares each staged adapter or reference
processor's v2 descriptor against the snapshot. It also runs the complete
reference pipeline with those same executables.

## Remaining limits

Fixture evidence applies to the pinned CLI version and captured protocol
versions. Synthetic coverage also exercises LCM union arms 0, 1 and 2. Compatibility outside that matrix, cross-fetch live byte
stability, and broad event coverage are uncertified. A receipt covers only
its supplied range and validations. The metadata index is an offline
publication, with explicit checksum-pinned local snapshot selection.
Remote registry synchronization, binary attestation and provenance-based
trust policy are outside this implementation. The ontology and Lake
bindings remain proposals for G4.
