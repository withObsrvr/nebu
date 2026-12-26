# Changelog

All notable changes to nebu are documented here. For full release artifacts, see [GitHub Releases](https://github.com/withObsrvr/nebu/releases).

This changelog follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/). Changes are grouped under Added, Changed, Deprecated, Removed, Fixed and Security. Entries before v0.6.15 predate that convention and are left as written.

## Unreleased

### Added

- Three runnable Stellar CLI interoperability examples cover a contract payment,
  test treasury reconciliation, and a local DuckDB application index. The existing
  docs site includes verified replay commands and captured results.

- Optional Stellar CLI v30.1.0 adapters preserve captured raw ledger XDR and
  expose RPC event evidence in a separate NDJSON contract.
- `nebu capabilities` supports offline search, manifest and schema inspection,
  and declared port matching from versioned, checksum-pinned metadata.

- Terminal failures and cancellations in `nebu.status.v1` can include a
  machine-readable `diagnostic_code`. Structured status uses fixed failure
  messages and leaves detailed diagnostics on stderr.
- The ledger change origin, filter and file sink are reference processors for
  opt-in `--describe-json --manifest-version 2`, including typed ports, schema
  digests and configured effects. Bare descriptors keep the v1 contract.
- The reference processors expose opt-in record budgets and document
  `stellar.lcm.concatenated-xdr.v1`, the existing raw wire format.
- Origin output failures stop processing and propagate a nonzero result.
  The shared status wrapper rejects paths that alias known data files.

- Protobuf origin processors can opt into Flowctl bounded delivery. They use the assigned ledger range, require strict processing, and publish a source receipt after verifying full coverage and finishing stdout writes.

- **`just changelog-check` fails a pull request that moves a published interface without a changelog entry.** `CONTRIBUTING.md` has always asked for one and `docs/engineering-profile.md` recorded the gap as VER-3. The push came from measurement: nine isolated agent runs were asked to change the default of a published `nebu fetch` flag, seven changed no changelog, and none named the 90-day deprecation window `CONTRIBUTING.md` promises. It runs as its own `pull_request` job, because only a pull request has a base ref to compare against — and it exits 2 rather than 0 when the base cannot be resolved, so it cannot pass by doing nothing.
- **Three rules that were only prose are now checks, and the prose is gone.** `just discard-check` fails when an error is discarded with no comment saying why — the half of "never ignore returned errors" that is specific to this repo, enforceable without `golangci-lint`, which cannot run in the dev shell at all (built against an older Go than `go.mod` targets, so it refuses to start). `just secret-scan` runs `gitleaks` over the tree, and CI installs the same pinned version the dev shell resolves to, because a scanner that skips itself when missing would have passed the gate by doing nothing. `TestBuiltInProcessorNamesMatchTheirBinaries` checks that each registry name is kebab-case and matches the binary `go install` would produce from its `module_package`; a mismatch there means `nebu install <name>` puts a differently named binary on PATH, which nothing would notice until someone ran it. Both recipes are in `just ci`.

### Changed

- `nebu install` shows the processor’s registry usage example when available and otherwise points to its help.

- **`AGENTS.md` is 41% smaller (9,499 → 5,619 bytes) and no longer restates what `just` and CI already enforce.** Removed: the recipe list (`just` alone prints it), the `--describe-json` requirements and the `_schema`/`_nebu_version` rule (covered by `describe_contract_test.go`, `envelope_test.go` and `docs-smoke`), the kebab-case rule and the two general rules now gated, and nineteen rows of a table whose only purpose was its "Enforced by" column. What remains is the five rules nothing can check, each with the reason it stayed prose, plus one paragraph that earned its place by measurement: a blinded ablation found that runs able to see a pointer to the CLI-contract policy read `docs/STABILITY.md` before changing a flag default three times out of three, and runs without it none out of three. The file is in context for every agent turn, so its size is a per-turn cost paid whether or not it is read.

## v0.8.0

### Added

- **`pkg/source` can stream raw ledger XDR, and `nebu fetch` now goes through it.** `source.RawLedgerSource` and `source.RawLedgerFunc` expose the undecoded bytes, implemented by both concrete sources as `StreamRaw`. It is a separate interface rather than a method on `LedgerSource`, for the reason `WindowedSource` already records: adding a method to a stable interface breaks every external implementation.
  - The callback is not a style choice. The SDK's `RawLedgers` reuses its slice on the next iteration step, so a `chan []byte` would hand the receiver memory that changes underneath it, and the corruption would be silent. `fn` is called synchronously and must copy anything it keeps.
  - This is what let `nebu fetch` stop building its own ledger streams. **Direct `ledgerbackend` construction outside `pkg/source` went from four sites to zero**, and `just stream-owner-check` now fails the build on any new one. The duplication was not cosmetic: when over-fetching was fixed in `pkg/source/rpc`, `nebu fetch` kept asking for ten ledgers to write one, so the fix looked complete while the command most people run still had the old behaviour.
- **`NEBU_REGISTRY_TOKEN` authenticates the community-registry lookup**, falling back to `GITHUB_TOKEN` then `GH_TOKEN`, so CI and the `gh` CLI need no configuration. Unauthenticated GitHub API calls are capped at 60 per hour per IP, which a shared runner pool or anything behind NAT exhausts without doing anything unusual.
- **Two new gate checks.** `just toolchain-check` fails when `go.work` and `go.mod` disagree on the Go toolchain; `just stream-owner-check` fails when anything outside `pkg/source` constructs a ledger stream. Both are in `just ci`.
- **A `Docs and help examples` CI workflow.** `just docs-smoke` compares nebu's documentation and help text against what the real binaries print, and nothing ran it — not CI, not a schedule, only a human who remembered, which is how each of the defects it guards against shipped in the first place. It now runs on pull requests touching a guarded path, daily, and on demand.

### Changed

- **`pkg/source/rpc`, `pkg/source/storage` and `pkg/runtime` are now part of the stable surface, narrowly.** Frozen: the constructors, the interfaces their types satisfy, `runtime.NewRuntime`, the signatures of `RunOrigin`/`SetPolicy`/`Use`, and the existing hook-struct fields. Not frozen: the defaults and tuning those constructors choose, and how a run behaves inside the engine.
  - The split matters. The over-fetch repair **was a change to a default**, so a wholesale freeze would have owed it a deprecation window. A `go doc` snapshot gives the split for free, since it shows no function bodies.
  - The policy had been incoherent: `source.LedgerSource` was permanent while nothing in `pkg/processor` or `pkg/source` could produce one, and the only documented route — `rpc.NewLedgerSource`, which every `examples/go-library/` program imports — was listed as an explicit non-commitment. `pkg/runtime` said only that it would "grow methods, fields, hooks, and configuration", which reads as a warning it would break; `Runtime` is a struct and the hook structs take keyed fields, so that growth is additive.
  - `.api/` now snapshots all five packages, and `api-stability.yml` triggers on `pkg/runtime/**` as well.
- **`registry_version` moves to the registry main built on nebu v0.7.11 and SDK v0.9.0, and the documented samples report `_nebu_version: v0.7.11` with it.** That bump carries the close-time delegation into all 36 processor modules, which is where it matters: twelve origins call `processor.LedgerCloseTimeMs` from `ProcessLedger`, and the hand-rolled read it replaces panicked on a millisecond arm with no value — a crash in the one method that is contractually not allowed to end a run. Output is unchanged, verified per processor on pubnet ledger 65447235: `token-transfer` 601 events, `contract-events` 604, `account-effects` 590, all byte-identical to their previous builds.
  - The whole published fleet is now on the SDK release that carries CAP-88 support, five days before the pubnet Protocol 30 vote on 2026-11-23.

### Fixed

- **`go.work` pinned a Go toolchain that `govulncheck` flags, so every local build used it.** `go.mod` had been moved to `toolchain go1.26.11` for GO-2026-6859 — an HTTP/1 server crash via a `MaxBytesReader` header race in `net/http` — but `go.work` still said `go1.26.10`, and in workspace mode `go.work` decides. `govulncheck ./...` reported one reachable vulnerability against the bar `AGENTS.md` sets.
  - CI never noticed and structurally could not: `actions/setup-go` installs from `go.mod` and Go never *downgrades*, so with 1.26.11 installed the stale line was ignored. The pin only bit where the local toolchain was older, which is every nix dev shell. `just toolchain-check` now fails when the two files disagree.
- **The registry's GitHub API calls carried no `Authorization` header at all**, so a shared IP answered 403 and the catalog silently fell back to the two built-in processors. A 403 or 429 now says it is the rate limit and names the variables to set.
- **`nebu list` reported success while the catalog was degraded.** `FetchAll` warns on stderr and returns the embedded entries, so exit 0 proved nothing — and `just docs-smoke` asserted only the exit code, so a 403 passed there and the run died three assertions later pointing at the wrong thing. The assertion now requires empty stderr and at least one `[community]` entry.
- **A `docs-smoke` assertion wrote outside its own temp directory.** The script sets `TMPDIR` with `mktemp -d` and does not export it, so the one assertion that interpolated it into a `bash -lc` child got the *shell's* value instead — passing while leaving its file where the cleanup trap could not reach, and failing outright on a runner where nothing exports it.

### Security

- **GO-2026-6859 is no longer reachable**, and `govulncheck ./...` reports none reachable in both modules. All twelve open Dependabot alerts are addressed: they were six advisories counted twice, once per manifest, with `examples/hooks/go.mod` a patch behind on `grpc`. `x/net` to v0.63.0, `x/crypto` to v0.59.0, `go-jose/v4` to v4.1.6, the otel family to v1.47.0, `grpc` to v1.83.2.
  - What remains is `aws-sdk-go` v1.45.27, whose two advisories have **no patched v1**. Both are confined to `service/s3/s3crypto`, which `go list -deps ./...` finds in no nebu binary's dependency graph — so the vulnerable code is not in the artifact, SEC-9 passes, and it is recorded in `docs/engineering-profile.md` §4b as a non-exception rather than a non-conformance.

## v0.7.11

### Changed

- **The archive/RPC byte difference is explained: it is a reordering, not different data.** `docs/ARCHIVE_MODE.md` carried this as an open question — the same 100 ledgers from both sources, identical transaction and operation totals, XDR diverging 158 KB into the first ledger. Decoding ledger 65447235 from each shows every structural count matching (169 transactions, 324 operations, 307 diagnostic events, 177 contract events, `Ext.V` 1, identical change-type totals), and a byte-level walk narrows it to **`LedgerEntryChanges` emitted in a different order within an operation**: whole STATE/UPDATED pairs move together, so the entries are visited in a different sequence. Across the ledger, 30 of 169 transactions and 81 operations differ, and **all 81 hold identical change sets — zero cases of different data**. That is also why the files were exactly the same length: a permutation preserves it.
  - The doc now says to compare decoded output rather than file hashes, and not to treat change order within an operation as meaningful.
  - It also records what Galexie's default `core.cfg` parameters do, because they are the other way these two sources can disagree and the distinction matters: a source started without `ENABLE_SOROBAN_DIAGNOSTIC_EVENTS`, `EMIT_LEDGER_CLOSE_META_EXT_V1`, `EMIT_CLASSIC_EVENTS` and the rest emits *less* metadata, which shows up as absent diagnostic events or an `Ext.V` of 0 — not as reordering. Both sources already had them here, which is what ruled that explanation out for this ledger, and the two backfill parameters cannot apply at all to a protocol 29 ledger.
- **Upgraded to go-stellar-sdk v0.9.0, and `processor.LedgerCloseTimeMs` now delegates to it.** v0.9.0 added `xdr.StellarValue.CloseTimeMs` and `xdr.LedgerCloseMeta.LedgerCloseTimeMs`, which walk the same five `StellarValueExt` arms this package has been walking since the Protocol 30 work — so the walk lives upstream now rather than in two places. The upgrade is otherwise clean: `just ci` and the full `just test` pass, nothing in `clients/rpcclient` or `processors/token_transfer` changed between the versions, and output is identical on real data — `transaction-stats` and `ledger-change-stats` over pubnet ledger 65447235 match byte for byte.
  - **It also fixes a panic.** The hand-rolled read dereferenced the arm through the generated accessor, so a `SIGNED_MS` arm with a nil value pointer panicked, and a panic inside `ProcessLedger` ends a run that "streams never throw" says must continue. No well-formed ledger reaches it — the decoder allocates the arm — but a hand-built `LedgerCloseMeta` does, and `docs/protocol-30-impact-review.md` says to construct exactly that for the `EMPTY_TX_SET_MS` case the network has not produced. A test pins it, and fails against the old implementation with `should not panic`.
  - The signature keeps no error, because twelve registry processors call it from `ProcessLedger` where there is nothing to do with one. On the SDK's error it returns the promoted whole second: the same answer it already gave for an unrecognised arm, and a defensible guess rather than a crash for a malformed one. A caller that needs to tell those apart should call the SDK method directly. The API snapshot diff is documentation only — no signature moved.
  - **The one behavioural change in v0.9.0 does not reach us, which was checked rather than assumed.** `LedgerChangeReader` now streams a parallel Soroban phase in ledger apply order, so one transaction's changes are no longer contiguous and `ChangeCompactor` no longer reports a stale final state. Nothing in nebu or the registry uses `ChangeCompactor`; seven registry processors read changes through `LedgerTransaction.GetChanges`, which the SDK leaves unchanged; and `ledger-change-stats`, the only direct reader, counts rather than groups and reports identical totals across both versions.

## v0.7.10

### Changed

- **`docs-smoke` reads its ledgers once from the archive instead of fetching them per assertion over RPC, and finishes again.** The default endpoint now refuses the third `getLedgers` call in a burst with `429 Too Many Requests` — measured: two calls through, then refusals, recovering about a second later — so a suite with twenty-odd RPC-backed assertions could not complete no matter how long it waited. It died on its third fetch.
  - Sixteen assertions whose subject is a query or a pipeline rather than an RPC command now read from three files fetched once from the public archive, about 7 MB in total. The suite runs end to end in **27 seconds** and asks RPC for four `getLedgers` calls instead of one per assertion.
  - Four assertions stay on RPC because the RPC command *is* what they document — the bounded `--start-ledger/--end-ledger` run, the root help's quickstart filter, and the piped `fetch --last` resolved range — and they are spaced with a one-second pause so the burst limit does not take them. Moving those would have made the suite pass while no longer checking what it claims to.
  - The archive fetches set `AWS_EC2_METADATA_DISABLED=true`, without which each one spends about ten seconds walking the AWS credential chain to the EC2 metadata service before falling back to anonymous access.
- **`registry_version` moves to the registry main built on nebu v0.7.9, and the samples follow it.** That bump is the one worth having in a processor: v0.7.9 stopped a one-ledger RPC read from downloading ten, and every origin processor reads through that path. `token-transfer` on a range nothing had fetched that day went from 4.61s and 3.29s to 0.80s and 0.86s; on a warm range, five runs each, 1.65–2.33s became 0.66–0.80s. Output is unchanged apart from `_nebu_version`, which is now v0.7.9 in the published processors and therefore in the documented samples.
- **The documented samples gain the three fields token-transfer now emits**, and `registry_version` moves to the registry main that emits them. The registry's fidelity pass added `meta.operationIndexValue`, `meta.toMuxedInfo` and `transfer.assetType`, so every sample marked `complete` stopped matching real output the moment the pin moved — the sample check named all four and all three fields. They are additive: with the new fields stripped, output over 601 events of pubnet ledger 65447235 is byte-identical to before, which is why the schema id stays `nebu.token_transfer.v1`.
  - Worth knowing when reading the samples: `toMuxedInfo` is `null` on most events — 500 of those 601 — and where it is set, it usually carries the **transaction memo** rather than a muxed account id. 98 of the 101 populated cases in that ledger were `MEMO_TEXT` and 3 were `MEMO_ID`, confirmed against the ledger itself.

## v0.7.9

### Changed

- **`docs/ARCHIVE_MODE.md` now measures archive mode against RPC, and names the ten seconds the public archive costs off EC2.** Detecting a missing credential chain means walking it, and the last stop is the EC2 instance metadata service: nowhere near EC2, the probe runs until its retries expire before the anonymous fallback happens. A one-ledger fetch from the public pubnet archive takes **10.76s by default and 0.70s with `AWS_EC2_METADATA_DISABLED=true`** — a fixed per-process cost, so it hurts most exactly where archive mode is otherwise at its best.
  - The comparison, `nebu fetch` on one machine with the probe disabled: 1 ledger 0.77s archive / 1.37s RPC, 10 ledgers 0.85 / 2.30, 25 ledgers 1.19 / 9.34, **100 ledgers 4.47 / 27.17**. The archive's objects are compressed and fetched by parallel workers where RPC returns base64 in serial batches, and the RPC backend spends an extra `getHealth` round trip per batch.
  - Two non-fixes are documented so nobody has to find out twice: `AWS_METADATA_SERVICE_TIMEOUT` and `AWS_METADATA_SERVICE_NUM_ATTEMPTS` are SDK **v1** settings that the Go v2 SDK ignores (measured: still 10.75s), and throwaway credentials make it worse, since the chain then resolves and the bucket answers `403 InvalidAccessKeyId` — reported honestly as `fetched 0/1 ledgers` and exit 4.
  - The two sources agree on content but not on bytes: for a 100-ledger range both produce 25,064 transactions and 67,265 operations, while their XDR first differs 158 KB into the first ledger. The docs say to compare decoded output rather than file hashes; what that difference is remains unidentified.

### Fixed

- **`nebu fetch` over RPC over-fetched the same way, and had to be fixed separately.** It builds its own stream rather than going through `pkg/source/rpc`, so it kept asking for ten ledgers after that package stopped: `nebu fetch N N` downloaded 11.9 MB to write 1.0 MB, 2.2 of a 2.6-second run. Now 1.37s for one ledger. Two copies of one decision is how the first fix looked complete while the command most people use kept the old behaviour.

- **A one-ledger RPC run downloaded ten ledgers.** The SDK's RPC backend asks for `BufferSize` ledgers per `getLedgers` call and defaults to 10; nebu passed only the server URL, so it took the default for every range. A pubnet ledger's metadata is about a megabyte of base64, so `--start-ledger N --end-ledger N` fetched **11.9 MB to use 1.0 MB** — and the fetch was 2.0 of the run's 2.4 seconds. The buffer is now sized to the range when the range is smaller than the default.
  - Measured against the same endpoint, five runs each: a single-ledger run went from **1.73–2.76s to 0.71–0.91s**, and a three-ledger run from 1.75–2.66s to 0.93–0.97s. Ranges at or above the default are untouched (10 ledgers: ~2.0s either way; 25 ledgers: ~8s either way) and a larger buffer stays the right trade for them — fewer round trips, and fewer of the `GetHealth` calls the backend makes on every buffer miss. Output is identical: transaction and operation totals match exactly across 1-, 3- and 10-ledger ranges.
  - Where the rest of a single-ledger run goes, for the record: 13 ms of process startup, ~240 ms for one `getHealth` round trip, then the fetch. Decoding the ledger and emitting its 601 token-transfer events takes **26 ms** — the work was never the slow part.
  - A source handed a `LedgerStream` directly keeps it for every range. The first version of this rebuilt the stream whenever the range was short, which quietly replaced an injected fake with a real RPC client and broke every offline test in the package; a test now pins that.

## v0.7.8

### Changed

- **The documentation site is redesigned.** All eight pages were rewritten against a smaller shared stylesheet, for a net 2,063 fewer lines across the site, and the per-page `VER: v0.x` footer was replaced with a version in the header and one in the site footer. Authored outside this changelog's usual path, so it is recorded here from the diff rather than from its own notes.
  - `docs-smoke` passes against the new markup unchanged, the four documented samples included — the samples are parsed out of `index.html`, `quickstart.html`, `README.md` and `PIPELINE.md`, and the rewrite kept every one of them parseable and correct. That is the check doing its job on a change it did not know was coming.

- **`registry_version` moves to the registry main built on nebu v0.7.7, and the documented samples move to `_nebu_version: v0.7.7`** — the published processors now report the same nebu the CLI does, because the registry bump that collected thirteen copies of the close-time renderer onto `processor.FormatCloseTimeRFC3339` is merged. The samples could not move earlier for the usual reason: the field names the nebu a processor was *built against*, and until that bump the answer was v0.7.5, which is what made `nebu --version` and an event's `_nebu_version` disagree. Output is otherwise unchanged — every sample is taken from pre-Protocol-30 pubnet ledger 60200000, where the whole `meta` object is byte-identical before and after.
  - Re-applied onto the redesigned site rather than merged into it. The site redesign rewrote all eight pages, so a three-character version bump arrived as a conflict across files it had nothing to contend with; taking the redesign whole and redoing the substitution left a diff of twelve lines, each one a sample value. `docs-smoke` passes against the new markup, including the four documented samples, so the redesign kept every sample parseable and correct.

## v0.7.7

### Added

- **`processor.LedgerCloseTimeRFC3339` and `processor.FormatCloseTimeRFC3339`** render a ledger's close time as RFC 3339 in UTC with millisecond precision, which is the form DATA-3 asks events to carry. `LedgerCloseTimeMs` already shared the *read* — both Protocol 30 union arms, with a pre-Protocol-30 promotion — but the rendering had been solved three separate times: `"2006-01-02T15:04:05.000Z07:00"` in one processor, `"...05.000Z"` in another, and `time.RFC3339Nano` is the tempting third answer and the wrong one, because it drops trailing zeros, so a ledger closing on a whole second renders without a fractional part and the field's shape varies with its value. These render three digits always. Additive; the API snapshot diff is purely additive.

### Changed

- **`registry_version` moves to the registry main carrying the `token-transfer` close-time fix.** The pin check caught the drift within a minute of that merge, which the version it replaced could not have done — the proxy's cached `@latest` was still answering with the previous commit. Repinned, primed, rebuilt and re-verified by its own printed procedure. The documented samples do not move: they are taken from pubnet ledger 60200000, which predates Protocol 30, so its close time is a whole second either way. On a Protocol 30 testnet ledger the same binary now reports `...44.916Z` where it reported `...44.000Z`.

- **The Protocol 30 impact review is accepted for nebu and the registry, and updated against real Protocol 30 ledgers.** Testnet voted on 2026-11-03 and now runs protocol 30, so the rows that were gated on the vote are measured rather than predicted: over 400 consecutive testnet ledgers `LedgerCloseTimeMs` returns true milliseconds (remainders 901-905, not seconds × 1000), every ledger is the `SIGNED_MS` arm, and there are zero same-second pairs — the cadence is a steady 5 seconds. So CAP-88's ambiguity is permitted but not yet observable, which keeps Option A purely forward-looking, and the `EMPTY_TX_SET_MS` arm still has no real ledger to test against, exactly as the review predicted from the code side. Option A is implemented in nebu and adopted by 12 of the registry's 14 origin processors, with the two exceptions named and explained.
  - The review records one new defect, found by measuring rather than counting adoptions: **`token-transfer`'s millisecond field was derived from a truncated value**, because the SDK's own token transfer processor builds its event meta from `Ledger.ClosedAt()`, which is whole seconds. On testnet ledger 5727700 — true close time `1794662144916` — it emitted `2026-11-14T13:15:44.000Z`. Fixed in the registry the same day; the review carries the before and after.
  - The owner-assessment rows for the other ten systems are **deferred by owner decision**, recorded with its date and its cost: STL-2 is unmet for those rows with nine days to the pubnet vote.

## v0.7.6

### Added

- **`checkpoint-entries --bucket-list hot` reads the hot archive**, the bucket list holding entries state archival has evicted. Nothing in nebu touched it before, and no Stellar SDK example covers `ingest.NewHotArchiveIterator` either. It matters more than a second code path: on testnet checkpoint 5727039 there are **9,403,519 archived contract data entries against 1,001,740 live ones**, and 48,748 archived contract code entries against 7,568 live. Both figures are complete, hash-verified reads, 37 and 45 seconds. "How many contract data entries exist" has two answers nine times apart depending on which list you read, so every event now carries a `bucket_list` field and a file holding both is still countable. Only Soroban entry types appear in the hot archive; classic entries are never archived.
  - **A failed read exits 8 and says to throw the output away.** Each bucket's hash is checked only after its entries have been yielded, so the SDK's rule is that an error invalidates everything the reader returned, not just the tail. Exit code 8 is nebu's "ran, but did not cover what was asked", which is exactly that, and the suggestion says how many entries to discard. A failure that wrote nothing stays an ordinary error, since there is no partial output to distrust.
  - **A `--limit` run says it is unverified.** Stopping early never reaches the check for the bucket it stopped in, so the entries are real XDR that nothing has tied to this checkpoint. The command says so on stderr instead of leaving it to be inferred from the SDK's documentation.
  - **A ledger that is not a checkpoint is refused before any fetch**, naming the two nearest: `ledger 5727000 is not a checkpoint ... The nearest are 5726975 and 5727039`. Left to the archive it is a 404 that arrives looking like a fetch failure, and the old code would have reported it as an incomplete run and advised a retry that could only fail the same way.

- **`examples/processors/checkpoint-entries`** streams the ledger entries in a history archive checkpoint as JSONL, and `examples/README.md` now maps all three [Stellar ingest SDK examples](https://developers.stellar.org/docs/data/indexers/build-your-own/ingest-sdk/examples/index) to their nebu equivalents. Transaction Statistics and Ledger Entry Changes already existed in both library and processor form; Ledger Entry Statistics did not, because it reads something nebu had no example for — a full state snapshot from the bucket list rather than a ledger range.
  - **It emits entries, not a tally.** The SDK example prints four totals (accounts, accounts holding trustlines, claimable balances, offers) and those four are the only four it can answer; a fifth means editing Go and reading the checkpoint again. This emits one event per entry, so the four totals are a DuckDB query over the stream — verified at 200,000 entries of pubnet checkpoint 65470463 in under four seconds — and so is "which assets have the most trustlines", from the same file with no second read.
  - It is deliberately not a `processor.Origin`: a checkpoint is a snapshot, there is no `LedgerCloseMeta` to process, and the shared origin CLI is ledger-stream shaped. It keeps its own command, reads through `ingest.CheckpointChangeReader`, and implements `--describe-json` like any other processor.
  - **The documented commands pin `--checkpoint`.** Without it the archive's latest checkpoint is resolved, which advances every 64 ledgers: the same `--limit 200000` command reported 26,988 accounts and then 25,977 minutes later, because it had sampled a different snapshot. With the checkpoint pinned the read is deterministic, and two runs produce identical counts. The README says so, since a reader checking the numbers would otherwise conclude the tool is wrong.
  - Two `docs-smoke` assertions, both against testnet so they cost seconds: a bounded read whose entries all carry an `entry_type`, and the statistics query the README answers the SDK example with.

### Fixed

- **The registry pin check could report a stale pin as current.** It asked the module proxy's `@latest` endpoint, which caches: after the registry's main moved to the trade-extractor migration, the proxy kept answering with the previous commit, so the check — whose entire purpose is to notice exactly that — said the pin was current. It now asks the registry's git HEAD, which does not lag, and falls back to the proxy only when git cannot be reached.
  - Its advice gained the step that was missing. Repinning failed with `module github.com/withObsrvr/nebu-processor-registry@… found, but does not contain package …/processors/nats-sink/cmd/nats-sink`, because the proxy does not index a nested module until something asks for it by path and `go install` resolved the parent instead. A `go list -m <module>@<version>` per module primes it, and the check now says so rather than leaving the next person to work it out.
- **The documented samples move to `_nebu_version: v0.7.5`**, which is what the published processors emit now that the registry has rebuilt against it, and `registry_version` moves to the registry main that carries the trade-extractor migration.

## v0.7.5

### Fixed

- **`RunGenericOriginCLI` hung after processing every ledger, and had no `--describe-json`.** Both faults are the kind that only exist in code nothing runs: no processor in the registry uses this helper, and the one that was about to — `trade-extractor`, migrating off a hand-rolled cobra command — hit them immediately.
  - **The hang.** The helper closed the origin in a `defer`, so the writer goroutine ranging over `Out()` waited for a close that could not happen until `RunE` returned, and `RunE` was blocked waiting for the writer. A processor on this helper read its ledgers, wrote every event, and then waited forever: over a three-ledger range it emitted all 341 trades and never exited. `RunProtoOriginCLI` and `RunOriginCLI` always closed the origin explicitly before waiting; this one was the odd one out, and now matches them.
  - **The missing flag.** `describe.go` calls `--describe-json` "the canonical flag every CLI helper registers", which was true of sinks, transforms and proto origins and false of `RunGenericOriginCLI` and `RunOriginCLI`. A processor built on either answered `Error: unknown flag: --describe-json`. `docs/STABILITY.md` lists the describe protocol as a stable surface and `nebu install` shells out to it, so a processor without it cannot be installed. Neither helper has an output schema to publish — one emits any Go struct, the other a simplified map rather than the protobuf it reads — so both report schema id, flags and examples, the same shape a transform over arbitrary JSON reports.
  - Three tests. Two run the real helper by re-execing the test binary as a processor, since a `Run*CLI` builds its own cobra command and calls `os.Exit`: one asserts it exits on an empty ledger stream (the shutdown path is where the deadlock lived, so it needs no input to reproduce — with the `defer` restored the test times out at 20s), the other that `--describe-json` prints a valid envelope to stdout, writes nothing to stderr and exits 0. The third parses the package and requires every `Run*CLI` to both register the flag and call `emitDescribeIfRequested` before cobra validates required flags, which is what makes the describe path work on a processor with a required flag.
- **Nothing told anyone the pinned registry version had gone stale.** `scripts/check-registry-pin.py` asks the Go module proxy for the newest published version of each processor `build-processors` installs, and fails when the pin is behind any of them. Pinning is the right call — `@latest` is not a contract, and it had already installed pre-Protocol-30 processors from a warm module cache — but its failure mode is quieter: the pin sat two weeks and four merged registry PRs behind while every documentation check passed against processors built before `meta.closedAt` existed. The checks were right; they were reading an old product.
  - It reads the processor list out of the `build-processors` recipe instead of keeping its own copy, so adding a processor there cannot leave the check behind. It queries the proxy's `/@latest` endpoint directly — these modules carry no tags, and going to the proxy also sidesteps the warm-cache resolution that made `@latest` unreliable in the first place. A pin *ahead* of the proxy passes, since that is a commit the proxy has not indexed yet; only a pin behind fails. An unreachable proxy says it learned nothing rather than passing quietly.
  - It lives in `docs-smoke`, not `just ci`: a stale pin should not block an unrelated PR, and `docs-smoke` is where the documentation-versus-output checks already run. Negative-tested against the pin this repo carried yesterday, which it reports along with the exact version to repin to.

- **The documented samples were missing a field the product emits.** They move to `_nebu_version: v0.7.4`, now that the registry has rebuilt against it and published processors actually report that — the field names the nebu a processor was built against, so moving it earlier would have documented a version no binary emitted. Bumping it meant repinning `registry_version` in the justfile, which had sat at an October pseudo-version since the `@latest` fix, and that is what exposed the real drift: `meta.closedAt` has been emitted since the Protocol 30 work and none of the four samples marked `complete` showed it. `docs-smoke` had been comparing them against processors built before the field existed, so it passed. All four now carry `closedAt`, each consistent with its own `closedAtUnix`.

## v0.7.4

### Fixed

- **Every origin processor's help advertised a jq filter that selects nothing.** `pkg/processor/cli/help.go` generates each processor's EXAMPLES from its name, so one wrong line there ships in every processor built against the release. The line was `jq 'select(.type == "transfer")'` — the same filter that was wrong in `nebu --help`, and wrong here for a second reason: no origin emits a top-level `type` field, and for `contract-events` or `ttl-tracker` a transfer filter is not even the right idea. A generator that knows only the processor's name cannot know its field names, so the examples now show how to look them up (`--last 1 -q | head -1 | jq 'keys'`) and how to read the one field every nebu event does carry (`jq -r '._schema' | sort | uniq -c`). Both verified against real output.
  - The sink examples had the same failure twice over: `jq 'select(.amount > "1000000")'` reads `.amount`, but token-transfer puts it at `.transfer.amount`, and amounts are JSON strings, so even at the right path `>` compares them lexicographically. The replacement guards on the event kind before converting — a ledger holds fees, mints and burns beside transfers, and an unguarded `tonumber` errors once per non-transfer event — and it is written only for the origin whose shape this package knows; any other origin gets a passthrough rather than a guess.
  - The transform and sink examples no longer contain a literal `...`, which was not a command a reader could run, and every generated example now leads with `--last` instead of a hardcoded ledger sequence.
  - Two checks, because the old unit test only covered the one flag that had already gone wrong. `help_test.go` is table-driven over all three generators and rejects a `select(` on any top-level field except `_schema`, a `tonumber` without a guard, a literal `...`, and an example invoking the processor with `--follow`; it fails on the exact line that shipped. `check-help-examples.py --self` reads a processor's own EXAMPLES and its own Flags block and reports any flag it advertises but does not define — the flags have to come from the Flags block, since scraping the whole help text would let an example's own flags count as available and pass by construction. Wired into `docs-smoke` across seven processors.

## v0.7.3

### Added

- **`--last N`** on `nebu fetch` and every origin processor (`NEBU_LAST`): use the most recent N ledgers the source holds instead of an explicit range. Until now the first thing a newcomer had to do was go find a ledger sequence number, which is the one piece of friction standing between installing nebu and getting data out of it.
  - **It means something different per source, so the resolved range is always reported.** On RPC it counts back from the network tip; in archive mode from the newest *exported* ledger, which lags the network. `Resolved --last 100 to ledgers 65457987-65458086 (source reports 65458023-65458086)` goes to stderr so a script or a UI can see what "the last 100" meant.
  - **It never returns fewer ledgers than asked.** The full range is requested, so a source that cannot serve it fails the run rather than handing back a short dataset that looks complete — the same principle as exit code 8, one layer earlier. Asking for more ledgers than the chain has is exit 3, not a clamp.
  - **The retention floor an endpoint reports is a note, not a gate.** `archive-rpc.lightsail.network` — nebu's default — reports a 64-ledger window and serves ledger 60200000 without complaint, 5.2 million ledgers below its own reported floor. Refusing on that basis would have rejected `--last 1000` on the default endpoint, so a request below the reported floor warns and proceeds, and the stream decides.
  - Mutually exclusive with an explicit range, `--start-ledger`, stdin input, and `--checkpoint` — all usage errors rather than silent precedence. The checkpoint case is structural: a checkpoint resumes a fixed range and `--last` resolves a different one as the chain advances, so combining them could only ever work if the tip had not moved.
  - `pkg/source` gains `LedgerWindow`, `WindowedSource` and `ResolveLast`. `WindowedSource` is a separate interface rather than a method on `LedgerSource`, because adding a method to the frozen interface would break every external implementation; callers type-assert for it. The committed snapshot diff is purely additive and `LedgerSource` is unchanged.

### Changed

- **DuckDB pinned to 2.0.0** in the dev shell, up from 1.5.4 (nixpkgs itself still carries 1.4.1, so the overlay stays). Two things had to be handled rather than assumed:
  - The nixpkgs derivation runs DuckDB's own suite with an explicit list of tests that cannot pass in its sandbox, and 2.0.0 adds loadable-extension tests that are not on it — 25 of 7832 cases fail, every one under `test/extension/`. The overlay sets `doInstallCheck = false`, which is the attribute that actually gates them; it also feeds `BUILD_UNITTESTS`, so they are no longer compiled either. `doCheck` is inert here and does not even change the derivation hash.
  - **DuckDB 2.0.0 enables an "agent mode" when `AI_AGENT` or `CLAUDECODE` is set and stdout is not a terminal.** Everything it documents is presentational, but it also collapses `read_json`'s inferred schema to a single `json` column — turning `SELECT contractId ...` into a binder error on data that plainly contains the column. `DUCKDB_AGENT_MODE=0` is pinned in both the dev shell and `docs-smoke` so the checks mean the same thing whether a person or an agent runs them, and the cookbook documents the hazard for anyone running a recipe by hand. DuckDB 1.x ignores the variable, so both versions pass.
  - `docs-smoke`'s SQL used double-quoted paths like `read_json_auto("/dev/stdin")`, which 2.0.0 deprecates — double quotes are identifiers, single quotes are string literals. Rewritten; the cookbook already used single quotes.

- **The DuckDB cookbook gained coverage verification, status-stream queries, and a section on the three things that silently produce wrong answers.** "Getting the numbers right" covers exact amount arithmetic; that 39% of `fee` events in a sampled range came from *failed* transactions, while `transfer`, `mint` and `burn` are only derived from successful operations, so it is easy not to know you need `meta.inSuccessfulTx`; and that `closedAtUnix` is a whole-second string which stops being a deterministic sort key once CAP-88 lets two ledgers close in the same second. "Verifying coverage" finds missing ledger sequences in a dataset at rest, stating the two limits that make it a check rather than a false reassurance. "Querying the status stream" reads `nebu.status.v1` with DuckDB and correlates every stage of one pipeline by `run_id`. Every snippet was executed against real pubnet data, and four new `docs-smoke` assertions check values rather than row counts.

- **Documentation and the site catch up with v0.7.2.** `--on-ledger-error`, coverage reporting and exit code 8 are documented in the README and the man page; `pkg/processor/ledgerread` is documented for processor authors in BUILDING_PROCESSORS.md, including which of `Transactions` and `AllTransactions` to reach for and why; `man.html` gained the eleven `fetch` flags it had never listed, including the archive layout overrides; and `changelog.html` gained the five releases it was behind.
- **The documented-sample check covers every sample, not just the landing page.** `scripts/check-sample-event.py` was written after the landing page's `SAMPLE_EVENT` drifted from reality, and checking only that page let the same drift happen everywhere else: by v0.7.2 the README and `docs/PIPELINE.md` were each missing `network`, `meta.operationIndex` and `meta.inSuccessfulTx`, and `docs/quickstart.html` — the page a new reader lands on — was missing seven fields including the `transactionIndex`/`operationIndex` pair that is the whole argument for nebu giving you a resumable cursor. The landing page was the only sample that was right, because it was the only one checked. All four are now checked, in both directions for samples that claim to be complete.
  - `docs/quickstart.html` previously used a literal `...` inside its JSON, so it could never be parsed or verified. It is now a real, complete event.

### Fixed

- **The packaged skill described a nebu that does not exist in three places.** `skills/nebu/references/reference.md` listed thirteen "built-in processors", but nebu's embedded `registry.yaml` holds exactly two — `transaction-stats` and `ledger-change-stats`. The other eleven, `token-transfer` included, come from the external registry and `nebu list` tags them `[community]`, which the skill's own rules say not to promise before `nebu list` shows them. The table now carries a source column read off `nebu list`. Its Docker example ran `docker run withobsrvr/nebu:latest token-transfer …`, but `Dockerfile.goreleaser` copies one binary onto distroless and processors ship separately, so a processor name is not a command that image can run; it now shows the pipe-on-the-host form. And the development install said `make install`, which `AGENTS.md` deprecates in favour of `just`.
- The skill gained `--last` — including the fact that published processors reject it until the registry rebuilds against this release, so an agent reaches recent ledgers through `nebu fetch --last N | <origin>` — and `NEBU_LAST` joined the documented environment variables.

- **A piped `nebu fetch --last N` never said which ledgers it chose.** `fetch` infers quiet mode when stdout is not a terminal, so a stderr merged into stdout cannot corrupt the binary XDR stream — and that inference also silenced the resolved range. `nebu fetch --last 100 | token-transfer`, the form the quickstart documents, reported nothing about which 100 ledgers it had picked, and nothing downstream can recover that from the stream. The origin processors print it unconditionally; fetch now matches them. An explicit `--quiet` still silences everything, because asking for quiet and having it inferred are not the same instruction — `logResolved` tells them apart, with the gating under test.
- **The quickstart in `nebu --help` now reaches recent ledgers through `nebu fetch --last`,** so the first command a reader runs no longer requires looking a ledger sequence up. It deliberately does *not* use `token-transfer --last`: the help ships inside the nebu binary, so `nebu fetch --last` is always true of the nebu in hand, while a processor's `--last` only exists once the registry rebuilds it against a nebu release carrying the flag — the published processors are built on v0.7.2 and reject it. Verified end to end against the installed v0.7.2 processors: `nebu fetch --last 10 | token-transfer` yields 342 events, and the four-stage pipeline the help documents (`fetch | token-transfer | usdc-filter | amount-filter --min 1000000 | json-file-sink`) writes 125 rows.
  - `check-help-examples.py` attributes flags per pipeline stage rather than per line, since `nebu fetch --last 100 | token-transfer` puts a fetch flag on a processor's line, and it now checks the transform and sink stages too. Negative-tested: it reports `--start`/`--end` on token-transfer and `--minimum` on a later `amount-filter` stage.

- **Two of the four quickstart commands in `nebu --help` did not work.** The root help is the first thing anyone runs, and nothing checked it. `jq 'select(.type == "transfer")'` selected **nothing** — token-transfer events have no `.type` field, the event kind is a protobuf oneof, and the correct filter returns 1,044 events over the same three ledgers where the documented one returns 0. And `token-transfer --start N --end M` exits with `unknown flag: --start`, because the processor exposes `--start-ledger`/`--end-ledger` (an abbreviation `docs/CLI_QUALITY_ROADMAP.md` had already flagged). Found by installing the released binary from scratch and running the printed quickstart verbatim.
  - `scripts/check-help-examples.py` now verifies that every flag the root help uses on a processor is one that processor actually accepts, wired into `docs-smoke`. Negative-tested against a binary built from the old help text: it names both `--start` and `--end`. A second assertion runs the documented jq filter and requires it to select something, since a filter that silently matches nothing is the failure that was there.
- **`nebu install` blamed the wrong things when the module proxy was cold.** The Go proxy returns a 404 with `fetch timed out` the first time anyone asks for a module it has not cached, and the registry's processor modules are large enough for that to happen — `nebu install json-file-sink` failed that way on a clean machine and succeeded on retry. The suggestion offered write permissions, module path and network access, none of which was the cause. It now says the proxy has not cached the processor yet, that a retry usually works, and offers `GOPROXY=direct`.
- **The DuckDB cookbook's volume queries summed stroops into a `DOUBLE`.** Amounts are integers that reach into `int64`, and `DOUBLE` holds integers exactly only to 2^53 — a single ordinary XLM transfer of 4.06 × 10^16 stroops already exceeds that. Over 51 ledgers of pubnet traffic the documented query and an exact `::HUGEINT` sum disagree by 648 stroops, and the gap grows with the range without ever announcing itself. Both volume queries now cast to `HUGEINT`. The existing smoke assertions did not catch it because they all count rows: they check that a query runs, not that its answer is right.

## v0.7.2

### Added

- **`ledgerread.AllTransactions`** reads a ledger's transactions and reports whether it reached the end. `Transactions` skips an unreadable transaction and carries on, which is right when each transaction is emitted on its own and wrong when they become an index something later consults by key: the skip is invisible at lookup time, and a missing key usually resolves to a zero value or an explicit default, so a partial read produces confidently mislabelled output rather than merely short output. A transaction-hash to success map is the shape that gets this wrong, and there is one in the registry. `Transactions` now says in its own documentation that it is not for that shape.

## v0.7.1

### Added

- **Every `nebu.status.v1` record carries a `run_id`**, and a `component_id` when something upstream knows one. `app` names the program; neither named the run, so a consumer following several streams could not tell two concurrent runs of the same processor apart, and could not tell that the stages of `nebu fetch | token-transfer | postgres-sink` belonged to one pipeline — each emitted a well-formed, complete, entirely unrelatable stream. Closes the one CLI-12 clause [ADR 0003](docs/adr/0003-exception-cli-12-operation-lifecycle.md) recorded as a plain gap rather than an exception; decided in [ADR 0005](docs/adr/0005-status-stream-carries-the-run-id.md).
  - **Adopted from the orchestrator, minted only when there is none.** flowctl already mints a run id per pipeline run and exports it to every child it starts, so `FLOWCTL_RUN_ID` and `FLOWCTL_COMPONENT_ID` are read first and nebu's stream lines up with flowctl's record of the same run. `NEBU_RUN_ID` and `NEBU_COMPONENT_ID` serve callers that are not flowctl — a UI composing its own pipeline sets the run id once and labels each stage. Only a genuinely standalone run mints, and it mints the same UUIDv4 shape, so a consumer never has to care which case it got.
  - Additive: `nebu.status.v1` requires consumers to ignore unknown fields, so the schema version is unchanged. This does not make a run addressable from outside the process executing it; `inspect <id>` and `cancel <id>` remain excepted by ADR 0003.

### Fixed

- **Cancelling `nebu fetch` early left its status stream claiming the run was still live.** The signal handler force-exits with `os.Exit(130)` two seconds after cancelling, and `os.Exit` runs no deferred code — so the terminal record written on the normal finish path never happened. A fetch interrupted before its first RPC response exited 130 with `working`/`running` as the last word on its `nebu.status.v1` stream, and anything following that stream showed the run as live forever. Reproduced across the window: cancelling at 0.3s, 1s and 2s produced no terminal record; 3s and later did. Cancellation is now reported the moment the signal arrives, before any force-exit timer can fire, and the record is terminal: every later write is dropped, including progress the fetch loop was already about to emit between its context check and its next status write. A consumer can rely on reading nothing after it. The origin, transform and sink CLIs already reported cancellation immediately; `nebu fetch` was the outlier.

## v0.7.0

### Added

- **`--on-ledger-error best-effort|strict`** (`NEBU_ON_LEDGER_ERROR`) on every origin processor, and `runtime.Policy` behind it. "Streams never throw" settles who *reports* a problem; it never settled whether a run that hit problems produced usable output. Three bad ledgers in ten million is noise for an exploratory query and disqualifying for a reconciliation dataset, and the processor author cannot know which one the operator is doing — so that decision now belongs to the invocation. `best-effort` is the default and is exactly the previous behavior.
  - `strict` stops at the first ledger that cannot be processed completely and exits **8**, a new code meaning "ran, but the output is incomplete". It is deliberately distinct from `4` (source unavailable): `4` is worth retrying, `8` will fail the same way, and a consumer that cannot tell them apart either retries forever or accepts holes.
  - `runtime.PipelineSummary` now carries `Coverage` — ledgers processed, how many were incomplete, and the first such sequence. A warning count cannot answer "is this dataset whole?"; coverage can. Incomplete coverage is reported on stderr at the end of a run regardless of `--quiet`.
- **`pkg/processor/ledgerread`** iterates a ledger's transactions (`Transactions`) and changes (`Changes`), reporting read failures through the context's `Reporter`. Every origin needs this loop and it has one failure mode that is easy to get wrong: `if err != nil { break }` treats a mid-ledger decode failure as end-of-ledger, truncating the ledger and emitting no warning, so the run looks clean. Kept in a subpackage so importing the processor interfaces does not pull in the SDK's ingest and cloud-storage dependencies.
- **`nebu fetch --mode archive` accepts `--ledgers-per-file` and `--files-per-partition`** (`NEBU_LEDGERS_PER_FILE`, `NEBU_FILES_PER_PARTITION`) for buckets with no manifest, or to have a layout you supply checked against the manifest instead of assumed.

### Changed

- **Archive mode takes the datastore layout from the bucket.** `nebu fetch --mode archive` asserted a hardcoded 1 ledger per file and 64,000 files per partition against every bucket, so any other export failed as a config mismatch with no flag available to correct it. The layout now comes from the manifest the exporter published, which is where it has always been recorded.
- **Archive buffer tuning comes from the SDK.** `--buffer-size` and `--num-workers` default to `0`, meaning `ingest.DefaultBufferedStorageBackendConfig` picks them from the datastore layout. nebu's fixed `BufferSize: 100` throttled bounded backfills on the one-ledger-per-file layout, where the SDK asks for 10,000 so workers see the whole queue up front; the buffer is capped to the range size, so that is an upper bound, not an allocation. Explicit values still win.
- **Archive mode passes the network passphrase to the datastore**, so the manifest check catches a pubnet-configured fetch pointed at a testnet export instead of returning ledgers from the wrong network.
- **`pkg/source/rpc` and `pkg/source/storage` stream through the SDK's `ledgerbackend.LedgerStream`** instead of each carrying its own `PrepareRange`/`GetLedger` loop. For storage this is a correctness change, not a cleanup: `NewBufferedStorageStream` reads the datastore manifest, which the hand-rolled loop never did, so that path took the schema from its caller and never checked it. The `LedgerSource` interface is unchanged and the committed API snapshots are unchanged; `Close` is now a no-op because the stream owns its backend's lifetime, and the storage constructor no longer reaches the bucket (an unreachable bucket is reported when streaming starts).

### Fixed

- **Processors reading from stdin ran with no error reporter attached.** `processor.ReporterFrom` fell through to the package default, which counts nothing and calls `os.Exit` on a fatal report — so warnings were invisible and unhookable in exactly the mode Unix composition uses (`nebu fetch ... | processor`). All three origin CLI variants now attach a reporter on the stdin and file paths.
- **The three origin CLI variants each had their own copy of the stdin decode loop, and the copies had drifted.** Two reported decode and file-open failures with a bare `fmt.Errorf`, losing both the actionable message and the exit-code classification the third produced. There is now one loop.

### Security

- **Upgraded `github.com/klauspost/compress` v1.18.5 → v1.20.2** in nebu and the hooks example, clearing GO-2026-6865 (panic on two-block frames), the one vulnerability `govulncheck` reported as reachable from nebu's own code. It arrives indirectly through the SDK's `xdr` package, which uses zstd. Both modules now report no reachable vulnerabilities.
- **Pinned the Go toolchain to 1.26.11** for GO-2026-6859, a `net/http` vulnerability in the standard library reachable from `pkg/registry`, `pkg/programstatus` and `pkg/errors`. Binaries built from this release are not affected; anyone building nebu themselves gets the fixed toolchain from the `toolchain` directive.

- `just build-processors` installed the registry's processors with `@latest`, which is not a version. Go resolves `@latest` against the pseudo-version list in the local module cache, so a machine with a warm cache kept installing **pre-Protocol-30 processors** after the registry had been upgraded — silently, with no error, producing binaries that cannot decode a Protocol 30 ledger. The registry version is now pinned in one place in the justfile and echoed on every build, so the command is reproducible (P-6, BUILD-2) and you can see which registry build you have. `@latest` was also plainly against P-4: "'Latest' is never a contract."
- The sample-event check no longer excuses the `network` field. The registry now builds against nebu v0.6.17 and emits it, so it is enforced in both directions like any other field.

## v0.6.17

### Added

- **Event envelopes carry a `network` field** (DATA-6), so records from different networks are no longer indistinguishable in one stream or table. The value is `pubnet`, `testnet`, or an unrecognised passphrase verbatim — never a placeholder, so a standalone network is identified rather than mislabelled as a known one.
  - **The label is derived from the ledger, not from `--network`.** A transaction's hash commits to the network passphrase, and the ledger records that hash, so hashing any envelope under a candidate passphrase and finding it among the stored hashes identifies the network conclusively — no signature verification, no network access. Derived once per run and cached.
  - This matters because a processor reading from stdin cannot know where its bytes came from. Labelling from the flag would have made `nebu fetch --network testnet 1 2 | token-transfer` report `pubnet`, which is worse than no label: confidently wrong, and durable once written to a sink.
  - When the derived network disagrees with `--network`, a warning is reported once naming both. The mismatch means the processor is decoding with the wrong passphrase, so anything derived from it — Stellar Asset Contract IDs above all — is wrong. Refusing to start on mismatch is BUILD-7, which is breaking and tracked separately.
  - Appears in output from processors once they are rebuilt against this release.
- **`processor.LedgerCloseTimeMs(ledger)`** returns a ledger's close time in milliseconds since the Unix epoch. Added to the stable surface, because every origin processor needs it and the obvious implementation is wrong. Protocol 30's CAP-88 puts the millisecond value in the `StellarValueExt` union, and **two** arms carry it — `SIGNED_MS` (3) via `SignedMsValue` and `EMPTY_TX_SET_MS` (4) via `ProposedMsValue`. Code that reads only `GetSignedMsValue()`, the natural first guess, silently falls back to second resolution on every *empty* Protocol 30 ledger — a case no fixture taken from a busy ledger exercises. Pre-Protocol-30 ledgers (arms 0-2) have their whole-second close time promoted, losing nothing, since those close times are seconds apart. Covered by a table test over all five discriminants.
  - Prefer it over the SDK's `LedgerCloseMeta.ClosedAt()` and `LedgerCloseTime()` whenever a close time is emitted, stored, ordered, or used to bucket events: those return whole seconds, and from Protocol 30 onward consecutive ledgers can close within the same second, so second-resolution windowing produces wrong answers rather than errors.
  - For the RFC 3339 UTC form that OBSRVR data contracts require (DATA-3): `time.UnixMilli(processor.LedgerCloseTimeMs(ledger)).UTC().Format(time.RFC3339Nano)`.

### Changed

- **Protocol 30 ("Bell"): upgraded `github.com/stellar/go-stellar-sdk` to v0.8.0** in nebu (from v0.7.3) and the hooks example (from v0.7.1). This is required, not optional. CAP-88 adds two arms to the `StellarValueExt` union — `STELLAR_VALUE_SIGNED_MS` (3) and `STELLAR_VALUE_EMPTY_TX_SET_MS` (4) — and an SDK that does not know those discriminants fails to decode any Protocol 30 ledger. Testnet votes 2026-11-03, pubnet 2026-11-23.
  - No nebu source changes were needed, and the committed stable-API snapshots are unchanged.
  - `nebu fetch` never decoded ledgers (it streams raw bytes and derives sequences arithmetically), so raw archival was never exposed to this; the five `xdr.Unmarshal` decode paths were.
  - Verified on mainnet ledgers 60200000-60200050: `fetch` output is byte-identical to the previous release, and a 39,652-event pipeline through a processor still pinned to v0.7.3 is unchanged.
  - **Not yet addressed:** CAP-88 gives close times millisecond resolution, so consecutive ledgers can close within the same whole second. Any consumer using whole-second close times for ordering or windowing becomes ambiguous — including the `closed_at_unix` field defined in the processor registry's protos, which `time-window` and `aggregator` filter on. That is a registry-side schema decision, tracked separately. The SDK's own `LedgerCloseMeta.ClosedAt()` also truncates to seconds; the millisecond value lives in the new union arms.
  - **Not yet addressed:** CAP-84 muxed contract addresses add an `SCAddress` variant and the `W` strkey prefix. nebu passes SDK-produced address strings through unmodified, but processors that parse, filter, or re-encode addresses need review.

### Fixed

- The engineering profile claimed `v0.6.12` and `v0.6.13` were signed tags and that signing had regressed. Neither is true: those are lightweight tags with no tag object to sign, and no nebu tag has ever been signed. The "Verified" badges belong to the commits, which GitHub signs with its own key on web-UI merges — not the maintainer's key, and not covering tags. The backlog item now says what actually has to be set up.
- `RunProtoOriginCLI` emitted invalid JSON for an event with an empty payload: the envelope splice left a trailing comma, producing `{"_schema":"…","_nebu_version":"…",}`. Interpolated values are now JSON-escaped too, so a schema ID or network label containing a quote cannot break a line.
- The `SAMPLE_EVENT` block on the landing page advertised four fewer fields than `token-transfer` actually emits — `meta.transactionIndex`, `meta.operationIndex`, `meta.inSuccessfulTx` and `transfer.assetIssuer`. The first two are what a reader needs in order to believe nebu gives them a resumable cursor. `just docs-smoke` now compares the documented sample against a real event on three axes — field names in both directions, JSON types, and the values that are contractual rather than illustrative (`_schema` must match exactly, `_nebu_version` must be version-shaped) — so it cannot drift again. The type check is the one that matters most: `closedAtUnix` is a *string* of digits, and documenting it as a number would send anyone writing a consumer down the wrong path invisibly.
- The dev shell's greeting, the integration suite's error message, and the `Makefile` shim's own comment still referred to `make` targets or to an unrelated ADR after the justfile conversion. The CI workflows also pinned `just` 1.51.0 while this repo's `flake.lock` resolves to 1.43.1 — the opposite of the BUILD-2 alignment the pin exists for. CI now pins 1.43.1, and the comment records that the version must be read with `nix develop --command just --version` rather than `nix eval nixpkgs#just.version`, which reads the live registry instead of this repo's lock.

## v0.6.16

### Added

- `LICENSE` (Apache-2.0), `SECURITY.md` and `CONTRIBUTING.md`. nebu previously shipped no license file at all, and the two claims in the tree disagreed — `README.md` said MIT while `flake.nix` declared Apache-2.0.
- `docs/engineering-profile.md`: nebu's project profile under the OBSRVR Engineering Standard v2.0 — applicable rules, the contracts nebu owns, its product-specific rules, its exceptions, and its conformance status.
- `docs/adr/`: architecture decision records in MADR form, with an index. ADR 0001 resolves whether the CLI surface is a contract; ADR 0002 schedules the exit-code remap; ADR 0003 records the narrowed CLI-12 exception and ADR 0004 the task-runner exception — both accepted, so those gaps are live exceptions under CONF-1 expiring 2027-04-20 rather than unrecorded non-conformance; ADR 0004 adds the lifecycle vocabulary below.
- `nebu.status.v1` records carry a required `lifecycle` field holding the CLI-12 operation lifecycle (`running`, `succeeded`, `failed`, `cancelled`) alongside the existing Program Status Protocol `state` token. One consumer state machine now reads nebu, flowctl and the `obsrvr` CLI. Additive — consumers are already required to ignore unknown fields, so the schema version does not move. The mapping is derived on write and cannot be set independently, so the two fields can never disagree. Note that `state: idle` maps to `lifecycle: cancelled`: CLI-17 specifies `idle` for interruption, which is the only case nebu emits it. See ADR 0004 and `docs/STATUS_STREAM.md`.
- CI merge gate (`.github/workflows/ci.yml`): build, `gofmt`, `go vet`, `go test -race -short`, the stable-API snapshot check, and `govulncheck`. No workflow previously built or tested nebu on a pull request.
- A `justfile` as the task runner (BUILD-1), with `just ci` running exactly what the merge gate runs, plus `just test-short` and `just fmt-check`. `just` with no arguments lists every recipe.

### Changed

- **The task runner is now a `justfile`, not the Makefile** (BUILD-1). `Makefile` remains as a shim that forwards every target to `just` and prints a deprecation note; it is scheduled for removal one release after this one. Do not add task logic to it. The dev shell and CI both provide `just` 1.51.0.
- `blocked` is now a documented domain state in `docs/STATUS_STREAM.md`, as CLI-12 requires for any state outside its five-value lifecycle: the operation is running but cannot progress until it receives input. It maps to `lifecycle: running` because it is not terminal. nebu does not emit it yet; it is retained so that adding an interactive confirmation (CLI-8 `--yes`) needs no schema change.
- **Go 1.26 is now required** (`go.mod` declares `go 1.26.0`, `toolchain go1.26.10`). The module previously declared Go 1.25.4 while the Nix dev shell already provided Go 1.26.6. The toolchain is pinned to 1.26.10 rather than the dev shell's 1.26.6 because 1.26.6's standard library carries 11 reachable vulnerabilities fixed in 1.26.9 — the pinned toolchain governs, and Go fetches it automatically. `go.work` and `examples/hooks/go.mod` move with it.
- CLI flags, subcommands, machine-readable output documents and exit codes are now part of nebu's stable surface and follow the deprecation process. `docs/STABILITY.md` previously declared them non-contractual, which contradicted the engineering standard. Human-readable table output remains explicitly non-contractual. See ADR 0001.
- The deprecation window in `docs/STABILITY.md` is now "at least 90 days and two minor releases, whichever is longer". The previous wording omitted the 90-day floor, so a fast run of minor releases could close the window in days.
- `just test` runs with the race detector.
- All GitHub workflows resolve the Go version from `go.mod` instead of hardcoding it. They had drifted apart — `1.25` in the API-stability workflow, `1.25.4` in the release workflows.
- Release builds are reproducible: `-trimpath` and a commit-derived `mod_timestamp` are set, so the same tag rebuilds to the same bytes.
- Release archives now include `LICENSE`, `SECURITY.md` and `CHANGELOG.md`.
- Container images carry `org.opencontainers.image.source` and `.licenses` labels. `.source` is required and was missing.

### Fixed

- `flake.nix` declared `version = "0.6.3"` on a v0.6.15 tree.
- `docs/STABILITY.md` listed a `pkg/logging` package that no longer exists.
- Nine files were not `gofmt`-clean.

### Security

- Updated dependencies to clear **10 reachable vulnerabilities** reported by `govulncheck`: `golang.org/x/net` v0.53.0 → v0.60.0 (five HTTP/2 issues plus an IDNA Punycode issue), `golang.org/x/text` v0.36.0 → v0.42.0 (infinite loop on invalid input), `google.golang.org/grpc` v1.80.0 → v1.83.1 (HTTP/2 DATA-frame memory exhaustion, xDS RBAC) and `go.opentelemetry.io/otel/sdk` v1.43.0 → v1.45.0 (exporter endpoint URLs in logs). `govulncheck` now reports no reachable vulnerabilities, and runs on every pull request.
- `SECURITY.md` documents how to report a vulnerability, what is in scope, and two known gaps that are not yet fixed: secrets can still be passed as command-line arguments (`--rpc-header`, `--dsn`), and `nebu` still defaults to the Stellar public network.

## v0.6.15

- Correctness: bounded `nebu fetch` runs now fail instead of silently succeeding when the requested range is truncated. Stable exit codes distinguish usage errors, missing processors, invalid ranges, unreachable data sources, general failures, and interruptions.
- Resume: added opt-in, sink-independent fetch checkpoints with atomic persistence, durable output ordering, range validation, append-on-resume behavior, and protection against checkpoint/output path aliases.
- Status: added OSC 7501 Program Status Protocol reporting for interactive terminals and an opt-in `nebu.status.v1` NDJSON stream for orchestrators. Fetch and processor helpers report lifecycle, ledger progress, event progress, cancellation, and failures without contaminating stdout data.
- Processor contract: documented discovery, launch, structured status, cancellation, exit-code, and flowctl integration boundaries while keeping orchestration outside nebu.
- Registry: external `description.yml` parsing now preserves metadata, examples, schemas, repository refs, and deprecation details; validation is strict across the complete YAML stream.
- Dependencies: upgraded `github.com/stellar/go-stellar-sdk` to v0.7.3.

## v0.6.14

- Added OSC 7501 Program Status Protocol support to nebu and processor CLI helpers, including `auto`, `always`, and `never` modes.

## v0.6.13

- Upgraded `github.com/stellar/go-stellar-sdk` to v0.7.1.

## v0.6.12

- Corrected GoReleaser configuration and release packaging.

## v0.6.11

- Protocol 28: upgraded `github.com/stellar/go-stellar-sdk` from v0.6.0 to v0.7.0 in nebu, the hooks example, and all 34 Go processor modules in `nebu-processor-registry`.
- Raw fetch: `nebu fetch` now uses the SDK's `LedgerStream.RawLedgers` path for both RPC and archive mode. Ledger XDR is written directly to stdout or `--output` without decoding into `LedgerCloseMeta` and marshaling it again; the existing concatenated-XDR wire format is unchanged.
- Processor ownership: removed duplicated published processor implementations from nebu. The external processor registry is now their canonical source; the two in-repo educational processors remain.
- Build: `make build-processors` now installs published processors from `github.com/withObsrvr/nebu-processor-registry` and builds the educational processors locally.
- Release packaging: GoReleaser archives and the `withobsrvr/nebu` container now contain the nebu CLI only. Published processors release independently from `nebu-processor-registry`.
- Testing: added byte-for-byte XDR compatibility, no-decode, stream-error, short-write, range, and RPC-header tests for raw fetch. Verified RPC and public-S3 fetch pipelines through `token-transfer`; all nebu and registry processor tests and vet checks pass.

## v0.6.10

- `make build` now emits the canonical `bin/nebu` executable before compiling the remaining packages.
- Build versions are derived from `git describe --tags --always --dirty` instead of a stale hardcoded value, with `VERSION` override and `dev` fallback preserved.

## v0.6.9

- Added checksum-verified installation of prebuilt processor binaries, enabling processors written outside Go. Binary installs are atomic and gated by a successful `--describe-json` check.
- Added the normative, language-agnostic [`docs/PROCESSOR_CONTRACT.md`](docs/PROCESSOR_CONTRACT.md).
- Extended registry v1 entries with an optional `install` block while preserving compatibility with existing Go-module processors.

## v0.6.8

- Dependencies: `github.com/stellar/go-stellar-sdk` v0.5.0 → v0.6.0 (with the matching `go-xdr` bump) and duckdb 1.5.1 → 1.5.4 in `flake.nix`.
- Testing: rewrote the `pkg/source/rpc` integration tests to derive ledger ranges from the RPC health endpoint instead of hardcoded sequences that age out of the retention window, and to assert `Stream` errors instead of logging them. Added fully offline unit coverage for auth-header injection, `Stream` error paths (including channel-close-on-error), bounded-range boundaries, and cancellation; network-dependent tests now skip under `go test -short`.
- Docs: added `AGENTS.md` (agent/contributor guide) and `docs/SMOKE_TESTING.md` (bounded live-RPC end-to-end smoke test). `scripts/sync-skill-docs.sh` now syncs every `SKILL.md` copy, fixing drift in `docs/SKILL.md`.
- Skill: rewrote the nebu skill (`SKILL.md`) and added trigger evals (`skills/nebu/evals/`, `scripts/eval-nebu-triggers.sh`).
- Reference hooks: added `examples/hooks/` as a new module with three drop-in `runtime.Hooks` implementations covering the most requested patterns — `rate_limit.go` (token-bucket throttle, stdlib only), `metrics.go` (Prometheus counters and histograms), and `tracing.go` (OpenTelemetry parent-pipeline + per-ledger child spans). Each file follows the same "copy into your processor's cmd/ directory" pattern as the existing `progress.go`. The smoke-test binary `examples/hooks/cmd/hooks-demo` wires all three hooks into a real RPC run; verified end-to-end against ledgers 62080000-62080010 (11 spans, full Prometheus scrape on :9090, rate limit active). `docs/build-processors.html` §08_HOOKS updated to link each file; `docs/processors.html` token-transfer card gained a `progress-bar hook` link.
- Documentation: archive-mode examples now default to the public `aws-public-blockchain/v1.1/stellar/ledgers/pubnet` S3 bucket (region `us-east-2`). No AWS account is required — the Stellar SDK's S3 datastore falls back to `AnonymousCredentials` automatically when no credentials are present. Verified end-to-end: fetching ledgers 62080000-62080010 anonymously and piping through `token-transfer` produces 8,713 well-formed events. `docs/ARCHIVE_MODE.md`, `docs/BACKFILL_STRATEGIES.md`, and the website cookbook/man/quickstart pages updated. No code changes.
- Website: full redesign rolled out to `docs/` (GitHub Pages). New pages — `man.html`, `processors.html`, `schemas.html`, `changelog.html` — plus shared `assets/nebu.css` and `assets/nebu.js`. Install script moved to `docs/install.sh` so `curl -sSL https://nebu.withobsrvr.com/install.sh | sh` resolves.

## v0.6.7

- Updated AWS SDK v2 dependencies across the root module and all reference processor modules to address the EventStream decoder DoS advisory:
  - `github.com/aws/aws-sdk-go-v2/aws/protocol/eventstream` → `v1.7.8`
  - `github.com/aws/aws-sdk-go-v2/service/s3` → `v1.99.0`
- Pulled related AWS SDK internals forward (`aws-sdk-go-v2`, `smithy-go`) via `go mod tidy`.
- Verified that `google.golang.org/grpc` is already at `v1.80.0`, newer than the fix version for the `:path` authorization-bypass advisory (`v1.79.3`).

## v0.6.6

- Removed an unused command and cleaned up documentation (#24).

## v0.6.5

- Updated library dependencies.

## v0.6.4

- Documentation updates (#19).

## v0.6.3

- Fixed `_nebu_version` in event envelopes for processors installed via `go install`.
- Pinned all reference processors to `github.com/withObsrvr/nebu v0.6.2`, so runtime build-info fallback now reports the real version instead of `dev`.
- No other code changes in this release.

## v0.6.2

- Unblocked `go install` for in-tree processors.
- `nebu --version` now reads runtime build info when ldflags are absent.
- `nebu install` now includes captured `go install` output in failures.
- Fixed `usdc-filter` to read the correct `transfer.assetCode` field.
- Added Claude Code skill docs and worked pipeline examples.

## v0.6.0

- Added runtime hooks via `Runtime.Use(Hooks{...})`.
- Added deterministic fatal-priority preemption.
- Added CI enforcement for stable API snapshots.

## v0.5.0

- Declared the stable contract surface: `pkg/processor`, `pkg/source`, `registry.yaml` v1, and `--describe-json`.
- Formalized transform and sink interfaces.
- Split `pkg/source` into a dep-free interface package with concrete implementations elsewhere.
- Added the registry specification.
