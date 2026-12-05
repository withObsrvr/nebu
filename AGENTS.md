# nebu — Agent Guide

nebu is a Go CLI for Stellar data pipelines, intentionally Unix-pipe
composable: ledger sources and processors stream NDJSON between stdin/stdout.
Cobra powers the CLI; configuration comes from flags and `NEBU_*` env vars.

This file holds only what no check can catch. `just` alone lists every recipe;
`just ci` is the merge gate and must pass before a change is done. Add a rule
here only after a check for it has been ruled out.

## Build & verify

- `just ci` is the gate. Run it before claiming a change is done.
- `just test` additionally runs `pkg/source/rpc`'s network tests, which
  `just ci` skips via `-short`. They can fail on an unreachable or
  rate-limited endpoint. Report the exact failure; do not hide it.
- `just lint` currently cannot run: the dev shell's `golangci-lint` is built
  against an older Go than `go.mod` targets and refuses to start. Its findings
  were never triaged, so treat them as pre-existing until it works again.
- The `Makefile` is a deprecated shim forwarding to `just`. No task logic there.

### Verify against the shipped artifact

`just ci` and `just docs-smoke` check the tree, not what a user receives, and
that gap is where this repo's real defects have lived — a `jq` filter in
`nebu --help` that matched nothing and reached 30-odd processors, flags that
did not exist, `RunGenericOriginCLI` hanging after emitting every event, a
millisecond field carrying whole seconds. Each was silence-shaped: empty
output, a null, `.000`, a hang. Absence reads as a plausible answer, so before
claiming a user-facing surface works:

- Install the published version into an empty `GOBIN` and run the printed
  quickstart **verbatim**, not a paraphrase.
- Compare the real binary on real data against independently known truth,
  never against its own output.
- Ask what a check reads. A local build, a cache, or a pinned copy is what it
  validates; a check never run against what users get is a claim.
- If a number looks too good, confirm the exit code and that output appeared.

The counter-case is in `docs/protocol-30-impact-review.md`: ledger states that
do not exist on any network yet can only be reasoned about and constructed.

## Project model

- nebu stays CLI-first. Do not turn it into a service manager, orchestrator,
  gRPC runtime, or pipeline-YAML system. Use flowctl for orchestration.
- Pipeline shape: `ledger source -> origin -> transform(s) -> sink/fan-out`.
- Data goes to stdout; logs, progress, warnings, and diagnostics to stderr.

## Stable surfaces

Compatibility-sensitive, so a change here is a decision and not a cleanup:
`pkg/processor`, `pkg/source`, `registry.yaml` v1, the processor
`--describe-json` protocol, and the snapshots under `.api/`. `just api-check`
fails on drift and names the command that accepts it; whether the drift is
acceptable is `docs/STABILITY.md`'s call.

The CLI surface is one of them, and nothing fails when it moves. A flag, a
default, or an exit code is published interface: `docs/STABILITY.md` sets the
deprecation window and `docs/adr/0001-cli-surface-is-a-contract.md` says why.
This paragraph is here on evidence — in an ablation, runs that could see it
read the stability policy before changing a flag default 3 times out of 3, and
runs without it 0 times out of 3.

## Processor conventions

- Processor methods follow "streams never throw": report per-event issues with
  `processor.ReportWarning(ctx, name, err)` and unrecoverable ones with
  `processor.ReportFatal(ctx, name, err)`.
- Long-running and streaming paths must honor `ctx.Done()`.
- Bump a schema ID for a breaking output change.
- `registry.yaml` is the built-in catalog; external entries use
  `description.yml`.

## Stellar / operations rules

- Prefer bounded ledger ranges. Use `--follow` only when explicitly requested.
- Prefer archive mode for broad historical backfills. Use RPC for recent
  ledgers, live streams, and targeted lookups.
- Take auth from the environment, e.g. `NEBU_RPC_AUTH`.
- For destructive or operational work — resets, migrations, credential
  rotation, large backfills, `--follow`, prod sinks, or anything touching
  mainnet infrastructure — present the sequence, rollback point, and
  verification command, then stop for confirmation.

## Review/output contracts

- Cite file path and line range for every review finding.
- No speculative findings. If the evidence is not in the repo, say so.
- Deduplicate findings with the same root cause.
- Treat missing or weak tests as a finding when it affects confidence.
- Do not create plan files, markdown summaries, patches, or extra files unless
  explicitly asked.
- New exported behavior should have table-driven tests where practical.

## When a rule here is broken

Fix the mistake, then move the rule up a level in the same change —
architecture, then types, then a check whose error names the fix, then a test —
and delete the prose it replaces. Everything above is what resisted that;
these are the open ones:

| Unenforced rule | Why it is still prose |
|---|---|
| A user-facing surface works in the shipped artifact | `/verify-nebu` exists but a person has to run it |
| Streaming paths honor `ctx.Done()` | no check distinguishes a loop that should poll it from one that cannot block |
| Per-event issues use `ReportWarning`, fatal ones `ReportFatal` | which failures are fatal is the judgment |
| nebu stays CLI-first | the reason this file exists |
| Bounded ranges by default; `--follow` only when asked | depends on what was asked for |

If something listed as enforced breaks anyway, the check is what needs fixing.
