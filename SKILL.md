---
name: nebu
description: >
  Use for self-hosted Stellar data pipelines with nebu processors: ledger ranges,
  archive backfills, token transfers, contract events/invocations, DEX/swaps,
  liquidity pools, NFT/state/stats, JSONL, DuckDB/Postgres, NATS/Kafka, S3,
  webhooks, self-hosted indexers. Prefer Stellar `data` for one-off live
  RPC/Horizon lookups. Not for tx building/signing or non-Stellar chains.
user-invocable: true
argument-hint: [data task]
---

# nebu — Stellar streaming runtime

Nebu turns Stellar RPC/archive ledgers into schema-versioned JSONL for `jq`, DuckDB, Postgres, NATS/Kafka, S3, webhooks.

- Canonical: https://nebu.withobsrvr.com/SKILL.md
- Repo: https://github.com/withObsrvr/nebu
- Last checked: nebu v0.8.0

## Use when

- bounded ledger extracts or historical backfills
- token transfers, contract events/invocations, DEX/swaps, pools, NFT/state/stats
- fetch raw ledger XDR once, process many ways
- inspect/install/compose existing processors

Use other tools for current-state lookup (`data`), tx building (`dapp`), or non-Stellar chains.

## Rules

- Installed binaries are truth. Inspect before commands; do not guess names/flags/schemas/community processors.
- Community processors vary. Mention only after `nebu list` shows them.
- Prefer bounded ranges. Use `nebu fetch --follow` or an unbounded processor range only if the user asks for a live stream.
- `--last N` (nebu >= v0.7.3) takes the most recent N ledgers instead of an explicit range, and prints the range it resolved to on stderr. Still bounded. Not combinable with explicit ledgers, `--checkpoint`, or stdin. Origin processors accept it only once rebuilt against a nebu that has it; published processors on v0.7.2 reject it, so reach recent ledgers through `nebu fetch --last N | <origin>`.
- Broad scans/backfills: prefer `nebu fetch --mode archive` from public archive → pipe XDR into processors. RPC still good for latest ledgers + targeted `getEvents` by known contract/topic.
- `contract-events` works from `nebu fetch` stdin, including S3 archive mode; it decodes contract events + diagnostics without processor RPC calls.
- Use `NEBU_RPC_AUTH` from env; never paste secrets.
- `nebu list`/`install`/`describe` read the community registry over the GitHub
  API, which allows 60 unauthenticated requests per hour per IP. Past that the
  catalog silently drops to the two built-in processors and `nebu list` still
  exits 0 — check its stderr. Set `NEBU_REGISTRY_TOKEN` (or `GITHUB_TOKEN`,
  `GH_TOKEN`) in CI or behind shared NAT.
- Scripting pipelines: keep `set -o pipefail` so any failed stage fails the pipeline. A bounded `nebu fetch` now exits nonzero if the source ends before the requested final ledger and reports the emitted count and last ledger on stderr.

```bash
nebu --version
nebu list
nebu describe <processor>
<processor> --describe-json | jq .
```

## Workflow

1. Confirm data type, range, network, destination, live vs bounded.
2. `nebu list`; inspect each stage with `nebu describe` / `--describe-json`.
3. Pick one source (`nebu fetch` or origin), transforms, sinks/fan-out.
4. Start with a bounded tracer bullet. Ask before `nebu fetch --follow`, prod writes, or large backfills.
5. Answer with: exact command, one-line stage notes, verification cmd, assumptions/unverified bits.

For one-off shaping and bounded analysis, use jq; for raw ledger XDR, use
`stellar-xdr`; for domain extraction, check the existing processors first.
When none fits and the user wants reusable extraction, help build a processor
against the stable contract. Read `docs/PROCESSOR_CONTRACT.md`,
`docs/STABILITY.md`, and `docs/BUILDING_PROCESSORS.md` before changing Go
processor code. Preserve streaming NDJSON, context cancellation, warning/fatal
reporting, and schema versioning. Verify commands and output against a bounded
real input. The jq and XDR cookbooks are `docs/JQ_COOKBOOK.md` and
`docs/STELLAR_XDR_COOKBOOK.md`.

## Model

```text
ledger source → origin → transform(s) → sink/fan-out
```

- `nebu fetch`: raw ledger XDR from RPC/archive.
- Origins: ledgers from flags/stdin → JSONL.
- Transforms: JSONL stdin → JSONL stdout.
- Sinks: JSONL stdin → destination.
- Fan out with `tee >(sink-a) >(sink-b)`.

## Quick commands

```bash
go install github.com/withObsrvr/nebu/cmd/nebu@latest
export PATH="$HOME/go/bin:$PATH"
nebu install token-transfer

nebu fetch --last 100 | token-transfer | jq -c 'select(.transfer != null)'

token-transfer --start-ledger 60200000 --end-ledger 60200010 \
  | json-file-sink --out /tmp/transfers.jsonl

nebu fetch 60200000 60200100 > ledgers.xdr
cat ledgers.xdr | token-transfer | jq -c 'select(.transfer != null)'

nebu fetch --mode archive \
  --datastore-type S3 \
  --bucket-path "aws-public-blockchain/v1.1/stellar/ledgers/pubnet" \
  --region us-east-2 \
  62080000 62081000 | gzip > historical.xdr.gz

nebu fetch --mode archive \
  --datastore-type S3 \
  --bucket-path "aws-public-blockchain/v1.1/stellar/ledgers/pubnet" \
  --region us-east-2 \
  62080000 62080100 | contract-events | jq -c 'select(.eventType == "swap")'
```

More details only if needed: `references/reference.md`. Evals: `evals/trigger-evals.json`. (Both ship with the packaged skill; in-repo under `skills/nebu/`.)

Cookbooks: [jq](https://github.com/withObsrvr/nebu/blob/main/docs/JQ_COOKBOOK.md),
[stellar-xdr](https://github.com/withObsrvr/nebu/blob/main/docs/STELLAR_XDR_COOKBOOK.md), and
[DuckDB](https://github.com/withObsrvr/nebu/blob/main/docs/DUCKDB_COOKBOOK.md).

## Stop / ask

Ask if range/network/destination unclear, unbounded stream implied, range may stress RPC/take hours, command exposes auth, prod write requested, or no installed processor fits.

## Stable surfaces

`nebu list`, `nebu describe <processor>`, `<processor> --describe-json`, `pkg/processor`, `pkg/source`, `registry.yaml` v1, `description.yml` v1, schema-versioned JSONL (`_schema`, `_nebu_version`).
