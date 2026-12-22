# jq Cookbook for nebu

`jq` is the lightweight option for shaping and exploring nebu's newline-delimited JSON (NDJSON). It is often enough for a one-off report, a filter before a sink, or a prototype that will later become a processor.

The examples below build on the familiar jq patterns in [DigitalOcean's jq tutorial](https://www.digitalocean.com/community/tutorials/how-to-transform-json-data-with-jq)—`select`, `map`, object construction, and aggregation—with nebu's actual stream and schema conventions.

## Start with a bounded stream

```bash
set -o pipefail
nebu fetch 60200000 60200010 | token-transfer | jq -c 'select(.transfer != null)'
```

Each input line is one JSON event. jq reads and emits values as a stream by default; `-c` writes each result as one compact JSON line, preserving NDJSON for the next command. Use `-r` when the result should be plain text, such as a CSV field or a transaction hash.

Before writing a longer filter, inspect real output and the processor's declared schema:

```bash
token-transfer --describe-json | jq '{name, type, schema, flags, outputs}'
nebu fetch 60200000 60200000 | token-transfer | head -5 | jq .
```

## Filter one event family

`token-transfer` uses one payload key for each event kind (`transfer`, `mint`, `burn`, `clawback`, `fee`). Select the key that exists and is non-null:

```bash
token-transfer --start-ledger 60200000 --end-ledger 60200100 \
  | jq -c 'select(.transfer != null)'
```

For contract events, filter the flat `eventType` field emitted by `contract-events`:

```bash
nebu fetch 60200000 60200100 | contract-events \
  | jq -c 'select(.eventType == "swap" and .inSuccessfulTx == true)'
```

The exact fields vary by processor. Check `--describe-json` and a sample before assuming an event name or nested path.

## Reshape events for a downstream tool

Use an object constructor to keep only the fields a consumer needs. This example creates compact transfer rows while retaining the source schema and ledger/transaction coordinates:

```bash
token-transfer --start-ledger 60200000 --end-ledger 60200100 \
  | jq -c 'select(.transfer != null) | {
      _schema,
      ledger: .meta.ledgerSequence,
      tx: .meta.txHash,
      transaction_index: .meta.transactionIndex,
      operation_index: .meta.operationIndex,
      from: .transfer.from,
      to: .transfer.to,
      asset: .transfer.assetCode,
      amount: .transfer.amount
    }'
```

Keep `_schema` if the reshaped records will be stored or consumed as a durable interface. If you change the meaning or shape into a maintained output, give it an explicit schema rather than silently presenting it as the original processor output.

## Extract plain text or CSV

Use `-r` for strings and `@csv` for CSV escaping:

```bash
token-transfer --start-ledger 60200000 --end-ledger 60200100 \
  | jq -r 'select(.transfer != null) | [.meta.ledgerSequence, .transfer.assetCode, .transfer.amount] | @csv'
```

Use `--arg` for shell values; jq variables are not shell interpolation:

```bash
ASSET_CODE=USDC
ASSET_ISSUER=GA5ZSEJYB37JRC5AVCIA5MOP4RHTM335X2KGX3IHOJAPP5RE34K4KZVN
token-transfer --start-ledger 60200000 --end-ledger 60200100 \
  | jq -c --arg code "$ASSET_CODE" --arg issuer "$ASSET_ISSUER" \
      'select(.transfer.assetCode == $code and .transfer.assetIssuer == $issuer)'
```

Match the issuer as well as the code. A Stellar asset is identified by both, and anyone can issue an asset called `USDC`, so a filter on `assetCode` alone can mix unrelated tokens. The issuer above is Circle's on pubnet; other networks use a different one. The registry's [`jq-issued-asset`](https://github.com/withObsrvr/nebu-processor-registry/tree/main/processors/jq-issued-asset) packages this filter as a jq module and an installable command.

## Count and summarize a bounded range

For a count, jq can consume the stream directly without holding all records:

```bash
token-transfer --start-ledger 60200000 --end-ledger 60200100 \
  | jq -n 'reduce (inputs | select(.transfer != null)) as $event (0; . + 1)'
```

`-n` stops jq from reading the first record on its own, so `inputs` sees every one. Without it, the count would miss a record.

The examples below use `-s` (slurp), which collects every input line into one array. It is convenient for sorting and grouping, but memory use grows with the input. Keep the source range bounded when slurping.

Count each oneof event kind:

```bash
token-transfer --start-ledger 60200000 --end-ledger 60200100 \
  | jq -s 'reduce .[] as $event ({};
      ($event | ["transfer", "mint", "burn", "clawback", "fee"]
       | map(select($event[.] != null)) | .[0] // "other") as $kind
      | .[$kind] = ((.[$kind] // 0) + 1))'
```

Group contract events by whether their containing transaction succeeded:

```bash
nebu fetch 60200000 60200100 | contract-events \
  | jq -s 'group_by(.inSuccessfulTx) | map({successful: (.[0].inSuccessfulTx), events: length})'
```

## Group by ledger or asset

For an overview of transfers per asset across a bounded range:

```bash
token-transfer --start-ledger 60200000 --end-ledger 60200100 \
  | jq -s '[.[] | select(.transfer != null)]
      | group_by([.transfer.assetCode, .transfer.assetIssuer])
      | map({asset: .[0].transfer.assetCode, issuer: .[0].transfer.assetIssuer, events: length})
      | sort_by(-.events)'
```

Group by code and issuer together: grouping by `assetCode` alone would merge different assets that share a code. Native XLM has an empty `assetIssuer`, so it forms its own group, separate from any issued asset with the code `XLM`.

For a readable per-event report, avoid slurping:

```bash
token-transfer --start-ledger 60200000 --end-ledger 60200100 \
  | jq -r 'select(.fee != null) | "L\(.meta.ledgerSequence) tx=\(.meta.txHash) fee=\(.fee.amount)"'
```

## Work with large integer amounts safely

Processor schemas commonly represent Stellar integer amounts as decimal strings. Keep them as strings for filtering by equality, display, and storage. jq numbers use floating-point arithmetic and cannot exactly represent every 64-bit or 128-bit integer. Avoid `tonumber`, `add`, or numeric sorting for large token amounts unless you have established the values stay within the exact range you need.

For exact arithmetic, leave amounts as strings and use a decimal/integer arithmetic tool or load the data into a system with an appropriate exact numeric type, such as DuckDB `HUGEINT`/`DECIMAL` where its range and scale fit. See the [DuckDB Cookbook](DUCKDB_COOKBOOK.md).

## Reuse raw XDR and inspect decoded JSON

Fetch once, save the XDR stream, then replay it through the decoder and jq while iterating:

```bash
nebu fetch 60200000 60200010 > ledgers.xdr
cat ledgers.xdr \
  | stellar-xdr decode --type LedgerCloseMeta --input stream --output json \
  | jq -c '{transactions: (.v2.tx_processing | length)}'
```

Ledger metadata uses protocol-versioned union arms such as `.v2`; inspect `keys` on a real ledger before building a path. More complete decode-and-analyze recipes are in the [stellar-xdr Cookbook](STELLAR_XDR_COOKBOOK.md) and the [raw XDR guide](https://nebu.withobsrvr.com/stellar-xdr.html).

## Pipe failures and debugging

Use `set -o pipefail` in scripts so a failed fetch, processor, or jq expression makes the pipeline fail. During exploration, remove `-c` and narrow the range to inspect structured values. Check the exit code and confirm output exists before treating an empty result as a valid answer:

```bash
set -o pipefail
nebu fetch 60200000 60200000 | token-transfer | jq -e 'select(.transfer != null)' | head -1
```

An empty result can mean the selected event did not occur in the requested range, the filter path is wrong, or an earlier stage emitted nothing. Compare against the processor schema and inspect stderr for source diagnostics.

## For AI agents

1. Inspect `nebu --version`, `nebu list`, and the selected processor's `--describe-json`; never guess a command's flags or JSON paths.
2. Prefer a bounded ledger range and use `set -o pipefail` in shell pipelines.
3. Use jq for selection, projection, formatting, and small bounded summaries. Use `stellar-xdr` when the source is raw XDR. Use an existing processor for established domain extraction.
4. Prototype with a real small range, inspect records, and verify output and exit status. Do not use a processor's output as the only source of truth when checking the same processor.
5. If this becomes a maintained extractor or reusable pipeline stage, follow [Build a processor](BUILDING_PROCESSORS.md), [the processor contract](PROCESSOR_CONTRACT.md), and [the stability policy](STABILITY.md). Update agent guidance only from verified commands and schemas.
