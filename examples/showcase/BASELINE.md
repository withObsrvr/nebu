# NEBU-DEMO-001 D0 baseline

G2 is merged in Nebu at `68b0f64316fc6bfc0d6718790ca8e5c55896ccf8`.
The static website lives under `docs/`, with checked-in HTML, shared
`docs/assets/nebu.css` and `docs/assets/nebu.js`, a custom domain in
`docs/CNAME`, and an existing docs-smoke workflow. D4 will extend that
navigation and reuse its components. D0 leaves the website untouched.

The verified runtime is Linux x86_64, Stellar CLI v30.1.0 from upstream
release asset revision `91ab0ef30cfe5c01264433970f496d54fac70b7a`,
Go 1.26.12 and Stellar Go SDK v0.9.0. No release tag contains the merged
G2 revision, so the showcase uses a detached source build. The [lock
file](versions.lock.json) contains the CLI executable and archive hashes,
snapshot digest, chain epoch and capture digests.

| Executable or command | Verified contract |
| --- | --- |
| `stellar ledger fetch 6458381 --limit 2 --output json --xdr-format xdr` | Real CLI sends one `getLedgers` with `startLedger: 6458381`, limit 2 and base64 XDR. Explicit endpoint/passphrase and isolated config. |
| `stellar-ledger-adapter` | Requires `--input-format stellar-cli-ledger-json-v1`, explicit network and epoch, and inclusive `--expect-start` / `--expect-end`. `--evidence-file` captures status and byte digest. Output is `stellar.lcm.concatenated-xdr.v1`. |
| `ledger-change-stats --network testnet --on-ledger-error strict` | Reads XDR from stdin. Emits `nebu.ledger_change_stats.v1` NDJSON. Two records in D0. |
| `nebu capabilities describe stellar-ledger-adapter --release 0.1.0` | Metadata-only G2 lookup. Snapshot contains the reference origin, filter, sink and the two adapters. Registry processors below are outside this snapshot. |
| `stellar events --output json` and `stellar-event-adapter` | G2 live fixture verified pinned CLI NDJSON objects. Explicit network/epoch and `stellar-cli-events-json-v1` produce `nebu.rpc_contract_event.v1`. The coverage of a count-limited page remains unknown. D0 runs only the ledger path. |

Registry baseline `8fafc3deeaff3c049628ad12662ef9f060151e11`. We rebuilt
from source before recording the legacy descriptors and ran each against
the same captured Testnet XDR or its derived NDJSON. Older PATH builds of
`contract-events` and `contract-invocation` reported older revisions,
so future demos must use the pinned source builds.

| Registry executable | Observed contract |
| --- | --- |
| `token-transfer` 0.3.0 | `nebu.token_transfer.v1`. Separate `transfer`, `fee`, `mint`, `burn` and `clawback` variants. `transfer.amount` is an integer string in atomic units. Use exact code/issuer or native representation, `from`, `to`, `meta.txHash` and supported `meta` event identity. Require positive `meta.inSuccessfulTx` when asserting applied movement. The capture emitted 149 rows across all variants. |
| `contract-events` 0.1.0 | `nebu.contract_events.v1`. `contractId`, `transactionHash`, `ledgerSequence`, `eventIndex`, `operationIndex`, `topicXdr`, `dataXdr`, `inSuccessfulTx`. Diagnostic call success is a different field. The capture emitted 219 rows. |
| `contract-invocation` 0.1.0 | `nebu.contract_invocation.v1`. Invocation-level `successful`, `meta.inSuccessfulTx`, `meta.txHash`, `contractCalls` and matching `contractId`. The capture emitted 50 rows. Completeness of a call tree remains outside the demo assertion scope. |
| `json-file-sink --out PATH` 0.1.0 | Writes input NDJSON to a local file. No input schema ID in its v1 descriptor. It wrote the 219 tested contract rows. The harness requires a fresh path. |

The three origins accept stdin as `-`, explicit `--network testnet`
and `--on-ledger-error strict`. See the [captured descriptors](fixtures/contracts/)
for complete flags and JSON Schema. Their descriptors are v1 metadata.

## Fixture scope and sequence

The small [compressed capture](fixtures/testnet-ledgers.rpc.json.gz) is the
unaltered G2 traced RPC response. Both headers were corroborated via
Testnet Horizon. Epoch identification and the original comparison are in
the [G2 report](../../docs/NEBU_AN_G2_VERIFICATION.md). The rerun used no
external network routes. It generated exact XDR SHA-256
`0ea06e2fb47a2bf0f5fd1af263e33c1507a9ff916ad56a8462e9d859f3774efe`.
Two reference records completed in 0.336 s after installation on the
development host. The same capture provides transport regression evidence
for all three demos. It can provide neither D1's controlled payment
scenario nor D2 or D3's independent business oracle.

| PR | Scope and gate |
| --- | --- |
| D0 | Pinned inventory, doctor, replay service, fixture verification and runnable transport smoke. |
| D1 | Soroban payment and independent expected/observed assertions. Requires approved fixture generation and its applied receipt and pre/post state. |
| D2 | Controlled issued asset and exact SQL reconciliation with real transfer evidence and deliberate differences. |
| D3 | Application event index, local DuckDB and Parquet, independent oracle and distinct RPC event evidence. |
| D4 | Existing site's examples hub and tutorials, tested snippets, outputs, fixture links and review before publication. |
