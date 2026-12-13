# stellar-xdr Cookbook for nebu

Use `nebu fetch` to obtain raw `LedgerCloseMeta` XDR, `stellar-xdr` to decode it, and jq or another Unix tool to answer a question. This keeps fetching, decoding, and analysis as separate pipe stages.

The `stellar-xdr` executable is a separate CLI from the [Stellar XDR Rust project](https://github.com/stellar/rs-stellar-xdr); it is not bundled with nebu. Install the CLI feature with Cargo and make sure Cargo's bin directory is on `PATH`:

```bash
cargo install --locked stellar-xdr --features cli
export PATH="$HOME/.cargo/bin:$PATH"
command -v stellar-xdr
```

## Decode a bounded range

```bash
set -o pipefail
nebu fetch 60200000 60200009 \
  | stellar-xdr decode --type LedgerCloseMeta --input stream --output json \
  | jq -s 'length'
```

The decoder emits one JSON value per ledger. `jq -s` collects those values into an array so `length` counts ledgers; without `-s`, jq processes each JSON value independently.

## Inspect the protocol-version arm

The decoded ledger metadata is an XDR union. Its active arm depends on the protocol version, so inspect it before assuming a nested path:

```bash
nebu fetch 60200000 60200000 \
  | stellar-xdr decode --type LedgerCloseMeta --input stream --output json \
  | jq 'keys'
```

For a ledger whose active arm is `v2`, inspect its members:

```bash
nebu fetch 60200000 60200000 \
  | stellar-xdr decode --type LedgerCloseMeta --input stream --output json \
  | jq '.v2 | keys'
```

Protocol 30-era records use a newer arm than these earlier examples. Check a record in your target range and follow the arm actually present instead of hard-coding `.v2`.

## Count transactions per ledger

After confirming the arm, use the matching transaction-processing path. For a `v2` record:

```bash
nebu fetch 60200000 60200009 \
  | stellar-xdr decode --type LedgerCloseMeta --input stream --output json \
  | jq -c '{transactions: (.v2.tx_processing | length)}'
```

The transaction count itself is `(.v2.tx_processing | length)` for this arm. If you also need the ledger sequence, inspect the decoded header and use the sequence field present in that version.

## Count successful and failed transactions

In `LedgerCloseMeta` v2, each transaction's result is a tagged union. This counts the result arms shown in the JSON representation:

```bash
nebu fetch 60200000 60200009 \
  | stellar-xdr decode --type LedgerCloseMeta --input stream --output json \
  | jq -s '[.[] | .v2.tx_processing[] |
      (.result.result.result
       | has("tx_success") or has("tx_fee_bump_inner_success"))]
    | {total_transactions: length,
       succeeded: map(select(.)) | length,
       failed: map(select(. == false)) | length}'
```

This classifies the explicit success arms and treats other result arms as failed. Keep the bounded range small while exploring; `-s` buffers all ledger records.

## Inspect one transaction result

```bash
nebu fetch 60200000 60200000 \
  | stellar-xdr decode --type LedgerCloseMeta --input stream --output json \
  | jq '.v2.tx_processing[0] | {result, tx_apply_processing}'
```

The decoded JSON preserves the XDR structure, including nested result unions, before/after ledger changes, and events. Use `jq 'keys'` at each level to find fields instead of guessing the path.

## Read Soroban contract event values

For a low-level view, contract event topics and data are SCVals inside `LedgerCloseMeta`. Extracting and interpreting those values is easier with `contract-events` or the raw extraction example:

```bash
nebu fetch 65869009 65869009 | contract-events \
  | jq -c 'select(.eventType == "fee") | {ledger, transaction, contractId, topics, data}'
```

To keep values as XDR until you choose how to decode them, see [`examples/processors/raw-contract-events`](../examples/processors/raw-contract-events/README.md). Its shell decoder invokes `stellar-xdr` for each separately base64-encoded ScVal and emits decoded JSONL; this is a prototype for bounded exploration, since the CLI does not currently accept a stream of separate base64 entities in one invocation.

## Replay one fetch through several analyses

```bash
nebu fetch 60200000 60200010 > ledgers.xdr

cat ledgers.xdr \
  | stellar-xdr decode --type LedgerCloseMeta --input stream --output json \
  | jq -c '.v2.tx_processing | length'

cat ledgers.xdr | token-transfer | jq -c 'select(.transfer != null)'
cat ledgers.xdr | contract-events | jq -c 'select(.eventType == "swap")'
```

## Boundaries

- `LedgerCloseMeta` contains ledger-close metadata and changes, not a complete historical ledger-state snapshot. For checkpoint state, use an archive snapshot or a processor designed for checkpoint entries.
- A transaction hash alone is not a ledger source. First identify a ledger or use a service that supports transaction lookup; `nebu fetch` fetches ledgers, not an arbitrary transaction by hash.
- Decoding makes XDR readable; it does not infer domain meaning. A decoded `i128` is just an integer until event conventions identify it as a fee, token amount, or another value.
- Use bounded ranges during exploration. Use `jq -s` only when the range is small enough to fit in memory.

For jq operators and safe NDJSON patterns, see the [jq Cookbook](JQ_COOKBOOK.md). For the tool roles and first working pipeline, see [Raw Stellar XDR with nebu and stellar-xdr](https://nebu.withobsrvr.com/stellar-xdr.html).
